package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// This directory must be private, local, persistent, and shared by every
// generation of this service. It contains no owner data or provider secrets.
type drainProtocol struct {
	root, generation string
	lock             *os.File
	forward          *forwardBarrier
	syncDir          func(string) error // Per-instance seam for deterministic publication faults.
}
type drainRecord struct {
	Version    int    `json:"version"`
	PID        int    `json:"pid"`
	Generation string `json:"generation"`
	State      string `json:"state"`
}

func openDrainProtocol(root string) (*drainProtocol, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(root, "process.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	p := &drainProtocol{root: root, lock: lock, generation: randomAuthToken(), syncDir: syncDrainDirectory}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			p.close()
		}
	}()
	if err = p.requireAbsent("retired", "replacement.json", "held.json", "admitted.json", "activate.json"); err != nil {
		return nil, err
	}
	if _, err = os.Lstat(filepath.Join(root, "maintenance.json")); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("maintenance fence exists or cannot be inspected; explicit offline clearance required")
	}
	if _, err = os.Lstat(filepath.Join(root, "process.json")); !errors.Is(err, os.ErrNotExist) {
		// Offline release replaces the old generation with a durable one-use
		// intent. Consume it only under this process lock, by atomically writing
		// our running record below. A crash never leaves a marker-free gap.
		var intent struct {
			Version    int    `json:"version"`
			State      string `json:"state"`
			Generation string `json:"generation"`
			Token      string `json:"token"`
			// A duplicate version/state must not downgrade a v2 envelope.
			Attempt json.RawMessage `json:"attempt"`
			MAC     json.RawMessage `json:"mac"`
		}
		b, readErr := os.ReadFile(filepath.Join(root, "process.json"))
		token := os.Getenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN")
		if readErr != nil || json.Unmarshal(b, &intent) != nil || intent.Attempt != nil || intent.MAC != nil ||
			intent.Version != 1 || intent.State != "launch-intent" || intent.Generation != "offline" || token == "" || intent.Token != token {
			return nil, errors.New("prior process record exists or cannot be inspected; explicit offline clearance required")
		}
	}
	if err = os.Remove(filepath.Join(root, "complete.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err = p.write("process.json", "running"); err != nil {
		return nil, err
	}
	ok = true
	return p, nil
}
func (p *drainProtocol) close() {
	if p.lock != nil {
		p.lock.Close()
		p.lock = nil
	}
}
func (p *drainProtocol) record(state string) []byte {
	b, _ := json.Marshal(drainRecord{Version: 1, PID: os.Getpid(), Generation: p.generation, State: state})
	return append(b, '\n')
}
func (p *drainProtocol) write(name, state string) error {
	return p.publish(name, p.record(state))
}
func (p *drainProtocol) publish(name string, data []byte) error {
	f, err := os.CreateTemp(p.root, ".status-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	var published os.FileInfo
	if err == nil && p.forward != nil {
		// Pin the identity of our own publication before it becomes visible.
		published, err = f.Stat()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	if p.forward != nil {
		if err := p.checkForward(name); err != nil {
			return err
		}
	}
	path := filepath.Join(p.root, name)
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	if p.forward != nil {
		p.forward.records[name] = published
	}
	err = p.syncDir(p.root)
	if err != nil && name == "complete.json" {
		_ = os.Remove(path)
	} // Remove only positive acknowledgments; preserve negative restart barriers.
	return err
}
func (p *drainProtocol) markMaintenance() error { return p.write("maintenance.json", "fenced") }
func (p *drainProtocol) complete(l *admissionLifecycle) error {
	if err := l.result(); err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(p.root, "maintenance.json"))
	if err != nil {
		return err
	}
	var fence drainRecord
	if json.Unmarshal(b, &fence) != nil || fence.Version != 1 || fence.PID != os.Getpid() || fence.Generation != p.generation || fence.State != "fenced" {
		return errors.New("maintenance fence does not match this generation")
	}
	for _, check := range l.checks {
		if err := check(); err != nil {
			l.fail(err)
			return err
		}
	}
	if l.replacement != "" {
		if err := p.sealReplacement(l.replacement, l.previewPin); err != nil {
			return err
		}
	}
	return p.write("complete.json", "complete")
}

func syncDrainDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
