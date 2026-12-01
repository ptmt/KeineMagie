package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

// Optional read-only audit of a PRIVATE local snapshot. No store-open helper,
// no credentials, no network, no source text or identifiers printed. Normal CI
// uses synthetic inputs in the separate HTTP test instead.
func TestSummaryPrivateSourceContractAudit(t *testing.T) {
	path := os.Getenv("SUMMARY_AUDIT_SNAPSHOT")
	if path == "" {
		t.Skip("private snapshot audit is opt-in and read-only")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("cannot read snapshot")
	}
	var d podcastData
	if json.Unmarshal(b, &d) != nil {
		t.Fatal("cannot decode snapshot")
	}
	matches := 0
	for _, row := range d.Jobs {
		j := storedPodcast(row)
		if len(j.Segments) != 1848 || j.SummaryWork == nil || len(j.SummaryWork.Responses) != 1 || j.SummaryWork.Responses[0].OutputBytes != 3719 {
			continue
		}
		matches++
		if j.SummaryWork.Responses[0].Reason != "citation" || len(j.SummaryWork.Steps) != 0 || j.SummaryWork.Recovery == nil || !j.SummaryWork.Attempted {
			t.Fatal("unexpected receipt shape")
		}
		if !podcastSummaryCheckpointReady(j) || podcastTranscriptHash(j) != j.Summary.TranscriptHash {
			t.Fatal("checkpoint context mismatch")
		}
		plan, chars, err := learningPlanBounded(j, 512)
		if err != nil || len(plan) != 12 {
			t.Fatal("unexpected plan")
		}
		count, leaves := 0, 0
		for stepIndex, step := range plan {
			if len(step.IDs) == 0 {
				continue
			}
			leaves++
			sources := []podcastTranslationItem{}
			allowed := map[int]bool{}
			runes, nonASCII, escaped := 0, 0, 0
			for _, id := range step.IDs {
				source := j.Segments[id].Text
				if !utf8.ValidString(source) {
					t.Fatal("invalid UTF8 source")
				}
				runes += runeCount(source)
				if len(source) != runeCount(source) {
					nonASCII++
				}
				if strings.ContainsAny(source, "<>&\"\\\n\r\t") {
					escaped++
				}
				sources = append(sources, podcastTranslationItem{ID: id, Text: source})
				allowed[id] = true
				count++
			}
			input := map[string]any{"source_language": j.SourceLanguage, "target_language": j.TargetLanguage, "segments": sources, "child_summaries": []learningResult{}}
			encoded, err := json.Marshal(input)
			if err != nil || len(encoded) > 300000 {
				t.Fatal("input bound")
			}
			var roundtrip struct {
				Segments []podcastTranslationItem `json:"segments"`
			}
			if json.Unmarshal(encoded, &roundtrip) != nil || len(roundtrip.Segments) != len(step.IDs) {
				t.Fatal("roundtrip")
			}
			for _, s := range roundtrip.Segments {
				if !allowed[s.ID] || s.Text != j.Segments[s.ID].Text {
					t.Fatal("source/ID serialization mismatch")
				}
				quote := []rune(s.Text)
				if len(quote) > 500 {
					quote = quote[:500]
				}
				// Synthetic response copied from known supplied source; NOT historical output.
				if _, err := learningDecodeResult(syntheticSummaryCitation(s.ID, string(quote)), j, allowed, learningProfile{CEFR: "unknown"}, nil); err != nil {
					t.Fatal("available exact source rejected")
				}
			}
			t.Logf("leaf=%d ids=%d..%d segments=%d source_runes=%d input_bytes=%d nonASCII_segments=%d JSON_escape_segments=%d", stepIndex, step.IDs[0], step.IDs[len(step.IDs)-1], len(sources), runes, len(encoded), nonASCII, escaped)
		}
		if count != 1848 {
			t.Fatal("source omitted or duplicated")
		}
		t.Logf("read-only audit: segments=%d leaves=%d steps=%d source_runes=%d all exact-source synthetic citations accepted; actual rejected output unavailable", count, leaves, len(plan), chars)
	}
	if matches != 1 {
		t.Fatalf("target matches=%d", matches)
	}
}
