package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestCoachNaturalReply(t *testing.T) {
	f := newAssessmentFixture(t)
	grade := f.reply
	f.reply = func(r *http.Request) (string, error) {
		var wire struct {
			Instructions string `json:"instructions"`
			Input        []struct {
				Content string `json:"content"`
			} `json:"input"`
			Text json.RawMessage `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&wire); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(wire.Text), `"clarification"`) || !strings.Contains(wire.Instructions, "tentative guess") {
			t.Fatal("missing intent classification")
		}
		content := wire.Input[0].Content
		if !strings.Contains(content, "Express that you are waiting for the bus.") {
			t.Fatal("missing prompt")
		}
		if f.calls.Load() == 2 && !strings.Contains(content, "Which case does warten take?") {
			t.Fatal("follow-up missing discussion")
		}
		return accountTranslationSSE(`{"verdict":"clarification","corrected_answer":"","explanation":"Think about the preposition that goes with warten.","uncertainty_reason":""}`, true, "response.completed"), nil
	}
	in := answerInput()
	in.AllowClarification = true
	for i, q := range []string{"Which case does warten take?", "explain why"} {
		in.RequestID = []string{"q1", "q2"}[i]
		in.Text = q
		for repeat := 0; repeat < 2; repeat++ {
			if w := f.call(in); w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
		}
		d := f.read(t)
		active := coachActive(&d)
		if len(d.Turns) != i+2 || f.calls.Load() != int32(i+1) || active == nil || active.ID != "one" || active.Attempt != nil || !active.Assisted {
			t.Fatal("question consumed exercise or duplicated", d.Turns)
		}
		reply := d.Turns[i+1]
		if reply.ID != in.RequestID || reply.Text != q || reply.Result.Kind != "clarification" || reply.Result.Message == "" || reply.Attempt != nil {
			t.Fatal("missing conversation", reply)
		}
		if len(coachView(&d)["observations"].([]coachObservation)) != 0 {
			t.Fatal("discussion counted as practice")
		}
		for _, action := range coachActions(&d) {
			if action.Action == "more" {
				t.Fatal("advanced after a question")
			}
		}
	}
	f.reply = grade
	in.RequestID = "answer"
	in.Text = "Ich warte auf den Bus?"
	if w := f.call(in); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	d := f.read(t)
	a := d.Turns[0].Attempt
	if a == nil || a.Answer != in.Text || !a.Assisted || a.Outcome != "correct" || coachActive(&d) != nil || f.calls.Load() != 3 {
		t.Fatal("answer after questions", a)
	}
}

func TestCoachNaturalReplyRetry(t *testing.T) {
	f := newAssessmentFixture(t)
	in := answerInput()
	in.AllowClarification = true
	in.Text = "explain the preposition"
	f.reply = func(*http.Request) (string, error) { return "", context.DeadlineExceeded }
	if w := f.call(in); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	f.reply = func(*http.Request) (string, error) {
		return accountTranslationSSE(`{"verdict":"clarification","corrected_answer":"","explanation":"Use auf when waiting for something.","uncertainty_reason":""}`, true, "response.completed"), nil
	}
	if w := f.call(coachInput{Action: "recheck", RequestID: "retry", TurnID: in.TurnID, Locale: "en"}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	d := f.read(t)
	if len(d.Turns) != 2 || coachActive(&d) != &d.Turns[0] || d.Turns[1].Text != in.Text || d.Turns[1].Result.Kind != "clarification" {
		t.Fatal("retry lost the learner's question", d.Turns)
	}
}

func TestCoachClarificationStrictResult(t *testing.T) {
	good := `{"verdict":"clarification","corrected_answer":"","explanation":"Try the accusative.","uncertainty_reason":""}`
	if _, err := decodeCoachAssessment(good, false); err == nil {
		t.Fatal("explicit grading accepted chat")
	}
	for _, invalid := range []string{
		strings.Replace(good, `"corrected_answer":""`, `"corrected_answer":"den"`, 1),
		strings.Replace(good, `"uncertainty_reason":""`, `"uncertainty_reason":"ambiguous_exercise"`, 1),
		strings.Replace(good, "Try the accusative.", "", 1),
	} {
		if _, err := decodeCoachAssessment(invalid, true); err == nil {
			t.Fatal("invalid clarification accepted")
		}
	}
}
