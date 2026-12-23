package main

import (
	"reflect"
	"strings"
	"time"
)

type continuationConsent struct {
	Claim     string    `json:"original_claim"`
	Lease     time.Time `json:"original_lease"`
	UpdatedAt time.Time `json:"original_updated_at"`
}

func hasContinuation(j podcastJob) bool {
	return j.SummaryWork != nil && j.SummaryWork.Recovery != nil && j.SummaryWork.Recovery.Continuation != nil
}

func priorSummaryUnknown(j podcastJob) bool {
	for w := j.SummaryWork; w != nil && w.Recovery != nil; w = w.Recovery.PreviousWork {
		if w.Recovery.PreviousSummary.ErrorCode == "summary_outcome_unknown" {
			return true
		}
	}
	return false
}

// The attempted bit does not identify a send. Require a fully proven prefix,
// no receipt for the next step, and an independently complete translation.
func continuationToken(d podcastData, j podcastJob) string {
	s, w := j.Summary, j.SummaryWork
	if j.State != "completed" || j.Progress != 100 || j.Error != "" || j.ErrorCode != "" || j.ResumePending || !j.RecoveryAt.IsZero() || j.TranslationPending ||
		s == nil || s.State != "attention" || s.ErrorCode != "summary_outcome_unknown" || s.Result != nil || w == nil || !w.Attempted || w.Recovery != nil || w.Contract != summaryEvidenceVersionV2 || len(w.Steps) == 0 || len(w.Responses) != len(w.Steps) {
		return ""
	}
	if strings.TrimSpace(j.Claim) == "" || j.Lease.IsZero() || j.Lease.Before(j.CreatedAt) || j.Attempts < 1 || j.Attempts > 3 ||
		j.CreatedAt.IsZero() || j.UpdatedAt.Before(j.CreatedAt) || j.Resume == nil || j.SegmentationVersion != canonicalVersion || j.SourceVersion == "" ||
		j.Journal == nil || j.Journal.Queued != nil || j.Journal.IncompleteHistory || !validTranslationJournal(d, j) ||
		!forwardTranscript(j) || !podcastSummaryCheckpointReady(j) || s.TranscriptHash != podcastTranscriptHash(j) {
		return ""
	}
	matches := 0
	for _, row := range d.Jobs {
		if row.ID == j.ID {
			if row.Owner != j.Owner || row.TranslationGrantClaimed {
				return ""
			}
			matches++
		} else if podcastSameEpisode(storedPodcast(row), j) || (row.Owner == j.Owner && row.SourceLanguage == j.SourceLanguage &&
			(row.URL == j.URL || row.SourceURL == j.URL || j.SourceURL != "" && (row.URL == j.SourceURL || row.SourceURL == j.SourceURL))) {
			return ""
		}
	}
	plan, _, err := learningPlanBounded(j, 512)
	if matches != 1 || err != nil || len(plan) > 12 || len(w.Steps) >= len(plan) || !forwardReceiptSequence(w, plan, 0) || !podcastSummaryStepsValid(j, plan) {
		return ""
	}
	// Include the private fields omitted by the owner-facing job encoding.
	return learningDigest([]any{"explicit-summary-continuation-v1", j, j.Owner, j.Journal, j.Resume, j.Claim, j.Lease, w})
}

// Rebuild the exact original offer on a copy. The previous prefix remains
// immutable; only the new suffix may have a missing terminal receipt.
func validContinuation(d podcastData, j podcastJob) bool {
	if !hasContinuation(j) || j.Summary == nil {
		return false
	}
	s, w := j.Summary, j.SummaryWork
	r := w.Recovery
	prior := j
	orig := r.Continuation
	prior.State, prior.ResumePending, prior.Claim, prior.Lease, prior.UpdatedAt = "completed", false, orig.Claim, orig.Lease, orig.UpdatedAt
	prior.Summary, prior.SummaryWork = &r.PreviousSummary, r.PreviousWork
	if !w.Only || r.Final != nil || r.Token == "" || r.AcceptedAt.IsZero() || r.MaxSteps != 12 || r.TranscriptHash != s.TranscriptHash || r.TranscriptHash != prior.Summary.TranscriptHash || r.Token != continuationToken(d, prior) || w.Contract != prior.SummaryWork.Contract || w.ContextHash != prior.SummaryWork.ContextHash {
		return false
	}
	if j.State == "queued" {
		return j.ResumePending && j.Claim == "" && j.Lease.IsZero() && s.State == "pending" && s.ErrorCode == "" && s.Result == nil && !w.Attempted && len(w.Responses) == 0 && reflect.DeepEqual(w.Steps, prior.SummaryWork.Steps)
	}
	if j.ResumePending || (j.Claim == "") != j.Lease.IsZero() || (j.State != "completed" && (j.State != "translating" || j.Claim == "")) {
		return false
	}
	plan, _, err := learningPlanBounded(j, 512)
	if err != nil || !podcastSummaryStepsValid(j, plan) {
		return false
	}
	// No receipt is expected for an outstanding intent. Do not clear the stored marker.
	receipts := *w
	if s.State == "generating" || s.ErrorCode == "summary_outcome_unknown" {
		receipts.Attempted = false
	}
	if !forwardSummaryResponses(&receipts, plan) {
		return false
	}
	if s.State == "completed" {
		return !w.Attempted && s.ErrorCode == "" && len(w.Steps) == len(plan) && reflect.DeepEqual(s.Result, &w.Steps[len(plan)-1])
	}
	if s.Result != nil || len(w.Steps) >= len(plan) {
		return false
	}
	if s.State == "pending" || s.State == "generating" {
		return j.State == "translating" && s.ErrorCode == "" && w.Attempted == (s.State == "generating")
	}
	if s.State != "attention" {
		return false
	}
	switch s.ErrorCode {
	case "summary_invalid_output", "summary_outcome_unknown":
		return w.Attempted
	case "summary_interrupted", "summary_connection_required", "summary_budget_unavailable", "summary_model_unavailable", "summary_input_rejected":
		return !w.Attempted
	}
	return false
}

func stopContinuation(j *podcastJob) {
	j.State, j.ResumePending = "completed", false
	if j.Summary != nil && (j.Summary.State == "pending" || j.Summary.State == "generating") {
		j.Summary.State, j.Summary.ErrorCode = "attention", "summary_interrupted"
		if j.SummaryWork.Attempted {
			j.Summary.ErrorCode = "summary_outcome_unknown"
		}
	}
}
func burnContinuation(row *podcastStoredJob) {
	j := storedPodcast(*row)
	stopContinuation(&j)
	row.State, row.ResumePending, row.Claim, row.Lease = j.State, false, "", time.Time{}
}

func continuationCheckpoint(j podcastJob) string {
	return learningDigest([]any{j.Summary, j.SummaryWork})
}

// Worker-local compare-and-swap: even another snapshot of this claim cannot
// reuse an intent or rewind a committed response to the pending phase.
func validContinuationUpdate(d podcastData, current, next podcastJob) bool {
	if next.continuationPrior == nil || *next.continuationPrior != continuationCheckpoint(current) || !validContinuation(d, next) || !current.Lease.Equal(next.Lease) || !reflect.DeepEqual(current.SummaryWork.Recovery, next.SummaryWork.Recovery) {
		return false
	}
	if next.State == "completed" {
		s := *current.Summary
		current.Summary = &s
		stopContinuation(&current)
		return continuationCheckpoint(current) == continuationCheckpoint(next)
	}
	if next.State != "translating" {
		return false
	}
	a, b := current.SummaryWork, next.SummaryWork
	steps, responses := len(a.Steps), len(a.Responses)
	if len(b.Steps) < steps || len(b.Responses) < responses || !reflect.DeepEqual(a.Steps, b.Steps[:steps]) || responses > 0 && !reflect.DeepEqual(a.Responses, b.Responses[:responses]) {
		return false
	}
	if current.Summary.State == "pending" {
		return len(b.Steps) == steps && len(b.Responses) == responses && (!b.Attempted || next.Summary.State == "generating")
	}
	if current.Summary.State != "generating" {
		return false
	}
	if next.Summary.ErrorCode == "summary_outcome_unknown" {
		return len(b.Steps) == steps
	}
	if next.Summary.ErrorCode == "summary_invalid_output" {
		return len(b.Steps) == steps && len(b.Responses) == responses+1
	}
	return !b.Attempted && len(b.Steps) == steps+1 && (next.Summary.State == "pending" || next.Summary.State == "completed")
}
