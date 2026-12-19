package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync"
	"syscall"
	"time"
)

// One gate for HTTP and scheduler batches. Parents own their nested work and
// must join it before releasing admission. A fence is irreversible.
type admissionLifecycle struct {
	signals       <-chan os.Signal
	stopRequested bool
	checks        []func() error // Registered before the server starts; run only after join.
	mu            sync.Mutex
	active        int
	loops         int
	challenge     string
	protocol      *drainProtocol
	previewPin    string
	replacement   string // set only by an authenticated conditional fence
	deadline      time.Time
	fenced        bool
	err           error
	stop          chan struct{}
	idle          chan struct{}
}

func newAdmissionLifecycle() *admissionLifecycle {
	return &admissionLifecycle{stop: make(chan struct{}), idle: make(chan struct{})}
}
func (l *admissionLifecycle) admit() (func(), bool) { return l.enter(false) }

// A poll counts as work, but only a real store mutation invalidates
// the challenge once it finishes. Invalidate before any write, even on error.
func (l *admissionLifecycle) invalidatePreview() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.challenge = ""
	l.mu.Unlock()
}

func (l *admissionLifecycle) enter(poll bool) (func(), bool) {
	if l == nil {
		return func() {}, true
	} // Handler-only embeds have no runtime workers.
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.fenced {
		l.consumeSignalsLocked()
	}
	if l.fenced {
		return nil, false
	}
	if !poll {
		l.challenge = ""
	}
	l.active++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.active--
		if l.fenced && l.active == 0 {
			close(l.idle)
		}
	}, true
}
func (l *admissionLifecycle) fence() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fenceLocked()
}
func (l *admissionLifecycle) fenceLocked() {
	if l.fenced {
		return
	}
	l.fenced = true
	close(l.stop)
	if l.active == 0 {
		close(l.idle)
	}
}
func (l *admissionLifecycle) fail(err error) {
	if l == nil || err == nil {
		return
	}
	l.mu.Lock()
	l.err = errors.Join(l.err, err)
	l.fenceLocked()
	l.mu.Unlock()
}
func (l *admissionLifecycle) stopping() <-chan struct{} {
	if l == nil {
		return nil
	}
	return l.stop
}
func (l *admissionLifecycle) start(fn func()) {
	release, ok := l.admit()
	if !ok {
		return
	}
	l.mu.Lock()
	l.loops++
	l.mu.Unlock()
	go func() {
		defer release()
		defer func() { l.mu.Lock(); l.loops--; l.mu.Unlock() }()
		fn()
	}()
}
func (l *admissionLifecycle) result() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.fenced || l.active != 0 {
		return errors.New("drain is not quiescent")
	}
	return l.err
}
func (l *admissionLifecycle) wait(ctx context.Context) error {
	select {
	case <-l.idle:
		return l.result()
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (l *admissionLifecycle) wrap(next http.Handler) http.Handler {
	if l == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		release, ok := l.enter(r.URL.Path == "/internal/forward-idle" || r.URL.Path == "/health")
		if !ok {
			w.Header().Set("Cache-Control", "no-store")
			writeError(w, http.StatusServiceUnavailable, "maintenance")
			return
		}
		defer release()
		next.ServeHTTP(w, r)
	})
}

// Bound before startup producers are registered.
func (l *admissionLifecycle) bindSignals(signals <-chan os.Signal) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.signals = signals
	l.consumeSignalsLocked()
}

// Queue inspection and admission share the gate mutex. Signal delivery itself
// is not the admission boundary; a previously admitted claim may still settle.
func (l *admissionLifecycle) consumeSignalsLocked() {
	for {
		select {
		case sig, ok := <-l.signals:
			if !ok {
				l.signals = nil
				return
			}
			l.signalLocked(sig)
		default:
			return
		}
	}
}
func (l *admissionLifecycle) signalLocked(sig os.Signal) {
	if sig == syscall.SIGTERM || sig == os.Interrupt {
		l.stopRequested = true
	}
	l.fenceLocked()
}
func (l *admissionLifecycle) receiveSignal(sig os.Signal) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.signalLocked(sig)
}
func (l *admissionLifecycle) stopWasRequested() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stopRequested
}
