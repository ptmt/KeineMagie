package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cameraPNG() string {
	m := image.NewNRGBA(image.Rect(0, 0, 32, 20))
	m.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

// Synthetic local Responses transport: verifies actual image bytes, not vision quality.
func TestCoachCameraWireReplay(t *testing.T) {
	f := newAssessmentFixture(t)
	f.reply = func(r *http.Request) (string, error) {
		var p map[string]any
		if e := json.NewDecoder(r.Body).Decode(&p); e != nil {
			t.Fatal(e)
		}
		content, ok := p["input"].([]any)[0].(map[string]any)["content"].([]any)
		if !ok {
			t.Fatal("missing actual image content parts")
		}
		if len(content) != 2 || !strings.Contains(content[0].(map[string]any)["text"].(string), `  What is this?  `) {
			t.Fatal("literal association")
		}
		part := content[1].(map[string]any)
		data := strings.TrimPrefix(part["image_url"].(string), "data:image/jpeg;base64,")
		raw, e := base64.StdEncoding.DecodeString(data)
		if e != nil {
			t.Fatal(e)
		}
		if _, _, e = image.Decode(bytes.NewReader(raw)); e != nil {
			t.Fatal("not real decoded image", e)
		}
		d := f.read(t)
		turn := coachFind(&d, "photo-1")
		if turn == nil || turn.State != "pending" {
			t.Fatal("dispatch not durable before inference")
		}
		return accountTranslationSSE(`{"message":"Synthetic photo answer.","kind":"clarification","prompt":"","target":"vocabulary.word_choice","source_id":"","quote":"","answers":[],"incorrect_answers":[],"explanation":""}`, true, "response.completed"), nil
	}
	body := map[string]any{"request_id": "photo-1", "action": "message", "text": "  What is this?  ", "locale": "en", "image": cameraPNG()}
	call := func() *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/v1/learning/coach", bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+f.token)
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		return w
	}
	w := call()
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Synthetic photo answer.") {
		t.Fatalf("camera rejected: %d %s", w.Code, w.Body.String())
	}
	if w = call(); w.Code != 200 || f.calls.Load() != 1 {
		t.Fatal("retry redispatched", w.Code, f.calls.Load())
	}
	body["text"] = "different"
	if w = call(); w.Code != 409 || f.calls.Load() != 1 {
		t.Fatal("association changed", w.Code)
	}
}

func TestCoachCameraOrientationAndMetadata(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			if x < 40 {
				m.Set(x, y, color.RGBA{255, 0, 0, 255})
			} else {
				m.Set(x, y, color.RGBA{0, 0, 255, 255})
			}
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, m, nil)
	// EXIF little-endian IFD0, orientation 6; private GPS marker must disappear.
	exif := append([]byte("Exif\x00\x00II\x2a\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00"), []byte("GPS-private-synthetic")...)
	raw := append([]byte{}, b.Bytes()[:2]...)
	raw = append(raw, 0xff, 0xe1, byte((len(exif)+2)>>8), byte(len(exif)+2))
	raw = append(raw, exif...)
	raw = append(raw, b.Bytes()[2:]...)
	normalized, e := normalizeCoachImage(base64.StdEncoding.EncodeToString(raw))
	if e != nil {
		t.Fatal(e)
	}
	out, _ := base64.StdEncoding.DecodeString(normalized)
	img, _, e := image.Decode(bytes.NewReader(out))
	if e != nil {
		t.Fatal(e)
	}
	if img.Bounds().Dx() != 40 || img.Bounds().Dy() != 80 {
		t.Fatal("EXIF orientation ignored", img.Bounds())
	}
	r, _, bl, _ := img.At(20, 10).RGBA()
	if r < bl {
		t.Fatal("rotation pixels incorrect")
	}
	r, _, bl, _ = img.At(20, 70).RGBA()
	if r > bl {
		t.Fatal("rotation pixels incorrect")
	}
	if bytes.Contains(out, []byte("Exif")) || bytes.Contains(out, []byte("GPS-private")) {
		t.Fatal("private metadata retained")
	}
}

func TestCoachCameraDeletePreservesReceipt(t *testing.T) {
	f := newAssessmentFixture(t)
	in := coachInput{RequestID: "private-photo", Action: "message", Text: " literal ", Locale: "en", Image: cameraPNG()}
	// Simulate uncertain dispatch surviving restart. Never retry it, even after payload deletion.
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		d.Turns = append(d.Turns, coachTurn{ID: in.RequestID, Text: in.Text, State: "pending", Image: &coachImage{Data: in.Image, Expires: time.Now().Add(time.Hour)}})
		coachRecord(d, in)
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if w := f.call(coachInput{RequestID: "delete", Action: "delete_image", TurnID: in.RequestID, Locale: "en", OwnerID: "foreign"}); w.Code != 409 {
		t.Fatal("owner fence", w.Code)
	}
	if w := f.call(coachInput{RequestID: "delete", Action: "delete_image", TurnID: in.RequestID, Locale: "en"}); w.Code != 200 {
		t.Fatal("delete rejected", w.Code)
	}
	d := f.read(t)
	v := coachFind(&d, in.RequestID)
	if v.Image != nil || v.Text != in.Text || len(d.Receipts) != 2 {
		t.Fatal("delete lost association or receipt")
	}
	if w := f.call(in); w.Code != 200 || f.calls.Load() != 0 {
		t.Fatal("unknown retry rebilled", w.Code)
	}
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		v := coachFind(d, in.RequestID)
		v.Image = &coachImage{Data: in.Image, Expires: time.Now().Add(-time.Second)}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	d = f.read(t)
	if coachFind(&d, in.RequestID).Image != nil {
		t.Fatal("expired photo retained")
	}
}

func TestCoachCameraPublicPreviewPolicy(t *testing.T) {
	h := authHandler(t)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "img-src 'self' data:") {
		t.Fatal("photo previews blocked by production CSP")
	}
}

func TestCoachCameraAccessReclaimsAbandonedOwner(t *testing.T) {
	f := newAssessmentFixture(t)
	store := f.cfg.coachStore("abandoned-synthetic-owner")
	if e := store.transaction(true, func(d *coachData) error {
		d.Turns = append(d.Turns, coachTurn{ID: "expired", State: "failed", Image: &coachImage{Data: "private-synthetic-pixels", Expires: time.Now().Add(-time.Hour)}})
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("GET", "/v1/learning/coach", nil)
	r.Header.Set("Authorization", "Bearer "+f.token)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	b, e := os.ReadFile(store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(b, []byte("private-synthetic-pixels")) {
		t.Fatal("abandoned owner pixels not reclaimed on access")
	}
	if bytes.Contains(w.Body.Bytes(), []byte("expired")) {
		t.Fatal("foreign owner history exposed")
	}
}

func TestCoachCameraBoundedDecode(t *testing.T) {
	valid, _ := base64.StdEncoding.DecodeString(cameraPNG())
	bomb := append([]byte{}, valid...)
	binary.BigEndian.PutUint32(bomb[16:20], 100000)
	binary.BigEndian.PutUint32(bomb[29:33], crc32.ChecksumIEEE(bomb[12:29]))
	for name, raw := range map[string]string{"corrupt": base64.StdEncoding.EncodeToString([]byte("not an image")), "url": "https://example.invalid/private.jpg", "oversize": strings.Repeat("a", base64.StdEncoding.EncodedLen(coachImageMaxBytes)+1), "pixels": base64.StdEncoding.EncodeToString(bomb), "svg": base64.StdEncoding.EncodeToString([]byte(`<svg onload="alert(1)"/>`))} {
		t.Run(name, func(t *testing.T) {
			if _, e := normalizeCoachImage(raw); e == nil {
				t.Fatal("unsafe image accepted")
			}
		})
	}
}

func TestCoachCameraUnknownOutcomeCannotRetryAfterRestart(t *testing.T) {
	f := newAssessmentFixture(t)
	f.reply = func(*http.Request) (string, error) { return "", errors.New("synthetic response lost after dispatch") }
	in := coachInput{RequestID: "lost-photo", Action: "message", Text: "  literal question  ", Image: cameraPNG(), Locale: "en"}
	if w := f.call(in); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if f.calls.Load() != 1 {
		t.Fatal("missing dispatch")
	}
	// New handler/provider instance, same durable auth and owner store, no remote server.
	cfg := &serverConfig{authPath: f.cfg.authPath, historyPath: f.cfg.historyPath, httpClient: f.cfg.httpClient}
	h, e := newHandler(cfg)
	if e != nil {
		t.Fatal(e)
	}
	f.h = h
	f.cfg = cfg
	if w := f.call(in); w.Code != 200 || f.calls.Load() != 1 {
		t.Fatal("restart retried unknown paid attempt", w.Code, f.calls.Load())
	}
}

// Real SIGKILL with an in-process synthetic provider; no network or paid calls.
func TestCoachCameraDispatchProcessKill(t *testing.T) {
	type proof struct{ Auth, History, Token, Owner, Key string }
	in := coachInput{RequestID: "killed-photo", Action: "message", Text: " literal crash question ", Image: cameraPNG(), Locale: "en"}
	if marker := os.Getenv("KM004_CRASH_MARKER"); marker != "" {
		f := newAssessmentFixture(t)
		f.reply = func(*http.Request) (string, error) {
			b, _ := json.Marshal(proof{f.cfg.authPath, f.cfg.historyPath, f.token, f.owner, os.Getenv("PROVIDER_KEY_FILE")})
			if e := os.WriteFile(marker, b, 0600); e != nil {
				t.Fatal(e)
			}
			select {}
		}
		f.call(in)
		t.Fatal("child returned")
	}
	marker := filepath.Join(t.TempDir(), "marker")
	child := exec.Command(os.Args[0], "-test.run=^TestCoachCameraDispatchProcessKill$", "-test.count=1")
	child.Env = append(os.Environ(), "KM004_CRASH_MARKER="+marker)
	if e := child.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	var b []byte
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		b, _ = os.ReadFile(marker)
		if len(b) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(b) == 0 {
		t.Fatal("child never reached actual synthetic dispatch")
	}
	if e := child.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	_ = child.Wait()
	var p proof
	if e := json.Unmarshal(b, &p); e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(filepath.Dir(p.Auth))
	defer os.RemoveAll(filepath.Dir(p.Key))
	t.Setenv("PROVIDER_KEY_FILE", p.Key)
	calls := 0
	cfg := &serverConfig{authPath: p.Auth, historyPath: p.History, httpClient: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) { calls++; return nil, errors.New("must never retry") })}}
	h, e := newHandler(cfg)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(in)
	r := httptest.NewRequest("POST", "/v1/learning/coach", bytes.NewReader(raw))
	r.Header.Set("Authorization", "Bearer "+p.Token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || calls != 0 {
		t.Fatal("process death caused second provider call", w.Code, calls)
	}
	_ = cfg.coachStore(p.Owner).transaction(false, func(d *coachData) error {
		v := coachFind(d, in.RequestID)
		if v == nil || v.State != "pending" || v.Image == nil {
			t.Fatal("durable association missing after kill")
		}
		return nil
	})
}

func TestCoachCameraUnknownNewIdentityCannotRebillAfterPayloadExpiry(t *testing.T) {
	f := newAssessmentFixture(t)
	f.reply = func(*http.Request) (string, error) { return "", errors.New("synthetic uncertain dispatch") }
	in := coachInput{RequestID: "before-reload", Action: "message", Text: " exact question ", Image: cameraPNG(), Locale: "en"}
	if w := f.call(in); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { coachFind(d, in.RequestID).Image = nil; return nil }); e != nil {
		t.Fatal(e)
	}
	in.RequestID = "after-reload"
	in.Locale = "de"
	if w := f.call(in); w.Code != 200 || f.calls.Load() != 1 {
		t.Fatal("new client identity rebilled an uncertain photo question", w.Code, f.calls.Load())
	}
	in.Text = "changed association"
	if w := f.call(in); w.Code != 409 {
		t.Fatal("coalesced request identity was not reserved", w.Code)
	}
}

func TestCoachCameraDoesNotStrandReadableLegacyStore(t *testing.T) {
	f := newAssessmentFixture(t)
	e := f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error {
		d.Turns = append(d.Turns, coachTurn{ID: "large-legacy", Text: strings.Repeat("x", (7<<20)+(128<<10)), State: "completed"})
		return nil
	})
	if e != nil {
		t.Fatal("new image policy stranded a readable legacy store", e)
	}
	if e = f.cfg.coachStore(f.owner).transaction(true, func(d *coachData) error { d.Turns[0].SeenVersion = "seen"; return nil }); e != nil {
		t.Fatal("legacy mutation failed", e)
	}
}

func TestCoachCameraSweepPreservesUnknownDurableFields(t *testing.T) {
	f := newAssessmentFixture(t)
	store := f.cfg.coachStore(f.owner)
	raw := `{"future_policy":{"version":9},"turns":[{"id":"unknown","state":"failed","future_attempt":{"hold":"unknown"},"image":{"data":"private-synthetic","expires":"2000-01-01T00:00:00Z"}}],"receipts":[{"id":"reserved","digest":"x","future_receipt":{"cost":"unknown"}}]}`
	if e := os.WriteFile(store.lock.path, []byte(raw), 0600); e != nil {
		t.Fatal(e)
	}
	if e := store.transaction(false, func(*coachData) error { return nil }); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	for _, field := range []string{"future_policy", "future_attempt", "future_receipt"} {
		if !bytes.Contains(b, []byte(field)) {
			t.Errorf("sweep discarded %s", field)
		}
	}
	if bytes.Contains(b, []byte("private-synthetic")) {
		t.Fatal("expired pixels not deleted")
	}
}

func TestCoachCameraStorageRejectsAmbiguousDurableKeys(t *testing.T) {
	f := newAssessmentFixture(t)
	store := f.cfg.coachStore(f.owner)
	for _, raw := range []string{`{"turns":[],"turns":[],"receipts":[]}`, `{"turns":[],"receipts":[],"Turns":[]}`} {
		if e := os.WriteFile(store.lock.path, []byte(raw), 0600); e != nil {
			t.Fatal(e)
		}
		if e := store.transaction(true, func(*coachData) error { return nil }); e == nil {
			t.Fatal("ambiguous durable keys silently rewritten")
		}
		b, _ := os.ReadFile(store.lock.path)
		if string(b) != raw {
			t.Fatal("ambiguous record modified")
		}
	}
}

func TestCoachCameraAllOrientationsJPEGAndPNG(t *testing.T) {
	colors := []color.RGBA{{240, 10, 10, 255}, {10, 240, 10, 255}, {240, 240, 10, 255}, {10, 10, 240, 255}}
	m := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			m.Set(x, y, colors[(y/20)*2+x/40])
		}
	}
	expected := []int{0, 1, 3, 2, 0, 2, 3, 1}
	for _, format := range []string{"jpeg", "png"} {
		for orientation := 1; orientation <= 8; orientation++ {
			t.Run(fmt.Sprintf("%s-%d", format, orientation), func(t *testing.T) {
				var encoded bytes.Buffer
				if format == "jpeg" {
					_ = jpeg.Encode(&encoded, m, &jpeg.Options{Quality: 95})
				} else {
					_ = png.Encode(&encoded, m)
				}
				tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, byte(orientation), 0, 0, 0, 0, 0, 0, 0}
				var raw []byte
				if format == "jpeg" {
					exif := append([]byte("Exif\x00\x00"), tiff...)
					raw = append(raw, encoded.Bytes()[:2]...)
					raw = append(raw, 0xff, 0xe1, 0, byte(len(exif)+2))
					raw = append(raw, exif...)
					raw = append(raw, encoded.Bytes()[2:]...)
				} else {
					chunk := append([]byte("eXIf"), tiff...)
					length := make([]byte, 4)
					binary.BigEndian.PutUint32(length, uint32(len(tiff)))
					raw = append(raw, encoded.Bytes()[:33]...)
					raw = append(raw, length...)
					raw = append(raw, chunk...)
					binary.BigEndian.PutUint32(length, crc32.ChecksumIEEE(chunk))
					raw = append(raw, length...)
					raw = append(raw, encoded.Bytes()[33:]...)
				}
				normalized, e := normalizeCoachImage(base64.StdEncoding.EncodeToString(raw))
				if e != nil {
					t.Fatal(e)
				}
				b, _ := base64.StdEncoding.DecodeString(normalized)
				out, _, e := image.Decode(bytes.NewReader(b))
				if e != nil {
					t.Fatal(e)
				}
				w, h := 80, 40
				if orientation >= 5 {
					w, h = h, w
				}
				if out.Bounds().Dx() != w || out.Bounds().Dy() != h {
					t.Fatal("wrong oriented bounds")
				}
				got := color.RGBAModel.Convert(out.At(5, 5)).(color.RGBA)
				want := colors[expected[orientation-1]]
				delta := func(a, b uint8) int {
					v := int(a) - int(b)
					if v < 0 {
						return -v
					}
					return v
				}
				if delta(got.R, want.R)+delta(got.G, want.G)+delta(got.B, want.B) > 70 {
					t.Fatal("wrong oriented pixels", got, want)
				}
			})
		}
	}
}

func TestCoachCameraForeignCorruptionCannotBlockCurrentOwner(t *testing.T) {
	f := newAssessmentFixture(t)
	foreign := f.cfg.coachStore("foreign-corrupt")
	if e := os.WriteFile(foreign.lock.path, []byte(`{"future":"corrupt"`), 0600); e != nil {
		t.Fatal(e)
	}
	w := f.call(coachInput{RequestID: "free-entry", Action: "entry", Locale: "en"})
	if w.Code != 200 {
		t.Fatal("foreign corruption blocked current owner", w.Code)
	}
}

func TestCoachCameraTerminalHeadroomWorstEscaping(t *testing.T) {
	f := newAssessmentFixture(t)
	store := f.cfg.coachStore(f.owner)
	now := time.Now().Add(time.Hour)
	e := store.transaction(true, func(d *coachData) error {
		d.Turns = []coachTurn{{ID: "padding", State: "completed"}, {ID: "pending-photo", State: "pending", ImageDigest: "synthetic-association", Image: &coachImage{Data: cameraPNG(), Expires: now}}}
		for i := 0; i < 10000; i++ {
			d.Receipts = append(d.Receipts, coachReceipt{ID: strings.Repeat("\x01", 110) + fmt.Sprintf("%018d", i), Digest: strings.Repeat("f", 64)})
		}
		b, _ := json.Marshal(d)
		target := (8 << 20) - (64 << 10) - 256
		if len(b) > target {
			t.Fatal("fixture exceeds planned capacity before padding")
		}
		d.Turns[0].Text = strings.Repeat("x", target-len(b))
		return nil
	})
	if e != nil {
		t.Fatal("pending admission rejected with reserved headroom", e)
	}
	long := func(n int) string { return strings.Repeat("\x01", n) }
	result := &coachResult{Kind: "clarification", Message: long(1200), Prompt: long(500), Quote: long(1800), Explanation: long(1200), Clue: long(300), TargetText: long(120), ClueLanguage: long(20), AnswerLanguage: long(20)}
	for i := 0; i < 5; i++ {
		result.Answers = append(result.Answers, long(300))
		result.IncorrectAnswers = append(result.IncorrectAnswers, long(300))
	}
	if e := store.transaction(true, func(d *coachData) error {
		v := coachFind(d, "pending-photo")
		v.State = "completed"
		v.Result = result
		return nil
	}); e != nil {
		t.Fatal("largest escaped terminal transition stranded", e)
	}
	before, _ := os.ReadFile(store.lock.path)
	if e := store.transaction(true, func(d *coachData) error {
		for i := 0; i < 8; i++ {
			d.Turns = append(d.Turns, coachTurn{ID: fmt.Sprint(i), State: "pending", ImageDigest: "capacity-only", Image: &coachImage{Data: strings.Repeat("A", base64.StdEncoding.EncodedLen(512<<10)), Expires: now}})
		}
		return nil
	}); e == nil {
		t.Fatal("over-capacity photos and full escaped receipts admitted")
	}
	after, _ := os.ReadFile(store.lock.path)
	if !bytes.Equal(before, after) {
		t.Fatal("failed capacity admission altered durable evidence")
	}
}

func TestCoachCameraDiagnosticsNeverLogPixels(t *testing.T) {
	if os.Getenv("KM004_PHOTO_LOG_CHILD") == "1" {
		f := newAssessmentFixture(t)
		f.reply = func(*http.Request) (string, error) { return "", errors.New("PRIVATE_IMAGE_SENTINEL " + cameraPNG()) }
		if w := f.call(coachInput{RequestID: "log-photo", Action: "message", Text: "PRIVATE_IMAGE_SENTINEL", Image: cameraPNG(), Locale: "en"}); w.Code != 200 {
			t.Fatal("synthetic photo log fixture failed")
		}
		return
	}
	child := exec.Command(os.Args[0], "-test.run=^TestCoachCameraDiagnosticsNeverLogPixels$", "-test.count=1")
	child.Env = append(os.Environ(), "KM004_PHOTO_LOG_CHILD=1")
	output, e := child.CombinedOutput()
	if e != nil {
		t.Fatal("photo log subprocess failed")
	}
	for _, secret := range []string{"PRIVATE_IMAGE_SENTINEL", cameraPNG(), "data:image/", "/9j/"} {
		if bytes.Contains(output, []byte(secret)) {
			t.Fatal("private photo content escaped diagnostics")
		}
	}
	if bytes.Count(output, []byte("coach_request ")) != 1 || bytes.Count(output, []byte("coach_failure ")) != 1 {
		t.Fatal("actual handler logging was not exercised")
	}
}
