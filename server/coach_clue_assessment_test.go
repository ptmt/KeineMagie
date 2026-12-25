package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCoachVocabularyGenerationRejectsMissingClueAfterOneRepair(t *testing.T) {
	calls := 0
	payload := `{"message":"Insert a suitable noun.","kind":"cloze","prompt":"Ich mache ein ___ bei euch.","target":"vocabulary.word_choice","source_id":"translation:fixture","quote":"Ich mache ein Praktikum bei euch.","answers":["Praktikum"],"incorrect_answers":[],"explanation":"Synthetic explanation."}`
	p := &providerService{client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(accountTranslationSSE(payload, true, "response.completed")))}, nil
	})}}
	_, err := p.coachGenerate(context.Background(), "synthetic", []coachSource{{ID: "translation:fixture", Language: "de", Text: "Ich mache ein Praktikum bei euch."}}, nil, coachInput{Action: "practice", Locale: "en"}, func() error { return nil })
	if err == nil || calls != 2 {
		t.Fatal("missing clue accepted or unbounded repair", err, calls)
	}
}

func TestCoachGenerationRepairsOnceWithValidatorReason(t *testing.T) {
	bad := `{"message":"Insert a suitable noun.","kind":"cloze","prompt":"Ich mache ein ___ bei euch.","target":"vocabulary.word_choice","source_id":"translation:fixture","quote":"Ich mache ein Praktikum bei euch.","answers":["Praktikum"],"incorrect_answers":[],"explanation":"Synthetic explanation.","clue":"","clue_kind":"","clue_language":""}`
	good := `{"message":"Fill the gap.","kind":"cloze","prompt":"Ich mache ein ___ bei euch.","target":"vocabulary.word_choice","source_id":"translation:fixture","quote":"Ich mache ein Praktikum bei euch.","answers":["Praktikum"],"incorrect_answers":[],"explanation":"Synthetic explanation.","clue":"internship","clue_kind":"gloss","clue_language":"en"}`
	calls, repairInput := 0, ""
	p := &providerService{client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		payload := bad
		if calls == 2 {
			b, _ := io.ReadAll(r.Body)
			repairInput = string(b)
			payload = good
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(accountTranslationSSE(payload, true, "response.completed")))}, nil
	})}}
	result, err := p.coachGenerate(context.Background(), "synthetic", []coachSource{{ID: "translation:fixture", Language: "de", Text: "Ich mache ein Praktikum bei euch."}}, nil, coachInput{Action: "practice", Locale: "en"}, func() error { return nil })
	if err != nil || calls != 2 || result.Clue != "internship" || !strings.Contains(repairInput, "requires a non-empty meaning clue") {
		t.Fatal(err, calls, result.Clue)
	}
}

func TestCoachDecodeRepairsHarmlessSlips(t *testing.T) {
	sources := []coachSource{{ID: "translation:original", Text: "Ich warte  auf den Bus,\nder in die Stadt fährt.", Language: "de"}}
	text := `{"message":"Fill in the gap.","kind":"preposition_case","prompt":"Ich warte ___ den Bus, der in die Stadt fährt.","target":"verb_government.preposition_case","source_id":"translation:original","quote":"Ich warte auf den Bus, der in die Stadt fährt.","answers":["auf"," Auf "],"incorrect_answers":["für","auf"],"explanation":"warten auf + Akkusativ","target_text":"Bus","answer_language":"en"}`
	r, e := decodeCoach(text, sources)
	if e != nil || len(r.Answers) != 1 || len(r.IncorrectAnswers) != 1 || r.TargetText != "" || r.Quote != "Ich warte  auf den Bus,\nder in die Stadt fährt." {
		t.Fatal(e, r.Answers, r.IncorrectAnswers, r.Quote)
	}
	// Short answers still may not appear in the instruction or clue.
	if _, e := decodeCoach(strings.Replace(text, "Fill in the gap.", "Use auf here.", 1), sources); e == nil {
		t.Fatal("short answer leak in message accepted")
	}
}

func TestCoachClueAssessmentUsesVisibleMeaningNotHiddenAnswer(t *testing.T) {
	for _, verdict := range []string{"correct", "uncertain"} {
		t.Run(verdict, func(t *testing.T) {
			calls := 0
			p := &providerService{client: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				var wire map[string]any
				json.NewDecoder(req.Body).Decode(&wire)
				instructions := wire["instructions"].(string)
				if !strings.Contains(instructions, "visible clue") || !strings.Contains(instructions, "hidden source word") {
					t.Error("missing ambiguity grading contract")
				}
				content := wire["input"].([]any)[0].(map[string]any)["content"].(string)
				if !strings.Contains(content, `"clue":"a period of practical work experience"`) || !strings.Contains(content, `"learner_answer":"  Traineeship  "`) {
					t.Error("lost exact clue or answer", content)
				}
				if strings.Contains(content, `"answers"`) {
					t.Error("hidden answer list leaked into grading")
				}
				reason := ""
				if verdict == "uncertain" {
					reason = "ambiguous_exercise"
				}
				b, _ := json.Marshal(map[string]string{"verdict": verdict, "corrected_answer": "Traineeship", "explanation": "Synthetic contextual assessment.", "uncertainty_reason": reason})
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(accountTranslationSSE(string(b), true, "response.completed")))}, nil
			})}}
			turn := coachTurn{Language: "de", Result: &coachResult{Kind: "cloze", Prompt: "Ich mache ein ___ bei euch.", Clue: "a period of practical work experience", ClueKind: "gloss", ClueLanguage: "en", Answers: []string{"Praktikum"}}, Attempt: &coachAttempt{Answer: "  Traineeship  "}}
			got, e := p.coachAssessGenerate(context.Background(), "synthetic", coachSource{ID: "translation:fixture", Language: "de", Text: "Ich mache ein Praktikum bei euch."}, turn, "en", nil)
			if e != nil || got.Verdict != verdict || calls != 1 {
				t.Fatal(got, e, calls)
			}
		})
	}
}
