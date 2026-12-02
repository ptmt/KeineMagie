package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func summaryCheckCompact(t *testing.T, input []byte, children []learningResult) {
	t.Helper()
	var wire struct {
		Evidence []summaryEvidence   `json:"evidence"`
		Children []summaryInputChild `json:"child_summaries"`
	}
	if err := json.Unmarshal(input, &wire); err != nil {
		t.Fatal(err)
	}
	byID := map[string]summaryEvidence{}
	for _, e := range wire.Evidence {
		if _, ok := byID[e.ID]; ok {
			t.Fatal("duplicate evidence")
		}
		byID[e.ID] = e
	}
	selected := map[string]bool{}
	for _, child := range children {
		summaryVisitCitations(child, func(c learningCitation) {
			e, ok := byID[c.EvidenceID]
			if !ok || e.Text != c.Quote || e.SegmentID != c.SegmentID {
				t.Fatal("child evidence lost or substituted")
			}
			selected[c.EvidenceID] = true
		})
	}
	if len(children) > 0 && len(selected) != len(byID) {
		t.Fatal("unselected source evidence admitted")
	}
	if len(wire.Children) != len(children) {
		t.Fatal("children omitted")
	}
	check := func(got summaryInputPoint, want learningPoint) {
		var text strings.Builder
		for _, part := range got.TextParts {
			if part.EvidenceID != "" {
				e, ok := byID[part.EvidenceID]
				if !ok || part.Text != "" {
					t.Fatal("invalid text reference")
				}
				text.WriteString(e.Text)
			} else {
				text.WriteString(part.Text)
			}
		}
		if text.String() != want.Text || len(got.Citations) != len(want.Citations) {
			t.Fatal("text/phrase/citation omission")
		}
		for i, c := range got.Citations {
			if c.EvidenceID != want.Citations[i].EvidenceID {
				t.Fatal("selection changed")
			}
		}
	}
	for n, c := range wire.Children {
		want := children[n]
		if len(c.Narrative) != len(want.Narrative) || len(c.Topics) != len(want.Topics) || !reflect.DeepEqual(c.Recommendations, want.Recommendations) {
			t.Fatal("child fields omitted")
		}
		for i, p := range c.Narrative {
			check(p, want.Narrative[i])
		}
		for i, topic := range c.Topics {
			w := want.Topics[i]
			if topic.Title != w.Title || len(topic.KeyPoints) != len(w.KeyPoints) {
				t.Fatal("topic omitted")
			}
			for k, p := range topic.KeyPoints {
				check(p, w.KeyPoints[k])
			}
		}
	}
}

func TestSummaryCompactShortEvidenceDoesNotAmplify(t *testing.T) {
	child := learningResult{Narrative: []learningPoint{{Text: strings.Repeat("a", 1200), Citations: []learningCitation{{EvidenceID: "e0.0", SegmentID: 0, Quote: "a"}}}}, Topics: []learningTopic{}, Recommendations: []learningRecommendation{}}
	raw, _ := json.Marshal([]learningResult{child})
	compact, _ := json.Marshal(summaryCompactChildren([]learningResult{child}))
	if len(compact) > len(raw) {
		t.Fatalf("short evidence amplified text: expanded=%d compact=%d", len(raw), len(compact))
	}
}

func TestSummaryEvidenceMaximumMultilevel1848(t *testing.T) {
	p, j, _ := summaryWorkerFixture(t)
	j.Segments = nil
	j.Summary = &podcastSummary{State: "pending"}
	for n := 0; n < 1848; n++ {
		j.Segments = append(j.Segments, podcastSegment{Start: float64(n), End: float64(n + 1), Text: strings.Repeat("a", 50), Translation: "translated"})
	}
	plan, _, err := learningPlanBounded(j, 512)
	if err != nil || len(plan) != 12 {
		t.Fatal("plan", len(plan), err)
	}
	calls, leaves, reductions, maxBody := 0, 0, 0, 0
	p.cfg.provider.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"models":[{"slug":"gpt-4o","visibility":"list"}]}`)), Header: http.Header{}}, nil
		}
		body, e := io.ReadAll(r.Body)
		if e != nil {
			t.Fatal(e)
		}
		if len(body) > maxBody {
			maxBody = len(body)
		}
		if len(body) > 300000 {
			t.Fatal("unbounded provider body")
		}
		var req struct {
			Input []struct {
				Content string `json:"content"`
			} `json:"input"`
		}
		if e = json.Unmarshal(body, &req); e != nil {
			t.Fatal(e)
		}
		var input struct {
			Evidence []summaryEvidence `json:"evidence"`
			Context  string            `json:"context_hash"`
		}
		if e = json.Unmarshal([]byte(req.Input[0].Content), &input); e != nil {
			t.Fatal(e)
		}
		step := plan[calls]
		children := []learningResult{}
		for _, n := range step.Children {
			children = append(children, j.SummaryWork.Steps[n])
		}
		if len(children) > 0 {
			reductions++
		} else {
			leaves++
		}
		summaryCheckCompact(t, []byte(req.Input[0].Content), children)
		// Maximum cardinalities/titles and largest repeated claim that also fits
		// the unchanged 65536-byte completed-response transport bound.
		result := ""
		for size := 1094; size > 0; size-- {
			result = summaryMaxWire(t, input.Context, input.Evidence, strings.Repeat("X", size), true)
			if len(result) <= 65536 {
				break
			}
		}
		calls++
		b, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": result}}}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\n")), Header: http.Header{}}, nil
	})}
	if err = p.summarizeImport(context.Background(), &j); err != nil {
		t.Fatal(err)
	}
	if j.Summary.State != "completed" || calls != 12 || leaves != 8 || reductions != 4 {
		t.Fatalf("state=%s code=%s dispatches=%d leaves=%d reductions=%d", j.Summary.State, j.Summary.ErrorCode, calls, leaves, reductions)
	}
	if !podcastSummaryStepsValid(j, plan) {
		t.Fatal("saved maximum checkpoints invalid")
	}
	t.Logf("segments=1848 leaves=%d reductions=%d dispatches=%d maximum_provider_bytes=%d", leaves, reductions, calls, maxBody)
}
