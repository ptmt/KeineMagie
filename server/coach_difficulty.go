package main

import (
	"sort"
	"strings"
	"time"
	"unicode"
)

// A planning signal, not a proficiency claim. Only consider an exact single
// word the learner actually supplied in different grounded sentences.
func coachKnownGaps(d *coachData, s coachSource, now time.Time) []string {
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s.Text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		words[w] = true
	}
	hits := map[string]map[string]bool{}
	recent := map[string]bool{}
	for i := range d.Turns {
		t := &d.Turns[i]
		a, x := t.Attempt, t.Result
		if t.Language != s.Language || t.State != "completed" || x == nil || (x.Kind != "cloze" && x.Kind != "preposition_case") || a == nil || a.Assisted || t.Assisted || a.Excluded || a.ReviewedAt != nil || len(t.PriorAttempts) > 0 || a.AssessmentState != "completed" || a.Assessment == nil || a.At.IsZero() || a.At.After(now) || (d.ResetAt != nil && !a.At.After(*d.ResetAt)) {
			continue
		}
		left, right, ok := strings.Cut(x.Prompt, "___")
		if !ok || strings.Contains(right, "___") || !strings.HasPrefix(x.Quote, left) || !strings.HasSuffix(x.Quote, right) || len(x.Quote) <= len(left)+len(right) {
			continue
		}
		word := strings.ToLower(x.Quote[len(left) : len(x.Quote)-len(right)])
		if !words[word] {
			continue
		}
		switch a.Assessment.Verdict {
		case "incorrect", "partially_correct":
			if now.Sub(a.At) <= 14*24*time.Hour && (strings.EqualFold(a.Assessment.CorrectedAnswer, word) || a.Assessment.CorrectedAnswer == x.Quote) {
				recent[word] = true
			}
		case "correct":
			if !strings.EqualFold(strings.TrimSpace(a.Answer), word) {
				continue
			}
			if hits[word] == nil {
				hits[word] = map[string]bool{}
			}
			hits[word][strings.Join(strings.Fields(strings.ToLower(x.Quote)), " ")] = true
		}
	}
	var known []string
	for word, examples := range hits {
		if !recent[word] && len(examples) >= 3 {
			known = append(known, word)
		}
	}
	sort.Strings(known)
	return known
}

func (cfg *serverConfig) coachLevel(owner, language string) string {
	level := ""
	_ = cfg.learningStore(owner).transaction(func(d *learningData) error {
		if p, ok := d.Profiles[language]; ok && p.Language == language && learningLevel(p.CEFR) && p.CEFR != "unknown" {
			level = p.CEFR
		}
		return nil
	}, false)
	return level
}
