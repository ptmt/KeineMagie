package main

import (
	"encoding/json"
	"os"
	"testing"
)

// Pure, read-only opt-in audit; never opens a store or constructs a provider.
// Output is bounded counts only; private prose and consent tokens never escape.
func TestSummaryEvidencePrivateSnapshot(t *testing.T) {
	path := os.Getenv("SUMMARY_AUDIT_SNAPSHOT")
	if path == "" {
		t.Skip("private snapshot audit is opt-in and read-only")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("snapshot unavailable")
	}
	var d podcastData
	if json.Unmarshal(raw, &d) != nil {
		t.Fatal("snapshot decode")
	}
	found := 0
	for _, stored := range d.Jobs {
		j := storedPodcast(stored)
		if len(j.Segments) != 1848 || j.SummaryWork == nil {
			continue
		}
		found++
		before := learningDigest(j.SummaryWork)
		segments := learningDigest(j.Segments)
		if podcastSummaryRecoveryToken(d, j) == "" {
			t.Fatal("current explicit recovery unavailable")
		}
		attempts := 0
		for w := j.SummaryWork; w != nil; {
			attempts++
			if len(w.Steps) != 0 {
				t.Fatal("unexpected saved history")
			}
			if w.Recovery == nil {
				break
			}
			w = w.Recovery.PreviousWork
		}
		if attempts != 4 {
			t.Fatal("unexpected history count")
		}
		plan, _, err := learningPlanBounded(j, 512)
		if err != nil || len(plan) != 12 {
			t.Fatal("plan")
		}
		leaves, units := 0, 0
		for _, step := range plan {
			if len(step.IDs) == 0 {
				continue
			}
			leaves++
			evidence, err := summaryEvidenceForStep(j, step, nil)
			if err != nil {
				t.Fatal("evidence construction")
			}
			units += len(evidence)
			// Every selectable real-source unit survives the production decoder exactly.
			for _, unit := range evidence {
				one := []summaryEvidence{unit}
				result, err := summaryDecodeEvidence(evidenceTestWire(t, j, one), j, one, nil)
				if err != nil || result.Narrative[0].Citations[0].Quote != unit.Text {
					t.Fatal("exact span did not resolve")
				}
			}
		}
		if leaves != 8 || learningDigest(j.SummaryWork) != before || learningDigest(j.Segments) != segments {
			t.Fatal("audit changed input")
		}
		t.Logf("attempts=%d saved=0 source_segments=%d plan=%d leaves=%d reductions=%d exact_units=%d explicit_offer=true paid_calls=0", attempts, len(j.Segments), len(plan), leaves, len(plan)-leaves, units)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(raw) != string(after) || found != 1 {
		t.Fatal("snapshot preservation/match")
	}
}
