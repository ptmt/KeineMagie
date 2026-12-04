package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCoachNormalizedTargetContract(t *testing.T) {
	text := `{"message":"Translate the highlighted phrase.","kind":"context_translation","prompt":"Ich mache ein Praktikum bei euch.","target":"vocabulary.word_choice","source_id":"translation:original","quote":"Ich mache ein Praktikum bei euch.","answers":["an internship"],"incorrect_answers":[],"explanation":"Synthetic explanation.","target_text":"ein Praktikum","answer_language":"en"}`
	result, err := decodeCoach(text, []coachSource{{ID: "translation:original", Text: "Ich mache ein  Praktikum bei euch.", Language: "de", AnswerLanguage: "en"}})
	t.Logf("err=%v prompt=%q target=%q count=%d", err, result.Prompt, result.TargetText, strings.Count(result.Prompt, result.TargetText))
	if err == nil && strings.Count(result.Prompt, result.TargetText) != 1 {
		t.Fatal("accepted normalized prompt missing validated target")
	}
}

func TestCoachNormalizationCannotHidePromptMismatch(t *testing.T) {
	text := `{"message":"Translate the highlighted phrase.","kind":"context_translation","prompt":"An unrelated Bus sentence.","target":"vocabulary.word_choice","source_id":"translation:original","quote":"Ich warte auf den Bus.","answers":["bus"],"incorrect_answers":[],"explanation":"Synthetic explanation.","target_text":"Bus","answer_language":"en"}`
	_, err := decodeCoach(text, []coachSource{{ID: "translation:original", Text: "Ich warte  auf den Bus.", Language: "de", AnswerLanguage: "en"}})
	if err == nil {
		t.Fatal("normalization hid a structural prompt/quote mismatch")
	}
}

func TestCoachFinalNormalizedContract(t *testing.T) {
	for _, tc := range []struct {
		name, source, quote, target string
		reject                      bool
	}{
		{"legitimate-whitespace", "Ich mache ein  Praktikum bei euch.", "Ich mache ein Praktikum bei euch.", "Praktikum", false},
		{"whole-word-boundary", "Ich mache ein  Praktikum bei euch.", "Ich mache ein Praktikum bei euch.", "Praktik", true},
		{"expanded-prompt-limit", "Ich mache ein" + strings.Repeat(" ", 490) + "Praktikum.", "Ich mache ein Praktikum.", "Praktikum", true},
		{"expanded-quote-limit", "Ich mache ein" + strings.Repeat(" ", 1800) + "Praktikum.", "Ich mache ein Praktikum.", "Praktikum", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _ := json.Marshal(map[string]any{"message": "Translate the highlighted phrase.", "kind": "context_translation", "prompt": tc.quote, "target": "vocabulary.word_choice", "source_id": "translation:original", "quote": tc.quote, "answers": []string{"internship"}, "incorrect_answers": []string{}, "explanation": "Synthetic explanation.", "target_text": tc.target, "answer_language": "en"})
			r, err := decodeCoach(string(b), []coachSource{{ID: "translation:original", Text: tc.source, Language: "de", AnswerLanguage: "en"}})
			if (err != nil) != tc.reject {
				t.Fatalf("reject=%v err=%v", tc.reject, err)
			}
			if err == nil && (r.Prompt != tc.source || r.Quote != tc.source || strings.Count(r.Prompt, r.TargetText) != 1) {
				t.Fatalf("final contract: %+v", r)
			}
		})
	}
}
