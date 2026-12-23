package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func continuationFixture(t *testing.T, owner string) podcastStoredJob {
	n := time.Unix(100000, 0).UTC()
	j := podcastJob{ID: "continued", Owner: owner, URL: "https://example.org/continued", SourceLanguage: "de", TargetLanguage: "ru", CreatedAt: n, UpdatedAt: n.Add(time.Hour), SegmentationVersion: canonicalVersion, RecoveryPolicy: 2, State: "completed", Attempts: 1, Progress: 100}
	for i := range 1264 {
		j.Segments = append(j.Segments, podcastSegment{Start: float64(2 * i), End: float64(2*i + 1), Text: strings.Repeat("B", 71) + "."})
	}
	if err := canonicalizePodcast(&j); err != nil {
		t.Fatal(err)
	}
	batches, err := podcastTranslationBatches(j.Segments)
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range batches {
		j.beginTranslation(batch, "model")
		for _, item := range batch {
			j.Segments[item.ID].Translation = "translated"
		}
		j.finishTranslation(nil)
	}
	l := j.Journal
	j.Summary = &podcastSummary{State: "completed", TranscriptHash: podcastTranscriptHash(j)}
	row := inertWithSummary(t, j)
	row.Journal = l
	w := row.SummaryWork
	if len(row.Segments) != 1264 || len(l.Attempts) != 31 || len(w.Steps) != 12 {
		t.Fatal(len(row.Segments), len(l.Attempts), len(w.Steps))
	}
	w.Steps, w.Responses, w.Attempted = w.Steps[:4], w.Responses[:4], true
	row.Summary.State, row.Summary.ErrorCode, row.Summary.Result = "attention", "summary_outcome_unknown", nil
	return row
}
func TestCompletedContinuationEligibility(t *testing.T) {
	row := continuationFixture(t, "owner")
	d := podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*podcastStoredJob){
		"missing":   func(r *podcastStoredJob) { r.SummaryWork.Responses = r.SummaryWork.Responses[:3] },
		"reordered": func(r *podcastStoredJob) { r.SummaryWork.Responses[1].Step = 0 },
		"proof": func(r *podcastStoredJob) {
			r.SummaryWork.Responses = append(r.SummaryWork.Responses, podcastSummaryResponse{Step: 4})
		},
		"context": func(r *podcastStoredJob) { r.SummaryWork.ContextHash = sessionHash("other") },
		"history": func(r *podcastStoredJob) { r.SummaryWork.Recovery = &podcastSummaryRecovery{} },
		"partial": func(r *podcastStoredJob) {
			r.Segments[0].Translation = ""
			r.Journal.Seal = r.Journal.digest(storedPodcast(*r))
		},
		"half-claim":   func(r *podcastStoredJob) { r.Claim = "" },
		"bad-evidence": func(r *podcastStoredJob) { r.SummaryWork.Steps[0].Narrative[0].Citations[0].Quote = "invented" },
	} {
		t.Run(name, func(t *testing.T) {
			data, err := decodePodcastStore(raw)
			if err != nil {
				t.Fatal(err)
			}
			mutate(&data.Jobs[0])
			if continuationToken(data, storedPodcast(data.Jobs[0])) != "" {
				t.Fatal("unsafe offer")
			}
			forwardCheck(t, "podcasts/jobs.json", data, false, true)
		})
	}
	twin := row
	twin.ID = "alias"
	twin.URL = "https://example.org/alias"
	twin.SourceURL = row.URL
	d.Jobs = append(d.Jobs, twin)
	if continuationToken(d, storedPodcast(row)) != "" {
		t.Fatal("offered with historical alias")
	}
}
func TestCompletedContinuation(t *testing.T) {
	for _, mode := range []string{"success", "lost", "restart", "claimed", "intent", "cancel", "invalid", "late", "stale", "stripped"} {
		t.Run(mode, func(t *testing.T) {
			p, auth, owner, calls := batchFixtureWithSetup(t, true, false, historicalShape, 0, 503, 200)
			row := continuationFixture(t, owner)
			d := podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}}
			if err := p.store.write(d); err != nil {
				t.Fatal(err)
			}
			request := func(method, body string, status int) string {
				t.Helper()
				resp := authCall(http.HandlerFunc(p.cfg.handleLearning), method, "/v1/learning/episodes/continued/summary", body, auth)
				if resp.Code != status {
					t.Fatal(resp.Code, resp.Body.String())
				}
				return resp.Body.String()
			}
			var offer map[string]any
			json.Unmarshal([]byte(request("GET", "", 200)), &offer)
			key, _ := offer["continuation_token"].(string)
			if !forwardHash.MatchString(key) || len(*calls) != 0 {
				t.Fatal("missing safe continuation", offer)
			}
			forwardCheck(t, "podcasts/jobs.json", d, true, false)
			body := `{"continuation_token":"` + key + `","accept_additional_usage":true,"confirm_duplicate_quota":true}`
			if mode == "success" {
				request("POST", strings.Replace(body, "{", `{"confirm_duplicate_quota":false,`, 1), 400)
				d.Jobs[0].Claim = "rotated"
				if err := p.store.write(d); err != nil {
					t.Fatal(err)
				}
				request("POST", body, 409)
				d.Jobs[0] = row
				if err := p.store.write(d); err != nil {
					t.Fatal(err)
				}
				for _, bad := range []string{"{}", strings.Replace(body, key, "stale", 1), strings.Replace(body, "true", "false", 1), strings.Replace(body, "quota\":true", "quota\":false", 1), strings.Replace(body, "{", `{"recovery_token":"other",`, 1), strings.Replace(body, "{", `{"final_reduction_token":"other",`, 1)} {
					request("POST", bad, 409)
				}
			}
			if mode == "restart" {
				standaloneEnv(t, filepath.Dir(filepath.Dir(p.store.lock.path)), owner)
				if err := standaloneStop(t); err != nil {
					t.Fatal(err)
				}
			}
			// Two submissions can race after an acknowledgement is lost.
			statuses := make(chan int, 2)
			for range 2 {
				go func() {
					statuses <- authCall(http.HandlerFunc(p.cfg.handleLearning), "POST", "/v1/learning/episodes/continued/summary", body, auth).Code
				}()
			}
			for range 2 {
				if status := <-statuses; status != 202 {
					t.Fatal("concurrent admission", status)
				}
			}
			if mode == "restart" {
				if err := standaloneStop(t); err != nil {
					t.Fatal(err)
				}
			}
			reopen := func() {
				var err error
				p.store, err = openPodcastStore(p.store.lock.path)
				if err != nil {
					t.Fatal(err)
				}
				if err = p.store.recoverInterrupted(time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "stripped" {
				q, e := p.store.read()
				if e != nil {
					t.Fatal(e)
				}
				q.Jobs[0].SummaryWork.Recovery.Continuation = nil
				if err := p.store.write(q); err != nil {
					t.Fatal(err)
				}
				if j, e := p.store.claim(time.Now()); e == nil && j.ID != "" {
					t.Fatal("claimed prior unknown via ordinary queue")
				}
				return
			}
			want, saved, code := 0, 4, "summary_interrupted"
			if mode == "restart" {
				reopen()
			} else {
				j, err := p.store.claim(time.Now())
				if err != nil || j.ID != row.ID {
					t.Fatal("claim", err)
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				old := p.cfg.provider.client.Transport
				p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.URL.Path == "/v1/models" {
						return old.RoundTrip(r)
					}
					*calls = append(*calls, nil)
					var req struct{ Input []struct{ Content string } }
					if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Input) == 0 || !strings.Contains(req.Input[0].Content, summaryEvidenceVersionV2) {
						t.Fatal("not a summary dispatch")
					}
					text := summarySyntheticForContent(t, req.Input[0].Content)
					if len(*calls) == 2 {
						switch mode {
						case "lost":
							return nil, io.ErrUnexpectedEOF
						case "invalid":
							text = "{}"
						case "late":
							cancel()
						case "intent":
							// Revoke from another store handle, without replacing the worker's handle.
							other, err := openPodcastStore(p.store.lock.path)
							if err != nil {
								t.Fatal(err)
							}
							if err = other.recoverInterrupted(time.Now()); err != nil {
								t.Fatal(err)
							}
						case "cancel":
							if resp := authCall(http.HandlerFunc(p.handle), "POST", "/v1/podcasts/continued/cancel", "", auth); resp.Code != 200 {
								t.Fatal(resp.Code)
							}
						}
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(accountTranslationSSE(text, true, "response.completed"))), Header: make(http.Header)}, nil
				})
				switch mode {
				case "stale":
					code = "summary_outcome_unknown"
					q, e := p.store.read()
					if e != nil {
						t.Fatal(e)
					}
					winner := storedPodcast(q.Jobs[0])
					prior := continuationCheckpoint(winner)
					winner.continuationPrior = &prior
					winner.Summary.State = "generating"
					winner.SummaryWork.Attempted = true
					if err := p.store.update(winner); err != nil {
						t.Fatal(err)
					}
					p.process(ctx, j)
					if err := p.store.update(winner); err != errPodcastClaimInvalid {
						t.Fatal("duplicate intent", err)
					}
					reopen()
				case "claimed":
					reopen()
				case "success":
					want, saved, code = 8, 12, ""
				case "late":
					want, saved = 2, 6
				case "invalid":
					want, saved, code = 2, 5, "summary_invalid_output"
				default:
					want, saved, code = 2, 5, "summary_outcome_unknown"
				}
				p.process(ctx, j)
			}
			request("POST", body, 200)
			reopen()
			if j, e := p.store.claim(time.Now()); e != nil || j.ID != "" || len(*calls) != want {
				t.Fatal("unexpected dispatch or replay", len(*calls), e)
			}
			after, err := p.store.read()
			if err != nil {
				t.Fatal(err)
			}
			got := after.Jobs[0]
			w := got.SummaryWork
			if got.State != "completed" || got.Summary.ErrorCode != code || (got.Summary.Result != nil) != (code == "") || len(w.Steps) != saved || w.Recovery == nil || learningDigest(w.Recovery.PreviousWork) != learningDigest(row.SummaryWork) || learningDigest(w.Recovery.PreviousSummary) != learningDigest(row.Summary) || learningDigest(got.Segments) != learningDigest(row.Segments) || learningDigest(got.Journal) != learningDigest(row.Journal) {
				t.Fatal("bad settlement", got.State, got.Summary.State, got.Summary.ErrorCode, len(w.Steps))
			}
			if strings.Contains(request("GET", "", 200), "_token") {
				t.Fatal("repeat grant")
			}
			if code != "" {
				request("POST", "{}", 409)
			}
			raw, err := os.ReadFile(p.store.lock.path)
			if err != nil {
				t.Fatal(err)
			}
			if u, e := validateForward("podcasts/jobs.json", raw); e != nil || !u {
				t.Fatal("forward", u, e)
			}
			if mode == "success" {
				w.Recovery.PreviousWork.Responses[0].Model = "substituted"
				forwardCheck(t, "podcasts/jobs.json", after, false, true)
			}
		})
	}
}
