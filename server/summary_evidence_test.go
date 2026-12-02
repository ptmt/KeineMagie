package main

import (
	"encoding/json"
	"testing"
)

func TestSummaryEvidenceReductionRequiresExactSelectedSpanIdentity(t *testing.T) {
	c := learningCitation{SegmentID: 0, Quote: "identical", EvidenceID: "e0.0"}
	child := learningResult{Narrative: []learningPoint{{Text: "claim", Citations: []learningCitation{c}}}}
	c.EvidenceID = "e0.500"
	result := learningResult{Narrative: []learningPoint{{Text: "claim", Citations: []learningCitation{c}}}}
	if summaryChildCitations(result, []learningResult{child}) {
		t.Fatal("same text at another span is not the selected child evidence")
	}
}

func TestSummaryEvidenceResolvesSelectedExactSpan(t *testing.T) {
	j := podcastJob{Owner: "owner", ID: "job", State: "completed", SourceLanguage: "de", TargetLanguage: "ru", Segments: []podcastSegment{{Start: 1, End: 4, Text: "„Grüße“  bleiben. Zweiter Satz!", Translation: "translated"}}}
	evidence, err := summaryEvidenceForStep(j, learningStep{IDs: []int{0}}, nil)
	if err != nil || len(evidence) != 1 {
		t.Fatalf("evidence: %v", err)
	}
	point := map[string]any{"text": "A concise claim.", "citations": []any{map[string]any{"evidence_id": evidence[0].ID}}, "phrase_evidence_ids": []string{evidence[0].ID}}
	b, _ := json.Marshal(map[string]any{"context_hash": summaryEvidenceContext(j), "narrative": []any{point}, "topics": []any{map[string]any{"title": "Topic", "key_points": []any{point}}}, "recommendations": []any{}})
	result, err := summaryDecodeEvidence(string(b), j, evidence, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := result.Narrative[0].Citations[0]
	if c.Quote != j.Segments[0].Text || c.Start != 1 || c.End != 4 || c.SegmentID != 0 || result.Narrative[0].Text != "A concise claim. ("+j.Segments[0].Text+")" {
		t.Fatal("not resolved exclusively from the selected exact source span")
	}
}
