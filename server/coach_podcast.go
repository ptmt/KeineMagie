package main

import (
	"path/filepath"
	"strconv"
	"strings"
)

func coachPracticeSources(sources []coachSource) []coachSource { return sources }

func (cfg *serverConfig) coachSourceFence(owner, id string, expected *coachSource, fn func(coachSource) error) error {
	return cfg.coachOriginalFence(owner, id, expected, func(s coachSource) error {
		if s.Focus != nil && s.Focus.Kind == "coach" {
			if err := cfg.coachStore(owner).transaction(false, func(d *coachData) error { return validateCoachEvidence(d, s) }); err != nil {
				return err
			}
		}
		return fn(s)
	})
}
func (cfg *serverConfig) coachOriginalFence(owner, id string, expected *coachSource, fn func(coachSource) error) error {
	origin := coachOrigin(id)
	var focus *coachFocus
	if expected != nil {
		focus = expected.Focus
	}
	match := func(items []coachSource) error {
		for _, item := range items {
			if item.ID == id && item.Version == expected.Version && item.Language == expected.Language && item.Text == expected.Text && item.AnswerLanguage == expected.AnswerLanguage && *item.Focus == *focus {
				return fn(item)
			}
		}
		return errCoachConflict
	}
	validateChunks := func(chunks []coachSource) error {
		for _, s := range chunks {
			if s.ID != id {
				continue
			}
			if expected != nil && (s.Text != expected.Text || s.Language != expected.Language || (expected.AnswerLanguage != "" && s.AnswerLanguage != expected.AnswerLanguage) || (expected.Version != "" && s.Version != expected.Version)) {
				return errCoachConflict
			}
			if expected != nil {
				if focus != nil {
					if focus.Kind != "coach" {
						return errCoachConflict
					}
					s.Focus = focus
					s.Family = "vocabulary"
				}
				s.JobID = expected.JobID
				s.SegmentID = expected.SegmentID
			}
			return fn(s)
		}
		return errCoachConflict
	}
	validate := func(text, lang, answer, revision string) error {
		return validateChunks(coachSourceChunks(origin, text, lang, answer, revision))
	}
	switch coachFamily(id) {
	case "translation":
		h := &historyStore{path: filepath.Join(filepath.Dir(cfg.historyPath), "users", sessionHash(owner)+".json")}
		return h.locked(func() error {
			items, e := h.read()
			if e != nil {
				return e
			}
			for _, v := range items {
				if "translation:"+v.ID == origin {
					if focus != nil {
						if focus.Field != "translation" && focus.Field != "source" {
							return errCoachConflict
						}
						chunks := coachTranslationChunks(v, focus.Field)
						if focus.Kind == "coach" {
							return validateChunks(chunks)
						}
						for _, s := range chunks {
							if s.ID == id {
								// Lookup priority and candidate limits apply only at selection.
								if focus.Kind == "translation" {
									v.Followups = nil
								}
								return match(translationFocuses(v, s, focus.Field))
							}
						}
						return errCoachConflict
					}
					return validateChunks(coachTranslationChunks(v, "translation"))
				}
			}
			return errCoachConflict
		})
	case "dictation":
		return cfg.dictationTransaction(owner, false, func(d *dictationData) error {
			for _, v := range d.Items {
				if "dictation:"+v.ID == origin && !d.Deleted[v.ID] {
					if focus != nil && focus.Kind != "coach" {
						for _, s := range coachSourceChunks(origin, v.Text, v.Language, "", v.TextID) {
							if s.ID == id {
								return match(dictationFocuses(v, s))
							}
						}
						return errCoachConflict
					}
					return validate(v.Text, v.Language, "", v.TextID)
				}
			}
			return errCoachConflict
		})
	case "podcast", "vocabulary":
		store := &podcastStore{lock: &historyStore{path: filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json")}}
		return store.lock.locked(func() error {
			pd, e := store.read()
			if e != nil {
				return e
			}
			return cfg.learningStore(owner).transaction(func(d *learningData) error {
				if d.PassageGroupVersion > 1 {
					return errCoachConflict
				}
				job := func(jobID string) podcastJob {
					for _, j := range pd.Jobs {
						if j.Owner == owner && j.ID == jobID {
							return storedPodcast(j)
						}
					}
					return podcastJob{}
				}
				if coachFamily(id) == "vocabulary" {
					for _, v := range d.Vocabulary {
						if "vocabulary:"+v.ID != origin {
							continue
						}
						j := job(v.JobID)
						if j.ID == "" || canonicalSourcePending(j) || v.SegmentID < 0 || v.SegmentID >= len(j.Segments) || v.Language != j.SourceLanguage || v.SourceVersion != j.SourceVersion {
							return errCoachConflict
						}
						if sentence := coachVocabularySentence(v, j); sentence != "" {
							return validate(sentence, v.Language, j.TargetLanguage, coachVocabularyRevision(v, j))
						}
					}
					return errCoachConflict
				}
				parts := strings.Split(origin, ":")
				if len(parts) != 4 && len(parts) != 3 {
					return errCoachConflict
				}
				j := job(parts[1])
				if j.ID == "" || canonicalSourcePending(j) {
					return errCoachConflict
				}
				if len(parts) == 3 { // Legacy exact saved segment.
					index, e := strconv.Atoi(parts[2])
					if e != nil || index < 0 || index >= len(j.Segments) || strconv.Itoa(index) != parts[2] {
						return errCoachConflict
					}
					for _, m := range d.Passages {
						if m.JobID == j.ID && m.SegmentID == index && m.Quote == j.Segments[index].Text {
							return validate(m.Quote, j.SourceLanguage, j.TargetLanguage, j.SourceVersion)
						}
					}
					return errCoachConflict
				}
				for _, g := range passageGroupsFor(owner, j, d.Passages) {
					if g.ID != parts[3] || strconv.Itoa(g.SegmentIDs[0]) != parts[2] {
						continue
					}
					text := []string{}
					for _, index := range g.SegmentIDs {
						text = append(text, j.Segments[index].Text)
					}
					return validate(strings.Join(text, " "), j.SourceLanguage, j.TargetLanguage, j.SourceVersion)
				}
				return errCoachConflict
			}, false)
		})
	}
	return errCoachConflict
}
