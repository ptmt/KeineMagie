package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Production construction requires a separate explicit transcription policy
// and key-file selector. Synthetic fixtures remain loopback-only. An empty
// endpoint selects the official HTTPS transcription endpoint without fallback.
type spokenOpenAIConfig struct {
	key, endpoint string
	client        *http.Client
}

type spokenFixtureConfig struct {
	key, endpoint string
	client        *http.Client
}

func (c *spokenFixtureConfig) valid() bool {
	if c == nil || c.key != "km003-synthetic-no-credential" || c.client == nil {
		return false
	}
	u, e := url.Parse(c.endpoint)
	return e == nil && u.Scheme == "http" && u.Hostname() == "127.0.0.1" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}
func (cfg *serverConfig) spokenAudioPath(owner, id string) string {
	return filepath.Join(filepath.Dir(cfg.historyPath), "spoken-audio", sessionHash(owner), sessionHash(id)+".audio")
}
func spokenWriteAudio(path string, b []byte) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".recording-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = f.Chmod(0600); e != nil {
		return e
	}
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (cfg *serverConfig) spokenRead(w http.ResponseWriter, r *http.Request, owner string) {
	var record coachSpokenRecord
	e := cfg.spokenProducer(owner, r.URL.Query().Get("id")).locked(func() error {
		return cfg.coachWrite(r, owner, func(d *coachData) error {
			v := spokenFind(d, r.URL.Query().Get("id"))
			if v == nil {
				return errCoachConflict
			}
			if time.Now().After(v.ExpiresAt) {
				v.State = "expired"
				v.Transcript = ""
				v.Preview = ""
				if e := os.Remove(cfg.spokenAudioPath(owner, v.ID)); e != nil && !os.IsNotExist(e) {
					return e
				}
			}
			if v.State == "prepared" || v.State == "released_never_sent" {
				if e := os.Remove(cfg.spokenAudioPath(owner, v.ID)); e != nil && !os.IsNotExist(e) {
					return e
				}
				v.State = "ready"
			}
			record = *v
			return nil
		})
	})
	if e != nil {
		coachError(w, e)
		return
	}
	if r.URL.Query().Get("audio") == "1" {
		if record.State == "canceled" || record.State == "expired" {
			coachFailure(w, 410, "spoken_gone", "recording deleted")
			return
		}
		f, e := os.Open(cfg.spokenAudioPath(owner, record.ID))
		if e != nil {
			coachFailure(w, 404, "spoken_gone", "recording unavailable")
			return
		}
		defer f.Close()
		info, e := f.Stat()
		if e != nil {
			coachError(w, e)
			return
		}
		w.Header().Set("Content-Type", record.MIME)
		http.ServeContent(w, r, "recording", info.ModTime(), f)
		return
	}
	writeJSON(w, 200, record)
}
func (cfg *serverConfig) spokenMutation(w http.ResponseWriter, r *http.Request, owner string, in coachSpokenInput) {
	if in.RequestID == "" || len(in.RequestID) > 128 || runeCount(in.Preview) > 2000 {
		coachFailure(w, 400, "invalid", "invalid spoken draft")
		return
	}
	var record coachSpokenRecord
	e := cfg.coachWrite(r, owner, func(d *coachData) error {
		v := spokenFind(d, in.RequestID)
		if v == nil && in.Action == "cancel" {
			if len(d.Spoken) >= 10000 {
				return errCoachConflict
			}
			d.Spoken = append(d.Spoken, coachSpokenRecord{ID: in.RequestID, State: "canceled", ExpiresAt: time.Now().Add(24 * time.Hour)})
			return nil
		}
		if v == nil {
			return errCoachConflict
		}
		switch in.Action {
		case "cancel":
			if e := os.Remove(cfg.spokenAudioPath(owner, v.ID)); e != nil && !os.IsNotExist(e) {
				return e
			}
			v.State = "canceled"
			v.Transcript = ""
			v.Preview = ""
			v.Revision++
		case "draft":
			if v.State != "completed" || v.Revision != in.Revision || time.Now().After(v.ExpiresAt) {
				return errCoachConflict
			}
			v.Preview = in.Preview
			v.Revision++
		default:
			return errCoachConflict
		}
		record = *v
		return nil
	})
	if e != nil {
		coachError(w, e)
		return
	}
	writeJSON(w, 200, record)
}

// Validate PCM WAV from bytes; never trust a client duration or filename. Other
// containers remain fail-closed until a bounded decoder is configured/verified.
func spokenInspect(b []byte) (string, float64, error) {
	invalid := errors.New("unsupported or corrupt recording")
	if len(b) < 44 || len(b) > spokenMaxBytes || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" || uint64(binary.LittleEndian.Uint32(b[4:8])) != uint64(len(b)-8) {
		return "", 0, invalid
	}
	rate, align, data, channels, bits := 0, 0, 0, 0, 0
	seenFormat, seenData := false, false
	offset := 12
	for offset < len(b) {
		if len(b)-offset < 8 {
			return "", 0, invalid
		}
		n := int(binary.LittleEndian.Uint32(b[offset+4:]))
		start := offset + 8
		if n > len(b)-start {
			return "", 0, invalid
		}
		switch string(b[offset : offset+4]) {
		case "fmt ":
			if seenFormat || seenData || (n != 16 && n != 18) || binary.LittleEndian.Uint16(b[start:]) != 1 {
				return "", 0, invalid
			}
			if n == 18 && binary.LittleEndian.Uint16(b[start+16:]) != 0 {
				return "", 0, invalid
			}
			seenFormat = true
			channels = int(binary.LittleEndian.Uint16(b[start+2:]))
			rate = int(binary.LittleEndian.Uint32(b[start+4:]))
			align = int(binary.LittleEndian.Uint16(b[start+12:]))
			bits = int(binary.LittleEndian.Uint16(b[start+14:]))
			if channels < 1 || channels > 2 || rate < 8000 || rate > 48000 || bits != 16 || align != channels*2 || uint64(binary.LittleEndian.Uint32(b[start+8:])) != uint64(rate*align) {
				return "", 0, invalid
			}
		case "data":
			if !seenFormat || seenData || n < align || n%align != 0 {
				return "", 0, invalid
			}
			seenData = true
			data = n
		}
		offset = start + n
		if n%2 != 0 {
			if offset >= len(b) {
				return "", 0, invalid
			}
			offset++
		}
	}
	if offset != len(b) || !seenFormat || !seenData {
		return "", 0, invalid
	}
	seconds := float64(data) / float64(rate*align)
	if seconds > spokenMaxSeconds || seconds < 0.1 {
		return "", 0, invalid
	}
	return "audio/wav", seconds, nil
}
func (cfg *serverConfig) spokenUpload(w http.ResponseWriter, r *http.Request, owner string) {
	if !cfg.spokenAvailable() {
		coachFailure(w, 503, "spoken_configuration_required", "Transcription configuration required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, spokenMaxBytes+16384)
	defer r.Body.Close()
	// Keep at most the bounded upload in memory: no default /tmp multipart spool.
	if e := r.ParseMultipartForm(spokenMaxBytes + 16384); e != nil {
		coachFailure(w, 400, "invalid", "invalid or oversized multipart recording")
		return
	}
	defer r.MultipartForm.RemoveAll()
	if len(r.MultipartForm.File) != 1 || len(r.MultipartForm.File["audio"]) != 1 || len(r.MultipartForm.Value) != 2 || len(r.MultipartForm.Value["request_id"]) != 1 || len(r.MultipartForm.Value["owner_id"]) != 1 {
		coachFailure(w, 400, "invalid", "invalid recording fields")
		return
	}
	id := r.FormValue("request_id")
	if id == "" || len(id) > 128 || r.FormValue("owner_id") != owner {
		coachFailure(w, 409, "conflict", "owner or recording changed")
		return
	}
	file, _, e := r.FormFile("audio")
	if e != nil {
		coachFailure(w, 400, "invalid", "recording missing")
		return
	}
	defer file.Close()
	b, e := io.ReadAll(io.LimitReader(file, spokenMaxBytes+1))
	if e != nil {
		coachFailure(w, 400, "invalid", "recording unreadable")
		return
	}
	mime, seconds, e := cfg.spokenInspectMedia(r.Context(), owner, b)
	if e != nil {
		coachFailure(w, 415, "spoken_format", "Use a valid short PCM WAV recording")
		return
	}
	if e := cfg.spokenProducer(owner, id).locked(func() error { cfg.spokenProcessUpload(w, r, owner, id, b, mime, seconds); return nil }); e != nil {
		coachError(w, e)
	}
}
func (cfg *serverConfig) spokenProducer(owner, id string) *historyStore {
	return &historyStore{path: filepath.Join(filepath.Dir(cfg.historyPath), "spoken-producers", sessionHash(owner)+"-"+sessionHash(id))}
}
func (cfg *serverConfig) spokenProcessUpload(w http.ResponseWriter, r *http.Request, owner, id string, b []byte, mime string, seconds float64) {
	transport, monthly, ok := cfg.spokenTransport()
	if !ok {
		coachFailure(w, 503, "spoken_configuration_required", "Transcription configuration required")
		return
	}
	sum := sha256.Sum256(b)
	digest := hex.EncodeToString(sum[:])
	dispatch := false
	var record coachSpokenRecord
	e := cfg.coachWrite(r, owner, func(d *coachData) error {
		v := spokenFind(d, id)
		if v == nil || v.State == "canceled" || time.Now().After(v.ExpiresAt) {
			return errCoachConflict
		}
		if v.Digest != "" {
			if v.Digest != digest {
				return errCoachConflict
			}
			if v.State != "ready" && v.State != "prepared" {
				record = *v
				return nil
			}
		}
		turn := coachFind(d, v.TurnID)
		if turn == nil || turn.Attempt != nil {
			return errCoachConflict
		}
		if _, e := cfg.coachAssessmentSource(owner, *turn); e != nil {
			return errCoachConflict
		}
		if e := spokenWriteAudio(cfg.spokenAudioPath(owner, id), b); e != nil {
			return e
		}
		v.Digest = digest
		v.MIME = mime
		v.Bytes = len(b)
		v.Seconds = seconds
		v.State = "prepared"
		record = *v
		return nil
	})
	if e != nil {
		coachError(w, e)
		return
	}
	if record.State != "prepared" {
		writeJSON(w, 200, record)
		return
	}
	// Commit dispatch intent while fenced by auth and cancellation. A crash after
	// this commit is UNKNOWN and cannot cause any duplicate provider request.
	e = cfg.coachWrite(r, owner, func(d *coachData) error {
		v := spokenFind(d, id)
		if v == nil || v.State != "prepared" || !time.Now().Before(v.ExpiresAt) {
			return errCoachConflict
		}
		if r.Context().Err() != nil {
			if e := os.Remove(cfg.spokenAudioPath(owner, v.ID)); e != nil && !os.IsNotExist(e) {
				return e
			}
			v.State = "released_never_sent"
			record = *v
			return nil
		}
		if e := cfg.spokenBudgetIntent(owner, id, seconds, monthly, time.Now()); e != nil {
			if errors.Is(e, errSpokenBudget) || errors.Is(e, errSpokenDuplicate) {
				return e
			}
			return errSpokenLedger
		}
		v.State = "dispatched"
		record = *v
		dispatch = true
		return nil
	})
	if e != nil {
		if errors.Is(e, errSpokenBudget) {
			coachFailure(w, 429, "spoken_budget_exhausted", "Transcription monthly budget unavailable")
			return
		}
		if errors.Is(e, errSpokenDuplicate) {
			coachFailure(w, 409, "spoken_identity_attempted", "Recording identity already attempted; no retry")
			return
		}
		if errors.Is(e, errSpokenLedger) {
			coachFailure(w, 503, "spoken_budget_unavailable", "Transcription ledger unavailable")
			return
		}
		coachError(w, e)
		return
	}
	if !dispatch {
		writeJSON(w, 200, record)
		return
	}
	transcript, usage, code := spokenTranscribe(r.Context(), transport, b, mime, record.Language, func(usage json.RawMessage) error { return cfg.spokenBudgetSettle(owner, id, usage) })
	if code == "budget_unavailable" {
		coachFailure(w, 503, "spoken_budget_unavailable", "Transcription receipt unavailable; no retry")
		return
	}

	e = cfg.coachWrite(r, owner, func(d *coachData) error {
		v := spokenFind(d, id)
		if v == nil {
			return errCoachConflict
		}
		v.Usage = usage
		if v.State == "canceled" || v.State == "expired" || !time.Now().Before(v.ExpiresAt) {
			if v.State != "canceled" {
				v.State = "expired"
			}
			v.Transcript = ""
			v.Preview = ""
			if e := os.Remove(cfg.spokenAudioPath(owner, v.ID)); e != nil && !os.IsNotExist(e) {
				return e
			}
			record = *v
			return nil
		}
		if v.State != "dispatched" {
			return errCoachConflict
		}
		v.Usage = usage
		v.Error = code
		if code != "" {
			v.State = "unknown"
		} else {
			turn := coachFind(d, v.TurnID)
			if turn == nil {
				return errCoachConflict
			}
			if _, e := cfg.coachAssessmentSource(owner, *turn); e != nil {
				v.State = "source_changed"
				record = *v
				return nil
			}
			v.State = "completed"
			v.Transcript = transcript
			v.Preview = transcript
			v.Revision++
		}
		record = *v
		return nil
	})
	if e != nil {
		coachError(w, e)
		return
	}
	if code != "" {
		status := 502
		if code == "provider_auth" {
			status = 401
		}
		if strings.HasPrefix(code, "provider_429") {
			status = 429
		}
		coachFailure(w, status, "spoken_"+code, "Transcription did not complete. Keep your recording; refresh saved status. No automatic retry.")
		return
	}
	writeJSON(w, 200, record)
}
func spokenTranscribe(parent context.Context, c spokenOpenAIConfig, b []byte, mime string, language string, receipts ...func(json.RawMessage) error) (string, json.RawMessage, string) {
	if c.endpoint == "" {
		c.endpoint = "https://api.openai.com/v1/audio/transcriptions"
	}
	u, e := url.Parse(c.endpoint)
	if e != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !((u.Scheme == "https" && u.Host == "api.openai.com" && u.Path == "/v1/audio/transcriptions") || (u.Scheme == "http" && u.Hostname() == "127.0.0.1" && c.key == "km003-synthetic-no-credential")) || c.key == "" || len(c.key) > 4096 || strings.ContainsAny(c.key, "\r\n \t") {
		return "", nil, "configuration_required"
	}
	if c.client == nil {
		c.client = &http.Client{}
	}
	ctx, cancel := context.WithTimeout(parent, 35*time.Second)
	defer cancel()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	m.WriteField("model", "gpt-transcribe")
	m.WriteField("response_format", "json")
	m.WriteField("languages[]", language)
	part, e := m.CreateFormFile("file", "recording."+spokenExtension(mime))
	if e != nil {
		return "", nil, "unknown"
	}
	part.Write(b)
	m.Close()
	req, e := http.NewRequestWithContext(ctx, "POST", c.endpoint, &body)
	if e != nil {
		return "", nil, "unknown"
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", m.FormDataContentType())
	// Do not follow redirects or retry. The synthetic key must stay loopback.
	client := *c.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, e := client.Do(req)
	if e != nil {
		return "", nil, "unknown"
	}
	defer response.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(response.Body, 32769))
	if e != nil || len(raw) > 32768 {
		return "", nil, "unknown"
	}
	if response.StatusCode == 401 {
		return "", nil, "provider_auth"
	}
	if response.StatusCode == 429 {
		var failure struct {
			Error struct {
				Code string `json:"code"`
				Type string `json:"type"`
			} `json:"error"`
		}
		json.Unmarshal(raw, &failure)
		if failure.Error.Code == "insufficient_quota" || failure.Error.Type == "insufficient_quota" {
			return "", nil, "provider_429_quota"
		}
		if failure.Error.Code == "rate_limit_exceeded" || failure.Error.Type == "rate_limit_error" {
			return "", nil, "provider_429_throttle"
		}
		return "", nil, "provider_429_unknown"
	}
	if response.StatusCode != 200 {
		return "", nil, "unknown"
	}
	var result struct {
		Text  json.RawMessage `json:"text"`
		Usage json.RawMessage `json:"usage"`
	}
	fields, err := spokenResponseFields(raw)
	if err != nil {
		return "", nil, "invalid_response"
	}
	result.Text, result.Usage = fields["text"], fields["usage"]

	// Persist the independent monetary receipt before interpreting transcript
	// content, or attempting any auth-fenced/source-fenced publication.
	for _, receipt := range receipts {
		if e := receipt(result.Usage); e != nil {
			return "", result.Usage, "budget_unavailable"
		}
	}
	// Local records retain only safe duration metadata; extra provider fields
	// never become a monetary refund or private content in a cancellation row.
	var safe struct {
		Type    string   `json:"type"`
		Seconds *float64 `json:"seconds"`
	}
	if json.Unmarshal(result.Usage, &safe) == nil && safe.Type == "duration" && safe.Seconds != nil {
		normalized, err := json.Marshal(safe)
		if _, valid := spokenUsageCharge(normalized); err == nil && valid {
			result.Usage = normalized
		} else {
			result.Usage = nil
		}
	} else {
		result.Usage = nil
	}
	var text string
	if json.Unmarshal(result.Text, &text) != nil || strings.TrimSpace(text) == "" || runeCount(text) > 2000 {
		return "", result.Usage, "invalid_response"
	}
	return text, result.Usage, ""
}

// The envelope may include documented provider fields, but ambiguous keys are
// never a receipt. Usage itself uses the exact, bounded duration schema.
func spokenResponseFields(raw []byte) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	token, e := d.Token()
	if e != nil || token != json.Delim('{') {
		return nil, errors.New("invalid response")
	}
	fields := map[string]json.RawMessage{}
	seen := map[string]bool{}
	for d.More() {
		key, e := d.Token()
		if e != nil {
			return nil, e
		}
		s, ok := key.(string)
		lower := strings.ToLower(s)
		if !ok || seen[lower] || len(seen) >= 128 || ((lower == "usage" || lower == "text") && lower != s) {
			return nil, errors.New("ambiguous response")
		}
		seen[lower] = true
		var value json.RawMessage
		if e = d.Decode(&value); e != nil {
			return nil, e
		}
		fields[s] = value
	}
	if _, e = d.Token(); e != nil {
		return nil, e
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, errors.New("trailing response")
	}
	return fields, nil
}
