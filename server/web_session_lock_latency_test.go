package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"
	"time"
)

// Characterization, not evidence of live contention or a latency regression.
// Only disposable synthetic auth data is used; nothing is logged from the body.
func TestWebSessionLocalLockLatency(t *testing.T) {
	for _, kind := range []string{"mutex", "flock"} {
		t.Run(kind, func(t *testing.T) {
			store, err := openAuthStore(t.TempDir() + "/auth.json")
			if err != nil {
				t.Fatal(err)
			}
			native, owner, err := store.create("synthetic-latency", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			token, err := store.createBrowser(native, owner.UserID, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			b := newBrowserAuth(&serverConfig{auth: &appleAuth{store: store, now: time.Now}})
			var unlock func()
			if kind == "mutex" {
				store.lock.mu.Lock()
				unlock = store.lock.mu.Unlock
			} else {
				f, err := os.OpenFile(store.lock.path+".lock", os.O_RDWR, 0600)
				if err != nil {
					t.Fatal(err)
				}
				if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
					f.Close()
					t.Fatal(err)
				}
				unlock = func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }
			}
			defer func() {
				if unlock != nil {
					unlock()
				}
			}()
			r := httptest.NewRequest("GET", "/v1/web/session", nil)
			r.AddCookie(&http.Cookie{Name: browserCookie, Value: token})
			w := httptest.NewRecorder()
			done := make(chan struct{})
			start := time.Now()
			go func() { b.handle(w, r); close(done) }()
			// Deliberate synthetic stimulus, not a proposed production deadline.
			select {
			case <-done:
				t.Fatal("session unexpectedly completed while auth lock held")
			case <-time.After(250 * time.Millisecond):
			}
			held := time.Since(start)
			unlock()
			unlock = nil
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("session failed to finish after lock release")
			}
			if w.Code != 200 {
				t.Fatalf("status %d", w.Code)
			}
			t.Logf("synthetic %s: held=%.3fms total=%.3fms", kind, float64(held.Microseconds())/1000, float64(time.Since(start).Microseconds())/1000)
		})
	}
}
