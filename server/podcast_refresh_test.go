package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Actual HTTP upstream changes after subscribe. A store GET must stay read-only;
// the explicit overview gesture must discover, merge and persist without AI.
func TestPodcastLibraryRefreshChangedHTTPFeed(t *testing.T) {
	testPodcastChangedFeed(t, podcastPipeFetcher, false)
}
func TestPodcastLibraryRefreshChangedTCPFeed(t *testing.T) {
	testPodcastChangedFeed(t, podcastFixtureFetcher, false)
}
func TestPodcastHourlyChangedHTTPFeed(t *testing.T) {
	testPodcastChangedFeed(t, podcastPipeFetcher, true)
}
func TestPodcastHourlyChangedTCPFeed(t *testing.T) {
	testPodcastChangedFeed(t, podcastFixtureFetcher, true)
}
func testPodcastChangedFeed(t *testing.T, fixture func(*testing.T, http.HandlerFunc) podcastFetcher, automatic bool) {
	var version, hits atomic.Int32
	f := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/rss+xml")
		guid := "old"
		if version.Load() > 0 {
			guid = "publisher-renamed-guid"
		}
		fmt.Fprintf(w, `<rss><channel><title>Fixture</title><item><guid>%s</guid><enclosure url="/old.mp3"/></item>`, guid)
		if version.Load() > 0 {
			fmt.Fprint(w, `<item><guid>new</guid><title>New</title><enclosure url="/new.mp3"/></item><item><guid>backdated</guid><pubDate>Mon, 01 Jan 2001 00:00:00 GMT</pubDate><enclosure url="/back.mp3"/></item><item><guid>alias</guid><enclosure url="/new.mp3"/></item><item><guid>undated</guid><enclosure url="/undated.mp3"/></item>`)
		}
		fmt.Fprint(w, `</channel></rss>`)
	})
	cfg := &serverConfig{authPath: filepath.Join(t.TempDir(), "auth.json"), historyPath: filepath.Join(t.TempDir(), "history.json")}
	if _, e := newHandler(cfg); e != nil {
		t.Fatal(e)
	}
	token, session, _ := cfg.auth.store.create("fixture", time.Now())
	store, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	p := podcastService{cfg: cfg, store: store, sourceFetcher: &f}
	sub, e := p.subscribe(context.Background(), session.UserID, "http://fixture.example/feed")
	if e != nil {
		t.Fatal(e)
	}
	version.Store(1)
	call := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		p.handle(w, r)
		return w
	}
	w := call("GET", "/v1/podcasts/subscriptions")
	if w.Code != 200 || hits.Load() != 1 {
		t.Fatal("GET performed discovery", w.Code, hits.Load())
	}
	var before struct{ Items []podcastSubscription }
	json.Unmarshal(w.Body.Bytes(), &before)
	if len(before.Items) != 1 || len(before.Items[0].Episodes) != 1 {
		t.Fatal("fixture must start stale")
	}
	if automatic {
		forceFeedDue(t, store, sub.ID)
		p.store, e = openPodcastStore(store.lock.path)
		if e != nil {
			t.Fatal(e)
		}
		if e = p.refreshDue(context.Background(), time.Now()); e != nil {
			t.Fatal(e)
		}
	} else {
		w = call("POST", "/v1/podcasts/subscriptions/refresh")
		if w.Code != 200 {
			t.Fatalf("upstream refresh status=%d body=%s", w.Code, w.Body.String())
		}
	}
	got, e := store.subscription(session.UserID, sub.ID)
	if e != nil || len(got.Episodes) != 4 || hits.Load() != 2 {
		t.Fatalf("missing new/backdated/undated or enclosure duplicate: episodes=%d hits=%d err=%v", len(got.Episodes), hits.Load(), e)
	}
	for _, ep := range got.Episodes {
		if ep.URL == sub.Episodes[0].URL && ep.ID != sub.Episodes[0].ID {
			t.Fatal("publisher GUID alias changed stable episode ID")
		}
	}
	if jobs, _ := store.list(session.UserID); len(jobs) != 0 {
		t.Fatal("refresh created paid/media jobs")
	}
}

// HTTP bytes through the existing exact-IP dial seam, for restricted hosts.
// This is not evidence that a TCP listener or browser ran.
func podcastPipeFetcher(t *testing.T, handler http.HandlerFunc) podcastFetcher {
	t.Helper()
	return podcastFetcher{
		lookup: func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
		},
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != "93.184.216.34:80" {
				t.Errorf("unexpected dial %s", address)
			}
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				r, e := http.ReadRequest(bufio.NewReader(server))
				if e != nil {
					return
				}
				defer r.Body.Close()
				w := httptest.NewRecorder()
				handler(w, r)
				response := w.Result()
				defer response.Body.Close()
				response.Write(server)
			}()
			return client, nil
		}}
}

func TestPodcastRefreshAtomicClaimAndRestartCooldown(t *testing.T) {
	var hits atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 2 {
			close(entered)
			<-release
		}
		fmt.Fprint(w, `<rss><channel><item><guid>a</guid><enclosure url="/a.mp3"/></item></channel></rss>`)
	})
	s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	p := podcastService{store: s, sourceFetcher: &f}
	sub, e := p.subscribe(context.Background(), "owner", "http://fixture.example/feed")
	if e != nil {
		t.Fatal(e)
	}
	call := func(service *podcastService) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		service.handleSources(w, httptest.NewRequest("POST", "/", nil), "owner", "/subscriptions/refresh")
		return w
	}
	done := make(chan struct{})
	go func() { defer close(done); call(&p) }()
	<-entered
	// A separately opened store/service must coalesce without any process mutex.
	reopened, _ := openPodcastStore(s.lock.path)
	other := podcastService{store: reopened, sourceFetcher: &f}
	call(&other)
	close(release)
	<-done
	call(&other)
	if hits.Load() != 2 {
		t.Fatalf("concurrent/restart refresh amplified upstream: hits=%d want=2", hits.Load())
	}
	got, e := reopened.subscription("owner", sub.ID)
	if e != nil || !got.RefreshedAt.After(sub.RefreshedAt) {
		t.Fatal("missing success watermark", e)
	}
}

func TestPodcastHourlyRefreshRestartLeaseAndBacklog(t *testing.T) {
	var hits atomic.Int32
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, `<rss><channel><item><guid>new</guid><enclosure url="/new.mp3"/></item></channel></rss>`)
	})
	path := filepath.Join(t.TempDir(), "jobs.json")
	s, _ := openPodcastStore(path)
	now := time.Now()
	old := now.Add(-2 * time.Hour)
	for i := 0; i < 7; i++ {
		_, e := s.saveSubscription("owner", "", podcastDiscovery{URL: fmt.Sprintf("http://fixture.example/feed%d", i), Episodes: []podcastEpisode{{ID: "old", URL: "http://fixture.example/old.mp3"}}}, old.Add(time.Duration(i)*time.Second))
		if e != nil {
			t.Fatal(e)
		}
	}
	due, _ := s.dueFeeds(now, 4)
	if len(due) != 4 {
		t.Fatalf("due %d", len(due))
	}
	claim, _, e := s.claimFeed("owner", due[0].ID, now.Add(-time.Minute), true)
	if e != nil {
		t.Fatal(e)
	}
	s, _ = openPodcastStore(path)
	p := podcastService{store: s, sourceFetcher: &f}
	if e := p.refreshDue(context.Background(), now); e != nil {
		t.Fatal(e)
	}
	if hits.Load() != 4 {
		t.Fatalf("bounded auto refresh fetched %d want4", hits.Load())
	}

	if e := p.refreshDue(context.Background(), now); e != nil {
		t.Fatal(e)
	}
	if hits.Load() != 7 {
		t.Fatalf("starved backlog hits %d want7", hits.Load())
	}
	got, _ := s.subscription("owner", claim.ID)
	if len(got.Episodes) != 2 {
		t.Fatal("expired lease did not recover/merge on restart")
	}
	if e := s.finishFeed(claim, podcastFeedResult{}, time.Now()); e == nil {
		t.Fatal("old claim published")
	}
	if jobs, _ := s.list("owner"); len(jobs) != 0 {
		t.Fatal("automatic discovery created jobs")
	}
}

func TestPodcastRefreshRejectsUnsolicited304(t *testing.T) {
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(304) })
	s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	now := time.Now().Add(-time.Hour)
	sub, _ := s.saveSubscription("owner", "", podcastDiscovery{URL: "http://fixture.example/feed", Episodes: []podcastEpisode{{ID: "a", URL: "http://fixture.example/a.mp3"}}}, now)
	p := podcastService{store: s, sourceFetcher: &f}
	if _, e := p.refreshFeed(context.Background(), "owner", sub.ID, time.Now()); e == nil {
		t.Fatal("unsolicited 304 advanced success without a validator")
	}
	got, _ := s.subscription("owner", sub.ID)
	if !got.RefreshedAt.Equal(sub.RefreshedAt) {
		t.Fatal("failed refresh advanced watermark")
	}
}

func forceFeedDue(t *testing.T, s *podcastStore, id string) {
	t.Helper()
	if e := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for i := range d.Subscriptions {
			if d.Subscriptions[i].ID == id {
				d.Subscriptions[i].NextRefresh = time.Now().Add(-time.Hour)
				d.Subscriptions[i].CooldownUntil = time.Time{}
			}
		}
		return s.write(d)
	}); e != nil {
		t.Fatal(e)
	}
}
func storedFeed(t *testing.T, s *podcastStore, id string) podcastStoredSubscription {
	t.Helper()
	var out podcastStoredSubscription
	e := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for _, sub := range d.Subscriptions {
			if sub.ID == id {
				out = sub
				return nil
			}
		}
		return errPodcastNotFound
	})
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func TestPodcastRefreshConditionalFailureAndRetryAfter(t *testing.T) {
	var status atomic.Int32
	status.Store(200)
	var conditional atomic.Bool
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		conditional.Store(r.Header.Get("If-None-Match") == `"version-1"` && r.Header.Get("If-Modified-Since") == "Mon, 02 Nov 2026 12:00:00 GMT")
		w.Header().Set("ETag", `"version-1"`)
		w.Header().Set("Last-Modified", "Mon, 02 Nov 2026 12:00:00 GMT")
		code := int(status.Load())
		if code == 429 {
			w.Header().Set("Retry-After", "3600")
		}
		if code != 200 {
			w.WriteHeader(code)
			return
		}
		fmt.Fprint(w, `<rss><channel><item><guid>a</guid><enclosure url="/a.mp3"/></item></channel></rss>`)
	})
	s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	p := podcastService{store: s, sourceFetcher: &f}
	sub, e := p.subscribe(context.Background(), "owner", "http://fixture.example/feed")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.refreshFeed(context.Background(), "owner", sub.ID, time.Now()); e != nil {
		t.Fatal(e)
	}
	success := storedFeed(t, s, sub.ID)
	if success.ETag != `"version-1"` {
		t.Fatal("validator not durable")
	}
	s, _ = openPodcastStore(s.lock.path)
	p.store = s
	forceFeedDue(t, s, sub.ID)
	status.Store(304)
	if _, e = p.refreshFeed(context.Background(), "owner", sub.ID, time.Now()); e != nil {
		t.Fatal(e)
	}
	after304 := storedFeed(t, s, sub.ID)
	if !conditional.Load() || !after304.RefreshedAt.After(success.RefreshedAt) || len(after304.Episodes) != 1 || after304.Failures != 0 {
		t.Fatal("conditional/restart 304 failed")
	}
	forceFeedDue(t, s, sub.ID)
	status.Store(429)
	before := time.Now()
	if _, e = p.refreshFeed(context.Background(), "owner", sub.ID, time.Now()); e == nil {
		t.Fatal("429 accepted")
	}
	failed := storedFeed(t, s, sub.ID)
	if failed.NextRefresh.Before(before.Add(time.Hour)) || failed.Failures != 1 || failed.RefreshError == "" || !failed.RefreshedAt.Equal(after304.RefreshedAt) {
		t.Fatal("Retry-After/watermark not retained")
	}
	// Neither manual nor automatic may bypass publisher cooldown.
	if state, e := p.refreshFeed(context.Background(), "owner", sub.ID, time.Now()); e != nil || state != "cooldown" {
		t.Fatal(state, e)
	}
	due, _ := s.dueFeeds(time.Now(), 4)
	if len(due) != 0 {
		t.Fatal("429 remains due")
	}
	if len(failed.Episodes) != 1 {
		t.Fatal("429 cleared saved rows")
	}
	if got := podcastRetryAfter("Mon, 30 Nov 2026 12:00:00 GMT", time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)); got.IsZero() {
		t.Fatal("date Retry-After ignored")
	}
}

func TestPodcastRefreshParseTimeoutAndWriteFailureKeepSuccess(t *testing.T) {
	for _, mode := range []string{"parse", "timeout", "write"} {
		t.Run(mode, func(t *testing.T) {
			entered, release := make(chan struct{}), make(chan struct{})
			f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
				if mode == "parse" {
					fmt.Fprint(w, "<rss><broken>")
					return
				}
				close(entered)
				<-release
				fmt.Fprint(w, `<rss><channel><item><guid>b</guid><enclosure url="/b.mp3"/></item></channel></rss>`)
			})
			s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
			sub, _ := s.saveSubscription("owner", "", podcastDiscovery{URL: "http://fixture.example/feed", Episodes: []podcastEpisode{{ID: "a", URL: "http://fixture.example/a.mp3"}}}, time.Now().Add(-time.Hour))
			p := podcastService{store: s, sourceFetcher: &f}
			ctx, cancel := context.WithCancel(context.Background())
			if mode == "timeout" {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
			}
			defer cancel()
			done := make(chan error, 1)
			go func() { _, e := p.refreshFeed(ctx, "owner", sub.ID, time.Now()); done <- e }()
			if mode != "parse" {
				<-entered
				if mode == "timeout" {
					<-ctx.Done()
				} else {
					// Reads and the existing sidecar lock still work; CreateTemp
					// in the actual atomic write must fail without changing bytes.
					if e := os.Chmod(filepath.Dir(s.lock.path), 0500); e != nil {
						t.Fatal(e)
					}
					defer os.Chmod(filepath.Dir(s.lock.path), 0700)
				}
				close(release)
			}
			if e := <-done; e == nil {
				t.Fatal("failure reported success")
			}
			if mode == "write" {
				if e := os.Chmod(filepath.Dir(s.lock.path), 0700); e != nil {
					t.Fatal(e)
				}
			}
			got := storedFeed(t, s, sub.ID)
			if !got.RefreshedAt.Equal(sub.RefreshedAt) || len(got.Episodes) != 1 {
				t.Fatal("failure cleared rows/advanced watermark")
			}
		})
	}
}

func TestPodcastRefreshUnsubscribeResubscribeFencesPublication(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		fmt.Fprint(w, `<rss><channel><title>Late</title><item><guid>late</guid><enclosure url="/late.mp3"/></item></channel></rss>`)
	})
	s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	found := podcastDiscovery{URL: "http://fixture.example/feed", Title: "Original", Episodes: []podcastEpisode{{ID: "a", URL: "http://fixture.example/a.mp3"}}}
	sub, _ := s.saveSubscription("owner", "", found, time.Now())
	p := podcastService{store: s, sourceFetcher: &f}
	done := make(chan error, 1)
	go func() { _, e := p.refreshFeed(context.Background(), "owner", sub.ID, time.Now()); done <- e }()
	<-entered
	if e := s.removeSubscription("owner", sub.ID); e != nil {
		t.Fatal(e)
	}
	replacement, e := s.saveSubscription("owner", "", found, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	close(release)
	if e := <-done; e != errPodcastNotFound {
		t.Fatal("late publish", e)
	}
	got, _ := s.subscription("owner", replacement.ID)
	if got.Title != "Original" || len(got.Episodes) != 1 || replacement.ID == sub.ID {
		t.Fatal("resubscription polluted")
	}
}

func TestPodcastRefreshAuthCSRFOwnerFences(t *testing.T) {
	cfg := &serverConfig{authPath: filepath.Join(t.TempDir(), "auth.json"), historyPath: filepath.Join(t.TempDir(), "history.json")}
	if _, e := newHandler(cfg); e != nil {
		t.Fatal(e)
	}
	native, session, _ := cfg.auth.store.create("owner", time.Now())
	foreign, _, _ := cfg.auth.store.create("other", time.Now())
	browser, _ := cfg.auth.store.createBrowser(native, session.UserID, time.Now())
	s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	sub, _ := s.saveSubscription(session.UserID, "", podcastDiscovery{URL: "http://fixture.example/feed", Episodes: []podcastEpisode{{ID: "a", URL: "http://fixture.example/a.mp3"}}}, time.Now())
	var hits atomic.Int32
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, `<rss><channel><item><guid>b</guid><enclosure url="/b.mp3"/></item></channel></rss>`)
	})
	p := podcastService{cfg: cfg, store: s, sourceFetcher: &f}
	for _, tc := range []struct {
		name, token, csrf, origin, path string
		cookie                          bool
		want                            int
	}{
		{name: "guest", path: "/refresh", want: 401},
		{name: "foreign feed", token: foreign, path: "/" + sub.ID + "/refresh", want: 404},
		{name: "foreign bulk", token: foreign, path: "/refresh", want: 200},
		{name: "missing csrf", cookie: true, origin: newBrowserAuth(cfg).origin, path: "/refresh", want: 403},
		{name: "foreign origin", cookie: true, origin: "https://evil.example", csrf: browserCSRF(browser), path: "/refresh", want: 403},
		{name: "browser bearer bypass", token: browser, path: "/refresh", want: 401},
		{name: "native no provider", token: native, path: "/refresh", want: 200},
		{name: "browser accepted coalesced", cookie: true, origin: newBrowserAuth(cfg).origin, csrf: browserCSRF(browser), path: "/refresh", want: 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/v1/podcasts/subscriptions"+tc.path, strings.NewReader(`{}`))
			if tc.token != "" {
				r.Header.Set("Authorization", "Bearer "+tc.token)
			}
			if tc.cookie {
				r.AddCookie(&http.Cookie{Name: browserCookie, Value: browser})
				r.Header.Set("Origin", tc.origin)
				r.Header.Set("X-CSRF-Token", tc.csrf)
			}
			w := httptest.NewRecorder()
			p.handle(w, r)
			if w.Code != tc.want {
				t.Fatalf("got %d want%d", w.Code, tc.want)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("missing no-store")
			}
		})
	}
	if hits.Load() != 1 {
		t.Fatalf("unauthorized or cooldown requests fetched: %d", hits.Load())
	}
	if jobs, _ := s.list(session.UserID); len(jobs) != 0 {
		t.Fatal("auth discovery created jobs")
	}
}

func TestPodcastRefreshActualProcessRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	for _, phase := range []string{"claim", "recover"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPodcastRefreshProcessHelper$", "-test.count=1")
		cmd.Env = append(os.Environ(), "KM002_RESTART_PATH="+path, "KM002_RESTART_PHASE="+phase)
		if output, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("restart phase %s: %v %s", phase, e, output)
		}
	}
	s, _ := openPodcastStore(path)
	subs, e := s.subscriptions("owner")
	if e != nil || len(subs) != 1 || len(subs[0].Episodes) != 2 {
		t.Fatal("actual process restart did not recover", e)
	}
}
func TestPodcastRefreshProcessHelper(t *testing.T) {
	path := os.Getenv("KM002_RESTART_PATH")
	if path == "" {
		t.Skip("subprocess helper")
	}
	s, e := openPodcastStore(path)
	if e != nil {
		t.Fatal(e)
	}
	if os.Getenv("KM002_RESTART_PHASE") == "claim" {
		sub, e := s.saveSubscription("owner", "", podcastDiscovery{URL: "http://fixture.example/feed", Episodes: []podcastEpisode{{ID: "old", URL: "http://fixture.example/old.mp3"}}}, time.Now().Add(-2*time.Hour))
		if e != nil {
			t.Fatal(e)
		}
		if _, state, e := s.claimFeed("owner", sub.ID, time.Now().Add(-time.Minute), true); e != nil || state != "claimed" {
			t.Fatal("claim", state, e)
		}
		return // Process exits with a durable abandoned lease.
	}
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<rss><channel><item><guid>new</guid><enclosure url="/new.mp3"/></item></channel></rss>`)
	})
	p := podcastService{store: s, sourceFetcher: &f}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { p.runFeedScheduler(ctx); close(done) }()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		subs, _ := s.subscriptions("owner")
		if len(subs) == 1 && len(subs[0].Episodes) == 2 {
			cancel()
			<-done
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	t.Fatal("scheduler failed to recover after actual restart")
}

func TestPodcastRefreshUsesSubscribeValidatorsImmediately(t *testing.T) {
	var hits atomic.Int32
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) > 1 {
			if r.Header.Get("If-None-Match") != `"initial"` {
				t.Error("initial subscribe validator lost")
			}
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", `"initial"`)
		fmt.Fprint(w, `<rss><channel><item><guid>a</guid><enclosure url="/a.mp3"/></item></channel></rss>`)
	})
	s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	p := podcastService{store: s, sourceFetcher: &f}
	sub, e := p.subscribe(context.Background(), "owner", "http://fixture.example/feed")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = p.refreshFeed(context.Background(), "owner", sub.ID, time.Now()); e != nil {
		t.Fatal(e)
	}
}

func TestPodcastRefreshBackoffBoundAndUnchangedBudgets(t *testing.T) {
	s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	sub, _ := s.saveSubscription("owner", "", podcastDiscovery{URL: "http://fixture.example/feed", Episodes: []podcastEpisode{{ID: "a", URL: "http://fixture.example/a.mp3"}}}, time.Now())
	for i := 0; i < 12; i++ {
		forceFeedDue(t, s, sub.ID)
		now := time.Now()
		claim, state, e := s.claimFeed("owner", sub.ID, now, false)
		if e != nil || state != "claimed" {
			t.Fatal(state, e)
		}
		if e = s.finishFeed(claim, podcastFeedResult{err: fmt.Errorf("synthetic failure")}, now); e != nil {
			t.Fatal(e)
		}
		got := storedFeed(t, s, sub.ID)
		if got.Failures > 10 || got.NextRefresh.After(now.Add(6*time.Hour)) || !got.RefreshedAt.Equal(sub.RefreshedAt) {
			t.Fatal("unbounded backoff or false success")
		}
	}
	e := s.lock.locked(func() error {
		d, e := s.read()
		if e == nil && (len(d.Jobs) != 0 || len(d.Budgets) != 0) {
			t.Fatal("discovery touched pipeline/budgets")
		}
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestPodcastRefreshQueuedBatchGetsFreshLease(t *testing.T) {
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<rss><channel><item><guid>new</guid><enclosure url="/new.mp3"/></item></channel></rss>`)
	})
	s, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	sub, _ := s.saveSubscription("owner", "", podcastDiscovery{URL: "http://fixture.example/feed", Episodes: []podcastEpisode{{ID: "old", URL: "http://fixture.example/old.mp3"}}}, time.Now().Add(-2*time.Hour))
	p := podcastService{store: s, sourceFetcher: &f}
	// Due selection can precede execution (e.g. queued behind slow publishers).
	if e := p.refreshDue(context.Background(), time.Now().Add(-time.Minute)); e != nil {
		t.Fatal(e)
	}
	got, _ := s.subscription("owner", sub.ID)
	if len(got.Episodes) != 2 {
		t.Fatal("claim lease aged while waiting for a network slot")
	}
}

func TestPodcastRefreshSchedulerLifecycle(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
	p, e := newPodcasts(cfg)
	if e != nil {
		t.Fatal(e)
	}
	if p.feedRunning.Load() {
		t.Fatal("handler-only constructor leaked scheduler")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg.podcastFeedContext = ctx
	p, e = newPodcasts(cfg)
	if e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(time.Second)
	for !p.feedRunning.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !p.feedRunning.Load() {
		t.Fatal("server lifecycle did not start scheduler")
	}
	cancel()
	deadline = time.Now().Add(time.Second)
	for p.feedRunning.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if p.feedRunning.Load() {
		t.Fatal("canceled server lifecycle leaked scheduler")
	}
}
