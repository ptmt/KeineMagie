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

func TestDictationEditedPreviewRejectsStaleGeneration(t *testing.T) {
	f := newAssessmentFixture(t)
	seedPreview(t, f)
	if err := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
		v := dictationFind(d, "test")
		v.PlaybackPolicyVersion = 1
		v.Pacing = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w := dictationAssessmentCall(f, "PUT", "/test/preview", `{"revision":0,"text":"Guten Abend."}`)
	var v dictationRecord
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Playback.Cursor != 1 {
		t.Errorf("legacy cursor %d", v.Playback.Cursor)
	}
	for _, path := range []string{"/test/preview", "/test/audio/0"} {
		w = dictationAssessmentCall(f, "POST", path, `{"revision":0}`)
		if w.Code != 409 || f.calls.Load() != 0 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func TestDictationEditPreview(t *testing.T) {
	f := newAssessmentFixture(t)
	seedPreview(t, f)
	put := func(body string, code int) {
		w := dictationAssessmentCall(f, "PUT", "/test/preview", body)
		if w.Code != code || strings.Contains(w.Body.String(), "Abend") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	put(`{"revision":0,"text":" "}`, 400)
	put(`{"revision":0,"text":"Guten Abend. Gute Nacht."}`, 200)
	put(`{"revision":0,"text":"Überschrieben."}`, 409)
	w := dictationAssessmentCall(f, "GET", "/test/preview", "")
	if !strings.Contains(w.Body.String(), "Guten Abend. Gute Nacht.") || f.calls.Load() != 0 {
		t.Fatal(w.Body.String())
	}
	var got dictationRecord
	w = dictationAssessmentCall(f, "GET", "/test", "")
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Revision != 1 || len(got.Plan) != 8 || got.Text != "" {
		t.Fatal(w.Body.String())
	}
	put(`{"revision":1,"text":"Guten Abend."}`, 200)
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
			if w := dictationAssessmentCall(f, "PUT", "/test/preview", `{"revision":0,"text":"Andere Fassung."}`); w.Code != 409 {
				t.Fatal(w.Code)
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

func TestDictationEditDuringTranslation(t *testing.T) {
	f := newAssessmentFixture(t)
	seedPreview(t, f)
	f.reply = func(*http.Request) (string, error) {
		w := dictationAssessmentCall(f, "PUT", "/test/preview", `{"revision":0,"text":"Guten Abend."}`)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		return accountTranslationSSE(`{"text":"Доброе утро."}`, true, "response.completed"), nil
	}
	if w := dictationAssessmentCall(f, "POST", "/test/preview", "{}"); w.Code != 409 {
		t.Fatal(w.Code)
	}
	w := dictationAssessmentCall(f, "GET", "/test/preview", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "Доброе утро.") || !strings.Contains(w.Body.String(), "Guten Abend.") {
		t.Fatal(w.Body.String())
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
