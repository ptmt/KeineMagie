package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func historical25(t *testing.T, j *podcastJob) {
	historicalShape(t, j)
	for i := range j.Segments {
		j.Segments[i].Translation = ""
	}
	plan, err := podcastTranslationBatches(j.Segments)
	if err != nil {
		t.Fatal(err)
	}
	for i := range plan[5][0].ID {
		j.Segments[i].Translation = "original " + j.Segments[i].CanonicalID
	}
	j.Progress = 50 + plan[5][0].ID*49/len(j.Segments)
}

func TestPodcastRetryRemainingHistorical(t *testing.T) {
	t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "25")
	p, native, owner, calls := batchFixtureWithSetup(t, true, false, historical25)
	before := reviewRow(t, p, owner)
	v := before.TranslationRecovery
	if v == nil || len(v.Blocked) != 25 || !v.HistoricalUncertainty {
		t.Fatal("expected 25 historical groups")
	}
	in := batchRecoveryRequest{Action: "retry_remaining", Token: v.Token}
	post := func(want int, extra ...string) {
		t.Helper()
		body, _ := json.Marshal(in)
		if len(extra) > 0 {
			body = append(body[:len(body)-1], extra[0]...)
		}
		r := httptest.NewRequest("POST", "/v1/podcasts/"+before.ID+"/translation-recovery", strings.NewReader(string(body)))
		r.Header.Set("Authorization", "Bearer "+native)
		w := httptest.NewRecorder()
		p.handle(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
	}
	post(409)
	in.ConfirmDuplicate = true
	in.BatchID = v.Blocked[0].BatchID
	post(409)
	in.BatchID = ""
	post(409, `,"batch_id":""}`)
	post(409, `,"batch_id":null}`)
	post(202)
	post(409)
	c, e := p.store.claim(time.Now())
	if e != nil || c.ID != before.ID {
		t.Fatal("claim", e)
	}
	p.process(context.Background(), c)
	post(409)
	done := reviewRow(t, p, owner)
	if done.State != "completed" || done.TranslationPending || !done.Journal.uncertain() || len(*calls) != 25 || len(done.Journal.Attempts) != 25 {
		t.Fatal(done.State, done.Error, len(*calls))
	}
	for k, b := range v.Blocked {
		var ids []any
		for _, pos := range b.Positions {
			ids = append(ids, before.Segments[pos].CanonicalID)
			if done.Segments[pos].Translation == "" {
				t.Fatal("missing result", pos)
			}
			done.Segments[pos].Translation = ""
		}
		if !reflect.DeepEqual((*calls)[k], ids) || !reflect.DeepEqual(done.Journal.Historical[k], b.Positions) || done.Journal.Attempts[k].Action != "retry" {
			t.Fatal("wrong dispatch or evidence", k)
		}
	}
	if !reflect.DeepEqual(before.Segments, done.Segments) || !reflect.DeepEqual(before.RawSegments, done.RawSegments) || !reflect.DeepEqual(before.Resume, done.Resume) || !reflect.DeepEqual(before.Summary, done.Summary) || !reflect.DeepEqual(before.SummaryWork, done.SummaryWork) || done.Attempts != before.Attempts || done.RecoveryAttempts != before.RecoveryAttempts {
		t.Fatal("changed original checkpoint")
	}
	assertReviewQuota(t, p, owner, 25)
}

func queueRemaining(t *testing.T, p *podcastService, owner string) batchRecoveryRequest {
	t.Helper()
	j := reviewRow(t, p, owner)
	in := batchRecoveryRequest{Action: "retry_remaining", Token: j.TranslationRecovery.Token, ConfirmDuplicate: true}
	if _, err := p.store.queueTranslation(owner, j.ID, in, time.Now()); err != nil {
		t.Fatal(err)
	}
	return in
}

func claimRemaining(t *testing.T, p *podcastService) podcastJob {
	t.Helper()
	c, e := p.store.claim(time.Now())
	if e != nil || c.authorization == nil || c.authorization.Action != "retry_remaining" {
		t.Fatal("claim", e)
	}
	return c
}

func TestPodcastRetryRemainingMixed(t *testing.T) {
	p, _, owner, calls := batchFixture(t, true)
	j := reviewRow(t, p, owner)
	v := j.TranslationRecovery
	if len(v.Blocked) != 1 || v.ContinueBatches != 5 {
		t.Fatal("expected mixed plan")
	}
	queueRemaining(t, p, owner)
	p.process(context.Background(), claimRemaining(t, p))
	done := reviewRow(t, p, owner)
	if done.State != "completed" || len(*calls) != 7 || !reflect.DeepEqual((*calls)[0], (*calls)[1]) || !reflect.DeepEqual(done.Segments[:877], j.Segments[:877]) {
		t.Fatal("mixed plan", done.State, len(*calls))
	}
	for i, a := range done.Journal.Attempts[1:] {
		if i == 0 && a.Action != "retry" || i > 0 && a.Action != "continue" {
			t.Fatal("wrong receipt", i, a.Action)
		}
	}
	assertReviewQuota(t, p, owner, 7)
}

func TestRetryRemainingWithMonthlyCap(t *testing.T) {
	for _, limit := range []string{"25", "26"} {
		t.Run(limit, func(t *testing.T) {
			t.Setenv("PODCAST_AUTO_RETRY", "1")
			t.Setenv("TRANSLATION_MONTHLY_ATTEMPTS", limit)
			p, _, owner, calls := batchFixtureWithSetup(t, true, false, historical25, 503)
			queueRemaining(t, p, owner)
			p.process(context.Background(), claimRemaining(t, p))
			after := reviewRow(t, p, owner)
			if limit == "25" {
				if len(*calls) != 1 || after.TranslationRecovery == nil || len(after.TranslationRecovery.Blocked) != 25 {
					t.Fatalf("quota exit lost recovery: %d calls %s", len(*calls), after.State)
				}
			} else if len(*calls) != 26 || after.State != "completed" {
				t.Fatalf("unexpected result %d %s", len(*calls), after.State)
			}
			assertReviewQuota(t, p, owner, len(*calls))
		})
	}
}
func TestPodcastRetryRemainingStops(t *testing.T) {
	for _, phase := range []string{"queued", "claimed", "quota", "ambiguous", "cancel"} {
		t.Run(phase, func(t *testing.T) {
			p, _, owner, calls := batchFixtureWithSetup(t, true, false, historical25)
			before := reviewRow(t, p, owner)
			in := queueRemaining(t, p, owner)
			if phase != "queued" {
				c := claimRemaining(t, p)
				if phase == "quota" {
					t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "24")
				}
				client := p.cfg.provider.client
				original := client.Transport
				client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
					resp, err := original.RoundTrip(r)
					if strings.HasSuffix(r.URL.Path, "responses") && len(*calls) == 3 {
						switch phase {
						case "ambiguous":
							resp.StatusCode = http.StatusServiceUnavailable
						case "cancel":
							if _, e := p.store.mutate(owner, c.ID, "cancel", time.Now()); e != nil {
								t.Fatal(e)
							}
						}
					}
					return resp, err
				})
				if phase != "claimed" {
					p.process(context.Background(), c)
				}
			}
			st, e := openPodcastStore(p.store.lock.path)
			if e != nil {
				t.Fatal(e)
			}
			p.store = st
			if e = st.recoverInterrupted(time.Now()); e != nil {
				t.Fatal(e)
			}
			if next, e := st.claim(time.Now().Add(time.Hour)); e != nil || next.ID != "" {
				t.Fatal("automatic replay", e)
			}
			if _, e = st.queueTranslation(owner, before.ID, in, time.Now()); e != errTranslationConflict {
				t.Fatal("stale token", e)
			}
			after := reviewRow(t, p, owner)
			if after.State != "failed" || !after.TranslationPending || after.ResumePending || after.TranslationRecovery == nil || after.TranslationRecovery.Token == in.Token {
				t.Fatal("grant not burned", after.State, after.Error)
			}
			saved := 0
			if phase == "ambiguous" || phase == "cancel" {
				saved = 2
				if len(*calls) != 3 || len(after.Journal.Attempts) != 3 || after.Journal.Attempts[2].Outcome != "unknown" {
					t.Fatal("failure did not stop plan", len(*calls))
				}
				assertReviewQuota(t, p, owner, 3)
			} else if len(*calls) != 0 || len(after.Journal.Attempts) != 0 {
				t.Fatal("unexpected dispatch")
			}
			if !reflect.DeepEqual(after.TranslationRecovery.Blocked[0].Positions, before.TranslationRecovery.Blocked[saved].Positions) || len(after.TranslationRecovery.Blocked) != 25-saved {
				t.Fatal("wrong remaining batches")
			}
			for i, b := range before.TranslationRecovery.Blocked {
				for _, pos := range b.Positions {
					if (after.Segments[pos].Translation != "") != (i < saved) {
						t.Fatal("wrong checkpoint", pos)
					}
				}
			}
			checkPodcastLifecycle(t, st, true)
		})
	}
}

func TestPodcastRetryRemainingOnlyOffered(t *testing.T) {
	p, _, owner, calls := batchFixtureWithSetup(t, true, false, func(t *testing.T, j *podcastJob) {
		historicalShape(t, j)
		for i := range j.Segments {
			j.Segments[i].Translation = ""
		}
		j.RecoveryPolicy, j.TranslationPending, j.State, j.ErrorCode = 2, false, "translating", ""
	}, 503)
	p.process(context.Background(), reviewRow(t, p, owner))
	j := reviewRow(t, p, owner)
	v := j.TranslationRecovery
	if v == nil || len(v.Blocked) != 1 || v.ContinueBatches != maxTranslationContinuation {
		t.Fatal("wrong offer")
	}
	in := batchRecoveryRequest{Action: "retry_remaining", Token: v.Token, ConfirmDuplicate: true}
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := p.store.queueTranslation(owner, j.ID, in, time.Now()); results <- err }()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || second != errTranslationConflict {
		t.Fatal("duplicate admission", first, second)
	}
	p.process(context.Background(), claimRemaining(t, p))
	after := reviewRow(t, p, owner)
	if len(*calls) != 2+v.ContinueBatches || after.TranslationRecovery == nil || len(after.TranslationRecovery.Blocked) != 0 || after.TranslationRecovery.ContinueBatches != maxTranslationContinuation {
		t.Fatal("sent beyond offer", len(*calls), after.State)
	}
	if next, e := p.store.claim(time.Now().Add(time.Hour)); e != nil || next.ID != "" {
		t.Fatal("automatic replay", e)
	}
	assertReviewQuota(t, p, owner, len(*calls))
}
