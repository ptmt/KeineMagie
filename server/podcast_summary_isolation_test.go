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

// Reproduce the released completed legacy checkpoint -> explicit POST ->
// scheduler -> worker -> GET path. Provider wire is synthetic, never live.
func TestSummaryHistoricalUncertainIdentityBlocks(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.State = "completed"
	j.Summary = nil
	j.SummaryWork = nil
	j.RecoveryPolicy = 1
	if err := p.store.update(j); err != nil {
		t.Fatal(err)
	}
	if err := p.store.lock.locked(func() error {
		d, e := p.store.read()
		if e != nil {
			return e
		}
		for _, row := range d.Jobs {
			if row.ID == j.ID {
				twin := row
				twin.ID = "historical-uncertain"
				twin.State = "canceled"
				twin.Claim = ""
				twin.Summary = &podcastSummary{State: "attention", ErrorCode: "summary_outcome_unknown"}
				twin.SummaryWork = &podcastSummaryWork{Only: true, Attempted: true}
				d.Jobs = append(d.Jobs, twin)
				break
			}
		}
		return p.store.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	p.cfg.podcastSummaryHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(`{}`)), j.Owner, j.ID)
	if w.Code != 409 || !strings.Contains(w.Body.String(), `"code":"summary_outcome_unknown"`) {
		t.Fatalf("uncertain historical summary admitted: %d %s", w.Code, w.Body.String())
	}
	if *calls != 0 {
		t.Fatal("paid call")
	}
	// A queued historical payload must be fenced again at scheduler claim.
	if err := p.store.lock.locked(func() error {
		d, e := p.store.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			row := &d.Jobs[i]
			if row.ID == j.ID {
				row.State = "queued"
				row.Summary = &podcastSummary{State: "pending"}
				row.SummaryWork = &podcastSummaryWork{Only: true}
				row.ResumePending = true
			}
		}
		return p.store.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	claimed, err := p.store.claim(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if claimed.ID != "" {
		p.process(context.Background(), claimed)
	}
	if *calls != 0 {
		t.Fatalf("historical summary replay at worker: calls=%d", *calls)
	}
}

func TestSummaryLegacyCompletedTranslationIsolation(t *testing.T) {
	for _, retained := range []bool{false, true} {
		name := "legacy_completed"
		if retained {
			name = "retained_failed"
		}
		t.Run(name, func(t *testing.T) {
			p, j, calls := summaryWorkerFixture(t)
			segment := j.Segments[0]
			j.Segments = make([]podcastSegment, 1848)
			for i := range j.Segments {
				j.Segments[i] = segment
				j.Segments[i].Start = float64(i)
				j.Segments[i].End = float64(i + 1)
			}
			original := p.cfg.provider.client.Transport
			p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/v1/models" {
					return original.RoundTrip(r)
				}
				*calls++
				var wire struct {
					Instructions string `json:"instructions"`
					Input        []struct {
						Content string `json:"content"`
					} `json:"input"`
				}
				if err := json.NewDecoder(r.Body).Decode(&wire); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(wire.Instructions, "summary only") {
					t.Fatal("translation resend")
				}
				var input struct {
					Segments []podcastTranslationItem `json:"segments"`
					Children []learningResult         `json:"child_summaries"`
				}
				if err := json.Unmarshal([]byte(wire.Input[0].Content), &input); err != nil {
					t.Fatal(err)
				}
				c := learningCitation{Quote: "lernen gemeinsam"}
				if len(input.Segments) > 0 {
					c.SegmentID = input.Segments[0].ID
				} else {
					c = input.Children[0].Narrative[0].Citations[0]
				}
				citation := map[string]any{"segment_id": c.SegmentID, "quote": c.Quote}
				point := map[string]any{"text": "Учимся вместе.", "citations": []any{citation}}
				text, _ := json.Marshal(map[string]any{"narrative": []any{point}, "topics": []any{map[string]any{"title": "Учёба", "key_points": []any{point}}}, "recommendations": []any{}})
				body, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": string(text)}}}}}})
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("data: " + string(body) + "\n\n"))}, nil
			})
			j.State = "completed"
			j.Summary = nil
			j.SummaryWork = nil
			j.RecoveryPolicy = 0
			j.Resume = &podcastResume{Complete: true}
			plan, _, err := learningPlanBounded(j, 512)
			if err != nil {
				t.Fatal(err)
			}
			expectedCalls := len(plan)
			j.TranslationPending = retained
			if retained {
				j.State = "failed"
				j.ErrorCode = "provider_outcome_uncertain"
			}
			if err := p.store.update(j); err != nil {
				t.Fatal(err)
			}
			request := func(method string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				p.cfg.podcastSummaryHTTP(w, httptest.NewRequest(method, "/", strings.NewReader(`{}`)), j.Owner, j.ID)
				return w
			}
			if w := request(http.MethodPost); w.Code != 202 {
				t.Fatalf("explicit POST: %d %s", w.Code, w.Body.String())
			}
			claimed, err := p.store.claim(time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if claimed.ID == "" {
				rows, _ := p.store.list(j.Owner)
				for _, row := range rows {
					if row.ID == j.ID {
						t.Fatalf("summary blocked: state=%s code=%s pending=%t", row.State, row.ErrorCode, row.TranslationPending)
					}
				}
				t.Fatal("no summary claim")
			}
			p.process(context.Background(), claimed)
			w := request(http.MethodGet)
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"completed"`) || *calls != expectedCalls {
				t.Fatalf("summary GET=%d %s calls=%d", w.Code, w.Body.String(), *calls)
			}
			rows, _ := p.store.list(j.Owner)
			for _, row := range rows {
				if row.ID == j.ID {
					if row.State != "completed" || row.ErrorCode != "" {
						t.Fatalf("false root failure: %s/%s", row.State, row.ErrorCode)
					}
					if row.TranslationPending != retained {
						t.Fatalf("changed retained uncertainty: got=%t want=%t", row.TranslationPending, retained)
					}
					if row.Segments[0].Translation != j.Segments[0].Translation {
						t.Fatal("translation changed")
					}
				}
			}
			if w = request(http.MethodPost); w.Code != 200 || *calls != expectedCalls {
				t.Fatal("completed summary replay")
			}
		})
	}
}
