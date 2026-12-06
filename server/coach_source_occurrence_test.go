package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// Persist the same UTF-16 range/full segment quote as learning_vocabulary.go.
func TestCoachBalancedSavedOccurrenceHandler(t *testing.T) {
	for _, tc := range []struct {
		name, text, term, want string
		offset                 bool
		delta                  int
	}{
		{"substring", "Die Bankerin kommt heute. Wir sitzen auf der Bank.", "Bank", "Wir sitzen auf der Bank.", true, 0},
		{"repeated-unicode", "😀 Café e\u0301: Die Bank ist geschlossen. Wir sitzen auf der Bank.", "Bank", "Wir sitzen auf der Bank.", true, 0},
		{"legacy-unique", "Die Bankerin kommt heute. Wir sitzen auf der Bank.", "Bank", "Wir sitzen auf der Bank.", false, 0},
		{"legacy-outside-quote", "Die Bankerin kommt heute. Wir sitzen auf der Bank.", "Bank", "", false, 0},
		{"legacy-ambiguous", "Die Bank ist geschlossen. Wir sitzen auf der Bank.", "Bank", "", false, 0},
		{"invalid-range", "😀 Die Bank ist geschlossen. Wir sitzen auf der Bank.", "Bank", "", true, -1},
		{"combining-boundary", "Wir sehen eine Bank\u0301 heute.", "Bank", "", true, 0},
		{"number-boundary", "Wir sehen eine Bank2 heute.", "Bank", "", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAssessmentFixture(t)
			j := seedBalancedSources(t, f)
			store, _ := openPodcastStore(filepath.Join(filepath.Dir(f.cfg.historyPath), "podcasts", "jobs.json"))
			j.Segments[0].Text = tc.text
			if e := store.lock.locked(func() error {
				d, e := store.read()
				if e != nil {
					return e
				}
				d.Jobs[0].Segments[0].Text = tc.text
				return store.write(d)
			}); e != nil {
				t.Fatal(e)
			}
			if e := f.cfg.learningStore(f.owner).transaction(func(d *learningData) error {
				v := &d.Vocabulary[0]
				v.Quote = tc.text
				if tc.name == "legacy-outside-quote" {
					v.Quote = "Die Bankerin kommt heute."
				}
				v.Term = tc.term
				if tc.offset {
					start := len(utf16.Encode([]rune(tc.text[:strings.LastIndex(tc.text, tc.term)]))) + tc.delta
					end := start + len(utf16.Encode([]rune(tc.term)))
					v.FromUTF16 = &start
					v.ToUTF16 = &end
				}
				return nil
			}, true); e != nil {
				t.Fatal(e)
			}
			sources, e := f.cfg.coachSources(f.owner)
			if e != nil {
				t.Fatal(e)
			}
			var selected coachSource
			for _, s := range sources {
				if s.Family == "vocabulary" {
					selected = s
				}
			}
			if tc.want == "" {
				if selected.ID != "" {
					t.Fatalf("unsafe occurrence admitted: %q", selected.Text)
				}
				if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
					d.Turns = []coachTurn{{ID: "unsafe", State: "completed", Language: "de", SourceReveals: 1, Result: &coachResult{SourceID: "vocabulary:savedword", Quote: dictationSentences(tc.text)[0]}}}
					return nil
				}); e != nil {
					t.Fatal(e)
				}
				r := httptest.NewRequest("GET", "/v1/learning/coach?source_turn_id=unsafe", nil)
				r.Header.Set("Authorization", "Bearer "+f.token)
				w := httptest.NewRecorder()
				f.h.ServeHTTP(w, r)
				if w.Code != 409 || f.calls.Load() != 0 {
					t.Fatalf("unsafe legacy disclosure HTTP %d", w.Code)
				}
				return
			}
			if selected.Text != tc.want {
				t.Fatalf("saved occurrence context = %q; want %q", selected.Text, tc.want)
			}
			if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
				d.Turns = []coachTurn{{ID: "occurrence", State: "completed", Language: "de", Selected: &selected, SourceReveals: 1, Result: &coachResult{Target: "grammar.case", Kind: "short_rephrase", SourceID: selected.ID, Quote: tc.want}}}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			r := httptest.NewRequest("GET", "/v1/learning/coach?source_turn_id=occurrence", nil)
			r.Header.Set("Authorization", "Bearer "+f.token)
			w := httptest.NewRecorder()
			f.h.ServeHTTP(w, r)
			var got coachSource
			if e = json.Unmarshal(w.Body.Bytes(), &got); e != nil || w.Code != 200 || got.Text != tc.want {
				t.Fatalf("exact source HTTP %d: %s (%v)", w.Code, w.Body.String(), e)
			}
			if _, e = f.cfg.coachAssessmentSource(f.owner, coachTurn{Language: "de", Selected: &selected, Result: &coachResult{Target: "grammar.case", Kind: "short_rephrase", SourceID: selected.ID, Quote: tc.want}}); e != nil {
				t.Fatal(e)
			}
			if f.calls.Load() != 0 {
				t.Fatal("source lookup dispatched provider")
			}
		})
	}
}

func TestCoachBalancedLongShortSentencesHandler(t *testing.T) {
	f := newAssessmentFixture(t)
	j := seedBalancedSources(t, f)
	text := strings.Repeat("Guten Morgen. ", 400) + "Schönen Abend!"
	h, _ := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	if e := h.append(translationRecord{ID: "shortsentences", translationInput: translationInput{TargetLanguage: "de", SourceLanguage: "en"}, translationResult: translationResult{Translation: text}}); e != nil {
		t.Fatal(e)
	}
	if e := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error { d.Items[0].Text = text; return nil }); e != nil {
		t.Fatal(e)
	}
	store, _ := openPodcastStore(filepath.Join(filepath.Dir(f.cfg.historyPath), "podcasts", "jobs.json"))
	if e := store.lock.locked(func() error {
		d, e := store.read()
		if e != nil {
			return e
		}
		d.Jobs[0].Segments[0].Text = text
		return store.write(d)
	}); e != nil {
		t.Fatal(e)
	}
	if e := f.cfg.learningStore(f.owner).transaction(func(d *learningData) error {
		for i := range d.Passages {
			d.Passages[i].Quote = text
		}
		return nil
	}, true); e != nil {
		t.Fatal(e)
	}
	sources, e := f.cfg.coachSources(f.owner)
	if e != nil {
		t.Fatal(e)
	}
	counts := map[string]int{}
	late := map[string]bool{}
	for _, s := range sources {
		if s.OriginID != "translation:shortsentences" && s.Family != "dictation" && s.JobID != j.ID {
			continue
		}
		if s.Family == "vocabulary" {
			t.Fatal("vocabulary without meaningful sentence admitted")
		}
		counts[s.Family]++
		if s.Text == "" || runeCount(s.Text) > 1800 || s.Text != text[s.Start:s.End] {
			t.Fatal("invalid chunk", s)
		}
		if strings.HasSuffix(s.Text, "Schönen Abend!") {
			late[s.Family] = true
		}
		id := "short-" + s.ID
		if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
			d.Turns = append(d.Turns, coachTurn{ID: id, State: "completed", Language: "de", SourceReveals: 1, Selected: &s, Result: &coachResult{Target: "grammar.case", Kind: "short_rephrase", SourceID: s.ID, Quote: s.Text}})
			return nil
		}); e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("GET", "/v1/learning/coach?source_turn_id="+id, nil)
		r.Header.Set("Authorization", "Bearer "+f.token)
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		var got coachSource
		if e = json.Unmarshal(w.Body.Bytes(), &got); e != nil || w.Code != 200 || got.Text != s.Text {
			t.Fatalf("short sentence HTTP %d: %s", w.Code, w.Body.String())
		}
		if _, e = f.cfg.coachAssessmentSource(f.owner, coachTurn{Language: "de", Selected: &s, Result: &coachResult{Target: "grammar.case", Kind: "short_rephrase", SourceID: s.ID, Quote: s.Text}}); e != nil {
			t.Fatal(e)
		}
	}
	for _, family := range []string{"translation", "dictation", "podcast"} {
		if counts[family] < 2 || !late[family] {
			t.Errorf("short sentence chunks missing for %s: %d late=%t", family, counts[family], late[family])
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("lookup inferred")
	}
}
