package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestSummarySourceSchemaBoundsAndReduction(t *testing.T) {
	for _, mode := range []string{"leaf512", "reduction", "empty", "negative", "overbound"} {
		t.Run(mode, func(t *testing.T) {
			input := map[string]any{}
			want := []int{}
			switch mode {
			case "leaf512", "overbound":
				n := 512
				if mode == "overbound" {
					n++
				}
				segments := []podcastTranslationItem{}
				for i := 0; i < n; i++ {
					segments = append(segments, podcastTranslationItem{ID: i + 1000, Text: "Synthetic"})
					want = append(want, i+1000)
				}
				input["segments"] = segments
			case "negative":
				input["segments"] = []podcastTranslationItem{{ID: -1, Text: "Synthetic"}}
			case "reduction":
				input["child_summaries"] = []learningResult{{Narrative: []learningPoint{{Text: "Synthetic", Citations: []learningCitation{{SegmentID: 900, Quote: "Synthetic"}, {SegmentID: 17, Quote: "Synthetic"}, {SegmentID: 900, Quote: "Synthetic"}}}}}}
				want = []int{17, 900}
			}
			b, _ := json.Marshal(input)
			schema, err := summarySourceSchema(b)
			if mode == "empty" || mode == "negative" || mode == "overbound" {
				if err == nil {
					t.Fatal("unsafe whitelist accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ids := schema["$defs"].(map[string]any)["citation"].(map[string]any)["properties"].(map[string]any)["segment_id"].(map[string]any)["enum"].([]int)
			if !reflect.DeepEqual(ids, want) {
				t.Fatal("whitelist renumbered, omitted, or expanded")
			}
			b, _ = json.Marshal(schema)
			if strings.Count(string(b), `"$ref":"#/$defs/citation"`) != 3 {
				t.Fatal("citation sites do not share definition")
			}
			// Expand only this emitted definition, strip its integer enum, then compare
			// the entire schema to the unchanged strict local shape. No field relaxes.
			var decoded map[string]any
			json.Unmarshal(b, &decoded)
			definition := decoded["$defs"].(map[string]any)["citation"].(map[string]any)
			delete(definition["properties"].(map[string]any)["segment_id"].(map[string]any), "enum")
			delete(decoded, "$defs")
			var expand func(map[string]any)
			expand = func(node map[string]any) {
				if node["$ref"] == "#/$defs/citation" {
					delete(node, "$ref")
					for k, v := range definition {
						node[k] = v
					}
					return
				}
				for _, v := range node {
					if child, ok := v.(map[string]any); ok {
						expand(child)
					}
				}
			}
			expand(decoded)
			normalized, _ := json.Marshal(decoded)
			original, _ := json.Marshal(learningSchema())
			if string(normalized) != string(original) {
				t.Fatal("unrelated schema constraint changed")
			}
		})
	}
}
