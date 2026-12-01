package main

import (
	"encoding/json"
	"errors"
	"sort"
)

// A structural provider guarantee is useful only for constraints actually in the
// wire schema. Bind summary IDs to this request's exact source/child whitelist.
// This does NOT prove that a quote supports a claim or is verbatim: both existing
// local grounding and child-citation validation remain mandatory.
func summarySourceSchema(content []byte) (map[string]any, error) {
	var input struct {
		Segments []podcastTranslationItem `json:"segments"`
		Children []learningResult         `json:"child_summaries"`
	}
	if err := json.Unmarshal(content, &input); err != nil {
		return nil, err
	}
	allowed := map[int]bool{}
	for _, s := range input.Segments {
		if s.ID < 0 {
			return nil, errors.New("invalid summary source ID")
		}
		allowed[s.ID] = true
	}
	for _, c := range input.Children {
		learningResultIDs(c, allowed)
	}
	ids := make([]int, 0, len(allowed))
	for id := range allowed {
		if id < 0 {
			return nil, errors.New("invalid summary source ID")
		}
		ids = append(ids, id)
	}
	// The leaf planner has <=512 segments; three valid summary children have
	// <=504 distinct citations. A single shared definition avoids duplicating the
	// enum at narrative/topic/recommendation sites (provider total-enum limit).
	if len(ids) == 0 || len(ids) > 512 {
		return nil, errors.New("invalid summary source whitelist")
	}
	sort.Ints(ids)
	schema := learningSchema()
	citation := learningObject(map[string]any{"segment_id": map[string]any{"type": "integer", "enum": ids}, "quote": learningString(500)})
	var replace func(map[string]any)
	replace = func(node map[string]any) {
		if props, ok := node["properties"].(map[string]any); ok {
			if _, ok := props["segment_id"]; ok {
				for key := range node {
					delete(node, key)
				}
				node["$ref"] = "#/$defs/citation"
				return
			}
		}
		for _, value := range node {
			if child, ok := value.(map[string]any); ok {
				replace(child)
			}
		}
	}
	replace(schema)
	schema["$defs"] = map[string]any{"citation": citation}
	return schema, nil
}
