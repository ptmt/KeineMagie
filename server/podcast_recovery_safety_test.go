package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPodcastUncertainCannotDeleteAndReimport(t *testing.T) {
	s, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err = s.create("owner", "https://example.com/a.mp3", "de", now); err != nil {
		t.Fatal(err)
	}
	j, err := s.claim(now)
	if err != nil {
		t.Fatal(err)
	}
	j.TranslationPending = true
	if err = s.update(j); err != nil {
		t.Fatal(err)
	}
	if _, err = s.mutate("owner", j.ID, "cancel", now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.mutate("owner", j.ID, "delete", now); err == nil {
		t.Fatal("uncertain identity deleted; reimport would resubmit")
	}
}
func TestPodcastLegacyInterruptedTranslationFailsClosed(t *testing.T) {
	s, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	j := podcastJob{ID: "legacy", Owner: "owner", URL: "https://example.com/a.mp3", State: "translating", Claim: "old", Segments: []podcastSegment{{Start: 0, End: 1, Text: "synthetic"}}}
	if err = s.write(podcastData{Jobs: []podcastStoredJob{{podcastJob: j, Owner: j.Owner, Claim: j.Claim}}, Budgets: map[string]podcastBudget{}}); err != nil {
		t.Fatal(err)
	}
	if err = s.recoverInterrupted(now); err != nil {
		t.Fatal(err)
	}
	next, err := s.claim(now)
	if err != nil {
		t.Fatal(err)
	}
	if next.ID != "" {
		t.Fatal("legacy ambiguous dispatch automatically resubmitted")
	}
	jobs, _ := s.list("owner")
	if jobs[0].State != "failed" || !jobs[0].TranslationPending {
		t.Fatal("legacy uncertainty not retained")
	}
	if _, err = s.mutate("owner", j.ID, "retry", now); err == nil {
		t.Fatal("legacy ambiguity manually replayed")
	}
}
func TestPodcastUncertainSiblingCannotRetryOrClaim(t *testing.T) {
	s, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	original, err := s.create("owner", "https://example.com/a.mp3", "de", now)
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.read()
	if err != nil {
		t.Fatal(err)
	}
	d.Jobs[0].State = "failed"
	d.Jobs[0].TranslationPending = true
	twin := d.Jobs[0]
	twin.ID = "historical-twin"
	twin.TranslationPending = false
	twin.State = "failed"
	d.Jobs = append(d.Jobs, twin)
	if err = s.write(d); err != nil {
		t.Fatal(err)
	}
	if _, err = s.mutate("owner", twin.ID, "retry", now); err == nil {
		t.Error("uncertain sibling bypassed via manual retry")
	}
	d, err = s.read()
	if err != nil {
		t.Fatal(err)
	}
	d.Jobs[1].State = "queued"
	if err = s.write(d); err != nil {
		t.Fatal(err)
	}
	next, err := s.claim(now)
	if err != nil || next.ID != "" {
		t.Fatalf("uncertain sibling %s bypassed by claim %s: %v", original.ID, next.ID, err)
	}
}

func TestPodcastNonterminalResponsesKeepUncertainty(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{{202, `{}`}, {302, `{}`}, {408, `{}`}, {409, `{}`}, {499, `{}`}, {200, "data: {\"type\":\"response.refusal.delta\"}\n\n"}} {
		p := &providerService{client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}}
		_, err := p.translatePodcastBatch(context.Background(), "synthetic", "synthetic", "de", "ru", []podcastTranslationItem{{ID: 1, Text: "synthetic"}})
		var failure *podcastFailure
		if errors.As(err, &failure) && failure.Definite {
			t.Errorf("nonterminal response %d marked definite", tc.status)
		}
	}
}
