package main

import (
	"reflect"
	"strings"
	"time"
)

func forwardPodcasts(d podcastData) (bool, error) {
	for key, b := range d.Budgets {
		if !forwardHash.MatchString(key) || !forwardDate(time.DateOnly, b.Day) || b.Attempts < 0 || b.Attempts > 4 {
			return false, errForwardStore
		}
	}
	subs := map[[2]string]bool{}
	for _, s := range d.Subscriptions {
		key := [2]string{s.Owner, s.ID}
		if _, e := podcastURL(s.URL); e != nil || strings.TrimSpace(s.Owner) == "" || strings.TrimSpace(s.ID) == "" || subs[key] || s.Refreshing || s.RefreshClaim != "" || !s.RefreshLease.IsZero() || s.Failures < 0 || s.RefreshedAt.IsZero() {
			return false, errForwardStore
		}
		subs[key] = true
		episodes, urls := forwardIDs{}, forwardIDs{}
		for _, ep := range s.Episodes {
			if _, e := podcastURL(ep.URL); e != nil || !episodes.add(ep.ID) || !urls.add(ep.URL) || ep.Preparation != nil {
				return false, errForwardStore
			}
		}
	}
	ids := forwardIDs{}
	uncertain := false
	var recovered bool
	var markerOwner string
	// Index both feed identity and enclosure fallback. Distinct feed
	// GUIDs may share audio, but an unassociated URL matches either.
	feeds := map[[4]string]bool{}
	type link struct{ any, direct, historical, alias bool }
	links := map[[3]string]link{}
	for _, row := range d.Jobs {
		j := storedPodcast(row)
		if !ids.add(j.ID) || strings.TrimSpace(j.Owner) == "" || !learningLanguage(j.SourceLanguage) || !learningLanguage(j.TargetLanguage) || j.SourceLanguage == j.TargetLanguage || (j.FeedID == "") != (j.EpisodeID == "") {
			return false, errForwardStore
		}
		if _, e := podcastURL(j.URL); e != nil {
			return false, errForwardStore
		}
		if j.SourceURL != "" {
			if _, e := podcastURL(j.SourceURL); e != nil {
				return false, errForwardStore
			}
		}
		if row.TranslationGrantClaimed || row.DeletionProhibited || row.TranslationRecovery != nil || row.Coverage != nil || len(row.TranscriptUnits) > 0 {
			return false, errForwardStore
		}
		if j.State != "completed" && j.State != "failed" && j.State != "canceled" || podcastActive(j.State) || j.ResumePending || !j.RecoveryAt.IsZero() {
			return false, errForwardStore
		}
		// Both canonical writers gate claim and restart on active state. A
		// retained pair is evidence, not a grant. Never repair it here.
		if (j.Claim == "") != j.Lease.IsZero() || j.Claim != "" && (strings.TrimSpace(j.Claim) == "" || j.Attempts < 1 || j.State == "canceled" || j.Lease.Before(j.CreatedAt)) {
			return false, errForwardStore
		}
		doubleUnknown := j.TranslationPending && j.Summary != nil && j.Summary.ErrorCode == "summary_outcome_unknown"
		if j.TranslationPending {
			// These are pins on inert checkpoints, not proof of dispatch.
			if markerOwner != "" && markerOwner != j.Owner {
				return false, errForwardStore
			}
			markerOwner = j.Owner
			if forwardRecoveredSummary(j) {
				if recovered {
					return false, errForwardStore
				}
				recovered = true
			} else if !doubleUnknown && !hasFinalReduction(j) && j.Journal == nil {
				history := historicalJournal(d, j)
				if history == nil || j.RecoveryAttempts != 0 {
					return false, errForwardStore
				}
				prefix := history.Historical[0][0]
				// Saving a batch advances progress; a subsequent claim resets it
				// to the translation baseline until another batch is saved.
				if j.Progress != 50+prefix*49/len(j.Segments) && !(j.Attempts > 1 && j.Progress == 50) {
					return false, errForwardStore
				}
			}
			uncertain = true
		} else if j.ErrorCode == "provider_outcome_uncertain" {
			return false, errForwardStore
		}
		if j.CreatedAt.IsZero() || j.UpdatedAt.Before(j.CreatedAt) || j.Attempts < 0 || j.Attempts > 3 || j.Progress < 0 || j.Progress > 100 || j.RecoveryPolicy < 0 || j.RecoveryPolicy > 2 || j.RecoveryAttempts < 0 || j.RecoveryAttempts > 3 {
			return false, errForwardStore
		}
		if !forwardTranscript(j) || j.Journal != nil && j.Journal.Queued != nil || !validTranslationJournal(d, j) {
			return false, errForwardStore
		}
		if j.State == "completed" && (j.Progress != 100 || j.ErrorCode != "" || j.Error != "" || !podcastSummaryCheckpointReady(j)) {
			return false, errForwardStore
		}
		// The server infers an interrupted legacy dispatch even without a
		// translation_pending field. A hash pin cannot resolve a missing outcome.
		if j.RecoveryPolicy == 0 && len(j.Segments) > 0 && j.State != "completed" && j.ErrorCode != "provider_invalid_output" && !podcastSummaryOnlyReady(j) {
			return false, errForwardStore
		}
		if j.ErrorCode == "summary_outcome_unknown" {
			return false, errForwardStore
		}
		if hasContinuation(j) {
			if j.State != "completed" || !validContinuation(d, j) {
				return false, errForwardStore
			}
			uncertain = true
		} else if hasFinalReduction(j) && j.Journal != nil {
			// The original uncertainty survives even after every batch is saved.
			if j.State != "completed" && j.State != "failed" || len(j.Journal.Historical) == 0 || j.TranslationPending != (j.State == "failed") || j.TranslationPending == podcastSummaryCheckpointReady(j) {
				return false, errForwardStore
			}
			uncertain = true
		} else if finalReduction(j) {
			if !validFinalReduction(d, j, false) {
				return false, errForwardStore
			}
		} else if continuationToken(d, j) != "" {
			uncertain = true
		} else if doubleUnknown {
			if !forwardDoubleUnknown(j) {
				return false, errForwardStore
			}
		} else {
			u, e := forwardSummary(j)
			if e != nil {
				return false, e
			}
			uncertain = uncertain || u || j.Journal.uncertain() || j.Journal != nil && j.Journal.IncompleteHistory
		}
		if j.FeedID != "" {
			key := [4]string{j.Owner, j.SourceLanguage, j.FeedID, j.EpisodeID}
			if feeds[key] {
				return false, errForwardStore
			}
			feeds[key] = true
		}
		for _, url := range []string{j.URL, j.SourceURL} {
			if url == "" {
				continue
			}
			key := [3]string{j.Owner, j.SourceLanguage, url}
			prev := links[key]
			if url == j.URL && (prev.direct || prev.any && j.FeedID == "") || prev.historical || prev.alias && forwardHistorical(j) {
				return false, errForwardStore
			}
			if url == j.URL {
				prev.any = true
				prev.direct = j.FeedID == ""
			}
			prev.alias = true
			prev.historical = forwardHistorical(j)
			links[key] = prev
			if j.SourceURL == j.URL {
				break
			}
		}
	}
	return uncertain, nil
}

func forwardHistorical(j podcastJob) bool {
	return j.TranslationPending || j.RecoveryPolicy == 1 || j.Journal != nil && len(j.Journal.Historical) > 0
}

func forwardTranscript(j podcastJob) bool {
	// A complete ASR checkpoint is immutable source evidence. Incomplete
	// checkpoints and resume_pending are never admitted.
	if r := j.Resume; r != nil && (!r.Complete || !forwardHash.MatchString(r.Digest) || r.Bytes <= 0 || r.Bytes > podcastMaxBytes || r.Config != "base:v1:"+j.SourceLanguage || r.End <= 0 || r.End > podcastMaxDuration || len(j.Segments) == 0) {
		return false
	}
	if j.SourceVersion == "" && len(j.RawSegments) > 0 || len(j.RawSegments) > podcastMaxSegments || len(j.Segments) > podcastMaxSegments {
		return false
	}
	for _, segments := range [][]podcastSegment{j.RawSegments, j.Segments} {
		previous := 0.0
		for _, s := range segments {
			if s.Start < previous || s.End <= s.Start || s.End > podcastMaxDuration || j.Resume != nil && s.End > j.Resume.End || runeCount(s.Text) > podcastMaxSegmentCharacters || s.Translation != "" && strings.TrimSpace(s.Translation) == "" {
				return false
			}
			if j.SourceVersion == "" && (s.CanonicalID != "" || len(s.Provenance) > 0 || strings.TrimSpace(s.Text) == "") {
				return false
			}
			// Preclude overflow in provenance arithmetic before canonical validation.
			for _, p := range s.Provenance {
				if p.UnitFrom < 0 || p.UnitTo <= p.UnitFrom || p.UnitTo > 600 || p.From < 0 || p.To <= p.From {
					return false
				}
			}
			previous = s.Start
		}
	}
	return validateCanonicalSource(j) == nil
}

// Apply the original checkpoint constraints to a failed replacement.
// Journal validation below also verifies the exact suffix and every receipt.
func forwardHistoricalStop(j podcastJob) bool {
	if j.State != "failed" || j.Claim == "" || j.Attempts < 1 || j.RecoveryAttempts != 0 || len(j.Segments) == 0 || len(j.Journal.Historical[0]) == 0 {
		return false
	}
	quota := j.ErrorCode == "" && j.Error == "personal translation quota insufficient for remaining batches; retry later (saved progress retained)"
	if !quota && (j.ErrorCode != "provider_outcome_uncertain" || len(j.Journal.Attempts) == 0) {
		return false
	}
	prefix := j.Journal.Historical[0][0]
	completed := 0
	for i, s := range j.Segments {
		if s.Translation != "" {
			completed++
		} else if i < prefix {
			return false
		}
	}
	return completed < len(j.Segments) && (j.Progress == 50+completed*49/len(j.Segments) ||
		completed == prefix && j.Attempts > 1 && j.Progress == 50)
}

func validTranslationJournal(d podcastData, j podcastJob) bool {
	return validateTranslationReceipts(d, j, false)
}

// A current worker records completed invalid output separately from an
// ambiguous send. Only explicit standalone retries opt into this outcome;
// do not broaden the offline forward-import contract.
func validateTranslationReceipts(d podcastData, j podcastJob, explicitRetry bool) bool {
	l := j.Journal
	if l == nil {
		return j.RecoveryPolicy != 2 || j.State != "completed"
	}
	postReduction := hasFinalReduction(j) && len(l.Historical) > 0
	// A consumed historical grant is a sealed prospective plan even if
	// admission stopped before the first send. Never infer a dispatch.
	stopped := j.TranslationPending && !hasFinalReduction(j) && len(l.Historical) > 0
	if j.RecoveryPolicy != 2 || strings.TrimSpace(l.Generation) == "" || l.Seal != l.digest(j) {
		return false
	}
	if !stopped && !postReduction && (j.TranslationPending || len(l.Attempts) == 0) {
		return false
	}
	if postReduction && l.Attempts == nil {
		return false
	}
	if stopped {
		if !forwardHistoricalStop(j) {
			return false
		}
	} else if l.uncertain() && !postReduction && !podcastSummaryCheckpointReady(j) {
		return false
	}
	historicalBatches := map[string]bool{}
	if len(l.Historical) > 0 {
		if !l.IncompleteHistory || l.HistoricalContext != historicalContext(j) || !historicalSourceValid(d, j) {
			return false
		}
		source := append([]podcastSegment(nil), j.Segments...)
		for i := range source {
			source[i].Translation = ""
		}
		plan, e := podcastTranslationBatches(source)
		if e != nil || len(l.Historical) > len(plan) || (len(l.Historical) == len(plan)) != postReduction {
			return false
		}
		for i, positions := range l.Historical {
			historicalBatches[learningDigest(positions)] = true
			batch := plan[len(plan)-len(l.Historical)+i]
			if len(batch) != len(positions) {
				return false
			}
			for k, p := range positions {
				if batch[k].ID != p {
					return false
				}
			}
		}
	} else if l.HistoricalContext != "" {
		return false
	}
	saved := make([]bool, len(j.Segments))
	for _, a := range l.Attempts {
		if len(a.Positions) == 0 || len(a.Positions) > 64 || !forwardHash.MatchString(a.ModelHash) || a.Action != "import" && a.Action != "continue" && a.Action != "retry" {
			return false
		}
		if len(historicalBatches) > 0 && (a.Action != "retry" || !historicalBatches[learningDigest(a.Positions)]) {
			return false
		}
		switch a.Outcome {
		case "saved":
			if a.Cause != "" {
				return false
			}
		case "unknown":
			if a.Cause != "gateway" && a.Cause != "interrupted" && podcastFailureCode(a.Cause).Code != a.Cause {
				return false
			}
		case "invalid":
			if (!explicitRetry && len(historicalBatches) == 0) || a.Cause != "provider_invalid_output" {
				return false
			}
		case "rejected":
			if podcastFailureCode(a.Cause).Code != a.Cause || a.Cause == "provider_outcome_uncertain" {
				return false
			}
		default:
			return false
		}
		prev := -1
		for _, p := range a.Positions {
			if p <= prev || p >= len(saved) || saved[p] {
				return false
			}
			if a.Outcome == "saved" {
				if j.Segments[p].Translation == "" {
					return false
				}
				saved[p] = true
			}
			prev = p
		}
	}
	for i, s := range j.Segments {
		// An old saved prefix predates the journal. Every translated
		// position in the historical replacement plan still needs a receipt.
		needsReceipt := !l.IncompleteHistory || len(l.Historical) > 0 && i >= l.Historical[0][0]
		if s.Translation != "" && !saved[i] && needsReceipt {
			return false
		}
	}
	return true
}

// Summary-only replacement did not settle the old translation marker.
// This is a candidate for offline preservation only: forwardSummary must
// still authenticate the complete chain and the final evidence checkpoint.
func forwardRecoveredSummary(j podcastJob) bool {
	w := j.SummaryWork
	return j.TranslationPending && j.RecoveryPolicy == 0 && j.Journal == nil && j.SourceVersion == "" &&
		j.State == "completed" && j.Claim != "" && j.Resume != nil && podcastSummaryOnlyReady(j) &&
		j.Summary.State == "completed" && w.Contract == summaryEvidenceVersion && len(w.Responses) > 0 &&
		w.Recovery != nil && w.Recovery.PreviousWork != nil && w.Recovery.PreviousWork.Recovery != nil
}

// Offline preservation only. Neither a missing reduction receipt nor an
// empty translation prefix identifies a safe retry. Never synthesize a journal.
func forwardDoubleUnknown(j podcastJob) bool {
	s, w := j.Summary, j.SummaryWork
	if j.State != "failed" || j.ErrorCode != "provider_outcome_uncertain" || !j.TranslationPending ||
		j.RecoveryPolicy != 1 || j.RecoveryAttempts != 0 || j.Journal != nil || j.Attempts != 1 || j.Progress != 50 ||
		j.Claim == "" || j.Lease.IsZero() || j.SourceVersion == "" || j.Resume == nil || !j.Resume.Complete ||
		s == nil || s.State != "attention" || s.ErrorCode != "summary_outcome_unknown" || s.Result != nil ||
		s.TranscriptHash != podcastTranscriptHash(j) || w == nil || !w.Attempted || w.Only || w.Recovery != nil ||
		!summaryEvidenceContract(w.Contract) || !summaryWorkContextValid(j) {
		return false
	}
	for _, segments := range [][]podcastSegment{j.RawSegments, j.Segments} {
		for _, segment := range segments {
			if segment.Translation != "" {
				return false
			}
		}
	}
	if batches, err := podcastTranslationBatches(j.Segments); err != nil || len(batches) == 0 {
		return false
	}
	j.State = "translating" // Reconstruct the original import plan on a copy.
	plan, _, err := learningPlanBounded(j, 512)
	next := len(w.Steps)
	return err == nil && next > 0 && next < len(plan) && len(plan[next].Children) > 0 &&
		len(w.Responses) == next && forwardReceiptSequence(w, plan, 0) && podcastSummaryStepsValid(j, plan)
}

func forwardSummary(j podcastJob) (bool, error) {
	return validateSummaryHistory(j, false)
}

func validateSummaryHistory(j podcastJob, queuedOnly bool) (bool, error) {
	s, w := j.Summary, j.SummaryWork
	if s == nil {
		if w != nil {
			return false, errForwardStore
		}
		return false, nil
	}
	if w == nil || s.TranscriptHash != podcastTranscriptHash(j) || !summaryWorkContextValid(j) {
		return false, errForwardStore
	}
	planning := j
	planning.State = "completed"
	plan, _, e := learningPlanBounded(planning, 512)
	if e != nil || !forwardSummaryResponses(w, plan) || !podcastSummaryStepsValid(planning, plan) {
		return false, errForwardStore
	}
	switch s.State {
	case "pending":
		if !queuedOnly || !w.Only || w.Attempted || s.ErrorCode != "" || s.Result != nil || len(w.Steps) >= len(plan) {
			return false, errForwardStore
		}
	case "completed":
		if w.Attempted || s.ErrorCode != "" || s.Result == nil || len(w.Steps) != len(plan) || len(w.Steps) == 0 || !reflect.DeepEqual(*s.Result, w.Steps[len(w.Steps)-1]) {
			return false, errForwardStore
		}
	case "attention":
		if s.Result != nil || len(w.Steps) >= len(plan) {
			return false, errForwardStore
		}
		switch s.ErrorCode {
		case "summary_invalid_output":
			if !w.Attempted {
				return false, errForwardStore
			}
		case "summary_connection_required", "summary_budget_unavailable", "summary_model_unavailable", "summary_input_rejected":
			if w.Attempted {
				return false, errForwardStore
			}
		default:
			return false, errForwardStore
		}
	default:
		return false, errForwardStore
	}
	// Recompute each prior authorization from the exact previous snapshot.
	// The prior work must itself have qualified for a bounded replacement.
	for next := w; next.Recovery != nil; next = next.Recovery.PreviousWork {
		r := next.Recovery
		if r.PreviousWork == nil || r.PreviousSummary.Result != nil || r.AcceptedAt.IsZero() || r.MaxSteps != 12 || r.TranscriptHash != s.TranscriptHash || r.Token == "" {
			return false, errForwardStore
		}
		planning.Summary = &r.PreviousSummary
		planning.SummaryWork = r.PreviousWork
		token := podcastSummaryRecoveryToken(podcastData{}, planning)
		if token == "" || !forwardSummaryResponses(r.PreviousWork, plan) {
			return false, errForwardStore
		}
		// Pre-5a8927e replacements hashed the prior snapshot without an
		// evidence context. Only verify nested legacy-to-legacy receipts
		// beneath a current token; never offer or accept v1 for admission.
		if token == r.Token {
			// The v2 writer upgrades an empty plan, otherwise it preserves
			// every inherited checkpoint under the original contract.
			contract := r.PreviousWork.Contract
			if len(r.PreviousWork.Steps) == 0 {
				contract = summaryEvidenceVersion
			}
			if next.Contract != contract {
				return false, errForwardStore
			}
		} else if next == w || !forwardRecoveredSummary(j) || next.Contract != "" || r.PreviousWork.Contract != "" ||
			learningDigest([]any{"summary-recovery-v1", j.Owner, j.ID, planning.Summary, planning.SummaryWork}) != r.Token {
			return false, errForwardStore
		}
	}
	return w.Attempted || w.Recovery != nil, nil
}

// Older checkpoints predate response receipts. Where present, each receipt
// belongs to this work's suffix of the plan, after inherited steps.
func forwardSummaryResponses(w *podcastSummaryWork, plan []learningStep) bool {
	base := 0
	if r := w.Recovery; r != nil {
		if r.PreviousWork == nil || !w.Only {
			return false
		}
		base = len(r.PreviousWork.Steps)
		if base > len(w.Steps) || !reflect.DeepEqual(w.Steps[:base], r.PreviousWork.Steps) {
			return false
		}
	}
	// Only original legacy work can predate receipt recording. Evidence
	// contracts and replacements must cover their full attempted suffix.
	if len(w.Responses) == 0 && w.Contract == "" && w.Recovery == nil {
		return true
	}
	count := len(w.Steps) - base
	if w.Attempted {
		count++
	}
	return len(w.Responses) == count && forwardReceiptSequence(w, plan, base)
}

func forwardReceiptSequence(w *podcastSummaryWork, plan []learningStep, base int) bool {
	if base+len(w.Responses) > len(plan) {
		return false
	}
	var last time.Time
	for i, r := range w.Responses {
		index := base + i
		stage := "leaf"
		if len(plan[index].Children) > 0 {
			stage = "reduction"
		}
		if r.Step != index || r.Stage != stage || r.Model == "" || r.ReceivedAt.IsZero() || r.ReceivedAt.Before(last) || !forwardHash.MatchString(r.OutputDigest) || r.OutputBytes <= 0 {
			return false
		}
		last = r.ReceivedAt
		if index < len(w.Steps) {
			if r.Reason != "valid" || r.Citation != nil {
				return false
			}
		} else if !forwardSummaryRejection(w, plan[index], r) {
			return false
		}
	}
	return true
}

func forwardSummaryRejection(w *podcastSummaryWork, step learningStep, r podcastSummaryResponse) bool {
	evidence := summaryEvidenceContract(w.Contract)
	if c := r.Citation; c != nil {
		if evidence || r.Reason != "citation" {
			return false
		}
		allowed := map[int]bool{}
		for _, id := range step.IDs {
			allowed[id] = true
		}
		for _, child := range step.Children {
			if child < 0 || child >= len(w.Steps) {
				return false
			}
			learningResultIDs(w.Steps[child], allowed)
		}
		return c.Reason == "segment_id" && !allowed[c.SegmentID] || c.Reason == "quote_not_verbatim" && allowed[c.SegmentID]
	}
	switch r.Reason {
	case "schema", "citation": // Early legacy writers did not record citation diagnostics.
		return true
	case "child_citation":
		return len(step.Children) > 0
	case "recommendations":
		return !evidence
	case "evidence_context", "phrase_evidence":
		return evidence
	}
	return false
}
