package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"
)

const standaloneReceipt = "standalone-clean.json"

// Standalone never adopts a host lifecycle. The only reusable directory is
// one sealed by this mode after a successful explicit stop, under process.lock.
func openStandalone(cfg *serverConfig, root string) (*drainProtocol, error) {
	data := filepath.Dir(root)
	if os.Getenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN") != "" || filepath.Clean(cfg.authPath) != filepath.Join(data, "auth.json") || filepath.Clean(cfg.historyPath) != filepath.Join(data, "history.json") {
		return nil, errors.New("standalone requires dedicated auth/history paths and no launch token")
	}
	err := os.Mkdir(root, 0700)
	fresh := err == nil
	if fresh {
		f, e := os.OpenFile(filepath.Join(root, "process.lock"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if e != nil {
			return nil, e
		}
		if e = errors.Join(f.Close(), syncDrainDirectory(data)); e != nil {
			return nil, e
		}
	} else if !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	p, err := lockForwardProtocol(root)
	if err != nil {
		return nil, fmt.Errorf("standalone lifecycle unavailable: %w", err)
	}
	p.forward = nil // reuse only the private file and exclusive writer checks
	ok := false
	defer func() {
		if !ok {
			p.close()
		}
	}()
	admissible := restartIdle
	if !fresh {
		if err = p.checkStandaloneStop(); err != nil {
			return nil, err
		}
		admissible = standaloneRestart
	}
	if err = standaloneStores(cfg, data, admissible); err != nil {
		return nil, err
	}
	if !fresh {
		// Consume the receipt durably before admitting a successor. Interruptions
		// during rotation leave the prior process record and fail closed.
		for _, name := range []string{standaloneReceipt, "maintenance.json", "complete.json"} {
			if err = os.Remove(filepath.Join(root, name)); err != nil {
				return nil, err
			}
		}
		if err = syncDrainDirectory(root); err != nil {
			return nil, err
		}
	}
	if err = p.write("process.json", "running"); err != nil {
		return nil, err
	}
	ok = true
	return p, nil
}

func (p *drainProtocol) checkStandaloneStop() error {
	invalid := errors.New("not a clean standalone stop; refusing lifecycle directory")
	files, err := os.ReadDir(p.root)
	if err != nil || len(files) != 5 {
		return invalid
	}
	raw, _, err := p.readForward(standaloneReceipt)
	var r drainRecord
	if err != nil || json.Unmarshal(raw, &r) != nil || r.Version != 1 || r.PID <= 0 || len(r.Generation) != 43 {
		return invalid
	}
	for name, state := range map[string]string{standaloneReceipt: "standalone-stop", "process.json": "running", "maintenance.json": "fenced", "complete.json": "complete"} {
		r.State = state
		expected, _ := json.Marshal(r)
		b, _, e := p.readForward(name)
		if e != nil || !bytes.Equal(b, append(expected, '\n')) {
			return invalid
		}
	}
	return nil
}

// Reuse the policy-aware restart reader before starting any scheduler. No
// migration, quota reset, retry replay, or implicit user provisioning.
func standaloneStores(cfg *serverConfig, data string, admissible func(podcastData) bool) error {
	owners := map[string]bool{}
	for _, name := range []string{"auth.json", "podcasts/jobs.json"} {
		path := filepath.Join(data, name)
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if _, err := readRestartFile(path, name, owners, admissible); err != nil {
			return fmt.Errorf("standalone requires compatible %s: %w", name, err)
		}
	}
	for owner := range cfg.canonicalConsentedOwners {
		if !owners[owner] {
			return errors.New("standalone canonical owner absent from auth store")
		}
	}
	return nil
}

// Only a clean standalone successor may inherit admitted work. Never
// interpret resume_pending alone as permission to repeat a paid dispatch.
func standaloneRestart(d podcastData) bool {
	if d.Jobs == nil {
		return false
	}
	idle := d
	idle.Jobs = make([]podcastStoredJob, 0, len(d.Jobs))
	queued := 0
	today := map[string]int{}
	for i, j := range d.Jobs {
		if j.State != "queued" {
			idle.Jobs = append(idle.Jobs, j)
			continue
		}
		queued++
		if queued > 32 || j.Claim != "" || !j.Lease.IsZero() || j.TranslationGrantClaimed {
			return false
		}
		if j.ResumePending && j.RecoveryAt.IsZero() {
			// The exclusive worker revokes translation and unknown-summary
			// grants before claim. Ordinary summary-only work must be safe
			// to claim as-is. None consumes a new import attempt.
			job := storedPodcast(j)
			translation := j.Journal != nil && j.Journal.Queued != nil && len(authorizedTranslation(d, job, *j.Journal.Queued)) != 0
			if hasContinuation(job) {
				if !validContinuation(d, job) {
					return false
				}
			} else if !translation && !validFinalReduction(d, job, true) && !standaloneSummaryQueue(d, job) {
				return false
			}
		} else {
			budget := d.Budgets[sessionHash(j.Owner)]
			if budget.Day == j.CreatedAt.UTC().Format(time.DateOnly) {
				today[j.Owner]++
			}
			if today[j.Owner] > budget.Attempts || !standaloneImportQueue(d, j, budget) {
				return false
			}
		}
		for k, other := range d.Jobs {
			if i != k && (other.ID == j.ID || podcastSameEpisode(storedPodcast(j), storedPodcast(other))) {
				return false
			}
		}
	}
	return restartIdle(idle)
}

// Only the summary POST may queue this continuation. It does not reserve
// another import attempt and cannot fall back to translation or ASR.
func standaloneSummaryQueue(d podcastData, j podcastJob) bool {
	if j.ID == "" || !podcastSummaryOnlyReady(j) || j.Summary.State != "pending" || j.SummaryWork.Attempted ||
		!j.RecoveryAt.IsZero() || hasFinalReduction(j) || podcastSummaryUncertainIdentity(d, j) ||
		j.Journal != nil && (j.Journal.Queued != nil || !validateTranslationReceipts(d, j, true)) {
		return false
	}
	if j.Summary.TranscriptHash == "" {
		// Before the first claim there is no transcript hash or prior work.
		want := newSummaryEvidenceWork(j)
		want.Only = true
		return reflect.DeepEqual(j.Summary, &podcastSummary{State: "pending"}) && reflect.DeepEqual(j.SummaryWork, want)
	}
	_, err := validateSummaryHistory(j, true)
	return err == nil
}

// Called after journal seal, receipt, and uncertainty checks. The last
// response must explain this exact next batch, not merely an earlier one.
func standaloneTranslationBackoff(j podcastJob) bool {
	if j.RecoveryAttempts < 1 || j.RecoveryAttempts > 3 || j.RecoveryAt.IsZero() ||
		j.Journal == nil || j.Journal.IncompleteHistory || len(j.Journal.Attempts) == 0 ||
		j.Resume != nil && !j.Resume.Complete || j.Progress < 50 || j.Progress >= 100 {
		return false
	}
	if _, err := forwardSummary(j); err != nil {
		return false
	}
	attempts := j.Journal.Attempts
	failures := 0
	for i, a := range attempts {
		if a.Action != "import" {
			return false
		}
		if a.Outcome == "invalid" && a.Cause == "provider_invalid_output" || a.Outcome == "rejected" && a.Cause == "provider_transient" {
			failures++
		} else if i == len(attempts)-1 {
			return false
		}
	}
	batches, err := podcastTranslationBatches(j.Segments)
	positions := attempts[len(attempts)-1].Positions
	if failures < j.RecoveryAttempts || err != nil || len(batches) == 0 || len(positions) != len(batches[0]) {
		return false
	}
	for i, item := range batches[0] {
		if positions[i] != item.ID {
			return false
		}
	}
	return true
}

func standaloneImportQueue(d podcastData, j podcastStoredJob, budget podcastBudget) bool {
	if len(j.ID) != 43 || j.Owner == "" || j.CreatedAt.IsZero() ||
		!learningLanguage(j.SourceLanguage) || !learningLanguage(j.TargetLanguage) || j.SourceLanguage == j.TargetLanguage ||
		(j.FeedID == "") != (j.EpisodeID == "") {
		return false
	}
	if !forwardDate(time.DateOnly, budget.Day) || budget.Attempts < 1 || budget.Attempts > 4 || budget.Day < j.CreatedAt.UTC().Format(time.DateOnly) {
		return false
	}
	if _, err := podcastURL(j.URL); err != nil {
		return false
	}
	if j.SourceURL != "" {
		if _, err := podcastURL(j.SourceURL); err != nil {
			return false
		}
	}
	// Start with episode's initial wire shape. Only explicitly listed retry
	// checkpoints may differ, so future dispatch evidence defaults to denied.
	want := podcastJob{
		RecoveryPolicy: 2, ID: j.ID, URL: j.URL, FeedID: j.FeedID, EpisodeID: j.EpisodeID,
		Title: j.Title, SourceURL: j.SourceURL, SourceLanguage: j.SourceLanguage, TargetLanguage: j.TargetLanguage,
		State: "queued", CreatedAt: j.CreatedAt, UpdatedAt: j.CreatedAt, Segments: []podcastSegment{},
		SegmentationVersion: j.SegmentationVersion,
	}
	if j.Summary != nil {
		want.Summary = &podcastSummary{State: "pending"}
	}
	row := podcastStoredJob{podcastJob: want, Owner: j.Owner}
	// Cancel before first claim followed by retry changes only UpdatedAt.
	// A retry retains checkpoints. Only a proven worker backoff can also
	// retain progress and resume an existing (even third) import attempt.
	if j.UpdatedAt.After(j.CreatedAt) {
		row.UpdatedAt = j.UpdatedAt
		if j.Attempts > 0 && (j.Attempts < 3 || j.Attempts == 3 && j.ResumePending) {
			job := storedPodcast(j)
			if podcastUncertainIdentity(d, job) || podcastSummaryBlocksPreparation(d, job) ||
				j.Journal != nil && (j.Journal.Queued != nil || !validateTranslationReceipts(d, job, true)) ||
				j.SummaryWork != nil && (j.SummaryWork.Only || j.SummaryWork.Recovery != nil) {
				return false
			}
			if j.ResumePending {
				if !standaloneTranslationBackoff(job) {
					return false
				}
				row.ResumePending, row.RecoveryAt, row.Progress = true, j.RecoveryAt, j.Progress
			}
			if j.Journal == nil {
				for _, segment := range j.Segments {
					if segment.Translation != "" {
						return false
					}
				}
			}
			row.Attempts, row.RecoveryAttempts = j.Attempts, j.RecoveryAttempts
			row.Resume, row.Segments, row.Coverage = j.Resume, j.Segments, j.Coverage
			row.SourceVersion, row.RawSegments = j.SourceVersion, j.RawSegments
			row.Summary, row.SummaryWork, row.Journal = j.Summary, j.SummaryWork, j.Journal
		}
	}
	return reflect.DeepEqual(j, row)
}
