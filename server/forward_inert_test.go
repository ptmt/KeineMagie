package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestForwardInert(t *testing.T) {
	n := time.Unix(100000, 0).UTC()
	j := podcastJob{ID: "synthetic", Owner: "synthetic", URL: "https://example.org/h", SourceLanguage: "de", TargetLanguage: "ru", CreatedAt: n, UpdatedAt: n.Add(time.Hour)}
	historicalShape(t, &j)
	j.Resume = &podcastResume{Digest: sessionHash("audio"), Bytes: 1000, End: 2488, Config: "base:v1:de", Complete: true}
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
		j.SummaryWork.Steps = append(j.SummaryWork.Steps, r)
		j.Summary.Result = &r
	}
	if _, err := forwardSummary(j); err != nil || !forwardTranscript(j) {
		t.Fatal("control invalid", err, forwardTranscript(j))
	}
	t.Log("valid summary steps", len(plan), "historical 877/1244 canonical", len(j.Segments), "policy", j.RecoveryPolicy)
	r := podcastStoredJob{podcastJob: j, Owner: j.Owner, Resume: j.Resume, SummaryWork: j.SummaryWork, Claim: "synthetic", Lease: n.Add(125 * time.Minute)}
	encode := func(row podcastStoredJob) []byte {
		b, e := json.Marshal(podcastData{Jobs: []podcastStoredJob{row}, Budgets: map[string]podcastBudget{}})
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	b := encode(r)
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
	if out := os.Getenv("KM_SYNTHETIC_FORWARD_DIR"); out != "" {
		f, e := os.OpenFile(filepath.Join(out, "fixture.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if _, e = f.Write(b); e != nil {
			t.Fatal(e)
		}
	}
}
