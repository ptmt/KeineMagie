package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func standaloneScheduledFixture(t *testing.T, status int) (*podcastService, string, podcastJob, *[][]any) {
	t.Helper()
	t.Setenv("PODCAST_AUTO_RETRY", "")
	var saved podcastJob
	svc, token, owner, calls := batchFixtureWithSetup(t, false, false, func(t *testing.T, j *podcastJob) {
		j.State, j.Progress = "completed", 100
		j.Segments = []podcastSegment{{End: 1, Text: "Hallo", Translation: "Hello"}}
		j.beginTranslation([]podcastTranslationItem{{ID: 0}}, "fixture")
		j.finishTranslation(nil)
		saved = *j
	}, status)
	standaloneEnv(t, filepath.Dir(svc.cfg.historyPath), owner)
	if err := standaloneStop(t); err != nil {
		t.Fatal(err)
	}
	return svc, token, saved, calls
}

// Exercise the sealed reader, not just the in-memory classifier. Re-seal
// mutations so a stale digest cannot mask a missing outcome check.
func rejectScheduled(t *testing.T, st *podcastStore, cases map[string]func(*podcastStoredJob)) {
	t.Helper()
	before, err := os.ReadFile(st.lock.path)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range cases {
		d, err := st.read()
		if err != nil {
			t.Fatal(err)
		}
		row := &d.Jobs[len(d.Jobs)-1]
		change(row)
		if row.Journal != nil {
			row.Journal.Seal = row.Journal.digest(storedPodcast(*row))
		}
		if err = st.write(d); err != nil {
			t.Fatal(err)
		}
		if standaloneStop(t) == nil {
			t.Fatal("accepted", name)
		}
		if err = os.WriteFile(st.lock.path, before, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func restartScheduled(t *testing.T, st *podcastStore) *podcastStore {
	t.Helper()
	path := st.lock.path
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := standaloneStop(t); err != nil {
			t.Fatal(err)
		}
		st, err = openPodcastStore(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = st.recoverInterrupted(time.Now()); err != nil {
			t.Fatal(err)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("restart changed scheduled work or budgets", err)
		}
	}
	return st
}

func TestStandaloneCleanTranslationBackoff(t *testing.T) {
	for _, status := range []int{429, 200} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			svc, _, saved, calls := standaloneScheduledFixture(t, status)
			st := svc.store
			transport := svc.cfg.provider.client.Transport
			svc.cfg.provider.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
				resp, err := transport.RoundTrip(r)
				if err == nil && resp.StatusCode == 429 {
					resp.Header.Set("Retry-After", "60")
				}
				return resp, err
			})
			now := time.Now()
			if _, err := st.create(saved.Owner, "https://example.com/backoff.mp3", "de", now); err != nil {
				t.Fatal(err)
			}
			j, err := st.claim(now)
			if err != nil {
				t.Fatal(err)
			}
			j.State, j.Progress = "translating", 50
			j.Segments = []podcastSegment{{End: 1, Text: "Hallo", Translation: "Hello"}, {Start: 1, End: 2, Text: "Welt"}}
			j.beginTranslation([]podcastTranslationItem{{ID: 0}}, "fixture")
			j.finishTranslation(nil)
			if err = st.update(j); err != nil {
				t.Fatal(err)
			}
			j.priorSeal = j.Journal.Seal
			svc.process(context.Background(), j)
			d, err := st.read()
			if err != nil {
				t.Fatal(err)
			}
			queued := d.Jobs[1]
			if queued.State != "queued" || queued.RecoveryAttempts != 1 || !queued.RecoveryAt.After(now) || status == 429 && queued.RecoveryAt.Before(now.Add(59*time.Second)) || len(*calls) != 1 {
				t.Fatalf("not scheduled: %s %s %d", queued.State, queued.ErrorCode, len(*calls))
			}
			if queued.Claim != "" || !queued.Lease.IsZero() || st.update(j) != errPodcastClaimInvalid {
				t.Fatal("scheduled worker retained its claim")
			}
			rejectScheduled(t, st, map[string]func(*podcastStoredJob){
				"unacknowledged": func(j *podcastStoredJob) { a := &j.Journal.Attempts[1]; a.Outcome, a.Cause = "unknown", "gateway" },
				"non-retryable": func(j *podcastStoredJob) {
					a := &j.Journal.Attempts[1]
					a.Outcome, a.Cause = "rejected", "provider_rejected"
				},
				"wrong batch": func(j *podcastStoredJob) {
					j.Segments = append(j.Segments, podcastSegment{Start: 2, End: 3, Text: "Noch"})
				},
				"no schedule":     func(j *podcastStoredJob) { j.RecoveryAt = time.Time{} },
				"no attempt":      func(j *podcastStoredJob) { j.RecoveryAttempts = 0 },
				"missing journal": func(j *podcastStoredJob) { j.Journal = nil },
				"active":          func(j *podcastStoredJob) { j.Claim, j.Lease = saved.Claim, saved.Lease },
			})
			st = restartScheduled(t, st)
			if early, err := st.claim(queued.RecoveryAt.Add(-time.Nanosecond)); err != nil || early.ID != "" {
				t.Fatal("claimed before retry deadline", err)
			}
			got, err := st.claim(queued.RecoveryAt)
			if err != nil || got.ID != j.ID || got.Attempts != j.Attempts || got.RecoveryAttempts != 1 || got.Segments[0].Translation != "Hello" || len(*calls) != 1 {
				t.Fatal("lost retry or checkpoint", err)
			}
			if standaloneStop(t) == nil {
				t.Fatal("accepted active translation")
			}
			svc.store = st
			svc.process(context.Background(), got)
			d, err = st.read()
			if err != nil || d.Jobs[1].State != "completed" || len(*calls) != 2 || len((*calls)[1]) != 1 || (*calls)[1][0] != 1 || d.Jobs[1].Segments[0].Translation != "Hello" {
				t.Fatal("retry did not finish only the missing segment", err, *calls)
			}
		})
	}
}

func TestStandaloneCleanSummaryOnly(t *testing.T) {
	svc, token, j, calls := standaloneScheduledFixture(t, 200)
	w := authCall(http.HandlerFunc(svc.cfg.handleLearning), "POST", "/v1/learning/episodes/"+j.ID+"/summary", `{}`, token)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	rejectScheduled(t, svc.store, map[string]func(*podcastStoredJob){
		"attempted":  func(j *podcastStoredJob) { j.SummaryWork.Attempted = true },
		"incomplete": func(j *podcastStoredJob) { j.Resume = &podcastResume{} },
		"context":    func(j *podcastStoredJob) { j.SummaryWork.ContextHash = "wrong" },
		"active":     func(j *podcastStoredJob) { j.Claim, j.Lease = randomAuthToken(), time.Now() },
	})
	st := restartScheduled(t, svc.store)
	got, err := st.claim(time.Now())
	if err != nil || got.ID != j.ID || !podcastSummaryOnlyReady(got) || got.Attempts != j.Attempts || len(*calls) != 0 {
		t.Fatal("lost summary admission", err)
	}
	if standaloneStop(t) == nil {
		t.Fatal("accepted active summary")
	}
	// Completed invalid output needs explicit new consent. Validate its
	// previous response and token again before inheriting that queue.
	svc.store = st
	svc.process(context.Background(), got)
	body := summaryRecoveryBody(t, svc, j)
	if w = summaryRecoveryRequest(svc, j, "POST", body); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	rejectScheduled(t, st, map[string]func(*podcastStoredJob){
		"stale consent": func(j *podcastStoredJob) { j.SummaryWork.Recovery.Token = "stale" },
		"lost receipt":  func(j *podcastStoredJob) { j.SummaryWork.Recovery.PreviousWork.Responses = nil },
	})
	st = restartScheduled(t, st)
	got, err = st.claim(time.Now())
	if err != nil || got.ID != j.ID || !podcastSummaryOnlyReady(got) || got.SummaryWork.Recovery == nil || len(*calls) != 1 {
		t.Fatal("lost summary replacement consent", err)
	}
}
