package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func summaryMaxWire(t *testing.T, contextHash string, evidence []summaryEvidence, claim string, rotate bool) string {
	t.Helper()
	index := 0
	point := func() any {
		citations := []any{}
		phrases := []string{}
		for k := 0; k < 3; k++ {
			n := k
			if rotate {
				n = (index*3 + k) % len(evidence)
			}
			id := evidence[n].ID
			citations = append(citations, map[string]any{"evidence_id": id})
			if k < 2 {
				phrases = append(phrases, id)
			}
		}
		index++
		return map[string]any{"text": claim, "citations": citations, "phrase_evidence_ids": phrases}
	}
	narrative := []any{}
	topics := []any{}
	for k := 0; k < 8; k++ {
		narrative = append(narrative, point())
	}
	for k := 0; k < 8; k++ {
		points := []any{}
		for n := 0; n < 6; n++ {
			points = append(points, point())
		}
		topics = append(topics, map[string]any{"title": strings.Repeat("T", 160), "key_points": points})
	}
	b, err := json.Marshal(map[string]any{"context_hash": contextHash, "narrative": narrative, "topics": topics, "recommendations": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSummaryEvidenceExcessiveLocalWorker(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.Segments = nil
	j.Summary = &podcastSummary{State: "pending"}
	for n := 0; n < 72; n++ {
		j.Segments = append(j.Segments, podcastSegment{Start: float64(n), End: float64(n + 1), Text: strings.Repeat("<", 500), Translation: "translated"})
	}
	plan, _, err := learningPlanBounded(j, 512)
	if err != nil || len(plan) != 4 {
		t.Fatal("plan", err)
	}
	j.SummaryWork = newSummaryEvidenceWork(j)
	for n := 0; n < 3; n++ {
		ev, e := summaryEvidenceForStep(j, plan[n], nil)
		if e != nil {
			t.Fatal(e)
		}
		r, e := summaryDecodeEvidence(summaryMaxWire(t, j.SummaryWork.ContextHash, ev, strings.Repeat("<", 194), true), j, ev, nil)
		if e != nil {
			t.Fatal(e)
		}
		j.SummaryWork.Steps = append(j.SummaryWork.Steps, r)
	}
	before := learningDigest(j.SummaryWork)
	if !podcastSummaryStepsValid(j, plan) {
		t.Fatal("invalid fixture")
	}
	if err = p.summarizeImport(context.Background(), &j); err != nil {
		t.Fatal(err)
	}
	t.Logf("state=%s code=%s dispatches=%d", j.Summary.State, j.Summary.ErrorCode, *calls)
	if j.Summary.ErrorCode != "summary_input_rejected" || *calls != 0 || j.SummaryWork.Attempted || before != learningDigest(j.SummaryWork) {
		t.Fatal("local rejection mislabeled or history changed")
	}
	if err = p.summarizeImport(context.Background(), &j); err != nil || *calls != 0 {
		t.Fatal("automatic replay", err)
	}
	jobs, err := p.store.list(j.Owner)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, saved := range jobs {
		if saved.ID == j.ID {
			found = true
			if saved.Summary.ErrorCode != "summary_input_rejected" || learningDigest(saved.SummaryWork) != before {
				t.Fatal("durable local rejection missing")
			}
		}
	}
	if !found {
		t.Fatal("missing saved job")
	}
}

// A wire-body limit includes JSON string escaping, instructions and schema,
// not just the inner content. No consume callback may run on this boundary.
func TestSummaryProviderAggregateBodyBound(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.SummaryWork = newSummaryEvidenceWork(j)
	ev, _ := summaryEvidenceForStep(j, learningStep{IDs: []int{0}}, nil)
	input := summaryEvidenceInput(j, ev, nil)
	input["source_language"] = strings.Repeat("\"", 140000)
	inner, _ := json.Marshal(input)
	if len(inner) >= 300000 {
		t.Fatal("fixture must fit inner bound")
	}
	consumed := 0
	_, err := p.cfg.provider.learningGenerate(context.Background(), "synthetic", "gpt-4o", input, func(time.Time) error { consumed++; return nil }, true)
	if err == nil || consumed != 0 || *calls != 0 {
		t.Fatalf("aggregate bound: err=%v consumed=%d dispatches=%d", err, consumed, *calls)
	}
}

func TestSummaryProviderAdmissionCallbackFailureIsNotLocal(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.SummaryWork = newSummaryEvidenceWork(j)
	ev, _ := summaryEvidenceForStep(j, learningStep{IDs: []int{0}}, nil)
	failure := errors.New("synthetic persistence failure; outcome must remain fenced")
	_, err := p.cfg.provider.learningGenerate(context.Background(), "synthetic", "gpt-4o", summaryEvidenceInput(j, ev, nil), func(time.Time) error { return failure }, true)
	var local learningLocalInputError
	if !errors.Is(err, failure) || errors.As(err, &local) || *calls != 0 {
		t.Fatalf("admission failure incorrectly proved local: %v", err)
	}
}

func TestSummaryProviderAdmissionFailureRemainsUnknown(t *testing.T) {
	p, j, _ := summaryWorkerFixture(t)
	j.Summary = &podcastSummary{State: "pending"}
	p.cfg.provider.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"models":[{"slug":"gpt-4o","visibility":"list"}]}`)), Header: http.Header{}}, nil
		}
		return nil, errors.New("synthetic ambiguous transport")
	})}
	if err := p.summarizeImport(context.Background(), &j); err != nil {
		t.Fatal(err)
	}
	if j.Summary.ErrorCode != "summary_outcome_unknown" || !j.SummaryWork.Attempted {
		t.Fatal("unknown send was released")
	}
}
