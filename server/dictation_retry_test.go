package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDictationExplicitRetry(t *testing.T) {
	for _, mode := range []string{"complete", "wrong-narration", "disconnect"} {
		t.Run(mode, func(t *testing.T) {
			dictationPaidTestConfig(t)
			cfg, call := dictationTestAPI(t)
			for _, id := range []string{"wire", "other"} {
				if w := call("POST", "", `{"id":"`+id+`","title":"Test","text":"Hallo.","language":"de"}`); w.Code != 200 {
					t.Fatal(w.Code)
				}
			}
			var calls atomic.Int32
			first := dictationAttemptWire(t, "wrong-narration", nil, &calls)
			second := dictationAttemptWire(t, mode, nil, &calls)
			cfg.dictationSpeech = func(ctx context.Context, c dictationOpenAIConfig, text string) ([]byte, error) {
				if calls.Load() == 0 {
					return dictationRealtime(ctx, c, text, first)
				}
				save := c.completedUsage
				c.completedUsage = func(id string, u dictationSpeechUsage) error { return save("second-"+id, u) }
				return dictationRealtime(ctx, c, text, second)
			}
			path := "/wire/audio/0"
			w := call("POST", path, `{"revision":0}`)
			var offer struct {
				Token string `json:"retry_token"`
			}
			if w.Code != 409 || json.Unmarshal(w.Body.Bytes(), &offer) != nil || len(offer.Token) != 64 {
				t.Fatal(w.Code, w.Body)
			}
			body := `{"revision":0,"retry_token":"` + offer.Token + `"}`
			for _, p := range [][2]string{{path, `{}`}, {path, strings.Replace(body, offer.Token, "invalid", 1)}, {path, strings.Replace(body, `"revision":0`, `"revision":1`, 1)}, {"/other/audio/0", body}} {
				if w := call("POST", p[0], p[1]); w.Code != 409 || calls.Load() != 1 {
					t.Fatal(w.Code, w.Body, calls.Load())
				}
			}
			want := 409
			if mode == "complete" {
				want = 200
			}
			for _, b := range []string{body, body, `{}`} {
				w = call("POST", path, b)
				if w.Code != want || calls.Load() != 2 || strings.Contains(w.Body.String(), "retry_token") {
					t.Fatal(w.Code, w.Body, calls.Load())
				}
			}
			n := 0
			if err := dictationAttemptLedgers(filepath.Join(filepath.Dir(cfg.historyPath), "dictations"), func(month string, d *dictationMonthlyLedger) error {
				n += len(d.Entries)
				total, e := dictationMonthlyAccounted(d, month)
				cost := int64(406 + 406)
				if mode == "disconnect" {
					cost = 406 + dictationAttemptMicroUSD
				}
				if total != cost || d.Entries[0].Attempt.State != "completed" {
					t.Fatal(total)
				}
				return e
			}); err != nil || n != 2 {
				t.Fatal(err, n)
			}
		})
	}
}
