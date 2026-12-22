package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// A compatible writer consumes the previous writer's exact scheduler state,
// never a migration-time whitelist of known episodes or receipts. Recompute
// under process.lock at completion, offline rotation, held start and release.
func (p *drainProtocol) restartPin() (string, error) {
	data := filepath.Dir(p.root)
	owner := os.Getenv("PODCAST_CANONICAL_CONSENTED_OWNERS")
	history, e := filepath.Abs(getenv("HISTORY_PATH", "data/history.json"))
	if e != nil {
		return "", e
	}
	auth, e := filepath.Abs(getenv("AUTH_PATH", "data/auth.json"))
	if e != nil {
		return "", e
	}
	base, e := filepath.Abs(data)
	if e != nil || history != filepath.Join(base, "history.json") || auth != filepath.Join(base, "auth.json") || os.Getenv("PODCAST_CANONICAL_ADMISSIONS") != "1" || !canonicalOwnerConsent(owner)[owner] {
		return "", errForward
	}
	owners := make(map[string]bool)
	h := sha256.New()
	fmt.Fprintf(h, "restart-1:%q:", owner)
	for _, name := range []string{".", "lifecycle", "lifecycle/process.lock", "podcasts", "podcasts/jobs.json.lock", "auth.json", "podcasts/jobs.json", "history.json"} {
		path := filepath.Join(data, name)
		info, e := os.Lstat(path)
		if errors.Is(e, os.ErrNotExist) && (name == "podcasts/jobs.json" || name == "history.json") {
			fmt.Fprintf(h, "%s:absent;", name)
			continue
		}
		if e != nil {
			return "", e
		}
		stat := info.Sys().(*syscall.Stat_t)
		fmt.Fprintf(h, "%s:%d:%d:%d:%d:%d;", name, stat.Dev, stat.Ino, stat.Uid, stat.Gid, stat.Mode)
		switch name {
		case ".", "lifecycle", "podcasts":
			if !info.IsDir() || stat.Uid != uint32(os.Geteuid()) {
				return "", errForward
			}
		case "lifecycle/process.lock":
			held, e := p.lock.Stat()
			if e != nil || !os.SameFile(info, held) || !privateForwardNode(info, 0600) {
				return "", errForward
			}
		case "podcasts/jobs.json.lock":
			if !privateForwardNode(info, 0600) {
				return "", errForward
			}
		default:
			digest, e := restartFile(path, name, owners)
			if e != nil {
				return "", e
			}
			h.Write(digest)
		}
	}
	if !owners[owner] {
		return "", errForward
	}
	return fmt.Sprintf(":%x", h.Sum(nil)), nil
}

func restartFile(path, name string, owners map[string]bool) ([]byte, error) {
	return readRestartFile(path, name, owners, restartIdle)
}

func readRestartFile(path, name string, owners map[string]bool, admissible func(podcastData) bool) ([]byte, error) {
	f, e := openForwardFile(path, os.O_RDONLY)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	h := sha256.New()
	if name == "history.json" {
		_, e = io.Copy(h, f)
		return h.Sum(nil), e
	}
	raw, e := io.ReadAll(io.LimitReader(f, podcastStoreMaxBytes+1))
	if e != nil || len(raw) > podcastStoreMaxBytes {
		return nil, errForward
	}
	if name == "auth.json" {
		_, err := forwardRead(raw, func(d authData) (bool, error) {
			for _, id := range d.Users {
				owners[id] = true
			}
			return forwardAuth(d)
		})
		if err != nil {
			return nil, err
		}
		h.Write(raw)
		return h.Sum(nil), nil
	}
	// Strict wire compatibility plus the real runtime reader (journal seals,
	// policy versions, canonical source). Neither may normalize the store.
	_, e = forwardRead(raw, func(d podcastData) (bool, error) {
		for _, job := range d.Jobs {
			if !owners[job.Owner] {
				return false, errForward
			}
		}
		for _, sub := range d.Subscriptions {
			if !owners[sub.Owner] {
				return false, errForward
			}
		}
		accounts := make(map[string]bool, len(owners))
		for id := range owners {
			accounts[sessionHash(id)] = true
		}
		for key := range d.Budgets {
			if !accounts[key] {
				return false, errForward
			}
		}
		if !admissible(d) {
			return false, errForward
		}
		return false, nil
	})
	if e != nil {
		return nil, e
	}
	if _, e = decodePodcastStore(raw); e != nil {
		return nil, e
	}
	h.Write(raw)
	return h.Sum(nil), nil
}

func (p *drainProtocol) sealReplacement(ticket, expectedPin string) error {
	key := os.Getenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN")
	if !lowerHex64.MatchString(key) || !lowerHex64.MatchString(ticket) || p.requireAbsent("replacement.json") != nil {
		return errForward
	}
	pin, e := p.restartPin()
	if e != nil {
		return e
	}
	if pin != expectedPin {
		return errForward
	}
	return p.publish("replacement.json", forwardWire(key, "drained", ticket, fmt.Sprintf(":%s:%d%s", p.generation, os.Getpid(), pin)))
}

// Candidate preview on a read-only mount while the old process owns the
// lock. Advisory only: never substitute this for an authenticated drain.
func recurringCheck() error {
	root := filepath.Join(filepath.Dir(getenv("HISTORY_PATH", "data/history.json")), "lifecycle")
	lock, e := openForwardFile(filepath.Join(root, "process.lock"), os.O_RDONLY)
	if e != nil {
		return e
	}
	defer lock.Close()
	p := drainProtocol{root: root, lock: lock}
	_, e = p.restartPin()
	return e
}

// Offline, stdin only. A crash at any point leaves either the old running
// barrier or a one-use, owner/volume-bound replacement intent. Neither can
// start serving without a fresh, generation-specific activation.
func recurringHandoff(in io.Reader) error {
	b, e := io.ReadAll(io.LimitReader(in, 513))
	if e != nil || len(b) > 512 {
		return errForward
	}
	lines := strings.Split(string(b), "\n")
	if len(lines) != 7 || lines[6] != "" {
		return errForward
	}
	key, prior, generation, ticket, next, attempt := lines[0], lines[1], lines[2], lines[3], lines[4], lines[5]
	if len(generation) != 43 || key == next || prior == attempt {
		return errForward
	}
	for _, v := range []string{key, prior, ticket, next, attempt} {
		if !lowerHex64.MatchString(v) {
			return errForward
		}
	}
	root := filepath.Join(filepath.Dir(getenv("HISTORY_PATH", "data/history.json")), "lifecycle")
	p, e := lockForwardProtocol(root)
	if e != nil {
		return e
	}
	defer p.close()
	p.forward = nil
	if p.requireAbsent("activate.json") != nil {
		return errForward
	}
	pin, e := p.restartPin()
	if e != nil {
		return e
	}
	raw, _, e := p.readForward("process.json")
	var record drainRecord
	if e != nil || json.Unmarshal(raw, &record) != nil || record.PID < 1 || record.Generation != generation || record.Version != 1 {
		return errForward
	}
	suffix := fmt.Sprintf(":%s:%d", generation, record.PID)
	expected := map[string][]byte{"admitted.json": forwardWire(key, "activate", prior, suffix), "replacement.json": forwardWire(key, "drained", ticket, suffix+pin)}
	for name, state := range map[string]string{"process.json": "running", "held.json": "held", "maintenance.json": "fenced", "complete.json": "complete"} {
		record.State = state
		wire, _ := json.Marshal(record)
		expected[name] = append(wire, '\n')
	}
	nodes := map[string]os.FileInfo{}
	for name, want := range expected {
		got, node, e := p.readForward(name)
		if e != nil || !hmac.Equal(got, want) {
			return errForward
		}
		nodes[name] = node
	}
	retired := filepath.Join(root, "retired")
	if e = os.Mkdir(retired, 0700); e != nil && !errors.Is(e, os.ErrExist) {
		return e
	}
	dir, e := os.Lstat(retired)
	if e != nil || !privateForwardNode(dir, os.ModeDir|0700) {
		return errForward
	}
	if p.requireAbsent(filepath.Join("retired", attempt)) != nil {
		return errForward
	}
	archive := &drainProtocol{root: filepath.Join(retired, prior), syncDir: syncDrainDirectory}
	if e = os.Mkdir(archive.root, 0700); e != nil {
		return e
	}
	for name, want := range expected {
		if e = archive.publish(name, want); e != nil {
			return e
		}
		got, _, e := archive.readForward(name)
		if e != nil || !bytes.Equal(got, want) {
			return errForward
		}
	}
	if syncDrainDirectory(retired) != nil || syncDrainDirectory(root) != nil {
		return errForward
	}
	for name, want := range expected {
		if e = p.verifyForward(name, nodes[name], want); e != nil {
			return e
		}
		if name != "process.json" {
			if e = os.Remove(filepath.Join(root, name)); e != nil {
				return e
			}
		}
	}
	if syncDrainDirectory(root) != nil || p.requireAbsent("activate.json") != nil {
		return errForward
	}
	current, e := p.restartPin()
	if e != nil || current != pin {
		return errForward
	}
	return p.publish("process.json", forwardWire(next, "replace", attempt, pin))
}
