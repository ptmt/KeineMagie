package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func spokenSweepData(d *coachData, directory string, now time.Time) error {
	return sweepSpoken(d, directory, now, nil)
}
func sweepSpoken(d *coachData, directory string, now time.Time, lifecycle *admissionLifecycle) error {
	keep := map[string]bool{}
	for i := range d.Spoken {
		v := &d.Spoken[i]
		if !now.Before(v.ExpiresAt) || v.State == "canceled" {
			if v.State != "canceled" {
				v.State = "expired"
			}
			v.Transcript = ""
			v.Preview = ""
		} else if v.Digest != "" {
			keep[sessionHash(v.ID)+".audio"] = true
		}
	}
	entries, e := os.ReadDir(directory)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		remove := strings.HasSuffix(name, ".audio") && !keep[name]
		if strings.HasPrefix(name, ".validate-") || strings.HasPrefix(name, ".recording-") {
			info, e := entry.Info()
			if e != nil {
				return e
			}
			remove = now.Sub(info.ModTime()) > 24*time.Hour
		}
		if remove {
			lifecycle.invalidatePreview()
			if e := os.Remove(filepath.Join(directory, name)); e != nil && !errors.Is(e, os.ErrNotExist) {
				return e
			}
		}
	}
	return nil
}
func (cfg *serverConfig) spokenSweepExpired(now time.Time) error {
	root := filepath.Dir(cfg.historyPath)
	entries, e := os.ReadDir(filepath.Join(root, "coach"))
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		store := coachStore{lock: &historyStore{path: filepath.Join(root, "coach", entry.Name())}}
		if e := store.transactionObserved(store.lock.locked, true, func(d *coachData) error {
			return sweepSpoken(d, filepath.Join(root, "spoken-audio", strings.TrimSuffix(entry.Name(), ".json")), now, cfg.lifecycle)
		}, cfg.lifecycle.invalidatePreview); e != nil {
			return e
		}
	}
	return nil
}
