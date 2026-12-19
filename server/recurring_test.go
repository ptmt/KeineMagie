package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecurringRetention(t *testing.T) {
	root := t.TempDir()
	cfg := &serverConfig{historyPath: filepath.Join(root, "history.json"), lifecycle: newAdmissionLifecycle()}
	folder := filepath.Join(root, "coach")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "example.json"), []byte(`{"turns":[],"receipts":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !cfg.retentionTick(time.Now()) {
		t.Fatal("startup sweep failed")
	}
	cfg.lifecycle.challenge = "ticket"
	if !cfg.retentionTick(time.Now()) || cfg.lifecycle.challenge != "ticket" {
		t.Fatal("no-op sweep invalidated preview")
	}
	audio := filepath.Join(root, "spoken-audio", "example")
	if err := os.MkdirAll(audio, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(audio, "expired.audio"), []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	if !cfg.retentionTick(time.Now()) || cfg.lifecycle.challenge != "" {
		t.Fatal("media deletion kept preview valid")
	}
}

func TestRecurringFence(t *testing.T) {
	key := strings.Repeat("d", 64)
	t.Setenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN", key)
	l := newAdmissionLifecycle()
	data := t.TempDir()
	t.Setenv("HISTORY_PATH", filepath.Join(data, "history.json"))
	t.Setenv("AUTH_PATH", filepath.Join(data, "auth.json"))
	t.Setenv("PODCAST_CANONICAL_ADMISSIONS", "1")
	t.Setenv("PODCAST_CANONICAL_CONSENTED_OWNERS", "owner")
	auth, err := openAuthStore(filepath.Join(data, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = auth.write(authData{Users: map[string]string{"https://appleid.apple.com\x00test": "owner"}, Sessions: map[string]authSession{}}); err != nil {
		t.Fatal(err)
	}
	protocol, err := openDrainProtocol(filepath.Join(data, "lifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	defer protocol.close()
	l.protocol = protocol
	p, err := newPodcasts(&serverConfig{historyPath: filepath.Join(data, "history.json"), forwardGeneration: "gen", lifecycle: l})
	if err != nil {
		t.Fatal(err)
	}
	p.running.Store(true)
	sign := func(op, nonce string) string {
		m := hmac.New(sha256.New, []byte(key))
		fmt.Fprintf(m, "%s-v2:gen:%s", op, nonce)
		return fmt.Sprintf("%x", m.Sum(nil))
	}
	expires := time.Now().Unix() + 120
	call := func(op, n string) string {
		r := httptest.NewRequest("POST", "/internal/forward-idle", nil)
		r.Header.Set("X-Forward-Nonce", n)
		proof := sign(op, n)
		if op == "fence" {
			prefix := fmt.Sprint(expires) + ":"
			proof = prefix + sign(op, prefix+n)
		}
		r.Header.Set("X-Forward-Proof", proof)
		w := httptest.NewRecorder()
		l.wrap(http.HandlerFunc(p.forwardIdle)).ServeHTTP(w, r)
		return w.Body.String()
	}
	n := strings.Repeat("a", 64)
	if call("probe", n) != "" {
		t.Fatal("wrong scope")
	}
	release, _ := l.admit()
	if call("prepare", n) != sign("busy", n) {
		t.Fatal("not busy")
	}
	release()
	prepare := func() string {
		a := call("prepare", n)
		if len(a) != 128 || a[64:] != sign("idle", n+":"+a[:64]) {
			t.Fatal("bad challenge")
		}
		return a[:64]
	}
	c := prepare()
	expires = time.Now().Unix() - 1
	if call("fence", c) != sign("busy", c) || l.fenced {
		t.Fatal("expired fence not safely refused")
	}
	expires = time.Now().Unix() + 120
	c = prepare()
	release, _ = l.admit()
	release()
	if call("fence", c) != sign("busy", c) || l.fenced {
		t.Fatal("intervening work")
	}
	worker, err := newPodcasts(&serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json"), lifecycle: l})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = worker.store.create("owner", "https://example.com/a.mp3", "de", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err = p.store.create("owner", "https://example.com/a.mp3", "de", time.Now()); err != nil {
		t.Fatal(err)
	}
	if call("prepare", n) != sign("busy", n) {
		t.Fatal("durable queue admitted between polls")
	}
	if err = os.Remove(p.store.lock.path); err != nil {
		t.Fatal(err)
	}
	c = prepare()
	if j, e := worker.store.claim(time.Now()); e != nil || j.ID == "" {
		t.Fatal("expected actual claim", e)
	}
	if call("fence", c) != sign("busy", c) || l.fenced {
		t.Fatal("completed claim admission left preview valid")
	}
	c = prepare()
	if call("fence", c) != sign("fenced", c) || !l.fenced {
		t.Fatal("no fence")
	}
	if _, ok := l.admit(); ok {
		t.Fatal("late admission")
	}
}
