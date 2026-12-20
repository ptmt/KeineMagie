package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Positions are zero based, ordered, and resolve to either numeric wire IDs or
// canonical string IDs through the sealed source. Never store provider prose.
type translationAttempt struct {
	Positions []int  `json:"positions"`
	Outcome   string `json:"outcome"`
	Cause     string `json:"cause"`
	Action    string `json:"action"`
	ModelHash string `json:"model_hash"`
}
type translationJournal struct {
	HistoricalContext string `json:"historical_context,omitempty"`
	// Historical is a prospective plan, NOT a record of past sends. Retain all
	// original positions even when later replacements have been saved.
	Historical        [][]int               `json:"historical,omitempty"`
	Attempts          []translationAttempt  `json:"attempts"`
	IncompleteHistory bool                  `json:"incomplete_history"`
	Generation        string                `json:"generation"`
	Queued            *batchRecoveryRequest `json:"queued,omitempty"`
	Seal              string                `json:"seal"`
}

// Do not let a typed rewrite silently discard ambiguous attempt evidence.
func (l *translationJournal) UnmarshalJSON(b []byte) error {
	type plain translationJournal
	var parsed plain
	if err := dictationStrictJSON(b, &parsed); err != nil {
		return errors.New("invalid translation journal")
	}
	*l = translationJournal(parsed)
	return nil
}

type batchRecoveryRequest struct {
	Action           string `json:"action"`
	Token            string `json:"token"`
	BatchID          string `json:"batch_id,omitempty"`
	ConfirmDuplicate bool   `json:"confirm_duplicate_quota,omitempty"`
}
type translationBlock struct {
	BatchID   string `json:"batch_id"`
	Positions []int  `json:"positions"`
	Cause     string `json:"cause"`
}
type translationView struct {
	HistoricalUncertainty bool               `json:"historical_uncertainty,omitempty"`
	Token                 string             `json:"token"`
	ContinueBatches       int                `json:"continue_batches"`
	Blocked               []translationBlock `json:"blocked"`
}

const maxTranslationContinuation = 8

var errTranslationConflict = errors.New("translation recovery unavailable; refresh saved progress")

func (l translationJournal) digest(j podcastJob) string {
	l.Seal = ""
	return learningDigest([]any{"translation-v2", j.Owner, j.ID, j.SourceLanguage, j.TargetLanguage, j.SourceVersion, j.SegmentationVersion, j.RawSegments, j.Segments, j.TranslationPending, l})
}
func (l *translationJournal) uncertain() bool {
	if l != nil {
		if len(l.Historical) > 0 {
			return true
		}
		for _, a := range l.Attempts {
			if a.Outcome == "unknown" {
				return true
			}
		}
	}
	return false
}
func (j *podcastJob) beginTranslation(batch []podcastTranslationItem, model string) {
	if j.Journal == nil {
		j.Journal = &translationJournal{Generation: randomAuthToken(), IncompleteHistory: j.RecoveryPolicy != 2}
	}
	j.RecoveryPolicy = 2
	a := translationAttempt{Outcome: "unknown", Cause: "interrupted", Action: "import", ModelHash: learningDigest(model)}
	for _, item := range batch {
		a.Positions = append(a.Positions, item.ID)
	}
	if j.authorization != nil {
		a.Action = j.authorization.Action
		if a.Action == "retry_remaining" {
			a.Action = j.Journal.batchAction(a.Positions)
		}
	}
	j.Journal.Attempts = append(j.Journal.Attempts, a)
	j.TranslationPending = true
	j.Journal.Seal = j.Journal.digest(*j)
}

// Keep per-send receipts compatible with prior readers. Historical gaps and
// previously attempted positions are retries; untouched batches are continuations.
func (l *translationJournal) batchAction(positions []int) string {
	if l.IncompleteHistory {
		return "retry"
	}
	for _, prior := range l.Attempts {
		if slices.Equal(prior.Positions, positions) {
			return "retry"
		}
	}
	return "continue"
}

func (j *podcastJob) finishTranslation(err error) {
	l := j.Journal
	a := &l.Attempts[len(l.Attempts)-1]
	if err == nil {
		a.Outcome, a.Cause = "saved", ""
	} else {
		f := podcastProviderFailure(err)
		a.Cause = f.Code
		if f.Code == "provider_invalid_output" {
			a.Outcome = "invalid"
		} else if f.Definite {
			a.Outcome = "rejected"
		} else if f.Code == "provider_outcome_uncertain" {
			a.Cause = "gateway"
		}
	}
	j.TranslationPending = l.uncertain() && !podcastSummaryCheckpointReady(*j)
	l.Seal = l.digest(*j)
}
func historicalContext(j podcastJob) string {
	return learningDigest([]any{j.Owner, j.ID, j.URL, j.SourceURL, j.FeedID, j.EpisodeID, j.CreatedAt, j.Attempts, j.RecoveryAttempts, j.Resume, j.Summary, j.SummaryWork})
}
func translationConflict(d podcastData, j podcastJob) bool {
	if j.Journal != nil && (len(j.Journal.Historical) > 0 || j.Journal.HistoricalContext != "") && j.Journal.HistoricalContext != historicalContext(j) {
		return true
	}
	historical := j.RecoveryPolicy == 1 || j.Journal != nil && (j.Journal.IncompleteHistory || len(j.Journal.Historical) > 0)
	matches := 0
	for _, other := range d.Jobs {
		if historical && other.ID == j.ID && other.Owner != j.Owner {
			return true
		}
		if other.Owner != j.Owner {
			continue
		}
		if other.ID == j.ID {
			matches++
			continue
		}
		if historical && other.SourceLanguage == j.SourceLanguage && (other.URL == j.URL || other.SourceURL == j.URL || j.SourceURL != "" && (other.URL == j.SourceURL || other.SourceURL == j.SourceURL)) {
			return true
		}
		if podcastSameEpisode(storedPodcast(other), j) {
			return true
		}
	}
	return matches != 1 || podcastSummaryBlocksPreparation(d, j)
}

// A policy-1 marker identifies no past dispatch. Build a prospective plan only
// for a canonical source with a whole-batch prefix or a verified final
// replacement. No read creates a journal or grants work.
func historicalSourceValid(d podcastData, j podcastJob) bool {
	if j.Owner == "" || j.ID == "" || j.URL == "" || (j.FeedID == "") != (j.EpisodeID == "") || j.SourceVersion == "" || validateCanonicalSource(j) != nil {
		return false
	}
	if !(j.SourceLanguage == "de" && j.TargetLanguage == "ru" || j.SourceLanguage == "ru" && j.TargetLanguage == "de") {
		return false
	}
	// The canonical version includes job and languages but not the owner.
	// Require independent owner-bound summary evidence from the original job.
	w := j.SummaryWork
	if j.Resume == nil || !j.Resume.Complete || j.Summary == nil || j.Summary.State != "completed" || j.Summary.TranscriptHash != podcastTranscriptHash(j) || w == nil || w.Attempted || w.ContextHash == "" || !summaryWorkContextValid(j) {
		return false
	}
	return (!w.Only && w.Recovery == nil) || validPostReductionTranslation(d, j)
}
func historicalJournal(d podcastData, j podcastJob) *translationJournal {
	if j.RecoveryPolicy != 1 || j.Journal != nil || !j.TranslationPending || j.State != "failed" || j.ErrorCode != "provider_outcome_uncertain" {
		return nil
	}
	// Restart can revoke the replacement claim after the root was saved.
	// Only a verified final reduction retains independent original claim
	// evidence in its consent. Never accept a partially cleared pair.
	if (j.Claim == "") != j.Lease.IsZero() || (j.Claim == "" && !finalReduction(j)) {
		return nil
	}
	if j.Attempts < 1 || j.Attempts > 3 || j.ResumePending || !historicalSourceValid(d, j) {
		return nil
	}
	found := false
	for _, row := range d.Jobs {
		if row.ID == j.ID {
			if found || !reflect.DeepEqual(storedPodcast(row), j) {
				return nil
			}
			found = true
		}
	}
	if !found {
		return nil
	}
	source := append([]podcastSegment(nil), j.Segments...)
	prefix := 0
	for i, s := range source {
		if i > 0 && s.Start < source[i-1].Start {
			return nil
		}
		if s.Translation != "" {
			if i != prefix || strings.TrimSpace(s.Translation) == "" {
				return nil
			}
			prefix++
			source[i].Translation = ""
		}
	}
	if (prefix == 0) != finalReduction(j) || prefix == len(source) {
		return nil
	}
	plan, err := podcastTranslationBatches(source)
	if err != nil {
		return nil
	}
	l := &translationJournal{IncompleteHistory: true, HistoricalContext: historicalContext(j)}
	if finalReduction(j) {
		// A revoked grant can reach forward validation before any dispatch.
		l.Attempts = []translationAttempt{}
	}
	for _, batch := range plan {
		if batch[0].ID < prefix {
			continue
		}
		var positions []int
		for _, it := range batch {
			positions = append(positions, it.ID)
		}
		l.Historical = append(l.Historical, positions)
	}
	if len(l.Historical) == 0 || l.Historical[0][0] != prefix {
		return nil
	}
	l.Generation = learningDigest([]any{"historical-v1", j.Owner, j, j.Claim, j.Lease, j.Resume, j.SummaryWork, l.Historical})
	return l
}

func historicalOptions(j podcastJob, l *translationJournal) *translationView {
	v := &translationView{HistoricalUncertainty: true, Token: l.Generation, Blocked: []translationBlock{}}
	for _, positions := range l.Historical {
		if len(positions) == 0 || len(positions) > 64 {
			return nil
		}
		missing := 0
		for _, i := range positions {
			if i < 0 || i >= len(j.Segments) {
				return nil
			}
			if j.Segments[i].Translation == "" {
				missing++
			}
		}
		if missing == 0 {
			continue
		}
		if missing != len(positions) {
			return nil
		}
		v.Blocked = append(v.Blocked, translationBlock{BatchID: learningDigest([]any{l.Generation, positions}), Positions: positions, Cause: "historical_uncertainty"})
	}
	return v
}

func translationOptions(d podcastData, j podcastJob) (*translationView, [][]podcastTranslationItem) {
	l := j.Journal
	if !j.TranslationPending || (j.State != "queued" && j.ResumePending) || translationConflict(d, j) {
		return nil, nil
	}
	if l == nil {
		if legacy := historicalJournal(d, j); legacy != nil {
			return historicalOptions(j, legacy), nil
		}
		return nil, nil
	}
	if j.RecoveryPolicy != 2 || !l.uncertain() || l.digest(j) != l.Seal {
		return nil, nil
	}
	if (j.Resume != nil && !j.Resume.Complete) || (j.SummaryWork != nil && j.SummaryWork.Only && len(l.Historical) == 0) || (j.SegmentationVersion != "" && j.SourceVersion == "") {
		return nil, nil
	}
	if len(l.Historical) > 0 {
		if hasFinalReduction(j) {
			if !validTranslationJournal(d, j) {
				return nil, nil
			}
		} else if !historicalSourceValid(d, j) {
			return nil, nil
		}
		return historicalOptions(j, l), nil
	}
	remaining := append([]podcastSegment(nil), j.Segments...)
	view := &translationView{Token: l.Generation, Blocked: []translationBlock{}}
	// Only an actual rejection with no earlier potential charge is safe to
	// describe as rejected. Older writers also stored completed invalid output
	// as "rejected", so consult the cause even for existing sealed journals.
	risk := map[string]string{}
	for _, a := range l.Attempts {
		key := learningDigest(a.Positions)
		switch {
		case a.Outcome == "unknown":
			risk[key] = a.Cause
		case a.Outcome == "invalid" || a.Outcome == "rejected" && a.Cause != "provider_rejected" && a.Cause != "provider_transient":
			if _, exists := risk[key]; !exists {
				risk[key] = a.Cause
			}
		}
	}
	for i := len(l.Attempts) - 1; i >= 0; i-- {
		a := l.Attempts[i]
		if len(a.Positions) == 0 || len(a.Positions) > 64 {
			return nil, nil
		}
		first := a.Positions[0]
		prev := -1
		for _, pos := range a.Positions {
			if pos <= prev || pos >= len(remaining) || (remaining[pos].Translation == "") != (remaining[first].Translation == "") {
				return nil, nil
			}
			prev = pos
		}
		if remaining[first].Translation != "" {
			continue
		}
		if a.Outcome == "saved" {
			return nil, nil
		}
		cause, potentialCharge := risk[learningDigest(a.Positions)]
		if !potentialCharge {
			if a.Outcome != "rejected" {
				return nil, nil
			}
			// Not untouched and not unknown. A fresh confirmed send
			// is still needed; otherwise a failed continuation strands this gap.
			cause = "definite_rejection"
		}
		view.Blocked = append(view.Blocked, translationBlock{BatchID: learningDigest([]any{l.Generation, i, a.Positions}), Positions: a.Positions, Cause: cause})
		for _, pos := range a.Positions {
			remaining[pos].Translation = "excluded"
		}
	}
	batches, err := podcastTranslationBatches(remaining)
	if err != nil {
		return nil, nil
	}
	if l.IncompleteHistory {
		// The sealed attempts identify exact sends by this writer only. Every
		// remaining gap needs explicit consent, even after all known sends settle.
		view.HistoricalUncertainty = true
		// Previously nonpending journals have no private episode binding.
		// Include it in consent, then seal it at admission for worker checks.
		view.Token = learningDigest([]any{l.Generation, historicalContext(j)})
		for i := range view.Blocked {
			view.Blocked[i].Cause = "historical_uncertainty"
		}
		for _, batch := range batches {
			positions := make([]int, len(batch))
			for i, item := range batch {
				positions[i] = item.ID
			}
			view.Blocked = append(view.Blocked, translationBlock{BatchID: learningDigest([]any{l.Generation, positions}), Positions: positions, Cause: "historical_uncertainty"})
		}
		batches = nil
	}
	batches = batches[:min(len(batches), maxTranslationContinuation)]
	view.ContinueBatches = len(batches)
	return view, batches
}

func authorizedTranslation(d podcastData, j podcastJob, in batchRecoveryRequest) [][]podcastTranslationItem {
	v, batches := translationOptions(d, j)
	if v == nil || in.Token == "" || in.Token != v.Token {
		return nil
	}
	switch in.Action {
	case "continue":
		if in.BatchID == "" && !in.ConfirmDuplicate {
			return batches
		}
	case "retry", "retry_remaining":
		all := in.Action == "retry_remaining"
		if !in.ConfirmDuplicate || (all && in.BatchID != "") {
			return nil
		}
		var plan [][]podcastTranslationItem
		seen := make([]bool, len(j.Segments))
		for _, b := range v.Blocked {
			if !all && b.BatchID != in.BatchID {
				continue
			}
			var batch []podcastTranslationItem
			for _, i := range b.Positions {
				s := j.Segments[i]
				if seen[i] || s.Translation != "" {
					return nil
				}
				seen[i] = true
				batch = append(batch, podcastTranslationItem{ID: i, CanonicalID: s.CanonicalID, Text: s.Text})
			}
			plan = append(plan, batch)
			if !all {
				return plan
			}
		}
		if all {
			// Never expand a consent beyond the continuation shown in this view.
			return append(plan, batches...)
		}
	}
	return nil
}

func (p *podcastService) translationRecoveryHTTP(w http.ResponseWriter, r *http.Request, owner, id string) {
	var in batchRecoveryRequest
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
	if err != nil || dictationStrictJSON(body, &in) != nil {
		writeError(w, 400, "invalid translation recovery")
		return
	}
	if in.Action == "retry_remaining" {
		// Empty and null selectors also violate the all-batches contract.
		var fields map[string]json.RawMessage
		if json.Unmarshal(body, &fields) != nil || fields["batch_id"] != nil {
			writeError(w, 409, errTranslationConflict.Error())
			return
		}
	}
	if p.ready() != nil {
		writeError(w, 503, "local podcast worker unavailable")
		return
	}
	job, err := p.store.queueTranslation(owner, id, in, time.Now())
	if errors.Is(err, errTranslationConflict) {
		writeError(w, 409, err.Error())
		return
	}
	if err != nil {
		podcastHTTPError(w, err)
		return
	}
	writeJSON(w, 202, job)
}
func (s *podcastStore) queueTranslation(owner, id string, in batchRecoveryRequest, now time.Time) (podcastJob, error) {
	var job podcastJob
	err := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		active := 0
		for _, row := range d.Jobs {
			if podcastActive(row.State) {
				active++
			}
		}
		for i := range d.Jobs {
			j := &d.Jobs[i]
			if j.ID != id || j.Owner != owner {
				continue
			}
			if (j.State != "failed" && j.State != "canceled") || len(authorizedTranslation(d, storedPodcast(*j), in)) == 0 || (j.Journal != nil && j.Journal.Queued != nil) {
				return errTranslationConflict
			}
			if active >= 32 {
				return errPodcastLimit
			}
			if j.Journal == nil {
				j.Journal = historicalJournal(d, storedPodcast(*j))
				if j.Journal == nil {
					return errTranslationConflict
				}
				j.RecoveryPolicy = 2
			}
			if j.Journal.IncompleteHistory && j.Journal.HistoricalContext == "" {
				j.Journal.HistoricalContext = historicalContext(storedPodcast(*j))
			}
			j.Journal.Queued = &in
			j.State = "queued"
			j.ResumePending = true
			j.Claim = ""
			j.Lease = time.Time{}
			j.Error, j.ErrorCode = "", ""
			j.UpdatedAt = now.UTC()
			job = ownerPodcast(d, *j)
			j.Journal.Seal = j.Journal.digest(job)
			queued := *j
			d.Jobs = append(d.Jobs[:i], d.Jobs[i+1:]...)
			d.Jobs = append(d.Jobs, queued)
			return s.write(d)
		}
		return errPodcastNotFound
	})
	return job, err
}

// Grant is consumed before returning a claim. It cannot be reconstructed by
// replay, lease expiry or worker startup, even before the first network send.
func consumeTranslationGrant(j *podcastStoredJob) {
	j.Journal.Queued = nil
	j.Journal.Generation = randomAuthToken()
	j.Journal.Seal = j.Journal.digest(storedPodcast(*j))
}

// Canceling recovery revokes permission for this send. The original failed
// translation and its evidence remain, requiring fresh owner consent.
func failTranslationGrant(j *podcastStoredJob) {
	j.TranslationGrantClaimed = false
	consumeTranslationGrant(j)
	j.State, j.ErrorCode = "failed", "provider_outcome_uncertain"
	j.Error = podcastFailureCode(j.ErrorCode).Error()
	j.Claim, j.Lease, j.ResumePending = "", time.Time{}, false
}
