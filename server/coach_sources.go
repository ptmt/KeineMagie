package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Source stores themselves have existing size/count limits. Only one selected
// bounded chunk is sent for practice; discussion retains a bounded shortlist.
func (cfg *serverConfig) coachSources(owner string) ([]coachSource, error) {
	return cfg.coachSourcePool(owner, false, "")
}
func (cfg *serverConfig) coachSourcePool(owner string, practice bool, language string) ([]coachSource, error) {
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
		base := coachTranslationChunks(v, "translation")
		out = append(out, base...)
		if practice {
			for _, s := range base {
				out = append(out, translationFocuses(v, s, "translation")...)
			}
			if v.SourceLanguage != v.TargetLanguage && (language == v.SourceLanguage || len(v.Followups) > 0) {
				for _, s := range coachTranslationChunks(v, "source") {
					for _, item := range translationFocuses(v, s, "source") {
						if language == v.SourceLanguage || item.Focus.Kind == "selection" {
							out = append(out, item)
						}
					}
				}
			}
		}
	}
	if e = cfg.dictationTransaction(owner, false, func(d *dictationData) error {
		for _, v := range d.Items {
			if !d.Deleted[v.ID] {
				for _, s := range coachSourceChunks("dictation:"+v.ID, v.Text, v.Language, "", v.TextID) {
					out = append(out, s)
					if practice && (language == "" || language == s.Language) {
						out = append(out, dictationFocuses(v, s)...)
					}
				}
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
				sentence := coachVocabularySentence(v, j)
				if sentence == "" {
					continue
				}
				before := len(out)
				add("vocabulary:"+v.ID, sentence, v.Language, j.TargetLanguage, coachVocabularyRevision(v, j))
				for i := before; i < len(out); i++ {
					out[i].JobID = j.ID
					out[i].SegmentID = v.SegmentID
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
	return len(strings.Fields(text)) >= 3 && coachCompleteSentence(text)
}
func coachCompleteSentence(text string) bool {
	text = strings.TrimSpace(text)
	ending := strings.TrimRight(text, "\"”’“»«)]} \t\n\r")
	return text != "" && (strings.HasSuffix(ending, ".") || strings.HasSuffix(ending, "!") || strings.HasSuffix(ending, "?"))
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
		if !coachCompleteSentence(sentence) || runeCount(sentence) > 1800 {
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

// Both selection and publication use the writer's exact UTF-16 occurrence in
// the immutable full segment quote. Missing legacy ranges require a unique
// whole-word occurrence; malformed/partial ranges never fall back to search.
func coachVocabularySentence(v learningVocabulary, j podcastJob) string {
	if canonicalSourcePending(j) || v.SegmentID < 0 || v.SegmentID >= len(j.Segments) || v.SourceVersion != j.SourceVersion || v.Language != j.SourceLanguage {
		return ""
	}
	text := j.Segments[v.SegmentID].Text
	if v.Term == "" || v.Quote == "" || !strings.Contains(text, v.Quote) || !strings.Contains(v.Quote, v.Term) {
		return ""
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_' }
	boundary := func(from, to int) bool {
		before, _ := utf8.DecodeLastRuneInString(text[:from])
		after, _ := utf8.DecodeRuneInString(text[to:])
		return (from == 0 || !word(before)) && (to == len(text) || !word(after))
	}
	from, to := -1, -1
	if v.FromUTF16 != nil || v.ToUTF16 != nil {
		if v.FromUTF16 == nil || v.ToUTF16 == nil || v.Quote != text || *v.FromUTF16 < 0 || *v.ToUTF16 <= *v.FromUTF16 {
			return ""
		}
		units := 0
		for at, r := range text {
			if units == *v.FromUTF16 {
				from = at
			}
			if units == *v.ToUTF16 {
				to = at
			}
			units++
			if r > 0xffff {
				units++
			}
		}
		if units == *v.ToUTF16 {
			to = len(text)
		}
		if from < 0 || to < 0 || text[from:to] != v.Term || !boundary(from, to) {
			return ""
		}
	} else {
		for cursor := 0; cursor < len(text); {
			i := strings.Index(text[cursor:], v.Term)
			if i < 0 {
				break
			}
			i += cursor
			end := i + len(v.Term)
			if boundary(i, end) {
				if from >= 0 {
					return ""
				}
				from, to = i, end
			}
			cursor = i + len(v.Term)
		}
		if from < 0 {
			return ""
		}
		// A legacy partial quote may itself contain only a substring of the
		// term (Bankerin). Never borrow a whole word outside that saved quote.
		covered := false
		for cursor := 0; cursor < len(text); {
			at := strings.Index(text[cursor:], v.Quote)
			if at < 0 {
				break
			}
			at += cursor
			if at <= from && to <= at+len(v.Quote) {
				covered = true
				break
			}
			cursor = at + 1
		}
		if !covered {
			return ""
		}
	}
	cursor := 0
	for _, sentence := range dictationSentences(text) {
		at := strings.Index(text[cursor:], sentence)
		if at < 0 {
			return ""
		}
		at += cursor
		end := at + len(sentence)
		cursor = end
		if at <= from && to <= end && coachMeaningfulSentence(sentence) {
			return sentence
		}
	}
	return ""
}
