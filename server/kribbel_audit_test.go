package main

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func TestKribbelReadOnlyAudit(t *testing.T) {
	path := os.Getenv("KRIBBEL_AUDIT")
	if path == "" {
		t.Skip("explicit private read only audit")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal("read")
	}
	var d podcastData
	if json.Unmarshal(raw, &d) != nil {
		t.Fatal("decode")
	}
	for _, s := range d.Jobs {
		j := storedPodcast(s)
		if len(j.Segments) != 1582 {
			continue
		}
		planning := j
		planning.State = "translating"
		plan, _, e := learningPlanBounded(planning, 512)
		if e != nil {
			t.Fatal("plan")
		}
		fmt.Printf("target_1582 context_valid=%t steps_valid=%t hash_matches=%t plan=%d checkpoint_complete=%t summary_only=%t received_rejection_proven=%t\n", summaryWorkContextValid(j), podcastSummaryStepsValid(j, plan), j.Summary.TranscriptHash == podcastTranscriptHash(j), len(plan), podcastSummaryCheckpointReady(j), j.SummaryWork.Only, podcastSummaryRejectedImport(j))
	}
}
