package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// Synthetic invalid first response, not a reconstruction of private provider prose.
// Both failures currently collapse to the SAME durable shape seen in production.
func TestSummaryInvalidFirstResponseLiveStoredShape(t *testing.T) {
	for _, kind := range []string{"schema", "citation"} {
		t.Run(kind, func(t *testing.T) {
			p, j, calls := summaryWorkerFixture(t)
			segment := j.Segments[0]
			j.Segments = make([]podcastSegment, 1848)
			for i := range j.Segments {
				j.Segments[i] = segment
				j.Segments[i].Start = float64(i)
				j.Segments[i].End = float64(i + 1)
			}
			j.State = "completed"
			j.RecoveryPolicy = 0
			j.Resume = &podcastResume{Complete: true}
			j.TranslationPending = true
			j.Summary = nil
			j.SummaryWork = nil
			if e := p.store.update(j); e != nil {
				t.Fatal(e)
			}
			original := p.cfg.provider.client.Transport
			p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/v1/models" {
					return original.RoundTrip(r)
				}
				*calls++
				var req map[string]any
				if json.NewDecoder(r.Body).Decode(&req) != nil {
					t.Fatal("wire decode")
				}
				if !strings.Contains(req["instructions"].(string), "summary only") {
					t.Fatal("translation resend")
				}
				text := `{"narrative":[],"topics":[],"recommendations":[]}`
				if kind == "citation" {
					text = `{"narrative":[{"text":"Synthetic","citations":[{"segment_id":0,"quote":"NOT IN SOURCE"}]}],"topics":[{"title":"Synthetic","key_points":[{"text":"Synthetic","citations":[{"segment_id":0,"quote":"NOT IN SOURCE"}]}]}],"recommendations":[]}`
				}
				b, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": text}}}}}})
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\n"))}, nil
			})
			request := func(method string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				p.cfg.podcastSummaryHTTP(w, httptest.NewRequest(method, "/", strings.NewReader(`{}`)), j.Owner, j.ID)
				return w
			}
			if w := request("POST"); w.Code != 202 {
				t.Fatalf("POST %d", w.Code)
			}
			var e error
			p.store, e = openPodcastStore(p.store.lock.path)
			if e != nil {
				t.Fatal(e)
			}
			claimed, e := p.store.claim(time.Now())
			if e != nil || claimed.ID == "" {
				t.Fatal("claim failed")
			}
			p.process(context.Background(), claimed)
			w := request("GET")
			if w.Code != 200 {
				t.Fatal(w.Code)
			}
			var summary podcastSummary
			if json.Unmarshal(w.Body.Bytes(), &summary) != nil || summary.State != "attention" || summary.ErrorCode != "summary_invalid_output" || summary.Result != nil {
				t.Fatal("wrong summary failure")
			}
			rows, e := p.store.list(j.Owner)
			if e != nil {
				t.Fatal(e)
			}
			found := false
			for _, row := range rows {
				if row.ID == j.ID {
					found = true
					encoded, _ := json.Marshal(row.SummaryWork)
					var private struct {
						Responses []struct {
							Reason string `json:"reason"`
							Stage  string `json:"stage"`
							Digest string `json:"output_digest"`
						} `json:"responses"`
					}
					if json.Unmarshal(encoded, &private) != nil || len(private.Responses) != 1 || private.Responses[0].Reason != "schema" || private.Responses[0].Stage != "leaf" || private.Responses[0].Digest == "" {
						t.Fatal("missing typed private completed-response evidence")
					}
					if row.State != "completed" || !row.TranslationPending || row.ResumePending || row.SummaryWork == nil || !row.SummaryWork.Only || !row.SummaryWork.Attempted || len(row.SummaryWork.Steps) != 0 || !podcastSummaryCheckpointReady(row) || row.Summary.TranscriptHash != podcastTranscriptHash(row) {
						t.Fatal("live stored shape not reproduced")
					}
				}
			}
			if !found || *calls != 1 {
				t.Fatalf("found=%t calls=%d", found, *calls)
			}
			before, e := os.ReadFile(p.store.lock.path)
			if e != nil {
				t.Fatal(e)
			}
			p.store, e = openPodcastStore(p.store.lock.path)
			if e != nil {
				t.Fatal(e)
			}
			if e = p.store.recoverInterrupted(time.Now()); e != nil {
				t.Fatal(e)
			}
			claimed, e = p.store.claim(time.Now())
			if e != nil || claimed.ID != "" {
				t.Fatal("terminal job reclaimed")
			}
			if w = request("POST"); w.Code != 409 || !strings.Contains(w.Body.String(), "summary_outcome_unknown") {
				t.Fatal("unsafe retry admitted")
			}
			after, e := os.ReadFile(p.store.lock.path)
			if e != nil || string(before) != string(after) || *calls != 1 {
				t.Fatal("durable shape mutated or provider resent")
			}
		})
	}
}
