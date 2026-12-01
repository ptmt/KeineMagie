package main

import (
	"context"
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

func TestSummaryRejectRetentionIsolationAndBounds(t *testing.T) {
	for _, mode := range []string{"foreign_owner", "stale_claim", "changed_source", "directory_symlink", "owner_capacity", "maximum_output"} {
		t.Run(mode, func(t *testing.T) {
			p, j, calls := summaryWorkerFixture(t)
			input := map[string]any{"segments": []podcastTranslationItem{{ID: 0, Text: j.Segments[0].Text}}}
			receipt := podcastSummaryResponse{ReceivedAt: time.Now(), Reason: "schema"}
			output := "synthetic"
			switch mode {
			case "foreign_owner":
				j.Owner = "foreign synthetic owner"
			case "stale_claim":
				j.Claim = "stale synthetic claim"
			case "changed_source":
				j.Segments[0].Text = "changed synthetic source"
			case "directory_symlink":
				if err := os.Symlink(t.TempDir(), p.store.summaryRejectionDir()); err != nil {
					t.Fatal(err)
				}
			case "owner_capacity":
				for i := 0; i < 8; i++ {
					receipt.Step = i
					if err := p.store.retainSummaryRejection(j, receipt, input, output); err != nil {
						t.Fatal(err)
					}
				}
				if err := p.store.summaryRejectionReady(j.Owner); err == nil {
					t.Fatal("full owner evidence capacity admitted")
				}
				receipt.Step = 8
			case "maximum_output":
				output = strings.Repeat("\x00", 65536)
			}
			receipt.OutputDigest = learningDigest(output)
			receipt.OutputBytes = len(output)
			err := p.store.retainSummaryRejection(j, receipt, input, output)
			if mode != "maximum_output" {
				if err == nil {
					t.Fatal("unsafe retention accepted")
				}
				if *calls != 0 {
					t.Fatal("retention used provider")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			files, _ := os.ReadDir(p.store.summaryRejectionDir())
			if len(files) != 1 {
				t.Fatal("missing complete output")
			}
			b, err := os.ReadFile(filepath.Join(p.store.summaryRejectionDir(), files[0].Name()))
			if err != nil {
				t.Fatal(err)
			}
			var evidence summaryRejectedOutput
			if json.Unmarshal(b, &evidence) != nil || string(evidence.Output) != output || evidence.Receipt.OutputDigest != learningDigest(output) || len(b) > summaryRejectionMaxBytes {
				t.Fatal("maximum supported text lost or truncated")
			}
			if *calls != 0 {
				t.Fatal("retention used provider")
			}
		})
	}
}

func TestSummaryRejectStorageLostAfterDispatchKeepsReceipt(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.Segments[0].Text = "Synthetic text without the returned quote"
	if err := p.store.update(j); err != nil {
		t.Fatal(err)
	}
	original := p.cfg.provider.client.Transport
	p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		response, err := original.RoundTrip(r)
		if r.URL.Path != "/v1/models" {
			if e := os.Remove(p.store.summaryRejectionDir()); e != nil {
				t.Error(e)
			}
			if e := os.WriteFile(p.store.summaryRejectionDir(), []byte("synthetic post-dispatch storage fault"), 0600); e != nil {
				t.Error(e)
			}
		}
		return response, err
	})
	p.process(context.Background(), j)
	rows, err := p.store.list(j.Owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == j.ID {
			work := row.SummaryWork
			if *calls != 1 || !work.Attempted || len(work.Steps) != 0 || len(work.Responses) != 1 || work.Responses[0].Retention != "failed" || work.Responses[0].Citation.Reason != "quote_not_verbatim" {
				t.Fatal("lost conservative receipt on evidence storage failure")
			}
			if row.Summary.ErrorCode != "summary_invalid_output" {
				t.Fatal("completed invalid output became transport unknown")
			}
			before, _ := os.ReadFile(p.store.lock.path)
			if err := p.store.recoverInterrupted(time.Now()); err != nil {
				t.Fatal(err)
			}
			claimed, err := p.store.claim(time.Now())
			if err != nil || claimed.ID != "" {
				t.Fatal("storage failure authorized dispatch")
			}
			after, _ := os.ReadFile(p.store.lock.path)
			if string(before) != string(after) || *calls != 1 {
				t.Fatal("receipt changed or provider retried")
			}
			return
		}
	}
	t.Fatal("missing job")
}

func TestSummaryRejectStorageUnavailableDoesNotSend(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	if err := os.WriteFile(p.store.summaryRejectionDir(), []byte("synthetic filesystem obstruction"), 0600); err != nil {
		t.Fatal(err)
	}
	p.process(context.Background(), j)
	rows, err := p.store.list(j.Owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == j.ID {
			if *calls != 0 || row.Summary.ErrorCode != "summary_storage_unavailable" || row.SummaryWork.Attempted {
				t.Fatalf("unsafe send without available reject storage: calls=%d code=%s attempted=%t", *calls, row.Summary.ErrorCode, row.SummaryWork.Attempted)
			}
			return
		}
	}
	t.Fatal("job missing")
}

func TestSummaryRejectRetentionWithoutRecognitionWorker(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	if err := p.store.retainSummaryRejection(j, podcastSummaryResponse{ReceivedAt: time.Now().Add(-8 * 24 * time.Hour)}, map[string]any{"segments": []podcastTranslationItem{{ID: 0, Text: j.Segments[0].Text}}}, "synthetic"); err != nil {
		t.Fatal(err)
	}
	p.cfg.lifecycle = newAdmissionLifecycle()
	p.cfg.lifecycle.start(func() { p.cfg.runRetention() })
	defer func() {
		p.cfg.lifecycle.fence()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := p.cfg.lifecycle.wait(ctx); err != nil {
			t.Fatal(err)
		}
	}()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		files, _ := os.ReadDir(p.store.summaryRejectionDir())
		if len(files) == 0 {
			if *calls != 0 {
				t.Fatal("maintenance invoked AI")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expired private output retained when recognition worker is absent")
}

func TestSummaryRejectExpiryAndOwnerRemoval(t *testing.T) {
	for _, mode := range []string{"expiry", "owner_removed"} {
		t.Run(mode, func(t *testing.T) {
			p, j, _ := summaryWorkerFixture(t)
			receipt := podcastSummaryResponse{ReceivedAt: time.Now(), Reason: "schema", OutputDigest: learningDigest("synthetic"), OutputBytes: 9}
			if mode == "expiry" {
				receipt.ReceivedAt = time.Now().Add(-8 * 24 * time.Hour)
			}
			if err := p.store.retainSummaryRejection(j, receipt, map[string]any{"segments": []podcastTranslationItem{{ID: 0, Text: j.Segments[0].Text}}}, "synthetic"); err != nil {
				t.Fatal(err)
			}
			if mode == "owner_removed" {
				if err := p.store.lock.locked(func() error {
					d, e := p.store.read()
					if e != nil {
						return e
					}
					d.Jobs = []podcastStoredJob{}
					return p.store.write(d)
				}); err != nil {
					t.Fatal(err)
				}
			}
			// Production minute maintenance, independent of recognition readiness.
			if err := p.cfg.summarySweepExpired(time.Now()); err != nil {
				t.Fatal(err)
			}
			files, err := os.ReadDir(p.store.summaryRejectionDir())
			if err != nil || len(files) != 0 {
				t.Fatalf("private rejected output outlived policy: files=%d err=%v", len(files), err)
			}
		})
	}
}

// Real loopback HTTP + production request/SSE/validator. All text is synthetic.
func TestSummaryRejectRetentionHTTP(t *testing.T) {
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
			if receipt["retention"] != "saved" {
				t.Fatalf("completed rejected text lost; retention=%v", receipt["retention"])
			}
			if reason != "schema" {
				if receipt["citation"].(map[string]any)["reason"] != reason {
					t.Fatal("wrong typed branch")
				}
			}
			files, err := os.ReadDir(filepath.Join(filepath.Dir(p.store.lock.path), "summary-rejections"))
			if err != nil || len(files) != 1 {
				t.Fatal("missing private retained response", err)
			}
			path := filepath.Join(filepath.Dir(p.store.lock.path), "summary-rejections", files[0].Name())
			info, _ := os.Stat(path)
			dir, _ := os.Stat(filepath.Dir(path))
			if info.Mode().Perm() != 0600 || dir.Mode().Perm() != 0700 {
				t.Fatal("unsafe private modes")
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var retained struct {
				Output         []byte    `json:"output"`
				ExpiresAt      time.Time `json:"expires_at"`
				TranscriptHash string    `json:"transcript_hash"`
			}
			if json.Unmarshal(raw, &retained) != nil || string(retained.Output) != output || retained.ExpiresAt.IsZero() || retained.TranscriptHash != podcastTranscriptHash(j) {
				t.Fatal("incomplete exact response/context retention")
			}
			w := httptest.NewRecorder()
			p.cfg.podcastSummaryHTTP(w, httptest.NewRequest("GET", "/", nil), j.Owner, j.ID)
			if strings.Contains(w.Body.String(), "retention") || strings.Contains(w.Body.String(), "NOT IN SOURCE") || strings.Contains(w.Body.String(), "output_digest") {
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
