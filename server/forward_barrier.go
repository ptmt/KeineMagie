package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"
)

var (
	lowerHex64     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	errForward     = errors.New("invalid or changed forward launch state")
	errInterrupted = errors.New("forward launch interrupted")
)

// Authentication is scoped to one admitted generation and fresh nonce. Only
// probe remote readiness, never dispatch transcription or provider work.
func (p *podcastService) forwardReady(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	key := os.Getenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN")
	nonce := r.Header.Get("X-Forward-Nonce")
	sign := func(direction string) string {
		m := hmac.New(sha256.New, []byte(key))
		fmt.Fprintf(m, "%s-v2:%s:%s", direction, p.cfg.forwardGeneration, nonce)
		return fmt.Sprintf("%x", m.Sum(nil))
	}
	if r.Method != http.MethodGet || !lowerHex64.MatchString(key) || !lowerHex64.MatchString(nonce) || !hmac.Equal([]byte(r.Header.Get("X-Forward-Proof")), []byte(sign("probe"))) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if p.ready() != nil || !p.running.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	io.WriteString(w, sign("ready"))
}

type forwardBarrier struct {
	root    os.FileInfo
	records map[string]os.FileInfo
	intent  []byte
}

func startDrainProtocol(root string, canonical bool, signals <-chan os.Signal) (*drainProtocol, error) {
	if !canonical {
		return openDrainProtocol(root)
	}
	key := os.Getenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN")
	if !lowerHex64.MatchString(key) {
		return nil, errForward
	}
	p, err := lockForwardProtocol(root)
	if err != nil {
		return nil, err
	}
	if err = p.awaitForward(key, signals); err != nil {
		p.close()
		return nil, err
	}
	p.forward = nil
	return p, nil
}

func lockForwardProtocol(root string) (*drainProtocol, error) {
	dir, err := os.Lstat(root)
	if err != nil || !privateForwardNode(dir, os.ModeDir|0700) {
		return nil, errForward
	}
	lock, err := openForwardFile(filepath.Join(root, "process.lock"), os.O_RDWR)
	if err != nil {
		return nil, err
	}
	p := &drainProtocol{root: root, lock: lock, generation: randomAuthToken(), syncDir: syncDrainDirectory}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		p.close()
		return nil, err
	}
	p.forward = &forwardBarrier{root: dir, records: make(map[string]os.FileInfo)}
	return p, nil
}

func privateForwardNode(info os.FileInfo, mode os.FileMode) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode() == mode && stat.Uid == uint32(os.Geteuid()) && (info.IsDir() || stat.Nlink == 1)
}

func openForwardFile(path string, flags int) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !privateForwardNode(info, 0600) {
		return nil, errForward
	}
	f, err := os.OpenFile(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) || !privateForwardNode(actual, 0600) {
		f.Close()
		return nil, errForward
	}
	return f, nil
}

func (p *drainProtocol) readForward(name string) ([]byte, os.FileInfo, error) {
	f, err := openForwardFile(filepath.Join(p.root, name), os.O_RDONLY)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() > 512 {
		return nil, nil, errForward
	}
	b, err := io.ReadAll(io.LimitReader(f, 513))
	if err == nil && name == "activate.json" {
		err = f.Sync()
	}
	return b, info, err
}

func forwardWire(key, state, attempt, suffix string) []byte {
	mac := hmac.New(sha256.New, []byte(key))
	fmt.Fprintf(mac, "%s-v2:%s%s", state, attempt, suffix)
	return fmt.Appendf(nil, `{"version":2,"state":"%s","attempt":"%s","mac":"%x"}`, state, attempt, mac.Sum(nil))
}

func (p *drainProtocol) requireAbsent(names ...string) error {
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(p.root, name)); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("forward launch requires absent %s", name)
		}
	}
	return nil
}

// Before each publication verify the previous phase, including the inode
// captured from the open file. An identical replacement is still a conflict.
func (p *drainProtocol) checkForward(next string) error {
	b := p.forward
	dir, err := os.Lstat(p.root)
	if err != nil || !os.SameFile(dir, b.root) || !privateForwardNode(dir, os.ModeDir|0700) {
		return errForward
	}
	lock, err := p.lock.Stat()
	if err != nil {
		return err
	}
	path, err := os.Lstat(filepath.Join(p.root, "process.lock"))
	if err != nil || !os.SameFile(lock, path) || !privateForwardNode(path, 0600) {
		return errForward
	}
	if err = p.requireAbsent("maintenance.json", "complete.json"); err != nil {
		return err
	}
	if next != "done" {
		if err = p.requireAbsent("admitted.json"); err != nil {
			return err
		}
	}
	want := p.record("running")
	if next == "process.json" {
		want = b.intent
	}
	if err = p.verifyForward("process.json", b.records["process.json"], want); err != nil {
		return err
	}
	if next == "process.json" || next == "held.json" {
		return p.requireAbsent("held.json", "activate.json")
	}
	return p.verifyForward("held.json", b.records["held.json"], p.record("held"))
}

func (p *drainProtocol) verifyForward(name string, original os.FileInfo, want []byte) error {
	data, info, err := p.readForward(name)
	if err != nil || !os.SameFile(original, info) || !original.ModTime().Equal(info.ModTime()) || !bytes.Equal(data, want) {
		return errForward
	}
	return nil
}

func checkForwardSignal(signals <-chan os.Signal) error {
	select {
	case <-signals:
		return errInterrupted
	default:
		return nil
	}
}

func (p *drainProtocol) awaitForward(key string, signals <-chan os.Signal) error {
	state, pin := "forward", ""
	if p.requireAbsent("retired") != nil {
		state = "replace"
		var err error
		pin, err = p.restartPin()
		if err != nil {
			return err
		}
	}
	if err := p.requireAbsent("replacement.json"); err != nil {
		return err
	}
	prefix := `{"version":2,"state":"` + state + `","attempt":"`
	data, info, err := p.readForward("process.json")
	if err != nil || len(data) < len(prefix)+64 {
		return errForward
	}
	attempt := string(data[len(prefix) : len(prefix)+64])
	if !lowerHex64.MatchString(attempt) || !hmac.Equal(data, forwardWire(key, state, attempt, pin)) {
		return errForward
	}
	p.forward.intent = data
	p.forward.records["process.json"] = info
	if err = p.write("process.json", "running"); err != nil {
		return err
	}
	if err = checkForwardSignal(signals); err != nil {
		return err
	}
	if err = p.write("held.json", "held"); err != nil {
		return err
	}

	// No deadline or fallback. Only this process generation can be released.
	expected := forwardWire(key, "activate", attempt, fmt.Sprintf(":%s:%d", p.generation, os.Getpid()))
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-signals:
			return errInterrupted
		case <-ticker.C:
		}
		activation, identity, err := p.readForward("activate.json")
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !hmac.Equal(activation, expected) {
			return errForward
		}
		if err = p.checkForward("admitted.json"); err != nil {
			return err
		}
		if err = checkForwardSignal(signals); err != nil {
			return err
		}
		if err = os.Rename(filepath.Join(p.root, "activate.json"), filepath.Join(p.root, "admitted.json")); err != nil {
			return err
		}
		if err = p.syncDir(p.root); err != nil {
			return err
		}
		if err = p.verifyForward("admitted.json", identity, expected); err != nil {
			return err
		}
		if err = p.requireAbsent("activate.json"); err != nil {
			return err
		}
		if err = p.checkForward("done"); err != nil {
			return err
		}
		if pin != "" {
			current, err := p.restartPin()
			if err != nil || current != pin {
				return errForward
			}
		}
		return checkForwardSignal(signals)
	}
}
