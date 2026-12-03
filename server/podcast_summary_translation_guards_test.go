package main

import (
	"testing"
	"time"
)

func TestRejectedImportRecognitionKeepsUnknownFences(t *testing.T) {
	cases := map[string]func(*podcastJob){
		"missing receipt": func(j *podcastJob) { j.SummaryWork.Responses = j.SummaryWork.Responses[:1] },
		"valid receipt":   func(j *podcastJob) { j.SummaryWork.Responses[1].Reason = "valid" },
		"wrong step":      func(j *podcastJob) { j.SummaryWork.Responses[1].Step = 0 },
		"wrong stage":     func(j *podcastJob) { j.SummaryWork.Responses[1].Stage = "reduction" },
		"unknown reason":  func(j *podcastJob) { j.SummaryWork.Responses[1].Reason = "unknown" },
		"invalid digest":  func(j *podcastJob) { j.SummaryWork.Responses[1].OutputDigest = "x" },
		"missing time":    func(j *podcastJob) { j.SummaryWork.Responses[1].ReceivedAt = time.Time{} },
		"out of order":    func(j *podcastJob) { j.SummaryWork.Responses[1].ReceivedAt = time.Unix(1, 0) },
		"extra receipt": func(j *podcastJob) {
			j.SummaryWork.Responses = append(j.SummaryWork.Responses, j.SummaryWork.Responses[1])
		},
		"inflight":               func(j *podcastJob) { j.Summary.State = "generating" },
		"source changed":         func(j *podcastJob) { j.Segments[0].Text = "Changed" },
		"bad checkpoint":         func(j *podcastJob) { j.SummaryWork.Steps[0].Narrative[0].Citations[0].Quote = "invented" },
		"wrong context":          func(j *podcastJob) { j.SummaryWork.ContextHash = "wrong" },
		"summary only":           func(j *podcastJob) { j.SummaryWork.Only = true },
		"replacement attempt":    func(j *podcastJob) { j.SummaryWork.Recovery = &podcastSummaryRecovery{} },
		"legacy translation":     func(j *podcastJob) { j.RecoveryPolicy = 0 },
		"recognition incomplete": func(j *podcastJob) { j.Resume.Complete = false },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			p, j, calls := kribbelBoundaryFixture(t, "summary_outcome_unknown")
			change(&j)
			if podcastSummaryRejectedImport(j) {
				t.Fatal("unsafe recognition")
			}
			j.State = "queued"
			if err := p.store.update(j); err != nil {
				t.Fatal(err)
			}
			if next, err := p.store.claim(time.Now().Add(time.Hour)); err != nil || next.ID != "" {
				t.Fatal("unknown claim escaped")
			}
			if *calls != 0 {
				t.Fatal("provider called")
			}
		})
	}
}
func TestRejectedImportKeepsIndependentTranslationUncertainty(t *testing.T) {
	p, j, _ := kribbelBoundaryFixture(t, "summary_outcome_unknown")
	j.State = "queued"
	j.TranslationPending = true
	if err := p.store.update(j); err != nil {
		t.Fatal(err)
	}
	if next, err := p.store.claim(time.Now().Add(time.Hour)); err != nil || next.ID != "" {
		t.Fatal("translation uncertainty escaped")
	}
	rows, _ := p.store.list(j.Owner)
	for _, row := range rows {
		if row.ID == j.ID && (!row.TranslationPending || row.ErrorCode != "provider_outcome_uncertain") {
			t.Fatal("translation fence erased")
		}
	}
}
func TestRejectedImportKeepsTwinSummaryFence(t *testing.T) {
	p, j, _ := kribbelBoundaryFixture(t, "summary_outcome_unknown")
	j.State = "queued"
	if err := p.store.update(j); err != nil {
		t.Fatal(err)
	}
	if err := p.store.lock.locked(func() error {
		d, e := p.store.read()
		if e != nil {
			return e
		}
		for _, row := range d.Jobs {
			if row.ID == j.ID {
				row.ID = "unknown-twin"
				row.State = "failed"
				row.SummaryWork = &podcastSummaryWork{Attempted: true}
				d.Jobs = append(d.Jobs, row)
				break
			}
		}
		return p.store.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	if next, err := p.store.claim(time.Now().Add(time.Hour)); err != nil || next.ID != "" {
		t.Fatal("twin uncertainty escaped")
	}
}
