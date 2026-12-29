package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type podcastSegment struct {
	CanonicalID string              `json:"canonical_id,omitempty"`
	Speaker     string              `json:"speaker,omitempty"`
	SpeakerID   string              `json:"speaker_id,omitempty"`
	Provenance  []podcastProvenance `json:"provenance,omitempty"`
	Start       float64             `json:"start"`
	End         float64             `json:"end"`
	Text        string              `json:"text"`
	Translation string              `json:"translation,omitempty"`
}
type podcastJob struct {
	DeletionProhibited  bool                    `json:"deletion_prohibited,omitempty"`
	SegmentationVersion string                  `json:"segmentation_version,omitempty"`
	SourceVersion       string                  `json:"source_version,omitempty"`
	RawSegments         []podcastSegment        `json:"raw_segments,omitempty"`
	TranscriptUnits     []podcastTranscriptUnit `json:"transcript_units,omitempty"`
	RecoveryPolicy      int                     `json:"recovery_policy,omitempty"`
	RecoveryAttempts    int                     `json:"recovery_attempts,omitempty"`
	RecoveryAt          time.Time               `json:"recovery_at,omitempty"`
	TranslationPending  bool                    `json:"translation_pending,omitempty"`
	Journal             *translationJournal     `json:"-"`
	TranslationRecovery *translationView        `json:"translation_recovery,omitempty"`
	Coverage            *podcastCoverage        `json:"coverage,omitempty"`
	ID                  string                  `json:"id"`
	Owner               string                  `json:"-"`
	URL                 string                  `json:"url"`
	FeedID              string                  `json:"feed_id,omitempty"`
	EpisodeID           string                  `json:"episode_id,omitempty"`
	Title               string                  `json:"title,omitempty"`
	SourceURL           string                  `json:"source_url,omitempty"`
	SourceLanguage      string                  `json:"source_language"`
	TargetLanguage      string                  `json:"target_language"`
	State               string                  `json:"state"`
	Progress            int                     `json:"progress"`
	Error               string                  `json:"error,omitempty"`
	ErrorCode           string                  `json:"error_code,omitempty"`
	CreatedAt           time.Time               `json:"created_at"`
	UpdatedAt           time.Time               `json:"updated_at"`
	Attempts            int                     `json:"attempts"`
	Segments            []podcastSegment        `json:"segments"`
	Lease               time.Time               `json:"-"`
	Claim               string                  `json:"-"`
	Resume              *podcastResume          `json:"-"`
	ResumePending       bool                    `json:"-"`
	Summary             *podcastSummary         `json:"summary,omitempty"`
	SummaryWork         *podcastSummaryWork     `json:"-"`

	authorization     *batchRecoveryRequest
	authorizedBatches [][]podcastTranslationItem
	priorSeal         string
	continuationPrior *string
	reductionPhase    *string // worker-local; update takes a value copy
}
type podcastStoredJob struct {
	// Consumed permission is never replayable. Remember its scope through
	// checkpoints so cancel can distinguish it from ordinary active imports.
	TranslationGrantClaimed bool                `json:"translation_grant_claimed,omitempty"`
	Journal                 *translationJournal `json:"translation_journal,omitempty"`
	podcastJob
	SummaryWork   *podcastSummaryWork `json:"summary_work,omitempty"`
	Owner         string              `json:"owner"`
	Lease         time.Time           `json:"lease"`
	Claim         string              `json:"claim"`
	Resume        *podcastResume      `json:"resume,omitempty"`
	ResumePending bool                `json:"resume_pending,omitempty"`
}
type podcastBudget struct {
	Day      string `json:"day"`
	Attempts int    `json:"attempts"`
}
type podcastData struct {
	Subscriptions []podcastStoredSubscription `json:"subscriptions,omitempty"`
	Jobs          []podcastStoredJob          `json:"jobs"`
	Budgets       map[string]podcastBudget    `json:"budgets"`
}
type podcastStore struct {
	lock      *historyStore
	lifecycle *admissionLifecycle
	viewInfo  os.FileInfo // Guarded by lock; see view.
	viewData  podcastData
}

var errPodcastClaimInvalid = errors.New("job canceled or claim expired")
var errPodcastNotFound = errors.New("podcast not found")
var errPodcastLimit = errors.New("podcast limit reached")

func openPodcastStore(path string) (*podcastStore, error) {
	s := &podcastStore{lock: &historyStore{path: path}}
	e := s.lock.locked(func() error { _, e := s.read(); return e })
	return s, e
}
func (s *podcastStore) read() (podcastData, error) {
	d := podcastData{Jobs: []podcastStoredJob{}, Budgets: map[string]podcastBudget{}}
	f, e := os.Open(s.lock.path)
	if errors.Is(e, os.ErrNotExist) {
		return d, nil
	}
	if e != nil {
		return d, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return d, e
	}
	if info.Size() > podcastStoreMaxBytes {
		return d, errors.New("podcast store exceeds storage limit; delete retained episodes administratively")
	}
	b, e := io.ReadAll(io.LimitReader(f, podcastStoreMaxBytes+1))
	if e != nil {
		return d, e
	}
	if len(b) > podcastStoreMaxBytes {
		return d, errors.New("podcast store exceeds storage limit")
	}
	if e = os.Chmod(s.lock.path, 0600); e != nil {
		return d, e
	}
	return decodePodcastStore(b)
}
func decodePodcastStore(b []byte) (podcastData, error) {
	d := podcastData{Jobs: []podcastStoredJob{}, Budgets: map[string]podcastBudget{}}
	e := json.Unmarshal(b, &d)
	if e == nil {
		for i := range d.Jobs {
			j := &d.Jobs[i]
			if err := validateCanonicalSource(storedPodcast(*j)); err != nil {
				return d, err
			}
			if j.RecoveryPolicy < 0 || j.RecoveryPolicy > 2 || j.RecoveryAttempts < 0 || j.RecoveryAttempts > 3 {
				return d, errors.New("unsupported podcast recovery policy")
			}
			if j.Journal != nil && (j.RecoveryPolicy != 2 || j.Journal.Seal != j.Journal.digest(storedPodcast(*j))) {
				return d, errors.New("inconsistent translation journal")
			}
			if j.TranslationGrantClaimed && (j.State != "translating" || j.Claim == "" || j.Lease.IsZero() || j.ResumePending || !j.TranslationPending || !j.Journal.uncertain() || j.Journal.Queued != nil || j.SummaryWork != nil && j.SummaryWork.Only && !postReductionJournal(storedPodcast(*j))) {
				return d, errors.New("inconsistent translation claim")
			}
			// Old writers did not persist dispatch intent. Absence cannot prove
			// that an interrupted/failed translation request was never sent.
			legacyUncertain := j.RecoveryPolicy == 0 && len(j.Segments) > 0 && (j.State == "translating" || j.State == "failed" || j.State == "canceled" || (j.State == "queued" && j.Attempts > 0 && (j.Resume == nil || j.Resume.Complete))) && j.ErrorCode != "provider_invalid_output"
			if legacyUncertain && !podcastSummaryOnlyReady(storedPodcast(*j)) {
				j.TranslationPending = true
			}
		}
	}
	if e == nil && (d.Jobs == nil || d.Budgets == nil) {
		e = errors.New("invalid podcast store")
	}
	return d, e
}
func (s *podcastStore) write(d podcastData) error {
	s.lifecycle.invalidatePreview()
	// Owner projections are derived from the entire current store.
	for i := range d.Jobs {
		d.Jobs[i].DeletionProhibited = false
	}
	b, e := marshalPreservingUnknown(s.lock.path, d)
	if e != nil {
		return e
	}
	if len(b) > podcastStoreMaxBytes {
		return errors.New("podcast store exceeds storage limit")
	}
	dir := filepath.Dir(s.lock.path)
	f, e := os.CreateTemp(dir, ".podcasts-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), s.lock.path); e != nil {
		return e
	}
	p, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer p.Close()
	return p.Sync()
}
func podcastActive(state string) bool {
	return state == "queued" || state == "fetching" || state == "transcribing" || state == "translating"
}
func podcastUncertainIdentity(d podcastData, job podcastJob) bool {
	for _, other := range d.Jobs {
		if (other.TranslationPending || other.Journal.uncertain()) && podcastSameEpisode(storedPodcast(other), job) {
			return true
		}
	}
	return false
}
func podcastDeletionProhibited(d podcastData, job podcastJob) bool {
	for _, other := range d.Jobs {
		if other.TranslationPending || other.Journal.uncertain() ||
			(other.SummaryWork != nil && (other.SummaryWork.Attempted || other.SummaryWork.Recovery != nil)) ||
			(other.Summary != nil && (other.Summary.ErrorCode == "summary_outcome_unknown" || other.Summary.ErrorCode == "summary_invalid_output")) {
			if podcastSameEpisode(storedPodcast(other), job) {
				return true
			}
		}
	}
	return false
}

func ownerPodcast(d podcastData, row podcastStoredJob) podcastJob {
	job := storedPodcast(row)
	job.DeletionProhibited = podcastDeletionProhibited(d, job)
	return job
}

func podcastReserve(d *podcastData, owner string, now time.Time) error {
	if e := podcastCheckAdmission(*d, owner, now); e != nil {
		return e
	}
	key := sessionHash(owner)
	q := d.Budgets[key]
	day := now.UTC().Format("2006-01-02")
	if q.Day != day {
		q = podcastBudget{Day: day}
	}
	if q.Attempts >= 4 {
		return errPodcastLimit
	}
	q.Attempts++
	d.Budgets[key] = q
	return nil
}
func (s *podcastStore) create(owner, raw, source string, now time.Time) (podcastJob, error) {
	return s.createEpisode(owner, raw, source, "", "", "", now)
}
func (s *podcastStore) createEpisode(owner, raw, source, feedID, episodeID, sourceURL string, now time.Time) (podcastJob, error) {
	return s.episode(owner, raw, source, feedID, episodeID, sourceURL, now, false, nil)
}

// Lookup and admission share one identity path. Admission runs only for a genuinely
// new job, under the durable store lock, before reserving any budget.
func (s *podcastStore) episode(owner, raw, source, feedID, episodeID, sourceURL string, now time.Time, lookupOnly bool, admit func() error, canonical ...bool) (podcastJob, error) {
	var job podcastJob
	e := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		title := ""
		if feedID != "" || episodeID != "" {
			found := false
			for _, sub := range d.Subscriptions {
				if sub.Owner != owner || sub.ID != feedID {
					continue
				}
				for _, ep := range sub.Episodes {
					if ep.ID == episodeID {
						raw, title, found = ep.URL, ep.Title, true
						break
					}
				}
			}
			if !found {
				return errPodcastNotFound
			}
		} else {
			// Associate legacy enclosure imports only when unambiguous. Different
			// GUIDs may legitimately share audio and must remain distinct.
			matches := 0
			for _, sub := range d.Subscriptions {
				if sub.Owner == owner {
					for _, ep := range sub.Episodes {
						if ep.URL == raw {
							matches++
							feedID, episodeID, title = sub.ID, ep.ID, ep.Title
						}
					}
				}
			}
			if matches != 1 {
				feedID, episodeID, title = "", "", ""
			}
		}
		candidate := podcastJob{Owner: owner, URL: raw, SourceLanguage: source, FeedID: feedID, EpisodeID: episodeID}
		best := -1
		for i, existing := range d.Jobs {
			sameSource := sourceURL != "" && sourceURL != raw && existing.Owner == owner && existing.SourceLanguage == source && existing.FeedID == "" && existing.SourceURL == "" && existing.URL == sourceURL
			if (podcastSameEpisode(storedPodcast(existing), candidate) || sameSource) && (best < 0 || podcastIdentityRank(existing.State) > podcastIdentityRank(d.Jobs[best].State)) {
				best = i
			}
		}
		if best >= 0 {
			j := &d.Jobs[best]
			// Do not enrich or replace an identity sealed by a historical consent.
			if j.Journal != nil && (len(j.Journal.Historical) > 0 || j.Journal.HistoricalContext != "") {
				job = ownerPodcast(d, *j)
				return nil
			}
			changed := false
			if j.FeedID == "" && j.SourceURL == "" && sourceURL != "" && sourceURL != raw && j.URL == sourceURL {
				// Only the exact same supplied page proves this historical alias.
				// Do not rewrite a live worker's input or infer aliases by title.
				if j.Claim == "" {
					j.URL, j.SourceURL = raw, sourceURL
					changed = true
				}
			}
			if j.SourceURL == "" && sourceURL != "" && sourceURL != raw && feedID == "" && j.URL == raw {
				j.SourceURL = sourceURL
				changed = true
			}
			if j.FeedID == "" && feedID != "" {
				j.FeedID, j.EpisodeID, j.Title = feedID, episodeID, title
				changed = true
			}
			if changed {
				if e := s.write(d); e != nil {
					return e
				}
			}
			job = ownerPodcast(d, *j)
			return nil
		}
		if lookupOnly {
			return nil
		}
		if e = podcastCheckAdmission(d, owner, now); e != nil {
			return e
		}
		if admit != nil {
			if e := admit(); e != nil {
				return e
			}
		}
		if e = podcastReserve(&d, owner, now); e != nil {
			return e
		}
		target := "ru"
		if source == "ru" {
			target = "de"
		}
		job = podcastJob{RecoveryPolicy: 2, ID: randomAuthToken(), Owner: owner, URL: raw, FeedID: feedID, EpisodeID: episodeID, Title: title, SourceURL: sourceURL, SourceLanguage: source, TargetLanguage: target, State: "queued", CreatedAt: now.UTC(), UpdatedAt: now.UTC(), Segments: []podcastSegment{}}
		// Summary intent is independent of segmentation policy. Replays retain both.
		if admit != nil {
			job.Summary = &podcastSummary{State: "pending"}
		}
		if len(canonical) == 1 && canonical[0] {
			job.SegmentationVersion = canonicalVersion
		}
		d.Jobs = append(d.Jobs, podcastStoredJob{podcastJob: job, Owner: owner})
		return s.write(d)
	})
	return job, e
}
func storedPodcast(j podcastStoredJob) podcastJob {
	v := j.podcastJob
	v.Owner = j.Owner
	v.Journal = j.Journal
	if j.Journal != nil {
		v.priorSeal = j.Journal.Seal
	}
	v.DeletionProhibited = false
	v.TranslationRecovery = nil
	v.Lease = j.Lease
	v.Claim = j.Claim
	v.Resume = j.Resume
	v.ResumePending = j.ResumePending
	v.SummaryWork = j.SummaryWork
	return v
}
func (s *podcastStore) list(owner string) ([]podcastJob, error) {
	jobs, _, err := s.listWithLimits(owner, time.Now())
	return jobs, err
}
func (s *podcastStore) listWithLimits(owner string, now time.Time) ([]podcastJob, podcastOwnerLimits, error) {
	jobs := []podcastJob{}
	var limits podcastOwnerLimits
	e := s.lock.locked(func() error {
		d, e := s.view()
		if e != nil {
			return e
		}
		for _, j := range d.Jobs {
			if j.Owner == owner {
				v := ownerPodcast(d, j)
				if v.State == "failed" || v.State == "canceled" {
					// Historical consent compares the unprojected durable job.
					v.TranslationRecovery, _ = translationOptions(d, storedPodcast(j))
				}
				jobs = append(jobs, v)
			}
		}
		limits = podcastLimitsFor(d, owner, now)
		return nil
	})
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].CreatedAt.After(jobs[j].CreatedAt) })
	return jobs, limits, e
}
func (s *podcastStore) mutate(owner, id, action string, now time.Time) (podcastJob, error) {
	var job podcastJob
	e := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			j := &d.Jobs[i]
			if j.Owner != owner || j.ID != id {
				continue
			}
			switch action {
			case "retry":
				if podcastUncertainIdentity(d, storedPodcast(*j)) {
					return errors.New("translation outcome uncertain; resubmission blocked")
				}
				for k, other := range d.Jobs {
					if k != i && podcastSameEpisode(storedPodcast(other), storedPodcast(*j)) && (podcastActive(other.State) || other.State == "completed") {
						job = ownerPodcast(d, other)
						return nil
					}
				}
				if (j.State != "failed" && j.State != "canceled") || j.Attempts >= 3 {
					return errors.New("only failed jobs with fewer than three attempts can retry")
				}
				// Exclude this retained item from the capacity count while reserving a retry.
				copyData := podcastData{Jobs: append([]podcastStoredJob{}, d.Jobs[:i]...), Budgets: d.Budgets}
				copyData.Jobs = append(copyData.Jobs, d.Jobs[i+1:]...)
				// Retrying an admitted identity must not spend (or require) another
				// daily admission; capacity still applies.
				copyData.Budgets = map[string]podcastBudget{}
				if e = podcastCheckAdmission(copyData, owner, now); e != nil {
					return e
				}
				if j.RecoveryPolicy == 0 {
					j.RecoveryPolicy = 1
				}
				j.State = "queued"
				j.Error = ""
				j.RecoveryAt = time.Time{}
				j.ErrorCode = ""
				j.Progress = 0
				j.Claim = ""
				j.Lease = time.Time{}
			// Preserve validated transcript and completed translations for retry.
			case "cancel":
				if !podcastActive(j.State) {
					return errors.New("job is not active")
				}
				if hasContinuation(storedPodcast(*j)) {
					burnContinuation(j)
					break
				}
				if finalReduction(storedPodcast(*j)) {
					burnFinalReduction(j)
					break
				}
				if j.Journal != nil && (j.Journal.Queued != nil || j.TranslationGrantClaimed) {
					failTranslationGrant(j)
					break
				}
				j.State = "canceled"
				j.Claim = ""
				j.Lease = time.Time{}
			case "delete":
				if podcastDeletionProhibited(d, storedPodcast(*j)) {
					return errors.New("uncertain paid identity must be retained")
				}
				if podcastActive(j.State) {
					return errors.New("cancel active jobs before deleting")
				}
				job = ownerPodcast(d, *j)
				d.Jobs = append(d.Jobs[:i], d.Jobs[i+1:]...)
				if e = s.write(d); e != nil {
					return e
				}
				// Deletion is durable first. Keep the source lock until relationships
				// are removed so an in-flight star cannot resurrect this source.
				learning := &learningStore{lock: &historyStore{path: filepath.Join(filepath.Dir(filepath.Dir(s.lock.path)), "learning", sessionHash(owner)+".json")}}
				if e = learning.transaction(func(ld *learningData) error {
					marks := []learningPassage{}
					for _, m := range ld.Passages {
						if m.JobID != id {
							marks = append(marks, m)
						}
					}
					groups := []learningPassageGroup{}
					for _, g := range ld.PassageGroups {
						if g.JobID != id {
							groups = append(groups, g)
						}
					}
					if len(marks) != len(ld.Passages) || len(groups) != len(ld.PassageGroups) {
						ld.PassageRevision++
					}
					ld.Passages, ld.PassageGroups = marks, groups
					return nil
				}, true); e != nil {
					return e
				}
				_ = os.Remove(s.mediaPath(job))
				_ = os.Remove(s.mediaPath(job) + ".partial")
				if _, e := os.Stat(s.mediaRoot()); e == nil {
					return podcastSyncDir(s.mediaRoot())
				}
				return nil
			default:
				return errors.New("invalid action")
			}
			j.UpdatedAt = now.UTC()
			job = ownerPodcast(d, *j)
			return s.write(d)
		}
		return errPodcastNotFound
	})
	return job, e
}
func (s *podcastStore) claim(now time.Time) (podcastJob, error) {
	var job podcastJob
	e := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		changed := false
		for i := range d.Jobs {
			j := &d.Jobs[i]
			if j.State != "queued" && !(podcastActive(j.State) && now.After(j.Lease)) {
				continue
			}
			if j.TranslationGrantClaimed {
				failTranslationGrant(j)
				changed = true
				continue
			}
			candidate := storedPodcast(*j)
			// A missing consent marker must not downgrade an unknown replacement
			// to the ordinary summary queue, which can resume automatically.
			if !hasContinuation(candidate) && !hasFinalReduction(candidate) && priorSummaryUnknown(candidate) {
				return errors.New("unverified summary replacement")
			}
			if finalReduction(candidate) || hasContinuation(candidate) {
				if hasContinuation(candidate) {
					if j.State != "queued" || !validContinuation(d, candidate) {
						burnContinuation(j)
						changed = true
						continue
					}
				} else if !validFinalReduction(d, candidate, true) {
					burnFinalReduction(j)
					changed = true
					continue
				}
				j.State, j.ResumePending = "translating", false
				j.Claim, j.Lease, j.UpdatedAt = randomAuthToken(), now.Add(podcastLeaseDuration), now.UTC()
				job = storedPodcast(*j)
				return s.write(d)
			}
			if j.Journal != nil && j.Journal.Queued != nil {
				in := j.Journal.Queued
				plan := authorizedTranslation(d, storedPodcast(*j), *in)
				consumeTranslationGrant(j)
				if j.State != "queued" || !j.ResumePending || len(plan) == 0 {
					j.State, j.ErrorCode, j.Error = "failed", "provider_outcome_uncertain", errTranslationConflict.Error()
					j.Claim, j.Lease, j.ResumePending = "", time.Time{}, false
					changed = true
					continue
				}
				j.TranslationGrantClaimed = true
				j.State, j.ResumePending = "translating", false
				j.Claim = randomAuthToken()
				j.Lease = now.Add(podcastLeaseDuration)
				j.UpdatedAt = now.UTC()
				job = storedPodcast(*j)
				job.authorization, job.authorizedBatches = in, plan
				return s.write(d)
			}
			if j.Summary != nil && podcastSummaryBlocksPreparation(d, storedPodcast(*j)) {
				j.Summary.State, j.Summary.ErrorCode = "attention", "summary_outcome_unknown"
				j.State, j.ErrorCode = "failed", "summary_outcome_unknown"
				j.Error = "summary outcome uncertain; saved transcript retained"
				if podcastSummaryCheckpointReady(storedPodcast(*j)) {
					j.State, j.Progress, j.ErrorCode, j.Error = "completed", 100, "", ""
				}
				j.Claim, j.Lease, j.ResumePending = "", time.Time{}, false
				changed = true
				continue
			}
			if podcastUncertainIdentity(d, storedPodcast(*j)) && !podcastSummaryOnlyReady(storedPodcast(*j)) {
				if j.Journal == nil {
					j.TranslationPending = true
				}
				j.State = "failed"
				j.ErrorCode = "provider_outcome_uncertain"
				j.Error = podcastFailureCode(j.ErrorCode).Error()
				j.Claim, j.Lease, j.ResumePending = "", time.Time{}, false
				changed = true
				continue
			}
			if now.Before(j.RecoveryAt) {
				continue
			}
			canonical := true
			for k, other := range d.Jobs {
				if k == i || !podcastSameEpisode(storedPodcast(other), storedPodcast(*j)) {
					continue
				}
				if other.State == "completed" || podcastIdentityRank(other.State) > podcastIdentityRank(j.State) || (podcastIdentityRank(other.State) == podcastIdentityRank(j.State) && k < i) {
					canonical = false
					break
				}
			}
			if !canonical {
				j.State = "failed"
				j.Error = "duplicate episode retained; use its existing preparation (no worker attempt spent)"
				j.Claim, j.Lease = "", time.Time{}
				j.UpdatedAt = now.UTC()
				changed = true
				continue
			}
			// Settle historical queued twins in the same write as the claim, so a
			// fast canonical failure cannot cause the next poll to run a twin.
			for k := range d.Jobs {
				other := &d.Jobs[k]
				if k != i && other.State == "queued" && podcastSameEpisode(storedPodcast(*other), storedPodcast(*j)) {
					other.State = "failed"
					other.Error = "duplicate episode retained; use its existing preparation (no worker attempt spent)"
					other.Claim, other.Lease = "", time.Time{}
					other.UpdatedAt = now.UTC()
					changed = true
				}
			}
			if j.Attempts >= 3 && !j.ResumePending {
				j.State = "failed"
				j.Error = "worker interrupted; retry limit reached"
				j.Claim = ""
				changed = true
				continue
			}
			if !j.ResumePending {
				j.Attempts++
			}
			j.ResumePending = false
			j.RecoveryAt = time.Time{}
			j.State = "fetching"
			j.Progress = 5
			j.Error = ""
			j.ErrorCode = ""
			if len(j.Segments) != 0 && (j.Resume == nil || j.Resume.Complete) {
				j.State = "translating"
				j.Progress = 50
			}
			j.Claim = randomAuthToken()
			j.Lease = now.Add(podcastLeaseDuration)
			j.UpdatedAt = now.UTC()
			job = storedPodcast(*j)
			return s.write(d)
		}
		if changed {
			return s.write(d)
		}
		return nil
	})
	return job, e
}

// A claim can have several snapshots. Only its winning worker may advance
// past generating, even if a rejected intent is mapped to an unknown outcome.
func validReductionUpdate(d podcastData, current, next podcastJob) bool {
	if !finalReduction(next) || current.Summary == nil || next.Summary == nil || learningDigest(current.SummaryWork.Recovery) != learningDigest(next.SummaryWork.Recovery) {
		return false
	}
	phase := "pending"
	if next.reductionPhase != nil {
		phase = *next.reductionPhase
	}
	if phase != current.Summary.State {
		return false
	}
	// Build expected transitions without mutating the locked store snapshot.
	summary, work := *current.Summary, *current.SummaryWork
	current.Summary, current.SummaryWork = &summary, &work
	sameEvidence := func() bool {
		return learningDigest(current.Summary) == learningDigest(next.Summary) &&
			learningDigest(current.SummaryWork) == learningDigest(next.SummaryWork)
	}
	if next.State == "failed" {
		// Settlement closes the outer job, not a second chance to replace evidence.
		stopFinalReduction(&current)
		return sameEvidence() && validFinalReduction(d, next, false)
	}
	if next.State != "translating" {
		return false
	}
	switch next.Summary.State {
	case "pending", "generating":
		if phase != "pending" || current.SummaryWork.Attempted {
			return false
		}
		current.Summary.State = next.Summary.State
		current.SummaryWork.Attempted = next.Summary.State == "generating"
		return sameEvidence()
	case "attention", "completed":
		if phase != "pending" && phase != "generating" {
			return false
		}
		if current.SummaryWork.Attempted != (next.SummaryWork.Attempted || next.Summary.State == "completed") {
			return false
		}
		next.State = "failed"
		return validFinalReduction(d, next, false)
	}
	return false
}

// Claim fencing prevents a canceled/retried/recovered worker from publishing results.
func (s *podcastStore) update(job podcastJob) error {
	return s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			j := &d.Jobs[i]
			if j.ID == job.ID && j.Owner == job.Owner && j.Claim == job.Claim && job.Claim != "" && podcastActive(j.State) {
				current := storedPodcast(*j)
				if hasContinuation(current) != hasContinuation(job) || hasContinuation(current) && !validContinuationUpdate(d, current, job) {
					return errPodcastClaimInvalid
				}
				if finalReduction(current) && !validReductionUpdate(d, current, job) {
					return errPodcastClaimInvalid
				}
				// Even within a claim, a stale checkpoint cannot overwrite an intent.
				if j.Journal != nil && (job.Journal == nil || job.priorSeal != j.Journal.Seal) {
					return errPodcastClaimInvalid
				}
				if job.Journal != nil && (job.Journal.Seal != job.Journal.digest(job) || job.RecoveryPolicy != 2) {
					return errPodcastClaimInvalid
				}
				if job.authorization != nil && translationConflict(d, storedPodcast(*j)) {
					return errPodcastClaimInvalid
				}
				job.TranslationRecovery = nil
				if err := validateCanonicalSource(job); err != nil {
					return err
				}
				if j.SourceVersion != "" && canonicalSourceIdentity(storedPodcast(*j)) != canonicalSourceIdentity(job) {
					return errors.New("canonical source is immutable")
				}
				job.TranscriptUnits = nil
				job.UpdatedAt = time.Now().UTC()
				// Check the old claim above, then release it atomically with the
				// scheduled backoff. No late update may reuse this worker's claim.
				if job.State == "queued" && job.ResumePending && !job.RecoveryAt.IsZero() {
					job.Claim, job.Lease = "", time.Time{}
				}
				d.Jobs[i] = podcastStoredJob{TranslationGrantClaimed: j.TranslationGrantClaimed && podcastActive(job.State), podcastJob: job, Journal: job.Journal, Owner: job.Owner, Lease: job.Lease, Claim: job.Claim, Resume: job.Resume, ResumePending: job.ResumePending, SummaryWork: job.SummaryWork}
				if err := s.write(d); err != nil {
					return err
				}
				if job.continuationPrior != nil {
					*job.continuationPrior = continuationCheckpoint(job)
				}
				if job.reductionPhase != nil {
					*job.reductionPhase = job.Summary.State
				}
				return nil
			}
		}
		return errPodcastClaimInvalid
	})
}
