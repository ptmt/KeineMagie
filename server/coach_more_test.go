package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCoachMoreAlternatesStrictKindBeyondRecentChat(t *testing.T) {
	f := newAssessmentFixture(t)
	if err := f.cfg.learningStore(f.owner).transaction(func(d *learningData) error {
		d.Profiles["de"] = learningProfile{Language: "de", CEFR: "B2"}
		d.Profiles["ru"] = learningProfile{Language: "ru", CEFR: "A1"}
		return nil
	}, true); err != nil {
		t.Fatal(err)
	}
	if err := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		d.Turns[0].Attempt = &coachAttempt{Outcome: "correct", AssessmentState: "completed"}
		for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
			d.Turns = append(d.Turns, coachTurn{ID: id, State: "completed", Result: &coachResult{Kind: "clarification", Message: "OK"}})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"cloze", "short_rephrase"} {
		f.reply = func(r *http.Request) (string, error) {
			var req struct {
				Instructions string
				Text         struct {
					Format struct {
						Schema struct {
							Properties map[string]struct{ Enum []string }
						}
					}
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(req.Instructions, "self-assessed B2") || !strings.Contains(req.Instructions, "operation") {
				t.Errorf("missing course difficulty")
			}
			choices := req.Text.Format.Schema.Properties["kind"].Enum
			if len(choices) != 1 || choices[0] != kind || !strings.Contains(req.Instructions, "Return only kind "+kind) {
				t.Errorf("wanted only %s, got %v", kind, choices)
			}
			x := coachResult{Kind: kind, Message: "Try this.", Prompt: "Ich warte ___ den Bus.", Target: "grammar.case", Quote: "Ich warte auf den Bus.", SourceID: "translation:original", Answers: []string{"auf"}, IncorrectAnswers: []string{}, Explanation: "Use auf."}
			if kind == "short_rephrase" {
				x.Prompt, x.Answers = "Tell your colleague politely: Ich warte auf den Bus.", []string{"Ich warte gerade auf den Bus."}
			}
			b, _ := json.Marshal(x)
			return accountTranslationSSE(string(b), true, "response.completed"), nil
		}
		in := coachInput{Action: "more", RequestID: kind, Locale: "en", Language: "de"}
		if w := f.call(in); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if w := f.call(coachInput{Action: "skip", TurnID: kind, RequestID: "skip-" + kind, Locale: "en"}); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if f.calls.Load() != 2 {
		t.Fatal("unexpected generation count", f.calls.Load())
	}
}

func TestCoachMoreKnownGapAndRequestedReview(t *testing.T) {
	for _, action := range []string{"more", "message"} {
		t.Run(action, func(t *testing.T) {
			f := newAssessmentFixture(t)
			if err := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
				last := d.Turns[0]
				last.Attempt = &coachAttempt{Outcome: "skipped"}
				d.Turns = nil
				for _, object := range []string{"dich", "ihn", "sie"} {
					prompt := "Ich warte ___ " + object + "."
					d.Turns = append(d.Turns, coachTurn{ID: object, Language: "de", State: "completed", Result: &coachResult{Kind: "cloze", Prompt: prompt, Quote: strings.Replace(prompt, "___", "auf", 1), SourceID: "translation:original"}, Attempt: &coachAttempt{Answer: "auf", At: time.Now().Add(-time.Hour), AssessmentState: "completed", Outcome: "correct", Assessment: &coachAssessment{Verdict: "correct"}}})
				}
				d.Turns = append(d.Turns, last)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			in := coachInput{Action: action, Locale: "ru", Language: "de", RequestID: "known-" + action}
			if action == "message" {
				in.Text = "Хочу повторить auf"
			}
			f.reply = func(r *http.Request) (string, error) {
				var req struct {
					Instructions string
					Input        []struct{ Content string }
				}
				if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
					t.Fatal(e)
				}
				var payload struct {
					Avoid    []string `json:"avoid_gaps"`
					Question string
				}
				if e := json.Unmarshal([]byte(req.Input[0].Content), &payload); e != nil {
					t.Fatal(e)
				}
				x := coachResult{Kind: "short_rephrase", Message: "Try this.", Prompt: "Politely tell a colleague you are waiting for the bus.", Target: "grammar.case", SourceID: "translation:original", Quote: "Ich warte auf den Bus.", Answers: []string{"Ich warte gerade auf den Bus."}, IncorrectAnswers: []string{}, Explanation: "Use auf."}
				if action == "more" {
					if strings.Join(payload.Avoid, ",") != "auf" || !strings.Contains(req.Instructions, "Return only kind short_rephrase") {
						t.Fatal("known gap not protected")
					}
				} else {
					if len(payload.Avoid) != 0 || payload.Question != in.Text || strings.Contains(req.Instructions, "Return only kind") {
						t.Fatal("explicit review overridden")
					}
					x.Kind = "cloze"
					x.Prompt = "Ich warte ___ den Bus."
					x.Answers = []string{"auf"}
				}
				b, _ := json.Marshal(x)
				return accountTranslationSSE(string(b), true, "response.completed"), nil
			}
			if w := f.call(in); w.Code != 200 || f.calls.Load() != 1 {
				t.Fatal(w.Code, f.calls.Load())
			}
		})
	}
}

func TestCoachMoreUsesDifferentSavedContext(t *testing.T) {
	f := newAssessmentFixture(t)
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		d.Turns[0].Attempt = &coachAttempt{Outcome: "correct", AssessmentState: "completed"}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	// Add an alternative exact owner source, without touching real history.
	ownerHistory, e := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = ownerHistory.append(translationRecord{ID: "second", translationInput: translationInput{TargetLanguage: "de"}, translationResult: translationResult{Translation: "Wir fahren mit dem Zug."}}); e != nil {
		t.Fatal(e)
	}
	f.reply = func(r *http.Request) (string, error) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		content := body["input"].([]any)[0].(map[string]any)["content"].(string)
		var payload struct {
			Sources []coachSource `json:"sources"`
		}
		_ = json.Unmarshal([]byte(content), &payload)
		if len(payload.Sources) != 1 || payload.Sources[0].ID != "translation:second" {
			t.Fatal("reused context", payload.Sources)
		}
		return accountTranslationSSE(`{"message":"Try a different example.","kind":"cloze","prompt":"Wir fahren ___ dem Zug.","target":"verb_government.preposition_case","source_id":"translation:second","quote":"Wir fahren mit dem Zug.","answers":["mit"],"incorrect_answers":[],"explanation":"mit + Dativ"}`, true, "response.completed"), nil
	}
	in := coachInput{Action: "more", Text: "More", Locale: "en", RequestID: "another"}
	if w := f.call(in); w.Code != 200 || !strings.Contains(w.Body.String(), "Wir fahren") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := f.call(in); w.Code != 200 || f.calls.Load() != 1 {
		t.Fatal("duplicate more inferred")
	}
	if w := f.call(coachInput{Action: "more", Text: "More", Locale: "en", RequestID: "stale-more"}); w.Code != 409 || f.calls.Load() != 1 {
		t.Fatal("unfinished exercise replaced", w.Code)
	}
}
