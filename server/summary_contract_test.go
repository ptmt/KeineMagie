package main

import (
	"encoding/json"
	"errors"
	"testing"
)

// Synthetic outputs, NOT reconstructed discarded live responses.
func syntheticSummaryCitation(id int, quote string) string {
	c := map[string]any{"segment_id": id, "quote": quote}
	p := map[string]any{"text": "Synthetic summary", "citations": []any{c}}
	b, _ := json.Marshal(map[string]any{"narrative": []any{p}, "topics": []any{map[string]any{"title": "Synthetic", "key_points": []any{p}}}, "recommendations": []any{}})
	return string(b)
}

func TestSummaryCitationDiagnosticBranches(t *testing.T) {
	j := podcastJob{Segments: []podcastSegment{{Text: "Café <tag> \"quoted\"\nsecond", Start: 1, End: 2}, {Text: "boundary", Start: 2, End: 3}}}
	for _, tc := range []struct {
		name          string
		id            int
		quote, reason string
	}{
		{"negative", -1, "Café", "segment_id"}, {"disallowed", 1, "boundary", "segment_id"}, {"range", 10, "Café", "segment_id"},
		{"unicode normalization", 0, "Cafe\u0301", "quote_not_verbatim"}, {"cross boundary", 0, "secondboundary", "quote_not_verbatim"}, {"tag invented", 0, "<quote>Café</quote>", "quote_not_verbatim"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := learningDecodeResult(syntheticSummaryCitation(tc.id, tc.quote), j, map[int]bool{0: true}, learningProfile{CEFR: "unknown"}, nil)
			var diagnostic interface{ CitationDiagnostic() (string, int) }
			if !errors.As(err, &diagnostic) {
				t.Fatalf("missing typed citation branch: %v", err)
			}
			reason, id := diagnostic.CitationDiagnostic()
			if reason != tc.reason || id != tc.id {
				t.Fatalf("diagnostic=%s/%d", reason, id)
			}
			var broad learningValidationError
			if !errors.As(err, &broad) || broad != "citation" {
				t.Fatal("legacy citation category lost")
			}
		})
	}
	for _, quote := range []string{"Café", "<tag>", "\"quoted\"\nsecond"} {
		result, err := learningDecodeResult(syntheticSummaryCitation(0, quote), j, map[int]bool{0: true}, learningProfile{CEFR: "unknown"}, nil)
		if err != nil || result.Narrative[0].Citations[0].Start != 1 {
			t.Fatalf("exact Unicode/JSON escaping rejected: %v", err)
		}
	}
}
