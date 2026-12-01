package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Explicit read-only operator audit. Never opens stores (which chmod/lock),
// creates a service, reads credentials or prints identities/content/digests.
func TestReadOnlyLiveSummaryAudit(t *testing.T) {
	root := os.Getenv("SUMMARY_AUDIT_ROOT")
	if root == "" {
		t.Skip("explicit read-only audit only")
	}
	raw, err := os.ReadFile(filepath.Join(root, "podcasts/jobs.json"))
	if err != nil {
		t.Fatal("jobs read failed")
	}
	var d podcastData
	if json.Unmarshal(raw, &d) != nil {
		t.Fatal("jobs decode failed")
	}
	for _, stored := range d.Jobs {
		j := storedPodcast(stored)
		if j.Summary == nil {
			continue
		}
		plan, _, err := learningPlanBounded(j, 512)
		if err != nil {
			t.Fatal("plan invalid")
		}
		ld := learningData{Profiles: map[string]learningProfile{}, Vocabulary: []learningVocabulary{}}
		b, e := os.ReadFile(filepath.Join(root, "learning", sessionHash(j.Owner)+".json"))
		if e == nil {
			if json.Unmarshal(b, &ld) != nil {
				t.Fatal("learning decode failed")
			}
		} else if !os.IsNotExist(e) {
			t.Fatal("learning read failed")
		}
		profile := learningGetProfile(&ld, j.SourceLanguage)
		source := make([]podcastSegment, len(j.Segments))
		for i, s := range j.Segments {
			source[i] = podcastSegment{Start: s.Start, End: s.End, Text: s.Text}
		}
		key := learningDigest([]any{"learning-v1", j.ID, j.SourceLanguage, j.TargetLanguage, learningDigest(source), profile.CEFR, ld.Vocabulary})
		cp := learningCheckpoint{}
		exists := false
		b, e = os.ReadFile(filepath.Join(root, "learning", sessionHash(j.Owner), key+".json"))
		if e == nil {
			exists = true
			if json.Unmarshal(b, &cp) != nil {
				t.Fatal("checkpoint decode failed")
			}
		} else if !os.IsNotExist(e) {
			t.Fatal("checkpoint read failed")
		}
		files, e := filepath.Glob(filepath.Join(root, "learning", sessionHash(j.Owner), "*.json"))
		if e != nil {
			t.Fatal("checkpoint inventory failed")
		}
		attempted, steps, only := false, 0, false
		if j.SummaryWork != nil {
			attempted = j.SummaryWork.Attempted
			steps = len(j.SummaryWork.Steps)
			only = j.SummaryWork.Only
		}
		out := map[string]any{"root_state": j.State, "segments": len(j.Segments), "summary_state": j.Summary.State, "summary_error_code": j.Summary.ErrorCode, "transcript_hash_matches": j.Summary.TranscriptHash == podcastTranscriptHash(j), "complete_checkpoint_valid": podcastSummaryCheckpointReady(j), "summary_plan_steps": len(plan), "summary_saved_steps": steps, "summary_attempted": attempted, "summary_only": only, "current_analysis_checkpoint_exists": exists, "current_analysis_checkpoint_steps": len(cp.Steps), "owner_analysis_checkpoint_files": len(files), "translation_pending": j.TranslationPending, "resume_pending": j.ResumePending}
		outb, _ := json.Marshal(out)
		fmt.Println(string(outb))
	}
	after, e := os.ReadFile(filepath.Join(root, "podcasts/jobs.json"))
	if e != nil || string(after) != string(raw) {
		t.Fatal("jobs changed during audit")
	}
}
