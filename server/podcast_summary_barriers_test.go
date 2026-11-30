package main

import (
	"bytes"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSummaryTerminalRejectionRemainsInertUntilExplicitPOST(t *testing.T) {
	p, j, calls := summaryWorkerFixture(t)
	j.State = "failed"
	j.ErrorCode = "provider_outcome_uncertain"
	j.TranslationPending = true
	j.RecoveryPolicy = 0
	j.Summary = &podcastSummary{State: "pending"}
	j.SummaryWork = &podcastSummaryWork{Only: true, Steps: []learningResult{}}
	j.Resume = &podcastResume{Complete: true}
	j.ResumePending = true
	if err := p.store.update(j); err != nil {
		t.Fatal(err)
	}
	if err := p.store.lock.locked(func() error {
		d, e := p.store.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			if d.Jobs[i].ID == j.ID {
				d.Jobs[i].Claim = ""
				d.Jobs[i].Lease = time.Time{}
			}
		}
		return p.store.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(p.store.lock.path)
	if err != nil {
		t.Fatal(err)
	}
	p.store, err = openPodcastStore(p.store.lock.path)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.store.recoverInterrupted(time.Now()); err != nil {
		t.Fatal(err)
	}
	claimed, err := p.store.claim(time.Now())
	if err != nil || claimed.ID != "" {
		t.Fatal("automatic summary retry", err)
	}
	if err = p.store.cleanupMedia(time.Now()); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(p.store.lock.path)
	if !bytes.Equal(before, after) || *calls != 0 {
		t.Fatal("changed terminal receipt or sent work")
	}
	if _, err = p.store.mutate(j.Owner, j.ID, "delete", time.Now()); err == nil {
		t.Fatal("deleted uncertainty")
	}
	if _, err = p.store.mutate(j.Owner, j.ID, "retry", time.Now()); err == nil {
		t.Fatal("translation retry admitted")
	}
	w := httptest.NewRecorder()
	p.cfg.podcastSummaryHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(`{}`)), "other-owner", j.ID)
	if w.Code != 404 {
		t.Fatal("owner gate", w.Code)
	}
	w = httptest.NewRecorder()
	p.cfg.podcastSummaryHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(`{}`)), j.Owner, j.ID)
	if w.Code != 202 {
		t.Fatal("explicit summary admission", w.Code, w.Body.String())
	}
}

func TestSummaryPOSTSourceAndGETStorageErrorsAreTyped(t *testing.T) {
	p, j, _ := summaryWorkerFixture(t)
	j.State = "completed"
	j.Summary.TranscriptHash = "changed-source"
	if err := p.store.update(j); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	p.cfg.podcastSummaryHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(`{}`)), j.Owner, j.ID)
	if w.Code != 409 || !strings.Contains(w.Body.String(), `"code":"summary_source_changed"`) {
		t.Fatalf("source conflict: %d %s", w.Code, w.Body.String())
	}
	if err := os.WriteFile(p.store.lock.path, []byte(`{broken`), 0600); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	p.cfg.podcastSummaryHTTP(w, httptest.NewRequest("GET", "/", nil), j.Owner, j.ID)
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"code":"summary_storage_unavailable"`) {
		t.Fatalf("storage GET: %d %s", w.Code, w.Body.String())
	}
}

func TestSummaryCompletedHistoricalTwinRejectsBeforeQueue(t *testing.T) {
	p, j, _ := summaryWorkerFixture(t)
	j.State = "completed"
	j.Summary = nil
	j.SummaryWork = nil
	j.RecoveryPolicy = 1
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
				twin := row
				twin.ID = "completed-twin"
				d.Jobs = append(d.Jobs, twin)
				break
			}
		}
		return p.store.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	p.cfg.podcastSummaryHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(`{}`)), j.Owner, j.ID)
	if w.Code != 409 || !strings.Contains(w.Body.String(), `"code":"summary_existing_episode"`) {
		t.Fatalf("unclaimable summary accepted: %d %s", w.Code, w.Body.String())
	}
}
