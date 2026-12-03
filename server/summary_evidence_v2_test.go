package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// Synthetic transport assertions establish compatibility, not prose quality.
func TestSummaryEvidenceV2FreshAndV1Resume(t *testing.T) {
	for _, version := range []string{"summary-evidence-v1", "summary-evidence-v2"} {
		t.Run(version, func(t *testing.T) {
			p, j, _ := summaryWorkerFixture(t)
			j.Segments = nil
			j.Summary = &podcastSummary{State: "pending"}
			for n := 0; n < 767; n++ {
				j.Segments = append(j.Segments, podcastSegment{Start: float64(n), End: float64(n + 1), Text: fmt.Sprintf("%04d", n) + strings.Repeat("a", 46), Translation: "translated"})
			}
			plan, _, err := learningPlanBounded(j, 512)
			if err != nil || len(plan) != 6 {
				t.Fatalf("plan=%v err=%v", plan, err)
			}
			for i, want := range []int{240, 240, 240, 47} {
				if len(plan[i].IDs) != want || plan[i].IDs[0] != i*240 || plan[i].IDs[want-1] != i*240+want-1 {
					t.Fatal("leaf shape", i)
				}
			}
			if !reflect.DeepEqual(plan[4].Children, []int{0, 1, 2}) || !reflect.DeepEqual(plan[5].Children, []int{4, 3}) {
				t.Fatal("reduction shape")
			}
			if fmt.Sprintf("%x", sha256.Sum256([]byte(summaryEvidenceInstructions))) != "7b1ed358f88bcdd08f6b5f7afbba5bb84cc0b4ef629b2f83ab91b9b7e9e852cb" {
				t.Fatal("v1 prompt changed")
			}
			oldHash := learningDigest([]any{"summary-evidence-v1", summaryEvidenceInstructions, "contiguous-runes-500-whitespace-after-250", plan, j.Owner, j.ID, podcastTranscriptHash(j)})
			savedPrefix := ""
			start := 0
			if version == "summary-evidence-v1" {
				j.SummaryWork = &podcastSummaryWork{Contract: version, ContextHash: oldHash, Steps: []learningResult{}}
				ev, _ := summaryEvidenceForStep(j, plan[0], nil)
				result, e := summaryDecodeEvidence(evidenceTestWire(t, j, ev), j, ev, nil)
				if e != nil {
					t.Fatal(e)
				}
				j.SummaryWork.Steps = append(j.SummaryWork.Steps, result)
				b, _ := json.Marshal(podcastStoredJob{podcastJob: j, Owner: j.Owner, Claim: j.Claim, Lease: j.Lease, SummaryWork: j.SummaryWork})
				var restored podcastStoredJob
				if e = json.Unmarshal(b, &restored); e != nil {
					t.Fatal(e)
				}
				j = storedPodcast(restored)
				savedPrefix = learningDigest(j.SummaryWork.Steps[0])
				start = 1
				if summaryEvidenceContext(j) != oldHash || !podcastSummaryStepsValid(j, plan) {
					t.Fatal("v1 saved context/checkpoint rejected")
				}
			} else {
				j.SummaryWork = newSummaryEvidenceWork(j)
				if j.SummaryWork.Contract != version {
					t.Fatalf("fresh contract=%s want=%s", j.SummaryWork.Contract, version)
				}
				if j.SummaryWork.ContextHash == oldHash || j.SummaryWork.ContextHash != summaryEvidenceContext(j) {
					t.Fatal("v2 context must bind new instructions")
				}
			}
			calls, maxBody := 0, 0
			p.cfg.provider.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/v1/models" {
					return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"models":[{"slug":"gpt-4o","visibility":"list"}]}`))}, nil
				}
				body, e := io.ReadAll(r.Body)
				if e != nil {
					t.Fatal(e)
				}
				if len(body) > maxBody {
					maxBody = len(body)
				}
				if len(body) > 300000 {
					t.Fatal("complete request exceeds bound")
				}
				var req struct {
					Instructions string `json:"instructions"`
					Store        bool   `json:"store"`
					Input        []struct {
						Content string `json:"content"`
					} `json:"input"`
				}
				if e = json.Unmarshal(body, &req); e != nil || len(req.Input) != 1 || req.Store {
					t.Fatal("request", e)
				}
				var input struct {
					Contract string            `json:"contract"`
					Context  string            `json:"context_hash"`
					Evidence []summaryEvidence `json:"evidence"`
				}
				if e = json.Unmarshal([]byte(req.Input[0].Content), &input); e != nil || input.Contract != version || input.Context != j.SummaryWork.ContextHash {
					t.Fatal("input contract/context", e)
				}
				if version == "summary-evidence-v1" {
					if req.Instructions != summaryEvidenceInstructions {
						t.Fatal("v1 instructions changed")
					}
				} else {
					for _, term := range []string{"ONE episode", "chunk", "ONE global synopsis", "narrative", "topics", "logical", "source order", "introductions", "conclusions", "Do not repeat the synopsis", "unique substantive facts", "exact selected evidence", "stage=leaf", "stage=reduction", "scope=partial", "scope=episode", "including when stage=leaf", "never from selected citations or input length"} {
						if !strings.Contains(req.Instructions, term) {
							t.Errorf("v2 instructions missing %q", term)
						}
					}
					expected := learningDigest([]any{version, req.Instructions, "contiguous-runes-500-whitespace-after-250", plan, j.Owner, j.ID, podcastTranscriptHash(j)})
					if input.Context != expected {
						t.Fatal("v2 context does not fence actual instructions")
					}
				}
				step := plan[start+calls]
				expectedStage, expectedScope := "leaf", "partial"
				if len(step.Children) > 0 {
					expectedStage = "reduction"
				}
				if start+calls == len(plan)-1 {
					expectedScope = "episode"
				}
				summaryAssertDispatchScope(t, req.Input[0].Content, version, expectedStage, expectedScope)
				children := []learningResult{}
				for _, n := range step.Children {
					children = append(children, j.SummaryWork.Steps[n])
				}
				summaryCheckCompact(t, []byte(req.Input[0].Content), children)
				// Repetitive maximum-cardinality output must survive unchanged.
				result := ""
				for size := 1094; size > 0; size-- {
					result = summaryMaxWire(t, input.Context, input.Evidence, strings.Repeat("X", size), true)
					if len(result) <= 65536 {
						break
					}
				}
				calls++
				b, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": result}}}}}})
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\n"))}, nil
			})}
			if err = p.summarizeImport(context.Background(), &j); err != nil {
				t.Fatal(err)
			}
			if j.Summary.State != "completed" || calls != 6-start || len(j.SummaryWork.Steps) != 6 || len(j.SummaryWork.Responses) != calls || !podcastSummaryStepsValid(j, plan) {
				t.Fatalf("state=%s code=%s calls=%d steps=%d", j.Summary.State, j.Summary.ErrorCode, calls, len(j.SummaryWork.Steps))
			}
			if savedPrefix != "" && savedPrefix != learningDigest(j.SummaryWork.Steps[0]) {
				t.Fatal("v1 saved prose rewritten")
			}
			for i, receipt := range j.SummaryWork.Responses {
				expectedStage := "leaf"
				if i+start >= 4 {
					expectedStage = "reduction"
				}
				if receipt.Step != i+start || receipt.Stage != expectedStage || receipt.Reason != "valid" {
					t.Fatal("invalid response receipt", receipt)
				}
			}
			root := j.SummaryWork.Steps[5]
			if !reflect.DeepEqual(*j.Summary.Result, root) || len(root.Narrative) != 8 || len(root.Topics) != 8 || len(root.Topics[0].KeyPoints) != 6 {
				t.Fatal("root content dropped/deduplicated")
			}
			before := learningDigest(j.SummaryWork)
			if err = p.summarizeImport(context.Background(), &j); err != nil || calls != 6-start || before != learningDigest(j.SummaryWork) {
				t.Fatal("completed work changed or replayed", err)
			}
			t.Logf("segments=767 leaves=4 reductions=2 calls=%d maximum_complete_request_bytes=%d", calls, maxBody)
		})
	}
}

func summaryAssertDispatchScope(t *testing.T, content, version, stage, scope string) {
	t.Helper()
	var input map[string]json.RawMessage
	if err := json.Unmarshal([]byte(content), &input); err != nil {
		t.Fatal(err)
	}
	if version == summaryEvidenceVersion {
		// Freeze the complete legacy input field set, not just absence of scope.
		keys := map[string]bool{"contract": true, "context_hash": true, "source_language": true, "target_language": true, "evidence": true, "child_summaries": true, "child_text_encoding": true}
		if len(input) != len(keys) {
			t.Errorf("v1 input field count=%d want=%d", len(input), len(keys))
		}
		for key := range input {
			if !keys[key] {
				t.Errorf("unexpected v1 input field %q", key)
			}
		}
		return
	}
	for key, want := range map[string]string{"stage": stage, "scope": scope} {
		var got string
		if err := json.Unmarshal(input[key], &got); err != nil || got != want {
			t.Errorf("v2 %s=%q want=%q (decode: %v)", key, got, want, err)
		}
	}
}

func TestSummaryEvidenceSingleLeafDispatchScope(t *testing.T) {
	for _, version := range []string{summaryEvidenceVersion, summaryEvidenceVersionV2} {
		t.Run(version, func(t *testing.T) {
			p, j, calls := summaryWorkerFixture(t)
			j.Summary = &podcastSummary{State: "pending"}
			j.SummaryWork = &podcastSummaryWork{Contract: version, Steps: []learningResult{}}
			j.SummaryWork.ContextHash = summaryEvidenceContext(j)
			plan, _, err := learningPlanBounded(j, 512)
			if err != nil || len(plan) != 1 || len(plan[0].Children) != 0 {
				t.Fatalf("single leaf plan=%v err=%v", plan, err)
			}
			transport := p.cfg.provider.client.Transport
			p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != "/v1/models" {
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Fatal(err)
					}
					var req struct {
						Input []struct{ Content string } `json:"input"`
					}
					if err := json.Unmarshal(body, &req); err != nil || len(req.Input) != 1 {
						t.Fatalf("request decode: %v", err)
					}
					summaryAssertDispatchScope(t, req.Input[0].Content, version, "leaf", "episode")
					r.Body = io.NopCloser(strings.NewReader(string(body)))
				}
				return transport.RoundTrip(r)
			})
			if err := p.summarizeImport(context.Background(), &j); err != nil || j.Summary.State != "completed" || *calls != 1 {
				t.Fatalf("state=%s calls=%d err=%v", j.Summary.State, *calls, err)
			}
			before := learningDigest(j.SummaryWork)
			if err := p.summarizeImport(context.Background(), &j); err != nil || *calls != 1 || before != learningDigest(j.SummaryWork) {
				t.Fatal("completed work changed or replayed", err)
			}
		})
	}
}
