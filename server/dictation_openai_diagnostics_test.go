package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"sync/atomic"
	"testing"
)

func TestDictationCompletedUsageDiagnostics(t *testing.T) {
	for _, tc := range []struct{ mode, reason string }{
		{"wrong-narration", "transcript_mismatch"},
		{"invalid-base64", "invalid_stream"},
		{"oversize-audio", "invalid_stream"},
		{"no-audio", "audio_incomplete"},
		{"cancel-after-receipt", "context_canceled"},
		{"complete", ""},
		{"cancelled", ""},
		{"wrong-response", ""},
		{"receipt-write-failure", ""},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			root := t.TempDir()
			ticket, err := dictationReserveMonthly(root)
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			endpoint := dictationAttemptWire(t, tc.mode, nil, &calls)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cfg := dictationOpenAIConfig{key: "synthetic-key", model: "gpt-realtime-2.1-mini", seconds: 10, tokens: 100, timeout: 3}
			cfg.completedUsage = func(id string, u dictationSpeechUsage) error {
				if tc.mode == "receipt-write-failure" {
					return errors.New("private storage detail")
				}
				err := dictationRecordCompletedUsage(root, ticket, id, u)
				if tc.mode == "cancel-after-receipt" {
					cancel()
				}
				return err
			}
			var logs bytes.Buffer
			defer log.SetOutput(log.Writer())
			defer log.SetFlags(log.Flags())
			defer log.SetPrefix(log.Prefix())
			log.SetOutput(&logs)
			log.SetFlags(0)
			log.SetPrefix("")
			wav, err := dictationRealtime(ctx, cfg, "Hallo.", endpoint)
			if calls.Load() != 1 {
				t.Fatal("expected one connection")
			}
			if tc.mode == "complete" {
				if err != nil || !bytes.HasPrefix(wav, []byte("RIFF")) {
					t.Fatal("missing WAV")
				}
			} else if err != errDictationSpeech || wav != nil {
				t.Fatal("expected rejection without WAV")
			}
			found := false
			if err := dictationAttemptLedgers(root, func(month string, d *dictationMonthlyLedger) error {
				if month != ticket.month || len(d.Entries) != 1 || d.Entries[0].ID != ticket.id {
					t.Fatal("unexpected ledger entry")
				}
				found = true
				settled := d.Entries[0].Settlement != nil
				if settled != (tc.reason != "" || tc.mode == "complete") {
					t.Fatal("unexpected settlement")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if !found {
				t.Fatal("missing ledger entry")
			}
			want := ""
			if tc.reason != "" {
				want = "dictation speech usage=completed audio=rejected reason=" + tc.reason + "\n"
			}
			if logs.String() != want {
				t.Errorf("got log %q, want %q", logs.String(), want)
			}
		})
	}
}
