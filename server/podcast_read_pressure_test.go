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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPodcastHTTPMultipleAdmissionsDisconnect(t *testing.T) {
	t.Setenv("PODCAST_WORKER_URL", "")
	t.Setenv("PROVIDER_KEY_FILE", filepath.Join(t.TempDir(), "key"))
	if err := os.WriteFile(os.Getenv("PROVIDER_KEY_FILE"), []byte(strings.Repeat("k", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	var paid, ready atomic.Int32
	cfg := &serverConfig{authPath: filepath.Join(t.TempDir(), "auth.json"), historyPath: filepath.Join(t.TempDir(), "history.json"), httpClient: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		paid.Add(1)
		return nil, fmt.Errorf("paid call forbidden")
	})}}
	if _, err := newHandler(cfg); err != nil {
		t.Fatal(err)
	}
	token, owner, _ := cfg.auth.store.create("synthetic", time.Now())
	if err := cfg.provider.save(owner.UserID, providerCredential{AccessToken: "synthetic"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "jobs.json")
	s, _ := openPodcastStore(path)
	episodes := []podcastEpisode{}
	for i := 0; i < 5; i++ {
		episodes = append(episodes, podcastEpisode{ID: fmt.Sprint(i), URL: fmt.Sprintf("https://example.com/%d.mp3", i)})
	}
	sub, err := s.saveSubscription(owner.UserID, "", podcastDiscovery{URL: "https://example.com/feed", Episodes: episodes}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	p := &podcastService{cfg: cfg, store: s, remote: &podcastRemote{endpoint: "http://synthetic.invalid", http: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		ready.Add(1)
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"version":1,"ready":true,"capacity":1}`))}, nil
	})}}}
	p.running.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(p.handle))
	defer srv.Close()
	post := func(i int) (int, podcastJob) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		body := fmt.Sprintf(`{"feed_id":%q,"episode_id":%q,"source_language":"de"}`, sub.ID, fmt.Sprint(i))
		r, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/v1/podcasts", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		resp, e := srv.Client().Do(r)
		if e != nil {
			t.Error(e)
			return 0, podcastJob{}
		}
		defer resp.Body.Close()
		var j podcastJob
		_ = json.NewDecoder(resp.Body).Decode(&j)
		cancel() // Disconnect does not own the durably accepted job.
		return resp.StatusCode, j
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code, j := post(i % 4)
			if code != 202 || j.State != "queued" {
				t.Errorf("admission: %d state=%s", code, j.State)
			}
		}(i)
	}
	wg.Wait()
	if code, _ := post(4); code != 429 {
		t.Fatalf("daily cap: %d", code)
	}
	reopened, e := openPodcastStore(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = reopened.recoverInterrupted(time.Now()); e != nil {
		t.Fatal(e)
	}
	d, e := reopened.read()
	if e != nil || len(d.Jobs) != 4 || d.Budgets[sessionHash(owner.UserID)].Attempts != 4 || paid.Load() != 0 || ready.Load() != 4 {
		t.Fatalf("once-only admissions: jobs=%d attempts=%d ready=%d paid=%d err=%v", len(d.Jobs), d.Budgets[sessionHash(owner.UserID)].Attempts, ready.Load(), paid.Load(), e)
	}
	for range 4 {
		j, e := reopened.claim(time.Now())
		if e != nil || j.ID == "" || j.Attempts != 1 {
			t.Fatalf("claim: %s %d %v", j.ID, j.Attempts, e)
		}
		if _, e = reopened.mutate(owner.UserID, j.ID, "cancel", time.Now()); e != nil {
			t.Fatal(e)
		}
	}
	if j, e := reopened.claim(time.Now().Add(24 * time.Hour)); e != nil || j.ID != "" {
		t.Fatal("cancellation rearmed", e)
	}
}

func TestPodcastAdmittedJobsWaitDurably(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	s, _ := openPodcastStore(path)
	now := time.Now()
	ids := map[string]bool{}
	for i := 0; i < 4; i++ {
		j, err := s.create("synthetic", fmt.Sprintf("https://example.com/%d.mp3", i), "de", now)
		if err != nil {
			t.Fatalf("explicit job %d must wait durably: %v", i+1, err)
		}
		ids[j.ID] = true
	}
	s, _ = openPodcastStore(path)
	if _, err := s.create("synthetic", "https://example.com/over.mp3", "de", now); err == nil {
		t.Fatal("daily cap lifted")
	}
	jobs, _ := s.list("synthetic")
	if len(jobs) != 4 {
		t.Fatalf("restart lost queue: %d", len(jobs))
	}
	if _, err := s.mutate("foreign", jobs[0].ID, "cancel", now); err == nil {
		t.Fatal("foreign cancel")
	}
	if _, err := s.mutate("synthetic", jobs[0].ID, "cancel", now); err != nil {
		t.Fatal(err)
	}
	delete(ids, jobs[0].ID)
	for range 3 {
		j, err := s.claim(now)
		if err != nil || !ids[j.ID] {
			t.Fatalf("claim lost/duplicate/canceled: %s %v", j.ID, err)
		}
		delete(ids, j.ID)
		if _, err := s.mutate("synthetic", j.ID, "cancel", now); err != nil {
			t.Fatal(err)
		}
	}
	if j, err := s.claim(now.Add(time.Hour)); err != nil || j.ID != "" {
		t.Fatalf("cancel rearmed: %s %v", j.ID, err)
	}
}

// Exact wall endpoint, real authentication and handler, no worker/provider calls.
func TestPodcastLibraryReadPressure(t *testing.T) {
	t.Setenv("PODCAST_WORKER_URL", "")
	cfg := &serverConfig{authPath: filepath.Join(t.TempDir(), "auth.json"), historyPath: filepath.Join(t.TempDir(), "history.json")}
	if _, err := newHandler(cfg); err != nil {
		t.Fatal(err)
	}
	token, _, _ := cfg.auth.store.create("synthetic", time.Now())
	s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	p := &podcastService{cfg: cfg, store: s}
	call := func(method, path, auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		p.handle(w, r)
		return w
	}
	// Other podcast traffic must not consume the saved-library read budget.
	for i := 0; i < 60; i++ {
		call("PATCH", "/v1/podcasts", token)
	}
	for i := 0; i < 60; i++ {
		call("GET", "/v1/podcasts/subscriptions/missing/artwork", token)
	}
	for i := 0; i < 60; i++ {
		if w := call("GET", "/v1/podcasts", token); w.Code != 200 {
			t.Fatalf("library wall at read %d: status=%d body=%s", i+1, w.Code, w.Body.String())
		}
	}
	w := call("GET", "/v1/podcasts", token)
	retry, _ := strconv.Atoi(w.Header().Get("Retry-After"))
	if w.Code != 429 || retry < 1 || retry > 60 || !strings.Contains(w.Body.String(), `"code":"podcast_read_rate_limit"`) {
		t.Fatalf("unbounded/unidentified read throttle: %d %v %s", w.Code, w.Header(), w.Body.String())
	}
	if w := call("GET", "/v1/podcasts", "expired"); w.Code != 401 {
		t.Fatalf("auth priority: %d", w.Code)
	}
	other, _, _ := cfg.auth.store.create("other-synthetic", time.Now())
	if w := call("GET", "/v1/podcasts", other); w.Code != 200 {
		t.Fatalf("shared-IP owner interference: %d", w.Code)
	}
	cfg.provider.mu.Lock()
	for key, rate := range cfg.provider.rates {
		rate.start = time.Now().Add(-time.Minute)
		cfg.provider.rates[key] = rate
	}
	cfg.provider.mu.Unlock()
	if w := call("GET", "/v1/podcasts", token); w.Code != 200 {
		t.Fatalf("window did not recover: %d", w.Code)
	}
	d, _ := s.read()
	if len(d.Jobs) != 0 || len(d.Budgets) != 0 {
		t.Fatal("GET queued paid work")
	}
}
