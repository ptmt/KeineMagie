package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Launched twice by test_release_window.py inside its disposable fixture.
// Only reopen stores and run the actual recovery/claim predicates, never a worker.
func TestSyntheticWindowRestart(t *testing.T) {
	if os.Getenv("KM_WINDOW_FIXTURE") != "synthetic" {
		t.Skip("run via test_release_window.py")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil || filepath.Dir(exe) != filepath.Dir(cwd) || !strings.HasPrefix(filepath.Base(cwd), "window-") {
		t.Fatal("not a disposable fixture")
	}
	const path = "podcasts/jobs.json"
	raw, err := os.ReadFile(path)
	var data podcastData
	if err != nil || json.Unmarshal(raw, &data) != nil || len(data.Jobs) != 3 {
		t.Fatal("missing mixed fixture")
	}
	for _, j := range data.Jobs {
		if j.Owner != "synthetic" || j.State != "failed" {
			t.Fatal("unexpected job")
		}
	}
	cfg := &serverConfig{historyPath: filepath.Join(cwd, "history.json")}
	if err := cfg.coachStore("synthetic").transaction(false, func(d *coachData) error {
		if d.LastVisit == nil {
			t.Fatal("missing Coach change")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st, err := openPodcastStore(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(time.Hour)
	if err := st.recoverInterrupted(now); err != nil {
		t.Fatal(err)
	}
	if job, err := st.claim(now); err != nil || job.ID != "" {
		t.Fatal("restart claim", err)
	}
}
