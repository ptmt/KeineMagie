package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func queueAcceptanceFixture(t *testing.T) (*podcastService, string, string, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	t.Setenv("PODCAST_WORKER_URL", "")
	t.Setenv("PROVIDER_KEY_FILE", filepath.Join(t.TempDir(), "key"))
	if err := os.WriteFile(os.Getenv("PROVIDER_KEY_FILE"), []byte(strings.Repeat("k", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	paid, ready := new(atomic.Int32), new(atomic.Int32)
	cfg := &serverConfig{authPath: filepath.Join(t.TempDir(), "auth.json"), historyPath: filepath.Join(t.TempDir(), "history.json"), httpClient: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		paid.Add(1)
		return nil, fmt.Errorf("external provider forbidden")
	})}}
	if _, err := newHandler(cfg); err != nil {
		t.Fatal(err)
	}
	token, owner, err := cfg.auth.store.create("synthetic", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = cfg.provider.save(owner.UserID, providerCredential{AccessToken: "synthetic", Expires: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	s, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	remote := &podcastRemote{endpoint: "http://synthetic.invalid", http: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/ready") {
			t.Errorf("unexpected recognition: %s", r.URL.Path)
			return nil, fmt.Errorf("recognition forbidden")
		}
		ready.Add(1)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"version":1,"ready":true,"capacity":1}`))}, nil
	})}}
	return &podcastService{cfg: cfg, store: s, remote: remote}, token, owner.UserID, paid, ready
}

func queueAcceptanceWait(t *testing.T, ctx context.Context, condition func() bool) {
	t.Helper()
	for !condition() {
		select {
		case <-ctx.Done():
			t.Fatal("bounded acceptance deadline exceeded")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// Real run/flock/runBatch/process/settlement; intentionally failed synthetic
// sources prove scheduler failure-drain, not successful recognition or inference.
func TestPodcastWorkerFIFOFailureDrainStopHandoff(t *testing.T) {
	p, token, owner, paid, _ := queueAcceptanceFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Seed only a retained synthetic library result, outside the four admissions.
	retained := podcastJob{ID: "retained-fixture", Owner: owner, URL: "https://example.com/retained.mp3", State: "completed", SourceLanguage: "de", Segments: []podcastSegment{{Start: 0, End: 1, Text: "retained synthetic", Translation: "сохранено"}}}
	if err := p.store.lock.locked(func() error {
		d, e := p.store.read()
		if e != nil {
			return e
		}
		d.Jobs = append(d.Jobs, podcastStoredJob{podcastJob: retained, Owner: owner})
		return p.store.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	wantIDs, wantURLs := []string{}, []string{}
	for i := 0; i < 4; i++ {
		url := fmt.Sprintf("https://example.com/queue-%d.mp3", i)
		j, e := p.store.create(owner, url, "de", time.Now().Add(time.Duration(i)*time.Millisecond))
		if e != nil {
			t.Fatal(e)
		}
		wantIDs = append(wantIDs, j.ID)
		wantURLs = append(wantURLs, url)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	var mu sync.Mutex
	order := []string{}
	active, maxActive := 0, 0
	p.fetchAudio = func(ctx context.Context, url, path string) error {
		mu.Lock()
		order = append(order, url)
		active++
		if active > maxActive {
			maxActive = active
		}
		n := len(order)
		mu.Unlock()
		defer func() { mu.Lock(); active--; mu.Unlock() }()
		if n == 1 {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return fmt.Errorf("synthetic terminal source failure")
	}
	start := func(service *podcastService) <-chan struct{} {
		done := make(chan struct{})
		go func() { service.run(ctx); close(done) }()
		t.Cleanup(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Error("worker did not join")
			}
		})
		return done
	}
	p.cfg.lifecycle = newAdmissionLifecycle()
	oldDone := start(p)
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("first source never entered")
	}
	reopened, e := openPodcastStore(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	next := &podcastService{cfg: &serverConfig{lifecycle: newAdmissionLifecycle()}, store: reopened, remote: p.remote, fetchAudio: p.fetchAudio}
	nextDone := start(next)
	// Observe for longer than a runner tick while first is blocked and standby waits.
	timer := time.NewTimer(1200 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if next.running.Load() {
		t.Fatal("standby bypassed worker flock")
	}
	rows, e := reopened.list(owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, j := range rows {
		for i, id := range wantIDs {
			if j.ID == id && ((i == 0 && (j.State != "fetching" || j.Attempts != 1)) || (i > 0 && (j.State != "queued" || j.Attempts != 0))) {
				t.Fatalf("blocked FIFO job %d: %+v", i, j)
			}
		}
	}
	readRetained := func() {
		t.Helper()
		r := httptest.NewRequest("GET", "/v1/podcasts/"+retained.ID, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		p.handle(w, r)
		var got podcastJob
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || !reflect.DeepEqual(got.Segments, retained.Segments) {
			t.Fatalf("retained read: %d %s", w.Code, w.Body.String())
		}
		r = httptest.NewRequest("GET", "/v1/podcasts", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w = httptest.NewRecorder()
		p.handle(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), retained.ID) {
			t.Fatalf("retained library: %d %s", w.Code, w.Body.String())
		}
	}
	readRetained()
	p.cfg.lifecycle.fence() // finish current batch; no cancellation or requeue of it
	once.Do(func() { close(release) })
	select {
	case <-oldDone:
	case <-ctx.Done():
		t.Fatal("old owner did not stop")
	}
	if e := p.cfg.lifecycle.wait(ctx); e != nil {
		t.Fatal(e)
	}
	queueAcceptanceWait(t, ctx, func() bool {
		rows, e := reopened.list(owner)
		if e != nil {
			t.Fatal(e)
		}
		n := 0
		for _, j := range rows {
			for _, id := range wantIDs {
				if j.ID == id && j.State == "failed" {
					n++
					if j.Attempts != 1 || j.Error != "synthetic terminal source failure" {
						t.Fatalf("settlement: %+v", j)
					}
				}
			}
		}
		return n == 4
	})
	next.cfg.lifecycle.fence()
	select {
	case <-nextDone:
	case <-ctx.Done():
		t.Fatal("new owner did not stop")
	}
	if e := next.cfg.lifecycle.wait(ctx); e != nil {
		t.Fatal(e)
	}
	mu.Lock()
	gotOrder := append([]string{}, order...)
	gotMax := maxActive
	mu.Unlock()
	if !reflect.DeepEqual(gotOrder, wantURLs) || gotMax != 1 || paid.Load() != 0 {
		t.Fatalf("order=%v max=%d provider=%d", gotOrder, gotMax, paid.Load())
	}
	readRetained()
	final, e := openPodcastStore(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	if j, e := final.claim(time.Now().Add(24 * time.Hour)); e != nil || j.ID != "" {
		t.Fatalf("terminal work rearmed: %s %v", j.ID, e)
	}
}

// Handler completes into a private recorder; the loopback connection is then
// closed without sending even response headers. Client never receives a 202.
func TestPodcastHTTPLostAdmissionResponseReplay(t *testing.T) {
	p, token, owner, paid, ready := queueAcceptanceFixture(t)
	p.running.Store(true) // admission fixture only; no scheduler in this test
	sub, e := p.store.saveSubscription(owner, "", podcastDiscovery{URL: "https://example.com/feed", Episodes: []podcastEpisode{{ID: "one", URL: "https://example.com/one.mp3"}}}, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	committed := make(chan podcastJob, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := httptest.NewRecorder()
		p.handle(rec, r)
		if r.Header.Get("X-Synthetic-Lose-Response") == "1" {
			var j podcastJob
			if rec.Code != 202 || json.Unmarshal(rec.Body.Bytes(), &j) != nil {
				t.Errorf("admission: %d %s", rec.Code, rec.Body.String())
			}
			committed <- j
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = conn.Close()
			return
		}
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	}))
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 5 * time.Second
	post := func(lose bool) (*http.Response, error) {
		body := fmt.Sprintf(`{"feed_id":%q,"episode_id":"one","source_language":"de"}`, sub.ID)
		r, _ := http.NewRequest("POST", srv.URL+"/v1/podcasts", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		if lose {
			r.Header.Set("X-Synthetic-Lose-Response", "1")
		}
		return client.Do(r)
	}
	resp, err := post(true)
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil || resp != nil {
		t.Fatalf("client did not lose acknowledgement: response=%v err=%v", resp, err)
	}
	var admitted podcastJob
	select {
	case admitted = <-committed:
	case <-time.After(time.Second):
		t.Fatal("handler did not commit")
	}
	before, e := os.ReadFile(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	reopened, e := openPodcastStore(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	p.store = reopened
	resp, err = post(false)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var replay podcastJob
	if resp.StatusCode != 202 || json.NewDecoder(resp.Body).Decode(&replay) != nil || !reflect.DeepEqual(admitted, replay) {
		t.Fatalf("replay differs: status=%d admitted=%+v replay=%+v", resp.StatusCode, admitted, replay)
	}
	after, e := os.ReadFile(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	d, e := p.store.read()
	if e != nil {
		t.Fatal(e)
	}
	if string(before) != string(after) || len(d.Jobs) != 1 || d.Jobs[0].Attempts != 0 || d.Budgets[sessionHash(owner)].Attempts != 1 || ready.Load() != 1 || paid.Load() != 0 {
		t.Fatalf("replay changed admission: jobs=%d attempts=%d readiness=%d provider=%d", len(d.Jobs), d.Budgets[sessionHash(owner)].Attempts, ready.Load(), paid.Load())
	}
}

// Successful real scheduler completion from an existing translated transcript
// checkpoint; synthetic summary transport, no source download or recognition.
func TestPodcastWorkerCheckpointSuccessDrain(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	p.cfg.lifecycle = newAdmissionLifecycle()
	p.remote = &podcastRemote{endpoint: "http://synthetic.invalid", http: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/ready") {
			t.Errorf("checkpoint attempted recognition: %s", r.URL.Path)
			return nil, fmt.Errorf("forbidden")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"version":1,"ready":true,"capacity":1}`))}, nil
	})}}
	p.fetchAudio = func(context.Context, string, string) error {
		t.Error("checkpoint attempted source download")
		return fmt.Errorf("forbidden")
	}
	// Leave fixture's durable interrupted translating checkpoint for run's actual
	// ownership/startup recovery, rather than manually claiming or processing it.
	done := make(chan struct{})
	go func() { p.run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("checkpoint worker did not join")
		}
	})
	queueAcceptanceWait(t, ctx, func() bool {
		rows, e := p.store.list(j.Owner)
		if e != nil {
			t.Fatal(e)
		}
		for _, row := range rows {
			if row.ID == j.ID {
				return row.State == "completed"
			}
		}
		return false
	})
	p.cfg.lifecycle.fence()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("checkpoint worker did not stop")
	}
	if e := p.cfg.lifecycle.wait(ctx); e != nil {
		t.Fatal(e)
	}
	reopened, e := openPodcastStore(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	rows, e := reopened.list(j.Owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range rows {
		if row.ID == j.ID {
			if row.State != "completed" || row.Summary == nil || row.Summary.State != "completed" || row.Summary.Result == nil || !reflect.DeepEqual(row.Segments, j.Segments) || row.Attempts != j.Attempts || *calls != 1 {
				t.Fatalf("checkpoint completion: %+v synthetic summary calls=%d", row, *calls)
			}
		}
	}
	if next, e := reopened.claim(time.Now().Add(24 * time.Hour)); e != nil || next.ID != "" {
		t.Fatalf("completed checkpoint reclaimed: %s %v", next.ID, e)
	}
}
