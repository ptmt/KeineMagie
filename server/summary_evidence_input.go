package main

import (
	"encoding/json"
	"strings"
)

// Transport-only, lossless view of validated checkpoints. Durable/public results
// retain their exact expanded text, citations, timestamps and original contract.
// A text part is either literal text or an exact evidence-table reference. This
// avoids repeating resolved phrases without guessing which suffix was generated.
type summaryTextPart struct {
	Text       string `json:"text,omitempty"`
	EvidenceID string `json:"evidence_id,omitempty"`
}
type summaryInputPoint struct {
	TextParts []summaryTextPart      `json:"text_parts"`
	Citations []summaryInputCitation `json:"citations"`
}
type summaryInputCitation struct {
	EvidenceID string `json:"evidence_id"`
}
type summaryInputTopic struct {
	Title     string              `json:"title"`
	KeyPoints []summaryInputPoint `json:"key_points"`
}
type summaryInputChild struct {
	Narrative       []summaryInputPoint      `json:"narrative"`
	Topics          []summaryInputTopic      `json:"topics"`
	Recommendations []learningRecommendation `json:"recommendations"`
}

func summaryCompactChildren(children []learningResult) []summaryInputChild {
	point := func(p learningPoint) summaryInputPoint {
		out := summaryInputPoint{TextParts: []summaryTextPart{}, Citations: []summaryInputCitation{}}
		compact := make([]bool, len(p.Citations))
		for i, c := range p.Citations {
			out.Citations = append(out.Citations, summaryInputCitation{EvidenceID: c.EvidenceID})
			literal, _ := json.Marshal(c.Quote)
			reference, _ := json.Marshal(summaryTextPart{EvidenceID: c.EvidenceID})
			// A reference may split one literal into two. Account for the extra
			// literal object and separators; short spans must stay literal text.
			compact[i] = len(literal)-2 > len(reference)+13
		}
		text := p.Text
		for len(text) > 0 {
			at, selected := len(text), -1
			for i, c := range p.Citations {
				if !compact[i] {
					continue
				}
				if n := strings.Index(text, c.Quote); n >= 0 && n < at {
					at, selected = n, i
				}
			}
			if at > 0 {
				out.TextParts = append(out.TextParts, summaryTextPart{Text: text[:at]})
			}
			if selected < 0 {
				break
			}
			c := p.Citations[selected]
			out.TextParts = append(out.TextParts, summaryTextPart{EvidenceID: c.EvidenceID})
			text = text[at+len(c.Quote):]
		}
		return out
	}
	out := make([]summaryInputChild, 0, len(children))
	for _, child := range children {
		c := summaryInputChild{Narrative: []summaryInputPoint{}, Topics: []summaryInputTopic{}, Recommendations: child.Recommendations}
		for _, p := range child.Narrative {
			c.Narrative = append(c.Narrative, point(p))
		}
		for _, topic := range child.Topics {
			t := summaryInputTopic{Title: topic.Title, KeyPoints: []summaryInputPoint{}}
			for _, p := range topic.KeyPoints {
				t.KeyPoints = append(t.KeyPoints, point(p))
			}
			c.Topics = append(c.Topics, t)
		}
		out = append(out, c)
	}
	return out
}

func summaryEvidenceInput(j podcastJob, evidence []summaryEvidence, children []learningResult) map[string]any {
	return map[string]any{
		"contract": j.SummaryWork.Contract, "context_hash": j.SummaryWork.ContextHash,
		"source_language": j.SourceLanguage, "target_language": j.TargetLanguage,
		"evidence": evidence, "child_summaries": summaryCompactChildren(children),
		"child_text_encoding": "Concatenate text_parts in order: text is literal; evidence_id inserts the exact text of that evidence entry. Child citations select only evidence_id entries in the supplied table. No child text or point is omitted.",
	}
}
