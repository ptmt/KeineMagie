package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCoachBalancedPracticeDoesNotSuppressFamilies(t *testing.T) {
	sources := []coachSource{{ID: "passage-group:podcast:0:group", Text: "Ein echter Satz.", Language: "de"}, {ID: "translation:saved", Text: "Ein anderer Satz.", Language: "de"}, {ID: "dictation:saved", Text: "Noch ein Satz.", Language: "de"}}
	got := coachPracticeSources(sources)
	if len(got) != 3 {
		t.Fatalf("practice suppressed available families: got %d sources, want 3", len(got))
	}
}

func TestCoachBalancedDictationReferenceAndLongTranslation(t *testing.T) {
	f := newAssessmentFixture(t)
	if err := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
		d.Items = append(d.Items, dictationRecord{ID: "reference", Text: "Wir lernen jeden Tag gemeinsam.", Draft: "WRONG LEARNER DRAFT", Language: "de"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sources, err := f.cfg.coachSources(f.owner)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range sources {
		if s.ID == "dictation:reference" {
			found = true
			if s.Text != "Wir lernen jeden Tag gemeinsam." {
				t.Fatal("learner draft used", s)
			}
		}
	}
	if !found {
		t.Fatal("dictation reference family absent")
	}
}

func TestCoachBalancedRotationBoundedGaps(t *testing.T) {
	for _, families := range []int{1, 2, 3, 4} {
		d := coachData{}
		sources := []coachSource{}
		names := []string{"passage-group:p:0:g", "translation:t", "dictation:d", "vocabulary:v"}
		for i := 0; i < families; i++ {
			for n := 0; n < 1+i*7; n++ {
				sources = append(sources, coachSource{ID: fmt.Sprintf("%s%d", names[i], n), Language: "de", Text: "Ein echter vollständiger Satz."})
			}
		}
		last := map[string]int{}
		for i := 1; i <= 120; i++ {
			selected := coachSelectSource(&d, sources, "de")
			family := coachFamily(selected.ID)
			if prior := last[family]; prior > 0 && i-prior > families {
				t.Fatalf("family %s starved: %d..%d", family, prior, i)
			}
			last[family] = i
			d.Turns = append(d.Turns, coachTurn{ID: fmt.Sprint(i), State: "failed", Selected: &selected})
		}
		if len(last) != families {
			t.Fatal("missing family", last)
		}
	}
}

func TestCoachBalancedTranslationChangeFencesPublication(t *testing.T) {
	f := newAssessmentFixture(t)
	sources, err := f.cfg.coachSources(f.owner)
	if err != nil {
		t.Fatal(err)
	}
	var source coachSource
	for _, s := range sources {
		if s.ID == "translation:original" {
			source = s
		}
	}
	h, err := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = h.locked(func() error {
		items, e := h.read()
		if e != nil {
			return e
		}
		items[0].Translation += " Changed."
		return learningAtomicJSON(h.path, items)
	}); err != nil {
		t.Fatal(err)
	}
	published := false
	err = f.cfg.coachSourceFence(f.owner, source.ID, &source, func(coachSource) error { published = true; return nil })
	if err == nil || published {
		t.Fatal("changed translation published stale generation")
	}
}

func TestCoachBalancedDeletionBeforeRepairDoesNotSpendAgain(t *testing.T) {
	f := newAssessmentFixture(t)
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { *d = coachData{}; return nil }); e != nil {
		t.Fatal(e)
	}
	f.reply = func(*http.Request) (string, error) {
		h, e := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
		if e != nil {
			t.Fatal(e)
		}
		if e = h.locked(func() error { return learningAtomicJSON(h.path, []translationRecord{}) }); e != nil {
			t.Fatal(e)
		}
		return accountTranslationSSE(`{"invalid":"response"}`, true, "response.completed"), nil
	}
	_ = f.call(coachInput{Action: "practice", RequestID: "deleted-repair", Locale: "en"})
	if f.calls.Load() != 1 {
		t.Fatalf("deleted source caused %d paid calls, want 1", f.calls.Load())
	}
}

func TestCoachBalancedDeletedSourceCannotBeDisclosed(t *testing.T) {
	f := newAssessmentFixture(t)
	if e := f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
		d.Items = []dictationRecord{{ID: "ref", Text: "Ich warte auf den Bus.", Language: "de"}}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	sources, e := f.cfg.coachSources(f.owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range sources {
		if s.ID == "dictation:ref" {
			if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { v := &d.Turns[0]; v.Result.SourceID = s.ID; v.Selected = &s; return nil }); e != nil {
				t.Fatal(e)
			}
		}
	}
	if e = f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error { d.Items = nil; return nil }); e != nil {
		t.Fatal(e)
	}
	w := f.call(coachInput{Action: "reveal", RequestID: "deleted-disclosure", TurnID: "one", Text: "source", Locale: "en"})
	if w.Code != 409 {
		t.Fatalf("deleted source disclosed: HTTP %d", w.Code)
	}
}

func TestCoachBalancedChangedVersionDoesNotInheritWeakTarget(t *testing.T) {
	old := coachSource{ID: "dictation:one", Version: "old", Language: "de", Text: "Ein alter echter Satz."}
	current := old
	current.Version = "new"
	current.Text = "Ein neuer echter Satz."
	d := coachData{Turns: []coachTurn{{State: "completed", Selected: &old, Result: &coachResult{SourceID: old.ID, Target: "grammar.case"}, Attempt: &coachAttempt{AssessmentState: "completed", Assessment: &coachAssessment{Verdict: "incorrect"}}}}}
	got := coachSelectSource(&d, []coachSource{current}, "de")
	if len(got.PreferredTargets) != 0 {
		t.Fatal("changed source inherited unsupported target", got.PreferredTargets)
	}
}

func seedBalancedSources(t *testing.T, f *assessmentFixture) podcastJob {
	t.Helper()
	store, e := openPodcastStore(filepath.Join(filepath.Dir(f.cfg.historyPath), "podcasts", "jobs.json"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = store.create(f.owner, "https://example.com/synthetic-balanced.mp3", "de", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j, e := store.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j.State = "completed"
	j.TargetLanguage = "en"
	j.Segments = []podcastSegment{{Text: "Ich muss das Paket abholen.", Start: 0, End: 4}}
	if e = store.update(j); e != nil {
		t.Fatal(e)
	}
	starGroup(t, f.h, f.token, j.ID, 0, true)
	if e = f.cfg.learningStore(f.owner).transaction(func(d *learningData) error {
		d.Vocabulary = append(d.Vocabulary, learningVocabulary{ID: "savedword", JobID: j.ID, SegmentID: 0, Language: "de", Quote: j.Segments[0].Text, Term: "Paket", SourceVersion: j.SourceVersion})
		return nil
	}, true); e != nil {
		t.Fatal(e)
	}
	if e = f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
		d.Items = []dictationRecord{{ID: "reference", Text: "Wir lernen jeden Tag gemeinsam.", Draft: "WRONG LEARNER DRAFT", Language: "de"}}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	return j
}

func TestCoachBalancedRealSourcesChunkOffsetsOwnershipAndDirection(t *testing.T) {
	f := newAssessmentFixture(t)
	j := seedBalancedSources(t, f)
	h, _ := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	long := strings.Repeat("Über den Fluss gehen wir gemeinsam.\n", 180) + "Zum Schluss fahren wir zurück."
	if e := h.append(translationRecord{ID: "long", translationInput: translationInput{Text: "Synthetic original.", SourceLanguage: "en", TargetLanguage: "de"}, translationResult: translationResult{Translation: long}}); e != nil {
		t.Fatal(e)
	}
	sources, e := f.cfg.coachSources(f.owner)
	if e != nil {
		t.Fatal(e)
	}
	families := map[string]bool{}
	chunks := 0
	for _, s := range sources {
		families[s.Family] = true
		if s.OriginID == "translation:long" {
			chunks++
			if long[s.Start:s.End] != s.Text || runeCount(s.Text) > 1800 || s.AnswerLanguage != "en" || !strings.HasSuffix(s.Text, ".") {
				t.Fatal("bad full sentence chunk", s)
			}
			turn := coachTurn{Language: "de", Selected: &s, Result: &coachResult{Kind: "short_rephrase", Prompt: "Rephrase.", Target: "grammar.case", SourceID: s.ID, Quote: s.Text}}
			if _, e = f.cfg.coachAssessmentSource(f.owner, turn); e != nil {
				t.Fatal("long chunk failed exact lookup", e)
			}
			if _, e = f.cfg.coachAssessmentSource("other-owner", turn); e == nil {
				t.Fatal("foreign owner resolved source")
			}
		}
		if s.Family == "vocabulary" && (s.JobID != j.ID || s.Text != j.Segments[0].Text) {
			t.Fatal("vocabulary lost real context", s)
		}
		if strings.Contains(s.Text, "WRONG") {
			t.Fatal("draft leaked")
		}
	}
	if len(families) != 4 || chunks < 2 {
		t.Fatal("missing families or chunks", families, chunks)
	}
	// A vocabulary record is not a license to invent a sentence.
	if e = f.cfg.learningStore(f.owner).transaction(func(d *learningData) error { d.Vocabulary[0].Term = "nonexistent"; return nil }, true); e != nil {
		t.Fatal(e)
	}
	sources, e = f.cfg.coachSources(f.owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range sources {
		if s.Family == "vocabulary" {
			t.Fatal("fabricated vocabulary context")
		}
	}
}

func TestCoachBalancedEvidenceAndWithinFamilyStarvation(t *testing.T) {
	at := time.Now().UTC()
	s := coachSource{ID: "dictation:a", Version: "same", Text: "Ein echter vollständiger Satz.", Language: "de"}
	for _, mode := range []string{"completed", "assisted", "turn-assisted", "pending", "failed", "recheck", "excluded", "reviewed", "reset", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			a := &coachAttempt{At: at, AssessmentState: "completed", Assessment: &coachAssessment{Verdict: "incorrect"}}
			turn := coachTurn{State: "completed", Selected: &s, Result: &coachResult{SourceID: s.ID, Target: "grammar.case"}, Attempt: a}
			d := coachData{}
			switch mode {
			case "assisted":
				a.Assisted = true
			case "turn-assisted":
				turn.Assisted = true
			case "pending", "failed":
				a.AssessmentState = mode
			case "recheck":
				turn.PriorAttempts = []coachAttempt{{}}
			case "excluded":
				a.Excluded = true
			case "reviewed":
				a.ReviewedAt = &at
			case "reset":
				d.ResetAt = &at
			case "canceled":
				turn.State = "canceled"
			}
			d.Turns = []coachTurn{turn}
			got := coachSelectSource(&d, []coachSource{s}, "de")
			if (len(got.PreferredTargets) > 0) != (mode == "completed") {
				t.Fatal("nonconservative evidence", mode, got.PreferredTargets)
			}
		})
	}
	d := coachData{}
	sources := []coachSource{s}
	for i := 0; i < 8; i++ {
		v := s
		v.ID = fmt.Sprintf("dictation:z%d", i)
		v.Text = fmt.Sprintf("Ein echter Satz Nummer %d.", i)
		sources = append(sources, v)
	}
	last := map[string]int{}
	for i := 1; i <= 200; i++ {
		got := coachSelectSource(&d, sources, "de")
		if prior := last[got.ID]; prior > 0 && i-prior > 30 {
			t.Fatal("within-family starvation", got.ID, prior, i)
		}
		last[got.ID] = i
		a := &coachAttempt{At: at, AssessmentState: "completed", Assessment: &coachAssessment{Verdict: "incorrect"}}
		d.Turns = append(d.Turns, coachTurn{State: "completed", Selected: &got, Result: &coachResult{SourceID: got.ID, Target: "grammar.case"}, Attempt: a})
	}
	if len(last) != len(sources) {
		t.Fatal("unseen source starved")
	}
	if got := coachSelectSource(&d, sources, "ru"); got.ID != "" {
		t.Fatal("language filtering borrowed source")
	}
}

func balancedGenerationReply(s coachSource, sequence ...int32) string {
	ordinal := int32(0)
	if len(sequence) > 0 {
		ordinal = sequence[0]
	}
	b, _ := json.Marshal(coachResult{Message: "Formuliere die Aussage anders.", Kind: "short_rephrase", Prompt: fmt.Sprintf("Übung %d: Formuliere die Aussage anders.", ordinal), Target: "grammar.case", SourceID: s.ID, Quote: dictationSentences(s.Text)[0], Answers: []string{"Synthetische Alternative."}, IncorrectAnswers: []string{}, Explanation: "Synthetic source-grounded exercise."})
	return accountTranslationSSE(string(b), true, "response.completed")
}
func balancedInputSource(t *testing.T, r *http.Request) coachSource {
	t.Helper()
	var payload struct {
		Input []struct {
			Content string `json:"content"`
		} `json:"input"`
	}
	if e := json.NewDecoder(r.Body).Decode(&payload); e != nil {
		t.Fatal(e)
	}
	var content struct {
		Sources []coachSource `json:"sources"`
	}
	if e := json.Unmarshal([]byte(payload.Input[0].Content), &content); e != nil {
		t.Fatal(e)
	}
	if len(content.Sources) != 1 {
		t.Fatalf("practice sent %d sources", len(content.Sources))
	}
	return content.Sources[0]
}
func TestCoachBalancedHandlerDurableFairnessReplayConcurrencyRestart(t *testing.T) {
	for _, familyCount := range []int{3, 4} {
		t.Run(fmt.Sprint(familyCount), func(t *testing.T) {
			f := newAssessmentFixture(t)
			seedBalancedSources(t, f)
			if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { *d = coachData{}; return nil }); e != nil {
				t.Fatal(e)
			}
			if familyCount == 3 {
				if e := f.cfg.learningStore(f.owner).transaction(func(d *learningData) error { d.Vocabulary = []learningVocabulary{}; return nil }, true); e != nil {
					t.Fatal(e)
				}
			}
			history, _ := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
			for i := 0; i < 17; i++ {
				if e := history.append(translationRecord{ID: fmt.Sprintf("extra%d", i), translationInput: translationInput{TargetLanguage: "de"}, translationResult: translationResult{Translation: fmt.Sprintf("Ein weiterer echter Satz Nummer %d.", i)}}); e != nil {
					t.Fatal(e)
				}
			}
			if _, err := f.cfg.coachSources(f.owner); err != nil {
				t.Fatal("source enumeration", err)
			}
			started, release := make(chan struct{}), make(chan struct{})
			original := f.cfg.provider.client.Transport
			var preflights atomic.Int32
			f.cfg.provider.client = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				if strings.Contains(r.URL.Path, "models") && preflights.Add(1) == 1 {
					d := f.read(t)
					if len(d.Turns) != 1 || d.Turns[0].Selected == nil || d.Turns[0].SelectionPolicy != coachSelectionPolicy || len(d.Receipts) != 1 {
						t.Error("selection/receipt not atomic before preflight")
					}
					close(started)
					<-release
				}
				return original.RoundTrip(r)
			})}
			f.reply = func(r *http.Request) (string, error) {
				return balancedGenerationReply(balancedInputSource(t, r), f.calls.Load()), nil
			}
			in := coachInput{Action: "practice", RequestID: "reserve-0", Locale: "en", Language: "de"}
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- f.call(in) }()
			select {
			case <-started:
			case w := <-done:
				t.Fatalf("preflight not reached: %d %s", w.Code, w.Body.String())
			case <-time.After(5 * time.Second):
				t.Fatal("preflight stalled")
			}
			if w := f.call(in); w.Code != 200 || f.calls.Load() != 0 {
				t.Error("concurrent replay dispatched", w.Code)
			}
			close(release)
			if w := <-done; w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			last := map[string]int{}
			for i := 0; i < familyCount*5; i++ {
				if i > 0 {
					in = coachInput{Action: "more", RequestID: fmt.Sprintf("reserve-%d", i), Locale: "en", Language: "de"}
					if w := f.call(in); w.Code != 200 {
						t.Fatal(w.Code, w.Body.String())
					}
				}
				d := f.read(t)
				turn := d.Turns[len(d.Turns)-1]
				if turn.State != "completed" || turn.Selected == nil {
					t.Fatal("generation failed", turn.State)
				}
				family := turn.Selected.Family
				if previous, ok := last[family]; ok && i-previous != familyCount {
					t.Fatal("unequal family gap", family, previous, i)
				}
				last[family] = i
				// Reopen every request from disk as a new handler, retaining synthetic transport.
				cfg := &serverConfig{authPath: f.cfg.authPath, historyPath: f.cfg.historyPath, httpClient: f.cfg.httpClient}
				h, e := newHandler(cfg)
				if e != nil {
					t.Fatal(e)
				}
				f.cfg = cfg
				f.h = h
				calls := f.calls.Load()
				if w := f.call(in); w.Code != 200 || f.calls.Load() != calls {
					t.Fatal("restart replay generated")
				}
				if w := f.call(coachInput{Action: "skip", RequestID: fmt.Sprintf("skip-%d", i), TurnID: turn.ID, Locale: "en"}); w.Code != 200 {
					t.Fatal(w.Code, w.Body.String())
				}
			}
			if len(last) != familyCount || f.calls.Load() != int32(familyCount*5) {
				t.Fatal("family absent or duplicate inference", last, f.calls.Load())
			}
		})
	}
}

func mutateBalancedSource(t *testing.T, f *assessmentFixture, s coachSource, remove bool) {
	t.Helper()
	var err error
	switch s.Family {
	case "translation":
		h, _ := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
		err = h.locked(func() error {
			items, e := h.read()
			if e != nil {
				return e
			}
			next := []translationRecord{}
			for _, v := range items {
				if "translation:"+v.ID == s.OriginID {
					if remove {
						continue
					}
					v.Translation += " Ein geänderter Quellsatz."
				}
				next = append(next, v)
			}
			return learningAtomicJSON(h.path, next)
		})
	case "dictation":
		err = f.cfg.dictationTransaction(f.owner, true, func(d *dictationData) error {
			if remove {
				d.Items = nil
			} else {
				d.Items[0].Text += " Ein geänderter Quellsatz."
			}
			return nil
		})
	case "vocabulary":
		err = f.cfg.learningStore(f.owner).transaction(func(d *learningData) error {
			if remove {
				d.Vocabulary = []learningVocabulary{}
			} else {
				d.Vocabulary[0].Term = "abholen"
			}
			return nil
		}, true)
	case "podcast":
		store, _ := openPodcastStore(filepath.Join(filepath.Dir(f.cfg.historyPath), "podcasts", "jobs.json"))
		err = store.lock.locked(func() error {
			d, e := store.read()
			if e != nil {
				return e
			}
			if remove {
				d.Jobs = []podcastStoredJob{}
			} else {
				d.Jobs[0].Segments[0].Text += " Ein geänderter Quellsatz."
			}
			return store.write(d)
		})
	}
	if err != nil {
		t.Fatal(err)
	}
}
func TestCoachBalancedMutationDuringGenerationAndAssessment(t *testing.T) {
	for _, family := range []string{"translation", "dictation", "podcast", "vocabulary"} {
		for _, remove := range []bool{false, true} {
			for _, assessment := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/remove=%t/assessment=%t", family, remove, assessment), func(t *testing.T) {
					f := newAssessmentFixture(t)
					seedBalancedSources(t, f)
					sources, e := f.cfg.coachSources(f.owner)
					if e != nil {
						t.Fatal(e)
					}
					var selected coachSource
					for _, s := range sources {
						if s.Family == family {
							selected = s
						}
					}
					if selected.ID == "" {
						t.Fatal("fixture family missing")
					}
					if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
						*d = coachData{}
						if assessment {
							d.Turns = []coachTurn{{ID: "one", State: "completed", Language: selected.Language, Selected: &selected, Result: &coachResult{Kind: "short_rephrase", Prompt: "Rephrase the statement.", Target: "grammar.case", SourceID: selected.ID, Quote: selected.Text}}}
						} else {
							for _, s := range sources {
								if s.Family != family {
									d.Turns = append(d.Turns, coachTurn{ID: "old-" + s.ID, State: "failed", Selected: &s, SelectionPolicy: coachSelectionPolicy})
								}
							}
						}
						return nil
					}); e != nil {
						t.Fatal(e)
					}
					f.reply = func(r *http.Request) (string, error) {
						if !assessment {
							got := balancedInputSource(t, r)
							if got.ID != selected.ID {
								t.Error("wrong family reserved", got.ID, selected.ID)
							}
						}
						mutateBalancedSource(t, f, selected, remove)
						if assessment {
							return accountTranslationSSE(`{"verdict":"correct","corrected_answer":"Synthetic answer.","explanation":"Synthetic assessment.","uncertainty_reason":""}`, true, "response.completed"), nil
						}
						return balancedGenerationReply(selected), nil
					}
					input := coachInput{Action: "practice", RequestID: "new", Locale: "en"}
					if assessment {
						input = answerInput()
					}
					w := f.call(input)
					if !assessment && w.Code != 409 {
						t.Fatal("stale generation published", w.Code, w.Body.String())
					}
					d := f.read(t)
					turn := d.Turns[len(d.Turns)-1]
					if assessment {
						if turn.Attempt == nil || turn.Attempt.Assessment != nil || turn.Attempt.AssessmentState != "failed" {
							t.Fatal("stale assessment published")
						}
					} else if turn.Result != nil || turn.State != "failed" {
						t.Fatal("stale generation retained")
					}
					if f.calls.Load() != 1 {
						t.Fatal("extra paid call after mutation", f.calls.Load())
					}
					if w = f.call(input); w.Code != 200 || f.calls.Load() != 1 {
						t.Fatal("stale replay regenerated", w.Code)
					}
					if _, e = f.cfg.coachDisclosureSource(f.owner, coachTurn{Language: selected.Language, Selected: &selected, Result: &coachResult{SourceID: selected.ID, Quote: selected.Text}}); e == nil {
						t.Fatal("stale source disclosed")
					}
				})
			}
		}
	}
}

func TestCoachBalancedExactSourceHTTPAndOwnerFence(t *testing.T) {
	f := newAssessmentFixture(t)
	seedBalancedSources(t, f)
	sources, e := f.cfg.coachSources(f.owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range sources {
		id := "one-" + s.Family
		if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
			d.Turns = append(d.Turns, coachTurn{ID: id, State: "completed", Selected: &s, Language: s.Language, Result: &coachResult{SourceID: s.ID, Quote: s.Text, Kind: "short_rephrase", Target: "grammar.case", Prompt: "Rephrase."}})
			return nil
		}); e != nil {
			t.Fatal(e)
		}
		get := func(token string) *httptest.ResponseRecorder {
			r := httptest.NewRequest("GET", "/v1/learning/coach?source_turn_id="+id, nil)
			r.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			f.h.ServeHTTP(w, r)
			return w
		}
		if w := get(f.token); w.Code != 409 {
			t.Fatal("undisclosed reference leaked", w.Code)
		}
		if w := f.call(coachInput{Action: "reveal", RequestID: "reveal-" + id, TurnID: id, Text: "source", Locale: "en"}); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		w := get(f.token)
		var got coachSource
		if e = json.Unmarshal(w.Body.Bytes(), &got); e != nil || w.Code != 200 || got.Text != s.Text || got.Version != s.Version {
			t.Fatal("exact retrieval mismatch", w.Code, e)
		}
		token, _, e := f.cfg.auth.store.create("foreign-"+s.Family, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		if w = get(token); w.Code != 409 || strings.Contains(w.Body.String(), s.Text) {
			t.Fatal("foreign reference leaked")
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("reference read inferred")
	}
}

func TestCoachBalancedDailyReceiptReservesSourceBeforeQuotaPreflight(t *testing.T) {
	t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "1")
	f := dailyFixture(t)
	release, e := f.cfg.provider.beginTranslation(f.owner, f.cfg.auth.now())
	if e != nil {
		t.Fatal(e)
	}
	release()
	if w := dailyCall(f, "quota-entry", "Europe/Berlin"); w.Code != 429 {
		t.Fatal(w.Code)
	}
	d := f.read(t)
	if len(d.Turns) != 1 || len(d.Receipts) != 1 || d.Turns[0].Selected == nil || d.Turns[0].SelectionPolicy != coachSelectionPolicy {
		t.Fatal("daily receipt did not atomically reserve source before preflight")
	}
	if f.calls.Load() != 0 {
		t.Fatal("quota preflight inferred")
	}
}

func TestCoachBalancedRestartRetainsUnknownReservation(t *testing.T) {
	for _, state := range []string{"pending", "failed", "canceled"} {
		t.Run(state, func(t *testing.T) {
			f := newAssessmentFixture(t)
			sources, e := f.cfg.coachSources(f.owner)
			if e != nil {
				t.Fatal(e)
			}
			selected := sources[0]
			in := coachInput{Action: "practice", RequestID: "unknown-paid-attempt", Locale: "en"}
			if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
				*d = coachData{Turns: []coachTurn{{ID: in.RequestID, State: state, Selected: &selected, SelectionPolicy: coachSelectionPolicy}}}
				coachRecord(d, in)
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			cfg := &serverConfig{authPath: f.cfg.authPath, historyPath: f.cfg.historyPath, httpClient: f.cfg.httpClient}
			h, e := newHandler(cfg)
			if e != nil {
				t.Fatal(e)
			}
			f.cfg = cfg
			f.h = h
			for i := 0; i < 2; i++ {
				if w := f.call(in); w.Code != 200 || f.calls.Load() != 0 {
					t.Fatal("unknown attempt retried", w.Code)
				}
			}
			d := f.read(t)
			if len(d.Turns) != 1 || d.Turns[0].Selected.ID != selected.ID || d.Turns[0].Selected.Version != selected.Version || d.Turns[0].State != state {
				t.Fatal("replay advanced selection")
			}
		})
	}
}

func TestCoachBalancedWeakChunkCannotStarveSibling(t *testing.T) {
	sources := []coachSource{{ID: "dictation:long:chunk:0:0123456789abcdef", Version: "same", Text: "Ein erster vollständiger Satz.", Language: "de"}, {ID: "dictation:long:chunk:100:0123456789abcdef", Version: "same", Text: "Ein zweiter vollständiger Satz.", Language: "de"}}
	first := sources[0]
	d := coachData{Turns: []coachTurn{{State: "completed", Selected: &first, Result: &coachResult{SourceID: first.ID, Target: "grammar.case"}, Attempt: &coachAttempt{AssessmentState: "completed", Assessment: &coachAssessment{Verdict: "incorrect"}}}}}
	seen := map[string]bool{}
	for i := 0; i < 24; i++ {
		got := coachSelectSource(&d, sources, "de")
		seen[got.ID] = true
		d.Turns = append(d.Turns, coachTurn{State: "failed", Selected: &got})
	}
	if len(seen) != 2 {
		t.Fatal("weak chunk starved sibling sentence chunk", seen)
	}
}

func TestCoachBalancedOverdueChunksCannotStarveUnseenChunkOrRecord(t *testing.T) {
	sources := []coachSource{}
	d := coachData{}
	for i := 0; i < 24; i++ {
		s := coachSource{ID: fmt.Sprintf("dictation:long:chunk:%d:0123456789abcdef", i), Version: "same", Text: fmt.Sprintf("Ein echter Satz Nummer %d.", i), Language: "de"}
		sources = append(sources, s)
		if i < 23 {
			d.Turns = append(d.Turns, coachTurn{State: "failed", Selected: &s})
		}
	}
	other := coachSource{ID: "dictation:new", Version: "same", Text: "Ein neuer vollständiger Satz.", Language: "de"}
	sources = append(sources, other)
	seen := map[string]bool{}
	for i := 0; i < 80; i++ {
		got := coachSelectSource(&d, sources, "de")
		seen[got.ID] = true
		d.Turns = append(d.Turns, coachTurn{State: "failed", Selected: &got})
	}
	if !seen[sources[23].ID] || !seen[other.ID] {
		t.Fatal("overdue chunks starved unseen source", seen[sources[23].ID], seen[other.ID])
	}
}

func TestCoachBalancedSentenceDoesNotMistakeAbbreviationForCompletion(t *testing.T) {
	if coachMeaningfulSentence("Dr. Müller wartet noch") {
		t.Fatal("unfinished abbreviation fragment treated as complete sentence")
	}
	if !coachMeaningfulSentence("Er sagte: „Wir warten hier.“") {
		t.Fatal("quoted full sentence rejected")
	}
}

func TestCoachBalancedPublicationRespectsOwnerBeforeReferenceLocks(t *testing.T) {
	for _, family := range []string{"translation", "dictation"} {
		t.Run(family, func(t *testing.T) {
			f := newAssessmentFixture(t)
			seedBalancedSources(t, f)
			sources, e := f.cfg.coachSources(f.owner)
			if e != nil {
				t.Fatal(e)
			}
			var selected coachSource
			for _, s := range sources {
				if s.Family == family {
					selected = s
				}
			}
			held, release := make(chan struct{}), make(chan struct{})
			writerDone := make(chan error, 1)
			go func() {
				writerDone <- f.cfg.auth.store.lock.locked(func() error {
					close(held)
					<-release
					if family == "dictation" {
						return f.cfg.dictationTransaction(f.owner, false, func(*dictationData) error { return nil })
					}
					h := &historyStore{path: filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json")}
					return h.locked(func() error { return nil })
				})
			}()
			<-held
			published := make(chan error, 1)
			started := make(chan struct{})
			request := httptest.NewRequest("POST", "/v1/learning/coach", nil)
			request.Header.Set("Authorization", "Bearer "+f.token)
			go func() {
				close(started)
				published <- f.cfg.coachWriteSource(request, f.owner, selected.ID, []coachSource{selected}, func(*coachData) error { return nil })
			}()
			<-started
			// Deliberately overlap a queued publication with an existing authorized writer.
			time.Sleep(20 * time.Millisecond)
			close(release)
			for _, done := range []chan error{writerDone, published} {
				select {
				case e := <-done:
					if e != nil {
						t.Fatal(e)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("source publication inverted existing auth -> reference lock order")
				}
			}
		})
	}
}

func TestCoachBalancedFuturePassageSchemaFailsClosed(t *testing.T) {
	f := newAssessmentFixture(t)
	seedBalancedSources(t, f)
	sources, e := f.cfg.coachSources(f.owner)
	if e != nil {
		t.Fatal(e)
	}
	var selected coachSource
	for _, s := range sources {
		if s.Family == "podcast" {
			selected = s
		}
	}
	if e = f.cfg.learningStore(f.owner).transaction(func(d *learningData) error { d.PassageGroupVersion = 2; return nil }, true); e != nil {
		t.Fatal(e)
	}
	if _, e = f.cfg.coachSources(f.owner); e == nil {
		t.Fatal("future passage schema interpreted during selection")
	}
	published := false
	if e = f.cfg.coachSourceFence(f.owner, selected.ID, &selected, func(coachSource) error { published = true; return nil }); e == nil || published {
		t.Fatal("future passage schema published")
	}
}
