package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type spokenPaidConfig struct {
	transport spokenOpenAIConfig
	monthly   int64
}

// Only these four selectors are consulted. No ambient or Dictation credentials.
// The injected accessor also lets tests prove gating without inspecting env.
func spokenLoadConfig(get func(string) string) *spokenPaidConfig {
	if get("COACH_TRANSCRIPTION_PROVIDER") != "openai" || get("COACH_TRANSCRIPTION_MODEL") != "gpt-transcribe" {
		return nil
	}
	raw := get("COACH_TRANSCRIPTION_MONTHLY_MICRO_USD")
	cap, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || cap <= 0 || strconv.FormatInt(cap, 10) != raw {
		return nil
	}
	path := get("COACH_TRANSCRIPTION_API_KEY_FILE")
	if !filepath.IsAbs(path) {
		return nil
	}
	f, e := os.Open(path)
	if e != nil {
		return nil
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(f, 4097))
	key := strings.TrimSpace(string(b))
	if e != nil || len(b) > 4096 || key == "" || strings.ContainsAny(key, "\r\n \t") {
		return nil
	}
	return &spokenPaidConfig{transport: spokenOpenAIConfig{key: key, client: &http.Client{}}, monthly: cap}
}
func (cfg *serverConfig) spokenTransport() (spokenOpenAIConfig, int64, bool) {
	if cfg.spokenPaid != nil && cfg.spokenPaid.monthly > 0 && cfg.spokenPaid.transport.key != "" {
		return cfg.spokenPaid.transport, cfg.spokenPaid.monthly, true
	}
	if cfg.spokenFixture.valid() {
		return spokenOpenAIConfig{key: cfg.spokenFixture.key, endpoint: cfg.spokenFixture.endpoint, client: cfg.spokenFixture.client}, int64(1 << 60), true
	}
	return spokenOpenAIConfig{}, 0, false
}
func (cfg *serverConfig) spokenAvailable() bool { _, _, ok := cfg.spokenTransport(); return ok }
