package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func runServer(cfg *serverConfig, signals <-chan os.Signal) error {
	p, err := openDrainProtocol(filepath.Join(filepath.Dir(cfg.historyPath), "lifecycle"))
	if err != nil {
		return err
	}
	defer p.close()
	cfg.lifecycle = newAdmissionLifecycle()
	cfg.lifecycle.bindSignals(signals)
	if release, ok := cfg.lifecycle.admit(); ok {
		err = cfg.spokenSweepExpired(time.Now())
		release()
		if err != nil {
			return err
		}
	}
	listener, err := net.Listen("tcp", listenAddress())
	if err != nil {
		return err
	}
	defer listener.Close()
	handler, err := newHandler(cfg)
	if err != nil {
		return err
	}
	cfg.lifecycle.start(func() { cfg.runRetention() })
	server := &http.Server{
		Handler:           logRequests(handler),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second,
		// Paid operations retain their existing contexts and time limits.
	}
	fmt.Printf("Diktat TTS server listening on %s; generation %s\n", listener.Addr(), p.generation)
	return serveUntilStopped(server, listener, cfg.lifecycle, p, signals)
}

func (cfg *serverConfig) summarySweepExpired(now time.Time) error {
	s := &podcastStore{lock: &historyStore{path: filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json")}}
	return s.cleanupSummaryRejections(now)
}

func (cfg *serverConfig) runRetention() {
	if release, ok := cfg.lifecycle.admit(); ok {
		cfg.lifecycle.fail(cfg.summarySweepExpired(time.Now()))
		release()
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-cfg.lifecycle.stopping():
			return
		case now := <-ticker.C:
			release, ok := cfg.lifecycle.admit()
			if !ok {
				return
			}
			cfg.lifecycle.fail(cfg.spokenSweepExpired(now))
			cfg.lifecycle.fail(cfg.summarySweepExpired(now))
			release()
		}
	}
}

// SIGUSR1 requests maintenance; SIGTERM/INT requests an explicit stop. Signals
// received during drain never shorten the join. No deadline or forced exit.
func serveUntilStopped(server *http.Server, listener net.Listener, l *admissionLifecycle, p *drainProtocol, signals <-chan os.Signal) error {
	l.bindSignals(signals) // Consume startup signals before Serve can accept.
	served := make(chan struct{})
	go func() {
		defer close(served)
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			l.fail(err)
		}
	}()
	var drained <-chan error
	stopping := l.stopping()
	finished := false
	var drainErr error
	for {
		select {
		case sig, ok := <-signals:
			if !ok {
				signals = nil
				continue
			}
			l.receiveSignal(sig)
		case <-stopping:
			stopping = nil
			result := make(chan error, 1)
			drained = result
			// Registration is sealed before this control goroutine starts. It owns no
			// application work and reports only after both HTTP and worker joins.
			go func() {
				l.fail(p.markMaintenance())
				l.fail(server.Shutdown(context.Background()))
				<-served
				_ = l.wait(context.Background())
				err := p.complete(l)
				if err != nil {
					fmt.Fprintln(os.Stderr, "drain failed; no completion acknowledgment:", err)
				}
				result <- err
			}()
		case drainErr = <-drained:
			drained = nil
			finished = true
		}
		if finished && l.stopWasRequested() {
			return drainErr
		}
	}
}
