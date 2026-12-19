package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// Overlay this file into server/ for the opt-in native model integration test.
func TestNativeFinalReduction(t *testing.T) {
	p, auth, owner, calls := batchFixtureWithSetup(t, true, false, historicalShape)
	n := time.Unix(100000, 0).UTC()
	j := podcastJob{ID: "synthetic-final-reduction", Owner: owner, URL: "https://example.org/double", SourceLanguage: "de", TargetLanguage: "ru", CreatedAt: n, UpdatedAt: n.Add(time.Hour), SegmentationVersion: canonicalVersion}
	for i := range 1009 {
		j.Segments = append(j.Segments, podcastSegment{Start: float64(i * 2), End: float64(i*2 + 1), Text: strings.Repeat("B", 29) + "."})
	}
	if err := canonicalizePodcast(&j); err != nil {
		t.Fatal(err)
	}
	j.RecoveryPolicy, j.TranslationPending, j.State, j.ErrorCode = 1, true, "failed", "provider_outcome_uncertain"
	j.Attempts, j.Progress = 1, 50
	j.Summary = &podcastSummary{State: "completed", TranscriptHash: podcastTranscriptHash(j)}
	row := inertWithSummary(t, j)
	w := row.SummaryWork
	last := len(w.Steps) - 1
	if w.Responses[last].Stage != "reduction" {
		t.Fatal("expected reduction")
	}
	w.Steps, w.Responses, w.Attempted = w.Steps[:last], w.Responses[:last], true
	row.Summary.State, row.Summary.ErrorCode, row.Summary.Result = "attention", "summary_outcome_unknown", nil
	d := podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}}
	if err := p.store.write(d); err != nil {
		t.Fatal(err)
	}
	if finalReductionToken(d, storedPodcast(row)) == "" {
		t.Fatal("not eligible")
	}
	old := p.cfg.provider.client.Transport
	p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return old.RoundTrip(r)
		}
		*calls = append(*calls, nil)
		var req struct{ Input []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Input) == 0 {
			return nil, io.ErrUnexpectedEOF
		}
		text := summarySyntheticForContent(t, req.Input[0].Content)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(accountTranslationSSE(text, true, "response.completed"))), Header: make(http.Header)}, nil
	})
	var mu sync.Mutex
	gets, posts := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer synthetic" {
			w.WriteHeader(401)
			return
		}
		r.Header.Set("Authorization", "Bearer "+auth)
		if r.URL.Path == "/v1/learning/episodes/"+row.ID+"/summary" {
			if r.Method == "GET" {
				gets++
				p.cfg.handleLearning(w, r)
				return
			}
			posts++
			if gets != 3 || posts != 1 || r.Method != "POST" {
				t.Error("unexpected write")
				w.WriteHeader(409)
				return
			}
			rec := httptest.NewRecorder()
			p.cfg.handleLearning(rec, r)
			if rec.Code != 202 {
				t.Error("admission", rec.Code)
				w.WriteHeader(rec.Code)
				return
			}
			job, err := p.store.claim(time.Now())
			if err != nil || job.ID != row.ID {
				t.Error("claim")
				w.WriteHeader(500)
				return
			}
			p.process(context.Background(), job)
			// Lose the acknowledgment after durable success. The only safe next step is GET.
			w.WriteHeader(503)
			return
		}
		if r.Method != "GET" || (r.URL.Path != "/v1/podcasts" && r.URL.Path != "/v1/podcasts/subscriptions") {
			t.Error("unexpected request")
			w.WriteHeader(403)
			return
		}
		p.handle(w, r)
	}))
	defer srv.Close()
	cmd := exec.Command("python3", "-c", `import test_connection_lifecycle as lifecycle; lifecycle.main(test_filter="finalReductionHTTP")`)
	cmd.Dir = "../native/ci"
	cmd.Env = append(os.Environ(), "KM_FINAL_LOOPBACK="+srv.URL)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	after, err := p.store.read()
	if err != nil || gets != 3 || posts != 1 || len(*calls) != 1 || learningDigest(after.Jobs[0].Segments) != learningDigest(row.Segments) || after.Jobs[0].Summary.State != "completed" {
		t.Fatal("incorrect dispatch or readback", gets, posts, len(*calls))
	}
}
