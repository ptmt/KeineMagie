package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Synthetic values, exact consumed live shape: completed root, stale resume and
// translation markers, attention/citation at leaf zero, no saved summary steps,
// an accepted replacement retaining the original attempted work. No private text.
func summaryConsumedFixture(t *testing.T) (*podcastService, podcastJob, *int) {
	t.Helper()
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
	original := j.SummaryWork
	j.SummaryWork = &podcastSummaryWork{Only: true, Attempted: true, Steps: []learningResult{}, Responses: []podcastSummaryResponse{{Step: 0, Stage: "leaf", Model: "synthetic", ReceivedAt: time.Date(2026, 12, 1, 15, 34, 23, 0, time.UTC), OutputDigest: strings.Repeat("b", 64), OutputBytes: 3719, Reason: "citation"}}, Recovery: &podcastSummaryRecovery{Token: strings.Repeat("a", 64), AcceptedAt: time.Date(2026, 12, 1, 15, 34, 6, 0, time.UTC), TranscriptHash: j.Summary.TranscriptHash, MaxSteps: 12, PreviousSummary: *j.Summary, PreviousWork: original}}
	j.ResumePending = true
	if err = p.store.lock.locked(func() error {
		d, e := p.store.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			if d.Jobs[i].ID == j.ID {
				d.Jobs[i].Segments = j.Segments
				d.Jobs[i].Summary = j.Summary
				d.Jobs[i].SummaryWork = j.SummaryWork
				d.Jobs[i].ResumePending = true
			}
		}
		return p.store.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	return p, j, calls
}

// Optional pure audit: prove the offer on the actual consumed snapshot without
// opening a writable store, printing the token/content, or making any request.
func TestSummaryRepeatablePrivateConsumedOffer(t *testing.T) {
	path := os.Getenv("SUMMARY_AUDIT_SNAPSHOT")
	if path == "" {
		t.Skip("private snapshot audit is opt-in and read-only")
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("snapshot unavailable")
	}
	var d podcastData
	if json.Unmarshal(before, &d) != nil {
		t.Fatal("snapshot decode")
	}
	matches := 0
	for _, row := range d.Jobs {
		j := storedPodcast(row)
		if len(j.Segments) != 1848 || j.SummaryWork == nil || j.SummaryWork.Recovery == nil || len(j.SummaryWork.Responses) != 1 || j.SummaryWork.Responses[0].OutputBytes != 3719 {
			continue
		}
		matches++
		source, history := learningDigest(j.Segments), learningDigest(j.SummaryWork)
		token := podcastSummaryRecoveryToken(d, j)
		if len(token) != 64 || token == j.SummaryWork.Recovery.Token || len(j.SummaryWork.Steps) != 0 || j.SummaryWork.Responses[0].Reason != "citation" {
			t.Fatal("actual consumed shape not eligible")
		}
		if learningDigest(j.Segments) != source || learningDigest(j.SummaryWork) != history {
			t.Fatal("pure offer changed input")
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) || matches != 1 {
		t.Fatal("snapshot changed or target not unique")
	}
	t.Log("actual consumed shape: one fresh read-only consent offer; 1848 segments and immutable history unchanged; no dispatch or store open")
}

func TestSummaryRepeatableConsentHistoryGuards(t *testing.T) {
	for _, mode := range []string{"unknown_current", "unknown_history", "missing_history", "changed_history_source", "invalid_history_budget", "historical_twin", "wrong_owner", "stale_source", "missing_consent"} {
		t.Run(mode, func(t *testing.T) {
			p, j, calls := summaryConsumedFixture(t)
			body := summaryRecoveryBody(t, p, j)
			if err := p.store.lock.locked(func() error {
				d, e := p.store.read()
				if e != nil {
					return e
				}
				for i := range d.Jobs {
					row := &d.Jobs[i]
					if row.ID != j.ID {
						continue
					}
					switch mode {
					case "unknown_current":
						row.Summary.ErrorCode = "summary_outcome_unknown"
					case "unknown_history":
						row.SummaryWork.Recovery.PreviousSummary.ErrorCode = "summary_outcome_unknown"
					case "missing_history":
						row.SummaryWork.Recovery.PreviousWork = nil
					case "changed_history_source":
						row.SummaryWork.Recovery.TranscriptHash = "changed"
					case "invalid_history_budget":
						row.SummaryWork.Recovery.MaxSteps = 13
					case "historical_twin":
						twin := *row
						twin.ID = "historical-unknown"
						twin.State = "failed"
						d.Jobs = append(d.Jobs, twin)
					case "stale_source":
						row.Segments[0].Text += " changed"
					}
					break
				}
				return p.store.write(d)
			}); err != nil {
				t.Fatal(err)
			}
			if mode == "wrong_owner" {
				j.Owner = "other"
			}
			if mode == "missing_consent" {
				body = strings.Replace(body, `"accept_additional_usage":true`, `"accept_additional_usage":false`, 1)
			}
			before, _ := os.ReadFile(p.store.lock.path)
			w := summaryRecoveryRequest(p, j, "POST", body)
			if w.Code != 409 && w.Code != 404 {
				t.Fatal("unsafe repeated admission", w.Code)
			}
			if mode != "missing_consent" {
				w = summaryRecoveryRequest(p, j, "GET", "")
				if strings.Contains(w.Body.String(), "recovery_token") {
					t.Fatal("unsafe offer")
				}
			}
			after, _ := os.ReadFile(p.store.lock.path)
			if string(before) != string(after) || *calls != 0 {
				t.Fatal("guard changed state/sent")
			}
		})
	}
}

func TestSummaryRepeatableConsentConsumedShape(t *testing.T) {
	p, j, calls := summaryConsumedFixture(t)
	source := learningDigest(j.Segments)
	original := p.cfg.provider.client.Transport
	reject := true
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
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Instructions != podcastSummaryInstructions {
			t.Fatal("non-summary dispatch")
		}
		var input struct {
			Segments []podcastTranslationItem `json:"segments"`
			Children []learningResult         `json:"child_summaries"`
		}
		if len(req.Input) != 1 || json.Unmarshal([]byte(req.Input[0].Content), &input) != nil {
			t.Fatal("input")
		}
		id := 0
		if len(input.Segments) > 0 {
			id = input.Segments[0].ID
		} else {
			id = input.Children[0].Narrative[0].Citations[0].SegmentID
		}
		text := summarySyntheticText(id)
		if reject {
			text = strings.ReplaceAll(text, "lernen gemeinsam", "not present in source")
		}
		b, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": text}}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\n"))}, nil
	})
	bodies := []string{`{"recovery_token":"` + strings.Repeat("a", 64) + `","accept_additional_usage":true}`}
	for attempt := 2; attempt <= 3; attempt++ {
		before, err := os.ReadFile(p.store.lock.path)
		if err != nil {
			t.Fatal(err)
		}
		p.store, err = openPodcastStore(p.store.lock.path)
		if err != nil {
			t.Fatal(err)
		}
		if err = p.store.recoverInterrupted(time.Now()); err != nil {
			t.Fatal(err)
		}
		next, err := p.store.claim(time.Now())
		if err != nil || next.ID != "" {
			t.Fatal("automatic rearm")
		}
		after, _ := os.ReadFile(p.store.lock.path)
		if string(before) != string(after) {
			t.Fatal("terminal bytes changed")
		}
		previous := learningDigest(j.SummaryWork)
		body := summaryRecoveryBody(t, p, j)
		for _, old := range bodies {
			if old == body {
				t.Fatal("consent identity reused")
			}
		}
		bodies = append(bodies, body)
		var wg sync.WaitGroup
		codes := make(chan int, 8)
		for n := 0; n < 8; n++ {
			wg.Add(1)
			go func() { defer wg.Done(); codes <- summaryRecoveryRequest(p, j, "POST", body).Code }()
		}
		wg.Wait()
		close(codes)
		for code := range codes {
			if code != 202 {
				t.Fatal("concurrent admission", code)
			}
		}
		p.store, err = openPodcastStore(p.store.lock.path)
		if err != nil {
			t.Fatal(err)
		}
		claimed, err := p.store.claim(time.Now())
		if err != nil || claimed.ID == "" {
			t.Fatal("explicit claim", err)
		}
		p.process(context.Background(), claimed)
		rows, err := p.store.list(j.Owner)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, row := range rows {
			if row.ID == j.ID {
				j = row
				found = true
			}
		}
		if !found || learningDigest(j.Segments) != source || len(j.Segments) != 1848 || !j.TranslationPending || learningDigest(j.SummaryWork.Recovery.PreviousWork) != previous || j.SummaryWork.Recovery.MaxSteps != 12 {
			t.Fatal("receipt/source/translation lost")
		}
		terminal, _ := os.ReadFile(p.store.lock.path)
		for _, old := range bodies {
			if w := summaryRecoveryRequest(p, j, "POST", old); w.Code != 200 {
				t.Fatal("historical consent replay", w.Code)
			}
		}
		replayed, _ := os.ReadFile(p.store.lock.path)
		if string(terminal) != string(replayed) {
			t.Fatal("replay wrote state")
		}
		if attempt == 2 {
			if *calls != 1 || j.Summary.ErrorCode != "summary_invalid_output" || len(j.SummaryWork.Steps) != 0 {
				t.Fatal("second attempt did not stop")
			}
			reject = false
		}
	}
	if *calls != 13 || j.Summary.State != "completed" || len(j.SummaryWork.Steps) != 12 {
		t.Fatalf("third bounded plan not saved: calls=%d steps=%d state=%s", *calls, len(j.SummaryWork.Steps), j.Summary.State)
	}
	w := summaryRecoveryRequest(p, j, "GET", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"result":`) || strings.Contains(w.Body.String(), "recovery_token") {
		t.Fatal("saved summary GET")
	}
}
