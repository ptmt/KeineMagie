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

func summarySyntheticForContent(t *testing.T, content string) string {
	t.Helper()
	var input map[string]any
	if json.Unmarshal([]byte(content), &input) != nil {
		t.Fatal("synthetic input")
	}
	if input["contract"] == summaryEvidenceVersion || input["contract"] == summaryEvidenceVersionV2 {
		return summaryEvidenceSynthetic(input)
	}
	var legacy struct {
		Segments []podcastTranslationItem `json:"segments"`
		Children []learningResult         `json:"child_summaries"`
	}
	if json.Unmarshal([]byte(content), &legacy) != nil {
		t.Fatal("legacy input")
	}
	if len(legacy.Segments) > 0 {
		return summarySyntheticText(legacy.Segments[0].ID)
	}
	if len(legacy.Children) == 0 {
		t.Fatal("missing fixture evidence")
	}
	return summarySyntheticText(legacy.Children[0].Narrative[0].Citations[0].SegmentID)
}

func summaryEvidenceSynthetic(input map[string]any) string {
	evidence := input["evidence"].([]any)
	id := evidence[0].(map[string]any)["evidence_id"]
	p := map[string]any{"text": "A grounded synthetic point.", "citations": []any{map[string]any{"evidence_id": id}}, "phrase_evidence_ids": []any{id}}
	b, _ := json.Marshal(map[string]any{"context_hash": input["context_hash"], "narrative": []any{p}, "topics": []any{map[string]any{"title": "Topic", "key_points": []any{p}}}, "recommendations": []any{}})
	return string(b)
}

func TestSummaryEvidenceHTTP1848FourAttempts(t *testing.T) {
	p, j, calls := summaryConsumedFixture(t)
	// The actual history has four attempts, all with zero saved steps. Keep the
	// oldest missing response receipt; it is not rewritten into settlement proof.
	for n := 0; n < 2; n++ {
		previous := *j.Summary
		j.SummaryWork = &podcastSummaryWork{Only: true, Attempted: true, Steps: []learningResult{}, Recovery: &podcastSummaryRecovery{Token: strings.Repeat(string(rune('b'+n)), 64), AcceptedAt: time.Now().UTC(), TranscriptHash: j.Summary.TranscriptHash, MaxSteps: 12, PreviousSummary: previous, PreviousWork: j.SummaryWork}}
	}
	if err := p.store.lock.locked(func() error {
		d, e := p.store.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			if d.Jobs[i].ID == j.ID {
				d.Jobs[i].SummaryWork = j.SummaryWork
			}
		}
		return p.store.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	plan, _, err := learningPlanBounded(j, 512)
	if err != nil || len(plan) != 12 {
		t.Fatal("plan", err)
	}
	leaves := 0
	for _, s := range plan {
		if len(s.IDs) > 0 {
			leaves++
		}
	}
	if leaves != 8 {
		t.Fatal("leaves", leaves)
	}
	before, source := learningDigest(j.SummaryWork), learningDigest(j.Segments)
	original := p.cfg.provider.client.Transport
	p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return original.RoundTrip(r)
		}
		*calls++
		var req struct {
			Store bool `json:"store"`
			Text  struct {
				Format struct {
					Schema map[string]any `json:"schema"`
					Strict bool           `json:"strict"`
				} `json:"format"`
			} `json:"text"`
			Instructions string `json:"instructions"`
			Input        []struct {
				Content string `json:"content"`
			} `json:"input"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Instructions != summaryEvidenceInstructions {
			t.Fatal("new attempt used fragile legacy contract")
		}
		var input map[string]any
		if json.Unmarshal([]byte(req.Input[0].Content), &input) != nil {
			t.Fatal("input")
		}
		var wire struct {
			ContextHash string            `json:"context_hash"`
			Evidence    []summaryEvidence `json:"evidence"`
		}
		if json.Unmarshal([]byte(req.Input[0].Content), &wire) != nil || req.Store || !req.Text.Format.Strict || learningDigest(req.Text.Format.Schema) != learningDigest(summaryEvidenceSchema(wire.ContextHash, wire.Evidence, true)) {
			t.Fatal("wrong wire evidence contract")
		}
		text := summaryEvidenceSynthetic(input)
		b, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": text}}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\n"))}, nil
	})
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.cfg.podcastSummaryHTTP(w, r, j.Owner, j.ID) }))
	defer api.Close()
	request := func(method, body string) (int, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest(method, api.URL, strings.NewReader(body))
		resp, e := api.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		var v map[string]any
		if json.NewDecoder(resp.Body).Decode(&v) != nil {
			t.Fatal("JSON")
		}
		return resp.StatusCode, v
	}
	// Startup and reads alone never dispatch a fifth attempt.
	if err = p.store.recoverInterrupted(time.Now()); err != nil {
		t.Fatal(err)
	}
	next, err := p.store.claim(time.Now())
	if err != nil || next.ID != "" {
		t.Fatal("automatic dispatch")
	}
	code, offer := request("GET", "")
	if code != 200 || offer["recovery_token"] == nil || *calls != 0 {
		t.Fatal("offer")
	}
	b, _ := json.Marshal(map[string]any{"recovery_token": offer["recovery_token"], "accept_additional_usage": true})
	if code, _ = request("POST", string(b)); code != 202 {
		t.Fatal("POST", code)
	}
	p.store, err = openPodcastStore(p.store.lock.path)
	if err != nil {
		t.Fatal(err)
	}
	next, err = p.store.claim(time.Now())
	if err != nil || next.ID == "" {
		t.Fatal("claim", err)
	}
	p.process(context.Background(), next)
	code, result := request("GET", "")
	if code != 200 || result["state"] != "completed" || *calls != 12 {
		t.Fatalf("worker result state=%v calls=%d", result["state"], *calls)
	}
	rows, err := p.store.list(j.Owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == j.ID {
			if learningDigest(row.Segments) != source || learningDigest(row.SummaryWork.Recovery.PreviousWork) != before || len(row.SummaryWork.Steps) != 12 || !podcastSummaryStepsValid(row, plan) {
				t.Fatal("preservation/checkpoints")
			}
			for _, step := range row.SummaryWork.Steps {
				summaryVisitCitations(step, func(c learningCitation) {
					if c.EvidenceID == "" || c.Quote != row.Segments[c.SegmentID].Text {
						t.Fatal("exact citation")
					}
				})
			}
		}
	}
	if code, _ = request("POST", string(b)); code != 200 || *calls != 12 {
		t.Fatal("consent replay")
	}
	next, err = p.store.claim(time.Now())
	if err != nil || next.ID != "" {
		t.Fatal("automatic resend")
	}
}
