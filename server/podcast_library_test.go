package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func libraryFixture(t *testing.T, jobs int) (http.Handler, *podcastStore, string) {
	t.Helper()
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json"), authPath: filepath.Join(t.TempDir(), "auth.json")}
	h, e := newHandler(cfg)
	if e != nil {
		t.Fatal(e)
	}
	token, session, e := cfg.auth.store.create("owner", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	store, e := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	if e != nil {
		t.Fatal(e)
	}
	d := podcastData{Budgets: map[string]podcastBudget{}}
	at := time.Unix(1700000000, 0).UTC()
	for i := range jobs {
		id := "job-" + string(rune('a'+i))
		d.Jobs = append(d.Jobs, podcastStoredJob{Owner: session.UserID, podcastJob: podcastJob{
			ID: id, State: "completed", SourceLanguage: "de", TargetLanguage: "ru", RecoveryPolicy: 1, CreatedAt: at.Add(time.Duration(i/2) * time.Hour), // pairs tie
			Segments: []podcastSegment{{End: 1, Text: "Geheimer Satz.", Translation: "Перевод."}, {Start: 1, End: 2, Text: "Offen."}},
			Summary:  &podcastSummary{State: "completed", Result: &learningResult{}},
		}})
	}
	d.Jobs = append(d.Jobs, podcastStoredJob{Owner: "someone-else", podcastJob: podcastJob{ID: "foreign", State: "completed", RecoveryPolicy: 1, CreatedAt: at}})
	if e := store.write(d); e != nil {
		t.Fatal(e)
	}
	return h, store, token
}

func libraryGet(h http.Handler, path, token, view string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("Authorization", "Bearer "+token)
	if view != "" {
		r.Header.Set("X-Podcast-View", view)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestPodcastLibrarySummaryViewOmitsTranscriptsOnlyWhenRequested(t *testing.T) {
	h, _, token := libraryFixture(t, 1)
	full := libraryGet(h, "/v1/podcasts", token, "")
	if full.Code != 200 || !strings.Contains(full.Body.String(), "Geheimer Satz.") || !strings.Contains(full.Body.String(), `"transcript_units"`) {
		t.Fatalf("released clients lost transcripts: %d %s", full.Code, full.Body)
	}
	lean := libraryGet(h, "/v1/podcasts", token, "summary")
	body := lean.Body.String()
	for _, private := range []string{"Geheimer", `"segments"`, `"transcript_units"`, `"result"`, "foreign", "next_cursor"} {
		if strings.Contains(body, private) {
			t.Fatalf("summary view contains %s: %s", private, body)
		}
	}
	for _, want := range []string{`"recognized_segments":2`, `"translated_segments":1`, `"summary":{"state":"completed"}`, `"limits"`, `"worker_available":false`} {
		if !strings.Contains(body, want) {
			t.Fatalf("summary view lacks %s: %s", want, body)
		}
	}
	// The lean view must not have stripped the shared cached store.
	if w := libraryGet(h, "/v1/podcasts/job-a", token, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Geheimer Satz.") || !strings.Contains(w.Body.String(), `"transcript_units"`) {
		t.Fatalf("detail incomplete: %d %s", w.Code, w.Body)
	}
}

func TestPodcastLibraryPagesAreCompleteAndStable(t *testing.T) {
	h, store, token := libraryFixture(t, 7)
	var got []string
	cursor := ""
	for page := 0; ; page++ {
		if page > 5 {
			t.Fatal("paging does not end")
		}
		w := libraryGet(h, "/v1/podcasts?limit=3&cursor="+cursor, token, "summary")
		var v struct {
			Items []struct{ ID string }
			Next  string `json:"next_cursor"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		for _, j := range v.Items {
			got = append(got, j.ID)
		}
		if page == 0 {
			// Deleting the row a cursor points at must not break the next page.
			if e := store.lock.locked(func() error {
				d, e := store.read()
				if e != nil {
					return e
				}
				keep := d.Jobs[:0]
				for _, j := range d.Jobs {
					if j.ID != got[len(got)-1] {
						keep = append(keep, j)
					}
				}
				d.Jobs = keep
				return store.write(d)
			}); e != nil {
				t.Fatal(e)
			}
		}
		if cursor = v.Next; cursor == "" {
			break
		}
	}
	if strings.Join(got, " ") != "job-g job-e job-f job-c job-d job-a job-b" {
		t.Fatalf("pages: %v", got)
	}
	for _, q := range []string{"limit=0", "limit=51", "limit=x", "cursor=x", "cursor=1.", "cursor=x.job-a"} {
		if w := libraryGet(h, "/v1/podcasts?"+q, token, "summary"); w.Code != 400 {
			t.Fatalf("%s: %d", q, w.Code)
		}
	}
}

func TestPodcastStoreViewFollowsReplacement(t *testing.T) {
	_, store, _ := libraryFixture(t, 1)
	owner := ""
	_ = store.lock.locked(func() error { d, e := store.view(); owner = d.Jobs[0].Owner; return e })
	if jobs, e := store.list(owner); e != nil || len(jobs) != 1 || store.viewInfo == nil {
		t.Fatalf("%v %v", jobs, e)
	}
	// Another store instance (or process) replaces the file.
	other, e := openPodcastStore(store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = other.mutate(owner, "job-a", "delete", time.Now()); e != nil {
		t.Fatal(e)
	}
	if jobs, e := store.list(owner); e != nil || len(jobs) != 0 {
		t.Fatalf("stale view: %v %v", jobs, e)
	}
	if e := os.WriteFile(store.lock.path, []byte("{broken"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := store.list(owner); e == nil {
		t.Fatal("corrupt store hidden by cached view")
	}
}

func TestPodcastWorkerHintNeverHoldsLibrary(t *testing.T) {
	var calls atomic.Int32
	hold := make(chan struct{})
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) > 1 {
			<-hold
		}
		_, _ = w.Write([]byte(`{"version":1,"ready":true,"capacity":1}`))
	}))
	defer worker.Close()
	defer close(hold)
	p := &podcastService{remote: &podcastRemote{endpoint: worker.URL, token: "synthetic", http: worker.Client()}}
	if p.workerAvailable() || calls.Load() != 0 {
		t.Fatal("stopped service reported available")
	}
	p.running.Store(true)
	if !p.workerAvailable() || !p.workerAvailable() || calls.Load() != 1 {
		t.Fatalf("fresh answer not reused: %d", calls.Load())
	}
	p.probe.mu.Lock()
	p.probe.at = time.Now().Add(-time.Minute)
	p.probe.mu.Unlock()
	start := time.Now()
	if !p.workerAvailable() || !p.workerAvailable() {
		t.Fatal("slow worker lost its last known state")
	}
	if took := time.Since(start); took > 2*time.Second || calls.Load() != 2 {
		t.Fatalf("library held for %v with %d probes", took, calls.Load())
	}
}
