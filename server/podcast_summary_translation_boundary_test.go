package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// Synthetic reconstruction of the retained 1582/0 job: one valid summary
// checkpoint, a received/rejected next leaf, then a definite translation retry.
func kribbelBoundaryFixture(t *testing.T, code string) (*podcastService, podcastJob, *int) {
	p, j, calls := summaryWorkerFixture(t)
	j.Segments = nil
	for i := 0; i < 1582; i++ {
		j.Segments = append(j.Segments, podcastSegment{Start: float64(i * 2), End: float64(i*2 + 1), Text: "Wir lernen gemeinsam. " + strings.Repeat("Quelle ", 9)})
	}
	result, err := learningDecodeResult(`{"narrative":[{"text":"Gemeinsam.","citations":[{"segment_id":0,"quote":"lernen gemeinsam"}]}],"topics":[{"title":"Gemeinsam","key_points":[{"text":"Gemeinsam.","citations":[{"segment_id":0,"quote":"lernen gemeinsam"}]}]}],"recommendations":[]}`, j, map[int]bool{0: true}, learningProfile{CEFR: "unknown"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	j.Resume = &podcastResume{Complete: true}
	j.RecoveryPolicy = 1
	j.RecoveryAttempts = 1
	j.RecoveryAt = time.Now().Add(-time.Minute)
	j.Summary = &podcastSummary{State: "attention", ErrorCode: code, TranscriptHash: podcastTranscriptHash(j)}
	j.SummaryWork = &podcastSummaryWork{Attempted: true, Steps: []learningResult{result}, Responses: []podcastSummaryResponse{
		{Step: 0, Stage: "leaf", Model: "synthetic", ReceivedAt: time.Now().Add(-time.Minute), OutputDigest: strings.Repeat("a", 64), OutputBytes: 3879, Reason: "valid"},
		{Step: 1, Stage: "leaf", Model: "synthetic", ReceivedAt: time.Now(), OutputDigest: strings.Repeat("b", 64), OutputBytes: 4992, Reason: "citation"}}}
	if err = p.store.update(j); err != nil {
		t.Fatal(err)
	}
	return p, j, calls
}

func TestSummaryRejectedLeafDoesNotStrandAdmittedTranslation(t *testing.T) {
	for _, code := range []string{"summary_invalid_output", "summary_outcome_unknown"} {
		t.Run(code, func(t *testing.T) {
			p, j, calls := kribbelBoundaryFixture(t, code)
			workHash := learningDigest(j.SummaryWork)
			sourceHash := podcastTranscriptHash(j)
			j.State = "failed"
			j.ErrorCode = code
			if err := p.store.update(j); err != nil {
				t.Fatal(err)
			}
			token, session, err := p.cfg.auth.store.create("learner", time.Now())
			if err != nil || session.UserID != j.Owner {
				t.Fatal("fixture owner")
			}
			p.running.Store(true)
			p.remote = &podcastRemote{endpoint: "http://fixture.invalid", http: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"version":1,"ready":true,"capacity":1}`))}, nil
			})}}
			request := func(method, path string) *httptest.ResponseRecorder {
				r := httptest.NewRequest(method, path, nil)
				r.Header.Set("Authorization", "Bearer "+token)
				w := httptest.NewRecorder()
				p.handle(w, r)
				return w
			}
			before, _ := os.ReadFile(p.store.lock.path)
			if err = p.store.recoverInterrupted(time.Now()); err != nil {
				t.Fatal(err)
			}
			if untouched, err := p.store.claim(time.Now().Add(time.Hour)); err != nil || untouched.ID != "" {
				t.Fatal("terminal record auto-restarted")
			}
			if w := request("GET", "/v1/podcasts/"+j.ID); w.Code != 200 {
				t.Fatal("GET", w.Code)
			}
			after, _ := os.ReadFile(p.store.lock.path)
			if string(before) != string(after) || *calls != 0 {
				t.Fatal("read/startup mutated or submitted")
			}
			if w := request("POST", "/v1/podcasts/"+j.ID+"/retry"); w.Code != 200 {
				t.Fatal("explicit retry", w.Code)
			}
			reopened, err := openPodcastStore(p.store.lock.path)
			if err != nil {
				t.Fatal(err)
			}
			p.store = reopened
			if err = p.store.recoverInterrupted(time.Now()); err != nil {
				t.Fatal(err)
			}
			next, err := p.store.claim(time.Now().Add(time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			if next.ID == "" {
				t.Fatal("known rejected summary stranded independently admitted translation")
			}
			p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/v1/models" {
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"models":[{"slug":"gpt-4o","visibility":"list"}]}`)), Header: http.Header{}}, nil
				}
				*calls++
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(podcastFixtureTranslationSSE(r))), Header: http.Header{}}, nil
			})
			p.process(context.Background(), next)
			if w := request("GET", "/v1/podcasts/"+j.ID); w.Code != 200 || !strings.Contains(w.Body.String(), `"error_code":"summary_invalid_output"`) {
				t.Fatal("GET lost known failure")
			}
			rows, err := p.store.list(j.Owner)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				if row.ID != j.ID {
					continue
				}
				if row.State != "completed" || row.Summary.ErrorCode != "summary_invalid_output" || learningDigest(row.SummaryWork) != workHash || podcastTranscriptHash(row) != sourceHash {
					t.Fatalf("boundary failed state=%s summary=%s retained=%t", row.State, row.Summary.ErrorCode, learningDigest(row.SummaryWork) == workHash)
				}
				for _, s := range row.Segments {
					if s.Translation == "" {
						t.Fatal("missing translation")
					}
				}
			}
			batches, _ := podcastTranslationBatches(j.Segments)
			if *calls != len(batches) {
				t.Fatalf("unexpected summary resend: calls=%d translation batches=%d", *calls, len(batches))
			}
		})
	}
}
