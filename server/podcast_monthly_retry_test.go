package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestTranslationMonthlyLimitAcrossDays(t *testing.T) {
	t.Setenv("TRANSLATION_MONTHLY_ATTEMPTS", "2")
	p := &providerService{dir: t.TempDir()}
	now := time.Date(2026, 12, 29, 1, 0, 0, 0, time.UTC)
	for i := 0; i < 4; i++ {
		release, e := p.beginTranslation("owner", now.AddDate(0, 0, i))
		if e == nil {
			release()
		}
		if (e != nil) != (i == 2) {
			t.Fatalf("day %d: unexpected quota result %v", i, e)
		}
	}
}
func TestPodcastGatewayStopsAtThreeRetries(t *testing.T) {
	t.Setenv("TRANSLATION_MONTHLY_ATTEMPTS", "100")
	t.Setenv("PODCAST_AUTO_RETRY", "1")
	p, _, owner, calls := batchFixture(t, true, 503, 503, 503)
	jobs, e := p.store.list(owner)
	if e != nil || len(jobs) != 1 {
		t.Fatal(e)
	}
	j := jobs[0]
	if len(*calls) != 4 || j.State != "failed" || !j.TranslationPending || j.RecoveryAttempts != 3 {
		t.Fatalf("calls %d, state %s, retries %d", len(*calls), j.State, j.RecoveryAttempts)
	}
	var q dailyTranslationQuota
	b, e := os.ReadFile(filepath.Join(p.cfg.provider.dir, "quotas", sessionHash(owner)+".json"))
	if e != nil || json.Unmarshal(b, &q) != nil || q.Attempts != 4 || q.MonthAttempts != 4 {
		t.Fatal("wrong charge", e)
	}
}
func TestPodcastRetryProtectsRemainingSlots(t *testing.T) {
	t.Setenv("TRANSLATION_MONTHLY_ATTEMPTS", "3")
	p := &providerService{dir: t.TempDir()}
	now := time.Now()
	charge, retry, release, e := p.reservePlan("o", now, 2, true)
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	if charge(now) != nil || retry(now) != nil || retry(now) == nil || charge(now) != nil {
		t.Fatal("retry crossed quota or consumed pending slot")
	}
}
func TestPodcastBoundedGatewayRetry(t *testing.T) {
	t.Setenv("TRANSLATION_MONTHLY_ATTEMPTS", "100")
	t.Setenv("PODCAST_AUTO_RETRY", "1")
	p, _, owner, calls := batchFixture(t, true)
	jobs, e := p.store.list(owner)
	if e != nil || len(jobs) != 1 {
		t.Fatal(e)
	}
	if len(*calls) < 2 || !reflect.DeepEqual((*calls)[0], (*calls)[1]) || jobs[0].State != "completed" || jobs[0].Segments[876].Translation != "saved" {
		t.Fatalf("calls %d, state %s", len(*calls), jobs[0].State)
	}
}
