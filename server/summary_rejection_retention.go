package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Private operator evidence, never a public result or permission to dispatch.
// Seven days from completion, at most 8 rejects per owner / 128 per store.
// This includes exact completed text (base64 bytes, not a lossy excerpt), the
// supplied source/children and the prompt/schema contract. No credentials.
const summaryRejectionTTL = 7 * 24 * time.Hour
const summaryRejectionMaxBytes = 1 << 20

type summaryRejectedOutput struct {
	Version        int                    `json:"version"`
	OwnerHash      string                 `json:"owner_hash"`
	JobHash        string                 `json:"job_hash"`
	TranscriptHash string                 `json:"transcript_hash"`
	ExpiresAt      time.Time              `json:"expires_at"`
	Receipt        podcastSummaryResponse `json:"receipt"`
	Output         []byte                 `json:"output"`
	Input          json.RawMessage        `json:"input"`
	Instructions   string                 `json:"instructions"`
	Schema         map[string]any         `json:"schema"`
}

func (s *podcastStore) summaryRejectionDir() string {
	return filepath.Join(filepath.Dir(s.lock.path), "summary-rejections")
}

func privateSummaryDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm() != 0700 {
		return errors.New("unsafe summary evidence directory")
	}
	return nil
}

// Purge under the same cross-process lock as retention. Never follow symlinks.
// A stopped service purges on its first maintenance pass after restart. Metadata
// receipts in jobs.json are untouched; expired evidence never rearms a request.
func (s *podcastStore) cleanupSummaryRejections(now time.Time) error {
	return s.lock.locked(func() error {
		dir := s.summaryRejectionDir()
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm() != 0700 {
			return errors.New("unsafe summary evidence directory")
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		d, err := s.read()
		if err != nil {
			return err
		}
		alive := map[string]bool{}
		for _, j := range d.Jobs {
			alive[sessionHash(j.Owner)+":"+learningDigest(j.ID)] = true
		}
		changed := false
		for _, file := range files {
			info, err := file.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return errors.New("unsafe summary evidence file")
			}
			path := filepath.Join(dir, file.Name())
			remove := strings.HasPrefix(file.Name(), ".pending-")
			if !remove {
				if info.Size() > summaryRejectionMaxBytes {
					return errors.New("summary evidence exceeds bound")
				}
				f, err := os.Open(path)
				if err != nil {
					return err
				}
				b, err := io.ReadAll(io.LimitReader(f, summaryRejectionMaxBytes+1))
				f.Close()
				if err != nil {
					return err
				}
				var record summaryRejectedOutput
				if err = json.Unmarshal(b, &record); err != nil {
					return errors.New("invalid summary evidence")
				}
				if record.Version != 1 || record.ExpiresAt.IsZero() {
					return errors.New("unsupported summary evidence")
				}
				remove = !now.Before(record.ExpiresAt) || !now.Before(record.Receipt.ReceivedAt.Add(summaryRejectionTTL)) || !alive[record.OwnerHash+":"+record.JobHash]
			}
			if remove {
				if err = os.Remove(path); err != nil {
					return err
				}
				changed = true
			}
		}
		if changed {
			parent, err := os.Open(dir)
			if err != nil {
				return err
			}
			defer parent.Close()
			return parent.Sync()
		}
		return nil
	})
}

// Probe before reservation/dispatch. This prevents known capacity/permission
// failures from becoming paid lost evidence. It cannot promise against a disk
// failing after dispatch; that terminal receipt explicitly records "failed".
func (s *podcastStore) summaryRejectionReady(owner string) error {
	if err := s.cleanupSummaryRejections(time.Now()); err != nil {
		return err
	}
	return s.lock.locked(func() error {
		dir := s.summaryRejectionDir()
		if err := privateSummaryDirectory(dir); err != nil {
			return err
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		count := 0
		for _, file := range files {
			if strings.HasPrefix(file.Name(), sessionHash(owner)+"-") {
				count++
			}
		}
		if count >= 8 || len(files) >= 128 {
			return errors.New("summary evidence capacity reached")
		}
		f, err := os.CreateTemp(dir, ".pending-")
		if err != nil {
			return err
		}
		path := f.Name()
		closeErr := f.Close()
		removeErr := os.Remove(path)
		if closeErr != nil {
			return closeErr
		}
		return removeErr
	})
}

func (s *podcastStore) retainSummaryRejection(j podcastJob, receipt podcastSummaryResponse, input any, output string) error {
	return s.lock.locked(func() error {
		d, err := s.read()
		if err != nil {
			return err
		}
		found := false
		for _, row := range d.Jobs {
			if row.Owner == j.Owner && row.ID == j.ID && row.Claim == j.Claim && row.State != "canceled" && podcastTranscriptHash(storedPodcast(row)) == podcastTranscriptHash(j) {
				found = true
				break
			}
		}
		if !found {
			return errPodcastClaimInvalid
		}
		dir := s.summaryRejectionDir()
		if err = privateSummaryDirectory(dir); err != nil {
			return err
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		owner := sessionHash(j.Owner)
		count := 0
		for _, file := range files {
			if len(file.Name()) >= len(owner) && file.Name()[:len(owner)] == owner {
				count++
			}
		}
		if count >= 8 || len(files) >= 128 {
			return errors.New("summary evidence capacity reached")
		}
		content, err := json.Marshal(input)
		if err != nil {
			return err
		}
		schema, err := summarySourceSchema(content)
		if err != nil {
			return err
		}
		receipt.Retention = "saved"
		evidence := summaryRejectedOutput{Version: 1, OwnerHash: owner, JobHash: learningDigest(j.ID), TranscriptHash: podcastTranscriptHash(j), ExpiresAt: receipt.ReceivedAt.Add(summaryRejectionTTL), Receipt: receipt, Output: []byte(output), Input: content, Instructions: podcastSummaryInstructions, Schema: schema}
		b, err := json.Marshal(evidence)
		if err != nil {
			return err
		}
		if len(b) > summaryRejectionMaxBytes {
			return errors.New("summary evidence exceeds bound")
		}
		name := owner + "-" + learningDigest([]any{j.ID, receipt}) + ".json"
		path := filepath.Join(dir, name)
		if _, err = os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			return errors.New("summary evidence already exists or inaccessible")
		}
		f, err := os.CreateTemp(dir, ".pending-")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		defer f.Close()
		if _, err = f.Write(b); err != nil {
			return err
		}
		if err = f.Sync(); err != nil {
			return err
		}
		if err = f.Close(); err != nil {
			return err
		}
		if err = os.Rename(f.Name(), path); err != nil {
			return err
		}
		parent, err := os.Open(dir)
		if err != nil {
			return err
		}
		defer parent.Close()
		return parent.Sync()
	})
}
