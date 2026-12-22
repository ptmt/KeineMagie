package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Keep the original route, chunk and version. Focus is private generation
// metadata, never a vocabulary write. Offset is absolute in the saved field.
type coachFocus struct {
	Kind     string `json:"kind"`
	Field    string `json:"field"`
	Offset   int    `json:"offset"`
	Term     string `json:"term"`
	Sentence string `json:"sentence"`
	Evidence string `json:"evidence"`
	TurnID   string `json:"turn_id,omitempty"`
}

func focusedSource(s coachSource, kind, field string, at int, term, evidence string) (coachSource, bool) {
	local := at - s.Start
	end := local + len(term)
	if local < 0 || end > len(s.Text) || s.Text[local:end] != term || strings.TrimSpace(term) != term || runeCount(term) > 120 || len(strings.Fields(term)) > 6 || strings.IndexFunc(term, unicode.IsLetter) < 0 {
		return s, false
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_' }
	before, _ := utf8.DecodeLastRuneInString(s.Text[:local])
	after, _ := utf8.DecodeRuneInString(s.Text[end:])
	if word(before) || word(after) {
		return s, false
	}
	cursor := 0
	for _, sentence := range dictationSentences(s.Text) {
		start := strings.Index(s.Text[cursor:], sentence)
		if start < 0 {
			break
		}
		start += cursor
		cursor = start + len(sentence)
		if start > local || cursor < end || runeCount(sentence) > 498 || strings.Contains(sentence, "___") {
			continue
		}
		rest := s.Text[start:local] + " " + s.Text[end:cursor]
		if (strings.IndexFunc(rest, unicode.IsLetter) < 0 && kind != "translation") || strings.Contains(strings.ToLower(rest), strings.ToLower(term)) {
			return s, false
		}
		s.Focus = &coachFocus{Kind: kind, Field: field, Offset: at, Term: term, Sentence: sentence, Evidence: evidence}
		s.Family = "vocabulary"
		return s, true
	}
	return s, false
}

// A selection is also used for editing. Only explicit translation requests
// with an answered, unchanged pair provide evidence for a lookup.
var lookupQuestion = regexp.MustCompile(`(?i)^(?:please +|пожалуйста[, ]+|bitte +)?(?:переведи(?:те)?|как переводится|дай перевод|translate|how (?:do you|would you) translate|übersetze?|wie übersetzt man|traduis|traduisez|traduce|traducir)(?:[\s?.!:,]|$)`)

func translationFocuses(v translationRecord, s coachSource, field string) []coachSource {
	var out []coachSource
	for _, f := range v.Followups {
		sel := f.Selection
		if sel == nil || sel.Field != field || f.RequestID == "" || strings.TrimSpace(f.Answer) == "" || !lookupQuestion.MatchString(strings.TrimSpace(f.Question)) || !validSelection(sel, f.CurrentSource, f.CurrentTranslation) || *f.CurrentSource != v.Text || *f.CurrentTranslation != v.Translation {
			continue
		}
		text := v.Translation
		if field == "source" {
			text = v.Text
		}
		at := len(string(utf16.Decode(utf16.Encode([]rune(text))[:sel.Start])))
		if item, ok := focusedSource(s, "selection", field, at, sel.Text, learningDigest(f)); ok {
			out = append(out, item)
		}
	}
	// An incomplete legacy row still supplies its ordinary Coach context.
	if strings.TrimSpace(v.Text) == "" || strings.TrimSpace(v.Translation) == "" {
		return out
	}
	// Prefer grounded expressions, then a small set of content words. No
	// generated definitions or vocabulary array is needed.
	add := func(term string) {
		if len(out) >= 12 || term == "" {
			return
		}
		for _, old := range out {
			if old.Focus.Term == term {
				return
			}
		}
		at := strings.Index(s.Text, term)
		if at < 0 {
			return
		}
		if item, ok := focusedSource(s, "translation", field, s.Start+at, term, s.Version); ok {
			out = append(out, item)
		}
	}
	for _, i := range v.Idioms {
		add(i.Expression)
	}
	for _, w := range v.Vocabulary {
		add(w.Word)
	}
	for _, sentence := range dictationSentences(s.Text) {
		if len(out) >= 12 {
			break
		}
		words := dictationWords.FindAllString(sentence, -1)
		best := ""
		for _, w := range words {
			if runeCount(w) > runeCount(best) && strings.IndexFunc(w, unicode.IsLetter) >= 0 {
				best = w
			}
		}
		if runeCount(best) >= 3 {
			add(best)
		}
		for _, word := range words {
			if runeCount(word) >= 4 {
				add(word)
			}
		}
		for i := 1; i < len(words) && len(out) < 12; i++ {
			if runeCount(words[i]) >= 4 && runeCount(words[i-1]) >= 3 {
				add(words[i-1] + " " + words[i])
			}
		}
	}
	return out
}

func dictationFocuses(v dictationRecord, s coachSource) []coachSource {
	if !v.Checked || strings.TrimSpace(v.Draft) == "" || runeCount(v.Text) > 1800 || runeCount(v.Draft) > 4000 {
		return nil
	}
	if a := v.Assessment; a != nil && (a.Source != v.Text || a.Answer != v.Draft) {
		return nil
	}
	evidence := learningDigest([]any{v.Revision, v.Draft, v.Assessment})
	var out []coachSource
	for _, span := range dictationAlign(v.Text, v.Draft, false).Spans {
		switch span.Kind {
		case "omission", "substitution", "spelling":
		default:
			continue
		}
		for _, p := range dictationWords.FindAllStringIndex(span.Original, -1) {
			if item, ok := focusedSource(s, "dictation", "text", span.SourceStart+p[0], span.Original[p[0]:p[1]], evidence); ok {
				out = append(out, item)
			}
			if len(out) >= 16 {
				return out
			}
		}
	}
	return out
}

var answerQuestion = regexp.MustCompile(`(?i)^(?:како[йея]|какую|что|как|почему|подскажи|объясни|what|which|why|how|can you|welche[rns]?|warum|wie|was|quel(?:le)?|comment|qué|cómo)(?:\s|$)`)

func coachAnswerQuestion(answer string) bool {
	return strings.ContainsAny(answer, "?？¿") || answerQuestion.MatchString(strings.TrimSpace(answer))
}

func coachMistake(d *coachData, t *coachTurn, s coachSource) (coachSource, bool) {
	if t == nil || t.State != "completed" || t.Result == nil || t.Language != s.Language || t.Result.SourceID != s.ID || t.Assisted || len(t.PriorAttempts) > 0 {
		return s, false
	}
	a, x := t.Attempt, t.Result
	if a == nil || a.Assisted || a.Excluded || a.ReviewedAt != nil || a.AssessmentState != "completed" || a.Assessment == nil || (d.ResetAt != nil && !a.At.After(*d.ResetAt)) {
		return s, false
	}
	if a.Assessment.Verdict != "incorrect" && a.Assessment.Verdict != "partially_correct" {
		return s, false
	}
	answer := strings.TrimSpace(a.Answer)
	if answer == "" || coachAnswerQuestion(answer) {
		return s, false
	}
	if old := t.Selected; old != nil && (old.ID != s.ID || old.Text != s.Text || old.Version != "" && old.Version != s.Version) {
		return s, false
	}
	term := strings.TrimSpace(a.Assessment.CorrectedAnswer)
	switch coachTaskKind(x) {
	case "cloze", "preposition_case":
		left, right, ok := strings.Cut(x.Prompt, "___")
		if !ok || !strings.HasPrefix(x.Quote, left) || !strings.HasSuffix(x.Quote, right) || len(x.Quote) <= len(left)+len(right) {
			return s, false
		}
		gap := x.Quote[len(left) : len(x.Quote)-len(right)]
		if !strings.EqualFold(term, gap) && term != x.Quote {
			return s, false
		}
		term = gap
	case "context_translation":
		if term == "" || x.Prompt != x.Quote || x.AnswerLanguage == "" || x.AnswerLanguage != s.AnswerLanguage {
			return s, false
		}
		term = x.TargetText
	case "short_rephrase":
		// A corrected sentence is useful only if it is the actual saved quote
		// and the learner changed just one identifiable lexical span.
		if term != x.Quote {
			return s, false
		}
		spans := dictationAlign(x.Quote, answer, true).Spans
		term = ""
		for _, span := range spans {
			if span.Kind == "equal" || span.Kind == "punctuation" {
				continue
			}
			if term != "" || span.Kind != "substitution" {
				return s, false
			}
			term = strings.TrimSpace(span.Original)
		}
	default:
		return s, false
	}
	if term == "" || strings.EqualFold(answer, term) || strings.Count(s.Text, x.Quote) != 1 || strings.Count(x.Quote, term) != 1 {
		return s, false
	}
	at := s.Start + strings.Index(s.Text, x.Quote) + strings.Index(x.Quote, term)
	field := "text"
	if coachFamily(s.ID) == "translation" {
		field = "translation"
		if t.Selected != nil && t.Selected.Focus != nil && t.Selected.Focus.Field == "source" {
			field = "source"
		}
	}
	item, ok := focusedSource(s, "coach", field, at, term, learningDigest([]any{t.ID, a, x}))
	if ok {
		item.Focus.TurnID = t.ID
	}
	return item, ok
}

func coachTranslationChunks(v translationRecord, field string) []coachSource {
	if field == "source" {
		return coachSourceChunks("translation:"+v.ID, v.Text, v.SourceLanguage, v.TargetLanguage, learningDigest([]string{"source", v.Translation}))
	}
	return coachSourceChunks("translation:"+v.ID, v.Translation, v.TargetLanguage, v.SourceLanguage, learningDigest([]string{v.Text}))
}
func (f coachFocus) prompt() string { return strings.Replace(f.Sentence, f.Term, "___", 1) }

func validFocusedResult(x coachResult, f coachFocus) bool {
	return x.Kind == "cloze" && x.Target == "vocabulary.word_choice" && x.Quote == f.Sentence && x.Prompt == f.prompt() && len(x.Answers) == 1 && x.Answers[0] == f.Term && x.ClueKind == "gloss" && strings.TrimSpace(x.Clue) != ""
}

// Called under the Coach transaction. The originating store is still locked
// at publication, so exclusion/reset and source changes cannot race the write.
func validateCoachEvidence(d *coachData, s coachSource) error {
	if s.Focus == nil || s.Focus.Kind != "coach" {
		return nil
	}
	current, ok := coachMistake(d, coachFind(d, s.Focus.TurnID), s)
	if !ok || *current.Focus != *s.Focus {
		return errCoachConflict
	}
	return nil
}
