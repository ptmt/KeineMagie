package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Go handler serialization feeds the actual Swift DTO decoder in test_coach_wire.py.
// No private history, credentials, or live provider is involved.
func TestCoachWireExport(t *testing.T) {
	dir := os.Getenv("KM_COACH_WIRE_DIR")
	if dir == "" {
		t.Skip("cross-language runner not active")
	}
	f := newAssessmentFixture(t)
	var original coachData
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { original = *d; *d = coachData{}; return nil }); e != nil {
		t.Fatal(e)
	}
	save := func(name string) {
		r := httptest.NewRequest("GET", "/v1/learning/coach", nil)
		r.Header.Set("Authorization", "Bearer "+f.token)
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		var value map[string]json.RawMessage
		if e := json.Unmarshal(w.Body.Bytes(), &value); e != nil {
			t.Fatal(e)
		}
		for _, key := range []string{"actions", "turns", "observations"} {
			if string(value[key]) == "null" || value[key] == nil {
				t.Fatal("null Coach array", key)
			}
		}
		if e := os.WriteFile(filepath.Join(dir, name+".json"), w.Body.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
	}
	save("initial")
	if w := f.call(coachInput{Action: "entry", RequestID: "offer", Locale: "ru"}); w.Code != 200 {
		t.Fatal(w.Code)
	}
	save("offer")
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { *d = original; return nil }); e != nil {
		t.Fatal(e)
	}
	save("exercise")
	if w := f.call(answerInput()); w.Code != 200 {
		t.Fatal(w.Code)
	}
	save("assessment")
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		a := coachFind(d, "one").Attempt
		a.Assessment = nil
		a.AssessmentState = "pending"
		a.Outcome = "ambiguous"
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	save("pending")
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { coachFind(d, "one").Attempt.AssessmentState = "failed"; return nil }); e != nil {
		t.Fatal(e)
	}
	save("failed")
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { coachFind(d, "one").Attempt.AssessmentState = ""; return nil }); e != nil {
		t.Fatal(e)
	}
	save("legacy")
	if w := f.call(coachInput{RequestID: "reset", Action: "reset", Locale: "en"}); w.Code != 200 {
		t.Fatal(w.Code)
	}
	save("reset")
	f.reply = func(*http.Request) (string, error) {
		return accountTranslationSSE(`{"message":"Synthetic progress: one retained translation; dictation unavailable."}`, true, "response.completed"), nil
	}
	if w := f.call(coachInput{Action: "progress", RequestID: "progress-wire", Locale: "en"}); w.Code != 200 {
		t.Fatal(w.Code)
	}
	save("progress")
	vocabulary, err := decodeCoach(vocabularyFixture, vocabularySources(t))
	if err != nil {
		t.Fatal(err)
	}
	if err = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		d.Turns = append(d.Turns, coachTurn{ID: "context-word", State: "completed", Language: "de", Result: &vocabulary})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	save("context-translation")
	f.reply = func(*http.Request) (string, error) {
		return accountTranslationSSE(`{"message":"Synthetic camera wire answer.","kind":"clarification","prompt":"","target":"vocabulary.word_choice","source_id":"","quote":"","answers":[],"incorrect_answers":[],"explanation":""}`, true, "response.completed"), nil
	}
	if w := f.call(coachInput{Action: "message", RequestID: "camera-wire", Text: "  literal camera question  ", Locale: "en", Image: cameraPNG()}); w.Code != 200 {
		t.Fatal(w.Code)
	}
	save("camera")
	if w := f.call(coachInput{Action: "delete_image", RequestID: "camera-delete", TurnID: "camera-wire", Locale: "en"}); w.Code != 200 {
		t.Fatal(w.Code)
	}
	save("camera-deleted")
	seedBalancedSources(t, f)
	sources, e := f.cfg.coachSources(f.owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, source := range sources {
		if source.Family != "dictation" && source.Family != "vocabulary" {
			continue
		}
		id := "balanced-" + source.Family
		if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
			d.Turns = append(d.Turns, coachTurn{ID: id, State: "completed", Language: source.Language, Selected: &source, SelectionPolicy: coachSelectionPolicy, Result: &coachResult{Message: "Synthetic exercise.", Kind: "short_rephrase", Prompt: "Rephrase the statement.", Target: "grammar.case", SourceID: source.ID, Quote: source.Text, Answers: []string{"Synthetic alternative."}}})
			return nil
		}); e != nil {
			t.Fatal(e)
		}
		if w := f.call(coachInput{Action: "reveal", RequestID: id + "-reveal", TurnID: id, Text: "source", Locale: "en"}); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		save(source.Family + "-source")
	}
	if f.calls.Load() != 3 {
		t.Fatal("GET inferred")
	}
}
