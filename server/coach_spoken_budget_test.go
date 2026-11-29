package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSpokenBudgetConcurrentPermanentIdentity(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	var admitted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if cfg.spokenBudgetIntent("owner", string(rune('a'+i)), 1, 4500, now) == nil {
				admitted.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if admitted.Load() != 1 {
		t.Fatalf("admitted %d", admitted.Load())
	}
	ledger, e := cfg.spokenBudgetRead()
	if e != nil {
		t.Fatal(e)
	}
	a := ledger.Attempts[0]
	restart := &serverConfig{historyPath: cfg.historyPath}
	if restart.spokenBudgetIntent("owner", a.Request, 1, 4500, now.AddDate(0, 1, 0)) != errSpokenDuplicate {
		t.Fatal("identity reused next month")
	}
	if e := restart.spokenBudgetSettle("owner", a.Request, json.RawMessage(`{"type":"duration","seconds":1}`)); e != nil {
		t.Fatal(e)
	}
	if e := restart.spokenBudgetSettle("owner", a.Request, json.RawMessage(`{"type":"duration","seconds":1}`)); e != nil {
		t.Fatal(e)
	}
	ledger, _ = cfg.spokenBudgetRead()
	if ledger.Attempts[0].Charged != 75 || ledger.Attempts[0].Hold != 4500 {
		t.Fatal(ledger)
	}
}
func TestSpokenBudgetStrictPreservation(t *testing.T) {
	for _, raw := range []string{`{"version":1,"attempts":[],"extra":0}`, `{"version":1,"Version":1,"attempts":[]}`, `{"version":1,"version":1,"attempts":[]}`, `{"version":1,"attempts":null}`, `broken`} {
		t.Run(raw, func(t *testing.T) {
			cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
			p := cfg.spokenBudgetPath()
			os.WriteFile(p, []byte(raw), 0600)
			if cfg.spokenBudgetIntent("o", "r", 1, 4500, time.Now()) == nil {
				t.Fatal("accepted corrupt ledger")
			}
			b, _ := os.ReadFile(p)
			if string(b) != raw {
				t.Fatal("rewrote corrupt ledger")
			}
		})
	}
}
func TestSpokenBudgetMissingUsageRetainsHold(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
	if e := cfg.spokenBudgetIntent("o", "r", 1, 4500, time.Now()); e != nil {
		t.Fatal(e)
	}
	if e := cfg.spokenBudgetSettle("o", "r", nil); e != nil {
		t.Fatal(e)
	}
	d, _ := cfg.spokenBudgetRead()
	if d.Attempts[0].Charged != 4500 || d.Attempts[0].State != "intent" {
		t.Fatal(d)
	}
}

func TestSpokenBudgetUsageStrict(t *testing.T) {
	for _, raw := range []string{`{"type":"duration","seconds":1,"seconds":0}`, `{"Type":"duration","seconds":1}`, `{"type":"duration","seconds":null}`, `{"type":"duration","seconds":"1"}`, `{"type":"duration","seconds":61}`} {
		if _, ok := spokenUsageCharge(json.RawMessage(raw)); ok {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestSpokenBudgetTCPReceiptBeforePublication(t *testing.T) {
	for _, scenario := range []string{"invalid_text", "missing_usage", "duplicate_usage", "non200_usage", "cancel", "revoke", "revoke_unsupported"} {
		t.Run(scenario, func(t *testing.T) {
			f := newAssessmentFixture(t)
			spokenJSON(f, `{"action":"start","request_id":"receipt","turn_id":"one"}`)
			var calls atomic.Int32
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatalf("synthetic local TCP fixture unavailable: %v", err)
			}
			upstream := &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get("Authorization") != "Bearer km003-synthetic-no-credential" {
					t.Error("wrong key")
				}
				switch scenario {
				case "cancel":
					if got := spokenJSON(f, `{"action":"cancel","request_id":"receipt"}`); got.Code != 200 {
						t.Error(got.Body.String())
					}
				case "revoke", "revoke_unsupported":
					if e := f.cfg.auth.store.lock.locked(func() error {
						d, e := f.cfg.auth.store.read()
						if e != nil {
							return e
						}
						delete(d.Sessions, sessionHash(f.token))
						return learningAtomicJSON(f.cfg.auth.store.lock.path, d)
					}); e != nil {
						t.Error(e)
					}
				}
				switch scenario {
				case "revoke_unsupported":
					io.WriteString(w, `{"text":"synthetic","usage":{"type":"duration","seconds":1,"extra":0}}`)
				case "invalid_text":
					io.WriteString(w, `{"text":"","usage":{"type":"duration","seconds":1}}`)
				case "missing_usage":
					io.WriteString(w, `{"text":"synthetic"}`)
				case "duplicate_usage":
					io.WriteString(w, `{"text":"synthetic","usage":{"type":"duration","seconds":1,"seconds":0}}`)
				case "non200_usage":
					w.WriteHeader(500)
					io.WriteString(w, `{"usage":{"type":"duration","seconds":0}}`)
				default:
					io.WriteString(w, `{"text":"synthetic","usage":{"type":"duration","seconds":1}}`)
				}
			})}}
			upstream.Start()
			defer upstream.Close()
			key := filepath.Join(t.TempDir(), "key")
			os.WriteFile(key, []byte("km003-synthetic-no-credential"), 0600)
			values := map[string]string{"COACH_TRANSCRIPTION_PROVIDER": "openai", "COACH_TRANSCRIPTION_MODEL": "gpt-transcribe", "COACH_TRANSCRIPTION_MONTHLY_MICRO_USD": "4500", "COACH_TRANSCRIPTION_API_KEY_FILE": key}
			f.cfg.spokenPaid = spokenLoadConfig(func(k string) string { return values[k] })
			f.cfg.spokenPaid.transport.endpoint = upstream.URL + "/v1/audio/transcriptions"
			f.cfg.spokenPaid.transport.client = upstream.Client()
			spokenPost(f, "receipt", spokenWAV())
			d, e := f.cfg.spokenBudgetRead()
			if e != nil || len(d.Attempts) != 1 {
				t.Fatalf("receipt missing %v %+v", e, d)
			}
			want := int64(75)
			if scenario == "missing_usage" || scenario == "duplicate_usage" || scenario == "non200_usage" || scenario == "revoke_unsupported" {
				want = 4500
			}
			if d.Attempts[0].Charged != want {
				t.Fatalf("charge %d want %d", d.Attempts[0].Charged, want)
			}
			if scenario == "revoke_unsupported" && d.Attempts[0].UsageReceipt != `{"type":"duration","seconds":1,"extra":0}` {
				t.Fatal("revocation discarded unsupported usage evidence")
			}
			if scenario != "revoke" {
				spokenPost(f, "receipt", spokenWAV())
				if calls.Load() != 1 {
					t.Fatal("duplicate dispatch")
				}
			}
		})
	}
}

func TestSpokenBudgetRestartChild(t *testing.T) {
	args := os.Args
	if len(args) < 3 || args[len(args)-2] != "km003-budget-child" {
		t.Skip("subprocess helper")
	}
	cfg := &serverConfig{historyPath: args[len(args)-1]}
	if e := cfg.spokenBudgetIntent("owner", "permanent", 1, 4500, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)); e != errSpokenDuplicate {
		t.Fatalf("restart retried identity: %v", e)
	}
}
func TestSpokenBudgetActualProcessRestart(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
	if e := cfg.spokenBudgetIntent("owner", "permanent", 1, 4500, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)); e != nil {
		t.Fatal(e)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestSpokenBudgetRestartChild$", "--", "km003-budget-child", cfg.historyPath)
	if b, e := child.CombinedOutput(); e != nil {
		t.Fatalf("restart %v %s", e, b)
	}
}

func TestSpokenBudgetTerminalHeadroom(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
	d := spokenBudgetLedger{Version: 1, Attempts: []spokenBudgetAttempt{}}
	for i := 0; i < spokenLedgerMax; i++ {
		d.Attempts = append(d.Attempts, spokenBudgetAttempt{Owner: sessionHash("o"), Request: fmt.Sprintf("%d%s", i, strings.Repeat("\x01", 120)), Model: "gpt-transcribe", Month: "2026-11", Rate: spokenRateRevision, Hold: 4500, Charged: 4500, State: "intent"})
	}
	if e := learningAtomicJSON(cfg.spokenBudgetPath(), d); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(cfg.spokenBudgetPath())
	if e != nil || len(b) > 8<<20 {
		t.Fatal("headroom bound", len(b), e)
	}
	if e := cfg.spokenBudgetIntent("o", "new", 1, 1<<60, time.Now()); e != errSpokenBudget {
		t.Fatal("storage admission", e)
	}
	if e := cfg.spokenBudgetSettle("o", d.Attempts[0].Request, json.RawMessage(`{"type":"duration","seconds":1}`)); e != nil {
		t.Fatal("terminal transition blocked", e)
	}
}

func TestSpokenBudgetRuntimeCapability(t *testing.T) {
	f := newAssessmentFixture(t)
	f.cfg.spokenPaid = &spokenPaidConfig{monthly: 4500, transport: spokenOpenAIConfig{key: "km003-synthetic-no-credential"}}
	if e := f.cfg.spokenBudgetIntent("owner", "spent", 1, 4500, time.Now()); e != nil {
		t.Fatal(e)
	}
	w := authCall(f.h, "GET", "/v1/learning/coach/spoken", "", f.token)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "spoken_budget_exhausted") {
		t.Fatal(w.Body.String())
	}
	os.WriteFile(f.cfg.spokenBudgetPath(), []byte("corrupt"), 0600)
	w = authCall(f.h, "GET", "/v1/learning/coach/spoken", "", f.token)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "spoken_budget_unavailable") {
		t.Fatal(w.Body.String())
	}
}

func TestSpokenBudgetNestedSchemaPreserved(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
	if e := cfg.spokenBudgetIntent("o", "r", 1, 4500, time.Now()); e != nil {
		t.Fatal(e)
	}
	original, e := os.ReadFile(cfg.spokenBudgetPath())
	if e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{
		strings.Replace(string(original), `"owner":`, `"Owner":`, 1),
		strings.Replace(string(original), `"owner":`, `"unknown":0,"owner":`, 1),
		strings.Replace(string(original), `"hold":4500,`, `"hold":4500,"hold":4500,`, 1),
		strings.Replace(string(original), `"charged":4500`, `"charged":0`, 1),
	} {
		if e := os.WriteFile(cfg.spokenBudgetPath(), []byte(raw), 0600); e != nil {
			t.Fatal(e)
		}
		if e := cfg.spokenBudgetIntent("o", "new", 1, 9000, time.Now()); e != errSpokenLedger {
			t.Fatalf("accepted nested malformed schema: %v", e)
		}
		b, _ := os.ReadFile(cfg.spokenBudgetPath())
		if string(b) != raw {
			t.Fatal("corrupt ledger rewritten")
		}
	}
}
func TestSpokenBudgetIntegerUsageRounding(t *testing.T) {
	for _, v := range []struct {
		seconds string
		want    int64
	}{{"0", 0}, {"1", 75}, {"0.0001", 1}, {"1.0000000001", 76}, {"60", 4500}} {
		raw := json.RawMessage(`{"type":"duration","seconds":` + v.seconds + `}`)
		n, ok := spokenUsageCharge(raw)
		if !ok || n != v.want {
			t.Fatalf("%s got %d %v", v.seconds, n, ok)
		}
	}
}
