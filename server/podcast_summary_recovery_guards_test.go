package main

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSummaryRecoveryAdmissionGuards(t *testing.T) {
	for _, mode := range []string{"unknown", "missing_consent", "stale_token", "changed_source", "historical_twin", "wrong_owner", "invalid_checkpoint", "over_bound"} {
		t.Run(mode, func(t *testing.T) {
			p, j, calls := summaryRejectedFixture(t)
			body := summaryRecoveryBody(t, p, j)
			if mode == "missing_consent" {
				body = strings.Replace(body, `"accept_additional_usage":true`, `"accept_additional_usage":false`, 1)
			}
			if mode == "stale_token" {
				body = `{"recovery_token":"stale","accept_additional_usage":true}`
			}
			if e := p.store.lock.locked(func() error {
				d, e := p.store.read()
				if e != nil {
					return e
				}
				for i := range d.Jobs {
					row := &d.Jobs[i]
					if row.ID != j.ID {
						continue
					}
					switch mode {
					case "unknown":
						row.Summary.ErrorCode = "summary_outcome_unknown"
					case "changed_source":
						row.Segments[0].Text += " changed"
					case "invalid_checkpoint":
						row.SummaryWork.Steps = []learningResult{{}}
					case "historical_twin":
						twin := *row
						twin.ID = "historical-twin"
						twin.State = "failed"
						d.Jobs = append(d.Jobs, twin)
					case "over_bound":
						s := row.Segments[0]
						row.Segments = make([]podcastSegment, 40)
						for n := range row.Segments {
							row.Segments[n] = s
							row.Segments[n].Text = strings.Repeat("a", 12000)
							row.Segments[n].Start = float64(n)
							row.Segments[n].End = float64(n + 1)
						}
						row.Summary.TranscriptHash = podcastTranscriptHash(storedPodcast(*row))
					}
					break
				}
				return p.store.write(d)
			}); e != nil {
				t.Fatal(e)
			}
			if mode == "wrong_owner" {
				j.Owner = "other"
			}
			if w := summaryRecoveryRequest(p, j, "POST", body); w.Code != 409 && w.Code != 404 {
				t.Fatalf("unsafe admission %d", w.Code)
			}
			if *calls != 0 {
				t.Fatal("provider called during admission")
			}
		})
	}
}

func TestSummaryRecoveryConcurrentReplay(t *testing.T) {
	p, j, calls := summaryRejectedFixture(t)
	body := summaryRecoveryBody(t, p, j)
	var wg sync.WaitGroup
	codes := make(chan int, 8)
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() { defer wg.Done(); codes <- summaryRecoveryRequest(p, j, "POST", body).Code }()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != 202 {
			t.Fatal(code)
		}
	}
	var e error
	p.store, e = openPodcastStore(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	if e := p.store.recoverInterrupted(time.Now()); e != nil {
		t.Fatal(e)
	}
	claimed, e := p.store.claim(time.Now())
	if e != nil || claimed.ID == "" {
		t.Fatal("claim", e)
	}
	p.process(context.Background(), claimed)
	if *calls != 1 {
		t.Fatal("duplicate plan", *calls)
	}
}

func TestSummaryRecoveryRejectsCorruptSavedCheckpoint(t *testing.T) {
	p, j, _ := summaryRejectedFixture(t)
	if e := p.store.lock.locked(func() error {
		d, e := p.store.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			row := &d.Jobs[i]
			if row.ID == j.ID {
				for n := 0; n < 512; n++ {
					s := row.Segments[0]
					s.Start = float64(n + 10)
					s.End = s.Start + 1
					row.Segments = append(row.Segments, s)
				}
				row.Summary.TranscriptHash = podcastTranscriptHash(storedPodcast(*row))
				row.SummaryWork.Steps = []learningResult{{}}
			}
		}
		return p.store.write(d)
	}); e != nil {
		t.Fatal(e)
	}
	w := summaryRecoveryRequest(p, j, "GET", "")
	if strings.Contains(w.Body.String(), "recovery_token") {
		t.Fatal("offered recovery with invalid saved checkpoint")
	}
}
