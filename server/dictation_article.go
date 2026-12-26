package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type dictationArticlePart struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
	plan  []dictationSegment
}

func (cfg *serverConfig) dictationArticle(w http.ResponseWriter, r *http.Request, owner string) {
	var in struct {
		dictationArticlePart
		Preview *bool `json:"preview"`
	}
	defer r.Body.Close()
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 384<<10))
	if err != nil || !articleUnicode(raw) {
		writeError(w, 400, "Invalid or oversized article.")
		return
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || in.Preview == nil || !dictationID.MatchString(in.ID) || strings.TrimSpace(in.Title) == "" || runeCount(in.Title) > 80 || runeCount(in.Text) > 54000 {
		writeError(w, 400, "Invalid article. Use a title up to 80 characters and text up to 54000 characters.")
		return
	}
	parts := splitDictationArticle(in.dictationArticlePart)
	if len(parts) == 0 {
		writeError(w, 400, "Use up to 9000 words with breaks between words.")
		return
	}
	if !*in.Preview {
		cfg.createDictationArticle(w, r, owner, in.dictationArticlePart, parts)
		return
	}
	var remaining int
	err = cfg.dictationAuthorized(r, owner, false, func(d *dictationData) error { remaining = 30 - len(d.Items); return nil })
	if err != nil {
		dictationError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"parts": parts, "remaining": remaining})
}

// encoding/json silently replaces invalid UTF-8 and unpaired surrogate escapes.
func articleUnicode(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	high := false
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' || i+1 >= len(raw) || raw[i+1] != 'u' {
			if high {
				return false
			}
			if raw[i] == '\\' {
				i++
			}
			continue
		}
		if i+6 > len(raw) {
			return false
		}
		n, err := strconv.ParseUint(string(raw[i+2:i+6]), 16, 16)
		if err != nil || high != (n >= 0xdc00 && n <= 0xdfff) {
			return false
		}
		high = n >= 0xd800 && n <= 0xdbff
		i += 5
	}
	return !high
}

// Keep the separator on the left so concatenating parts recovers the exact input.
func splitDictationArticle(in dictationArticlePart) []dictationArticlePart {
	text := in.Text
	words := len(dictationWords.FindAllStringIndex(text, 9001))
	if words == 0 || words > 9000 {
		return nil
	}
	var parts []dictationArticlePart
	for len(text) > 0 {
		end := articleCut(text, words)
		if end == 0 {
			return nil
		}
		// A stream of short sentences can exhaust policy 2 before the word limit.
		plan := dictationPacingPlan(text[:end], nil, 3)
		if len(plan) > 2+59*3 {
			pos := 0
			for i := 1; i < 1+59*3; i += 3 {
				fragment := plan[i].Text
				pos += strings.Index(text[pos:end], fragment) + len(fragment)
			}
			end -= len(strings.TrimLeftFunc(text[pos:end], unicode.IsSpace))
			if end == pos {
				return nil
			}
			plan = dictationPacingPlan(text[:end], nil, 3)
			if len(plan) > 2+59*3 {
				return nil
			}
		}
		part := text[:end]
		parts = append(parts, dictationArticlePart{ID: fmt.Sprintf("article_%s_%d", sessionHash(in.ID), len(parts)+1), Title: in.Title, Text: part, plan: plan})
		words -= len(dictationWords.FindAllStringIndex(part, -1))
		text = text[end:]
	}
	if len(parts) > 1 {
		for i := range parts {
			suffix := fmt.Sprintf(" · Teil %d/%d", i+1, len(parts))
			title := []rune(in.Title)
			parts[i].Title = string(title[:min(len(title), 80-runeCount(suffix))]) + suffix
		}
	}
	return parts
}

func articleCut(text string, words int) int {
	// Only run the German sentence parser on a single bounded window.
	limit := 0
	for i := 0; i < 1800 && limit < len(text); i++ {
		_, n := utf8.DecodeRuneInString(text[limit:])
		limit += n
	}
	if words <= 110 && limit == len(text) {
		return limit
	}
	window := text[:limit]
	ends := map[int]bool{}
	pos := 0
	for _, s := range dictationPacingSentences(window) {
		pos += strings.Index(window[pos:], s) + len(s)
		ends[pos] = true
	}
	// Balance short tails instead of leaving a few words for the last exercise.
	target := words / max(2, (words+52)/105)
	count, best, score := 0, 0, -1
	pos = 0
	for _, field := range strings.Fields(window) {
		pos += strings.Index(window[pos:], field) + len(field)
		end := limit - len(strings.TrimLeftFunc(window[pos:], unicode.IsSpace))
		if pos == limit && limit < len(text) {
			next, _ := utf8.DecodeRuneInString(text[limit:])
			if !unicode.IsSpace(next) {
				break
			}
		}
		count += len(dictationWords.FindAllStringIndex(field, -1))
		if (count > 120 && best != 0) || count > 300 {
			break
		}
		if count == 0 || count == words && end < len(text) {
			continue
		}
		rank := 300 - max(target-count, count-target)
		if ends[pos] {
			rank += 20
		}
		if strings.ContainsAny(window[pos:end], "\r\n") {
			rank += 25
		}
		if rank > score {
			best, score = end, rank
		}
	}
	return best
}

func (cfg *serverConfig) createDictationArticle(w http.ResponseWriter, r *http.Request, owner string, in dictationArticlePart, parts []dictationArticlePart) {
	// Retain the original title (before suffix truncation) in the request identity.
	key := parts[0].ID + "/article"
	digest := sessionHash(fmt.Sprintf("%d:%s%s", len(in.Title), in.Title, in.Text))
	items := make([]dictationRecord, len(parts))
	err := cfg.dictationWrite(r, owner, func(d *dictationData) error {
		previous, retry := d.Mutations[key]
		if retry && previous != digest {
			return errDictationConflict
		}
		if !retry && len(d.Items)+len(parts) > 30 {
			return fmt.Errorf("Not enough space: %d slots remaining, %d required: %w", 30-len(d.Items), len(parts), errDictationConflict)
		}
		created := time.Now().UTC().Format(time.RFC3339)
		for i, p := range parts {
			v := dictationFind(d, p.ID)
			if d.Deleted[p.ID] || (v != nil) != retry {
				return errDictationConflict
			}
			if retry {
				items[i] = dictationPublic(*v, false)
				continue
			}
			items[i] = dictationRecord{ID: p.ID, TextID: p.ID, Title: p.Title, Text: p.Text, Language: "de", Created: created, Mode: "sentences", PlaybackPolicyVersion: 2, Pacing: &dictationPacing{Repeats: 3, GapSeconds: 3}, Plan: p.plan, Ready: []int{}}
		}
		if !retry {
			if d.Mutations == nil {
				d.Mutations = map[string]string{}
			}
			d.Mutations[key] = digest
			// Library reads newest first.
			for i := len(items) - 1; i >= 0; i-- {
				d.Items = append(d.Items, items[i])
				items[i] = dictationPublic(items[i], false)
			}
		}
		return nil
	})
	if err != nil {
		dictationError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
