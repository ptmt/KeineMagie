package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func summaryWorkerFixture(t *testing.T) (*podcastService, podcastJob, *int) {
	t.Helper()
	cfg, _, token, _, _ := learningFixture(t)
	s, err := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	session, _ := cfg.auth.store.lookup(token, time.Now())
	cfg.provider.key = make([]byte, 32)
	if err = cfg.provider.save(session.UserID, providerCredential{AccessToken: "synthetic", Expires: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	calls := new(int)
	cfg.provider.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"models":[{"slug":"gpt-4o","visibility":"list"}]}`)), Header: http.Header{}}, nil
		}
		*calls++
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		instructions, _ := req["instructions"].(string)
		if !strings.Contains(instructions, "parentheses") || !strings.Contains(instructions, "summary only") {
			t.Error("not a concise original-phrase summary prompt")
		}
		result := `{"narrative":[{"text":"Учимся вместе (lernen gemeinsam).","citations":[{"segment_id":0,"quote":"lernen gemeinsam"}]}],"topics":[{"title":"Учёба","key_points":[{"text":"Совместное обучение.","citations":[{"segment_id":0,"quote":"lernen gemeinsam"}]}]}],"recommendations":[]}`
		if instructions == summaryEvidenceInstructions || instructions == summaryEvidenceInstructionsV2 {
			result = summarySyntheticForContent(t, req["input"].([]any)[0].(map[string]any)["content"].(string))
		}
		b, _ := json.Marshal(map[string]any{"type": "response.completed", "response": map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": result}}}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: " + string(b) + "\n\n")), Header: http.Header{}}, nil
	})}
	_, err = s.episode(session.UserID, "https://example.com/summary.mp3", "de", "", "", "", time.Now(), false, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.claim(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	j.State = "translating"
	j.Segments = []podcastSegment{{Start: 2, End: 9, Text: "Wir lernen gemeinsam.", Translation: "Учимся вместе."}}
	if err = s.update(j); err != nil {
		t.Fatal(err)
	}
	return &podcastService{cfg: cfg, store: s}, j, calls
}

func TestImportWorkerCreatesSummaryOnce(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	p.process(context.Background(), j)
	jobs, err := p.store.list(j.Owner)
	if err != nil {
		t.Fatal(err)
	}
	var saved podcastJob
	for _, v := range jobs {
		if v.ID == j.ID {
			saved = v
		}
	}
	if saved.State != "completed" || saved.Summary == nil || saved.Summary.State != "completed" || saved.Summary.Result == nil || *calls != 1 {
		t.Fatalf("summary not generated: job=%s summary=%+v calls=%d", saved.State, saved.Summary, *calls)
	}
	p.process(context.Background(), saved)
	if *calls != 1 {
		t.Fatal("completed replay spent", *calls)
	}
	if saved.Summary.Result.Narrative[0].Citations[0].Start != 2 {
		t.Fatal("source timestamps lost")
	}
}

func TestSummaryAmbiguousRestartDoesNotSend(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.SummaryWork = &podcastSummaryWork{Attempted: true, Steps: []learningResult{}}
	if err := p.store.update(j); err != nil {
		t.Fatal(err)
	}
	reopened, err := openPodcastStore(p.store.lock.path)
	if err != nil {
		t.Fatal(err)
	}
	p.store = reopened
	if err = p.store.recoverInterrupted(time.Now()); err != nil {
		t.Fatal(err)
	}
	claimed, err := p.store.claim(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if claimed.ID != "" {
		p.process(context.Background(), claimed)
	}
	jobs, _ := p.store.list(j.Owner)
	found := false
	for _, saved := range jobs {
		if saved.ID == j.ID {
			found = true
			if saved.Summary.State != "attention" || saved.Summary.ErrorCode != "summary_outcome_unknown" || saved.SummaryWork == nil || !saved.SummaryWork.Attempted {
				t.Fatal("uncertain attempt lost")
			}
		}
	}
	if !found {
		t.Fatal("missing original job")
	}
	if *calls != 0 {
		t.Fatal("blind paid replay", *calls)
	}
}

func TestSummaryCancellationFencesPublication(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	transport := p.cfg.provider.client.Transport
	p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		response, err := transport.RoundTrip(r)
		if r.URL.Path != "/v1/models" {
			if _, e := p.store.mutate(j.Owner, j.ID, "cancel", time.Now()); e != nil {
				t.Fatal(e)
			}
		}
		return response, err
	})
	p.process(context.Background(), j)
	jobs, _ := p.store.list(j.Owner)
	for _, saved := range jobs {
		if saved.ID == j.ID && (saved.State != "canceled" || saved.Summary.Result != nil) {
			t.Fatal("published after cancel")
		}
	}
	if *calls != 1 {
		t.Fatal(*calls)
	}
}

func TestSummaryManualQueueIsExplicitAndOwnerScoped(t *testing.T) {
	_, h, token, other, j := learningFixture(t)
	path := "/v1/learning/episodes/" + j.ID + "/summary"
	if w := authCall(h, "GET", path, "", token); w.Code != 200 {
		t.Fatalf("read %d", w.Code)
	}
	if w := authCall(h, "POST", path, `{}`, other); w.Code != 404 {
		t.Fatalf("owner %d", w.Code)
	}
	if w := authCall(h, "POST", path, `{}`, token); w.Code != 202 {
		t.Fatalf("queue %d %s", w.Code, w.Body.String())
	}
	if w := authCall(h, "POST", path, `{}`, token); w.Code != 202 {
		t.Fatalf("replay %d", w.Code)
	}
	w := authCall(h, "GET", "/v1/podcasts/"+j.ID, "", token)
	if !strings.Contains(w.Body.String(), `"summary":{"state":"pending"`) {
		t.Fatal("missing retained intent", w.Body.String())
	}
}

func TestSummaryPlanAndReductionProvenance(t *testing.T) {
	j := podcastJob{State: "completed"}
	for i := 0; i < 1848; i++ {
		j.Segments = append(j.Segments, podcastSegment{Text: "Hallo Welt."})
	}
	full, _, err := learningPlan(j)
	if err != nil {
		t.Fatal(err)
	}
	minimal, _, err := learningPlanBounded(j, 512)
	if err != nil {
		t.Fatal(err)
	}
	if len(full) != 44 || len(minimal) >= len(full) {
		t.Fatalf("plans full=%d minimal=%d", len(full), len(minimal))
	}
	covered := map[int]bool{}
	for _, s := range minimal {
		for _, id := range s.IDs {
			if covered[id] {
				t.Fatal("duplicate source")
			}
			covered[id] = true
		}
	}
	if len(covered) != 1848 {
		t.Fatal("missing source", len(covered))
	}
	child := learningResult{Narrative: []learningPoint{{Text: "A", Citations: []learningCitation{{SegmentID: 0, Quote: "Hallo"}}}}}
	bad := learningResult{Narrative: []learningPoint{{Text: "B", Citations: []learningCitation{{SegmentID: 0, Quote: "Welt"}}}}}
	if summaryChildCitations(bad, []learningResult{child}) {
		t.Fatal("reduction invented a child quote")
	}
	if !summaryChildCitations(child, []learningResult{child}) {
		t.Fatal("lost exact citation")
	}
}

func TestSummarySourceChangeAndCanceledClaimNeverSend(t *testing.T) {
	for _, mode := range []string{"source", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			p, j, calls := summaryWorkerFixture(t)
			if mode == "source" {
				j.Summary.TranscriptHash = "different-source"
			} else {
				if _, err := p.store.mutate(j.Owner, j.ID, "cancel", time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			p.process(context.Background(), j)
			if *calls != 0 {
				t.Fatal("sent beyond source/claim fence")
			}
		})
	}
}

func TestSummaryContinuationDoesNotRequireNewImportBudget(t *testing.T) {
	cfg, h, token, _, j := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	if err := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		d.Budgets[sessionHash(j.Owner)] = podcastBudget{Day: time.Now().UTC().Format("2006-01-02"), Attempts: 4}
		return s.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	w := authCall(h, "POST", "/v1/learning/episodes/"+j.ID+"/summary", `{}`, token)
	if w.Code != 202 {
		t.Fatalf("existing summary incorrectly blocked by import budget: %d", w.Code)
	}
}

func TestSummaryRealHTTPImportToReadback(t *testing.T) {
	p, fixture, calls := summaryWorkerFixture(t)
	token, session, err := p.cfg.auth.store.create("learner", time.Now())
	if err != nil || session.UserID != fixture.Owner {
		t.Fatal("fixture owner", err)
	}
	sub, err := p.store.saveSubscription(fixture.Owner, "", podcastDiscovery{URL: "https://example.com/feed", Episodes: []podcastEpisode{{ID: "explicit", URL: "https://example.com/explicit.mp3"}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	p.remote = &podcastRemote{endpoint: "http://synthetic.invalid", http: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"version":1,"ready":true,"capacity":1}`)), Header: http.Header{}}, nil
	})}}
	p.running.Store(true)
	srv := httptest.NewServer(p.lifecycle().wrap(http.HandlerFunc(p.handle)))
	defer srv.Close()
	call := func(method, path, body string) (int, podcastJob) {
		t.Helper()
		r, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		resp, e := srv.Client().Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		var j podcastJob
		json.NewDecoder(resp.Body).Decode(&j)
		return resp.StatusCode, j
	}
	if code, _ := call("GET", "/v1/podcasts/subscriptions", ""); code != 200 {
		t.Fatal(code)
	}
	if *calls != 0 {
		t.Fatal("subscription read generated")
	}
	body, _ := json.Marshal(map[string]string{"feed_id": sub.ID, "episode_id": "explicit", "source_language": "de"})
	code, created := call("POST", "/v1/podcasts", string(body))
	if code != 202 || created.Summary == nil {
		t.Fatal("import missing intent", code)
	}
	claimed, err := p.store.claim(time.Now())
	if err != nil || claimed.ID != created.ID {
		t.Fatal("claim", err)
	}
	// Synthetic completed ASR/translation checkpoint, production worker and HTTP state.
	claimed.State = "translating"
	claimed.Segments = fixture.Segments
	if err = p.store.update(claimed); err != nil {
		t.Fatal(err)
	}
	p.process(context.Background(), claimed)
	code, saved := call("GET", "/v1/podcasts/"+created.ID, "")
	if code != 200 || saved.Summary == nil || saved.Summary.State != "completed" || *calls != 1 {
		t.Fatal("summary readback", code, *calls)
	}
	_, replay := call("POST", "/v1/podcasts", string(body))
	if replay.ID != created.ID || *calls != 1 {
		t.Fatal("replay spent")
	}
	code, _ = call("GET", "/v1/podcasts/"+created.ID, "")
	if code != 200 || *calls != 1 {
		t.Fatal("view spent")
	}
}

func TestExplicitImportPersistsSummaryIntent(t *testing.T) {
	s, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Production explicit-import admission is the only non-nil callback path.
	j, err := s.episode("owner", "https://example.com/a.mp3", "de", "", "", "", time.Now(), false, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := openPodcastStore(s.lock.path)
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := reopened.list("owner")
	if err != nil || len(jobs) != 1 {
		t.Fatal(err)
	}
	b, _ := json.Marshal(jobs[0])
	var body map[string]any
	json.Unmarshal(b, &body)
	if body["summary"] == nil {
		t.Fatal("explicit import lost durable summary intent")
	}
	replay, err := reopened.episode("owner", j.URL, "de", "", "", "", time.Now(), false, func() error { t.Fatal("replay admitted"); return nil })
	if err != nil || replay.ID != j.ID {
		t.Fatal("identity changed", err)
	}
	legacy, err := s.create("other", "https://example.com/legacy.mp3", "de", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(legacy)
	json.Unmarshal(b, &body)
	var old map[string]any
	json.Unmarshal(b, &old)
	if old["summary"] != nil {
		t.Fatal("implicit/legacy creation authorized summary")
	}
}
