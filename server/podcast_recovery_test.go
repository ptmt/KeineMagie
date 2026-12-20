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

// Real loopback HTTP, synthetic credentials and transcript; never a paid peer.
func TestPodcastMappingRecoveryRetainsCheckpointAcrossRestart(t *testing.T) {
	for _, mode := range []string{"recover", "exhaust", "cancel", "uncertain", "rate", "funds", "server"} {
		t.Run(mode, func(t *testing.T) { podcastRecoveryHTTPScenario(t, mode) })
	}
}

func TestPodcast503RetryAfter(t *testing.T) {
	t.Setenv("TRANSLATION_MONTHLY_ATTEMPTS", "100")
	t.Setenv("PODCAST_AUTO_RETRY", "1")
	for _, mode := range []string{"server-delay", "server-long", "server-overflow", "server-date"} {
		t.Run(mode, func(t *testing.T) { podcastRecoveryHTTPScenario(t, mode) })
	}
}

func podcastRecoveryHTTPScenario(t *testing.T, mode string) {
	root := t.TempDir()
	t.Setenv("PROVIDER_KEY_FILE", filepath.Join(root, "key"))
	if err := os.WriteFile(filepath.Join(root, "key"), []byte(strings.Repeat("k", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	var first503 time.Time
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "responses") {
			io.WriteString(w, `{"models":[{"slug":"offered","display_name":"Synthetic","visibility":"list"}]}`)
			return
		}
		calls++
		raw, _ := io.ReadAll(r.Body)
		var request struct {
			Input []struct {
				Content string `json:"content"`
			} `json:"input"`
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			t.Error(err)
			return
		}
		var input struct {
			Segments []podcastTranslationItem `json:"segments"`
		}
		if err := json.Unmarshal([]byte(request.Input[0].Content), &input); err != nil {
			t.Error(err)
			return
		}
		for _, item := range input.Segments {
			if item.ID < 1816 {
				t.Errorf("retranslated checkpoint ID %d", item.ID)
			}
		}
		if calls == 1 && mode == "uncertain" {
			return
		}
		if calls == 1 && strings.HasPrefix(mode, "server") {
			switch mode {
			case "server-delay":
				first503 = time.Now()
				w.Header().Set("Retry-After", "3")
			case "server-date":
				w.Header().Set("Retry-After", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
			case "server-long":
				w.Header().Set("Retry-After", "601")
			case "server-overflow":
				w.Header().Set("Retry-After", strings.Repeat("9", 150))
			}
			w.WriteHeader(503)
			return
		}
		if calls == 2 && mode == "server-delay" && time.Since(first503) < 3*time.Second {
			t.Error("retried before provider delay elapsed")
		}
		if calls == 1 && (mode == "rate" || mode == "funds") {
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(429)
			code := "rate_limit_exceeded"
			if mode == "funds" {
				code = "insufficient_quota"
			}
			io.WriteString(w, `{"error":{"code":"`+code+`"}}`)
			return
		}
		if calls == 1 || (mode == "exhaust" && calls <= 4) {
			// Completed output with duplicate stable ID, not an uncertain timeout.
			out := `{"segments":[{"id":1816,"text":"a"},{"id":1816,"text":"b"}]}`
			event, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": out}}}}}})
			io.WriteString(w, "data: "+string(event)+"\n\n")
		} else {
			r.Body = io.NopCloser(strings.NewReader(string(raw)))
			io.WriteString(w, podcastFixtureTranslationSSE(r))
		}
	}))
	defer peer.Close()
	cfg := &serverConfig{authPath: filepath.Join(root, "auth.json"), historyPath: filepath.Join(root, "history.json"), httpClient: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		r.URL.Scheme = "http"
		r.URL.Host = strings.TrimPrefix(peer.URL, "http://")
		return http.DefaultTransport.RoundTrip(r)
	})}}
	if _, err := newHandler(cfg); err != nil {
		t.Fatal(err)
	}
	if err := cfg.provider.save("owner", providerCredential{AccessToken: "synthetic", Expires: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "podcasts", "jobs.json")
	s, err := openPodcastStore(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err = s.create("owner", "https://example.com/a.mp3", "de", now); err != nil {
		t.Fatal(err)
	}
	j, err := s.claim(now)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1848; i++ {
		segment := podcastSegment{Start: float64(i * 2), End: float64(i*2 + 1), Text: "synthetic"}
		if i < 1816 {
			segment.Translation = "saved"
		}
		j.Segments = append(j.Segments, segment)
	}
	j.State = "translating"
	if err = s.update(j); err != nil {
		t.Fatal(err)
	}
	p := &podcastService{cfg: cfg, store: s}
	p.process(context.Background(), j)
	jobs, err := s.list("owner")
	if err != nil {
		t.Fatal(err)
	}
	if mode == "server-delay" {
		if calls != 2 || jobs[0].State != "completed" || jobs[0].RecoveryAttempts != 1 {
			t.Fatal("expected one delayed retry", calls, jobs[0].State, jobs[0].RecoveryAttempts)
		}
		return
	}
	if mode == "uncertain" || strings.HasPrefix(mode, "server") || mode == "funds" {
		if jobs[0].State != "failed" || calls != 1 {
			t.Fatal("unsafe recovery", jobs[0].State, calls)
		}
		if mode != "funds" {
			if !jobs[0].TranslationPending || jobs[0].ErrorCode != "provider_outcome_uncertain" {
				t.Fatal("lost uncertainty")
			}
			if _, err := s.mutate("owner", jobs[0].ID, "retry", now); err == nil {
				t.Fatal("manual replay of uncertain paid request")
			}
		}
		return
	}
	if mode == "rate" && jobs[0].RecoveryAt.Before(now.Add(29*time.Second)) {
		t.Fatal("Retry-After ignored")
	}
	if jobs[0].State != "queued" || calls != 1 {
		t.Fatalf("completed invalid mapping must schedule bounded recovery, state=%s calls=%d", jobs[0].State, calls)
	}
	if mode == "cancel" {
		if _, err := s.mutate("other-owner", jobs[0].ID, "cancel", now); err == nil {
			t.Fatal("foreign mutation accepted")
		}
		if _, err := s.mutate("owner", jobs[0].ID, "cancel", now); err != nil {
			t.Fatal(err)
		}
		if err := s.update(j); err == nil {
			t.Fatal("late old worker overwrote cancel")
		}
		if next, err := s.claim(now.Add(time.Hour)); err != nil || next.ID != "" {
			t.Fatal("canceled retry claimed")
		}
		return
	}
	if j, err = s.claim(now); err != nil || j.ID != "" {
		t.Fatal("backoff was bypassed")
	}
	s, err = openPodcastStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.recoverInterrupted(now); err != nil {
		t.Fatal(err)
	}
	j, err = s.claim(now.Add(time.Hour))
	if err != nil || j.ID == "" {
		t.Fatal("scheduled retry lost on restart", err)
	}
	p.store = s
	p.process(context.Background(), j)
	jobs, err = s.list("owner")
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := 2
	if mode == "exhaust" {
		for calls < 4 {
			s, err = openPodcastStore(path)
			if err != nil {
				t.Fatal(err)
			}
			if err = s.recoverInterrupted(now); err != nil {
				t.Fatal(err)
			}
			j, err = s.claim(now.Add(time.Hour))
			if err != nil || j.ID == "" {
				t.Fatal("lost recovery budget", err)
			}
			p.store = s
			p.process(context.Background(), j)
		}
		jobs, _ = s.list("owner")
		if jobs[0].State != "failed" || jobs[0].RecoveryAttempts != 3 {
			t.Fatal("unbounded recovery")
		}
		if next, _ := s.claim(now.Add(24 * time.Hour)); next.ID != "" {
			t.Fatal("terminal job restarted")
		}
		if _, err = s.mutate("owner", jobs[0].ID, "retry", now); err != nil {
			t.Fatal(err)
		}
		if _, err = s.mutate("owner", jobs[0].ID, "retry", now); err == nil {
			t.Fatal("duplicate manual retry admitted")
		}
		j, err = s.claim(now.Add(time.Hour))
		if err != nil || j.RecoveryAttempts != 3 {
			t.Fatal("manual retry reset automatic budget")
		}
		p.process(context.Background(), j)
		jobs, _ = s.list("owner")
		wantCalls = 5
	}
	if jobs[0].State != "completed" || calls != wantCalls {
		t.Fatalf("state=%s calls=%d", jobs[0].State, calls)
	}
	quotaBytes, err := os.ReadFile(filepath.Join(cfg.provider.dir, "quotas", sessionHash("owner")+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var quota dailyTranslationQuota
	if err = json.Unmarshal(quotaBytes, &quota); err != nil {
		t.Fatal(err)
	}
	if quota.Attempts != calls {
		t.Fatalf("charged attempts %d != actual calls %d", quota.Attempts, calls)
	}
	for i, segment := range jobs[0].Segments {
		if segment.Translation == "" || (i < 1816 && segment.Translation != "saved") {
			t.Fatal("checkpoint changed", i)
		}
	}
}
