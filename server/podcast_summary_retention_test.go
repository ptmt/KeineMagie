package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPodcastUncertainSummaryCannotDeleteAndReimport(t *testing.T) {
	for _, state := range []string{"canceled", "completed"} {
		t.Run(state, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "jobs.json")
			s, err := openPodcastStore(path)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			if _, err = s.create("owner", "https://example.com/summary.mp3", "de", now); err != nil {
				t.Fatal(err)
			}
			j, err := s.claim(now)
			if err != nil {
				t.Fatal(err)
			}
			j.Summary = &podcastSummary{State: "attention", ErrorCode: "summary_outcome_unknown"}
			j.SummaryWork = &podcastSummaryWork{Attempted: true}
			if state == "completed" {
				j.State = state
			}
			if err = s.update(j); err != nil {
				t.Fatal(err)
			}
			if state == "canceled" {
				if _, err = s.mutate("owner", j.ID, "cancel", now); err != nil {
					t.Fatal(err)
				}
			}
			s, err = openPodcastStore(path)
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.mutate("owner", j.ID, "delete", now); err == nil {
				t.Fatal("uncertain summary identity deleted; reimport would resend")
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("refused deletion changed durable bytes", err)
			}
			replay, err := s.create("owner", j.URL, "de", now)
			if err != nil {
				t.Fatal(err)
			}
			if replay.ID != j.ID || replay.SummaryWork == nil || !replay.SummaryWork.Attempted {
				t.Fatal("reimport lost uncertainty identity")
			}
		})
	}
}
