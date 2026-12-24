package main

import (
	"strings"
	"testing"
	"time"
)

func TestCoachGapChoice(t *testing.T) {
	now := time.Now()
	s := coachSource{Language: "de", Text: "Ich kann gerade nicht sprechen."}
	d := coachData{}
	add := func(prompt, verdict string) {
		d.Turns = append(d.Turns, coachTurn{State: "completed", Language: "de", Result: &coachResult{Kind: "cloze", Quote: strings.Replace(prompt, "___", "kann", 1), Prompt: prompt}, Attempt: &coachAttempt{Answer: "kann", At: now.Add(-time.Hour), AssessmentState: "completed", Assessment: &coachAssessment{Verdict: verdict, CorrectedAnswer: "kann"}}})
	}
	check := func(want string) {
		t.Helper()
		if got := strings.Join(coachKnownGaps(&d, s, now), ","); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	for i := 0; i < 3; i++ {
		add("Ich ___ schwimmen.", "correct")
	}
	check("")
	add("Er ___ laufen.", "correct")
	add("Wer ___ kommen?", "correct")
	a := d.Turns[4].Attempt
	a.Assisted = true
	check("")
	a.Assisted = false
	check("kann")
	s.Text = "Er erkannte mich."
	check("")
	s.Text = "Ich kann gerade nicht sprechen."
	add("Ich ___ lesen.", "incorrect")
	a = d.Turns[5].Attempt
	a.Answer = "können"
	check("")
	a.Excluded = true
	check("kann")
	a.Excluded = false
	a.At = now.Add(-15 * 24 * time.Hour)
	check("kann")
	d.ResetAt = &now
	check("")
}
