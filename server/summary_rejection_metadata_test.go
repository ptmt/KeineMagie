package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Real loopback HTTP + production request/SSE/validator. All text is synthetic.
func TestSummaryRejectedResponseMetadataOnlyHTTP(t *testing.T) {
	for _, reason := range []string{"segment_id", "quote_not_verbatim", "schema"} {
		t.Run(reason, func(t *testing.T) {
			p, j, _ := summaryWorkerFixture(t)
			j.SummaryWork = &podcastSummaryWork{Only: true, Steps: []learningResult{}}
			j.Summary = &podcastSummary{State: "pending"}
			if err := p.store.update(j); err != nil {
				t.Fatal(err)
			}
			output := syntheticSummaryCitation(0, "NOT IN SOURCE")
			if reason == "segment_id" {
				output = syntheticSummaryCitation(999, "lernen gemeinsam")
			}
			if reason == "schema" {
				output = `{"narrative":[]}`
			}
			var calls atomic.Int32
			wire := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/models" {
					fmt.Fprint(w, `{"models":[{"slug":"gpt-4o","visibility":"list"}]}`)
					return
				}
				calls.Add(1)
				var req map[string]any
				if json.NewDecoder(r.Body).Decode(&req) != nil {
					t.Error("bad request")
					return
				}
				if req["instructions"] != podcastSummaryInstructions || req["max_output_tokens"] != float64(12000) || req["store"] != false || req["stream"] != true {
					t.Error("production contract changed")
				}
				format := req["text"].(map[string]any)["format"].(map[string]any)
				if format["strict"] != true || format["type"] != "json_schema" {
					t.Error("strict schema missing")
				}
				schema := format["schema"].(map[string]any)
				defs, ok := schema["$defs"].(map[string]any)
				if !ok {
					t.Error("summary wire schema permits arbitrary unavailable IDs")
				} else {
					ids := defs["citation"].(map[string]any)["properties"].(map[string]any)["segment_id"].(map[string]any)["enum"].([]any)
					if len(ids) != 1 || ids[0] != float64(0) {
						t.Error("wire whitelist not exactly supplied source")
					}
				}
				var input struct {
					Segments []podcastTranslationItem `json:"segments"`
				}
				content := req["input"].([]any)[0].(map[string]any)["content"].(string)
				if json.Unmarshal([]byte(content), &input) != nil || len(input.Segments) != 1 || input.Segments[0].ID != 0 || input.Segments[0].Text != j.Segments[0].Text {
					t.Error("source serialization mismatch")
				}
				b, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": output}}}}}})
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(w, "data: %s\n\n", b)
			}))
			defer wire.Close()
			endpoint, _ := url.Parse(wire.URL)
			transport := http.DefaultTransport.(*http.Transport).Clone()
			defer transport.CloseIdleConnections()
			p.cfg.provider.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "api.openai.com" {
					return nil, fmt.Errorf("unexpected host")
				}
				r = r.Clone(r.Context())
				r.URL.Scheme = endpoint.Scheme
				r.URL.Host = endpoint.Host
				return transport.RoundTrip(r)
			})}
			p.process(context.Background(), j)
			rows, err := p.store.list(j.Owner)
			if err != nil {
				t.Fatal(err)
			}
			var saved podcastJob
			for _, row := range rows {
				if row.ID == j.ID {
					saved = row
				}
			}
			if saved.Summary == nil || saved.Summary.ErrorCode != "summary_invalid_output" || !saved.SummaryWork.Attempted || len(saved.SummaryWork.Steps) != 0 || calls.Load() != 1 {
				t.Fatal("wrong terminal/attempt boundary")
			}
			b, _ := json.Marshal(saved.SummaryWork.Responses[0])
			var receipt map[string]any
			json.Unmarshal(b, &receipt)
			if _, exists := receipt["retention"]; exists {
				t.Fatal("raw retention feature still present in receipt")
			}
			metadataKeys := map[string]bool{"step": true, "stage": true, "model": true, "received_at": true, "output_digest": true, "output_bytes": true, "reason": true, "citation": true}
			for key := range receipt {
				if !metadataKeys[key] {
					t.Fatal("unexpected response metadata field", key)
				}
			}
			if receipt["output_digest"] != learningDigest(output) || receipt["output_bytes"] != float64(len(output)) {
				t.Fatal("lost non-content completion evidence")
			}
			if reason != "schema" {
				citation, ok := receipt["citation"].(map[string]any)
				expectedID := float64(0)
				if reason == "segment_id" {
					expectedID = 999
				}
				if !ok || len(citation) != 2 || citation["reason"] != reason || citation["segment_id"] != expectedID || receipt["reason"] != "citation" {
					t.Fatal("wrong typed branch")
				}
			} else if receipt["citation"] != nil || receipt["reason"] != "schema" {
				t.Fatal("schema rejection mislabeled as citation")
			}
			if _, err := os.Lstat(filepath.Join(filepath.Dir(p.store.lock.path), "summary-rejections")); !os.IsNotExist(err) {
				t.Fatal("rejected private response created a sidecar directory", err)
			}
			// Inspect every durable fixture file, including encoded payloads.
			if err := filepath.WalkDir(filepath.Dir(p.store.lock.path), func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					return nil
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				for _, forbidden := range []string{output, base64.StdEncoding.EncodeToString([]byte(output)), "NOT IN SOURCE"} {
					if strings.Contains(string(raw), forbidden) {
						t.Error("rejected provider content persisted")
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			p.cfg.podcastSummaryHTTP(w, httptest.NewRequest("GET", "/", nil), j.Owner, j.ID)
			if strings.Contains(w.Body.String(), "retention") || strings.Contains(w.Body.String(), "NOT IN SOURCE") || strings.Contains(w.Body.String(), "output_digest") || strings.Contains(w.Body.String(), "quote_not_verbatim") || strings.Contains(w.Body.String(), "segment_id") {
				t.Fatal("private forensic payload leaked")
			}
			before, _ := os.ReadFile(p.store.lock.path)
			p.store, err = openPodcastStore(p.store.lock.path)
			if err != nil {
				t.Fatal(err)
			}
			if err = p.store.recoverInterrupted(time.Now()); err != nil {
				t.Fatal(err)
			}
			claimed, err := p.store.claim(time.Now())
			if err != nil || claimed.ID != "" {
				t.Fatal("terminal rejection reclaimed")
			}
			after, _ := os.ReadFile(p.store.lock.path)
			if string(before) != string(after) || calls.Load() != 1 {
				t.Fatal("receipt/checkpoint changed or auto AI")
			}
		})
	}
}
