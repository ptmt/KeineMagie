package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSummaryContinuationQueueBoundary(t *testing.T) {
	for _, active := range []int{2, 31, 32} {
		t.Run(fmt.Sprint(active), func(t *testing.T) {
			cfg, h, token, _, j := learningFixture(t)
			s, err := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = s.lock.locked(func() error {
				d, e := s.read()
				if e != nil {
					return e
				}
				for i := 0; i < active; i++ {
					owner := j.Owner
					if i >= 2 {
						owner = "other-owner"
					}
					d.Jobs = append(d.Jobs, podcastStoredJob{podcastJob: podcastJob{ID: fmt.Sprintf("waiting-%d", i), URL: fmt.Sprintf("https://example.com/%d.mp3", i), State: "queued"}, Owner: owner})
				}
				d.Budgets[sessionHash(j.Owner)] = podcastBudget{Day: time.Now().UTC().Format("2006-01-02"), Attempts: 4}
				return s.write(d)
			}); err != nil {
				t.Fatal(err)
			}
			w := authCall(h, "POST", "/v1/learning/episodes/"+j.ID+"/summary", `{}`, token)
			if active == 32 {
				if w.Code != 409 || !strings.Contains(w.Body.String(), "summary_queue_full") {
					t.Fatalf("global bound: %d %s", w.Code, w.Body.String())
				}
				return
			}
			if w.Code != 202 {
				t.Fatalf("eligible explicit summary behind %d active must queue: %d %s", active, w.Code, w.Body.String())
			}
			d, e := s.read()
			if e != nil {
				t.Fatal(e)
			}
			if len(d.Jobs) != active+1 || d.Budgets[sessionHash(j.Owner)].Attempts != 4 {
				t.Fatal("summary spent import budget or duplicated episode")
			}
			if d.Jobs[len(d.Jobs)-1].ID != j.ID {
				t.Fatal("summary must join FIFO behind earlier waiting imports")
			}
		})
	}
}

// A real authenticated summary response is lost after durable commit. Reopen,
// replay, then run the actual global worker across import/summary/import work.
func TestSummaryQueueLostACKRestartWorkerFIFO(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.State = "completed"
	j.Summary = nil
	j.SummaryWork = nil
	if err := p.store.update(j); err != nil {
		t.Fatal(err)
	}
	token, session, err := p.cfg.auth.store.create("learner", time.Now())
	if err != nil || session.UserID != j.Owner {
		t.Fatal("identity", err)
	}
	imports := []podcastJob{}
	for i := 0; i < 2; i++ {
		row, e := p.store.create(j.Owner, fmt.Sprintf("https://example.com/before-%d.mp3", i), "de", time.Now())
		if e != nil {
			t.Fatal(e)
		}
		imports = append(imports, row)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Synthetic-Lose-Response") == "1" {
			rec := httptest.NewRecorder()
			p.cfg.handleLearning(rec, r)
			if rec.Code != 202 {
				t.Errorf("summary admission: %d %s", rec.Code, rec.Body.String())
			}
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
			return
		}
		p.cfg.handleLearning(w, r)
	}))
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 3 * time.Second
	post := func(lose bool) (*http.Response, error) {
		r, _ := http.NewRequest("POST", srv.URL+"/v1/learning/episodes/"+j.ID+"/summary", strings.NewReader(`{}`))
		r.Header.Set("Authorization", "Bearer "+token)
		if lose {
			r.Header.Set("X-Synthetic-Lose-Response", "1")
		}
		return client.Do(r)
	}
	resp, e := post(true)
	if resp != nil {
		resp.Body.Close()
	}
	if e == nil || resp != nil {
		t.Fatal("summary ACK was not lost", e)
	}
	before, e := os.ReadFile(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	p.store, e = openPodcastStore(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	resp, e = post(false)
	if e != nil {
		t.Fatal(e)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 202 {
		t.Fatal("replay", resp.StatusCode)
	}
	after, e := os.ReadFile(p.store.lock.path)
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("lost ACK replay changed durable intent", e)
	}
	last, e := p.store.create("other-synthetic-owner", "https://example.com/after.mp3", "de", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	want := []string{imports[0].URL, imports[1].URL, "summary", last.URL}
	var mu sync.Mutex
	order := []string{}
	active, maxActive := 0, 0
	enter := func(label string) func() {
		mu.Lock()
		order = append(order, label)
		active++
		if active > maxActive {
			maxActive = active
		}
		mu.Unlock()
		return func() { mu.Lock(); active--; mu.Unlock() }
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	p.fetchAudio = func(ctx context.Context, url, path string) error {
		leave := enter(url)
		defer leave()
		if url == imports[0].URL {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return fmt.Errorf("synthetic terminal source failure")
	}
	transport := p.cfg.provider.client.Transport
	p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return transport.RoundTrip(r)
		}
		leave := enter("summary")
		defer leave()
		return transport.RoundTrip(r)
	})
	p.remote = &podcastRemote{endpoint: "http://synthetic.invalid", http: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/ready") {
			t.Error("recognition forbidden")
			return nil, fmt.Errorf("forbidden")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"version":1,"ready":true,"capacity":1}`))}, nil
	})}}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	p.cfg.lifecycle = newAdmissionLifecycle()
	done := make(chan struct{})
	go func() { p.run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("worker did not join")
		}
	})
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("first import never ran")
	}
	// Earlier imports stay ahead of this explicit continuation after restart.
	rows, e := p.store.list(j.Owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range rows {
		if row.ID == j.ID && row.State != "queued" {
			t.Fatal("summary jumped blocked import", row.State)
		}
	}
	once.Do(func() { close(release) })
	queueAcceptanceWait(t, ctx, func() bool {
		data, e := p.store.read()
		if e != nil {
			t.Fatal(e)
		}
		settled := 0
		for _, row := range data.Jobs {
			if row.ID == j.ID && row.State == "completed" {
				settled++
			}
			if (row.ID == imports[0].ID || row.ID == imports[1].ID || row.ID == last.ID) && row.State == "failed" {
				settled++
			}
		}
		return settled == 4
	})
	p.cfg.lifecycle.fence()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("worker stop")
	}
	if e := p.cfg.lifecycle.wait(ctx); e != nil {
		t.Fatal(e)
	}
	mu.Lock()
	got := append([]string{}, order...)
	max := maxActive
	mu.Unlock()
	if !reflect.DeepEqual(got, want) || max != 1 || *calls != 1 {
		t.Fatalf("order=%v max=%d synthetic summary dispatches=%d", got, max, *calls)
	}
	p.store, e = openPodcastStore(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	rows, e = p.store.list(j.Owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range rows {
		if row.ID == j.ID && (row.Summary == nil || row.Summary.State != "completed" || !reflect.DeepEqual(row.Segments, j.Segments) || row.Attempts != j.Attempts) {
			t.Fatal("summary checkpoint changed", row)
		}
	}
	d, e := p.store.read()
	if e != nil || d.Budgets[sessionHash(j.Owner)].Attempts != 4 {
		t.Fatal("summary consumed new import budget", e)
	}
	if next, e := p.store.claim(time.Now().Add(24 * time.Hour)); e != nil || next.ID != "" {
		t.Fatal("settled work rearmed", e)
	}
	t.Log("real run/flock FIFO: imports -> summary -> import, concurrency=1; lost ACK/reopen replay unchanged; one intercepted synthetic summary dispatch, actual provider calls=0")
}

func TestSummaryKnownOutcomeConsentQueuesBehindImports(t *testing.T) {
	for _, unknown := range []bool{false, true} {
		t.Run(fmt.Sprint(unknown), func(t *testing.T) {
			p, j, calls := summaryRejectedFixture(t)
			for i := 0; i < 2; i++ {
				if _, e := p.store.create(j.Owner, fmt.Sprintf("https://example.com/wait-%d.mp3", i), "de", time.Now()); e != nil {
					t.Fatal(e)
				}
			}
			if unknown {
				if e := p.store.lock.locked(func() error {
					d, e := p.store.read()
					if e != nil {
						return e
					}
					for i := range d.Jobs {
						if d.Jobs[i].ID == j.ID {
							d.Jobs[i].Summary.ErrorCode = "summary_outcome_unknown"
						}
					}
					return p.store.write(d)
				}); e != nil {
					t.Fatal(e)
				}
			}
			before, e := os.ReadFile(p.store.lock.path)
			if e != nil {
				t.Fatal(e)
			}
			if w := summaryRecoveryRequest(p, j, "POST", `{}`); w.Code != 409 {
				t.Fatalf("implicit retry allowed: %d %s", w.Code, w.Body.String())
			}
			after, e := os.ReadFile(p.store.lock.path)
			if e != nil || !bytes.Equal(before, after) || *calls != 0 {
				t.Fatal("rejected consent changed intent or dispatched")
			}
			if unknown {
				w := summaryRecoveryRequest(p, j, "POST", `{"accept_additional_usage":true,"recovery_token":"forged"}`)
				if w.Code != 409 {
					t.Fatal("unknown outcome admitted", w.Code)
				}
				return
			}
			body := summaryRecoveryBody(t, p, j)
			if w := summaryRecoveryRequest(p, j, "POST", body); w.Code != 202 {
				t.Fatalf("explicit known-outcome recovery must queue: %d %s", w.Code, w.Body.String())
			}
			d, e := p.store.read()
			if e != nil {
				t.Fatal(e)
			}
			row := d.Jobs[len(d.Jobs)-1]
			if row.ID != j.ID || row.SummaryWork.Recovery == nil || !reflect.DeepEqual(row.SummaryWork.Recovery.PreviousWork, j.SummaryWork) || !reflect.DeepEqual(row.SummaryWork.Recovery.PreviousSummary, *j.Summary) || !reflect.DeepEqual(row.Segments, j.Segments) || !row.TranslationPending || d.Budgets[sessionHash(j.Owner)].Attempts != 4 || *calls != 0 {
				t.Fatal("consent, history, uncertainty, source or import budget changed")
			}
			before, e = os.ReadFile(p.store.lock.path)
			if e != nil {
				t.Fatal(e)
			}
			p.store, e = openPodcastStore(p.store.lock.path)
			if e != nil {
				t.Fatal(e)
			}
			if w := summaryRecoveryRequest(p, j, "POST", body); w.Code != 202 {
				t.Fatal("consent replay", w.Code)
			}
			after, e = os.ReadFile(p.store.lock.path)
			if e != nil || !bytes.Equal(before, after) {
				t.Fatal("consent replay moved queue or duplicated intent")
			}
		})
	}
}
