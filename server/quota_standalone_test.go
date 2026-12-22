package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStandaloneTranslationAccounting(t *testing.T) {
	t.Setenv("KEINEMAGIE_STANDALONE", "1")
	t.Setenv("TRANSLATION_DAILY_ATTEMPTS", "100")
	t.Setenv("TRANSLATION_MONTHLY_ATTEMPTS", "")
	p := &providerService{dir: t.TempDir()}
	now := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	name := sessionHash("alice") + ".json"
	path := filepath.Join(p.dir, "quotas", name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{100, 10000} {
		b, _ := json.Marshal(dailyTranslationQuota{Day: "2026-12-01", Attempts: n, Month: "2026-12", MonthAttempts: n})
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		release, err := p.beginTranslation("alice", now)
		if err != nil {
			t.Errorf("after %d: %v", n, err)
			continue
		}
		release()
		b, err = os.ReadFile(path)
		var q dailyTranslationQuota
		if err != nil || json.Unmarshal(b, &q) != nil || q.Attempts != n+1 || q.MonthAttempts != n+1 {
			t.Fatal("accounting lost")
		}
		if _, err = validateForward("providers/quotas/"+name, b); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TRANSLATION_MONTHLY_ATTEMPTS", "10001")
	if _, err := p.beginTranslation("alice", now); err == nil || err.Error() != "monthly quota exceeded" {
		t.Fatal(err)
	}
}
