package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSpokenStartupReadsPackagedDecoderWithoutActivatingBilling(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("COACH_TRANSCRIPTION_PROVIDER", "")
	t.Setenv("COACH_TRANSCRIPTION_DECODER", "/app/spoken-ffmpeg")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.spokenDecoder != "/app/spoken-ffmpeg" {
		t.Fatal("packaged decoder not wired at production startup")
	}
	if cfg.spokenAvailable() {
		t.Fatal("decoder activated paid transcription")
	}
}

func TestSpokenUnsupportedUsageEvidenceSurvivesIndependently(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
	if err := cfg.spokenBudgetIntent("o", "r", 1, 4500, time.Now()); err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"type":"duration","seconds":1,"extra":0}`)
	if err := cfg.spokenBudgetSettle("o", "r", raw); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(cfg.spokenBudgetPath())
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Attempts []map[string]any `json:"attempts"`
	}
	if err = json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	a := d.Attempts[0]
	if a["usage_receipt"] != string(raw) || a["usage_sha256"] == "" || a["usage_bytes"] != float64(len(raw)) {
		t.Fatal("raw unsupported billing receipt discarded")
	}
	if a["state"] != "intent" || a["charged"] != float64(4500) {
		t.Fatal("unsupported receipt released liability")
	}
	if _, err = cfg.spokenBudgetRead(); err != nil {
		t.Fatal(err)
	}
	if err = cfg.spokenBudgetSettle("o", "r", raw); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(cfg.spokenBudgetPath())
	if !bytes.Equal(b, after) {
		t.Fatal("identical receipt rewrote ledger")
	}
}

func TestSpokenLedgerRejectsUnboundedOrInconsistentDurationProof(t *testing.T) {
	for _, bad := range []string{strings.Repeat(" ", 40) + "0.001", "0.002"} {
		cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
		if err := cfg.spokenBudgetIntent("o", "r", 1, 4500, time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := cfg.spokenBudgetSettle("o", "r", json.RawMessage(`{"type":"duration","seconds":0.001}`)); err != nil {
			t.Fatal(err)
		}
		d, err := cfg.spokenBudgetRead()
		if err != nil {
			t.Fatal(err)
		}
		d.Attempts[0].UsageSeconds = bad
		if err = learningAtomicJSON(cfg.spokenBudgetPath(), d); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(cfg.spokenBudgetPath())
		if _, err = cfg.spokenBudgetRead(); err == nil {
			t.Fatal("unbounded or inconsistent duration proof accepted")
		}
		after, _ := os.ReadFile(cfg.spokenBudgetPath())
		if !bytes.Equal(before, after) {
			t.Fatal("invalid ledger mutated")
		}
	}
}

func TestSpokenAllTerminalReceiptsHaveStorageHeadroom(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
	raw := `"` + strings.Repeat("<", 1022) + `"`
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
	d := spokenBudgetLedger{Version: 1, Attempts: []spokenBudgetAttempt{}}
	for i := 0; i < spokenLedgerMax; i++ {
		id := fmt.Sprintf("%04d", i) + strings.Repeat("\x01", 124)
		d.Attempts = append(d.Attempts, spokenBudgetAttempt{Owner: sessionHash("o"), Request: id, Model: "gpt-transcribe", Month: "2026-11", Rate: spokenRateRevision, Hold: 4500, Charged: 4500, State: "intent", UsageReceipt: raw, UsageSHA256: digest, UsageBytes: len(raw)})
	}
	if err := learningAtomicJSON(cfg.spokenBudgetPath(), d); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.spokenBudgetRead(); err != nil {
		t.Fatal("terminal receipt growth made admitted ledger unreadable", err)
	}
}

func TestSpokenDifferentReceiptWithSameRoundedCostRejected(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json")}
	if err := cfg.spokenBudgetIntent("o", "r", 1, 4500, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := cfg.spokenBudgetSettle("o", "r", json.RawMessage(`{"type":"duration","seconds":0.001}`)); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(cfg.spokenBudgetPath())
	if err := cfg.spokenBudgetSettle("o", "r", json.RawMessage(`{"type":"duration","seconds":0.002}`)); err == nil {
		t.Fatal("different receipt silently accepted")
	}
	after, _ := os.ReadFile(cfg.spokenBudgetPath())
	if !bytes.Equal(before, after) {
		t.Fatal("conflicting receipt changed ledger")
	}
}
