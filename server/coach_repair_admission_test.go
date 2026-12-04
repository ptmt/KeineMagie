package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const reviewBad = `{"message":"Have 30 seconds?","kind":"clarification","prompt":"","target":"grammar.case","source_id":"translation:original","quote":"Ich warte auf den Bus.","answers":[],"incorrect_answers":[],"explanation":"A clarification, not an exercise."}`

func TestCoachRepairDailyQuota(t *testing.T) {
	t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "1")
	f := dailyFixture(t)
	f.reply = func(*http.Request) (string, error) {
		return accountTranslationSSE(reviewBad, true, "response.completed"), nil
	}
	w := dailyCall(f, "quota-repair", "Europe/Berlin")
	b, e := os.ReadFile(filepath.Join(f.cfg.provider.dir, "quotas", sessionHash(f.owner)+".json"))
	if e != nil {
		t.Fatal(e)
	}
	var q dailyTranslationQuota
	if e = json.Unmarshal(b, &q); e != nil {
		t.Fatal(e)
	}
	t.Logf("HTTP=%d provider_calls=%d durable_attempts=%d daily_limit=1", w.Code, f.calls.Load(), q.Attempts)
	if f.calls.Load() > 1 || int(f.calls.Load()) != q.Attempts {
		t.Fatalf("repair bypassed daily capacity/accounting")
	}
}

func TestCoachRepairAfterDurableCancel(t *testing.T) {
	f := dailyFixture(t)
	f.reply = func(*http.Request) (string, error) {
		if f.calls.Load() == 1 {
			d := f.read(t)
			w := f.call(coachInput{Action: "cancel", RequestID: "review-cancel", TurnID: d.Turns[0].ID, Locale: "en"})
			if w.Code != 200 {
				t.Fatalf("cancel %d %s", w.Code, w.Body.String())
			}
		}
		return accountTranslationSSE(reviewBad, true, "response.completed"), nil
	}
	w := dailyCall(f, "cancel-repair", "Europe/Berlin")
	t.Logf("HTTP=%d provider_calls=%d state=%s", w.Code, f.calls.Load(), f.read(t).Turns[0].State)
	if f.calls.Load() != 1 {
		t.Fatal("new repair dispatch after durable cancellation")
	}
}

// A logical daily claim is one exercise; the paid ledger counts both sends.
func TestCoachRepairRetainsQuotaHistory(t *testing.T) {
	t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "2")
	f := dailyFixture(t)
	path := filepath.Join(f.cfg.provider.dir, "quotas", sessionHash(f.owner)+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	raw := `{"day":"` + f.cfg.auth.now().UTC().Format("2006-01-02") + `","attempts":0,"future_hold":{"owner":"unknown","liability":37}}`
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	f.reply = func(*http.Request) (string, error) {
		return accountTranslationSSE(reviewBad, true, "response.completed"), nil
	}
	if w := dailyCall(f, "two-charges", "Europe/Berlin"); w.Code != 200 {
		t.Fatal(w.Code)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var q map[string]json.RawMessage
	if err = json.Unmarshal(b, &q); err != nil {
		t.Fatal(err)
	}
	if string(q["attempts"]) != "2" || f.calls.Load() != 2 || len(f.read(t).DailyClaims) != 1 {
		t.Fatalf("physical/logical accounting: %s calls=%d", b, f.calls.Load())
	}
	if string(q["future_hold"]) != `{"owner":"unknown","liability":37}` {
		t.Fatalf("historical liability lost: %s", b)
	}
}

type repairCloseBarrier struct {
	io.ReadCloser
	reached chan struct{}
	resume  chan struct{}
}

func (b *repairCloseBarrier) Close() error {
	err := b.ReadCloser.Close()
	close(b.reached)
	<-b.resume
	return err
}

// Body.Close runs after responseText has decoded the terminal response, before
// coachGenerate can enter repair admission. No production timing hooks or sleeps.
func TestCoachRepairAdmissionBarrier(t *testing.T) {
	for _, mode := range []string{"cancel-before-repair", "revoke-before-repair", "concurrent-request-rejected", "cancel-after-repair-admission"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "2")
			f := dailyFixture(t)
			good := f.reply
			f.reply = func(r *http.Request) (string, error) {
				if f.calls.Load() == 1 {
					return accountTranslationSSE(reviewBad, true, "response.completed"), nil
				}
				return good(r)
			}
			reached, resume := make(chan struct{}), make(chan struct{})
			original := f.cfg.provider.client.Transport
			f.cfg.provider.client = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				resp, err := original.RoundTrip(r)
				selected := int32(1)
				if mode == "cancel-after-repair-admission" {
					selected = 2
				}
				if err == nil && !strings.Contains(r.URL.Path, "models") && f.calls.Load() == selected {
					resp.Body = &repairCloseBarrier{resp.Body, reached, resume}
				}
				return resp, err
			})}
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- dailyCall(f, "barrier-turn", "Europe/Berlin") }()
			<-reached
			switch mode {
			case "revoke-before-repair":
				if err := f.cfg.auth.store.lock.locked(func() error {
					d, e := f.cfg.auth.store.read()
					if e != nil {
						return e
					}
					delete(d.Sessions, sessionHash(f.token))
					return f.cfg.auth.store.write(d)
				}); err != nil {
					t.Fatal(err)
				}
			case "concurrent-request-rejected":
				w := translationRequest(f.h, "POST", `{"text":"Hallo","source_language":"de","target_language":"ru"}`, f.token)
				if w.Code != http.StatusTooManyRequests || f.calls.Load() != 1 {
					t.Errorf("concurrent request must be rejected before inference: HTTP=%d calls=%d", w.Code, f.calls.Load())
				}
			default:
				if w := f.call(coachInput{Action: "cancel", RequestID: "barrier-cancel", TurnID: "barrier-turn", Locale: "en"}); w.Code != 200 {
					t.Fatal(w.Code)
				}
			}
			close(resume)
			w := <-done
			wantCalls, wantCharges := int32(1), 1
			if mode == "cancel-after-repair-admission" {
				wantCalls = 2
				wantCharges = 2
			}
			if mode == "concurrent-request-rejected" {
				wantCalls, wantCharges = 2, 2
			}
			if f.calls.Load() != wantCalls {
				t.Fatalf("calls=%d want %d", f.calls.Load(), wantCalls)
			}
			b, err := os.ReadFile(filepath.Join(f.cfg.provider.dir, "quotas", sessionHash(f.owner)+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var q dailyTranslationQuota
			if err = json.Unmarshal(b, &q); err != nil || q.Attempts != wantCharges {
				t.Fatalf("charges: %s %v", b, err)
			}
			d := f.read(t)
			if mode == "concurrent-request-rejected" {
				if d.Turns[0].State != "completed" || d.Turns[0].Result == nil {
					t.Fatal("rejected competitor prevented authorized repair")
				}
			} else if d.Turns[0].Result != nil {
				t.Fatal("unauthorized/late result published")
			}
			if mode == "revoke-before-repair" {
				if w.Code != 401 {
					t.Fatal(w.Code)
				}
			} else {
				if mode != "concurrent-request-rejected" && d.Turns[0].State != "canceled" {
					t.Fatal("cancel resurrected")
				}
				var err error
				f.h, err = newHandler(f.cfg)
				if err != nil {
					t.Fatal(err)
				}
				for _, id := range []string{"barrier-turn", "reopened"} {
					if w := dailyCall(f, id, "Europe/Berlin"); w.Code != 200 {
						t.Fatal(w.Code)
					}
				}
				if f.calls.Load() != wantCalls {
					t.Fatal("replay dispatched")
				}
			}
		})
	}
}

func TestCoachRepairUncertainDispatchNeverReplays(t *testing.T) {
	for _, uncertain := range []int32{1, 2} {
		t.Run(fmt.Sprint(uncertain), func(t *testing.T) {
			t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "2")
			f := dailyFixture(t)
			f.reply = func(*http.Request) (string, error) {
				if f.calls.Load() == uncertain {
					return "", context.DeadlineExceeded
				}
				return accountTranslationSSE(reviewBad, true, "response.completed"), nil
			}
			if w := dailyCall(f, "uncertain", "Europe/Berlin"); w.Code != 200 {
				t.Fatal(w.Code)
			}
			var err error
			f.h, err = newHandler(f.cfg)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"uncertain", "reopened"} {
				if w := dailyCall(f, id, "Europe/Berlin"); w.Code != 200 {
					t.Fatal(w.Code)
				}
			}
			b, err := os.ReadFile(filepath.Join(f.cfg.provider.dir, "quotas", sessionHash(f.owner)+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var q dailyTranslationQuota
			if err = json.Unmarshal(b, &q); err != nil || q.Attempts != int(uncertain) || f.calls.Load() != uncertain {
				t.Fatalf("uncertain liability/replay: %s calls=%d %v", b, f.calls.Load(), err)
			}
		})
	}
}

// Hold the synthetic provider inside RoundTrip, while real handlers compete for
// the same owner's admission. Both the first send and the repair retain fences.
func TestCoachActiveReservationThroughInference(t *testing.T) {
	for _, pending := range []int32{1, 2} {
		t.Run(fmt.Sprint(pending), func(t *testing.T) {
			t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "3")
			f := dailyFixture(t)
			good := f.reply
			reached, resume := make(chan struct{}), make(chan struct{})
			f.reply = func(r *http.Request) (string, error) {
				call := f.calls.Load()
				if call == pending {
					close(reached)
					<-resume
				}
				if call == 1 && pending == 2 {
					return accountTranslationSSE(reviewBad, true, "response.completed"), nil
				}
				if call > pending {
					return accountTranslationSSE(`{"text":"Hallo"}`, true, "response.completed"), nil
				}
				return good(r)
			}
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- dailyCall(f, "active-turn", "Europe/Berlin") }()
			select {
			case <-reached:
			case <-time.After(5 * time.Second):
				t.Fatal("provider did not reach pending send")
			}
			// Always resume even when an assertion fails, so the real handler cleans up.
			defer func() {
				close(resume)
				if w := <-done; w.Code != http.StatusOK {
					t.Errorf("original request: HTTP=%d", w.Code)
				}
				if f.calls.Load() != pending || f.read(t).Turns[0].State != "completed" {
					t.Error("original request did not complete within bounded plan")
				}
				release, err := (&providerService{dir: f.cfg.provider.dir}).beginTranslation(f.owner, f.cfg.auth.now())
				if err != nil {
					t.Errorf("active fence not released on completion: %v", err)
				} else {
					release()
				}
			}()
			w := translationRequest(f.h, "POST", `{"text":"Hallo","source_language":"de","target_language":"ru"}`, f.token)
			if w.Code != http.StatusTooManyRequests || f.calls.Load() != pending {
				t.Errorf("concurrent translation: HTTP=%d provider_calls=%d want 429/%d", w.Code, f.calls.Load(), pending)
			}
			b, err := os.ReadFile(filepath.Join(f.cfg.provider.dir, "quotas", sessionHash(f.owner)+".json"))
			var q dailyTranslationQuota
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(b, &q); err != nil || q.Attempts != int(pending) {
				t.Fatalf("pending physical charge: %s %v", b, err)
			}
			// A different service instance must see the same on-disk active fence.
			other := &providerService{dir: f.cfg.provider.dir}
			if release, err := other.beginTranslation(f.owner, f.cfg.auth.now()); err == nil {
				release()
				t.Error("independent service admitted same active owner")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			defer cancel()
			if unlock, err := f.cfg.provider.lockOwner(ctx, f.owner); err == nil {
				unlock()
				t.Error("credential mutation fence released during inference")
			}
		})
	}
}
