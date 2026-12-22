package main

import (
	"path/filepath"
	"testing"
)

func TestTranslationExerciseSurvivesSameTermLookup(t *testing.T) {
	f := newAssessmentFixture(t)
	h, err := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	v := translationRecord{ID: "pair", translationInput: translationInput{Text: "We visit Berlin tomorrow.", SourceLanguage: "en", TargetLanguage: "de"}, translationResult: translationResult{Translation: "Wir besuchen morgen Berlin."}}
	s := translationFocuses(v, coachTranslationChunks(v, "translation")[0], "translation")[0]
	if s.Focus.Kind != "translation" || s.Focus.Term != "besuchen" {
		t.Fatalf("unexpected reservation %+v", s.Focus)
	}
	v.Followups = []translationFollowup{{RequestID: "lookup", Question: "Translate this", Answer: "visit", CurrentSource: &v.Text, CurrentTranslation: &v.Translation, Selection: &translationSelection{"translation", "UTF-16", 4, 12, "besuchen"}}}
	check := func(want error) {
		t.Helper()
		if err := h.write([]translationRecord{v}); err != nil {
			t.Fatal(err)
		}
		err := f.cfg.coachSourceFence(f.owner, s.ID, &s, func(got coachSource) error {
			if got.Version != s.Version || *got.Focus != *s.Focus {
				t.Fatal("reservation changed")
			}
			return nil
		})
		if err != want {
			t.Fatalf("revalidation: got %v, want %v", err, want)
		}
	}
	check(nil)
	v.Text += " Changed."
	check(errCoachConflict)
}

func TestCoachMistakeTranslationInput(t *testing.T) {
	f := newAssessmentFixture(t)
	h, err := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	v := translationRecord{ID: "pair", translationInput: translationInput{Text: "Wir besuchen morgen Berlin.", SourceLanguage: "de", TargetLanguage: "en"}, translationResult: translationResult{Translation: "We visit Berlin tomorrow."}}
	save := func() {
		if err := h.write([]translationRecord{v}); err != nil {
			t.Fatal(err)
		}
	}
	save()
	pool := func() []coachSource {
		sources, err := f.cfg.coachSourcePool(f.owner, true, "de")
		if err != nil {
			t.Fatal(err)
		}
		return sources
	}
	original := coachPracticeSelection(&coachData{}, pool(), "de")
	if original.Focus == nil || original.Focus.Field != "source" || original.Focus.Term != "besuchen" {
		t.Fatalf("unexpected input %+v", original)
	}
	turn := coachTurn{ID: "mistake", State: "completed", Language: "de", Selected: &original, Result: &coachResult{SourceID: original.ID, Kind: "cloze", Quote: v.Text, Prompt: original.Focus.prompt()}, Attempt: &coachAttempt{ID: "attempt", Answer: "besuhen", AssessmentState: "completed", Assessment: &coachAssessment{Verdict: "incorrect", CorrectedAnswer: "besuchen"}}}
	data := coachData{Turns: []coachTurn{turn, {ID: "other", State: "completed", Result: &coachResult{Prompt: "Another ___ task."}}}}
	if err := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { d.Turns = data.Turns; return nil }); err != nil {
		t.Fatal(err)
	}
	expected := original
	focus := *original.Focus
	focus.Kind, focus.TurnID, focus.Evidence = "coach", turn.ID, learningDigest([]any{turn.ID, turn.Attempt, turn.Result})
	expected.Focus = &focus
	t.Run("selection", func(t *testing.T) {
		got := coachPracticeSelection(&data, pool(), "de")
		if got.Focus == nil || *got.Focus != focus || got.Text != v.Text || got.Language != "de" || got.AnswerLanguage != "en" || got.Version != original.Version {
			t.Fatalf("wrong review %+v focus=%+v", got, got.Focus)
		}
	})
	check := func(t *testing.T, want error) {
		t.Helper()
		err := f.cfg.coachSourceFence(f.owner, expected.ID, &expected, func(s coachSource) error {
			if s.Version != original.Version || s.Text != original.Text {
				t.Fatal("wrong source")
			}
			return nil
		})
		if err != want {
			t.Fatalf("revalidation: got %v, want %v", err, want)
		}
	}
	t.Run("revalidation", func(t *testing.T) { check(t, nil) })
	v.Translation += " Changed."
	save()
	check(t, errCoachConflict)
	if got := coachPracticeSelection(&data, pool(), "de"); got.Focus != nil && got.Focus.Kind == "coach" {
		t.Fatal("review survived changed counterpart")
	}
}
