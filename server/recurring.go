package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The caller brackets a strict store preview with this single-use challenge.
// This handler is itself admitted. Never discount HTTP, worker batches or
// nested claims; only the idle scheduler goroutines live across batches.
func (p *podcastService) forwardIdle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	key := os.Getenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN")
	n := r.Header.Get("X-Forward-Nonce")
	proof := []byte(r.Header.Get("X-Forward-Proof"))
	sign := func(op, nonce string) string {
		m := hmac.New(sha256.New, []byte(key))
		fmt.Fprintf(m, "%s-v2:%s:%s", op, p.cfg.forwardGeneration, nonce)
		return fmt.Sprintf("%x", m.Sum(nil))
	}
	l := p.lifecycle()
	prepare := hmac.Equal(proof, []byte(sign("prepare", n)))
	stamp, signature, _ := strings.Cut(string(proof), ":")
	expires, err := strconv.ParseInt(stamp, 10, 64)
	fence := err == nil && hmac.Equal([]byte(signature), []byte(sign("fence", stamp+":"+n)))
	if l == nil || l.protocol == nil || p.store == nil ||
		p.store.lock.path != filepath.Join(filepath.Dir(l.protocol.root), "podcasts", "jobs.json") ||
		len(r.Header.Values("X-Forward-Nonce")) != 1 || len(r.Header.Values("X-Forward-Proof")) != 1 ||
		r.Method != "POST" || !lowerHex64.MatchString(key) || !lowerHex64.MatchString(n) || (!prepare && !fence) {
		w.WriteHeader(401)
		return
	}
	var fresh [32]byte
	if prepare {
		rand.Read(fresh[:])
	}
	answer := sign("busy", n)
	// Reading an atomic snapshot is speculative. Don't hold the jobs lock
	// through decoding: a poll queued behind that lock would make every
	// preview of a large store busy. A mutation invalidates the challenge;
	// we also compare the full pin at fence and again after joining.
	pin, e := l.protocol.restartPin()
	decide := func() error {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.consumeSignalsLocked()
		valid := l.previewPin == pin && l.challenge == n && time.Now().Before(l.deadline)
		l.challenge = ""
		if !l.fenced && p.running.Load() && l.active == l.loops+1 {
			if prepare {
				l.previewPin = pin
				l.challenge = fmt.Sprintf("%x", fresh)
				l.deadline = time.Now().Add(120 * time.Second)
				answer = l.challenge + sign("idle", n+":"+l.challenge)
			} else if valid && time.Now().Unix() < expires {
				l.replacement = n
				l.fenceLocked()
				answer = sign("fenced", n)
			}
		}
		return nil
	}
	// Store before gate, as for claim writes. A contended store is busy, not
	// an invitation to block the control plane behind a worker.
	if e == nil {
		_ = p.store.lock.tryLocked(decide)
	}
	if answer == sign("busy", n) {
		l.invalidatePreview()
	}
	fmt.Fprint(w, answer)
}

// Only the scheduler and restart predicates matter here. Retained leases,
// receipts and unknown outcomes on inert jobs remain untouched.
func restartIdle(d podcastData) bool {
	if d.Jobs == nil || d.Budgets == nil {
		return false
	}
	for _, s := range d.Subscriptions {
		if s.RefreshClaim != "" || !s.RefreshLease.IsZero() || s.Refreshing {
			return false
		}
	}
	for _, j := range d.Jobs {
		switch j.State {
		case "failed", "completed", "canceled":
		default:
			return false
		}
		if j.Owner == "" || j.ID == "" || j.ResumePending || j.TranslationGrantClaimed || j.Journal != nil && j.Journal.Queued != nil {
			return false
		}
	}
	return true
}
