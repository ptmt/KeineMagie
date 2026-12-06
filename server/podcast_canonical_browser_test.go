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
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Full production router + static allowlist + browser cookie/CSRF. Only the
// provider transport and an explicit one-shot readback fault are synthetic.
func TestCanonicalTranscriptBrowserFixture(t *testing.T) {
	ready := os.Getenv("CANONICAL_BROWSER_READY")
	if ready == "" {
		t.Skip("opt-in disposable loopback browser fixture")
	}
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	os.WriteFile(key, []byte(strings.Repeat("k", 32)), 0600)
	t.Setenv("PROVIDER_KEY_FILE", key)
	srv := httptest.NewUnstartedServer(nil)
	t.Setenv("WEB_ORIGIN", "https://"+srv.Listener.Addr().String())
	defer srv.Close()
	cfg := &serverConfig{authPath: filepath.Join(dir, "auth.json"), historyPath: filepath.Join(dir, "history.json")}
	var calls atomic.Int32
	cfg.httpClient = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		text := `{"models":[{"slug":"synthetic","visibility":"list"}]}`
		if !strings.Contains(r.URL.Path, "models") {
			var req struct {
				Input []struct {
					Content string `json:"content"`
				} `json:"input"`
			}
			if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
				t.Error(e)
				return nil, io.ErrUnexpectedEOF
			}
			var input struct {
				Segments []struct {
					ID   string `json:"id"`
					Text string `json:"text"`
				} `json:"segments"`
			}
			if len(req.Input) != 1 || json.Unmarshal([]byte(req.Input[0].Content), &input) != nil || len(input.Segments) != 2 {
				t.Error("provider did not receive two full sentences")
				return nil, io.ErrUnexpectedEOF
			}
			for _, s := range input.Segments {
				if !strings.HasPrefix(s.ID, "cs1_") || !canonicalSentenceEnd(s.Text) {
					t.Error("noncanonical dispatch before fake provider")
				}
			}
			calls.Add(1)
			out := []map[string]string{}
			for i := len(input.Segments) - 1; i >= 0; i-- {
				s := input.Segments[i]
				out = append(out, map[string]string{"id": s.ID, "text": "Synthetic translation " + fmt.Sprint(i) + "."})
			}
			b, _ := json.Marshal(map[string]any{"segments": out})
			text = accountTranslationSSE(string(b), true, "response.completed")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(text))}, nil
	})}
	production, e := newHandler(cfg)
	if e != nil {
		t.Fatal(e)
	}
	token, session, e := cfg.auth.store.create("canonical-synthetic", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	browser, e := cfg.auth.store.createBrowser(token, session.UserID, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if e = cfg.provider.save(session.UserID, providerCredential{AccessToken: "synthetic", Expires: time.Now().Add(time.Hour)}); e != nil {
		t.Fatal(e)
	}
	s, e := openPodcastStore(filepath.Join(dir, "podcasts", "jobs.json"))
	if e != nil {
		t.Fatal(e)
	}
	old, e := s.create(session.UserID, "https://example.invalid/old.mp3", "de", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	old, e = s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	old.SegmentationVersion = ""
	old.Title = "Synthetic legacy view"
	old.State = "completed"
	old.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Legacy 😀 é", Translation: "Legacy translated"}, {Start: 1, End: 2, Text: "Echo Echo.", Translation: "Second translated."}}
	for i := 2; i < 205; i++ {
		old.Segments = append(old.Segments, podcastSegment{Start: float64(i * 3), End: float64(i*3 + 2), Text: fmt.Sprintf("Saved sentence %d.", i), Translation: fmt.Sprintf("Saved translation %d.", i)})
	}
	old.Segments[99].Text = "Across"
	old.Segments[100].Text = "boundary 😀 Café."
	old.Segments[100].Start = old.Segments[99].End
	if e = s.update(old); e != nil {
		t.Fatal(e)
	}
	// Preexisting mixed mark plus an old citation: neither is migrated.
	_, e = cfg.passageTransaction(old.Owner, old.ID, func(d *learningData, j podcastJob) error {
		d.Passages = append(d.Passages, learningPassage{JobID: j.ID, SegmentID: 0, Quote: j.Segments[0].Text})
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	fresh, e := s.create(session.UserID, "https://example.invalid/new.mp3", "de", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	fresh, e = s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	fresh.SegmentationVersion = canonicalVersion
	fresh.Title = "Synthetic canonical source"
	fresh.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Dr."}, {Start: 1, End: 2, Text: "Ada sieht 3.14"}, {Start: 2, End: 3, Text: "Sterne 😀 é."}, {Start: 3, End: 4, Text: "Weiter geht es."}}
	p := &podcastService{cfg: cfg, store: s}
	if e = p.finishImportTranscript(context.Background(), &fresh); e != nil {
		t.Fatal(e)
	}
	fresh.State = "completed"
	if e = s.update(fresh); e != nil {
		t.Fatal(e)
	}
	rawJob, e := s.episode(session.UserID, "https://example.invalid/raw.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	if e != nil {
		t.Fatal(e)
	}
	rawJob, e = s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	rawJob.Title = "Synthetic raw recognition"
	rawJob.State = "failed"
	rawJob.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Tiny"}, {Start: 1, End: 2, Text: "sentence."}}
	if e = s.update(rawJob); e != nil {
		t.Fatal(e)
	}
	var failRead atomic.Bool
	done := make(chan struct{})
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/__fixture/fail-read":
			failRead.Store(true)
			writeJSON(w, 200, map[string]bool{"armed": true})
			return
		case "/__fixture/stop":
			select {
			case <-done:
			default:
				close(done)
			}
			writeJSON(w, 200, map[string]int32{"synthetic_calls": calls.Load()})
			return
		}
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/v1/podcasts/") && !strings.Contains(r.URL.Path, "/episodes/") && failRead.Swap(false) {
			writeError(w, 503, "synthetic readback fault")
			return
		}
		production.ServeHTTP(w, r)
	})
	srv.StartTLS()
	info := map[string]any{"raw_id": rawJob.ID, "raw_path": "/podcasts/episodes/raw-" + sessionHash(rawJob.ID)[:12], "url": srv.URL, "cookie": browser, "cookie_name": browserCookie, "legacy_id": old.ID, "canonical_id": fresh.ID, "legacy_path": "/podcasts/episodes/legacy-" + sessionHash(old.ID)[:12], "canonical_path": "/podcasts/episodes/canonical-" + sessionHash(fresh.ID)[:12]}
	b, _ := json.Marshal(info)
	if e = os.WriteFile(ready, b, 0600); e != nil {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-time.After(8 * time.Minute):
		t.Fatal("browser fixture timeout")
	}
	if calls.Load() != 1 {
		t.Fatal("unexpected paid-plan fixture dispatch count")
	}
	if _, e = openPodcastStore(s.lock.path); e != nil {
		t.Fatal(e)
	}
	t.Log("production router, static allowlist, cookie/CSRF; synthetic transport received exactly two canonical source IDs before dispatch; one translation call")
}
