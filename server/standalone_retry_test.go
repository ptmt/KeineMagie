package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStandaloneCleanExplicitRetry(t *testing.T) {
	for _, phase := range []string{"canceled", "failed", "checkpoint", "invalid-output"} {
		t.Run(phase, func(t *testing.T) {
			data := t.TempDir()
			owner := standaloneFixture(t, data)
			standaloneEnv(t, data, owner)
			must := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			cfg, e := loadConfig()
			must(e)
			proc, e := openStandalone(cfg, filepath.Join(data, "lifecycle"))
			must(e)
			path := filepath.Join(data, "podcasts/jobs.json")
			st, e := openPodcastStore(path)
			must(e)
			now := time.Now().UTC().Add(-time.Minute)
			j, e := st.create(owner, "https://example.invalid/retry.mp3", "de", now)
			must(e)
			if phase == "canceled" {
				_, e = st.mutate(owner, j.ID, "cancel", now)
				must(e)
			} else {
				j, e = st.claim(now)
				must(e)
				if phase == "checkpoint" || phase == "invalid-output" {
					j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Hallo", Translation: "Hello"}, {Start: 1, End: 2, Text: "Welt"}}
					j.beginTranslation([]podcastTranslationItem{{ID: 0}}, "fixture")
					j.finishTranslation(nil)
					if phase == "invalid-output" {
						j.beginTranslation([]podcastTranslationItem{{ID: 1}}, "fixture")
						j.finishTranslation(podcastFailureCode("provider_invalid_output"))
					}
				}
				j.State = "failed"
				must(st.update(j))
			}
			retry, e := st.mutate(owner, j.ID, "retry", time.Now())
			must(e)
			if retry.State != "queued" {
				t.Fatal(retry.State)
			}
			before, e := os.ReadFile(path)
			must(e)
			must(proc.markMaintenance())
			must(proc.write("complete.json", "complete"))
			must(proc.write(standaloneReceipt, "standalone-stop"))
			proc.close()
			if p, e := openStandalone(cfg, filepath.Join(data, "fresh")); e == nil {
				p.close()
				t.Fatal("fresh import inherited retry")
			}
			if phase == "checkpoint" {
				for name, change := range map[string]func(*podcastStoredJob){
					"claim":          func(j *podcastStoredJob) { j.Claim = "stale" },
					"lease":          func(j *podcastStoredJob) { j.Lease = now },
					"resume":         func(j *podcastStoredJob) { j.ResumePending = true },
					"summary intent": func(j *podcastStoredJob) { j.SummaryWork = &podcastSummaryWork{Attempted: true} },
					"pending": func(j *podcastStoredJob) {
						j.TranslationPending = true
						j.Journal.Seal = j.Journal.digest(storedPodcast(*j))
					},
					"missing receipt": func(j *podcastStoredJob) { j.Journal = nil },
					"unknown": func(j *podcastStoredJob) {
						j.Journal.Attempts = append(j.Journal.Attempts, translationAttempt{Outcome: "unknown", Cause: "gateway", Action: "import", ModelHash: learningDigest("fixture"), Positions: []int{1}})
						j.Journal.Seal = j.Journal.digest(storedPodcast(*j))
					},
				} {
					d, e := st.read()
					must(e)
					change(&d.Jobs[len(d.Jobs)-1])
					must(st.write(d))
					if p, e := openStandalone(cfg, filepath.Join(data, "lifecycle")); e == nil {
						p.close()
						t.Fatal("accepted", name)
					}
					must(os.WriteFile(path, before, 0600))
				}
			}
			for range 2 {
				must(standaloneStop(t))
				st, e = openPodcastStore(path)
				must(e)
				must(st.recoverInterrupted(time.Now()))
			}
			after, e := os.ReadFile(path)
			must(e)
			if !bytes.Equal(before, after) {
				t.Fatal("restart changed retry or budget")
			}
			got, e := st.claim(time.Now())
			must(e)
			if got.ID != j.ID || got.Attempts != j.Attempts+1 || got.Claim == "" || (phase == "checkpoint" && (len(got.Segments) != 2 || got.Segments[0].Translation != "Hello")) {
				t.Fatal("retry lost or miscounted")
			}
		})
	}
}

func TestStandaloneCleanTranslationGrant(t *testing.T) {
	svc, _, owner, calls := batchFixture(t, false)
	st := svc.store
	data := filepath.Dir(filepath.Dir(st.lock.path))
	standaloneEnv(t, data, owner)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(standaloneStop(t))
	jobs, e := st.list(owner)
	must(e)
	in := batchRecoveryRequest{Action: "continue", Token: jobs[0].TranslationRecovery.Token}
	_, e = st.queueTranslation(owner, jobs[0].ID, in, time.Now())
	must(e)
	quota := filepath.Join(data, "providers", "quotas", sessionHash(owner)+".json")
	before, e := os.ReadFile(quota)
	must(e)
	for range 2 {
		must(standaloneStop(t))
		st, e = openPodcastStore(st.lock.path)
		must(e)
		must(st.recoverInterrupted(time.Now()))
		got, e := st.claim(time.Now().Add(time.Hour))
		must(e)
		if got.ID != "" {
			t.Fatal("replayed grant")
		}
	}
	after, e := os.ReadFile(quota)
	must(e)
	jobs, e = st.list(owner)
	must(e)
	if !bytes.Equal(before, after) || len(*calls) != 1 || jobs[0].State != "failed" || jobs[0].TranslationRecovery == nil || jobs[0].TranslationRecovery.Token == in.Token {
		t.Fatal("grant was not revoked without spending")
	}
	if _, e = st.queueTranslation(owner, jobs[0].ID, in, time.Now()); e != errTranslationConflict {
		t.Fatal("stale continuation accepted", e)
	}
	in.Token = jobs[0].TranslationRecovery.Token
	_, e = st.queueTranslation(owner, jobs[0].ID, in, time.Now())
	must(e)
}
