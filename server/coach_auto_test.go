package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAutoVocabularyHandler(t *testing.T) {
	for _, kind := range []string{"selection", "translation", "dictation", "coach"} {
		t.Run(kind, func(t *testing.T) {
			f := newAssessmentFixture(t)
			sentence := "Wir besuchen morgen Berlin."
			term := "besuchen"
			rec := translationRecord{ID: "original", translationInput: translationInput{Text: "We visit Berlin tomorrow.", SourceLanguage: "en", TargetLanguage: "de"}, translationResult: translationResult{Translation: sentence}}
			if kind == "selection" {
				term = "besuchen morgen"
			}
			h, err := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
			if err != nil {
				t.Fatal(err)
			}
			if kind == "dictation" {
				for _, request := range []struct{ method, path, body string }{
					{"POST", "", `{"id":"original","title":"Synthetic","language":"de","text":"Wir besuchen morgen Berlin."}`},
					{"PUT", "/original", `{"revision":0,"mode":"whole","draft":"Wir besuhen morgen"}`},
					{"POST", "/original/check", `{"revision":1}`},
				} {
					if w := dictationAssessmentCall(f, request.method, request.path, request.body); w.Code != 200 {
						t.Fatal(w.Code, w.Body.String())
					}
				}
				if err = h.write(nil); err != nil {
					t.Fatal(err)
				}
			} else if err = h.write([]translationRecord{rec}); err != nil {
				t.Fatal(err)
			}
			var initialCalls int32
			if kind == "selection" {
				f.reply = func(*http.Request) (string, error) {
					return accountTranslationSSE(`{"answer":"посетим завтра","revised_text":null,"revised_source_text":null}`, true, "response.completed"), nil
				}
				b, _ := json.Marshal(followupInput{HistoryID: rec.ID, RequestID: "lookup", Question: "Переведи выделенное", Locale: "ru", CurrentSource: &rec.Text, CurrentTranslation: &rec.Translation, Selection: &translationSelection{"translation", "UTF-16", 4, 19, term}})
				r := httptest.NewRequest("POST", "/v1/translation-followups", strings.NewReader(string(b)))
				r.Header.Set("Authorization", "Bearer "+f.token)
				w := httptest.NewRecorder()
				f.h.ServeHTTP(w, r)
				if w.Code != 201 {
					t.Fatal(w.Code, w.Body.String())
				}
				initialCalls++
			}
			sources, err := f.cfg.coachSources(f.owner)
			if err != nil {
				t.Fatal(err)
			}
			base := sources[0]
			if err = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
				turn := &d.Turns[0]
				turn.Selected = &base
				turn.Result = &coachResult{SourceID: base.ID, Quote: sentence, Kind: "cloze", Target: "vocabulary.word_choice", Prompt: "Wir ___ morgen Berlin."}
				turn.Attempt = &coachAttempt{ID: "attempt", Answer: "besuhen", At: time.Now(), AssessmentState: "completed", Assessment: &coachAssessment{Verdict: "correct", CorrectedAnswer: "besuchen"}}
				if kind == "coach" {
					turn.Attempt = nil
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if kind == "coach" {
				f.reply = func(*http.Request) (string, error) {
					return accountTranslationSSE(`{"verdict":"incorrect","corrected_answer":"besuchen","explanation":"Check the spelling.","uncertainty_reason":""}`, true, "response.completed"), nil
				}
				if w := f.call(coachInput{Action: "answer", TurnID: "one", RequestID: "attempt", Text: "besuhen", Locale: "en"}); w.Code != 200 {
					t.Fatal(w.Code, w.Body.String())
				}
				initialCalls++
			}
			// Another reservation separates the original exercise from its review.
			if err = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
				d.Turns = append(d.Turns, coachTurn{ID: "other", State: "completed", Selected: &coachSource{ID: "passage:other:0", Text: "Wir warten auf den Zug."}, Result: &coachResult{Kind: "cloze", Prompt: "Wir warten ___ den Zug."}, Attempt: &coachAttempt{Outcome: "skipped"}})
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			f.reply = func(r *http.Request) (string, error) {
				var p struct{ Input []map[string]string }
				if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
					t.Fatal(err)
				}
				var data struct {
					Sources []struct{ Focus struct{ Kind, Term string } }
				}
				if err := json.Unmarshal([]byte(p.Input[0]["content"]), &data); err != nil {
					t.Fatal(err)
				}
				if len(data.Sources) != 1 || data.Sources[0].Focus.Kind != kind || data.Sources[0].Focus.Term != term {
					t.Errorf("wrong target %+v", data)
				}
				b, _ := json.Marshal(coachResult{SourceID: base.ID, Quote: sentence, Kind: "cloze", Prompt: strings.Replace(sentence, term, "___", 1), Answers: []string{term}, IncorrectAnswers: []string{}, Message: "Fill the gap.", Target: "vocabulary.word_choice", Clue: "Go to see a place", ClueKind: "gloss", ClueLanguage: "en", Explanation: "Travel."})
				return accountTranslationSSE(string(b), true, "response.completed"), nil
			}
			w := f.call(coachInput{Action: "practice", RequestID: "practice", Locale: "en", Language: "de"})
			if w.Code != 200 || f.calls.Load() != initialCalls+1 {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			if dir := os.Getenv("KM_COACH_WIRE_DIR"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, "auto-"+kind+".json"), w.Body.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var view struct{ Turns []json.RawMessage }
			if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
				t.Fatal(err)
			}
			var task struct {
				State, Prompt, Clue string
				Source              coachSource
			}
			if err := json.Unmarshal(view.Turns[len(view.Turns)-1], &task); err != nil || task.State != "completed" || task.Prompt != strings.Replace(sentence, term, "___", 1) || task.Clue == "" || task.Source.Family != base.Family || task.Source.ID != base.ID || task.Source.Focus != nil {
				t.Fatalf("invalid public exercise %+v %v", task, err)
			}
			if strings.Contains(string(view.Turns[len(view.Turns)-1]), term) {
				t.Fatal("answer leaked")
			}
			get := func() int {
				r := httptest.NewRequest("GET", "/v1/learning/coach?source_turn_id=practice", nil)
				r.Header.Set("Authorization", "Bearer "+f.token)
				w := httptest.NewRecorder()
				f.h.ServeHTTP(w, r)
				return w.Code
			}
			if get() != 409 {
				t.Fatal("premature disclosure")
			}
			if w = f.call(coachInput{Action: "reveal", RequestID: "reveal", TurnID: "practice", Text: "source", Locale: "en"}); w.Code != 200 || get() != 200 {
				t.Fatal("cannot reveal original", w.Code)
			}
			switch kind {
			case "selection":
				rec.Followups = nil
				err = h.write([]translationRecord{rec})
			case "translation":
				rec.Text += " changed"
				err = h.write([]translationRecord{rec})
			case "dictation":
				err = f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error { d.Deleted = map[string]bool{"original": true}; return nil })
			case "coach":
				err = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { d.Turns[0].Attempt.Excluded = true; return nil })
			}
			if err != nil || get() != 409 || f.calls.Load() != initialCalls+1 {
				t.Fatal("stale source or extra dispatch", err)
			}

		})
	}
}

func TestAutoVocabularySelectionEvidence(t *testing.T) {
	v := translationRecord{ID: "pair", translationInput: translationInput{Text: "I collect a parcel.", SourceLanguage: "en", TargetLanguage: "de"}, translationResult: translationResult{Translation: "😀 Ich hole das Paket ab."}}
	f := translationFollowup{RequestID: "lookup", Question: "Translate this", Answer: "parcel", CurrentSource: &v.Text, CurrentTranslation: &v.Translation, Selection: &translationSelection{"translation", "UTF-16", 16, 21, "Paket"}}
	s := coachTranslationChunks(v, "translation")[0]
	lookup := func() bool {
		v.Followups = []translationFollowup{f}
		for _, item := range translationFocuses(v, s, "translation") {
			if item.Focus.Kind == "selection" {
				return true
			}
		}
		return false
	}
	if !lookup() {
		t.Fatal("lost UTF-16 occurrence")
	}
	f.Question = "какой глагол?"
	if lookup() {
		t.Fatal("editing question")
	}
	f.Question = "Translate"
	f.Answer = " "
	if lookup() {
		t.Fatal("missing answer")
	}
	f.Answer = "parcel"
	f.Selection.Start--
	if lookup() {
		t.Fatal("range mismatch")
	}
	f.Selection.Start++
	draft := "Another draft"
	f.CurrentSource = &draft
	if lookup() {
		t.Fatal("changed pair")
	}
}

func TestAutoVocabularyPrefixAndMistake(t *testing.T) {
	v := dictationRecord{Text: "Heute kaufen wir frisches Brot.", Language: "de", Draft: "Heute kaufn wir", Checked: true}
	s := coachSourceChunks("dictation:d", v.Text, v.Language, "", "")[0]
	items := dictationFocuses(v, s)
	if len(items) != 1 || items[0].Focus.Term != "kaufen" {
		t.Fatalf("wrong reference spans %+v", items)
	}
	v.Checked = false
	if len(dictationFocuses(v, s)) != 0 {
		t.Fatal("unchecked draft")
	}
	a := coachAttempt{ID: "attempt", Answer: "kaufn", AssessmentState: "completed", At: time.Now(), Assessment: &coachAssessment{Verdict: "partially_correct", CorrectedAnswer: "kaufen"}}
	turn := coachTurn{ID: "turn", State: "completed", Language: "de", Selected: &s, Attempt: &a, Result: &coachResult{SourceID: s.ID, Kind: "cloze", Quote: s.Text, Prompt: "Heute ___ wir frisches Brot."}}
	d := coachData{Turns: []coachTurn{turn}}
	item, ok := coachMistake(&d, &turn, s)
	if !ok || item.Focus.Term != "kaufen" || validateCoachEvidence(&d, item) != nil {
		t.Fatal("missed correct form")
	}
	for _, q := range []string{"какой глагол?", "какой глагол", "Which verb", "Warum?"} {
		a.Answer = q
		if _, ok = coachMistake(&d, &turn, s); ok {
			t.Fatal(q)
		}
	}
	a.Answer = "kaufn"
	for _, mutate := range []func(){func() { a.Excluded = true }, func() { a.Assisted = true }, func() { a.ReviewedAt = &a.At }, func() { d.ResetAt = &a.At }, func() { d.Turns[0].PriorAttempts = []coachAttempt{{}} }, func() { a.AssessmentState = "pending" }, func() { a.Assessment.CorrectedAnswer = "kaufn" }, func() { a.Assessment.Verdict = "correct" }} {
		saved, assessment := a, *a.Assessment
		mutate()
		if validateCoachEvidence(&d, item) == nil {
			t.Fatal("stale coach evidence")
		}
		a = saved
		*a.Assessment = assessment
		d.ResetAt = nil
		d.Turns[0] = turn
	}
}

func TestAutoVocabularyManualRotation(t *testing.T) {
	base := coachSourceChunks("translation:a", "Wir besuchen morgen Berlin.", "de", "en", "")[0]
	auto, _ := focusedSource(base, "translation", "translation", 4, "besuchen", base.Version)
	manual := coachSourceChunks("vocabulary:m", "Wir fahren zum Bahnhof.", "de", "en", "")[0]
	d := coachData{}
	for i := 0; i < 20; i++ {
		s := coachSelectSource(&d, []coachSource{auto, manual, base}, "de")
		if (i%2 == 0) != (s.ID == base.ID && s.Focus == nil) || (i%4 == 1) != (s.ID == manual.ID) {
			t.Fatal(i, s)
		}
		d.Turns = append(d.Turns, coachTurn{Selected: &s})
	}
	if s := coachSelectSource(&d, []coachSource{auto}, "fr"); s.ID != "" {
		t.Fatal("wrong language")
	}
}

func TestAutoVocabularyRejectsInvalidOrStaleGeneration(t *testing.T) {
	for _, mode := range []string{"wrong-gap", "leak", "generic", "reset", "recheck", "deleted"} {
		t.Run(mode, func(t *testing.T) {
			f := newAssessmentFixture(t)
			sources, err := f.cfg.coachSources(f.owner)
			if err != nil {
				t.Fatal(err)
			}
			s := sources[0]
			if err = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
				turn := &d.Turns[0]
				turn.Selected = &s
				turn.Result.Kind = "cloze"
				turn.Result.Prompt = "Ich ___ auf den Bus."
				turn.Attempt = &coachAttempt{ID: "first", Answer: "warteh", At: time.Now(), AssessmentState: "completed", Assessment: &coachAssessment{Verdict: "incorrect", CorrectedAnswer: "warte"}}
				d.Turns = append(d.Turns, coachTurn{ID: "next", State: "completed", Result: &coachResult{Kind: "cloze", Prompt: "Wir ___ weiter.", SourceID: "dictation:other"}, Attempt: &coachAttempt{Outcome: "skipped"}})
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			f.reply = func(r *http.Request) (string, error) {
				selected := balancedInputSource(t, r)
				if selected.Focus == nil || selected.Focus.Term != "warte" {
					t.Fatalf("missing focus: %+v", selected)
				}
				x := coachResult{Kind: "cloze", SourceID: s.ID, Target: "vocabulary.word_choice", Prompt: "Ich ___ auf den Bus.", Quote: s.Text, Message: "Fill the gap.", Answers: []string{"warte"}, IncorrectAnswers: []string{}, Explanation: "Present tense.", Clue: "Stay until something arrives", ClueKind: "gloss", ClueLanguage: "en"}
				switch mode {
				case "wrong-gap":
					x.Prompt = "Ich warte auf den ___."
					x.Answers = []string{"Bus"}
				case "leak":
					x.Clue = "warte"
				case "generic":
					x.Clue = "a verb"
				case "deleted":
					h, e := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
					if e != nil {
						t.Fatal(e)
					}
					if e = h.write(nil); e != nil {
						t.Fatal(e)
					}
				default:
					if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
						if mode == "reset" {
							now := time.Now()
							d.ResetAt = &now
						} else {
							d.Turns[0].PriorAttempts = []coachAttempt{*d.Turns[0].Attempt}
						}
						return nil
					}); e != nil {
						t.Fatal(e)
					}
				}
				b, _ := json.Marshal(x)
				return accountTranslationSSE(string(b), true, "response.completed"), nil
			}
			w := f.call(coachInput{Action: "more", RequestID: "again", Locale: "en", Language: "de"})
			d := f.read(t)
			turn := coachFind(&d, "again")
			if turn == nil || turn.State != "failed" || turn.Result != nil || f.calls.Load() != 1 {
				t.Fatalf("unsafe publication or repair: %d %+v calls %d", w.Code, turn, f.calls.Load())
			}
		})
	}
}

func TestAutoVocabularyDirectionAndCooldown(t *testing.T) {
	f := newAssessmentFixture(t)
	h, err := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	rec := translationRecord{ID: "de", translationInput: translationInput{Text: "Wir besuchen morgen Berlin.", SourceLanguage: "de", TargetLanguage: "ru"}, translationResult: translationResult{Translation: "Мы завтра посетим Берлин."}}
	if err = h.write([]translationRecord{rec}); err != nil {
		t.Fatal(err)
	}
	sources, err := f.cfg.coachSourcePool(f.owner, true, "de")
	if err != nil {
		t.Fatal(err)
	}
	s := coachPracticeSelection(&coachData{}, sources, "de")
	if s.Focus == nil || s.Focus.Field != "source" || s.Language != "de" || s.Text != rec.Text || s.AnswerLanguage != "ru" {
		t.Fatalf("wrong direction %+v", s)
	}
	if err = f.cfg.coachSourceFence(f.owner, s.ID, &s, func(coachSource) error { return nil }); err != nil {
		t.Fatal(err)
	}
	d := coachData{Turns: []coachTurn{{Selected: &s, Result: &coachResult{Prompt: s.Focus.prompt()}}}}
	next := coachPracticeSelection(&d, sources, "de")
	if next.Focus == nil || next.Focus.prompt() == s.Focus.prompt() {
		t.Fatal("repeated identical cloze")
	}
}

func TestAutoVocabularyFourSignalsShareManualFamily(t *testing.T) {
	base := coachSourceChunks("translation:a", "Wir besuchen morgen Berlin.", "de", "en", "")[0]
	dict := coachSourceChunks("dictation:d", "Wir kaufen einen Apfel.", "de", "", "")[0]
	manual := coachSourceChunks("vocabulary:m", "Wir fahren zum Bahnhof.", "de", "en", "")[0]
	sources := []coachSource{base, dict, manual}
	for _, kind := range []string{"translation", "selection", "dictation", "coach"} {
		item := base
		term := "besuchen"
		if kind == "dictation" {
			item = dict
			term = "kaufen"
		}
		candidate, ok := focusedSource(item, kind, "text", 4, term, "digest")
		if !ok {
			t.Fatal(kind)
		}
		sources = append(sources, candidate)
	}
	d := coachData{}
	counts := map[string]int{}
	for i := 0; i < 48; i++ {
		s := coachSelectSource(&d, sources, "de")
		want := []string{"translation", "dictation", "vocabulary"}[i%3]
		if s.Family != want {
			t.Fatal(i, s.Family, want)
		}
		if s.Focus != nil {
			counts[s.Focus.Kind]++
		} else if s.ID == manual.ID {
			counts["manual"]++
		}
		d.Turns = append(d.Turns, coachTurn{Selected: &s})
	}
	for _, kind := range []string{"translation", "selection", "dictation", "coach"} {
		if counts[kind] != 2 || counts["manual"] != 8 {
			t.Fatal(counts)
		}
	}
}
