package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestForwardDoubleFinalReduction(t *testing.T) {
	for _, mode := range []string{"success", "lost", "restart", "cancel", "intent", "late", "restart-before-settlement"} {
		t.Run(mode, func(t *testing.T) {
			completed := mode == "success" || mode == "late" || mode == "restart-before-settlement"
			p, auth, owner, calls := batchFixtureWithSetup(t, true, false, historicalShape, 0, 503, 200)
			row := doubleUnknown(t, owner, 1009)
			d := podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}}
			if err := p.store.write(d); err != nil {
				t.Fatal(err)
			}
			path := "/v1/learning/episodes/double/summary"
			request := func(method, body string, status int) string {
				t.Helper()
				resp := authCall(http.HandlerFunc(p.cfg.handleLearning), method, path, body, auth)
				if resp.Code != status {
					t.Fatal(resp.Code, resp.Body.String())
				}
				return resp.Body.String()
			}
			var offer map[string]any
			json.Unmarshal([]byte(request("GET", "", 200)), &offer)
			key, _ := offer["final_reduction_token"].(string)
			if len(key) != 64 {
				t.Fatal("missing explicit final reduction offer")
			}
			body := `{"final_reduction_token":"` + key + `","accept_additional_usage":true,"confirm_duplicate_quota":true}`
			request("POST", strings.Replace(body, `"confirm_duplicate_quota":true`, `"confirm_duplicate_quota":false`, 1), 409)
			request("POST", strings.Replace(body, key, "stale", 1), 409)
			if mode == "restart" {
				data := filepath.Dir(filepath.Dir(p.store.lock.path))
				standaloneEnv(t, data, owner)
				if err := standaloneStop(t); err != nil {
					t.Fatal(err)
				}
			}
			request("POST", body, 202)
			request("POST", body, 202)
			if len(*calls) != 0 {
				t.Fatal("unexpected dispatch")
			}
			transport := p.cfg.provider.client.Transport
			want := 0
			if mode == "restart" {
				if err := standaloneStop(t); err != nil {
					t.Fatal(err)
				}
				if err := p.store.recoverInterrupted(time.Now()); err != nil {
					t.Fatal(err)
				}
			} else {
				j, err := p.store.claim(time.Now())
				if err != nil || j.ID != row.ID {
					t.Fatal("claim", err)
				}
				if mode == "intent" {
					stale, err := p.store.read()
					if err != nil {
						t.Fatal(err)
					}
					j.SummaryWork.Attempted = true
					j.Summary.State = "generating"
					if err = p.store.update(j); err != nil {
						t.Fatal(err)
					}
					if err = p.store.update(storedPodcast(stale.Jobs[0])); err != errPodcastClaimInvalid {
						t.Fatal("same claim erased dispatch intent")
					}
					if err = p.store.recoverInterrupted(time.Now()); err != nil {
						t.Fatal(err)
					}
				} else if mode == "cancel" {
					if resp := authCall(http.HandlerFunc(p.handle), "POST", "/v1/podcasts/double/cancel", "", auth); resp.Code != 200 {
						t.Fatal(resp.Code)
					}
				} else {
					want = 1
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if completed {
					old := p.cfg.provider.client.Transport
					p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
						if r.URL.Path == "/v1/models" {
							return old.RoundTrip(r)
						}
						*calls = append(*calls, nil)
						var req struct{ Input []struct{ Content string } }
						if json.NewDecoder(r.Body).Decode(&req) != nil {
							t.Fatal("input")
						}
						text := summarySyntheticForContent(t, req.Input[0].Content)
						if mode == "late" {
							cancel()
						}
						return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(accountTranslationSSE(text, true, "response.completed"))), Header: make(http.Header)}, nil
					})
				}
				if mode == "restart-before-settlement" {
					// Stop after the root checkpoint but before process settles the parent.
					phase := "pending"
					j.reductionPhase = &phase
					if err := p.summarizeImport(ctx, &j); err != nil {
						t.Fatal(err)
					}
					p.store, err = openPodcastStore(p.store.lock.path)
					if err != nil {
						t.Fatal(err)
					}
					checkpoint, err := p.store.read()
					if err != nil || checkpoint.Jobs[0].State != "translating" || checkpoint.Jobs[0].Summary.State != "completed" {
						t.Fatal("missing active root checkpoint", err)
					}
					if err := p.store.recoverInterrupted(time.Now()); err != nil {
						t.Fatal(err)
					}
					stopFinalReduction(&j)
					if err := p.store.update(j); err != errPodcastClaimInvalid {
						t.Fatal("accepted stale settlement", err)
					}
					recovered, err := p.store.read()
					if err != nil || historicalContext(storedPodcast(recovered.Jobs[0])) != historicalContext(storedPodcast(checkpoint.Jobs[0])) {
						t.Fatal("changed summary evidence on restart", err)
					}
				} else {
					p.process(ctx, j)
				}
			}
			request("POST", body, 200)
			if err := p.store.recoverInterrupted(time.Now()); err != nil {
				t.Fatal(err)
			}
			if j, e := p.store.claim(time.Now()); e != nil || j.ID != "" || len(*calls) != want {
				t.Fatal("replay or wrong dispatch count", len(*calls), e)
			}
			after, e := p.store.read()
			if e != nil {
				t.Fatal(e)
			}
			got := storedPodcast(after.Jobs[0])
			work := got.SummaryWork
			if got.State != "failed" || !got.TranslationPending || got.Journal != nil || learningDigest(got.Segments) != learningDigest(row.Segments) || work.Recovery == nil || learningDigest(work.Recovery.PreviousWork) != learningDigest(row.SummaryWork) || work.Recovery.PreviousSummary.ErrorCode != "summary_outcome_unknown" {
				t.Fatal("history lost")
			}
			if completed && (got.Summary.State != "completed" || got.Summary.Result == nil || len(work.Responses) != 1 || work.Responses[0].Stage != "reduction") {
				t.Fatal("not saved", got.Summary.State, got.Summary.ErrorCode)
			}
			if strings.Contains(request("GET", "", 200), "_token") {
				t.Fatal("repeat grant")
			}
			forwardCheck(t, "podcasts/jobs.json", after, true, false)
			p.cfg.provider.client.Transport = transport
			if mode == "success" || mode == "restart-before-settlement" {
				checkReductionTranslation(t, p, auth, got, calls)
			} else if mode != "late" {
				if v, _ := translationOptions(after, got); v != nil {
					t.Fatal("offered without completed replacement")
				}
			}
		})
	}
}
func checkReductionTranslation(t *testing.T, p *podcastService, auth string, before podcastJob, calls *[][]any) {
	path := "/v1/podcasts/" + before.ID
	request := func(method, suffix, body string, want int) podcastJob {
		t.Helper()
		r := authCall(http.HandlerFunc(p.handle), method, path+suffix, body, auth)
		if r.Code != want {
			t.Fatalf("%s %s: got %d want %d", method, suffix, r.Code, want)
		}
		var j podcastJob
		if method == "GET" && json.Unmarshal(r.Body.Bytes(), &j) != nil {
			t.Fatal("invalid detail")
		}
		return j
	}
	post := func(in batchRecoveryRequest, want int) {
		t.Helper()
		body, _ := json.Marshal(in)
		request("POST", "/translation-recovery", string(body), want)
	}
	restart := func(want int) {
		t.Helper()
		var err error
		p.store, err = openPodcastStore(p.store.lock.path)
		if err != nil {
			t.Fatal(err)
		}
		if err = p.store.recoverInterrupted(time.Now()); err != nil {
			t.Fatal(err)
		}
		if c, e := p.store.claim(time.Now().Add(time.Hour)); e != nil || c.ID != "" || len(*calls) != want {
			t.Fatal("automatic dispatch", e)
		}
		d, e := p.store.read()
		if e != nil {
			t.Fatal(e)
		}
		j := storedPodcast(d.Jobs[0])
		if historicalContext(j) != historicalContext(before) || !reflect.DeepEqual(j.RawSegments, before.RawSegments) || len(d.Budgets) != 0 {
			t.Fatal("changed evidence or import budget")
		}
		raw, e := os.ReadFile(filepath.Join(p.cfg.provider.dir, "quotas", sessionHash(before.Owner)+".json"))
		var q dailyTranslationQuota
		if e != nil || json.Unmarshal(raw, &q) != nil || q.Attempts != want {
			t.Fatal("quota", q.Attempts, want, e)
		}

		forwardCheck(t, "podcasts/jobs.json", d, true, false)
		if want >= 3 && (len(j.Journal.Attempts) != want-1 || j.Journal.Attempts[0].Outcome != "unknown" || j.Journal.Attempts[1].Outcome != "invalid") {
			t.Fatal("lost prior translation evidence")
		}
		if want == 1 {
			// A resealed suffix cannot stand in for the original zero-prefix plan.
			j.Journal.Historical = j.Journal.Historical[1:]
			j.Journal.Seal = j.Journal.digest(j)
			forwardCheck(t, "podcasts/jobs.json", d, false, true)
			if offer, _ := translationOptions(d, j); offer != nil {
				t.Fatal("accepted truncated plan")
			}
		}
	}
	plan, err := podcastTranslationBatches(before.Segments)
	if err != nil {
		t.Fatal(err)
	}
	seenTokens := map[string]bool{}
	grant := func(k int) batchRecoveryRequest {
		t.Helper()
		j := request("GET", "", "", 200)
		v := j.TranslationRecovery
		if v == nil || !v.HistoricalUncertainty || v.ContinueBatches != 0 || len(v.Blocked) != len(plan)-k || v.Blocked[0].Cause != "historical_uncertainty" {
			t.Fatal("missing historical offer", k)
		}
		if v.Token == "" || seenTokens[v.Token] {
			t.Fatal("missing or reused batch consent token")
		}
		seenTokens[v.Token] = true
		in := batchRecoveryRequest{Action: "retry", Token: v.Token, BatchID: v.Blocked[0].BatchID}
		if k == 0 && len(*calls) == 1 {
			request("POST", "/retry", "", 409)
			post(batchRecoveryRequest{Action: "continue", Token: v.Token}, 409)
			post(in, 409)
		}
		// Check each refusal at admission without exhausting the HTTP rate limit.
		d, err := p.store.read()
		if err != nil || len(authorizedTranslation(d, storedPodcast(d.Jobs[0]), in)) != 0 {
			t.Fatal("expected duplicate-charge consent requirement", err)
		}
		in.ConfirmDuplicate = true
		post(in, 202)
		return in
	}
	claim := func() podcastJob {
		t.Helper()
		c, e := p.store.claim(time.Now())
		if e != nil || c.ID != before.ID || len(c.authorizedBatches) != 1 {
			t.Fatal("claim", e)
		}
		return c
	}
	for _, mode := range []string{"cancel", "queued restart", "claimed restart"} {
		in := grant(0)
		switch mode {
		case "cancel":
			request("POST", "/cancel", "", 200)
		case "claimed restart":
			claim()
		}
		restart(1)
		post(in, 409)
	}
	// Lose the first response, then receive invalid output. Both require fresh consent.
	for i := 0; i < len(plan)+2; i++ {
		k := max(0, i-2)
		in := grant(k)
		p.process(context.Background(), claim())
		var ids []any
		for _, it := range plan[k] {
			ids = append(ids, it.wireID())
		}
		if len(*calls) != i+2 || !reflect.DeepEqual((*calls)[i+1], ids) {
			t.Fatal("wrong dispatch", k, len(*calls))
		}
		restart(i + 2)
		if k == 0 {
			post(in, 409)
		}
	}
	done := request("GET", "", "", 200)
	if done.State != "completed" || done.TranslationPending || !done.DeletionProhibited || done.TranslationRecovery != nil || !podcastSummaryCheckpointReady(done) {
		t.Fatal("wrong settlement")
	}
	request("DELETE", "", "", 409)
}
