package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSpokenConfigurationRequired(t *testing.T) {
	f := newAssessmentFixture(t)
	r := httptest.NewRequest("GET", "/v1/learning/coach/spoken?turn_id=one", nil)
	r.Header.Set("Authorization", "Bearer "+f.token)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"configuration_required":true`) {
		t.Fatalf("expected explicit configuration gate, got %d %s", w.Code, w.Body.String())
	}
	r = httptest.NewRequest("POST", "/v1/learning/coach/spoken", strings.NewReader("untrusted audio"))
	r.Header.Set("Authorization", "Bearer "+f.token)
	w = httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "spoken_configuration_required") {
		t.Fatalf("expected no paid dispatch: %d %s", w.Code, w.Body.String())
	}
	if f.calls.Load() != 0 {
		t.Fatal("configuration gate dispatched inference")
	}
}

func TestSpokenStartsGroundedExerciseWithoutInference(t *testing.T) {
	f := newAssessmentFixture(t)
	call := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/v1/learning/coach/spoken", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+f.token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		return w
	}
	w := call(`{"action":"start","request_id":"spoken-one","turn_id":"one"}`)
	if w.Code != 200 {
		t.Fatalf("start %d %s", w.Code, w.Body.String())
	}
	var result map[string]any
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || result["id"] != "spoken-one" {
		t.Fatalf("bad record %s", w.Body.String())
	}
	d := f.read(t)
	turn := coachFind(&d, "spoken-one")
	if turn == nil || turn.Result.Kind != "spoken_answer" || turn.Result.Prompt != "Express that you are waiting for the bus." || turn.Result.SourceID != "translation:original" || turn.Result.Quote != "Ich warte auf den Bus." {
		t.Fatalf("lost original conditions: %+v", turn)
	}
	if coachFind(&d, "one").Attempt != nil || f.calls.Load() != 0 {
		t.Fatal("modified original or dispatched inference")
	}
	if call(`{"action":"start","request_id":"spoken-one","turn_id":"one"}`).Code != 200 || len(f.read(t).Turns) != 2 {
		t.Fatal("duplicate start")
	}
}

func spokenJSON(f *assessmentFixture, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/v1/learning/coach/spoken", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+f.token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}
func TestSpokenSyntheticMultipartImmutableTranscriptAndDuplicate(t *testing.T) {
	f := newAssessmentFixture(t)
	spokenJSON(f, `{"action":"start","request_id":"spoken-one","turn_id":"one"}`)
	calls := 0
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic/v1/audio/transcriptions", client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/synthetic/v1/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer km003-synthetic-no-credential" {
			t.Fatal("wrong protocol")
		}
		if e := r.ParseMultipartForm(3 << 20); e != nil {
			t.Fatal(e)
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("model") != "gpt-transcribe" || r.FormValue("languages[]") != "de" || r.FormValue("response_format") != "json" || r.FormValue("language") != "" {
			t.Fatal("wrong model/form")
		}
		file, _, e := r.FormFile("file")
		if e != nil {
			t.Fatal(e)
		}
		defer file.Close()
		data, _ := io.ReadAll(file)
		if !bytes.Equal(data, spokenWAV()) {
			t.Fatal("recording changed")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"text":"Ich warte auf den Bus.","usage":{"type":"duration","seconds":1}}`)), Header: http.Header{}}, nil
	})}}
	post := func() *httptest.ResponseRecorder {
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		m.WriteField("request_id", "spoken-one")
		m.WriteField("owner_id", f.owner)
		part, _ := m.CreateFormFile("audio", "answer.wav")
		part.Write(spokenWAV())
		m.Close()
		r := httptest.NewRequest("POST", "/v1/learning/coach/spoken", &b)
		r.Header.Set("Authorization", "Bearer "+f.token)
		r.Header.Set("Content-Type", m.FormDataContentType())
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		return w
	}
	w := post()
	if w.Code != 200 {
		t.Fatalf("upload %d %s", w.Code, w.Body.String())
	}
	var record coachSpokenRecord
	json.Unmarshal(w.Body.Bytes(), &record)
	if record.Transcript != "Ich warte auf den Bus." || record.Preview != record.Transcript || record.State != "completed" || len(record.Usage) == 0 {
		t.Fatalf("record %+v", record)
	}
	if w = post(); w.Code != 200 || calls != 1 {
		t.Fatalf("duplicate %d calls %d", w.Code, calls)
	}
	w = spokenJSON(f, `{"action":"draft","request_id":"spoken-one","revision":1,"preview":"Ich warte."}`)
	if w.Code != 200 {
		t.Fatalf("draft %d %s", w.Code, w.Body.String())
	}
	json.Unmarshal(w.Body.Bytes(), &record)
	if record.Transcript != "Ich warte auf den Bus." || record.Preview != "Ich warte." {
		t.Fatal("original transcript overwritten")
	}
	if f.read(t).Turns[1].Attempt != nil {
		t.Fatal("upload/edit automatically assessed")
	}
	for _, path := range []string{f.cfg.spokenAudioPath(f.owner, "spoken-one"), filepath.Dir(f.cfg.spokenAudioPath(f.owner, "spoken-one"))} {
		info, e := os.Stat(path)
		if e != nil {
			t.Fatal(e)
		}
		want := os.FileMode(0600)
		if info.IsDir() {
			want = 0700
		}
		if info.Mode().Perm() != want {
			t.Fatalf("private mode %s %o", path, info.Mode().Perm())
		}
	}
	if spokenJSON(f, `{"action":"cancel","request_id":"spoken-one"}`).Code != 200 {
		t.Fatal("cancel failed")
	}
	if _, e := os.Stat(f.cfg.spokenAudioPath(f.owner, "spoken-one")); !os.IsNotExist(e) {
		t.Fatal("canceled audio retained")
	}
}
func spokenWAV() []byte {
	b := make([]byte, 44+16000*2)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 16000)
	binary.LittleEndian.PutUint32(b[28:], 32000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], 32000)
	return b
}

func TestSpokenLateProviderCannotPublishAfterCancel(t *testing.T) {
	f := newAssessmentFixture(t)
	spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	entered, release := make(chan struct{}), make(chan struct{})
	calls := 0
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		close(entered)
		<-release
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"text":"Late private answer"}`))}, nil
	})}}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- spokenPost(f, "s", spokenWAV()) }()
	<-entered
	if w := spokenJSON(f, `{"action":"cancel","request_id":"s"}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	close(release)
	w := <-done
	if strings.Contains(w.Body.String(), "Late private answer") || !strings.Contains(w.Body.String(), `"state":"canceled"`) {
		t.Fatalf("late publication: %s", w.Body.String())
	}
	if w := spokenPost(f, "s", spokenWAV()); w.Code != 409 || calls != 1 {
		t.Fatalf("canceled retry %d calls %d", w.Code, calls)
	}
}
func spokenPost(f *assessmentFixture, id string, b []byte) *httptest.ResponseRecorder {
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	m.WriteField("request_id", id)
	m.WriteField("owner_id", f.owner)
	part, _ := m.CreateFormFile("audio", "answer.wav")
	part.Write(b)
	m.Close()
	r := httptest.NewRequest("POST", "/v1/learning/coach/spoken", &body)
	r.Header.Set("Authorization", "Bearer "+f.token)
	r.Header.Set("Content-Type", m.FormDataContentType())
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func TestSpokenProviderFailuresAreDurableAndNeverRetried(t *testing.T) {
	for _, tc := range []struct {
		name, body, code string
		status           int
	}{
		{"auth", `{"error":{"code":"invalid_api_key"}}`, "provider_auth", 401},
		{"quota", `{"error":{"code":"insufficient_quota"}}`, "provider_429_quota", 429},
		{"throttle", `{"error":{"code":"rate_limit_exceeded"}}`, "provider_429_throttle", 429},
		{"unknown429", `{"error":{"code":"unrecognized"}}`, "provider_429_unknown", 429},
		{"interrupted", `{"text":`, "invalid_response", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAssessmentFixture(t)
			spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
			calls := 0
			f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tc.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}}
			w := spokenPost(f, "s", spokenWAV())
			if w.Code < 400 {
				t.Fatal("failure shown as success")
			}
			// A new handler represents process restart; the durable intent prevents send.
			restarted, e := newHandler(f.cfg)
			if e != nil {
				t.Fatal(e)
			}
			f.h = restarted
			w = spokenPost(f, "s", spokenWAV())
			if w.Code != 200 || calls != 1 || !strings.Contains(w.Body.String(), tc.code) || !strings.Contains(w.Body.String(), `"state":"unknown"`) {
				t.Fatalf("unsafe retry %d %s calls %d", w.Code, w.Body.String(), calls)
			}
		})
	}
}
func TestSpokenBoundsAndFencing(t *testing.T) {
	for _, kind := range []string{"corrupt", "oversized", "unsupported", "too-long", "foreign", "stale-draft", "expired"} {
		t.Run(kind, func(t *testing.T) {
			f := newAssessmentFixture(t)
			spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
			calls := 0
			f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"text":"Original"}`))}, nil
			})}}
			data := spokenWAV()
			var w *httptest.ResponseRecorder
			switch kind {
			case "corrupt":
				data[4] = 1
			case "oversized":
				data = make([]byte, spokenMaxBytes+1)
			case "unsupported":
				copy(data, "OggS")
			case "too-long":
				binary.LittleEndian.PutUint32(data[24:], 100)
			case "foreign":
				f.owner = "other-owner"
			case "expired":
				f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { spokenFind(d, "s").ExpiresAt = time.Now().Add(-time.Second); return nil })
			case "stale-draft":
				w = spokenPost(f, "s", data)
				if w.Code != 200 {
					t.Fatal(w.Body.String())
				}
				w = spokenJSON(f, `{"action":"draft","request_id":"s","revision":0,"preview":"replaces another client"}`)
			}
			if w == nil {
				w = spokenPost(f, "s", data)
			}
			if w.Code < 400 {
				t.Fatalf("unsafe accepted %s", w.Body.String())
			}
			if kind != "stale-draft" && calls != 0 {
				t.Fatal("invalid data dispatched")
			}
		})
	}
}

func TestSpokenFixtureAdvertisesItsOwnConfiguration(t *testing.T) {
	f := newAssessmentFixture(t)
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{}}
	r := httptest.NewRequest("GET", "/v1/learning/coach/spoken", nil)
	r.Header.Set("Authorization", "Bearer "+f.token)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `"configuration_required":false`) {
		t.Fatal(w.Body.String())
	}
}

func TestSpokenAssessmentPreservesOriginalTaskKindAndHasNoPronunciationEvidence(t *testing.T) {
	f := newAssessmentFixture(t)
	f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		v := coachFind(d, "one")
		v.Result.Kind = "context_translation"
		v.Result.Prompt = v.Result.Quote
		v.Result.TargetText = "warte"
		v.Result.AnswerLanguage = "en"
		return nil
	})
	// Original source has no reverse-language pair: refusing is safer than changing
	// context_translation semantics by relabeling it spoken_answer.
	w := spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	if w.Code != 409 {
		t.Fatalf("ungrounded reverse source accepted %s", w.Body.String())
	}
	f = newAssessmentFixture(t)
	w = spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	f.reply = func(r *http.Request) (string, error) {
		var wire map[string]any
		json.NewDecoder(r.Body).Decode(&wire)
		instructions, _ := wire["instructions"].(string)
		if !strings.Contains(instructions, "pronunciation") {
			t.Error("spoken text must not imply pronunciation evidence")
		}
		var content map[string]any
		json.Unmarshal([]byte(wire["input"].([]any)[0].(map[string]any)["content"].(string)), &content)
		if content["exercise"].(map[string]any)["kind"] != "short_rephrase" {
			t.Error("original kind lost")
		}
		return accountTranslationSSE(`{"verdict":"correct","corrected_answer":"Ich warte auf den Bus.","explanation":"Synthetic meaning only.","uncertainty_reason":""}`, true, "response.completed"), nil
	}
	w = f.call(coachInput{RequestID: "check-spoken", Action: "answer", TurnID: "s", Text: "Ich warte auf den Bus.", Locale: "en"})
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

func TestSpokenRealTCPMultipartProtocolAndMediaFormats(t *testing.T) {
	decoder, e := exec.LookPath("ffmpeg")
	if e != nil {
		t.Fatal("local media decoder required")
	}
	for _, format := range []string{"wav", "webm", "m4a"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "speech."+format)
			args := []string{"-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=0.7", "-ar", "16000", "-ac", "1", "-y", path}
			if b, e := exec.Command(decoder, args...).CombinedOutput(); e != nil {
				t.Fatalf("media fixture %s %v", b, e)
			}
			data, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			calls := 0
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path != "/v1/audio/transcriptions" || r.Method != "POST" {
					t.Error("wrong endpoint")
				}
				if e := r.ParseMultipartForm(3 << 20); e != nil {
					t.Error(e)
					return
				}
				defer r.MultipartForm.RemoveAll()
				if r.FormValue("model") != "gpt-transcribe" || r.FormValue("languages[]") != "de" || r.FormValue("response_format") != "json" {
					t.Error("protocol mismatch")
				}
				audio, header, e := r.FormFile("file")
				if e != nil {
					t.Error(e)
					return
				}
				defer audio.Close()
				got, _ := io.ReadAll(audio)
				if !bytes.Equal(got, data) {
					t.Error("original recording bytes changed")
				}
				if !strings.HasSuffix(header.Filename, "."+format) {
					t.Errorf("wrong media extension %s", header.Filename)
				}
				writeJSON(w, 200, map[string]any{"text": "Synthetic protocol fixture, not recognized speech.", "languages": []map[string]string{{"code": "de"}}, "usage": map[string]any{"type": "duration", "seconds": 0.7}})
			}))
			defer provider.Close()
			f := newAssessmentFixture(t)
			f.cfg.spokenDecoder = decoder
			f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: provider.URL + "/v1/audio/transcriptions", client: provider.Client()}
			spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
			server := httptest.NewServer(f.h)
			defer server.Close()
			var body bytes.Buffer
			m := multipart.NewWriter(&body)
			m.WriteField("request_id", "s")
			m.WriteField("owner_id", f.owner)
			part, _ := m.CreateFormFile("audio", "speech."+format)
			part.Write(data)
			m.Close()
			request, _ := http.NewRequest("POST", server.URL+"/v1/learning/coach/spoken", &body)
			request.Header.Set("Authorization", "Bearer "+f.token)
			request.Header.Set("Content-Type", m.FormDataContentType())
			response, e := server.Client().Do(request)
			if e != nil {
				t.Fatal(e)
			}
			defer response.Body.Close()
			b, _ := io.ReadAll(response.Body)
			if response.StatusCode != 200 || !bytes.Contains(b, []byte(`"state":"completed"`)) || calls != 1 {
				t.Fatalf("real TCP %d %s calls %d", response.StatusCode, b, calls)
			}
		})
	}
}

func TestSpokenKeepsExplicitAnswerLanguage(t *testing.T) {
	f := newAssessmentFixture(t)
	h, e := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = h.append(translationRecord{ID: "reverse", translationInput: translationInput{SourceLanguage: "en", TargetLanguage: "de"}, translationResult: translationResult{Translation: "Ich warte auf den Bus."}}); e != nil {
		t.Fatal(e)
	}
	f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		x := coachFind(d, "one").Result
		x.Kind = "context_translation"
		x.SourceID = "translation:reverse"
		x.Prompt = x.Quote
		x.TargetText = "warte"
		x.AnswerLanguage = "en"
		return nil
	})
	w := spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"language":"en"`) {
		t.Fatal("lost answer language", w.Body.String())
	}
}

func TestSpokenExpirySweepsOtherAbandonedRecordings(t *testing.T) {
	f := newAssessmentFixture(t)
	spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	path := f.cfg.spokenAudioPath(f.owner, "s")
	if e := spokenWriteAudio(path, spokenWAV()); e != nil {
		t.Fatal(e)
	}
	f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		v := spokenFind(d, "s")
		v.ExpiresAt = time.Now().Add(-time.Second)
		v.Transcript = "private expired transcript"
		v.Preview = "private draft"
		v.State = "completed"
		return nil
	})
	// An unrelated capability read must reclaim expired files, not merely the ID
	// requested by the learner. Dispatch receipts remain non-retriable.
	r := httptest.NewRequest("GET", "/v1/learning/coach/spoken", nil)
	r.Header.Set("Authorization", "Bearer "+f.token)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("expired abandoned recording retained")
	}
	d := f.read(t)
	v := spokenFind(&d, "s")
	if v.State != "expired" || v.Transcript != "" || v.Preview != "" {
		t.Fatalf("expired content retained %+v", v)
	}
}

func TestSpokenContextTaskKeepsItsVisibleConditions(t *testing.T) {
	f := newAssessmentFixture(t)
	h, _ := openHistory(filepath.Join(filepath.Dir(f.cfg.historyPath), "users", sessionHash(f.owner)+".json"))
	h.append(translationRecord{ID: "reverse", translationInput: translationInput{SourceLanguage: "en", TargetLanguage: "de"}, translationResult: translationResult{Translation: "Ich warte auf den Bus."}})
	f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		x := coachFind(d, "one").Result
		x.Kind = "context_translation"
		x.SourceID = "translation:reverse"
		x.Prompt = x.Quote
		x.TargetText = "warte"
		x.AnswerLanguage = "en"
		return nil
	})
	if w := spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w := authCall(f.h, "GET", "/v1/learning/coach", "", f.token)
	var snapshot struct {
		Turns []map[string]any `json:"turns"`
	}
	json.Unmarshal(w.Body.Bytes(), &snapshot)
	v := snapshot.Turns[1]
	if v["kind"] != "spoken_answer" || v["original_kind"] != "context_translation" || v["target_text"] != "warte" || v["answer_language"] != "en" {
		t.Fatalf("changed visible conditions %+v", v)
	}
}

func TestSpokenAuthenticationCSRFAndOwnerIsolation(t *testing.T) {
	f := newAssessmentFixture(t)
	t.Setenv("WEB_ORIGIN", "https://example.com")
	browser, e := f.cfg.auth.store.createBrowser(f.token, f.owner, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name, token, origin, csrf, owner string
		want                             int
	}{
		{"unauthenticated", "", "", "", "", 401},
		{"missing-csrf", browser, "https://example.com", "", "", 403},
		{"foreign-origin", browser, "https://foreign.example", browserCSRF(browser), "", 403},
		{"foreign-owner", f.token, "", "", "not-this-owner", 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"action":"start","request_id":"s","turn_id":"one","owner_id":"` + tc.owner + `"}`
			r := httptest.NewRequest("POST", "/v1/learning/coach/spoken", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
				r.AddCookie(&http.Cookie{Name: browserCookie, Value: tc.token})
				r.Header.Set("X-CSRF-Token", tc.csrf)
			} else {
				r.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			f.h.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("auth %d %s", w.Code, w.Body.String())
			}
		})
	}
	other, _, _ := f.cfg.auth.store.create("spoken-other-owner", time.Now())
	spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	w := authCall(f.h, "GET", "/v1/learning/coach/spoken?id=s", "", other)
	if w.Code != 409 || strings.Contains(w.Body.String(), "Express that") {
		t.Fatal("foreign private record visible")
	}
}

func TestSpokenProvenNeverSentReleasesAndDeletesSpool(t *testing.T) {
	f := newAssessmentFixture(t)
	spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	calls := 0
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("must never send") })}}
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	m.WriteField("request_id", "s")
	m.WriteField("owner_id", f.owner)
	part, _ := m.CreateFormFile("audio", "answer.wav")
	part.Write(spokenWAV())
	m.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest("POST", "/v1/learning/coach/spoken", &body).WithContext(ctx)
	r.Header.Set("Authorization", "Bearer "+f.token)
	r.Header.Set("Content-Type", m.FormDataContentType())
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "released_never_sent") || calls != 0 {
		t.Fatalf("never-sent %d %s calls %d", w.Code, w.Body.String(), calls)
	}
	if _, e := os.Stat(f.cfg.spokenAudioPath(f.owner, "s")); !os.IsNotExist(e) {
		t.Fatal("never-sent canceled spool retained")
	}
}

func TestSpokenRevokedOwnerCannotPublishLateResult(t *testing.T) {
	f := newAssessmentFixture(t)
	spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	entered, release := make(chan struct{}), make(chan struct{})
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		close(entered)
		<-release
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"text":"Late private result"}`))}, nil
	})}}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- spokenPost(f, "s", spokenWAV()) }()
	<-entered
	if e := f.cfg.auth.store.revoke(f.token, time.Now()); e != nil {
		t.Fatal(e)
	}
	close(release)
	w := <-done
	if w.Code != 401 || strings.Contains(w.Body.String(), "Late private result") {
		t.Fatalf("revoked late publication %d %s", w.Code, w.Body.String())
	}
	d := f.read(t)
	v := spokenFind(&d, "s")
	if v.State != "dispatched" || v.Transcript != "" {
		t.Fatal("revoked result persisted")
	}
}

func TestSpokenCrashProcessHelper(t *testing.T) {
	root := os.Getenv("KM_SPOKEN_CRASH_ROOT")
	if root == "" {
		t.Skip("subprocess helper only")
	}
	cfg := &serverConfig{authPath: filepath.Join(root, "auth.json"), historyPath: filepath.Join(root, "history.json")}
	cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: os.Getenv("KM_SPOKEN_CRASH_ENDPOINT"), client: &http.Client{}}
	h, e := newHandler(cfg)
	if e != nil {
		t.Fatal(e)
	}
	f := &assessmentFixture{cfg: cfg, h: h, owner: os.Getenv("KM_SPOKEN_CRASH_OWNER"), token: os.Getenv("KM_SPOKEN_CRASH_TOKEN")}
	w := spokenPost(f, "crash", spokenWAV())
	t.Fatalf("helper unexpectedly completed: %d", w.Code)
}
func TestSpokenProcessDeathNeverDuplicatesDispatch(t *testing.T) {
	f := newAssessmentFixture(t)
	spokenJSON(f, `{"action":"start","request_id":"crash","turn_id":"one"}`)
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
		writeJSON(w, 200, map[string]string{"text": "synthetic"})
	}))
	defer upstream.Close()
	defer close(release)
	binary, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	child := exec.Command(binary, "-test.run=^TestSpokenCrashProcessHelper$", "-test.v")
	child.Env = append(os.Environ(), "KM_SPOKEN_CRASH_ROOT="+filepath.Dir(f.cfg.authPath), "KM_SPOKEN_CRASH_ENDPOINT="+upstream.URL+"/v1/audio/transcriptions", "KM_SPOKEN_CRASH_OWNER="+f.owner, "KM_SPOKEN_CRASH_TOKEN="+f.token)
	var output bytes.Buffer
	child.Stdout = &output
	child.Stderr = &output
	if e = child.Start(); e != nil {
		t.Fatal(e)
	}
	select {
	case <-entered:
	case <-time.After(8 * time.Second):
		child.Process.Kill()
		child.Wait()
		t.Fatalf("helper did not dispatch: %s", output.String())
	}
	if e = child.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	child.Wait()
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: upstream.URL + "/v1/audio/transcriptions", client: upstream.Client()}
	f.h, e = newHandler(f.cfg)
	if e != nil {
		t.Fatal(e)
	}
	w := spokenPost(f, "crash", spokenWAV())
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"dispatched"`) || calls.Load() != 1 {
		t.Fatalf("crashed dispatch retried %d %s calls %d", w.Code, w.Body.String(), calls.Load())
	}
	if _, e = os.Stat(f.cfg.spokenAudioPath(f.owner, "crash")); e != nil {
		t.Fatal("original recording lost after process death", e)
	}
	if spokenJSON(f, `{"action":"cancel","request_id":"crash"}`).Code != 200 {
		t.Fatal("cancel after crash failed")
	}
	if _, e = os.Stat(f.cfg.spokenAudioPath(f.owner, "crash")); !os.IsNotExist(e) {
		t.Fatal("cancel after crash retained private audio")
	}
}

func TestSpokenInvalidTranscriptRetainsReportedUsage(t *testing.T) {
	f := newAssessmentFixture(t)
	spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"text":"","usage":{"type":"duration","seconds":1}}`))}, nil
	})}}
	if w := spokenPost(f, "s", spokenWAV()); w.Code != 502 {
		t.Fatal(w.Code)
	}
	d := f.read(t)
	v := spokenFind(&d, "s")
	if v.State != "unknown" || !bytes.Contains(v.Usage, []byte(`"seconds":1`)) {
		t.Fatal("lost usage after local validation", string(v.Usage))
	}
}

func TestSpokenOpenAITransportUsesOfficialEndpointWithoutFallback(t *testing.T) {
	calls := 0
	c := spokenOpenAIConfig{key: "synthetic-project-key-not-a-credential", client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://api.openai.com/v1/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer synthetic-project-key-not-a-credential" {
			t.Fatal("wrong official transport")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"text":"Synthetic transport result","usage":{"type":"duration","seconds":1}}`))}, nil
	})}}
	text, _, code := spokenTranscribe(context.Background(), c, spokenWAV(), "audio/wav", "de")
	if code != "" || text != "Synthetic transport result" || calls != 1 {
		t.Fatalf("transport %q %s %d", text, code, calls)
	}
}

func TestSpokenLateProviderCannotResurrectExpiredContent(t *testing.T) {
	f := newAssessmentFixture(t)
	spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	entered, release := make(chan struct{}), make(chan struct{})
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		close(entered)
		<-release
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"text":"Private expired answer"}`))}, nil
	})}}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- spokenPost(f, "s", spokenWAV()) }()
	<-entered
	f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { spokenFind(d, "s").ExpiresAt = time.Now().Add(-time.Second); return nil })
	if e := f.cfg.spokenSweepExpired(time.Now()); e != nil {
		t.Fatal(e)
	}
	close(release)
	w := <-done
	if strings.Contains(w.Body.String(), "Private expired answer") || !strings.Contains(w.Body.String(), `"state":"expired"`) {
		t.Fatal("expired content resurrected", w.Body.String())
	}
	d := f.read(t)
	if spokenFind(&d, "s").Transcript != "" {
		t.Fatal("expired transcript saved")
	}
}

func TestSpokenPreparedAndNeverSentRecoveryIsSafe(t *testing.T) {
	for _, state := range []string{"prepared", "released_never_sent"} {
		t.Run(state, func(t *testing.T) {
			f := newAssessmentFixture(t)
			spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
			sum := sha256.Sum256(spokenWAV())
			f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
				v := spokenFind(d, "s")
				v.State = state
				v.Digest = hex.EncodeToString(sum[:])
				return nil
			})
			if state == "prepared" {
				if e := spokenWriteAudio(f.cfg.spokenAudioPath(f.owner, "s"), spokenWAV()); e != nil {
					t.Fatal(e)
				}
			}
			r := httptest.NewRequest("GET", "/v1/learning/coach/spoken?id=s", nil)
			r.Header.Set("Authorization", "Bearer "+f.token)
			w := httptest.NewRecorder()
			f.h.ServeHTTP(w, r)
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"ready"`) {
				t.Fatalf("safe recovery stuck %d %s", w.Code, w.Body.String())
			}
			calls := 0
			f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"text":"Synthetic"}`))}, nil
			})}}
			w = spokenPost(f, "s", spokenWAV())
			if w.Code != 200 || calls != 1 {
				t.Fatal("safe continuation failed", w.Code, calls)
			}
		})
	}
}

func TestSpokenCanceledAndExpiredRecordsReclaimActiveCapacity(t *testing.T) {
	f := newAssessmentFixture(t)
	for i := 0; i < 65; i++ {
		id := fmt.Sprintf("s-%d", i)
		w := spokenJSON(f, fmt.Sprintf(`{"action":"start","request_id":%q,"turn_id":"one"}`, id))
		if w.Code != 200 {
			t.Fatalf("lifetime cap after %d starts: %d %s", i, w.Code, w.Body.String())
		}
		if w = spokenJSON(f, fmt.Sprintf(`{"action":"cancel","request_id":%q}`, id)); w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	// Old identities remain fenced even after capacity is reclaimed.
	w := spokenJSON(f, `{"action":"start","request_id":"s-0","turn_id":"one"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"canceled"`) {
		t.Fatal("cancellation identity lost")
	}
}

func TestSpokenRejectsAmbiguousWAVLayouts(t *testing.T) {
	for _, kind := range []string{"duplicate-fmt", "byte-rate", "trailing-byte", "data-before-fmt", "duplicate-empty-data", "missing-padding"} {
		t.Run(kind, func(t *testing.T) {
			b := spokenWAV()
			switch kind {
			case "duplicate-fmt":
				b = append(append(append([]byte{}, b[:36]...), b[12:36]...), b[36:]...)
			case "byte-rate":
				binary.LittleEndian.PutUint32(b[28:], 1)
			case "trailing-byte":
				b = append(b, 0)
			case "data-before-fmt":
				b = append(append(append([]byte{}, b[:12]...), b[36:]...), b[12:36]...)
			case "duplicate-empty-data":
				b = append(append(append([]byte{}, b[:36]...), []byte{'d', 'a', 't', 'a', 0, 0, 0, 0}...), b[36:]...)
			case "missing-padding":
				b = append(b, []byte{'J', 'U', 'N', 'K', 1, 0, 0, 0, 42}...)
			}
			binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
			if _, _, e := spokenInspect(b); e == nil {
				t.Fatal("ambiguous WAV accepted")
			}
		})
	}
}

func TestSpokenFrozenOfficialFileContractOverTCP(t *testing.T) {
	raw, e := os.ReadFile("testdata/coach-spoken/openai-file-contract.json")
	if e != nil {
		t.Fatal(e)
	}
	var contract struct {
		Method, Path      string
		Fields            map[string]string
		RequiredFileField string `json:"required_file_field"`
		Response          json.RawMessage
	}
	if e = json.Unmarshal(raw, &contract); e != nil {
		t.Fatal(e)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != contract.Method || r.URL.Path != contract.Path {
			t.Error("official route mismatch")
		}
		if e := r.ParseMultipartForm(3 << 20); e != nil {
			t.Error(e)
			return
		}
		defer r.MultipartForm.RemoveAll()
		for k, v := range contract.Fields {
			if r.FormValue(k) != v {
				t.Errorf("official field %s mismatch", k)
			}
		}
		if r.FormValue("language") != "" {
			t.Error("deprecated singular language field")
		}
		file, _, e := r.FormFile(contract.RequiredFileField)
		if e != nil {
			t.Error(e)
		} else {
			file.Close()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(contract.Response)
	}))
	defer provider.Close()
	text, usage, code := spokenTranscribe(context.Background(), spokenOpenAIConfig{key: "km003-synthetic-no-credential", endpoint: provider.URL + contract.Path, client: provider.Client()}, spokenWAV(), "audio/wav", "de")
	if code != "" || text != "Synthetic contract example" || len(usage) == 0 {
		t.Fatal(text, code, string(usage))
	}
}

func TestSpokenCanceledCompletionRetainsOnlySafeUsageMetadata(t *testing.T) {
	f := newAssessmentFixture(t)
	spokenJSON(f, `{"action":"start","request_id":"s","turn_id":"one"}`)
	entered, release := make(chan struct{}), make(chan struct{})
	f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: "http://127.0.0.1/synthetic", client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		close(entered)
		<-release
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"text":"Canceled private speech","usage":{"type":"duration","seconds":1,"private":"must not persist"}}`))}, nil
	})}}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- spokenPost(f, "s", spokenWAV()) }()
	<-entered
	spokenJSON(f, `{"action":"cancel","request_id":"s"}`)
	close(release)
	<-done
	d := f.read(t)
	v := spokenFind(&d, "s")
	if v.State != "canceled" || v.Transcript != "" || !bytes.Contains(v.Usage, []byte(`"seconds":1`)) || bytes.Contains(v.Usage, []byte("private")) {
		t.Fatal("unsafe or missing cancellation usage", string(v.Usage))
	}
}
