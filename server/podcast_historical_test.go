package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPodcastHistoricalStreamDeadline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := podcastFixtureTranslationSSE(r)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			return
		case <-time.After(160 * time.Millisecond):
			io.WriteString(w, body)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	client := &http.Client{Timeout: 50 * time.Millisecond, Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.URL.Scheme = u.Scheme
		r.URL.Host = u.Host
		return srv.Client().Transport.RoundTrip(r)
	})}
	p := providerService{client: client}
	call := func(ctx context.Context) error {
		_, err := p.translatePodcastBatch(ctx, "synthetic", "model", "de", "en", []podcastTranslationItem{{ID: 1, Text: "Synthetic."}})
		return err
	}
	if err := call(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if call(ctx) == nil || ctx.Err() == nil || client.Timeout != 50*time.Millisecond {
		t.Fatal("outer or shared deadline lost")
	}
}
func historicalShape(t *testing.T, j *podcastJob) {
	for i := range 1244 {
		size := 76
		switch {
		case i < 798:
			size = 71
		case i < 831:
			size = 90
		case i < 876:
			size = 64
		case i == 876:
			size = 49
		case i == 877:
			size = 80
		case i < 940:
			size = 46
		case i == 940:
			size = 21
		}
		j.Segments = append(j.Segments, podcastSegment{Start: float64(i * 2), End: float64(i*2 + 1), Text: strings.Repeat("古", size-1) + "."})
	}
	j.SegmentationVersion = canonicalVersion
	if err := canonicalizePodcast(j); err != nil {
		t.Fatal(err)
	}
	plan, err := podcastTranslationBatches(j.Segments)
	if err != nil || len(plan) != 30 || len(plan[20]) != 46 || plan[21][0].ID != 877 || len(plan[21]) != 64 {
		t.Fatal("wrong synthetic shape", err, len(plan))
	}
	for index, want := range map[int]int{20: 2929, 21: 2953} {
		total := 0
		for _, it := range plan[index] {
			total += runeCount(it.Text)
		}
		if total != want {
			t.Fatal("wrong Unicode boundary", index, total)
		}
	}
	for i := range 877 {
		j.Segments[i].Translation = "saved"
	}
	j.RecoveryPolicy = 1
	j.TranslationPending = true
	j.State = "failed"
	j.ErrorCode = "provider_outcome_uncertain"
	j.Attempts = 3
	j.Progress = 84
	j.Resume = &podcastResume{Complete: true}
	j.Summary = &podcastSummary{State: "completed", TranscriptHash: podcastTranscriptHash(*j)}
	j.SummaryWork = newSummaryEvidenceWork(*j)
	if !summaryWorkContextValid(*j) {
		t.Fatal("fixture summary context")
	}
}

func TestPodcastHistoricalConsent(t *testing.T) {
	p, native, owner, calls := batchFixtureWithSetup(t, true, false, historicalShape)
	st := p.store
	before, _ := os.ReadFile(st.lock.path)
	load := func() podcastJob {
		rows, e := st.list(owner)
		if e != nil {
			t.Fatal(e)
		}
		return rows[0]
	}
	first := load()
	after, _ := os.ReadFile(st.lock.path)
	if !reflect.DeepEqual(before, after) || first.Journal != nil {
		t.Fatal("read migrated")
	}
	plan, _ := podcastTranslationBatches(first.Segments)
	post := func(in batchRecoveryRequest, want int) {
		t.Helper()
		body, _ := json.Marshal(in)
		r := httptest.NewRequest("POST", "/v1/podcasts/"+first.ID+"/translation-recovery", strings.NewReader(string(body)))
		r.Header.Set("Authorization", "Bearer "+native)
		w := httptest.NewRecorder()
		p.handle(w, r)
		if w.Code != want {
			t.Fatal(w.Code, want)
		}
	}
	for k, batch := range plan {
		j := load()
		v := j.TranslationRecovery
		wire, _ := json.Marshal(v)
		if v == nil || !strings.Contains(string(wire), `"historical_uncertainty":true`) || len(v.Blocked) != 9-k || v.ContinueBatches != 0 {
			t.Fatal("missing historical blocks", k)
		}
		for i, block := range v.Blocked {
			var ids []int
			for _, it := range plan[k+i] {
				ids = append(ids, it.ID)
			}
			if !reflect.DeepEqual(ids, block.Positions) {
				t.Fatal("wrong range")
			}
		}
		if k == 0 {
			post(batchRecoveryRequest{Action: "continue", Token: v.Token}, 409)
		}
		in := batchRecoveryRequest{Action: "retry", Token: v.Token, BatchID: v.Blocked[0].BatchID}
		post(in, 409)
		in.ConfirmDuplicate = true
		post(in, 202)
		post(in, 409)
		c, e := st.claim(time.Now())
		if e != nil || c.ID != first.ID {
			t.Fatal(e)
		}
		p.process(context.Background(), c)
		post(in, 409)
		if next, e := st.claim(time.Now().Add(time.Hour)); e != nil || next.ID != "" {
			t.Fatal("automatic replay", e)
		}
		var ids []any
		for _, it := range batch {
			ids = append(ids, it.wireID())
		}
		if len(*calls) != k+1 || !reflect.DeepEqual(ids, (*calls)[k]) {
			t.Fatal("wrong send")
		}
	}
	done := load()
	if done.State != "completed" || done.Attempts != 3 || done.RecoveryAttempts != 0 || !done.Journal.uncertain() || len(done.Journal.Attempts) != 9 || !reflect.DeepEqual(first.Segments[:877], done.Segments[:877]) || !reflect.DeepEqual(first.Summary, done.Summary) || !reflect.DeepEqual(first.Resume, done.Resume) {
		t.Fatal("wrong settlement")
	}
	if !reflect.DeepEqual(done.SummaryWork, first.SummaryWork) || !reflect.DeepEqual(done.RawSegments, first.RawSegments) || len(done.Journal.Historical) != len(plan) {
		t.Fatal("original work or liability lost")
	}
	raw, e := os.ReadFile(filepath.Join(p.cfg.provider.dir, "quotas", sessionHash(owner)+".json"))
	var quota dailyTranslationQuota
	if e != nil || json.Unmarshal(raw, &quota) != nil || quota.Attempts != len(*calls) {
		t.Fatal("wrong quota", e, quota.Attempts)
	}
	if _, err := st.mutate(owner, first.ID, "delete", time.Now()); err == nil {
		t.Fatal("erased historical liability")
	}
}
func TestPodcastHistoricalIdentity(t *testing.T) {
	p, _, _, _ := batchFixtureWithSetup(t, true, false, historicalShape)
	for name, change := range map[string]func(*podcastStoredJob){
		"owner":            func(j *podcastStoredJob) { j.Owner = "other" },
		"id":               func(j *podcastStoredJob) { j.ID = "other" },
		"missing evidence": func(j *podcastStoredJob) { j.SummaryWork = nil },
		"hash":             func(j *podcastStoredJob) { j.Summary.TranscriptHash = "wrong" },
		"hole":             func(j *podcastStoredJob) { j.Segments[12].Translation = "" },
		"mid-batch":        func(j *podcastStoredJob) { j.Segments[876].Translation = "" },
		"claim":            func(j *podcastStoredJob) { j.Claim = "" },
		"legacy":           func(j *podcastStoredJob) { j.RecoveryPolicy = 0 },
		"resume":           func(j *podcastStoredJob) { j.Resume.Complete = false },
		"source":           func(j *podcastStoredJob) { j.Segments[877].CanonicalID = "changed" },
		"summary":          func(j *podcastStoredJob) { j.SummaryWork.Only = true },
	} {
		t.Run(name, func(t *testing.T) {
			d, e := p.store.read()
			if e != nil {
				t.Fatal(e)
			}
			change(&d.Jobs[0])
			if v, _ := translationOptions(d, storedPodcast(d.Jobs[0])); v != nil {
				t.Fatal("unsafe projection")
			}
		})
	}
	d, _ := p.store.read()
	j := storedPodcast(d.Jobs[0])
	twin := d.Jobs[0]
	twin.ID = "twin"
	twin.SourceURL = j.URL
	twin.URL = "https://example.com/alias"
	d.Jobs = append(d.Jobs, twin)
	if v, _ := translationOptions(d, j); v != nil {
		t.Fatal("ambiguous alias")
	}
}
func TestPodcastHistoricalFences(t *testing.T) {
	p, _, owner, calls := batchFixtureWithSetup(t, true, false, historicalShape, 429, 503)
	st := p.store
	grant := func() batchRecoveryRequest {
		rows, e := st.list(owner)
		if e != nil || rows[0].TranslationRecovery == nil {
			t.Fatal("no view", e)
		}
		v := rows[0].TranslationRecovery
		return batchRecoveryRequest{Token: v.Token, Action: "retry", BatchID: v.Blocked[0].BatchID, ConfirmDuplicate: true}
	}
	d, _ := st.read()
	id := d.Jobs[0].ID
	queue := func(in batchRecoveryRequest) error { _, e := st.queueTranslation(owner, id, in, time.Now()); return e }
	old := grant()
	d.Jobs[0].Segments[10].Translation = "different"
	if e := st.write(d); e != nil {
		t.Fatal(e)
	}
	if queue(old) == nil {
		t.Fatal("stale checkpoint")
	}
	for _, stage := range []string{"cancel", "restart", "claimed", "reject", "lost", "changed"} {
		in := grant()
		out := make(chan error, 2)
		for range 2 {
			go func() { out <- queue(in) }()
		}
		if (<-out == nil) == (<-out == nil) {
			t.Fatal("concurrent consent")
		}
		switch stage {
		case "cancel":
			if _, e := st.mutate(owner, id, "cancel", time.Now()); e != nil {
				t.Fatal(e)
			}
		case "restart":
			if e := st.recoverInterrupted(time.Now()); e != nil {
				t.Fatal(e)
			}
		case "changed":
			d, e := st.read()
			if e != nil {
				t.Fatal(e)
			}
			d.Jobs[0].URL = "https://example.com/other"
			if e := st.write(d); e != nil {
				t.Fatal(e)
			}
			if c, _ := st.claim(time.Now()); c.ID != "" {
				t.Fatal("changed queued episode claimed")
			}
			return
		default:
			c, e := st.claim(time.Now())
			if e != nil || c.ID != id {
				t.Fatal(e)
			}
			if stage == "claimed" {
				if _, e := st.mutate(owner, id, "cancel", time.Now()); e != nil {
					t.Fatal(e)
				}
			}
			p.process(context.Background(), c)
		}
		if c, e := st.claim(time.Now().Add(time.Hour)); e != nil || c.ID != "" || queue(in) == nil {
			t.Fatal("automatic or stale", stage, e)
		}
		want := map[string]int{"reject": 1, "lost": 2}[stage]
		if len(*calls) != want {
			t.Fatal("wrong sends", stage)
		}
	}
}
