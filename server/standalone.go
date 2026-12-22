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

// Only a clean standalone successor may inherit first admissions. In particular,
// queued recovery grants are burned by recoverInterrupted, not safe to inherit.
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
		budget := d.Budgets[sessionHash(j.Owner)]
		if budget.Day == j.CreatedAt.UTC().Format(time.DateOnly) {
			today[j.Owner]++
		}
		if queued > 32 || today[j.Owner] > budget.Attempts || !initialPodcastQueue(j, budget) {
			return false
		}
		for k, other := range d.Jobs {
			if i != k && (other.ID == j.ID || podcastSameEpisode(storedPodcast(j), storedPodcast(other))) {
				return false
			}
		}
	}
	return restartIdle(idle)
}

func initialPodcastQueue(j podcastStoredJob, budget podcastBudget) bool {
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
	// Match episode's initial wire shape by inclusion: claims, leases, attempts,
	// checkpoints and any future dispatch evidence must all remain zero.
	want := podcastJob{
		RecoveryPolicy: 2, ID: j.ID, URL: j.URL, FeedID: j.FeedID, EpisodeID: j.EpisodeID,
		Title: j.Title, SourceURL: j.SourceURL, SourceLanguage: j.SourceLanguage, TargetLanguage: j.TargetLanguage,
		State: "queued", CreatedAt: j.CreatedAt, UpdatedAt: j.CreatedAt, Segments: []podcastSegment{},
		SegmentationVersion: j.SegmentationVersion,
	}
	if j.Summary != nil {
		want.Summary = &podcastSummary{State: "pending"}
	}
	return reflect.DeepEqual(j, podcastStoredJob{podcastJob: want, Owner: j.Owner})
}
