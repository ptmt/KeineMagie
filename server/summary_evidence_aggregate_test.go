package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Independent review probe: real contract-valid concise wire selections can
// expand into child prompt data larger than the transport's fixed input cap.
func TestSummaryEvidenceReductionExpansionWorker(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.State = "translating"
	j.Segments = nil
	j.Summary = &podcastSummary{State: "pending"}
	for n := 0; n < 72; n++ {
		j.Segments = append(j.Segments, podcastSegment{Start: float64(n), End: float64(n + 1), Text: strings.Repeat("a", 500), Translation: "translated"})
	}
	plan, _, err := learningPlanBounded(j, 512)
	if err != nil || len(plan) != 4 {
		t.Fatalf("plan: %d %v", len(plan), err)
	}
	children := []learningResult{}
	for n := 0; n < 3; n++ {
		evidence, err := summaryEvidenceForStep(j, plan[n], nil)
		if err != nil {
			t.Fatal(err)
		}
		citations := []any{}
		phrases := []string{}
		for k := 0; k < 3; k++ {
			citations = append(citations, map[string]any{"evidence_id": evidence[k].ID})
			if k < 2 {
				phrases = append(phrases, evidence[k].ID)
			}
		}
		point := map[string]any{"text": "A short generated claim.", "citations": citations, "phrase_evidence_ids": phrases}
		narrative := []any{}
		points := []any{}
		topics := []any{}
		for k := 0; k < 8; k++ {
			narrative = append(narrative, point)
		}
		for k := 0; k < 6; k++ {
			points = append(points, point)
		}
		for k := 0; k < 8; k++ {
			topics = append(topics, map[string]any{"title": "Topic", "key_points": points})
		}
		wire, _ := json.Marshal(map[string]any{"context_hash": summaryEvidenceContext(j), "narrative": narrative, "topics": topics, "recommendations": []any{}})
		r, err := summaryDecodeEvidence(string(wire), j, evidence, nil)
		if err != nil {
			t.Fatal(err)
		}
		children = append(children, r)
		t.Logf("leaf=%d provider_output_bytes=%d", n, len(wire))
	}
	j.SummaryWork = newSummaryEvidenceWork(j)
	j.SummaryWork.Steps = children
	if !podcastSummaryStepsValid(j, plan) {
		t.Fatal("valid persisted steps rejected")
	}
	evidence, err := summaryEvidenceForStep(j, plan[3], children)
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"contract": summaryEvidenceVersion, "context_hash": j.SummaryWork.ContextHash, "source_language": j.SourceLanguage, "target_language": j.TargetLanguage, "evidence": evidence, "child_summaries": children}
	encoded, _ := json.Marshal(input)
	t.Logf("valid_children=%d reduction_evidence=%d next_input_bytes=%d", len(children), len(evidence), len(encoded))
	before := learningDigest(children)
	transport := p.cfg.provider.client.Transport
	p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/responses" {
			body, e := io.ReadAll(r.Body)
			if e != nil {
				t.Fatal(e)
			}
			var request struct {
				Input []struct {
					Content string `json:"content"`
				} `json:"input"`
			}
			if e = json.Unmarshal(body, &request); e != nil {
				t.Fatal(e)
			}
			summaryCheckCompact(t, []byte(request.Input[0].Content), children)
			if len(body) > 300000 {
				t.Fatal("unbounded aggregate request")
			}
			t.Logf("compact_input_bytes=%d provider_body_bytes=%d", len(request.Input[0].Content), len(body))
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		return transport.RoundTrip(r)
	})
	if err := p.summarizeImport(context.Background(), &j); err != nil {
		t.Fatal(err)
	}
	t.Logf("worker_state=%s error_code=%s attempted=%t provider_dispatches=%d", j.Summary.State, j.Summary.ErrorCode, j.SummaryWork.Attempted, *calls)
	if j.Summary.State != "completed" || *calls != 1 {
		t.Fatalf("valid saved children must reduce once: state=%s code=%s dispatches=%d", j.Summary.State, j.Summary.ErrorCode, *calls)
	}
	if learningDigest(j.SummaryWork.Steps[:3]) != before {
		t.Fatal("saved children mutated")
	}
	jobs, err := p.store.list(j.Owner)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, saved := range jobs {
		if saved.ID == j.ID {
			found = true
			if saved.Summary.State != "completed" || !podcastSummaryStepsValid(saved, plan) || learningDigest(saved.SummaryWork.Steps[:3]) != before {
				t.Fatal("durable result/checkpoints changed")
			}
		}
	}
	if !found {
		t.Fatal("missing saved result")
	}
}
