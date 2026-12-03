package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRejectedSummaryAllowsAlreadyAdmittedTranslationRecovery(t *testing.T) {
	p, j, calls := kribbelBoundaryFixture(t, "summary_invalid_output")
	retained := learningDigest(j.SummaryWork)
	p.cfg.provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v1/models" {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"models":[{"slug":"gpt-4o","visibility":"list"}]}`))}, nil
		}
		*calls++
		output := `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"segments\":[]}"}]}]}}` + "\n\n"
		if *calls > 1 {
			output = podcastFixtureTranslationSSE(r)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(output))}, nil
	})
	p.process(context.Background(), j)
	rows, _ := p.store.list(j.Owner)
	for _, row := range rows {
		if row.ID == j.ID && (row.State != "queued" || row.RecoveryAttempts != 2 || row.TranslationPending || learningDigest(row.SummaryWork) != retained) {
			t.Fatal("definite translation rejection did not retain continuation")
		}
	}
	reopened, err := openPodcastStore(p.store.lock.path)
	if err != nil {
		t.Fatal(err)
	}
	p.store = reopened
	if err = p.store.recoverInterrupted(time.Now()); err != nil {
		t.Fatal(err)
	}
	next, err := p.store.claim(time.Now().Add(time.Hour))
	if err != nil || next.ID != j.ID {
		t.Fatal("admitted continuation stranded")
	}
	p.process(context.Background(), next)
	rows, _ = p.store.list(j.Owner)
	for _, row := range rows {
		if row.ID == j.ID && (row.State != "completed" || row.Summary.ErrorCode != "summary_invalid_output" || learningDigest(row.SummaryWork) != retained) {
			t.Fatal("summary receipt lost")
		}
	}
	batches, _ := podcastTranslationBatches(j.Segments)
	if *calls != len(batches)+1 {
		t.Fatal("unexpected resend", *calls)
	}
}
