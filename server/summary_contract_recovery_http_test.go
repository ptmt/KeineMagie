package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The live receipt proves leaf/citation rejection, not which citation failed.
// Exercise both possible checks without inventing the discarded provider text.
// Wrong-quote is schema-conforming; wrong-segment deliberately violates the NEW
// enum as a defense-in-depth test (the old wire schema permitted that ID).
func TestSummaryContractRecoveryCitationRejectionHTTPPipeline(t *testing.T) {
	for _, mode := range []string{"wrong_quote", "wrong_segment"} {
		t.Run(mode, func(t *testing.T) {
			p, j, calls := summaryRejectedFixture(t)
			for width := 30; width < 100; width++ {
				j.Segments = make([]podcastSegment, 1848)
				for i := range j.Segments {
					j.Segments[i] = podcastSegment{Start: float64(i), End: float64(i + 1), Text: strings.Repeat("x", width) + " lernen gemeinsam", Translation: "Synthetic translation"}
				}
				plan, _, err := learningPlanBounded(j, 512)
				if err != nil {
					t.Fatal(err)
				}
				if len(plan) == 12 {
					break
				}
			}
			plan, _, err := learningPlanBounded(j, 512)
			if err != nil || len(plan) != 12 {
				t.Fatal("fixture plan")
			}
			j.Summary.TranscriptHash = podcastTranscriptHash(j)
			if err = p.store.lock.locked(func() error {
				d, e := p.store.read()
				if e != nil {
					return e
				}
				for i := range d.Jobs {
					if d.Jobs[i].ID == j.ID {
						d.Jobs[i].Segments = j.Segments
						d.Jobs[i].Summary = j.Summary
					}
				}
				return p.store.write(d)
			}); err != nil {
				t.Fatal(err)
			}
			source, previous := learningDigest(j.Segments), learningDigest(j.SummaryWork)
			oldSummary := learningDigest(j.Summary)
			original := p.cfg.provider.client.Transport
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				*calls++
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil || body["instructions"] != podcastSummaryInstructions {
					t.Error("not summary-only")
				}
				text := summarySyntheticText(0)
				if mode == "wrong_quote" {
					text = strings.ReplaceAll(text, "lernen gemeinsam", "not present in source")
				}
				if mode == "wrong_segment" {
					text = summarySyntheticText(1847)
				}
				event, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": text}}}}}})
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = w.Write([]byte("data: " + string(event) + "\n\n"))
			}))
			defer provider.Close()
			p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/v1/models" {
					return original.RoundTrip(r)
				}
				req, e := http.NewRequestWithContext(r.Context(), "POST", provider.URL, r.Body)
				if e != nil {
					return nil, e
				}
				return http.DefaultTransport.RoundTrip(req)
			})
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.cfg.podcastSummaryHTTP(w, r, j.Owner, j.ID) }))
			defer api.Close()
			request := func(method, body string) (int, map[string]any) {
				t.Helper()
				req, e := http.NewRequest(method, api.URL, strings.NewReader(body))
				if e != nil {
					t.Fatal(e)
				}
				resp, e := api.Client().Do(req)
				if e != nil {
					t.Fatal(e)
				}
				defer resp.Body.Close()
				b, e := io.ReadAll(resp.Body)
				if e != nil {
					t.Fatal(e)
				}
				var v map[string]any
				if json.Unmarshal(b, &v) != nil {
					t.Fatal("response JSON")
				}
				return resp.StatusCode, v
			}
			code, offer := request("GET", "")
			if code != 200 || offer["recovery_token"] == nil {
				t.Fatal("missing offer")
			}
			b, _ := json.Marshal(map[string]any{"recovery_token": offer["recovery_token"], "accept_additional_usage": true})
			code, _ = request("POST", string(b))
			if code != 202 {
				t.Fatal("admission", code)
			}
			p.store, err = openPodcastStore(p.store.lock.path)
			if err != nil {
				t.Fatal(err)
			}
			claimed, err := p.store.claim(time.Now())
			if err != nil || claimed.ID == "" {
				t.Fatal("claim", err)
			}
			p.process(context.Background(), claimed)
			code, status := request("GET", "")
			if code != 200 || status["error_code"] != "summary_invalid_output" || status["state"] != "attention" || status["recovery_token"] == nil || status["recovery_token"] == offer["recovery_token"] || status["result"] != nil {
				t.Fatal("rejection public shape")
			}
			rows, err := p.store.list(j.Owner)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				if row.ID == j.ID {
					work := row.SummaryWork
					if *calls != 1 || !work.Attempted || len(work.Steps) != 0 || len(work.Responses) != 1 || work.Responses[0].Stage != "leaf" || work.Responses[0].Reason != "citation" || work.Responses[0].Citation == nil {
						t.Fatal("incorrect completed response receipt")
					}
					expectedReason, expectedID := "quote_not_verbatim", 0
					if mode == "wrong_segment" {
						expectedReason, expectedID = "segment_id", 1847
					}
					if work.Responses[0].Citation.Reason != expectedReason || work.Responses[0].Citation.SegmentID != expectedID {
						t.Fatal("lost exact typed citation branch")
					}
					if learningDigest(row.Segments) != source || learningDigest(work.Recovery.PreviousWork) != previous || learningDigest(work.Recovery.PreviousSummary) != oldSummary || !row.TranslationPending {
						t.Fatal("lost prior evidence")
					}
				}
			}
			code, status = request("POST", string(b))
			if code != 200 || status["job_state"] != "completed" || *calls != 1 {
				t.Fatal("terminal consent replay admitted work")
			}
			next, e := p.store.claim(time.Now())
			if e != nil || next.ID != "" {
				t.Fatal("terminal failure requeued", e)
			}
		})
	}
}
