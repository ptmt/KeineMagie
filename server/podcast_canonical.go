package main

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
)

const canonicalVersion = "canonical-v1"
const canonicalMaxUTF16 = 600

type podcastProvenance struct {
	RawIndex int `json:"raw_index"`
	From     int `json:"from_utf16"`
	To       int `json:"to_utf16"`
	UnitFrom int `json:"unit_from_utf16"`
	UnitTo   int `json:"unit_to_utf16"`
}

func utf16Length(s string) int { return len(utf16.Encode([]rune(s))) }

var canonicalAbbreviation = regexp.MustCompile(`(?i)(\b(dr|prof|hr|fr|bzw|usw|ca|nr|vgl|etc|mr|mrs|ms|vs)|\bz\s*\.\s*b|\bd\s*\.\s*h|\bu\s*\.\s*a|\b[a-zäöü])\.$`)

var canonicalUnicodeAbbreviation = regexp.MustCompile(`(?i)(?:^|[\s(])(?:гг?|ул|им|рис|см|стр|руб|тов|проф|доц|т\s*\.\s*[едп]|[\p{L}])\.$`)

func canonicalSentenceEnd(s string) bool {
	s = strings.TrimRight(strings.TrimSpace(s), "”“’\"'»›)]}")
	if s == "" {
		return false
	}
	last := []rune(s)[len([]rune(s))-1]
	return strings.ContainsRune(".!?…。！？", last) && !canonicalAbbreviation.MatchString(s) && !canonicalUnicodeAbbreviation.MatchString(s)
}

// Called only for opt-in admissions after complete ASR, before any paid plan.
// A source version is a permanent fence, including canceled/reopened jobs.
func canonicalizePodcast(j *podcastJob) error {
	if j.SegmentationVersion != canonicalVersion || j.SourceVersion != "" {
		return nil
	}
	if j.Resume != nil && !j.Resume.Complete {
		return errors.New("canonical source cannot replace existing work")
	}
	if j.TranslationPending || j.SummaryWork != nil {
		return nil
	}
	for _, s := range j.Segments {
		if s.Translation != "" || s.CanonicalID != "" {
			return nil
		}
	}
	raw := append([]podcastSegment(nil), j.Segments...)
	if len(raw) == 0 {
		return errors.New("canonical source is empty")
	}
	meaningful := false
	for _, s := range raw {
		meaningful = meaningful || strings.TrimSpace(s.Text) != ""
	}
	if !meaningful {
		return errors.New("canonical source is empty")
	}
	source := canonicalRawVersion(*j, raw)
	units := []podcastSegment{}
	pending := []int{}
	for ri, s := range raw {
		if s.Text == "" {
			continue
		}
		if math.IsNaN(s.Start) || math.IsNaN(s.End) || math.IsInf(s.Start, 0) || math.IsInf(s.End, 0) || s.Start < 0 || s.End <= s.Start || s.End-s.Start > 24 {
			return errors.New("canonical raw interval exceeds bounds")
		}

		if strings.TrimSpace(s.Text) == "" {
			if len(units) == 0 {
				pending = append(pending, ri)
				continue
			}
			u := &units[len(units)-1]
			at, size := utf16Length(u.Text), utf16Length(s.Text)
			if at+size > canonicalMaxUTF16 || s.End-u.Start > 24 {
				return errors.New("canonical whitespace exceeds meaningful unit bounds")
			}
			u.Text += s.Text
			u.End = s.End
			u.Provenance = append(u.Provenance, podcastProvenance{ri, 0, size, at, at + size})
			continue
		}

		// Preserve all code points, including leading/trailing whitespace. Split at
		// sentence whitespace or a hard UTF16 bound without breaking surrogate pairs.
		runes := []rune(s.Text)
		from := 0
		offset := 0
		for from < len(runes) {
			to := from
			size := 0
			for to < len(runes) {
				n := utf16Length(string(runes[to]))
				if size+n > canonicalMaxUTF16 {
					break
				}
				size += n
				to++
				if to < len(runes) && unicode.IsSpace(runes[to]) && canonicalSentenceEnd(string(runes[from:to])) {
					// The separator belongs to the sentence, including final whitespace.
					for to < len(runes) && unicode.IsSpace(runes[to]) && size+utf16Length(string(runes[to])) <= canonicalMaxUTF16 {
						size += utf16Length(string(runes[to]))
						to++
					}
					break
				}
			}
			text := string(runes[from:to])
			if strings.TrimSpace(text) == "" {
				return errors.New("canonical whitespace exceeds meaningful unit bounds")
			}
			g := len(units) - 1
			join := g >= 0 && !canonicalSentenceEnd(units[g].Text) && units[g].Speaker == s.Speaker && units[g].SpeakerID == s.SpeakerID && s.Start >= units[g].Start && s.Start-units[g].End <= 1.5 && s.Start >= units[g].End-0.25 && s.End-units[g].Start <= 24 && utf16Length(units[g].Text)+1+size <= canonicalMaxUTF16
			if !join {
				units = append(units, podcastSegment{Start: s.Start, End: s.End, Speaker: s.Speaker, SpeakerID: s.SpeakerID})
				g = len(units) - 1
			}
			u := &units[g]
			for _, pi := range pending {
				ws := raw[pi]
				at, n := utf16Length(u.Text), utf16Length(ws.Text)
				if at+n+size > canonicalMaxUTF16 || s.End-ws.Start > 24 {
					return errors.New("canonical whitespace exceeds meaningful unit bounds")
				}
				if len(u.Provenance) == 0 {
					u.Start = ws.Start
				}
				u.Text += ws.Text
				u.Provenance = append(u.Provenance, podcastProvenance{pi, 0, n, at, at + n})
			}
			hadPending := len(pending) > 0
			pending = nil
			if u.Text != "" && !hadPending {
				u.Text += " "
			}
			at := utf16Length(u.Text)
			u.Text += text
			u.End = s.End
			u.Provenance = append(u.Provenance, podcastProvenance{ri, offset, offset + size, at, at + size})
			from = to
			offset += size
		}
	}
	chars := 0
	for _, unit := range units {
		chars += runeCount(unit.Text)
	}
	if chars > podcastMaxCharacters {
		return errors.New("canonical source exceeds character limit")
	}
	if len(units) > podcastMaxSegments {
		return errors.New("canonical source exceeds segment limit")
	}
	for i := range units {
		units[i].CanonicalID = fmt.Sprintf("%s.u%d", source, i)
	}
	j.RawSegments = raw
	j.Segments = units
	j.SourceVersion = source
	return nil
}

func canonicalSourceIdentity(j podcastJob) string {
	source := append([]podcastSegment(nil), j.Segments...)
	for i := range source {
		source[i].Translation = ""
	}
	return learningDigest([]any{j.SegmentationVersion, j.SourceVersion, j.SourceLanguage, j.TargetLanguage, j.RawSegments, source})
}

func validateCanonicalSource(j podcastJob) error {
	invalid := errors.New("unsupported or inconsistent canonical source")
	if j.SegmentationVersion != "" && j.SegmentationVersion != canonicalVersion {
		return invalid
	}
	if j.SourceVersion == "" {
		return nil
	}
	if j.SegmentationVersion != canonicalVersion || len(j.RawSegments) == 0 || len(j.Segments) == 0 {
		return invalid
	}
	expected := canonicalRawVersion(j, j.RawSegments)
	if j.SourceVersion != expected {
		return invalid
	}
	consumed := make([]int, len(j.RawSegments))
	lastRaw := -1
	for i, s := range j.Segments {
		if strings.TrimSpace(s.Text) == "" || s.CanonicalID != fmt.Sprintf("%s.u%d", j.SourceVersion, i) || utf16Length(s.Text) > 600 || s.End-s.Start > 24 || len(s.Provenance) == 0 || s.End <= s.Start {
			return invalid
		}
		first, last := s.Provenance[0].RawIndex, s.Provenance[len(s.Provenance)-1].RawIndex
		if first < 0 || last < 0 || first >= len(j.RawSegments) || last >= len(j.RawSegments) || s.Start != j.RawSegments[first].Start || s.End != j.RawSegments[last].End {
			return invalid
		}
		unit := utf16.Encode([]rune(s.Text))
		lastUnit := 0
		for _, p := range s.Provenance {
			if p.RawIndex < 0 || p.RawIndex >= len(consumed) || p.RawIndex < lastRaw || p.From != consumed[p.RawIndex] || p.To <= p.From || p.UnitFrom < lastUnit || p.UnitTo-p.UnitFrom != p.To-p.From || p.UnitTo > len(unit) {
				return invalid
			}
			raw := utf16.Encode([]rune(j.RawSegments[p.RawIndex].Text))
			if p.To > len(raw) || !utf16Boundary(raw, p.From) || !utf16Boundary(raw, p.To) || !utf16Boundary(unit, p.UnitFrom) || !utf16Boundary(unit, p.UnitTo) || (strings.TrimSpace(j.RawSegments[p.RawIndex].Text) != "" && (s.Speaker != j.RawSegments[p.RawIndex].Speaker || s.SpeakerID != j.RawSegments[p.RawIndex].SpeakerID)) {
				return invalid
			}
			if !slices.Equal(raw[p.From:p.To], unit[p.UnitFrom:p.UnitTo]) {
				return invalid
			}
			// Only the deterministic inserted single space may lack provenance.
			if string(utf16.Decode(unit[lastUnit:p.UnitFrom])) != "" && string(utf16.Decode(unit[lastUnit:p.UnitFrom])) != " " {
				return invalid
			}
			consumed[p.RawIndex] = p.To
			lastRaw = p.RawIndex
			lastUnit = p.UnitTo
		}
		if lastUnit != len(unit) {
			return invalid
		}
	}
	for i, n := range consumed {
		if n != utf16Length(j.RawSegments[i].Text) {
			return invalid
		}
	}
	return nil
}

// IDs, translations and provenance belong to this server, never the recognizer.
// New admissions retain the exact accepted worker string; legacy checkpoints
// retain their historical trimming behavior.
func podcastRecognitionSegment(s podcastSegment, exact bool) podcastSegment {
	text := s.Text
	if !exact {
		text = strings.TrimSpace(text)
	}
	return podcastSegment{Start: s.Start, End: s.End, Text: text, Speaker: s.Speaker, SpeakerID: s.SpeakerID}
}

func canonicalRawVersion(j podcastJob, raw []podcastSegment) string {
	return "cs1_" + learningDigest(struct {
		Job, SourceLanguage, TargetLanguage string
		Raw                                 []podcastSegment
	}{j.ID, j.SourceLanguage, j.TargetLanguage, raw})
}

func utf16Boundary(text []uint16, at int) bool {
	return at >= 0 && at <= len(text) && (at == len(text) || text[at] < 0xDC00 || text[at] > 0xDFFF)
}

var errCanonicalSourcePending = errors.New("canonical source is not published")
var errCanonicalUpdateRequired = errors.New("update this client to annotate canonical transcripts, then refresh the episode")

func canonicalUpdateRequired(w http.ResponseWriter) {
	writeJSON(w, 409, map[string]string{"code": "update_required", "error": errCanonicalUpdateRequired.Error()})
}

var errCanonicalSourceChanged = errors.New("canonical source version changed")

// A fresh opt-in raw checkpoint has no annotation identity. Neither old native
// index routes nor new group/quote routes may create anchors before publication.
func canonicalSourcePending(j podcastJob) bool {
	if j.SegmentationVersion != canonicalVersion || j.SourceVersion != "" || j.TranslationPending || j.SummaryWork != nil {
		return false
	}
	for _, s := range j.Segments {
		if s.Translation != "" || s.CanonicalID != "" {
			return false
		}
	}
	return true
}
