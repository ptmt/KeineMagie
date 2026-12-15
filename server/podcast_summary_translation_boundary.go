package main

import (
	"encoding/hex"
	"time"
)

// A received rejection is not an unknown send. This narrow predicate recognizes
// the original-import receipt sequence only; it never clears Attempted, rewrites
// receipts, authorizes a summary retry, or repairs an uncertain recovery chain.
func podcastSummaryRejectedImport(j podcastJob) bool {
	w := j.SummaryWork
	if (j.RecoveryPolicy != 1 && j.RecoveryPolicy != 2) || j.Summary == nil || j.Summary.State != "attention" || (j.Summary.ErrorCode != "summary_invalid_output" && j.Summary.ErrorCode != "summary_outcome_unknown") || w == nil || !w.Attempted || w.Only || w.Recovery != nil || j.Resume == nil || !j.Resume.Complete || j.Summary.TranscriptHash != podcastTranscriptHash(j) || !summaryWorkContextValid(j) || len(w.Responses) != len(w.Steps)+1 {
		return false
	}
	planning := j
	planning.State = "translating"
	plan, _, err := learningPlanBounded(planning, 512)
	if err != nil || len(w.Steps) >= len(plan) || !podcastSummaryStepsValid(j, plan) {
		return false
	}
	var previous time.Time
	for i, r := range w.Responses {
		stage := "leaf"
		if len(plan[i].Children) > 0 {
			stage = "reduction"
		}
		digest, e := hex.DecodeString(r.OutputDigest)
		if r.Step != i || r.Stage != stage || r.Model == "" || r.ReceivedAt.IsZero() || r.ReceivedAt.Before(previous) || r.OutputBytes <= 0 || e != nil || len(digest) != 32 {
			return false
		}
		previous = r.ReceivedAt
		if i < len(w.Steps) {
			if r.Reason != "valid" {
				return false
			}
			continue
		}
		switch r.Reason {
		case "schema", "citation", "recommendations", "child_citation", "evidence_context", "phrase_evidence", "validation":
		default:
			return false
		}
	}
	return true
}

// Keep the summary identity fence for every twin and every genuinely unknown
// outcome. Only this job's proven rejection may coexist with its independent,
// already-admitted translation continuation. Translation has its own fence.
func podcastSummaryBlocksPreparation(d podcastData, j podcastJob) bool {
	for _, other := range d.Jobs {
		if !podcastSameEpisode(storedPodcast(other), j) {
			continue
		}
		if other.ID == j.ID && podcastSummaryRejectedImport(storedPodcast(other)) {
			continue
		}
		if (other.SummaryWork != nil && other.SummaryWork.Attempted) || (other.Summary != nil && (other.Summary.ErrorCode == "summary_outcome_unknown" || other.Summary.ErrorCode == "summary_invalid_output")) {
			return true
		}
	}
	return false
}
