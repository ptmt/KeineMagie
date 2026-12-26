package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

const clozeQuote = "Die Mannschaft blieb unangefochten an der Spitze."
const clozeText = "Heute war das Finale. " + clozeQuote

func editedDictationFixture(t *testing.T, text string) *assessmentFixture {
	t.Helper()
	f := newAssessmentFixture(t)
	s := coachSourceChunks("dictation:original", clozeText, "de", "", "record")[0]
	if err := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
		d.Items = []dictationRecord{{ID: "original", TextID: "record", Text: text, Language: "de"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		v := &d.Turns[0]
		v.Selected = &s
		v.Result = &coachResult{Kind: "cloze", Target: "vocabulary.word_choice", SourceID: s.ID, Quote: clozeQuote, Prompt: "Die Mannschaft blieb ___ an der Spitze.", Clue: "undisputed", Answers: []string{"unangefochten"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestCoachDictationClozeAfterUnrelatedEdit(t *testing.T) {
	f := editedDictationFixture(t, "X"+clozeText)
	f.reply = func(r *http.Request) (string, error) {
		var req struct{ Input []struct{ Content string } }
		var payload struct {
			Source coachSource `json:"original_source"`
			Answer string      `json:"learner_answer"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Input) != 1 || json.Unmarshal([]byte(req.Input[0].Content), &payload) != nil || payload.Source.Text != clozeQuote || payload.Answer != "ohne" {
			t.Fatal("expected only the unchanged sentence and original answer")
		}
		return accountTranslationSSE(`{"verdict":"incorrect","corrected_answer":"unangefochten","explanation":"The preposition does not fit.","uncertainty_reason":""}`, true, "response.completed"), nil
	}
	in := answerInput()
	in.Text = "ohne"
	for range 2 {
		if w := f.call(in); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	v := f.read(t).Turns[0]
	a := v.Attempt
	if a == nil || a.AssessmentState != "completed" || a.Assessment == nil || a.Assessment.CorrectedAnswer != "unangefochten" || a.Outcome != "wrong" || v.Selected.Text != clozeText || f.calls.Load() != 1 {
		t.Fatalf("attempt=%+v calls=%d", a, f.calls.Load())
	}
}
func TestCoachDictationClozeSourceFailureRecovery(t *testing.T) {
	f := editedDictationFixture(t, "Changed sentence.")
	in := answerInput()
	in.Text = "ohne"
	in.AllowClarification = true
	w := f.call(in)
	var resp struct{ Actions []coachQuickAction }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &resp) != nil || !slices.Contains(resp.Actions, coachQuickAction{Action: "more"}) {
		t.Errorf("missing explicit way forward: %v", resp.Actions)
	}
	a := f.read(t).Turns[0].Attempt
	if a == nil || a.AssessmentError != "sources_unavailable" || a.Sent || f.calls.Load() != 0 {
		t.Fatal("unexpected dispatch")
	}
	if err := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error { d.Items[0].Text = "X" + clozeText; return nil }); err != nil {
		t.Fatal(err)
	}
	if w = f.call(in); w.Code != 200 || f.calls.Load() != 0 {
		t.Fatal("implicit replay")
	}
	retry := coachInput{RequestID: "retry", Action: "recheck", TurnID: "one", Locale: "en"}
	for range 2 {
		if w = f.call(retry); w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	v := f.read(t).Turns[0]
	if v.Attempt.AssessmentState != "completed" || v.Attempt.Answer != in.Text || !v.Attempt.At.Equal(a.At) || len(v.PriorAttempts) != 1 || v.PriorAttempts[0].ID != a.ID || f.calls.Load() != 1 {
		t.Fatal("recheck lost original attempt or duplicated inference")
	}
}

func TestCoachDictationClozeEditFences(t *testing.T) {
	for _, tc := range []string{"duplicate", "partial", "changed", "language", "record", "deleted", "focus", "inflight"} {
		t.Run(tc, func(t *testing.T) {
			f := editedDictationFixture(t, "X"+clozeText)
			if err := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
				v := &d.Items[0]
				switch tc {
				case "duplicate":
					v.Text += " " + clozeQuote
				case "partial":
					v.Text = "Nicht" + clozeQuote
				case "changed":
					v.Text = "Die Mannschaft blieb an der Spitze."
				case "language":
					v.Language = "en"
				case "record":
					v.TextID = "replacement"
				case "deleted":
					d.Deleted = map[string]bool{v.ID: true}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if tc == "focus" {
				if err := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { d.Turns[0].Selected.Focus = &coachFocus{Kind: "dictation"}; return nil }); err != nil {
					t.Fatal(err)
				}
			}
			var want int32
			if tc == "inflight" {
				want = 1
				reply := f.reply
				f.reply = func(r *http.Request) (string, error) {
					if err := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error { d.Items[0].Text = "Y" + clozeText; return nil }); err != nil {
						t.Fatal(err)
					}
					return reply(r)
				}
			}
			if w := f.call(answerInput()); w.Code != 200 {
				t.Fatal(w.Code)
			}
			v := f.read(t).Turns[0]
			if v.Attempt == nil || v.Attempt.AssessmentError != "sources_unavailable" || v.Attempt.Assessment != nil || f.calls.Load() != want {
				t.Fatal("source fence failed")
			}
			if _, err := f.cfg.coachDisclosureSource(f.owner, v); err == nil {
				t.Fatal("stale disclosure")
			}
		})
	}
}
