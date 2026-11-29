package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Explicit loopback-only synthetic acceptance. Uses the production handlers,
// multipart TCP transport, stores and static allowlist. No live provider/auth.
func TestSpokenRuntimeFixture(t *testing.T) {
	ready := os.Getenv("KM_SPOKEN_RUNTIME_FIXTURE")
	if ready == "" {
		t.Skip("explicit local runtime fixture only")
	}
	f := newAssessmentFixture(t)
	f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { d.Turns[0].At = time.Now().UTC(); return nil })
	decoder, e := exec.LookPath("ffmpeg")
	if e != nil {
		t.Fatal(e)
	}
	f.cfg.spokenDecoder = decoder
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/audio/transcriptions" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer km003-synthetic-no-credential" {
			t.Error("non-synthetic credential")
			http.Error(w, "fixture credential required", 401)
			return
		}
		if e := r.ParseMultipartForm(3 << 20); e != nil {
			t.Error(e)
			http.Error(w, "multipart required", 400)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("model") != "gpt-transcribe" || r.FormValue("languages[]") != "de" || r.FormValue("response_format") != "json" {
			t.Error("wire mismatch")
			http.Error(w, "protocol", 400)
			return
		}
		audio, _, e := r.FormFile("file")
		if e != nil {
			t.Error(e)
			http.Error(w, "file required", 400)
			return
		}
		audio.Close()
		calls.Add(1)
		writeJSON(w, 200, map[string]any{"text": "Ich warte auf den Bus.", "languages": []map[string]string{{"code": "de"}}, "usage": map[string]any{"type": "duration", "seconds": 1}})
	}))
	defer upstream.Close()
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: upstream.URL + "/v1/audio/transcriptions", client: upstream.Client()}
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/__fixture/speech.wav":
			path := os.Getenv("KM_SPOKEN_SYNTHETIC_WAV")
			b, e := os.ReadFile(path)
			if e != nil || len(b) > 2<<20 {
				http.Error(w, "explicit generated speech fixture required", 503)
				return
			}
			w.Header().Set("Content-Type", "audio/wav")
			w.Write(b)
			return
		case "/__fixture/reset":
			e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
				for _, v := range d.Spoken {
					os.Remove(f.cfg.spokenAudioPath(f.owner, v.ID))
				}
				first := d.Turns[0]
				first.At = time.Now().UTC()
				first.Attempt = nil
				*d = coachData{Turns: []coachTurn{first}, Receipts: []coachReceipt{}}
				return nil
			})
			if e != nil {
				http.Error(w, "fixture reset", 500)
				return
			}
			writeJSON(w, 200, map[string]bool{"synthetic_reset": true})
			return
		case "/__fixture/stop":
			writeJSON(w, 200, map[string]any{"transcription_calls": calls.Load(), "assessment_calls": f.calls.Load()})
			select {
			case <-done:
			default:
				close(done)
			}
			return
		case "/__fixture/status":
			writeJSON(w, 200, map[string]any{"transcription_calls": calls.Load(), "assessment_calls": f.calls.Load()})
			return
		case "/v1/web/config":
			writeJSON(w, 200, map[string]any{"csrf_token": "synthetic-csrf", "apple_available": false})
			return
		case "/v1/web/session":
			writeJSON(w, 200, map[string]any{"user": map[string]string{"id": f.owner}, "csrf_token": "synthetic-csrf", "provider": map[string]any{"connected": true, "selected_model": coachModel}})
			return
		case "/v1/translations", "/v1/podcasts", "/v1/podcasts/subscriptions":
			writeJSON(w, 200, map[string]any{"items": []any{}})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			clone := r.Clone(r.Context())
			clone.Header = r.Header.Clone()
			clone.Header.Set("Authorization", "Bearer "+f.token)
			clone.Header.Del("Origin")
			clone.Header.Del("Cookie")
			f.h.ServeHTTP(w, clone)
			return
		}
		publicWeb(w, r)
	}))
	defer server.Close()
	data, _ := json.Marshal(map[string]string{"url": server.URL, "owner": f.owner, "token": f.token, "boundary": "Synthetic bearer bridge for UI; real auth/CSRF tested independently."})
	if e := os.WriteFile(ready, data, 0600); e != nil {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-time.After(45 * time.Minute):
		t.Fatal("local fixture deadline")
	}
}
