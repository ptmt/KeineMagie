package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestSummaryEvidenceCheckpointFences(t *testing.T) {
	for _, mode := range []string{"valid", "wrong_owner", "wrong_job", "wrong_source", "wrong_language", "wrong_time", "wrong_version", "missing_context", "wrong_quote", "wrong_id", "legacy_mixed", "legacy_valid"} {
		t.Run(mode, func(t *testing.T) {
			j := evidenceTestJob()
			plan, _, err := learningPlanBounded(j, 512)
			if err != nil {
				t.Fatal(err)
			}
			evidence, err := summaryEvidenceForStep(j, plan[0], nil)
			if err != nil {
				t.Fatal(err)
			}
			r, err := summaryDecodeEvidence(evidenceTestWire(t, j, evidence), j, evidence, nil)
			if err != nil {
				t.Fatal(err)
			}
			j.SummaryWork = newSummaryEvidenceWork(j)
			j.SummaryWork.Steps = []learningResult{r}
			switch mode {
			case "wrong_owner":
				j.Owner = "other"
			case "wrong_job":
				j.ID = "other"
			case "wrong_source":
				j.Segments[0].Text += "different"
			case "wrong_language":
				j.TargetLanguage = "other"
			case "wrong_time":
				j.Segments[0].End = 0.9
			case "wrong_version":
				j.SummaryWork.Contract = "future-v2"
			case "missing_context":
				j.SummaryWork.ContextHash = ""
			case "wrong_quote":
				j.SummaryWork.Steps[0].Narrative[0].Citations[0].Quote = "invented"
			case "wrong_id":
				j.SummaryWork.Steps[0].Narrative[0].Citations[0].EvidenceID = "e999.0"
			case "legacy_mixed":
				j.SummaryWork.Contract = ""
				j.SummaryWork.ContextHash = ""
			case "legacy_valid":
				j.SummaryWork.Contract = ""
				j.SummaryWork.ContextHash = ""
				for i := range r.Narrative {
					for k := range r.Narrative[i].Citations {
						r.Narrative[i].Citations[k].EvidenceID = ""
					}
				}
				for i := range r.Topics {
					for k := range r.Topics[i].KeyPoints {
						for n := range r.Topics[i].KeyPoints[k].Citations {
							r.Topics[i].KeyPoints[k].Citations[n].EvidenceID = ""
						}
					}
				}
				j.SummaryWork.Steps[0] = r
			}
			b, _ := json.Marshal(podcastStoredJob{podcastJob: j, Owner: j.Owner, SummaryWork: j.SummaryWork})
			var restored podcastStoredJob
			if json.Unmarshal(b, &restored) != nil {
				t.Fatal("roundtrip")
			}
			want := mode == "valid" || mode == "legacy_valid"
			if got := podcastSummaryStepsValid(storedPodcast(restored), plan); got != want {
				t.Fatalf("valid=%t want=%t", got, want)
			}
		})
	}
}
func TestSummaryEvidenceInvalidSourceHasNoValidContext(t *testing.T) {
	j := podcastJob{}
	j.SummaryWork = newSummaryEvidenceWork(j)
	if summaryWorkContextValid(j) {
		t.Fatal("empty digest is not a valid source context")
	}
}

func TestSummaryEvidenceHistoricalContextMismatchFencesConsent(t *testing.T) {
	_, j, _ := summaryConsumedFixture(t)
	old := j.SummaryWork.Recovery.PreviousWork
	old.Contract = summaryEvidenceVersion
	old.ContextHash = "wrong-owner-context"
	if podcastSummaryRecoveryToken(podcastData{}, j) != "" {
		t.Fatal("mismatched historical context offered new consent")
	}
}

func TestSummaryEvidenceRecoveryBindsNewContext(t *testing.T) {
	p, j, _ := summaryRejectedFixture(t)
	var d podcastData
	if err := p.store.lock.locked(func() error { var e error; d, e = p.store.read(); return e }); err != nil {
		t.Fatal(err)
	}
	expected := learningDigest([]any{"summary-recovery-v2", summaryEvidenceContext(j), j.Owner, j.ID, j.Summary, j.SummaryWork})
	if podcastSummaryRecoveryToken(d, j) != expected {
		t.Fatal("consent not bound to admitted new prompt/plan context")
	}
}

func TestSummaryEvidenceChangedContextStopsBeforeProvider(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.SummaryWork = newSummaryEvidenceWork(j)
	j.SummaryWork.ContextHash = "changed"
	if err := p.summarizeImport(context.Background(), &j); err == nil {
		t.Fatal("context accepted")
	}
	if *calls != 0 {
		t.Fatal("mismatched context dispatched")
	}
}
