package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// Source stores themselves have existing size/count limits. Only one selected
// bounded chunk is sent for practice; discussion retains a bounded shortlist.
func (cfg *serverConfig) coachSources(owner string) ([]coachSource, error) {
	out := []coachSource{}
	add := func(id, text, lang, answer, revision string) {
		out = append(out, coachSourceChunks(id, text, lang, answer, revision)...)
	}
	h, e := openHistory(filepath.Join(filepath.Dir(cfg.historyPath), "users", sessionHash(owner)+".json"))
	if e != nil {
		return nil, e
	}
	items, e := h.list()
	if e != nil {
		return nil, e
	}
	for _, v := range items {
		add("translation:"+v.ID, v.Translation, v.TargetLanguage, v.SourceLanguage, learningDigest([]string{v.Text}))
	}
	if e = cfg.dictationTransaction(owner, false, func(d *dictationData) error {
		for _, v := range d.Items {
			if !d.Deleted[v.ID] {
				add("dictation:"+v.ID, v.Text, v.Language, "", v.TextID)
			}
		}
		return nil
	}); e != nil {
		return nil, e
	}

	store := &podcastStore{lock: &historyStore{path: filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json")}}
	e = store.lock.locked(func() error {
		pd, err := store.read()
		if err != nil {
			return err
		}
		return cfg.learningStore(owner).transaction(func(d *learningData) error {
			if d.PassageGroupVersion > 1 {
				return errCoachConflict
			}
			jobs := map[string]podcastJob{}
			for _, stored := range pd.Jobs {
				if stored.Owner != owner {
					continue
				}
				j := storedPodcast(stored)
				if canonicalSourcePending(j) {
					continue
				}
				jobs[j.ID] = j
				for _, g := range passageGroupsFor(owner, j, d.Passages) {
					texts := []string{}
					for _, index := range g.SegmentIDs {
						texts = append(texts, j.Segments[index].Text)
					}
					add(fmt.Sprintf("passage-group:%s:%d:%s", j.ID, g.SegmentIDs[0], g.ID), strings.Join(texts, " "), j.SourceLanguage, j.TargetLanguage, j.SourceVersion)
				}
			}
			for _, v := range d.Vocabulary {
				j, ok := jobs[v.JobID]
				if !ok || v.SegmentID < 0 || v.SegmentID >= len(j.Segments) || v.Language != j.SourceLanguage || v.SourceVersion != j.SourceVersion {
					continue
				}
				text := j.Segments[v.SegmentID].Text
				if v.Term == "" || !strings.Contains(v.Quote, v.Term) || !strings.Contains(text, v.Quote) {
					continue
				}
				// A saved term/translation/notes never supplies invented context.
				for _, sentence := range dictationSentences(text) {
					if coachMeaningfulSentence(sentence) && strings.Contains(sentence, v.Term) {
						before := len(out)
						add("vocabulary:"+v.ID, sentence, v.Language, j.TargetLanguage, coachVocabularyRevision(v, j))
						for i := before; i < len(out); i++ {
							out[i].JobID = j.ID
							out[i].SegmentID = v.SegmentID
						}
						break
					}
				}
			}
			return nil
		}, false)
	})
	if e != nil {
		return nil, e
	}

	return out, nil
}

func coachFamily(id string) string {
	switch {
	case strings.HasPrefix(id, "passage"):
		return "podcast"
	case strings.HasPrefix(id, "translation:"):
		return "translation"
	case strings.HasPrefix(id, "dictation:"):
		return "dictation"
	case strings.HasPrefix(id, "vocabulary:"):
		return "vocabulary"
	}
	return ""
}
func coachMeaningfulSentence(text string) bool {
	text = strings.TrimSpace(text)
	ending := strings.TrimRight(text, "\"”’“»«)]} \t\n\r")
	return len(strings.Fields(text)) >= 3 && (strings.HasSuffix(ending, ".") || strings.HasSuffix(ending, "!") || strings.HasSuffix(ending, "?"))
}
func coachSourceChunks(id, text, lang, answer, revision string) []coachSource {
	if strings.TrimSpace(text) == "" || lang == "" || lang == "auto" {
		return nil
	}
	if answer == "auto" || answer == lang {
		answer = ""
	}
	version := learningDigest([]string{id, text, lang, answer, revision})
	makeSource := func(start, end int, chunk bool) coachSource {
		key := id
		if chunk {
			key = fmt.Sprintf("%s:chunk:%d:%s", id, start, version[:16])
		}
		jobID := ""
		segmentID := 0
		if coachFamily(id) == "podcast" {
			parts := strings.Split(id, ":")
			if len(parts) >= 3 {
				jobID = parts[1]
				segmentID, _ = strconv.Atoi(parts[2])
			}
		}
		return coachSource{JobID: jobID, SegmentID: segmentID, ID: key, OriginID: id, Family: coachFamily(id), Version: version, Text: text[start:end], Language: lang, AnswerLanguage: answer, Start: start, End: end}
	}
	if runeCount(text) <= 1800 {
		return []coachSource{makeSource(0, len(text), false)}
	}
	out := []coachSource{}
	cursor := 0
	start, end := -1, 0
	flush := func() {
		if start >= 0 {
			out = append(out, makeSource(start, end, true))
			start = -1
		}
	}
	for _, sentence := range dictationSentences(text) {
		offset := strings.Index(text[cursor:], sentence)
		if offset < 0 {
			break
		}
		from := cursor + offset
		to := from + len(sentence)
		cursor = to
		if !coachMeaningfulSentence(sentence) || runeCount(sentence) > 1800 {
			flush()
			continue
		}
		if start >= 0 && runeCount(text[start:to]) > 1800 {
			flush()
		}
		if start < 0 {
			start = from
		}
		end = to
	}
	flush()
	return out
}

// Exact byte offsets refer to original stored UTF-8; no whitespace normalization.
func coachOrigin(id string) string {
	if i := strings.Index(id, ":chunk:"); i >= 0 {
		return id[:i]
	}
	return id
}
func coachValidLanguage(lang string) bool {
	if len(lang) < 2 || len(lang) > 20 {
		return false
	}
	for _, r := range lang {
		if !unicode.IsLetter(r) && r != '-' {
			return false
		}
	}
	return true
}

func coachVocabularyRevision(v learningVocabulary, j podcastJob) string {
	return learningDigest([]any{v.JobID, v.SegmentID, v.SourceVersion, v.Quote, v.Term, v.FromUTF16, v.ToUTF16, j.Segments[v.SegmentID].Text})
}
