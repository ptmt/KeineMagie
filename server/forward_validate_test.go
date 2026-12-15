package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestForwardStores(t *testing.T) {
	h := sessionHash("synthetic")
	receipt := "providers/translation-receipts/" + h + "/" + h + ".json"
	for _, tc := range []struct {
		path, body     string
		uncertain, bad bool
	}{
		{"history.json", "[]", false, false},
		{"history.json", "null", false, true},
		{"users/" + h + ".json", "[{}]", false, true},
		{"../history.json", "[]", false, true},
		{"users/x.json", "[]", false, true},
		{"auth.json", `{"users":{},"sessions":{}}`, false, false},
		{"auth.json", `{"Users":{},"sessions":{}}`, false, true},
		{"auth.json", `{"users":{},"sessions":null}`, false, true},
		{"auth.json", `{"users":{},"sessions":{"` + h + `":{"user_id":"x","expires_at":"2020-01-01T00:00:00Z"}}}`, false, true},
		{receipt, `{"digest":"` + h + `"}`, true, false},
		{receipt, `{"digest":"` + h + `","completed":true}`, false, false},
		{receipt, `{"digest":"` + h + `","completed":null}`, false, true},
		{receipt, `{"digest":"` + h + `","completed":true,"future":1}`, false, true},
		{"podcasts/jobs.json", `{"jobs":[],"budgets":{}}`, false, false},
		{"podcasts/jobs.json", `{"jobs":[]}`, false, true},
		{"learning/" + h + ".json", `{"profiles":{},"vocabulary":[]}`, false, false},
		{"coach/" + h + ".json", `{"turns":[],"receipts":[]}`, false, false},
		{"translation-profiles/" + h + ".json", `{"revision":0,"items":[]}`, false, false},
		{"providers/quotas/" + h + ".json", `{"day":"2025-02-29","attempts":1}`, false, true},
		{"dictations/paid-months/2026-02.json", `{"entries":[]}`, false, false},
		{"dictations/paid-months/2026-13.json", `{"entries":[]}`, false, true},
		{"coach-transcription-budget.json", `{"version":1,"attempts":[]}`, false, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			u, e := validateForward(tc.path, []byte(tc.body))
			if (e != nil) != tc.bad || u != tc.uncertain {
				t.Errorf("got %v %v", u, e)
			}
		})
	}
}

func forwardCheck(t *testing.T, path string, v any, uncertain, bad bool) {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	u, e := validateForward(path, b)
	if (e != nil) != bad || u != uncertain {
		t.Fatalf("got %v %v", u, e)
	}
}

func TestForwardPodcast(t *testing.T) {
	now := time.Unix(1, 0).UTC()
	j := podcastStoredJob{Owner: "owner", podcastJob: podcastJob{ID: "one", URL: "https://example.org/a", SourceLanguage: "de", TargetLanguage: "ru", State: "completed", CreatedAt: now, UpdatedAt: now, Progress: 100, Attempts: 1, RecoveryPolicy: 2, Segments: []podcastSegment{{Text: "a", Translation: "b", End: 1}}}}
	check := func(u, bad bool, jobs ...podcastStoredJob) {
		t.Helper()
		forwardCheck(t, "podcasts/jobs.json", podcastData{Jobs: jobs, Budgets: map[string]podcastBudget{}}, u, bad)
	}
	j.Journal = &translationJournal{Generation: "gen", Attempts: []translationAttempt{{Positions: []int{0}, Outcome: "saved", Action: "import", ModelHash: learningDigest("m")}}}
	seal := func() { j.Journal.Seal = j.Journal.digest(storedPodcast(j)) }
	seal()
	check(false, false, j)
	for _, change := range []func(*podcastStoredJob){
		func(v *podcastStoredJob) { v.State = "queued" },
		func(v *podcastStoredJob) { v.ResumePending = true },
		func(v *podcastStoredJob) { v.Claim = "x" },
		func(v *podcastStoredJob) { v.Owner = "changed" },
		func(v *podcastStoredJob) { v.Summary = &podcastSummary{State: "pending"} },
	} {
		v := j
		change(&v)
		check(false, true, v)
	}
	check(false, true, j, j)
	j.Journal.Queued = &batchRecoveryRequest{Action: "retry"}
	seal()
	check(false, true, j)
	j.Journal.Queued = nil
	j.Journal.Attempts = append([]translationAttempt{{Positions: []int{0}, Outcome: "unknown", Cause: "gateway", Action: "import", ModelHash: learningDigest("m")}}, j.Journal.Attempts...)
	seal()
	check(true, false, j)
	twin := j
	twin.ID = "two"
	twin.Journal = nil
	twin.RecoveryPolicy = 0
	check(false, true, j, twin)
	j.Journal.Attempts[0].Positions = []int{2}
	seal()
	check(false, true, j)
}

func TestForwardForeground(t *testing.T) {
	h := sessionHash("owner")
	d := coachData{Turns: []coachTurn{{ID: "turn", State: "pending", At: time.Unix(1, 0)}}, Receipts: []coachReceipt{}}
	forwardCheck(t, "coach/"+h+".json", d, true, false)
	b, _ := json.Marshal(d)
	for _, replacement := range []string{`"State":"pending"`, `"state":null`, `"state":"other"`, `"state":"pending","extra":false`} {
		raw := strings.Replace(string(b), `"state":"pending"`, replacement, 1)
		if _, e := validateForward("coach/"+h+".json", []byte(raw)); e == nil {
			t.Error(replacement)
		}
	}
}

func TestForwardPaidStores(t *testing.T) {
	h := sessionHash("owner")
	const month = "dictations/paid-months/2026-03.json"
	entry := dictationMonthlyEntry{ID: strings.Repeat("a", 32), OwnerHash: h, MicroUSD: dictationAttemptMicroUSD, Attempt: &dictationAttempt{Version: 1, Key: sessionHash("asset"), State: "prepared"}}
	ledger := dictationMonthlyLedger{AttemptPolicy: 1, Entries: []dictationMonthlyEntry{entry}}
	forwardCheck(t, month, ledger, true, false)
	a := entry.Attempt
	a.State = "attempted"
	a.Day = "2026-03-02"
	a.Characters = 10
	a.Seconds = 4
	forwardCheck(t, month, ledger, true, false)
	a.State = "completed"
	forwardCheck(t, month, ledger, false, true)
	ledger.Entries[0].Usage = &dictationSpeechUsage{}
	ledger.Entries[0].Settlement = &dictationSettlement{Version: 1, Model: "gpt-realtime-2.1-mini", Status: "completed", Currency: "USD", RateCard: dictationRateCard, ResponseID: "r", Month: "2026-03", ReservationID: entry.ID}
	forwardCheck(t, month, ledger, false, false)
	ledger.Entries[0].Settlement.ReservationID = "other"
	forwardCheck(t, month, ledger, false, true)
	const spoken = "coach-transcription-budget.json"
	budget := spokenBudgetLedger{Version: 1, Attempts: []spokenBudgetAttempt{{Owner: h, Request: "id", Model: "gpt-transcribe", Month: "2026-03", Rate: spokenRateRevision, Hold: 4500, Charged: 4500, State: "intent"}}}
	forwardCheck(t, spoken, budget, true, false)
	v := &budget.Attempts[0]
	v.State = "settled"
	v.UsageReceipt = `{"type":"duration","seconds":1}`
	v.UsageSHA256 = sessionHash(v.UsageReceipt)
	v.UsageBytes = len(v.UsageReceipt)
	v.UsageSeconds = "1"
	v.Charged = 75
	forwardCheck(t, spoken, budget, false, false)
	v.Charged++
	forwardCheck(t, spoken, budget, false, true)
}

func TestForwardHistoryAndDictation(t *testing.T) {
	h := sessionHash("owner")
	now := time.Unix(1, 0).UTC()
	r := translationRecord{ID: "one", CreatedAt: now, translationInput: translationInput{Text: "Test", SourceLanguage: "de", TargetLanguage: "ru"}, translationResult: translationResult{Translation: "Тест", Idioms: []idiom{}, Patterns: []pattern{}, Vocabulary: []vocabularyItem{}}, Followups: []translationFollowup{{RequestID: "request", Question: "why", Answer: "because", CreatedAt: now}}}
	forwardCheck(t, "users/"+h+".json", []translationRecord{r}, false, false)
	forwardCheck(t, "history.json", []translationRecord{r, r}, false, true)
	r.Followups[0].Selection = &translationSelection{Field: "source", Start: -1}
	forwardCheck(t, "history.json", []translationRecord{r}, false, true)
	path := "dictations/" + h + "/history.json"
	d := dictationData{Items: []dictationRecord{{ID: "one", Title: "Test", Text: "Test.", Created: now.Format(time.RFC3339), Language: "de", Mode: "whole", Plan: dictationPlan("Test."), Ready: []int{}}}}
	forwardCheck(t, path, d, false, false)
	d.Items[0].Playback.Active = &dictationListen{ID: "active"}
	forwardCheck(t, path, d, false, true)
}

func TestForwardSummaryReceipts(t *testing.T) {
	now := time.Unix(1, 0).UTC()
	row := podcastStoredJob{Owner: "owner", podcastJob: podcastJob{ID: "one", URL: "https://example.org/a", SourceLanguage: "de", TargetLanguage: "ru", State: "completed", CreatedAt: now, UpdatedAt: now, Progress: 100, Attempts: 1, Segments: []podcastSegment{{Text: "a", Translation: "b", End: 1}}}}
	row.Summary = &podcastSummary{State: "attention", ErrorCode: "summary_invalid_output", TranscriptHash: podcastTranscriptHash(storedPodcast(row))}
	row.SummaryWork = &podcastSummaryWork{Attempted: true, Steps: []learningResult{}, Responses: []podcastSummaryResponse{{Stage: "leaf", Model: "m", ReceivedAt: now, OutputDigest: learningDigest("x"), OutputBytes: 1, Reason: "schema"}}}
	d := podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}}
	forwardCheck(t, "podcasts/jobs.json", d, true, false)
	row.SummaryWork.Responses[0].Step = 9
	forwardCheck(t, "podcasts/jobs.json", d, false, true)
}

func TestForwardAliasesAndLegacy(t *testing.T) {
	now := time.Unix(1, 0).UTC()
	j := podcastStoredJob{Owner: "user", podcastJob: podcastJob{
		ID: "a", URL: "https://example.org/a", SourceLanguage: "de", TargetLanguage: "ru",
		State: "failed", CreatedAt: now, UpdatedAt: now, Segments: []podcastSegment{{Text: "a", End: 1}},
	}}
	check := func(bad bool, jobs ...podcastStoredJob) {
		t.Helper()
		forwardCheck(t, "podcasts/jobs.json", podcastData{Jobs: jobs, Budgets: map[string]podcastBudget{}}, false, bad)
	}
	check(true, j)
	j.ErrorCode = "provider_invalid_output"
	check(false, j)
	j.RecoveryPolicy = 1
	other := j
	other.ID = "b"
	other.URL = "https://example.org/b"
	other.SourceURL = j.URL
	check(true, j, other)
	check(true, other, j)
	other.Owner = "other"
	check(false, j, other)
	other.Owner = j.Owner
	other.SourceURL = ""
	other.URL = j.URL
	j.RecoveryPolicy = 2
	other.RecoveryPolicy = 2
	j.FeedID = "feed"
	other.FeedID = j.FeedID
	j.EpisodeID = "one"
	other.EpisodeID = "two"
	check(false, j, other)
	other.EpisodeID = j.EpisodeID
	other.URL = "https://example.org/b"
	check(true, j, other)
	j.TranslationPending = true
	check(true, j)
}

func TestForwardAdditionalPaths(t *testing.T) {
	h := sessionHash("owner")
	for _, tc := range []struct {
		path, body string
		bad        bool
	}{
		{"providers/quotas/" + h + ".json", `{"day":"2026-03-01","attempts":2}`, false},
		{"dictations/paid-budget.json", `{"day":"2026-03-01","requests":1,"characters":20,"reserved_seconds":10}`, false},
		{"learning/" + h + "/" + h + ".json", `{"steps":[]}`, false},
		{"learning/" + h + "/" + h + ".json", `{"steps":[{"narrative":[{"text":"x","citations":[]}],"topics":[{"title":"t","key_points":[]}],"recommendations":[]}]}`, true},
		{"history.json", `[] []`, true},
		{"history.json", `[null]`, true},
		{"providers/" + h + ".enc", `{}`, true},
		{"providers/quotas/" + strings.ToUpper(h) + ".json", `{"day":"2026-03-01","attempts":2}`, true},
		{"auth.json", `{"users":{"https://appleid.apple.com\u0000synthetic":"user"},"sessions":{"` + h + `":{"user_id":"user","expires_at":"2026-03-01T00:00:00Z"}}}`, false},
	} {
		u, e := validateForward(tc.path, []byte(tc.body))
		if u || (e != nil) != tc.bad {
			t.Errorf("%s got %v %v", tc.path, u, e)
		}
	}
}

func TestForwardHistoricalJournal(t *testing.T) {
	now := time.Unix(1, 0).UTC()
	j := podcastJob{ID: "historical", Owner: "owner", URL: "https://example.org/h", SourceLanguage: "de", TargetLanguage: "ru",
		State: "completed", CreatedAt: now, UpdatedAt: now, Progress: 100, Attempts: 1, RecoveryPolicy: 2, SegmentationVersion: canonicalVersion,
		Resume: &podcastResume{Digest: sessionHash("audio"), Bytes: 1000, End: 130, Config: "base:v1:de", Complete: true}}
	for i := range 65 {
		j.Segments = append(j.Segments, podcastSegment{Start: float64(2 * i), End: float64(2*i + 1), Text: "Ein Satz."})
	}
	if e := canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	plan, e := podcastTranslationBatches(j.Segments)
	if e != nil || len(plan) != 2 {
		t.Fatal("expected two batches")
	}
	for i := range j.Segments {
		j.Segments[i].Translation = "Перевод."
	}
	evidence := summarySegmentEvidence(j, 0)[0]
	point := learningPoint{Text: "Example", Citations: []learningCitation{{EvidenceID: evidence.ID, Quote: evidence.Text, End: j.Segments[0].End}}}
	result := learningResult{Narrative: []learningPoint{point}, Topics: []learningTopic{{Title: "Topic", KeyPoints: []learningPoint{point}}}, Recommendations: []learningRecommendation{}}
	j.SummaryWork = newSummaryEvidenceWork(j)
	j.SummaryWork.Steps = []learningResult{result}
	j.SummaryWork.Responses = []podcastSummaryResponse{{Stage: "leaf", Model: "synthetic", ReceivedAt: now, OutputDigest: learningDigest("x"), OutputBytes: 1, Reason: "valid"}}
	j.Summary = &podcastSummary{State: "completed", TranscriptHash: podcastTranscriptHash(j), Result: &result}
	l := &translationJournal{Generation: "historical", HistoricalContext: historicalContext(j), IncompleteHistory: true, Historical: [][]int{{64}},
		Attempts: []translationAttempt{{Positions: []int{64}, Action: "retry", Outcome: "saved", ModelHash: learningDigest("model")}}}
	row := podcastStoredJob{podcastJob: j, Owner: j.Owner, Journal: l, Resume: j.Resume, SummaryWork: j.SummaryWork}
	check := func(bad bool) {
		t.Helper()
		l.Seal = l.digest(storedPodcast(row))
		forwardCheck(t, "podcasts/jobs.json", podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}}, !bad, bad)
	}
	check(false)
	l.Attempts[0].Positions = []int{0}
	check(true)
	l.Attempts[0].Positions = []int{64}
	l.HistoricalContext = sessionHash("unrelated")
	check(true)
}
