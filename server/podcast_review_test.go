package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func reviewRow(t *testing.T, p *podcastService, owner string) podcastJob {
	t.Helper()
	r, e := p.store.list(owner)
	if e != nil || len(r) != 1 {
		t.Fatal("read", e)
	}
	return r[0]
}

func reviewGrant(t *testing.T, p *podcastService, owner string, index int) podcastJob {
	t.Helper()
	j := reviewRow(t, p, owner)
	v := j.TranslationRecovery
	if v == nil || index >= len(v.Blocked) {
		t.Fatal("missing recovery", j.State, j.ErrorCode)
	}
	in := batchRecoveryRequest{Action: "continue", Token: v.Token}
	if index >= 0 {
		in.Action, in.BatchID = "retry", v.Blocked[index].BatchID
		if _, e := p.store.queueTranslation(owner, j.ID, in, time.Now()); e != errTranslationConflict {
			t.Fatal("unconfirmed", e)
		}
		in.ConfirmDuplicate = true
	}
	if _, e := p.store.queueTranslation(owner, j.ID, in, time.Now()); e != nil {
		t.Fatal(e)
	}
	c, e := p.store.claim(time.Now())
	if e != nil || c.ID != j.ID || c.authorization == nil {
		t.Fatal("claim", e)
	}
	return c
}

func TestPodcastClaimCancelReview(t *testing.T) {
	for _, phase := range []string{"before", "intent", "checkpoint"} {
		t.Run(phase, func(t *testing.T) {
			p, _, owner, calls := batchFixture(t, false)
			c := reviewGrant(t, p, owner, -1)
			checkPodcastLifecycle(t, p.store, false)
			if phase != "before" {
				batch := c.authorizedBatches[0]
				c.beginTranslation(batch, "synthetic")
				if e := p.store.update(c); e != nil {
					t.Fatal(e)
				}
				c.priorSeal = c.Journal.Seal
				if phase == "checkpoint" {
					for _, it := range batch {
						c.Segments[it.ID].Translation = "saved"
					}
					c.finishTranslation(nil)
					if e := p.store.update(c); e != nil {
						t.Fatal(e)
					}
					c.priorSeal = c.Journal.Seal
				}
			}
			before := reviewRow(t, p, owner)
			if _, e := p.store.mutate(owner, c.ID, "cancel", time.Now()); e != nil {
				t.Fatal(e)
			}
			if e := p.store.update(c); e != errPodcastClaimInvalid {
				t.Fatal("stale worker", e)
			}
			got := reviewRow(t, p, owner)
			if got.State != "failed" || got.ResumePending || got.Claim != "" || !got.Lease.IsZero() || got.TranslationRecovery == nil || got.Journal.Generation == before.Journal.Generation || !reflect.DeepEqual(before.Journal.Attempts, got.Journal.Attempts) || !reflect.DeepEqual(before.Segments, got.Segments) || len(*calls) != 1 {
				t.Errorf("cancel state=%s resume=%v", got.State, got.ResumePending)
			}
			checkPodcastLifecycle(t, p.store, true)
		})
	}
}

func TestPodcastCompletedInvalidReview(t *testing.T) {
	p, _, owner, calls := batchFixture(t, false, 200, 429)
	run := func(i int) { p.process(context.Background(), reviewGrant(t, p, owner, i)) }
	run(-1)
	j := reviewRow(t, p, owner)
	a := j.Journal.Attempts[1]
	if a.Cause != "provider_invalid_output" || len(*calls) != 2 {
		t.Fatal("wrong fixture", a)
	}
	if a.Outcome != "invalid" || j.TranslationRecovery.Blocked[0].Cause != "provider_invalid_output" {
		t.Errorf("200 completed mapping outcome=%s cause=%s", a.Outcome, j.TranslationRecovery.Blocked[0].Cause)
	}
	run(0)
	if reviewRow(t, p, owner).TranslationRecovery.Blocked[0].Cause == "definite_rejection" {
		t.Error("later rejection erased potential charge")
	}
	run(-1)
	run(1)
	run(0)
	done := reviewRow(t, p, owner)
	assertReviewQuota(t, p, owner, 9)
	if done.State != "completed" || !done.DeletionProhibited || len(*calls) != 9 || !reflect.DeepEqual((*calls)[1], (*calls)[8]) {
		t.Fatal("settlement", done.State, len(*calls))
	}
}

func legacyReviewFixture(t *testing.T) (*podcastService, string, string, *[][]any) {
	p, token, owner, calls := batchFixtureWithSetup(t, true, false, func(t *testing.T, j *podcastJob) {
		historicalShape(t, j)
		j.TranslationPending, j.State, j.ErrorCode = false, "translating", ""
	}, 503)
	p.process(context.Background(), reviewRow(t, p, owner))
	return p, token, owner, calls
}

func TestPodcastNonpendingLegacyReview(t *testing.T) {
	t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "10")
	p, token, owner, calls := legacyReviewFixture(t)
	j := reviewRow(t, p, owner)
	if len(*calls) != 1 || j.Journal == nil || !j.Journal.IncompleteHistory || j.Journal.Attempts[0].Outcome != "unknown" {
		t.Fatal("first lost ack", len(*calls), j.State, j.ErrorCode)
	}
	original := j
	for n := 9; n > 0; n-- {
		if n == 8 {
			replay, err := p.store.createEpisode(owner, j.URL, j.SourceLanguage, "", "", "https://example.com/episode", time.Now())
			if err != nil || replay.ID != j.ID || replay.SourceURL != j.SourceURL || len(*calls) != 2 {
				t.Fatal("reimport changed sealed episode", err)
			}
		}
		j = reviewRow(t, p, owner)
		v := j.TranslationRecovery
		if v == nil {
			t.Fatal("missing projection")
		}
		if len(v.Blocked) != n || v.ContinueBatches != 0 || !v.HistoricalUncertainty {
			t.Errorf("after %d replacements: blocked=%d continue=%d historical=%v", 9-n, len(v.Blocked), v.ContinueBatches, v.HistoricalUncertainty)
		}
		if len(v.Blocked) == 0 {
			t.Fatal("stranded after confirmed retry", j.State, len(*calls))
		}
		if _, e := p.store.mutate(owner, j.ID, "retry", time.Now()); e == nil {
			t.Fatal("old client retry")
		}
		if _, e := p.store.queueTranslation(owner, j.ID, batchRecoveryRequest{Action: "continue", Token: v.Token}, time.Now()); e != errTranslationConflict {
			t.Fatal("continued", e)
		}
		c := reviewGrant(t, p, owner, 0)
		p.process(context.Background(), c)
		if len(*calls) != 11-n || len(c.authorizedBatches) != 1 || !reflect.DeepEqual((*calls)[10-n][0], j.Segments[v.Blocked[0].Positions[0]].CanonicalID) {
			t.Fatal("wrong dispatch")
		}
		var e error
		p.store, e = openPodcastStore(p.store.lock.path)
		if e != nil {
			t.Fatal(e)
		}
		if e = p.store.recoverInterrupted(time.Now()); e != nil {
			t.Fatal(e)
		}
		if next, e := p.store.claim(time.Now().Add(time.Hour)); e != nil || next.ID != "" {
			t.Fatal("restart replay", e)
		}
	}
	done := reviewRow(t, p, owner)
	if done.Attempts != original.Attempts || !reflect.DeepEqual(done.SummaryWork, original.SummaryWork) || !reflect.DeepEqual(done.Segments[:877], original.Segments[:877]) || done.State != "completed" || done.TranslationPending || !done.DeletionProhibited || done.TranslationRecovery != nil || !reflect.DeepEqual((*calls)[0], (*calls)[1]) || !podcastSummaryCheckpointReady(done) {
		t.Fatal("legacy completion")
	}
	assertReviewQuota(t, p, owner, 10)
	checkOwnerRetention(t, p, token, done.ID)
	checkPodcastLifecycle(t, p.store, true)
}

// Hold the actual synthetic response until cancellation has won the store lock.
// An acknowledgment arriving afterwards cannot erase the charged intent.
func TestPodcastClaimCancelInFlight(t *testing.T) {
	p, _, owner, calls := batchFixture(t, false)
	c := reviewGrant(t, p, owner, -1)
	client := p.cfg.provider.client
	original := client.Transport
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		resp, err := original.RoundTrip(r)
		if strings.HasSuffix(r.URL.Path, "responses") {
			close(started)
			<-release
		}
		return resp, err
	})
	go func() { defer close(done); p.process(context.Background(), c) }()
	select {
	case <-started:
	case <-done:
		t.Fatal("no send")
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("send timeout")
	}
	_, err := p.store.mutate(owner, c.ID, "cancel", time.Now())
	close(release)
	<-done
	if err != nil {
		t.Fatal(err)
	}
	j := reviewRow(t, p, owner)
	if j.State != "failed" || !j.TranslationPending || j.ResumePending || len(*calls) != 2 || len(j.Journal.Attempts) != 2 || j.Journal.Attempts[1].Outcome != "unknown" || len(j.TranslationRecovery.Blocked) != 2 {
		t.Fatal("late result erased liability")
	}
	checkPodcastLifecycle(t, p.store, true)
	assertReviewQuota(t, p, owner, 2)
}

func TestPodcastClaimCancelOrdinaryImport(t *testing.T) {
	p, _, owner, _ := batchFixtureWithSetup(t, true, false, func(t *testing.T, j *podcastJob) {
		historicalShape(t, j)
		j.State, j.TranslationPending, j.ErrorCode = "translating", false, ""
		batches, err := podcastTranslationBatches(j.Segments)
		if err != nil {
			t.Fatal(err)
		}
		j.beginTranslation(batches[0], "synthetic")
	})
	j := reviewRow(t, p, owner)
	got, err := p.store.mutate(owner, j.ID, "cancel", time.Now())
	if err != nil || got.State != "canceled" || !got.TranslationPending {
		t.Fatal("ordinary cancellation cleared", err)
	}
	checkPodcastLifecycle(t, p.store, false)
}

func TestPodcastCompletedInvalidPreviousWriter(t *testing.T) {
	p, _, owner, _ := batchFixture(t, false, 200)
	p.process(context.Background(), reviewGrant(t, p, owner, -1))
	d, err := p.store.read()
	if err != nil {
		t.Fatal(err)
	}
	row := &d.Jobs[0]
	row.Journal.Attempts[1].Outcome = "rejected"
	row.Journal.Seal = row.Journal.digest(storedPodcast(*row))
	if err = p.store.write(d); err != nil {
		t.Fatal(err)
	}
	j := reviewRow(t, p, owner)
	if j.TranslationRecovery.Blocked[0].Cause != "provider_invalid_output" || j.Journal.Attempts[1].Outcome != "rejected" {
		t.Fatal("old invalid response misclassified or rewritten")
	}
}

func assertReviewQuota(t *testing.T, p *podcastService, owner string, want int) {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join(p.cfg.provider.dir, "quotas", sessionHash(owner)+".json"))
	var q dailyTranslationQuota
	if e != nil || json.Unmarshal(raw, &q) != nil || q.Attempts != want {
		t.Fatal("quota", q.Attempts, want, e)
	}
}

func TestPodcastNonpendingLegacyClaimIdentity(t *testing.T) {
	p, _, owner, calls := legacyReviewFixture(t)
	j := reviewRow(t, p, owner)
	v := j.TranslationRecovery
	in := batchRecoveryRequest{Action: "retry", Token: v.Token, BatchID: v.Blocked[1].BatchID, ConfirmDuplicate: true}
	if _, err := p.store.queueTranslation(owner, j.ID, in, time.Now()); err != nil {
		t.Fatal(err)
	}
	d, err := p.store.read()
	if err != nil {
		t.Fatal(err)
	}
	d.Jobs[0].URL = "https://example.com/changed.mp3"
	if err = p.store.write(d); err != nil {
		t.Fatal(err)
	}
	if c, err := p.store.claim(time.Now()); err != nil || c.ID != "" || len(*calls) != 1 {
		t.Fatal("changed episode claimed", err)
	}
}
