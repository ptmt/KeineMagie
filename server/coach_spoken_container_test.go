package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Opt-in offline acceptance: fixtures are generated speech, never user audio.
func TestSpokenPackagedPipeline(t *testing.T) {
	root := os.Getenv("KM003_PACKAGED_MEDIA_DIR")
	if root == "" {
		t.Skip("explicit offline container pipeline")
	}
	for _, name := range []string{"speech.wav", "speech.webm", "speech.m4a", "speech-fragmented.m4a"} {
		t.Run(name, func(t *testing.T) {
			f := newAssessmentFixture(t)
			audio, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			key := filepath.Join(t.TempDir(), "synthetic-key")
			if err = os.WriteFile(key, []byte("km003-synthetic-no-credential"), 0600); err != nil {
				t.Fatal(err)
			}
			for k, v := range map[string]string{"COACH_TRANSCRIPTION_PROVIDER": "openai", "COACH_TRANSCRIPTION_MODEL": "gpt-transcribe", "COACH_TRANSCRIPTION_MONTHLY_MICRO_USD": "4500", "COACH_TRANSCRIPTION_API_KEY_FILE": key} {
				t.Setenv(k, v)
			}
			cfg, err := loadConfig()
			if err != nil || !cfg.spokenAvailable() {
				t.Fatalf("startup gate: %v", err)
			}
			f.cfg.spokenPaid, f.cfg.spokenDecoder = cfg.spokenPaid, cfg.spokenDecoder
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if err := r.ParseMultipartForm(spokenMaxBytes + 16384); err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				defer r.MultipartForm.RemoveAll()
				media, _, err := r.FormFile("file")
				if err != nil {
					t.Error(err)
					return
				}
				defer media.Close()
				got, _ := io.ReadAll(media)
				if !bytes.Equal(got, audio) || r.FormValue("model") != "gpt-transcribe" || r.FormValue("languages[]") == "" || r.Header.Get("Authorization") != "Bearer km003-synthetic-no-credential" {
					t.Error("multipart contract or original bytes changed")
				}
				// Synthetic wire receipt, not live recognition or an invoice.
				io.WriteString(w, `{"text":"Offline synthetic transcript","usage":{"type":"duration","seconds":1}}`)
			}))
			defer provider.Close()
			f.cfg.spokenPaid.transport.endpoint = provider.URL + "/v1/audio/transcriptions"
			if w := spokenJSON(f, `{"action":"start","request_id":"container","turn_id":"one"}`); w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			w := spokenPost(f, "container", audio)
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			var record coachSpokenRecord
			if err = json.Unmarshal(w.Body.Bytes(), &record); err != nil || record.State != "completed" {
				t.Fatalf("completion: %v %+v", err, record)
			}
			ledger, err := f.cfg.spokenBudgetRead()
			if err != nil || len(ledger.Attempts) != 1 || ledger.Attempts[0].State != "settled" || ledger.Attempts[0].Charged != 75 || ledger.Attempts[0].UsageReceipt == "" {
				t.Fatalf("settlement: %v", err)
			}
			spokenPost(f, "container", audio)
			if calls.Load() != 1 {
				t.Fatal("duplicate paid dispatch")
			}
		})
	}
}

// Opt-in offline acceptance: fixtures are generated speech, never user audio.
// Run inside the actual final image with no network and no production mounts.
func TestSpokenPackagedDecoder(t *testing.T) {
	root := os.Getenv("KM003_PACKAGED_MEDIA_DIR")
	decoder := os.Getenv("COACH_TRANSCRIPTION_DECODER")
	if root == "" || decoder == "" {
		t.Skip("explicit generated-media container acceptance")
	}
	cfg := serverConfig{spokenDecoder: decoder, historyPath: filepath.Join(t.TempDir(), "history.json")}
	for _, tc := range []struct {
		name, mime string
		valid      bool
	}{
		{"speech.wav", "audio/wav", true}, {"speech.webm", "audio/webm", true},
		{"speech.m4a", "audio/mp4", true}, {"speech-fragmented.m4a", "audio/mp4", true},
		{"overlong.webm", "", false}, {"corrupt.webm", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join(root, tc.name))
			if err != nil {
				t.Fatal(err)
			}
			mime, seconds, err := cfg.spokenInspectMedia(context.Background(), "synthetic-container-owner", b)
			if tc.valid {
				if err != nil || mime != tc.mime || seconds < .1 || seconds > 30 {
					t.Fatalf("decode: %s %.4f %v", mime, seconds, err)
				}
			} else if err == nil {
				t.Fatal("invalid media accepted")
			}
		})
	}
	out, err := exec.Command(decoder, "-hide_banner", "-protocols").CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && line != "Supported file protocols:" && line != "Input:" && line != "Output:" && line != "pipe" && line != "fd" {
			t.Fatalf("unexpected packaged protocol %q", line)
		}
	}
	if err := filepath.Walk(filepath.Join(filepath.Dir(cfg.historyPath), "spoken-audio"), func(path string, info os.FileInfo, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			t.Errorf("decoder left media file %s", filepath.Base(path))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
