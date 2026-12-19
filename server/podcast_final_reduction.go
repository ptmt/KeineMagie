package main

import (
	"reflect"
	"time"
)

// A single replacement of the missing root, never permission to translate.
// Preserve the original claim evidence when assigning the replacement claim.
type finalReductionConsent struct {
	Claim string    `json:"original_claim"`
	Lease time.Time `json:"original_lease"`
}

// Once translation consent creates a journal, the final reduction is
// evidence only. Claim, cancel and startup must consume the translation grant.
func finalReduction(j podcastJob) bool {
	return j.Journal == nil && hasFinalReduction(j)
}
func hasFinalReduction(j podcastJob) bool {
	return j.SummaryWork != nil && j.SummaryWork.Recovery != nil && j.SummaryWork.Recovery.Final != nil
}
func finalReductionToken(d podcastData, j podcastJob) string {
	if j.State != "failed" || j.ResumePending || !j.RecoveryAt.IsZero() || j.SegmentationVersion != canonicalVersion || validateCanonicalSource(j) != nil || !forwardTranscript(j) || !forwardDoubleUnknown(j) {
		return ""
	}
	matches := 0
	for _, row := range d.Jobs {
		if row.ID == j.ID {
			if row.Owner != j.Owner || row.TranslationGrantClaimed {
				return ""
			}
			matches++
		} else if podcastSameEpisode(storedPodcast(row), j) {
			return ""
		}
	}
	if matches != 1 {
		return ""
	}
	planning := j
	planning.State = "translating"
	plan, _, err := learningPlanBounded(planning, 512)
	if err != nil || len(plan) > 12 || len(plan) != len(j.SummaryWork.Steps)+1 {
		return ""
	}
	return learningDigest([]any{"explicit-final-reduction-v1", j.Owner, j.ID, j.SourceVersion, j.Resume, j.Claim, j.Lease, j.Summary, j.SummaryWork})
}
func validFinalReduction(d podcastData, j podcastJob, queued bool) bool {
	if !finalReduction(j) || j.Summary == nil {
		return false
	}
	w := j.SummaryWork
	r := w.Recovery
	original := j
	original.Claim, original.Lease = r.Final.Claim, r.Final.Lease
	original.State, original.ResumePending = "failed", false
	original.Summary, original.SummaryWork = &r.PreviousSummary, r.PreviousWork
	if !w.Only || r.Token == "" || r.AcceptedAt.IsZero() || r.MaxSteps != 12 || r.TranscriptHash != j.Summary.TranscriptHash || r.TranscriptHash != original.Summary.TranscriptHash || r.Token != finalReductionToken(d, original) || w.Contract != r.PreviousWork.Contract || w.ContextHash != r.PreviousWork.ContextHash {
		return false
	}
	if queued {
		return j.State == "queued" && j.ResumePending && j.Claim == "" && j.Lease.IsZero() && j.Summary.State == "pending" && j.Summary.Result == nil && j.Summary.ErrorCode == "" && !w.Attempted && len(w.Responses) == 0 && reflect.DeepEqual(w.Steps, r.PreviousWork.Steps)
	}
	if j.State != "failed" || j.ResumePending {
		return false
	}
	j.State = "translating"
	plan, _, err := learningPlanBounded(j, 512)
	if err != nil || !podcastSummaryStepsValid(j, plan) {
		return false
	}
	if j.Summary.State == "completed" {
		return !w.Attempted && j.Summary.ErrorCode == "" && len(w.Steps) == len(plan) && reflect.DeepEqual(j.Summary.Result, &w.Steps[len(plan)-1]) && forwardSummaryResponses(w, plan)
	}
	if j.Summary.State != "attention" || j.Summary.Result != nil || !reflect.DeepEqual(w.Steps, r.PreviousWork.Steps) {
		return false
	}
	switch j.Summary.ErrorCode {
	case "summary_outcome_unknown":
		return w.Attempted && len(w.Responses) == 0
	case "summary_invalid_output":
		return w.Attempted && forwardSummaryResponses(w, plan)
	case "summary_interrupted", "summary_connection_required", "summary_budget_unavailable", "summary_model_unavailable", "summary_input_rejected":
		return !w.Attempted && len(w.Responses) == 0
	}
	return false
}

// Structural gate for reading a consumed grant. Admission and claim also
// verify the complete batch plan, receipts and original reduction token.
func postReductionJournal(j podcastJob) bool {
	l := j.Journal
	return hasFinalReduction(j) && j.Summary != nil && j.Summary.State == "completed" && j.SummaryWork.Only && !j.SummaryWork.Attempted &&
		j.RecoveryPolicy == 2 && l != nil && l.IncompleteHistory && len(l.Historical) > 0 && l.HistoricalContext == historicalContext(j)
}

// Revalidate the replacement against the zero-prefix checkpoint on a copy.
// The journal independently authenticates all translations since that point.
func validPostReductionTranslation(d podcastData, j podcastJob) bool {
	if !hasFinalReduction(j) || j.Summary == nil || j.Summary.State != "completed" {
		return false
	}
	if j.Journal != nil {
		if !postReductionJournal(j) {
			return false
		}
		j.Segments = append([]podcastSegment(nil), j.Segments...)
		for i := range j.Segments {
			j.Segments[i].Translation = ""
		}
		j.State, j.ErrorCode, j.ResumePending = "failed", "provider_outcome_uncertain", false
		j.Progress, j.TranslationPending, j.RecoveryPolicy, j.Journal = 50, true, 1, nil
	}
	return validFinalReduction(d, j, false)
}
func stopFinalReduction(j *podcastJob) {
	j.State, j.ErrorCode, j.ResumePending = "failed", "provider_outcome_uncertain", false
	if j.Summary != nil && (j.Summary.State == "pending" || j.Summary.State == "generating") {
		j.Summary.State, j.Summary.ErrorCode = "attention", "summary_interrupted"
		if j.SummaryWork.Attempted {
			j.Summary.ErrorCode = "summary_outcome_unknown"
		}
	}
}
func burnFinalReduction(row *podcastStoredJob) {
	job := storedPodcast(*row)
	stopFinalReduction(&job)
	row.State, row.ErrorCode = job.State, job.ErrorCode
	row.Claim, row.Lease, row.ResumePending = "", time.Time{}, false
}
