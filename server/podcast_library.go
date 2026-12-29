package main

import (
	"errors"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Library rows need state and counts, never transcripts. Clients opt in with a
// header; released native apps decode transcripts from the list and must keep
// receiving the complete representation.
const podcastPageSize = 50

func podcastSummaryView(r *http.Request) bool {
	return r.Header.Get("X-Podcast-View") == "summary"
}

type podcastRow struct {
	podcastJob
	Segments *struct{} `json:"segments,omitempty"` // Shadows and omits the transcript.
}

// The job is a value copy; shared slices and pointers are replaced, never edited.
func podcastWithoutTranscript(j podcastJob) podcastJob {
	j.Segments, j.RawSegments, j.TranscriptUnits = nil, nil, nil
	if j.Summary != nil {
		j.Summary = &podcastSummary{State: j.Summary.State, ErrorCode: j.Summary.ErrorCode}
	}
	return j
}

func podcastCursor(j podcastJob) string {
	return strconv.FormatInt(j.CreatedAt.UnixNano(), 10) + "." + j.ID
}

// The cursor carries its own position, so deleting its row cannot break paging.
func podcastPage(jobs []podcastJob, rawLimit, cursor string) ([]podcastJob, string, error) {
	limit := podcastPageSize
	if rawLimit != "" {
		n, e := strconv.Atoi(rawLimit)
		if e != nil || n < 1 || n > podcastPageSize {
			return nil, "", errors.New("limit must be 1 to 50")
		}
		limit = n
	}
	before := func(a, b podcastJob) bool {
		x, y := a.CreatedAt.UnixNano(), b.CreatedAt.UnixNano()
		return x > y || x == y && a.ID < b.ID
	}
	sort.Slice(jobs, func(i, k int) bool { return before(jobs[i], jobs[k]) })
	if cursor != "" {
		at, id, ok := strings.Cut(cursor, ".")
		n, e := strconv.ParseInt(at, 10, 64)
		if !ok || e != nil || id == "" || len(id) > 128 {
			return nil, "", errors.New("invalid cursor")
		}
		last := podcastJob{ID: id, CreatedAt: time.Unix(0, n)}
		jobs = jobs[sort.Search(len(jobs), func(i int) bool { return before(last, jobs[i]) }):]
	}
	if len(jobs) <= limit {
		return jobs, "", nil
	}
	return jobs[:limit], podcastCursor(jobs[limit-1]), nil
}

// Decoding revalidates and rehashes every retained transcript. Reuse the result
// for reads while the atomically replaced file is unchanged. Caller holds the
// store lock and must treat the data as immutable; mutations use read().
func (s *podcastStore) view() (podcastData, error) {
	info, e := os.Stat(s.lock.path)
	if e != nil {
		s.viewInfo = nil
		return s.read()
	}
	if s.viewInfo != nil && os.SameFile(info, s.viewInfo) && info.Size() == s.viewInfo.Size() && info.ModTime().Equal(s.viewInfo.ModTime()) {
		return s.viewData, nil
	}
	d, e := s.read()
	if e != nil {
		s.viewInfo, s.viewData = nil, podcastData{}
		return d, e
	}
	s.viewInfo, s.viewData = info, d
	return d, nil
}

const podcastProbeFresh = 5 * time.Second
const podcastProbeWait = 250 * time.Millisecond

type podcastProbe struct {
	mu     sync.Mutex
	ok     bool
	at     time.Time
	flight chan struct{}
}

// Display hint only: a slow worker must not hold a saved library. Every
// admission still performs its own authoritative ready() check.
func (p *podcastService) workerAvailable() bool {
	if p.remote == nil || !p.running.Load() {
		return false
	}
	c := &p.probe
	c.mu.Lock()
	if time.Since(c.at) < podcastProbeFresh {
		defer c.mu.Unlock()
		return c.ok
	}
	known, done := !c.at.IsZero(), c.flight
	if done == nil {
		done = make(chan struct{})
		c.flight = done
		go func() {
			ok := p.ready() == nil
			c.mu.Lock()
			c.ok, c.at, c.flight = ok, time.Now(), nil
			c.mu.Unlock()
			close(done)
		}()
	}
	c.mu.Unlock()
	if known {
		timer := time.NewTimer(podcastProbeWait)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C: // Keep the last known answer; the probe finishes on its own.
		}
	} else {
		<-done // First answer after startup; ready() itself is bounded.
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ok
}
