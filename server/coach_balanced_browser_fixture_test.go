package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Opt-in local fixture: real source/Coach/dictation/podcast handlers; no AI.
func TestCoachBalancedBrowserFixture(t *testing.T) {
	ready := os.Getenv("KM_BALANCED_BROWSER_FIXTURE")
	if ready == "" {
		t.Skip("explicit synthetic browser fixture only")
	}
	f := newAssessmentFixture(t)
	seedBalancedSources(t, f)
	if e := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
		d.Items[0].Title = "Synthetic balanced dictation"
		d.Items[0].Mode = "whole"
		d.Items[0].Plan = dictationPlan(d.Items[0].Text)
		d.Items[0].Ready = []int{}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	history, _ := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	if e := history.locked(func() error {
		items, e := history.read()
		if e != nil {
			return e
		}
		items[0].Text = "Я жду автобус."
		items[0].SourceLanguage = "ru"
		items[0].CreatedAt = time.Now().UTC()
		items[0].Idioms = []idiom{}
		items[0].Patterns = []pattern{}
		items[0].Vocabulary = []vocabularyItem{}
		return learningAtomicJSON(history.path, items)
	}); e != nil {
		t.Fatal(e)
	}
	done := make(chan struct{})
	var ledgerMu sync.Mutex
	ledger := []map[string]string{}
	record := func(r *http.Request, action string) {
		ledgerMu.Lock()
		defer ledgerMu.Unlock()
		ledger = append(ledger, map[string]string{"method": r.Method, "path": r.URL.Path, "query": r.URL.RawQuery, "action": action})
		if dest := os.Getenv("KM_BALANCED_LEDGER"); dest != "" {
			b, _ := json.MarshalIndent(map[string]any{"requests": ledger, "provider_calls": f.calls.Load()}, "", "  ")
			if e := os.WriteFile(dest, b, 0600); e != nil {
				t.Error(e)
			}
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			action := ""
			if r.Method == "POST" && r.URL.Path == "/v1/learning/coach" {
				var in coachInput
				if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
					http.Error(w, "fixture input", 400)
					return
				}
				body, _ := json.Marshal(in)
				r.Body = io.NopCloser(strings.NewReader(string(body)))
				action = in.Action
				if os.Getenv("KM_BALANCED_NATIVE_FIXTURE") == "1" && action != "seen" && action != "entry" && action != "reveal" {
					record(r, action)
					http.Error(w, "inference forbidden in source fixture", 403)
					return
				}
			}
			record(r, action)
		}
		switch r.URL.Path {
		case "/__fixture/select":
			family := r.URL.Query().Get("family")
			sources, e := f.cfg.coachSources(f.owner)
			if e != nil {
				t.Error(e)
				http.Error(w, "fixture sources", 500)
				return
			}
			for _, source := range sources {
				if source.Family != family {
					continue
				}
				if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
					*d = coachData{Turns: []coachTurn{{ID: "balanced-browser", State: "completed", At: time.Now().UTC(), Language: source.Language, Selected: &source, SelectionPolicy: coachSelectionPolicy, Result: &coachResult{Message: "Formuliere die Aussage anders.", Kind: "short_rephrase", Prompt: "Formuliere die Aussage anders.", Target: "grammar.case", SourceID: source.ID, Quote: source.Text, Answers: []string{"Synthetische Alternative."}, Explanation: "Synthetic example."}}}, Receipts: []coachReceipt{}}
					return nil
				}); e != nil {
					t.Error(e)
					http.Error(w, "fixture storage", 500)
					return
				}
				writeJSON(w, 200, map[string]string{"source_id": source.ID, "job_id": source.JobID})
				return
			}
			http.Error(w, "missing family", 404)
			return
		case "/__fixture/stop":
			writeJSON(w, 200, map[string]any{"calls": f.calls.Load()})
			select {
			case <-done:
			default:
				close(done)
			}
			return
		case "/v1/web/config":
			writeJSON(w, 200, map[string]any{"csrf_token": "fixture", "apple_available": false})
			return
		case "/v1/web/session":
			writeJSON(w, 200, map[string]any{"user": map[string]string{"id": f.owner}, "csrf_token": "fixture", "provider": map[string]any{"connected": true, "selected_model": coachModel}})
			return
		case "/v1/provider":
			writeJSON(w, 200, map[string]any{"connected": true, "selected_model": coachModel})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			clone := r.Clone(r.Context())
			clone.Header = r.Header.Clone()
			clone.Header.Set("Authorization", "Bearer "+f.token)
			clone.Header.Del("Origin")
			clone.Header.Del("Cookie")
			f.h.ServeHTTP(w, clone)
			return
		}
		publicWeb(w, r)
	}))
	defer server.Close()
	b, _ := json.Marshal(map[string]string{"url": server.URL})
	if e := os.WriteFile(ready, b, 0600); e != nil {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-time.After(func() time.Duration {
		if os.Getenv("KM_BALANCED_NATIVE_FIXTURE") == "1" {
			return 60 * time.Minute
		}
		return 2 * time.Minute
	}()):
		t.Fatal("fixture deadline")
	}
	if f.calls.Load() != 0 {
		t.Fatal("source browser flow unexpectedly inferred", f.calls.Load())
	}
}
