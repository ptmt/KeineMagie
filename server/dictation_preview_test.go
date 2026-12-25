package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func seedPreview(t *testing.T, f *assessmentFixture) {
	t.Helper()
	w := dictationAssessmentCall(f, "POST", "", `{"id":"test","title":"Reading","text":"Guten Morgen.","language":"de","playback_policy_version":2}`)
	if w.Code != 200 || strings.Contains(w.Body.String(), "Guten Morgen.") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestDictationPreviewPrivateCache(t *testing.T) {
	f := newAssessmentFixture(t)
	seedPreview(t, f)
	f.reply = func(r *http.Request) (string, error) {
		var body struct{ Input []struct{ Content string } }
		var input translationInput
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Input) != 1 ||
			json.Unmarshal([]byte(body.Input[0].Content), &input) != nil || input.Text != "Guten Morgen." ||
			input.SourceLanguage != "de" || input.TargetLanguage != "ru" {
			t.Fatal("unexpected preview translation input")
		}
		return accountTranslationSSE(`{"text":"Доброе утро."}`, true, "response.completed"), nil
	}
	w := dictationAssessmentCall(f, "GET", "/test/preview", "")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), "Guten Morgen.") || f.calls.Load() != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, method := range []string{"POST", "GET", "POST"} {
		w := dictationAssessmentCall(f, method, "/test/preview", "{}")
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Доброе утро.") || f.calls.Load() != 1 {
			t.Fatal(w.Code, w.Body.String(), f.calls.Load())
		}
	}
	for _, path := range []string{"", "/test"} {
		w := dictationAssessmentCall(f, "GET", path, "")
		if w.Code != 200 || strings.Contains(w.Body.String(), "Guten Morgen.") || strings.Contains(w.Body.String(), "Доброе утро.") ||
			!strings.Contains(w.Body.String(), `"assisted":false`) || !strings.Contains(w.Body.String(), `"revision":0`) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestDictationPreviewReusesTranslationHistory(t *testing.T) {
	f := newAssessmentFixture(t)
	seedPreview(t, f)
	h := &historyStore{path: filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json")}
	if err := h.append(translationRecord{ID: "saved", translationInput: translationInput{Text: "Guten Morgen.", SourceLanguage: "de", TargetLanguage: "ru"}, translationResult: translationResult{Translation: "Доброе утро!"}}); err != nil {
		t.Fatal(err)
	}
	w := dictationAssessmentCall(f, "GET", "/test/preview", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Доброе утро!") || f.calls.Load() != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestDictationPreviewClosesWhenPracticeStarts(t *testing.T) {
	for name, start := range map[string]func(*dictationRecord){
		"prepared": func(v *dictationRecord) { v.Ready = []int{0} },
		"writing":  func(v *dictationRecord) { v.Draft = "Guten" },
		"played":   func(v *dictationRecord) { v.Playback.WholeStarts = 1 },
		"checked":  func(v *dictationRecord) { v.Checked = true },
	} {
		t.Run(name, func(t *testing.T) {
			f := newAssessmentFixture(t)
			seedPreview(t, f)
			if err := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
				start(dictationFind(d, "test"))
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			for _, method := range []string{"GET", "POST"} {
				w := dictationAssessmentCall(f, method, "/test/preview", "{}")
				if w.Code != 409 || strings.Contains(w.Body.String(), "Guten Morgen.") || f.calls.Load() != 0 {
					t.Fatal(w.Code, w.Body.String())
				}
			}
		})
	}
}

func TestDictationPreviewLateTranslation(t *testing.T) {
	f := newAssessmentFixture(t)
	seedPreview(t, f)
	f.reply = func(*http.Request) (string, error) {
		// Audio became ready while the provider was translating.
		if err := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
			dictationFind(d, "test").Ready = []int{0}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return accountTranslationSSE(`{"text":"Доброе утро."}`, true, "response.completed"), nil
	}
	w := dictationAssessmentCall(f, "POST", "/test/preview", "{}")
	if w.Code != 409 || strings.Contains(w.Body.String(), "Guten Morgen.") || strings.Contains(w.Body.String(), "Доброе утро.") {
		t.Fatal(w.Code, w.Body.String())
	}
}
