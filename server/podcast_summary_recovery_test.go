package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func summaryRejectedFixture(t *testing.T) (*podcastService, podcastJob, *int) {
	t.Helper()
	p, j, calls := summaryWorkerFixture(t)
	j.State = "completed"
	j.TranslationPending = true
	j.Summary = &podcastSummary{State: "attention", ErrorCode: "summary_invalid_output", TranscriptHash: podcastTranscriptHash(j)}
	j.SummaryWork = &podcastSummaryWork{Only: true, Attempted: true, Steps: []learningResult{}}
	if e := p.store.update(j); e != nil {
		t.Fatal(e)
	}
	return p, j, calls
}
func summaryRecoveryRequest(p *podcastService, j podcastJob, method, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	p.cfg.podcastSummaryHTTP(w, httptest.NewRequest(method, "/", strings.NewReader(body)), j.Owner, j.ID)
	return w
}
func summaryRecoveryBody(t *testing.T, p *podcastService, j podcastJob) string {
	t.Helper()
	w := summaryRecoveryRequest(p, j, "GET", "")
	var view struct {
		RecoveryToken string `json:"recovery_token"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.RecoveryToken == "" {
		t.Fatalf("missing explicit recovery offer: %d %s", w.Code, w.Body.String())
	}
	b, _ := json.Marshal(map[string]any{"recovery_token": view.RecoveryToken, "accept_additional_usage": true})
	return string(b)
}
func TestSummaryRecoveryExplicitReceiptPreserved(t *testing.T) {
	p, j, calls := summaryRejectedFixture(t)
	body := summaryRecoveryBody(t, p, j)
	if w := summaryRecoveryRequest(p, j, "POST", body); w.Code != 202 {
		t.Fatalf("admit %d %s", w.Code, w.Body.String())
	}
	var e error
	p.store, e = openPodcastStore(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	if w := summaryRecoveryRequest(p, j, "POST", body); w.Code != 202 {
		t.Fatalf("replay %d", w.Code)
	}
	claimed, e := p.store.claim(time.Now())
	if e != nil || claimed.ID == "" {
		t.Fatal("claim", e)
	}
	p.process(context.Background(), claimed)
	w := summaryRecoveryRequest(p, j, "GET", "")
	if !strings.Contains(w.Body.String(), `"state":"completed"`) || *calls != 1 {
		t.Fatalf("result %s calls %d", w.Body.String(), *calls)
	}
	rows, _ := p.store.list(j.Owner)
	for _, row := range rows {
		if row.ID == j.ID {
			b, _ := json.Marshal(row.SummaryWork)
			var work map[string]any
			json.Unmarshal(b, &work)
			receipt, ok := work["recovery"].(map[string]any)
			if !ok || receipt["previous_work"].(map[string]any)["attempted"] != true || !row.TranslationPending {
				t.Fatal("original receipt or translation uncertainty lost")
			}
		}
	}
	if w := summaryRecoveryRequest(p, j, "POST", body); w.Code != 200 || *calls != 1 {
		t.Fatal("completed replay")
	}
}
