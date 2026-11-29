package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSpokenConfigExplicitSelectors(t *testing.T) {
	key := filepath.Join(t.TempDir(), "synthetic-key")
	os.WriteFile(key, []byte("km003-synthetic-no-credential\n"), 0600)
	good := map[string]string{"COACH_TRANSCRIPTION_PROVIDER": "openai", "COACH_TRANSCRIPTION_MODEL": "gpt-transcribe", "COACH_TRANSCRIPTION_MONTHLY_MICRO_USD": "4500", "COACH_TRANSCRIPTION_API_KEY_FILE": key}
	for _, missing := range []string{"COACH_TRANSCRIPTION_PROVIDER", "COACH_TRANSCRIPTION_MODEL", "COACH_TRANSCRIPTION_MONTHLY_MICRO_USD", "COACH_TRANSCRIPTION_API_KEY_FILE"} {
		t.Run(missing, func(t *testing.T) {
			get := func(k string) string {
				if k == missing {
					return ""
				}
				if k == "OPENAI_API_KEY" || k == "DICTATION_OPENAI_API_KEY" {
					t.Fatal("ambient credential consulted")
				}
				return good[k]
			}
			if spokenLoadConfig(get) != nil {
				t.Fatal("activated without explicit selector")
			}
		})
	}
	if spokenLoadConfig(func(k string) string { return good[k] }) == nil {
		t.Fatal("explicit existing file rejected")
	}
	if spokenLoadConfig(func(k string) string {
		if k == "COACH_TRANSCRIPTION_MONTHLY_MICRO_USD" {
			return ""
		}
		return good[k]
	}) != nil {
		t.Fatal("default budget")
	}
}
