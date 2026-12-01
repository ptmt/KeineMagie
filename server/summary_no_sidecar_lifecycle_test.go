package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Removal policy, not an expiry repair: this never-deployed optional store
// must not be opened, created, traversed or deleted by the server lifecycle.
func TestSummaryUnusedSidecarsDoNotAffectLifecycle(t *testing.T) {
	for _, mode := range []string{"obstruction", "malformed_and_expired", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			p, _, calls := summaryWorkerFixture(t)
			dir := filepath.Join(filepath.Dir(p.store.lock.path), "summary-rejections")
			sentinel := []byte("synthetic existing data must remain unchanged")
			target := dir
			switch mode {
			case "obstruction":
				if err := os.WriteFile(dir, sentinel, 0600); err != nil {
					t.Fatal(err)
				}
			case "malformed_and_expired":
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "000-corrupt.json"), []byte("{"), 0600); err != nil {
					t.Fatal(err)
				}
				target = filepath.Join(dir, "zzz-expired.json")
				sentinel = []byte(`{"version":1,"expires_at":"2000-01-01T00:00:00Z","receipt":{"received_at":"1999-12-24T00:00:00Z"},"output":"c3ludGhldGlj"}`)
				if err := os.WriteFile(target, sentinel, 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				outside := t.TempDir()
				target = filepath.Join(outside, "sentinel")
				if err := os.WriteFile(target, sentinel, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, dir); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(p.store.lock.path)
			if err != nil {
				t.Fatal(err)
			}
			p.cfg.lifecycle = newAdmissionLifecycle()
			done := make(chan struct{})
			p.cfg.lifecycle.start(func() { defer close(done); p.cfg.runRetention() })
			defer func() {
				p.cfg.lifecycle.fence()
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				if err := p.cfg.lifecycle.wait(ctx); err != nil {
					t.Error(err)
				}
			}()
			select {
			case <-done:
				t.Fatal("unused forensic path stopped service maintenance", p.cfg.lifecycle.result())
			case <-time.After(100 * time.Millisecond):
			}
			checkAdmission := func() {
				t.Helper()
				release, ok := p.cfg.lifecycle.admit()
				if !ok {
					t.Fatal("unused forensic storage fenced unrelated admission")
				}
				release()
			}
			checkAdmission()
			after, err := os.ReadFile(target)
			if err != nil || string(after) != string(sentinel) {
				t.Fatal("existing sidecar/external data modified", err)
			}
			if mode == "obstruction" {
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
				checkAdmission()
			}
			after, err = os.ReadFile(p.store.lock.path)
			if err != nil || string(before) != string(after) || *calls != 0 {
				t.Fatal("maintenance changed paid work or invoked provider", err)
			}
		})
	}
}
