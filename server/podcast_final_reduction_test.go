package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestForwardDoubleFinalReduction(t *testing.T) {
	for _, mode := range []string{"success", "lost", "restart", "cancel", "intent", "late"} {
		t.Run(mode, func(t *testing.T) {
			p, auth, owner, calls := batchFixtureWithSetup(t, true, false, historicalShape)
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
			request("POST", body, 202)
			request("POST", body, 202)
			if len(*calls) != 0 {
				t.Fatal("unexpected dispatch")
			}
			want := 0
			if mode == "restart" {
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
				if mode == "success" || mode == "late" {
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
				p.process(ctx, j)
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
			if (mode == "success" || mode == "late") && (got.Summary.State != "completed" || got.Summary.Result == nil || len(work.Responses) != 1 || work.Responses[0].Stage != "reduction") {
				t.Fatal("not saved", got.Summary.State, got.Summary.ErrorCode)
			}
			if strings.Contains(request("GET", "", 200), "_token") {
				t.Fatal("repeat grant")
			}
			forwardCheck(t, "podcasts/jobs.json", after, true, false)
		})
	}
}
