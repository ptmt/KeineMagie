package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// Run through a go test overlay; no production credentials or network.
func TestExportRecoveryProjection(t *testing.T) {
	service, token, owner, _ := batchScenario(t, true, true, 429)
	path := os.Getenv("KM_RECOVERY_JSON")
	load := func() podcastJob {
		rows, err := service.store.list(owner)
		if err != nil || len(rows) != 1 {
			t.Fatal("list", err)
		}
		return rows[0]
	}
	save := func(suffix string, p *podcastService, bearer string, j podcastJob) {
		t.Helper()
		req := httptest.NewRequest("GET", "/v1/podcasts/"+j.ID, nil)
		req.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		p.handle(rec, req)
		data := rec.Body.Bytes()
		if rec.Code != 200 || !json.Valid(data) || bytes.Contains(data, []byte(`"translation_journal"`)) {
			t.Fatal("unsafe projection", suffix, rec.Code)
		}
		if err := os.WriteFile(path+suffix, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save("", service, token, load())
	historical, oldToken, oldOwner, _ := batchFixtureWithSetup(t, true, false, historicalShape)
	old, err := historical.store.list(oldOwner)
	if err != nil || len(old) != 1 {
		t.Fatal("historical", err)
	}
	save(".historical", historical, oldToken, old[0])
	legacy, legacyToken, legacyOwner, _ := legacyReviewFixture(t)
	legacy.process(context.Background(), reviewGrant(t, legacy, legacyOwner, 0))
	save(".legacy", legacy, legacyToken, reviewRow(t, legacy, legacyOwner))
	invalid, invalidToken, invalidOwner, _ := batchFixture(t, true, 200)
	for _, index := range []int{-1, -1, 1} {
		invalid.process(context.Background(), reviewGrant(t, invalid, invalidOwner, index))
	}
	save(".invalid", invalid, invalidToken, reviewRow(t, invalid, invalidOwner))
	for _, action := range []string{"continue", "continue", "gateway", "definite_rejection"} {
		j := load()
		v := j.TranslationRecovery
		if v == nil {
			t.Fatal("missing projection", action)
		}
		in := batchRecoveryRequest{Action: "continue", Token: v.Token}
		if action != "continue" {
			for _, b := range v.Blocked {
				if b.Cause == action {
					in.Action = "retry"
					in.BatchID = b.BatchID
					in.ConfirmDuplicate = true
				}
			}
			if in.BatchID == "" {
				t.Fatal("missing cause", action, v.Blocked[0].Cause)
			}
		}
		if action == "definite_rejection" {
			save(".definite", service, token, j)
		}
		body, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/v1/podcasts/"+j.ID+"/translation-recovery", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		service.handle(rec, req)
		if rec.Code != 202 {
			t.Fatal("admission", action, rec.Code)
		}
		c, err := service.store.claim(time.Now())
		if err != nil || c.ID != j.ID {
			t.Fatal("claim", err)
		}
		service.process(context.Background(), c)
	}
	if load().State != "completed" {
		t.Fatal("not completed")
	}
	save(".completed", service, token, load())
}
