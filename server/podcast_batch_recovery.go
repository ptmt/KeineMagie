package main

import (
	"errors"
	"io"
	"net/http"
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
	Token           string             `json:"token"`
	ContinueBatches int                `json:"continue_batches"`
	Blocked         []translationBlock `json:"blocked"`
}

const maxTranslationContinuation = 8

var errTranslationConflict = errors.New("translation recovery unavailable; refresh saved progress")

func (l translationJournal) digest(j podcastJob) string {
	l.Seal = ""
	return learningDigest([]any{"translation-v2", j.Owner, j.ID, j.SourceLanguage, j.TargetLanguage, j.SourceVersion, j.SegmentationVersion, j.RawSegments, j.Segments, j.TranslationPending, l})
}
func (l *translationJournal) uncertain() bool {
	if l != nil {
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
	if j.authorization != nil {
		a.Action = j.authorization.Action
	}
	for _, item := range batch {
		a.Positions = append(a.Positions, item.ID)
	}
	j.Journal.Attempts = append(j.Journal.Attempts, a)
	j.TranslationPending = true
	j.Journal.Seal = j.Journal.digest(*j)
}
func (j *podcastJob) finishTranslation(err error) {
	l := j.Journal
	a := &l.Attempts[len(l.Attempts)-1]
	if err == nil {
		a.Outcome, a.Cause = "saved", ""
	} else {
		f := podcastProviderFailure(err)
		a.Cause = f.Code
		if f.Definite {
			a.Outcome = "rejected"
		} else if f.Code == "provider_outcome_uncertain" {
			a.Cause = "gateway"
		}
	}
	j.TranslationPending = l.uncertain() && !podcastSummaryCheckpointReady(*j)
	l.Seal = l.digest(*j)
}
func translationConflict(d podcastData, j podcastJob) bool {
	matches := 0
	for _, other := range d.Jobs {
		if other.Owner != j.Owner {
			continue
		}
		if other.ID == j.ID {
			matches++
			continue
		}
		if podcastSameEpisode(storedPodcast(other), j) {
			return true
		}
	}
	return matches != 1 || podcastSummaryBlocksPreparation(d, j)
}

// Recovery is derived only from a new dispatch journal, never from a historical
// pending bit. Exclude every attempted position, even definite rejections.
func translationOptions(d podcastData, j podcastJob) (*translationView, [][]podcastTranslationItem) {
	l := j.Journal
	if !j.TranslationPending || j.RecoveryPolicy != 2 || l == nil || !l.uncertain() || l.digest(j) != l.Seal || translationConflict(d, j) {
		return nil, nil
	}
	if (j.Resume != nil && !j.Resume.Complete) || (j.SummaryWork != nil && j.SummaryWork.Only) || (j.SegmentationVersion != "" && j.SourceVersion == "") {
		return nil, nil
	}
	remaining := append([]podcastSegment(nil), j.Segments...)
	view := &translationView{Token: l.Generation, Blocked: []translationBlock{}}
	// A later rejection does not discharge an earlier unknown send. Match the
	// exact ordered membership, not merely its first position or length.
	unknown := map[string]bool{}
	for _, a := range l.Attempts {
		if a.Outcome == "unknown" {
			unknown[learningDigest(a.Positions)] = true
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
		if unknown[learningDigest(a.Positions)] {
			view.Blocked = append(view.Blocked, translationBlock{BatchID: learningDigest([]any{l.Generation, i, a.Positions}), Positions: a.Positions, Cause: a.Cause})
		}
		for _, pos := range a.Positions {
			remaining[pos].Translation = "excluded"
		}
	}
	batches, err := podcastTranslationBatches(remaining)
	if err != nil {
		return nil, nil
	}
	if l.IncompleteHistory {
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
	case "retry":
		if !in.ConfirmDuplicate {
			return nil
		}
		for _, b := range v.Blocked {
			if b.BatchID == in.BatchID {
				var batch []podcastTranslationItem
				for _, i := range b.Positions {
					s := j.Segments[i]
					batch = append(batch, podcastTranslationItem{ID: i, CanonicalID: s.CanonicalID, Text: s.Text})
				}
				return [][]podcastTranslationItem{batch}
			}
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
			if (j.State != "failed" && j.State != "canceled") || len(authorizedTranslation(d, storedPodcast(*j), in)) == 0 || j.Journal.Queued != nil {
				return errTranslationConflict
			}
			if active >= 32 {
				return errPodcastLimit
			}
			j.Journal.Queued = &in
			j.State = "queued"
			j.ResumePending = true
			j.Claim = ""
			j.Lease = time.Time{}
			j.Error, j.ErrorCode = "", ""
			j.UpdatedAt = now.UTC()
			job = storedPodcast(*j)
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
