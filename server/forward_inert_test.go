package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Legacy summary-only recovery inherited a translation marker. Replay the
// pre-5a8927e receipt formula, then the evidence-aware replacement writer.
func recoveredLegacySummary(t *testing.T) podcastStoredJob {
	t.Helper()
	n := time.Unix(100000, 0).UTC()
	j := podcastJob{ID: "recovered", Owner: "synthetic", URL: "https://example.org/recovered", SourceLanguage: "de", TargetLanguage: "ru", CreatedAt: n, UpdatedAt: n.Add(time.Hour), State: "completed", Progress: 100, Attempts: 1, TranslationPending: true,
		Segments: []podcastSegment{{End: 1, Text: "Ein Satz.", Translation: "Saved."}}, Resume: &podcastResume{Digest: sessionHash("audio"), Bytes: 1000, End: 2, Config: "base:v1:de", Complete: true}}
	hash := podcastTranscriptHash(j)
	j.Summary = &podcastSummary{State: "attention", ErrorCode: "summary_invalid_output", TranscriptHash: hash}
	j.SummaryWork = &podcastSummaryWork{Only: true, Attempted: true, Steps: []learningResult{}}
	response := podcastSummaryResponse{Stage: "leaf", Model: "synthetic", ReceivedAt: n, OutputDigest: learningDigest("x"), OutputBytes: 1, Reason: "schema"}
	for i := range 2 {
		token := learningDigest([]any{"summary-recovery-v1", j.Owner, j.ID, j.Summary, j.SummaryWork})
		if i == 1 {
			token = podcastSummaryRecoveryToken(podcastData{}, j)
			if token == "" {
				t.Fatal("ineligible fixture")
			}
		}
		receipt := &podcastSummaryRecovery{Token: token, AcceptedAt: n, TranscriptHash: hash, MaxSteps: 12, PreviousSummary: *j.Summary, PreviousWork: j.SummaryWork}
		j.SummaryWork = &podcastSummaryWork{Only: true, Attempted: true, Steps: []learningResult{}, Responses: []podcastSummaryResponse{response}, Recovery: receipt}
	}
	w := j.SummaryWork
	w.Contract = summaryEvidenceVersion
	w.ContextHash = summaryEvidenceContext(j)
	w.Attempted = false
	w.Responses[0].Reason = "valid"
	e := summarySegmentEvidence(j, 0)[0]
	point := learningPoint{Text: "Example", Citations: []learningCitation{{EvidenceID: e.ID, Quote: e.Text, End: 1}}}
	result := learningResult{Narrative: []learningPoint{point}, Topics: []learningTopic{{Title: "Topic", KeyPoints: []learningPoint{point}}}, Recommendations: []learningRecommendation{}}
	w.Steps = []learningResult{result}
	j.Summary = &podcastSummary{State: "completed", TranscriptHash: hash, Result: &result}
	return podcastStoredJob{podcastJob: j, Owner: j.Owner, Resume: j.Resume, SummaryWork: w, Claim: "retained", Lease: n.Add(time.Hour)}
}

func TestForwardRejectionReason(t *testing.T) {
	for _, reason := range []string{"child_citation", "phrase_evidence", "evidence_context", "validation", "schema", "citation", "recommendations"} {
		j := storedPodcast(recoveredLegacySummary(t))
		outer := j.SummaryWork.Recovery
		middle := outer.PreviousWork
		middle.Responses[0].Reason = reason
		prior := j
		prior.Summary, prior.SummaryWork = &outer.PreviousSummary, middle
		outer.Token = podcastSummaryRecoveryToken(podcastData{}, prior)
		if outer.Token == "" {
			t.Fatal("could not recompute receipt")
		}
		want := reason == "schema" || reason == "citation" || reason == "recommendations"
		if _, err := forwardSummary(j); (err == nil) != want {
			t.Errorf("legacy leaf reason %s: %v", reason, err)
		}
	}
	w := storedPodcast(recoveredLegacySummary(t)).SummaryWork.Recovery.PreviousWork
	w.Recovery = nil
	w.Contract = summaryEvidenceVersion
	plan := []learningStep{{IDs: []int{0}}}
	for _, reason := range []string{"child_citation", "recommendations", "phrase_evidence", "evidence_context", "schema", "citation"} {
		w.Responses[0].Reason = reason
		if forwardSummaryResponses(w, plan) != (reason != "child_citation" && reason != "recommendations") {
			t.Errorf("evidence leaf reason %s", reason)
		}
	}
	w.Responses[0].Citation = &learningCitationError{Reason: "quote_not_verbatim"}
	if forwardSummaryResponses(w, plan) {
		t.Error("legacy diagnostics on evidence contract")
	}
	w.Contract = ""
	if !forwardSummaryResponses(w, plan) {
		t.Error("legacy citation diagnostic rejected")
	}
	w.Responses[0].Citation.Reason = "segment_id"
	if forwardSummaryResponses(w, plan) {
		t.Error("allowed segment marked unknown")
	}
}

func TestForwardRejectedSnapshotWithResult(t *testing.T) {
	for _, nested := range []bool{false, true} {
		j := storedPodcast(recoveredLegacySummary(t))
		outer := j.SummaryWork.Recovery
		if nested {
			inner := outer.PreviousWork.Recovery
			inner.PreviousSummary.Result = j.Summary.Result
			inner.Token = learningDigest([]any{"summary-recovery-v1", j.Owner, j.ID, &inner.PreviousSummary, inner.PreviousWork})
		} else {
			outer.PreviousSummary.Result = j.Summary.Result
		}
		prior := j
		prior.Summary, prior.SummaryWork = &outer.PreviousSummary, outer.PreviousWork
		outer.Token = podcastSummaryRecoveryToken(podcastData{}, prior)
		if outer.Token == "" {
			t.Fatal("could not recompute receipt")
		}
		if _, err := forwardSummary(j); err == nil {
			t.Errorf("rejected summary with result accepted (nested=%t)", nested)
		}
	}
}

func TestForwardRecomputedRecovery(t *testing.T) {
	for _, mode := range []string{"wrong-contract", "missing-response", "both", "valid-current"} {
		t.Run(mode, func(t *testing.T) {
			j := storedPodcast(recoveredLegacySummary(t))
			outer := j.SummaryWork.Recovery
			middle := outer.PreviousWork
			inner := middle.Recovery
			prior := j
			prior.Summary, prior.SummaryWork = &inner.PreviousSummary, inner.PreviousWork
			inner.Token = podcastSummaryRecoveryToken(podcastData{}, prior)
			if mode == "missing-response" || mode == "valid-current" {
				middle.Contract, middle.ContextHash = summaryEvidenceVersion, summaryEvidenceContext(j)
			}
			if mode == "missing-response" || mode == "both" {
				middle.Responses = nil
			}
			prior.Summary, prior.SummaryWork = &outer.PreviousSummary, middle
			outer.Token = podcastSummaryRecoveryToken(podcastData{}, prior)
			if inner.Token == "" || outer.Token == "" {
				t.Fatal("fixture did not recompute both tokens")
			}
			if _, err := forwardSummary(j); (err == nil) != (mode == "valid-current") {
				t.Fatalf("unexpected transition validation: %v", err)
			}
		})
	}
}

func TestForwardRecoveredLegacySummary(t *testing.T) {
	row := recoveredLegacySummary(t)
	if u, e := forwardSummary(storedPodcast(row)); e != nil || !u {
		t.Fatal("rejected historical recovery chain")
	}
	data := podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{sessionHash(row.Owner): {Day: "2026-01-01", Attempts: 4}}}
	forwardCheck(t, "podcasts/jobs.json", data, true, false)
	for _, mut := range []func(*podcastStoredJob){
		func(r *podcastStoredJob) { r.State = "queued" },
		func(r *podcastStoredJob) { r.State = "translating" },
		func(r *podcastStoredJob) { r.ResumePending = true },
		func(r *podcastStoredJob) { r.TranslationGrantClaimed = true },
		func(r *podcastStoredJob) { r.RecoveryPolicy = 1 },
		func(r *podcastStoredJob) { r.Claim = "" },
		func(r *podcastStoredJob) { r.Segments[0].Translation = "" },
		func(r *podcastStoredJob) { r.SummaryWork.Recovery = nil },
		func(r *podcastStoredJob) { r.SummaryWork.Recovery.Token = "wrong" },
		func(r *podcastStoredJob) { r.SummaryWork.Recovery.PreviousWork.Recovery.Token = "wrong" },
		func(r *podcastStoredJob) { r.SummaryWork.Recovery.PreviousWork.Attempted = false },
		func(r *podcastStoredJob) { r.SummaryWork.Attempted = true },
		func(r *podcastStoredJob) { r.Owner = "other" },
	} {
		bad := recoveredLegacySummary(t)
		mut(&bad)
		data.Jobs[0] = bad
		forwardCheck(t, "podcasts/jobs.json", data, false, true)
	}
}

func inertFailure(t *testing.T, second bool, suffix string) podcastStoredJob {
	t.Helper()
	n := time.Unix(100000, 0).UTC()
	j := podcastJob{ID: "synthetic", Owner: "synthetic", URL: "https://example.org/h", SourceLanguage: "de", TargetLanguage: "ru", CreatedAt: n, UpdatedAt: n.Add(time.Hour)}
	j.ID += suffix
	j.URL += suffix
	if !second {
		historicalShape(t, &j)
	} else {
		j.ID, j.URL = "second"+suffix, "https://example.org/second"+suffix
		j.SegmentationVersion = canonicalVersion
		for i := range 1299 {
			size := 74
			if i < 304 {
				size = 78
			}
			j.Segments = append(j.Segments, podcastSegment{Start: float64(i * 2), End: float64(i*2 + 1), Text: strings.Repeat("B", size-1) + "."})
		}
		if err := canonicalizePodcast(&j); err != nil {
			t.Fatal(err)
		}
		for i := range 304 {
			j.Segments[i].Translation = "saved"
		}
		j.RecoveryPolicy, j.TranslationPending, j.State, j.ErrorCode = 1, true, "failed", "provider_outcome_uncertain"
		j.Attempts, j.Progress = 1, 61
		j.Summary = &podcastSummary{State: "completed", TranscriptHash: podcastTranscriptHash(j)}
	}
	return inertWithSummary(t, j)
}

func inertWithSummary(t *testing.T, j podcastJob) podcastStoredJob {
	t.Helper()
	n := j.CreatedAt
	j.Resume = &podcastResume{Digest: sessionHash("audio"), Bytes: 1000, End: float64(2 * len(j.Segments)), Config: "base:v1:de", Complete: true}
	j.SummaryWork = newSummaryEvidenceWork(j)
	planning := j
	planning.State = "completed"
	plan, _, err := learningPlanBounded(planning, 512)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range plan {
		var id int
		if len(step.IDs) > 0 {
			id = step.IDs[0]
		} else {
			id = j.SummaryWork.Steps[step.Children[0]].Narrative[0].Citations[0].SegmentID
		}
		e := summarySegmentEvidence(j, id)[0]
		point := learningPoint{Text: "Example", Citations: []learningCitation{{SegmentID: id, EvidenceID: e.ID, Quote: e.Text, Start: j.Segments[id].Start, End: j.Segments[id].End}}}
		r := learningResult{Narrative: []learningPoint{point}, Topics: []learningTopic{{Title: "Topic", KeyPoints: []learningPoint{point}}}, Recommendations: []learningRecommendation{}}
		stage := "leaf"
		if len(step.Children) > 0 {
			stage = "reduction"
		}
		j.SummaryWork.Responses = append(j.SummaryWork.Responses, podcastSummaryResponse{Step: len(j.SummaryWork.Steps), Stage: stage, Model: "synthetic", ReceivedAt: n, OutputDigest: learningDigest("x"), OutputBytes: 1, Reason: "valid"})
		j.SummaryWork.Steps = append(j.SummaryWork.Steps, r)
		j.Summary.Result = &r
	}
	if _, err := forwardSummary(j); err != nil || !forwardTranscript(j) {
		t.Fatal("control invalid", err, forwardTranscript(j))
	}
	return podcastStoredJob{podcastJob: j, Owner: j.Owner, Resume: j.Resume, SummaryWork: j.SummaryWork, Claim: "synthetic", Lease: n.Add(125 * time.Minute)}
}

func doubleUnknown(t *testing.T, owner string, count int) podcastStoredJob {
	t.Helper()
	n := time.Unix(100000, 0).UTC()
	j := podcastJob{ID: "double", Owner: owner, URL: "https://example.org/double", SourceLanguage: "de", TargetLanguage: "ru", CreatedAt: n, UpdatedAt: n.Add(time.Hour), SegmentationVersion: canonicalVersion}
	for i := range count {
		j.Segments = append(j.Segments, podcastSegment{Start: float64(i * 2), End: float64(i*2 + 1), Text: strings.Repeat("B", 29) + "."})
	}
	if err := canonicalizePodcast(&j); err != nil {
		t.Fatal(err)
	}
	j.RecoveryPolicy, j.TranslationPending, j.State, j.ErrorCode = 1, true, "failed", "provider_outcome_uncertain"
	j.Attempts, j.Progress = 1, 50
	j.Summary = &podcastSummary{State: "completed", TranscriptHash: podcastTranscriptHash(j)}
	row := inertWithSummary(t, j)
	w := row.SummaryWork
	last := len(w.Steps) - 1
	if w.Responses[last].Stage != "reduction" {
		t.Fatal("expected reduction")
	}
	w.Steps, w.Responses, w.Attempted = w.Steps[:last], w.Responses[:last], true
	row.Summary.State, row.Summary.ErrorCode, row.Summary.Result = "attention", "summary_outcome_unknown", nil
	return row
}

func TestForwardDoubleUnknown(t *testing.T) {
	for _, count := range []int{1009, 650} {
		row := doubleUnknown(t, "synthetic", count)
		batches, err := podcastTranslationBatches(row.Segments)
		if err != nil || len(row.Segments) != count || count == 1009 && (len(batches) != 16 || len(row.SummaryWork.Steps) != 3 || len(row.SummaryWork.Responses) != 3) {
			t.Fatal("fixture", len(row.Segments), len(batches), len(row.SummaryWork.Steps))
		}
		d := podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}}
		j := storedPodcast(row)
		if view, auto := translationOptions(d, j); view != nil || len(auto) != 0 || historicalJournal(d, j) != nil || podcastSummaryRecoveryToken(d, j) != "" || podcastSummaryRejectedImport(j) {
			t.Fatal("offered recovery")
		}
		forwardCheck(t, "podcasts/jobs.json", d, true, false)
	}
}

func TestForwardDoubleGuards(t *testing.T) {
	for name, mutate := range map[string]func(*podcastStoredJob){
		"missing receipt": func(r *podcastStoredJob) { r.SummaryWork.Responses = r.SummaryWork.Responses[:2] },
		"extra receipt":   func(r *podcastStoredJob) { w := r.SummaryWork; w.Responses = append(w.Responses, w.Responses[0]) },
		"next leaf":       func(r *podcastStoredJob) { w := r.SummaryWork; w.Steps = w.Steps[:2]; w.Responses = w.Responses[:2] },
		"receipt stage":   func(r *podcastStoredJob) { r.SummaryWork.Responses[0].Stage = "reduction" },
		"citation":        func(r *podcastStoredJob) { r.SummaryWork.Steps[0].Narrative[0].Citations[0].Quote = "wrong" },
		"context":         func(r *podcastStoredJob) { r.SummaryWork.ContextHash = sessionHash("other") },
		"owner":           func(r *podcastStoredJob) { r.Owner = "other" },
		"source":          func(r *podcastStoredJob) { r.SourceVersion = "wrong" },
		"raw translation": func(r *podcastStoredJob) {
			r.RawSegments[0].Translation = "bad"
			r.SourceVersion = canonicalRawVersion(storedPodcast(*r), r.RawSegments)
			for i := range r.Segments {
				r.Segments[i].CanonicalID = r.SourceVersion + ".u" + strconv.Itoa(i)
			}
			for _, step := range r.SummaryWork.Steps {
				for _, c := range []*learningCitation{&step.Narrative[0].Citations[0], &step.Topics[0].KeyPoints[0].Citations[0]} {
					c.EvidenceID = summarySegmentEvidence(storedPodcast(*r), c.SegmentID)[0].ID
				}
			}
		},
		"translated": func(r *podcastStoredJob) { r.Segments[0].Translation = "saved" },
		"no attempt": func(r *podcastStoredJob) { r.SummaryWork.Attempted = false },
		"only":       func(r *podcastStoredJob) { r.SummaryWork.Only = true },
		"rejected":   func(r *podcastStoredJob) { r.Summary.ErrorCode = "summary_invalid_output" },
		"unmarked":   func(r *podcastStoredJob) { r.TranslationPending = false },
		"journal":    func(r *podcastStoredJob) { r.Journal = &translationJournal{} },
		"resume":     func(r *podcastStoredJob) { r.Resume.Complete = false },
		"queued":     func(r *podcastStoredJob) { r.State = "queued" },
		"grant":      func(r *podcastStoredJob) { r.TranslationGrantClaimed = true },
		"claim":      func(r *podcastStoredJob) { r.Claim = ""; r.Lease = time.Time{} },
		"policy":     func(r *podcastStoredJob) { r.RecoveryPolicy = 2 },
		"retry":      func(r *podcastStoredJob) { r.Attempts++ },
		"progress":   func(r *podcastStoredJob) { r.Progress++ },
	} {
		t.Run(name, func(t *testing.T) {
			r := doubleUnknown(t, "synthetic", 1009)
			mutate(&r)
			d := podcastData{Jobs: []podcastStoredJob{r}, Budgets: map[string]podcastBudget{}}
			if finalReductionToken(d, storedPodcast(r)) != "" {
				t.Fatal("unsafe final reduction offer")
			}
			forwardCheck(t, "podcasts/jobs.json", d, false, true)
		})
	}
}

func TestForwardDoublePublic(t *testing.T) {
	p, token, owner, calls := batchFixtureWithSetup(t, true, false, historicalShape)
	row := doubleUnknown(t, owner, 1009)
	d := podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{sessionHash(owner): {Day: "2026-01-01", Attempts: 1}}}
	for _, second := range []bool{false, true} {
		other := inertFailure(t, second, "")
		other.Owner = owner
		other.SummaryWork.ContextHash = summaryEvidenceContext(storedPodcast(other))
		d.Jobs = append(d.Jobs, other)
	}
	forwardCheck(t, "podcasts/jobs.json", d, true, false)
	before, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	path := p.store.lock.path
	if err = os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	// Seed a durable synthetic charge; neither admission nor a denied retry
	// may add a charge or refund an unknown outcome.
	release, err := p.cfg.provider.beginTranslation(owner, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	release()
	quota := filepath.Join(p.cfg.provider.dir, "quotas", sessionHash(owner)+".json")
	charged, err := os.ReadFile(quota)
	if err != nil {
		t.Fatal(err)
	}
	pod := "/v1/podcasts/" + row.ID
	summary := "/v1/learning/episodes/" + row.ID + "/summary"
	for range 2 {
		p.store, err = openPodcastStore(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = p.store.recoverInterrupted(time.Now()); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			method, path, body string
			status             int
		}{
			{"GET", "/v1/podcasts", "", 200}, {"GET", pod, "", 200}, {"GET", summary, "", 200},
			{"POST", pod + "/retry", "", 409}, {"DELETE", pod, "", 409},
			{"POST", pod + "/translation-recovery", `{"action":"continue","token":"stale"}`, 409},
			{"POST", pod + "/translation-recovery", `{"action":"retry","token":"stale","batch_id":"stale","confirm_duplicate_quota":true}`, 409},
			{"POST", summary, `{}`, 409}, {"POST", summary, `{"accept_additional_usage":true,"recovery_token":"stale"}`, 409},
		} {
			h := http.HandlerFunc(p.handle)
			if tc.path == summary {
				h = p.cfg.handleLearning
			}
			w := authCall(h, tc.method, tc.path, tc.body, token)
			if w.Code != tc.status {
				t.Fatalf("%s %s: %d", tc.method, tc.path, w.Code)
			}
			if tc.method == "GET" && tc.path == "/v1/podcasts" {
				var list struct{ Items []podcastJob }
				if json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Items) != len(d.Jobs) {
					t.Fatal("missing jobs")
				}
				found := false
				for _, item := range list.Items {
					if item.ID == row.ID {
						found = item.TranslationRecovery == nil && item.DeletionProhibited && item.TranslationPending
					} else if item.TranslationRecovery == nil {
						t.Fatal("ordinary recovery lost")
					}
				}
				if !found {
					t.Fatal("unsafe list projection")
				}
			}
			if tc.method == "GET" && tc.path == pod {
				var got podcastJob
				if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.TranslationRecovery != nil || !got.DeletionProhibited || !got.TranslationPending {
					t.Fatal("unsafe projection")
				}
			}
			if tc.method == "GET" && tc.path == summary && (!strings.Contains(w.Body.String(), "final_reduction_token") || strings.Contains(w.Body.String(), "recovery_token") || !strings.Contains(w.Body.String(), "summary_outcome_unknown")) {
				t.Fatal("unsafe summary")
			}
		}
		if claimed, e := p.store.claim(time.Now().Add(time.Hour)); e != nil || claimed.ID != "" {
			t.Fatal("claimed", e)
		}
		if after, e := os.ReadFile(quota); e != nil || !bytes.Equal(charged, after) {
			t.Fatal("quota changed")
		}
		if after, e := os.ReadFile(path); e != nil || !bytes.Equal(before, after) || len(*calls) != 0 {
			t.Fatal("mutated or replayed")
		}
	}
}

func TestForwardHistoricalInvalid(t *testing.T) {
	for _, auto := range []string{"0", "1"} {
		t.Run(auto, func(t *testing.T) {
			t.Setenv("PODCAST_AUTO_RETRY", auto)
			t.Setenv("TRANSLATION_MONTHLY_ATTEMPTS", "100")
			p, _, owner, _ := batchFixtureWithSetup(t, true, false, func(t *testing.T, j *podcastJob) { historicalShape(t, j); *j = inertWithSummary(t, *j).podcastJob }, 200)
			queueRemaining(t, p, owner)
			p.process(context.Background(), claimRemaining(t, p))
			j := reviewRow(t, p, owner)
			if j.Journal.Attempts[0].Outcome != "invalid" || (j.State == "completed") != (auto == "1") {
				t.Fatal(j.State, j.Journal.Attempts[0].Outcome)
			}
			raw, err := os.ReadFile(p.store.lock.path)
			if err != nil {
				t.Fatal(err)
			}
			if u, e := validateForward("podcasts/jobs.json", raw); e != nil || !u {
				t.Fatal(j.State, u, e)
			}
			var d podcastData
			if err = json.Unmarshal(raw, &d); err != nil {
				t.Fatal(err)
			}
			r := &d.Jobs[0]
			r.Journal.Attempts[0].Cause = "gateway"
			r.Journal.Seal = r.Journal.digest(storedPodcast(*r))
			forwardCheck(t, "podcasts/jobs.json", d, false, true)
		})
	}
}

func TestForwardHistoricalRecoveryStop(t *testing.T) {
	for _, phase := range []string{"quota", "ambiguous"} {
		t.Run(phase, func(t *testing.T) {
			t.Setenv("PODCAST_AUTO_RETRY", "0")
			p, _, owner, calls := batchFixtureWithSetup(t, true, false, func(t *testing.T, j *podcastJob) {
				historicalShape(t, j)
				*j = inertWithSummary(t, *j).podcastJob
			}, 503)
			check := func() {
				t.Helper()
				raw, err := os.ReadFile(p.store.lock.path)
				if err != nil {
					t.Fatal(err)
				}
				if u, err := validateForward("podcasts/jobs.json", raw); err != nil || !u {
					t.Fatal("expected pinned historical uncertainty", err)
				}
			}
			check()
			queueRemaining(t, p, owner)
			c := claimRemaining(t, p)
			if phase == "quota" {
				t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "8")
			}
			p.process(context.Background(), c)
			j := reviewRow(t, p, owner)
			if j.State != "failed" || !j.TranslationPending || j.TranslationRecovery == nil || j.Journal == nil {
				t.Fatal("missing failed recovery checkpoint")
			}
			if phase == "quota" {
				if len(*calls) != 0 || j.Journal.Attempts != nil {
					t.Fatal("quota stop dispatched")
				}
			} else if len(*calls) != 1 || len(j.Journal.Attempts) != 1 || j.Journal.Attempts[0].Outcome != "unknown" {
				t.Fatal("missing ambiguous dispatch")
			}
			check()
			raw, err := os.ReadFile(p.store.lock.path)
			if err != nil {
				t.Fatal(err)
			}
			writeForwardFixture(t, phase+".json", raw)
			for name, change := range map[string]func(*podcastStoredJob){
				"prefix gap": func(r *podcastStoredJob) { r.Segments[0].Translation = "" },
				"unreceipted": func(r *podcastStoredJob) {
					r.Segments[877].Translation = "extra"
					r.Progress = 50 + 878*49/len(r.Segments)
				},
				"wrong plan": func(r *podcastStoredJob) { r.Journal.Historical = r.Journal.Historical[1:] },
				"lost evidence": func(r *podcastStoredJob) {
					r.SummaryWork.Responses = nil
					r.Journal.HistoricalContext = historicalContext(storedPodcast(*r))
				},
				"wrong owner": func(r *podcastStoredJob) {
					r.Owner = "other"
					r.Journal.HistoricalContext = historicalContext(storedPodcast(*r))
				},
				"bad progress":     func(r *podcastStoredJob) { r.Progress = 100 },
				"active":           func(r *podcastStoredJob) { r.TranslationGrantClaimed = true },
				"unsupported stop": func(r *podcastStoredJob) { r.ErrorCode = "provider_outcome_uncertain"; r.Journal.Attempts = nil },
			} {
				t.Run(name, func(t *testing.T) {
					var d podcastData
					if err := json.Unmarshal(raw, &d); err != nil {
						t.Fatal(err)
					}
					r := &d.Jobs[0]
					change(r)
					r.Journal.Seal = r.Journal.digest(storedPodcast(*r))
					forwardCheck(t, "podcasts/jobs.json", d, false, true)
				})
			}
		})
	}
}

func TestForwardInert(t *testing.T) {
	r := inertFailure(t, false, "")
	j := storedPodcast(r)
	n := j.CreatedAt
	encode := func(row podcastStoredJob) []byte {
		b, e := json.Marshal(podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}})
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	if u, e := validateForward("podcasts/jobs.json", encode(r)); e != nil || !u {
		t.Fatal("single historic marker rejected")
	}
	missing := r
	work := *r.SummaryWork
	work.Responses = nil
	missing.SummaryWork = &work
	if _, e := validateForward("podcasts/jobs.json", encode(missing)); e == nil {
		t.Fatal("accepted original evidence work without response receipts")
	}
	second := inertFailure(t, true, "")
	combined := podcastData{Jobs: []podcastStoredJob{r, second, recoveredLegacySummary(t)}, Budgets: map[string]podcastBudget{sessionHash(j.Owner): {Day: "2026-01-01", Attempts: 4}}}
	for i, want := range []int{9, 25} {
		view, automatic := translationOptions(combined, storedPodcast(combined.Jobs[i]))
		if view == nil || !view.HistoricalUncertainty || len(view.Blocked) != want || len(automatic) != 0 || view.ContinueBatches != 0 {
			t.Fatalf("invalid historical fixture %d", i)
		}
	}
	// Distinct jobs may share a shape. A different whole-batch boundary
	// is also valid when the writer's progress matches it.
	third := inertFailure(t, true, "-shifted")
	for i := range 38 {
		third.Segments[303-i].Translation = ""
	}
	third.Progress = 50 + 266*49/len(third.Segments)
	third.Attempts = 2
	fourth := inertFailure(t, false, "-same-shape")
	combined.Jobs = []podcastStoredJob{second, r, third, fourth, recoveredLegacySummary(t)}
	for count := range len(combined.Jobs) {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			subset := combined
			subset.Jobs = combined.Jobs[:count]
			forwardCheck(t, "podcasts/jobs.json", subset, count > 0, false)
		})
	}
	reset := fourth
	reset.Progress = 50 // Reclaimed before saving another batch.
	forwardCheck(t, "podcasts/jobs.json", podcastData{Jobs: []podcastStoredJob{reset}, Budgets: combined.Budgets}, true, false)
	for _, row := range combined.Jobs[:4] {
		view, automatic := translationOptions(combined, storedPodcast(row))
		if view == nil || !view.HistoricalUncertainty || len(view.Blocked) == 0 || len(automatic) != 0 || view.ContinueBatches != 0 {
			t.Fatal("expected blocked-only historical batches")
		}
	}
	for _, mutate := range []func(*podcastStoredJob){
		func(v *podcastStoredJob) { v.ID = r.ID },
		func(v *podcastStoredJob) { v.URL = r.URL },
		func(v *podcastStoredJob) { v.SourceURL = r.URL },
		func(v *podcastStoredJob) { v.Progress++ },
		func(v *podcastStoredJob) { v.RecoveryAttempts++ },
		func(v *podcastStoredJob) { v.State = "unknown" },
	} {
		bad := combined
		bad.Jobs = append([]podcastStoredJob(nil), combined.Jobs...)
		mutate(&bad.Jobs[3])
		forwardCheck(t, "podcasts/jobs.json", bad, false, true)
	}
	combined.Jobs = append(combined.Jobs, doubleUnknown(t, j.Owner, 1009))
	b, err := json.Marshal(combined)
	if err != nil {
		t.Fatal(err)
	}
	if u, e := validateForward("podcasts/jobs.json", b); !u || e != nil {
		t.Fatal("inert liability not classified", u, e)
	}
	for _, mut := range []func(*podcastStoredJob){func(v *podcastStoredJob) { v.State = "queued" }, func(v *podcastStoredJob) { v.State = "translating" }, func(v *podcastStoredJob) { v.Claim = "" }, func(v *podcastStoredJob) { v.Lease = time.Time{} }, func(v *podcastStoredJob) { v.ResumePending = true }, func(v *podcastStoredJob) { v.TranslationGrantClaimed = true }, func(v *podcastStoredJob) { v.Owner = "other" }, func(v *podcastStoredJob) { v.SourceVersion = "wrong" }, func(v *podcastStoredJob) { v.TranslationPending = false }, func(v *podcastStoredJob) {
		v.Segments = append([]podcastSegment{}, v.Segments...)
		v.Segments[876].Translation = ""
	}} {
		bad := r
		mut(&bad)
		if _, e := validateForward("podcasts/jobs.json", encode(bad)); e == nil {
			t.Fatal("unsafe history accepted")
		}
	}
	path := filepath.Join(t.TempDir(), "jobs.json")
	if e := os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
	st, e := openPodcastStore(path)
	if e != nil {
		t.Fatal(e)
	}
	for _, now := range []time.Time{n, time.Now()} {
		if e := st.recoverInterrupted(now); e != nil {
			t.Fatal(e)
		}
		if got, e := st.claim(now); e != nil || got.ID != "" {
			t.Fatal("claimable", e)
		}
		if after, e := os.ReadFile(path); e != nil || !bytes.Equal(after, b) {
			t.Fatal("history changed")
		}
	}
	writeForwardFixture(t, "fixture.json", b)
}

func writeForwardFixture(t *testing.T, name string, b []byte) {
	t.Helper()
	if out := os.Getenv("KM_SYNTHETIC_FORWARD_DIR"); out != "" {
		f, e := os.OpenFile(filepath.Join(out, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if _, e = f.Write(b); e != nil {
			t.Fatal(e)
		}
	}
}
