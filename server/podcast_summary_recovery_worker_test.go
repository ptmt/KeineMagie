package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func summarySyntheticText(id int) string {
	citation := map[string]any{"segment_id": id, "quote": "lernen gemeinsam"}
	point := map[string]any{"text": "Synthetic grounded summary.", "citations": []any{citation}}
	b, _ := json.Marshal(map[string]any{"narrative": []any{point}, "topics": []any{map[string]any{"title": "Synthetic", "key_points": []any{point}}}, "recommendations": []any{}})
	return string(b)
}
func TestSummaryRecoveryTwelveStepPlanAndMatchingCheckpoint(t *testing.T) {
	for _, saved := range []int{0, 1} {
		t.Run(string(rune('0'+saved)), func(t *testing.T) {
			p, j, calls := summaryRejectedFixture(t)
			// Synthetic 1,848-segment transcript whose production planner has 12 steps.
			for width := 30; width < 100; width++ {
				j.Segments = make([]podcastSegment, 1848)
				for i := range j.Segments {
					j.Segments[i] = podcastSegment{Start: float64(i), End: float64(i + 1), Text: strings.Repeat("x", width) + " lernen gemeinsam", Translation: "Synthetic translation"}
				}
				plan, _, e := learningPlanBounded(j, 512)
				if e != nil {
					t.Fatal(e)
				}
				if len(plan) == 12 {
					break
				}
			}
			plan, _, e := learningPlanBounded(j, 512)
			if e != nil || len(plan) != 12 {
				t.Fatal("fixture plan", len(plan), e)
			}
			j.Summary.TranscriptHash = podcastTranscriptHash(j)
			if saved == 1 {
				allowed := map[int]bool{}
				for _, id := range plan[0].IDs {
					allowed[id] = true
				}
				r, e := learningDecodeResult(summarySyntheticText(0), j, allowed, learningProfile{CEFR: "unknown"}, nil)
				if e != nil {
					t.Fatal(e)
				}
				j.SummaryWork.Steps = []learningResult{r}
			}
			if e = p.store.lock.locked(func() error {
				d, e := p.store.read()
				if e != nil {
					return e
				}
				for i := range d.Jobs {
					if d.Jobs[i].ID == j.ID {
						d.Jobs[i].Segments = j.Segments
						d.Jobs[i].Summary = j.Summary
						d.Jobs[i].SummaryWork = j.SummaryWork
					}
				}
				return p.store.write(d)
			}); e != nil {
				t.Fatal(e)
			}
			previous := learningDigest(j.SummaryWork)
			segments := learningDigest(j.Segments)
			original := p.cfg.provider.client.Transport
			p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/v1/models" {
					return original.RoundTrip(r)
				}
				*calls++
				var req struct {
					Instructions string `json:"instructions"`
					Input        []struct {
						Content string `json:"content"`
					} `json:"input"`
				}
				if json.NewDecoder(r.Body).Decode(&req) != nil || !strings.Contains(req.Instructions, "summary only") {
					t.Fatal("non-summary dispatch")
				}
				var input struct {
					Segments []podcastTranslationItem `json:"segments"`
					Children []learningResult         `json:"child_summaries"`
				}
				if json.Unmarshal([]byte(req.Input[0].Content), &input) != nil {
					t.Fatal("invalid input")
				}
				id := 0
				if len(input.Segments) > 0 {
					id = input.Segments[0].ID
				} else {
					id = input.Children[0].Narrative[0].Citations[0].SegmentID
				}
				b, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": summarySyntheticText(id)}}}}}})
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\n"))}, nil
			})
			body := summaryRecoveryBody(t, p, j)
			if w := summaryRecoveryRequest(p, j, "POST", body); w.Code != 202 {
				t.Fatal(w.Code)
			}
			p.store, e = openPodcastStore(p.store.lock.path)
			if e != nil {
				t.Fatal(e)
			}
			claimed, e := p.store.claim(time.Now())
			if e != nil || claimed.ID == "" {
				t.Fatal("claim", e)
			}
			p.process(context.Background(), claimed)
			rows, e := p.store.list(j.Owner)
			if e != nil {
				t.Fatal(e)
			}
			for _, row := range rows {
				if row.ID == j.ID {
					if row.Summary.State != "completed" || len(row.SummaryWork.Steps) != 12 || *calls != 12-saved || learningDigest(row.Segments) != segments || learningDigest(row.SummaryWork.Recovery.PreviousWork) != previous || !row.TranslationPending {
						t.Fatalf("plan not preserved/completed state=%s calls=%d steps=%d", row.Summary.State, *calls, len(row.SummaryWork.Steps))
					}
				}
			}
			if w := summaryRecoveryRequest(p, j, "GET", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"completed"`) {
				t.Fatal("GET incomplete")
			}
		})
	}
}

func TestSummaryRecoveryCanceledUnknownAndInvalidDoNotReplay(t *testing.T) {
	for _, mode := range []string{"cancel", "unknown", "invalid", "restart_attempted", "quota"} {
		t.Run(mode, func(t *testing.T) {
			p, j, calls := summaryRejectedFixture(t)
			body := summaryRecoveryBody(t, p, j)
			if w := summaryRecoveryRequest(p, j, "POST", body); w.Code != 202 {
				t.Fatal(w.Code)
			}
			claimed, e := p.store.claim(time.Now())
			if e != nil || claimed.ID == "" {
				t.Fatal("claim", e)
			}
			receipt := learningDigest(claimed.SummaryWork.Recovery)
			original := p.cfg.provider.client.Transport
			p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/v1/models" {
					return original.RoundTrip(r)
				}
				switch mode {
				case "unknown":
					*calls++
					return nil, errors.New("synthetic unknown transport")
				case "invalid":
					*calls++
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"content\":[{\"type\":\"output_text\",\"text\":\"{}\"}]}]}}\n\n")), Header: http.Header{}}, nil
				case "cancel":
					if _, e := p.store.mutate(j.Owner, j.ID, "cancel", time.Now()); e != nil {
						t.Fatal(e)
					}
				}
				return original.RoundTrip(r)
			})
			if mode == "quota" {
				t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "invalid")
			}
			if mode == "restart_attempted" {
				claimed.SummaryWork.Attempted = true
				if e = p.store.update(claimed); e != nil {
					t.Fatal(e)
				}
			} else {
				p.process(context.Background(), claimed)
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
			next, e := p.store.claim(time.Now())
			if e != nil {
				t.Fatal(e)
			}
			if next.ID != "" {
				p.process(context.Background(), next)
			}
			after, e := os.ReadFile(p.store.lock.path)
			if e != nil {
				t.Fatal(e)
			}
			if mode != "restart_attempted" && string(before) != string(after) {
				t.Fatal("terminal restart changed receipts")
			}
			w := summaryRecoveryRequest(p, j, "POST", body)
			if w.Code != 200 {
				t.Fatal("terminal idempotent replay must not claim new admission", w.Code)
			}
			if w = summaryRecoveryRequest(p, j, "GET", ""); strings.Contains(w.Body.String(), "recovery_token") != (mode == "invalid") {
				t.Fatal("only a completed invalid response may offer fresh explicit consent")
			}
			rows, _ := p.store.list(j.Owner)
			for _, row := range rows {
				if row.ID == j.ID {
					if learningDigest(row.SummaryWork.Recovery) != receipt || !row.TranslationPending || row.Summary.Result != nil {
						t.Fatal("receipt/publication fence lost")
					}
					if _, e = p.store.mutate(j.Owner, j.ID, "delete", time.Now()); e == nil {
						t.Fatal("receipt deleted")
					}
				}
			}
			want := 1
			if mode == "quota" || mode == "restart_attempted" {
				want = 0
			}
			if *calls != want {
				t.Fatal("resend", *calls)
			}
		})
	}
}
