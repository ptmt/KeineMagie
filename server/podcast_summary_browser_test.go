package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in local-only browser fixture. Authentication is synthetic, while summary
// admission, persistence, planning, validation, claim and worker are production.
// Never connects to an external provider or reads production data/credentials.
func TestSummaryRepeatableBrowserFixture(t *testing.T) {
	ready := os.Getenv("SUMMARY_REPEATABLE_BROWSER_READY")
	if ready == "" {
		t.Skip("opt-in browser fixture")
	}
	p, j, calls := summaryConsumedFixture(t)
	source, history := learningDigest(j.Segments), learningDigest(j.SummaryWork)
	original := p.cfg.provider.client.Transport
	p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return original.RoundTrip(r)
		}
		*calls++
		var req struct {
			Instructions string `json:"instructions"`
			Input        []struct {
				Content string `json:"content"`
			} `json:"input"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Instructions != podcastSummaryInstructions {
			t.Error("non-summary dispatch")
			return nil, io.ErrUnexpectedEOF
		}
		var input struct {
			Segments []podcastTranslationItem `json:"segments"`
			Children []learningResult         `json:"child_summaries"`
		}
		if len(req.Input) != 1 || json.Unmarshal([]byte(req.Input[0].Content), &input) != nil {
			t.Error("bad input")
			return nil, io.ErrUnexpectedEOF
		}
		id := 0
		if len(input.Segments) > 0 {
			id = input.Segments[0].ID
		} else {
			id = input.Children[0].Narrative[0].Citations[0].SegmentID
		}
		text := summarySyntheticText(id)
		if *calls == 1 {
			text = strings.ReplaceAll(text, "lernen gemeinsam", "not present in source")
		}
		b, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": text}}}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\n"))}, nil
	})
	done := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/v1/learning/episodes/"+j.ID+"/summary" {
			p.cfg.podcastSummaryHTTP(w, r, j.Owner, j.ID)
			return
		}
		if r.Method != "GET" {
			http.Error(w, "fixture denies mutation", 405)
			return
		}
		rows, e := p.store.list(j.Owner)
		if e != nil {
			http.Error(w, "fixture store", 500)
			return
		}
		var row podcastJob
		for _, v := range rows {
			if v.ID == j.ID {
				row = v
			}
		}
		row.Title = "Synthetic retry acceptance"
		switch {
		case path == "/v1/web/config":
			writeJSON(w, 200, map[string]any{"apple_available": true})
		case path == "/v1/web/session":
			writeJSON(w, 200, map[string]any{"user": map[string]any{"id": j.Owner}, "csrf_token": "synthetic-only", "provider": map[string]any{"connected": true, "selected_model": "synthetic"}})
		case path == "/v1/podcasts":
			row.Segments = nil
			writeJSON(w, 200, map[string]any{"items": []podcastJob{row}, "worker_available": true})
		case path == "/v1/podcasts/"+j.ID || strings.HasPrefix(path, "/v1/podcasts/episodes/"):
			writeJSON(w, 200, row)
		case strings.HasSuffix(path, "/analysis"):
			writeJSON(w, 200, map[string]any{"state": "pending"})
		case strings.Contains(path, "/profiles/"):
			writeJSON(w, 200, map[string]any{"cefr": "unknown"})
		default:
			writeJSON(w, 200, map[string]any{"items": []any{}})
		}
	})
	mux.HandleFunc("/__fixture/process", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method", 405)
			return
		}
		claimed, e := p.store.claim(time.Now())
		if e != nil || claimed.ID == "" {
			http.Error(w, "no explicit admission", 409)
			return
		}
		p.process(context.Background(), claimed)
		// Reopen before exposing the saved result: not a transient UI projection.
		if _, e = openPodcastStore(p.store.lock.path); e != nil {
			http.Error(w, "reopen", 500)
			return
		}
		writeJSON(w, 200, map[string]any{"synthetic_calls": *calls})
	})
	mux.HandleFunc("/__fixture/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method", 405)
			return
		}
		done <- struct{}{}
		writeJSON(w, 200, map[string]any{"stopped": true})
	})
	mux.HandleFunc("/podcasts/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join("..", "web", "index.html"))
	})
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join("..", "web"))))
	server := httptest.NewServer(mux)
	defer server.Close()
	b, _ := json.Marshal(map[string]string{"url": server.URL, "job_id": j.ID})
	if e := os.WriteFile(ready, b, 0600); e != nil {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-time.After(120 * time.Second):
		t.Fatal("browser fixture timeout")
	}
	rows, e := p.store.list(j.Owner)
	if e != nil {
		t.Fatal(e)
	}
	var row podcastJob
	for _, v := range rows {
		if v.ID == j.ID {
			row = v
		}
	}
	if *calls != 13 || row.Summary.State != "completed" || len(row.SummaryWork.Steps) != 12 || learningDigest(row.Segments) != source || !row.TranslationPending || row.SummaryWork.Recovery == nil || row.SummaryWork.Recovery.PreviousWork.Recovery == nil || learningDigest(row.SummaryWork.Recovery.PreviousWork.Recovery.PreviousWork) != history {
		t.Fatal("browser did not preserve history and finish two explicit bounded attempts")
	}
	t.Log("synthetic browser: 2 new consent attempts, 13 summary calls, 0 translation calls, 1848 source/translations hash unchanged, original consumed history unchanged, 12 saved steps")
}
