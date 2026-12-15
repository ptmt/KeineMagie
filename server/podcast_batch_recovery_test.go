package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func batchFixture(t *testing.T, canonical bool, subsequent ...int) (*podcastService, string, string, *[][]any) {
	return batchScenario(t, canonical, false, subsequent...)
}
func batchScenario(t *testing.T, canonical, fromStart bool, subsequent ...int) (*podcastService, string, string, *[][]any) {
	t.Helper()
	return batchFixtureWithSetup(t, canonical, fromStart, nil, subsequent...)
}
func batchFixtureWithSetup(t *testing.T, canonical, fromStart bool, setup func(*testing.T, *podcastJob), subsequent ...int) (*podcastService, string, string, *[][]any) {
	failAt := 1
	if fromStart {
		failAt = 15
	}
	root := t.TempDir()
	key := filepath.Join(root, "key")
	t.Setenv("PROVIDER_KEY_FILE", key)
	if err := os.WriteFile(key, []byte(strings.Repeat("k", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	var calls [][]any
	cfg := &serverConfig{authPath: filepath.Join(root, "auth.json"), historyPath: filepath.Join(root, "history.json"), httpClient: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"models":[{"slug":"offered","display_name":"Synthetic","visibility":"list"}]}`
		status := 200
		if strings.HasSuffix(r.URL.Path, "responses") {
			raw, _ := io.ReadAll(r.Body)
			var req struct{ Input []struct{ Content string } }
			if err := json.Unmarshal(raw, &req); err != nil {
				t.Fatal(err)
			}
			var payload struct{ Segments []podcastTranslationItem }
			if err := json.Unmarshal([]byte(req.Input[0].Content), &payload); err != nil {
				t.Fatal(err)
			}
			var ids []any
			for _, it := range payload.Segments {
				ids = append(ids, it.wireID())
			}
			calls = append(calls, ids)
			if len(calls) == failAt {
				status = 503
				body = "private-upstream-body"
			} else if len(calls) > failAt && len(calls)-failAt <= len(subsequent) {
				status = subsequent[len(calls)-failAt-1]
				body = ""
				if status == 200 {
					body = accountTranslationSSE(`{"segments":[]}`, true, "response.completed")
				} else if status == 429 {
					body = `{"error":{"code":"rate_limit_exceeded"}}`
				}
			} else {
				r.Body = io.NopCloser(strings.NewReader(string(raw)))
				body = podcastFixtureTranslationSSE(r)
			}
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	if _, err := newHandler(cfg); err != nil {
		t.Fatal(err)
	}
	token, session, err := cfg.auth.store.create("owner", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.provider.save(session.UserID, providerCredential{AccessToken: "synthetic", Expires: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	st, err := openPodcastStore(filepath.Join(root, "podcasts", "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err = st.create(session.UserID, "https://example.com/a.mp3", "de", now); err != nil {
		t.Fatal(err)
	}
	j, err := st.claim(now)
	if err != nil {
		t.Fatal(err)
	}
	if setup != nil {
		setup(t, &j)
		failAt = 0
	} else {
		for i := 0; i < 1244; i++ {
			text := fmt.Sprintf("Example %d.", i)
			// 13 full batches, then 45 × 66 runes force a boundary at 877.
			if i >= 832 && i <= 877 {
				text = strings.Repeat("ü", 65) + "."
			}
			j.Segments = append(j.Segments, podcastSegment{Start: float64(i * 2), End: float64(i*2 + 1), Text: text})
		}
		if canonical {
			j.SegmentationVersion = canonicalVersion
			if err := canonicalizePodcast(&j); err != nil {
				t.Fatal(err)
			}
		}
		if len(j.Segments) != 1244 {
			t.Fatal(len(j.Segments))
		}
		for i := 0; !fromStart && i < 877; i++ {
			j.Segments[i].Translation = "saved"
		}
		j.Summary = &podcastSummary{State: "completed"}
		j.Resume = &podcastResume{Complete: true}
		j.State = "translating"
	}
	if err = st.update(j); err != nil {
		t.Fatal(err)
	}
	p := &podcastService{cfg: cfg, store: st}
	if setup == nil {
		p.process(context.Background(), j)
	}
	p.remote = &podcastRemote{endpoint: "http://worker.invalid", http: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"version":1,"ready":true,"capacity":1}`))}, nil
	})}}
	p.running.Store(true)
	return p, token, session.UserID, &calls
}
func TestPodcastScopedRecovery(t *testing.T) {
	for _, canonical := range []bool{false, true} {
		t.Run(fmt.Sprint(canonical), func(t *testing.T) {
			p, token, owner, calls := batchScenario(t, canonical, true)
			jobs, err := p.store.list(owner)
			if err != nil {
				t.Fatal(err)
			}
			j := jobs[0]
			if len(*calls) != 15 || j.Segments[876].Translation == "" || j.Segments[877].Translation != "" || !j.TranslationPending || j.ErrorCode != "provider_outcome_uncertain" {
				t.Fatal(len(*calls), j.ErrorCode, j.Error)
			}
			b, _ := json.Marshal(j)
			if !strings.Contains(string(b), `"translation_recovery"`) || !strings.Contains(string(b), `"gateway"`) {
				t.Fatal("missing scoped recovery and gateway cause for 877/1244")
			}
			post := func(in batchRecoveryRequest, want int) {
				t.Helper()
				body, _ := json.Marshal(in)
				req := httptest.NewRequest("POST", "/v1/podcasts/"+j.ID+"/translation-recovery", strings.NewReader(string(body)))
				req.Header.Set("Authorization", "Bearer "+token)
				w := httptest.NewRecorder()
				p.handle(w, req)
				if w.Code != want {
					t.Fatalf("want %d got %d", want, w.Code)
				}
			}
			run := func() podcastJob {
				t.Helper()
				claimed, e := p.store.claim(time.Now())
				if e != nil || claimed.ID != j.ID {
					t.Fatal("not claimed", e)
				}
				p.process(context.Background(), claimed)
				p.store, e = openPodcastStore(p.store.lock.path)
				if e != nil {
					t.Fatal(e)
				}
				jobs, e := p.store.list(owner)
				if e != nil {
					t.Fatal(e)
				}
				return jobs[0]
			}
			v := j.TranslationRecovery
			in := batchRecoveryRequest{Action: "continue", Token: v.Token}
			post(in, 202)
			post(in, 409)
			mid := run()
			post(in, 409)
			if mid.TranslationRecovery == nil || mid.TranslationRecovery.ContinueBatches != 0 || len(*calls) != 20 || mid.Segments[877].Translation != "" || mid.Segments[941].Translation == "" {
				t.Fatal("wrong continuation", len(*calls), mid.State, mid.Error)
			}
			in = batchRecoveryRequest{Action: "retry", Token: mid.TranslationRecovery.Token, BatchID: mid.TranslationRecovery.Blocked[0].BatchID}
			post(in, 409)
			in.ConfirmDuplicate = true
			post(in, 202)
			post(in, 409)
			done := run()
			post(in, 409)
			if done.State != "completed" || done.TranslationPending || !done.Journal.uncertain() || len(*calls) != 21 || !reflect.DeepEqual((*calls)[14], (*calls)[20]) || canonicalSourceIdentity(j) != canonicalSourceIdentity(done) || !reflect.DeepEqual(done.Summary, j.Summary) || !reflect.DeepEqual(j.Segments[:877], done.Segments[:877]) || done.Attempts != j.Attempts {
				t.Fatal("wrong settlement", done.State, len(*calls))
			}
			quotaBytes, e := os.ReadFile(filepath.Join(p.cfg.provider.dir, "quotas", sessionHash(owner)+".json"))
			var q dailyTranslationQuota
			if e != nil || json.Unmarshal(quotaBytes, &q) != nil || q.Attempts != len(*calls) {
				t.Fatal("wrong durable quota", e, q.Attempts)
			}
			if _, err := p.store.mutate(owner, j.ID, "delete", time.Now()); err == nil {
				t.Fatal("erased historical liability")
			}
		})
	}
}
func TestPodcastScopedRecoveryCrash(t *testing.T) {
	p, _, owner, calls := batchFixture(t, false)
	st := p.store
	load := func() podcastJob {
		t.Helper()
		jobs, e := st.list(owner)
		if e != nil {
			t.Fatal(e)
		}
		return jobs[0]
	}
	for _, phase := range []string{"queued", "canceled", "intent"} {
		j := load()
		v := j.TranslationRecovery
		if v == nil {
			t.Fatal("missing grant", phase)
		}
		in := batchRecoveryRequest{Action: "retry", Token: v.Token, BatchID: v.Blocked[0].BatchID, ConfirmDuplicate: true}
		if _, err := st.queueTranslation("foreign", j.ID, in, time.Now()); err == nil {
			t.Fatal("foreign grant")
		}
		if _, err := st.queueTranslation(owner, j.ID, in, time.Now()); err != nil {
			t.Fatal(err)
		}
		if phase == "canceled" {
			if _, e := st.mutate(owner, j.ID, "cancel", time.Now()); e != nil {
				t.Fatal(e)
			}
		}
		if phase == "intent" {
			claimed, e := st.claim(time.Now())
			if e != nil || claimed.ID == "" {
				t.Fatal(e)
			}
			stale := load()
			claimed.beginTranslation(claimed.authorizedBatches[0], "synthetic")
			if e = st.update(claimed); e != nil {
				t.Fatal(e)
			}
			if st.update(stale) == nil {
				t.Fatal("stale same-claim update erased intent")
			}
		}
		var e error
		st, e = openPodcastStore(st.lock.path)
		if e != nil {
			t.Fatal(e)
		}
		if e = st.recoverInterrupted(time.Now()); e != nil {
			t.Fatal(e)
		}
		if next, e := st.claim(time.Now().Add(time.Hour)); e != nil || next.ID != "" {
			t.Fatal("automatic replay", phase, e)
		}
		if _, e = st.queueTranslation(owner, j.ID, in, time.Now()); e == nil {
			t.Fatal("stale acknowledgement accepted")
		}
	}
	if len(load().Journal.Attempts) != 2 || len(*calls) != 1 {
		t.Fatal("lost intent or extra send")
	}
}
func TestPodcastScopedRecoveryGuards(t *testing.T) {
	p, _, owner, calls := batchFixture(t, true)
	st := p.store
	d, e := st.read()
	if e != nil {
		t.Fatal(e)
	}
	j := storedPodcast(d.Jobs[0])
	v, _ := translationOptions(d, j)
	if v == nil {
		t.Fatal("fixture")
	}
	if _, err := st.mutate(owner, j.ID, "retry", time.Now()); err == nil {
		t.Fatal("ordinary retry escaped")
	}
	if replay, e := st.create(owner, j.URL, "de", time.Now()); e != nil || replay.ID != j.ID {
		t.Fatal("duplicate admission")
	}
	for _, policy := range []int{0, 1, 2} {
		historic := j
		historic.Journal = nil
		historic.RecoveryPolicy = policy
		if options, _ := translationOptions(d, historic); options != nil {
			t.Fatal("inferred historical batch")
		}
	}
	twin := d.Jobs[0]
	d.Jobs = append(d.Jobs, twin)
	if options, _ := translationOptions(d, j); options != nil {
		t.Fatal("ambiguous job ID")
	}
	d.Jobs = d.Jobs[:1]
	twin.ID = "twin"
	d.Jobs = append(d.Jobs, twin)
	if options, _ := translationOptions(d, j); options != nil {
		t.Fatal("uncertain twin")
	}
	d.Jobs = d.Jobs[:1]
	j.Segments[900].Text = "altered"
	if options, _ := translationOptions(d, j); options != nil {
		t.Fatal("stale source")
	}
	b, e := os.ReadFile(st.lock.path)
	if e != nil || strings.Contains(string(b), "private-upstream-body") {
		t.Fatal("unsafe storage")
	}
	if len(*calls) != 1 {
		t.Fatal("read or replay dispatched")
	}
}
func TestPodcastScopedRecoveryRepeatedLoss(t *testing.T) {
	p, _, owner, calls := batchFixture(t, false, 503, 429)
	st := p.store
	load := func() podcastJob {
		jobs, e := st.list(owner)
		if e != nil {
			t.Fatal(e)
		}
		return jobs[0]
	}
	j := load()
	run := func(in batchRecoveryRequest) {
		t.Helper()
		if _, e := st.queueTranslation(owner, j.ID, in, time.Now()); e != nil {
			t.Fatal(e)
		}
		c, e := st.claim(time.Now())
		if e != nil || c.ID != j.ID {
			t.Fatal("not claimed", e)
		}
		p.process(context.Background(), c)
		if next, e := st.claim(time.Now().Add(time.Hour)); e != nil || next.ID != "" {
			t.Fatal("automatic replay")
		}
	}
	t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "1")
	run(batchRecoveryRequest{Action: "continue", Token: j.TranslationRecovery.Token})
	if len(*calls) != 1 {
		t.Fatal("quota bypass")
	}
	t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "100")
	run(batchRecoveryRequest{Action: "continue", Token: load().TranslationRecovery.Token})
	v := load().TranslationRecovery
	if len(v.Blocked) != 2 || len(*calls) != 2 {
		t.Fatal("second uncertainty")
	}
	run(batchRecoveryRequest{Action: "retry", Token: v.Token, BatchID: v.Blocked[1].BatchID, ConfirmDuplicate: true})
	last := load()
	if len(*calls) != 3 || !reflect.DeepEqual((*calls)[0], (*calls)[2]) || last.RecoveryAttempts != 0 || len(last.Journal.Attempts) != 3 || last.Journal.Attempts[0].Outcome != "unknown" || last.Journal.Attempts[2].Outcome != "rejected" {
		t.Fatal("single retry violated")
	}
}
func TestPodcastScopedRecoveryRejectAmbiguousJournal(t *testing.T) {
	p, _, _, _ := batchFixture(t, false)
	b, e := os.ReadFile(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	bad := strings.Replace(string(b), `"cause":"gateway"`, `"cause":"private","cause":"gateway"`, 1)
	if bad == string(b) {
		t.Fatal("fixture")
	}
	if err := os.WriteFile(p.store.lock.path, []byte(bad), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openPodcastStore(p.store.lock.path); err == nil {
		t.Fatal("ambiguous attempt accepted")
	}
}
func TestPodcastScopedRecoveryDoesNotOfferRejectedAsUncertain(t *testing.T) {
	p, _, owner, calls := batchFixture(t, false, 429)
	st := p.store
	rows, _ := st.list(owner)
	j := rows[0]
	if _, e := st.queueTranslation(owner, j.ID, batchRecoveryRequest{Action: "continue", Token: j.TranslationRecovery.Token}, time.Now()); e != nil {
		t.Fatal(e)
	}
	c, e := st.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	p.process(context.Background(), c)
	rows, e = st.list(owner)
	if e != nil {
		t.Fatal(e)
	}
	v := rows[0].TranslationRecovery
	if len(*calls) != 2 || v == nil || len(v.Blocked) != 2 || v.Blocked[1].Positions[0] != 877 || v.Blocked[0].Cause != "definite_rejection" || v.ContinueBatches != 4 {
		t.Fatal("definite rejection stranded or offered as uncertain or untouched")
	}
	in := batchRecoveryRequest{Action: "retry", Token: v.Token, BatchID: v.Blocked[0].BatchID}
	if _, err := st.queueTranslation(owner, j.ID, in, time.Now()); err == nil {
		t.Fatal("unconfirmed rejection")
	}
	in.ConfirmDuplicate = true
	if _, err := st.queueTranslation(owner, j.ID, in, time.Now()); err != nil {
		t.Fatal(err)
	}
	c, e = st.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	p.process(context.Background(), c)
	if len(*calls) != 3 || !reflect.DeepEqual((*calls)[1], (*calls)[2]) {
		t.Fatal("wrong definitive retry")
	}

}
func TestPodcastScopedRecoveryHTTPBoundaries(t *testing.T) {
	p, native, owner, calls := batchFixture(t, false)
	other, _, _ := p.cfg.auth.store.create("other", time.Now())
	browser, e := p.cfg.auth.store.createBrowser(native, owner, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	rows, _ := p.store.list(owner)
	j := rows[0]
	path := "/v1/podcasts/" + j.ID
	body, _ := json.Marshal(batchRecoveryRequest{Action: "continue", Token: j.TranslationRecovery.Token})
	for _, tc := range []struct {
		bearer, csrf string
		want         int
	}{{"", "", 401}, {other, "", 404}, {browser, "", 401}, {"", "missing", 403}, {"", browserCSRF(browser), 202}} {
		req := httptest.NewRequest("POST", path+"/translation-recovery", strings.NewReader(string(body)))
		if tc.bearer != "" {
			req.Header.Set("Authorization", "Bearer "+tc.bearer)
		}
		if tc.csrf != "" {
			req.Header.Set("Origin", newBrowserAuth(p.cfg).origin)
			req.AddCookie(&http.Cookie{Name: browserCookie, Value: browser})
			req.Header.Set("X-CSRF-Token", tc.csrf)
		}
		resp := httptest.NewRecorder()
		p.handle(resp, req)
		if resp.Code != tc.want {
			t.Fatal(tc.want, resp.Code)
		}
	}
	// Discard the accepted response. Readback is passive even while queued.
	for range 2 {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+native)
		resp := httptest.NewRecorder()
		p.handle(resp, req)
		if resp.Code != 200 || !strings.Contains(resp.Body.String(), `"state":"queued"`) || strings.Contains(resp.Body.String(), "translation_journal") || len(*calls) != 1 {
			t.Fatal("readback")
		}
	}
	d, e := p.store.read()
	if e != nil {
		t.Fatal(e)
	}
	twin := d.Jobs[0]
	twin.ID = "other"
	twin.Journal = nil
	twin.State = "failed"
	d.Jobs = append(d.Jobs, twin)
	if e = p.store.write(d); e != nil {
		t.Fatal(e)
	}
	if next, e := p.store.claim(time.Now()); e != nil || next.ID != "" {
		t.Fatal("conflicting twin escaped claim", e)
	}
}
