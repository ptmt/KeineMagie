package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The synthetic response must satisfy the actual emitted strict provider schema.
func TestKM004PhotoProviderSchemaMatchesEmptyProvenance(t *testing.T) {
	f := newAssessmentFixture(t)
	f.reply = func(r *http.Request) (string, error) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		properties := payload["text"].(map[string]any)["format"].(map[string]any)["schema"].(map[string]any)["properties"].(map[string]any)
		for _, key := range []string{"source_id", "quote", "explanation"} {
			prop := properties[key].(map[string]any)
			if minimum, ok := prop["minLength"].(float64); ok && minimum > 0 {
				t.Errorf("photo requires empty %s but emitted strict schema requires minLength %v", key, minimum)
			}
		}
		if _, ok := payload["max_output_tokens"]; ok {
			t.Error("ChatGPT plan Responses documentation prohibits max_output_tokens")
		}
		return accountTranslationSSE(`{"message":"Synthetic fixture.","kind":"clarification","prompt":"","target":"vocabulary.word_choice","source_id":"","quote":"","answers":[],"incorrect_answers":[],"explanation":""}`, true, "response.completed"), nil
	}
	response := f.call(coachInput{RequestID: "photo-schema", Action: "message", Text: "What is this?", Locale: "en", Image: cameraPNG()})
	if response.Code != 200 {
		t.Fatalf("status %d", response.Code)
	}
	if f.calls.Load() != 1 {
		t.Fatal("expected one synthetic wire attempt")
	}
}
