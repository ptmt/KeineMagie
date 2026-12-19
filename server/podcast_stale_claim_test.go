package main

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestFinalReductionStaleWorker(t *testing.T) {
	for _, mode := range []string{"reopen", "cancel", "lost-intent-race"} {
		t.Run(mode, func(t *testing.T) {
			p, auth, owner, calls := batchFixtureWithSetup(t, true, false, historicalShape)
			row := doubleUnknown(t, owner, 1009)
			d := podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}}
			if err := p.store.write(d); err != nil {
				t.Fatal(err)
			}
			token := finalReductionToken(d, storedPodcast(row))
			body := `{"final_reduction_token":"` + token + `","accept_additional_usage":true,"confirm_duplicate_quota":true}`
			if resp := authCall(http.HandlerFunc(p.cfg.handleLearning), "POST", "/v1/learning/episodes/double/summary", body, auth); resp.Code != 202 {
				t.Fatal(resp.Code, resp.Body.String())
			}
			stale, err := p.store.claim(time.Now())
			if err != nil || stale.ID != row.ID {
				t.Fatal("claim", err)
			}
			snapshot := func() podcastStoredJob {
				t.Helper()
				data, err := p.store.read()
				if err != nil {
					t.Fatal(err)
				}
				return data.Jobs[0]
			}
			active := storedPodcast(snapshot())
			active.Summary.State, active.SummaryWork.Attempted = "generating", true
			persistIntent := func() {
				if err := p.store.update(active); err != nil {
					t.Fatal(err)
				}
			}
			var before podcastStoredJob
			var release, done chan struct{}
			if mode == "cancel" {
				// Hold the real worker after intent until cancellation wins.
				entered := make(chan struct{})
				release, done = make(chan struct{}), make(chan struct{})
				defer func() {
					if release != nil {
						close(release)
						<-done
					}
				}()
				old := p.cfg.provider.client.Transport
				p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.URL.Path == "/v1/models" {
						return old.RoundTrip(r)
					}
					close(entered)
					<-release
					return nil, context.Canceled
				})
				winner := storedPodcast(snapshot())
				go func() { defer close(done); p.process(context.Background(), winner) }()
				select {
				case <-entered:
				case <-done:
					t.Fatal("worker never dispatched")
				case <-time.After(15 * time.Second):
					t.Fatal("dispatch timeout")
				}
				before = snapshot()
			} else if mode == "lost-intent-race" {
				// Another snapshot wins between the pending check and the write-ahead callback.
				old := p.cfg.provider.client.Transport
				p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.URL.Path == "/v1/models" {
						persistIntent()
						before = snapshot()
					}
					return old.RoundTrip(r)
				})
			} else {
				persistIntent()
				before = snapshot()
			}
			p.process(context.Background(), stale)
			if got := snapshot(); before.ID == "" || learningDigest(got) != learningDigest(before) || len(*calls) != 0 {
				t.Fatalf("stale settlement: %s %s attempted=%v calls=%d", got.State, got.Summary.ErrorCode, got.SummaryWork.Attempted, len(*calls))
			}
			stopFinalReduction(&stale)
			if err := p.store.update(stale); err != errPodcastClaimInvalid {
				t.Fatal("accepted stale terminal", err)
			}
			if mode == "cancel" {
				if resp := authCall(http.HandlerFunc(p.handle), "POST", "/v1/podcasts/double/cancel", "", auth); resp.Code != 200 {
					t.Fatal(resp.Code)
				}
				canceled := snapshot()
				close(release)
				<-done
				release = nil
				if learningDigest(canceled) != learningDigest(snapshot()) {
					t.Fatal("late worker changed canceled job")
				}
			}
			reopened, err := openPodcastStore(p.store.lock.path)
			if err != nil {
				t.Fatal(err)
			}
			if err := reopened.recoverInterrupted(time.Now()); err != nil {
				t.Fatal(err)
			}
			stopFinalReduction(&active)
			if err := reopened.update(active); err != errPodcastClaimInvalid {
				t.Fatal("revived invalid claim", err)
			}
			if got := snapshot(); got.State != "failed" || got.Summary.ErrorCode != "summary_outcome_unknown" || learningDigest(got.SummaryWork) != learningDigest(before.SummaryWork) {
				t.Fatal("lost intent after recovery")
			}
			if j, err := reopened.claim(time.Now()); err != nil || j.ID != "" {
				t.Fatal("unexpected replay", err)
			}
		})
	}
}
