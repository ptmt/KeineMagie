package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"time"
)

const spokenMaxBytes = 2 << 20
const spokenMaxSeconds = 30

// The original task, audio and provider transcript are immutable. Preview is an
// independent learner edit; assessment is still a separate Coach action.
type coachSpokenRecord struct {
	Language       string          `json:"language"`
	ID             string          `json:"id"`
	TurnID         string          `json:"turn_id"`
	OriginalTurnID string          `json:"original_turn_id"`
	State          string          `json:"state"`
	Transcript     string          `json:"transcript"`
	Preview        string          `json:"preview"`
	Revision       int             `json:"revision"`
	CreatedAt      time.Time       `json:"created_at"`
	ExpiresAt      time.Time       `json:"expires_at"`
	Digest         string          `json:"digest,omitempty"`
	MIME           string          `json:"mime,omitempty"`
	Bytes          int             `json:"bytes,omitempty"`
	Seconds        float64         `json:"seconds,omitempty"`
	Error          string          `json:"error,omitempty"`
	Usage          json.RawMessage `json:"usage,omitempty"`
}
type coachSpokenInput struct {
	Action    string `json:"action"`
	RequestID string `json:"request_id"`
	TurnID    string `json:"turn_id"`
	OwnerID   string `json:"owner_id"`
	Preview   string `json:"preview"`
	Revision  int    `json:"revision"`
}

func spokenFind(d *coachData, id string) *coachSpokenRecord {
	for i := range d.Spoken {
		if d.Spoken[i].ID == id {
			return &d.Spoken[i]
		}
	}
	return nil
}

// No production transcription budget has been authorized. This gate is not
// configurable through ambient API keys, TTS limits or personal OAuth grants.
func (cfg *serverConfig) coachSpokenHTTP(w http.ResponseWriter, r *http.Request, owner string) {
	if e := cfg.coachWrite(r, owner, func(d *coachData) error {
		return spokenSweepData(d, filepath.Dir(cfg.spokenAudioPath(owner, "sweep")), time.Now())
	}); e != nil {
		coachError(w, e)
		return
	}
	if r.Method == "GET" && r.URL.Query().Get("id") != "" {
		cfg.spokenRead(w, r, owner)
		return
	}
	if r.Method == "GET" {
		writeJSON(w, 200, map[string]any{"error_code": cfg.spokenBudgetStatus(), "configuration_required": !cfg.spokenAvailable(), "model": "gpt-transcribe", "max_seconds": spokenMaxSeconds, "max_bytes": spokenMaxBytes})
		return
	}
	if r.Method != "POST" {
		coachFailure(w, 405, "invalid", "method not allowed")
		return
	}
	if r.Header.Get("Content-Type") != "application/json" && cfg.spokenAvailable() {
		cfg.spokenUpload(w, r, owner)
		return
	}
	if r.Header.Get("Content-Type") != "application/json" {
		coachFailure(w, 503, "spoken_configuration_required", "Transcription requires explicit provider, model, key file and monthly budget policy. You can type your answer.")
		return
	}
	var in coachSpokenInput
	if !learningDecode(w, r, &in) {
		return
	}
	if in.OwnerID != "" && in.OwnerID != owner {
		coachFailure(w, 409, "conflict", "owner changed")
		return
	}
	if in.Action != "start" {
		cfg.spokenMutation(w, r, owner, in)
		return
	}
	if in.RequestID == "" || len(in.RequestID) > 128 {
		coachFailure(w, 400, "invalid", "invalid spoken action")
		return
	}
	var record coachSpokenRecord
	e := cfg.coachWrite(r, owner, func(d *coachData) error {
		if old := spokenFind(d, in.RequestID); old != nil {
			if old.OriginalTurnID != in.TurnID {
				return errCoachConflict
			}
			record = *old
			return nil
		}
		active := 0
		for _, v := range d.Spoken {
			if v.State != "canceled" && v.State != "expired" {
				active++
			}
		}
		if active >= 50 || len(d.Spoken) >= 10000 || len(d.Turns) >= 250 {
			return errors.New("spoken storage limit")
		}
		if coachFind(d, in.RequestID) != nil {
			return errCoachConflict
		}
		original := coachFind(d, in.TurnID)
		if original == nil || original.State != "completed" || original.Result == nil || original.Result.Kind == "spoken_answer" {
			return errCoachConflict
		}
		if _, e := cfg.coachAssessmentSource(owner, *original); e != nil {
			return errCoachConflict
		}
		language := original.Language
		if coachTaskKind(original.Result) == "context_translation" {
			language = original.Result.AnswerLanguage
		}
		switch language {
		case "de", "en", "ru", "es", "fr":
		default:
			return errCoachConflict
		}
		copyResult := *original.Result
		copyResult.OriginalKind = copyResult.Kind
		copyResult.Kind = "spoken_answer"
		now := time.Now().UTC()
		d.Turns = append(d.Turns, coachTurn{ID: in.RequestID, State: "completed", At: now, Locale: original.Locale, Language: original.Language, Result: &copyResult, Assisted: original.Assisted})
		record = coachSpokenRecord{Language: language, ID: in.RequestID, TurnID: in.RequestID, OriginalTurnID: in.TurnID, State: "ready", CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour)}
		d.Spoken = append(d.Spoken, record)
		return nil
	})
	if e != nil {
		coachError(w, e)
		return
	}
	writeJSON(w, 200, record)
}
