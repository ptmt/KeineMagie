package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// The first reading is separate from the assisted reveal during practice.
// Recheck eligibility under the owner lock before returning any source text.
func previewAttempt(d *dictationData, id string) (*dictationRecord, error) {
	v := dictationFind(d, id)
	if v == nil {
		return nil, errDictationMissing
	}
	if v.Checked || v.Assisted || v.Draft != "" || v.Replays != 0 || len(v.Ready) != 0 ||
		v.Playback.Active != nil || v.Playback.WholeStarts != 0 || len(v.Playback.Listens) != 0 ||
		(v.PacingHistory != nil && (v.PacingHistory.Replays != 0 || len(v.PacingHistory.Playback.Listens) != 0)) {
		return nil, errDictationConflict
	}
	return v, nil
}

func (cfg *serverConfig) editDictationPreview(w http.ResponseWriter, r *http.Request, owner, id string) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		Text     string `json:"text"`
		Revision *int   `json:"revision"`
	}
	if !learningDecode(w, r, &in) {
		return
	}
	if in.Revision == nil || strings.TrimSpace(in.Text) == "" || runeCount(in.Text) > 1800 || len(dictationWords.FindAllString(in.Text, -1)) > 300 {
		writeError(w, 400, "invalid dictation text or revision")
		return
	}
	// Do not change the meaning of an asset while a producer holds its lease.
	root := cfg.dictationRoot(owner)
	lock, err := os.OpenFile(filepath.Join(filepath.Dir(root), "generation.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		dictationError(w, err)
		return
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		writeError(w, 429, "audio busy")
		return
	}
	errEditTooLong := errors.New("too many sentences")
	var out dictationRecord
	err = cfg.dictationWrite(r, owner, func(d *dictationData) error {
		v, err := previewAttempt(d, id)
		if err != nil {
			return err
		}
		if v.Revision != *in.Revision {
			if v.Revision == *in.Revision+1 && v.Text == in.Text {
				out = *v
				return nil
			}
			return errDictationConflict
		}
		if v.Text == in.Text {
			out = *v
			return nil
		}
		// A crash between publishing a WAV and updating Ready can leave an orphan.
		if _, err := os.Stat(filepath.Join(root, id)); !os.IsNotExist(err) {
			return errDictationConflict
		}
		plan := dictationPlan(in.Text)
		var pacing *dictationPacing
		if v.PlaybackPolicyVersion == 2 {
			if v.Pacing == nil {
				return errDictationConflict
			}
			plan = dictationPacingPlan(in.Text, nil, v.Pacing.Repeats)
			pacing = v.Pacing
		}
		if len(plan) > dictationPlanLimit(pacing) {
			return errEditTooLong
		}
		v.Text = in.Text
		v.Plan = plan
		v.Step = 0
		v.PreviewRussian = ""
		v.Revision++
		v.MutationID = ""
		v.Playback.Revision++
		if v.PlaybackPolicyVersion == 2 {
			v.Playback.Cursor = 0
		} else {
			v.Playback.Cursor = 1
		}
		out = *v
		return nil
	})
	if err == errEditTooLong {
		writeError(w, 400, "too many sentences")
		return
	}
	if err != nil {
		dictationError(w, err)
		return
	}
	writeJSON(w, 200, dictationPublic(out, false))
}

func (cfg *serverConfig) savedRussian(owner, german string) string {
	h := &historyStore{path: filepath.Join(filepath.Dir(cfg.historyPath), "users", sessionHash(owner)+".json")}
	items, err := h.list()
	if err != nil {
		return ""
	}
	for _, item := range items {
		if item.SourceLanguage == "de" && item.TargetLanguage == "ru" &&
			strings.TrimSpace(item.Text) == strings.TrimSpace(german) && strings.TrimSpace(item.Translation) != "" {
			return item.Translation
		}
	}
	return ""
}

func (cfg *serverConfig) dictationPreview(w http.ResponseWriter, r *http.Request, owner, id string) {
	w.Header().Set("Cache-Control", "no-store")
	p := cfg.provider
	// Serialize generation with other requests for this account, then check
	// the cache again so two open tabs do not translate the same text twice.
	var expected struct {
		Revision *int `json:"revision"`
	}
	if r.Method == "POST" {
		if !learningDecode(w, r, &expected) {
			return
		}
		unlock, err := p.lockOwner(r.Context(), owner)
		if err != nil {
			writeError(w, 408, "request canceled")
			return
		}
		defer unlock()
	}
	var revision int
	var text, translation string
	err := cfg.dictationAuthorized(r, owner, false, func(d *dictationData) error {
		v, err := previewAttempt(d, id)
		if err != nil {
			return err
		}
		if expected.Revision != nil && *expected.Revision != v.Revision {
			return errDictationConflict
		}
		revision = v.Revision
		text = v.Text
		for _, other := range d.Items {
			if other.Text == text && other.PreviewRussian != "" {
				translation = other.PreviewRussian
				break
			}
		}
		return nil
	})
	if err != nil {
		dictationError(w, err)
		return
	}
	if translation == "" {
		translation = cfg.savedRussian(owner, text)
	}
	if r.Method == "POST" && translation == "" {
		consume, release, err := p.reserveTranslationPlan(owner, cfg.auth.now(), 1)
		if err != nil {
			writeError(w, 429, "translation quota unavailable")
			return
		}
		defer release()
		credential, err := p.access(r.Context(), owner)
		if err != nil {
			writeError(w, 503, "provider connection required")
			return
		}
		if !p.allow(owner+"translate", 20) || consume(cfg.auth.now()) != nil {
			writeError(w, 429, "translation quota unavailable")
			return
		}
		translation, err = p.translate(r.Context(), credential.AccessToken, preferredTranslationModel,
			translationInput{Text: text, SourceLanguage: "de", TargetLanguage: "ru"})
		if err != nil || runeCount(translation) > 8000 {
			writeError(w, 502, "translation unavailable")
			return
		}
		// Store only the translation. No draft revision, hint, or translator
		// history entry is created by reading a dictation.
		err = cfg.dictationWrite(r, owner, func(d *dictationData) error {
			v, err := previewAttempt(d, id)
			if err != nil {
				return err
			}
			if v.Text != text {
				return errDictationConflict
			}
			v.PreviewRussian = translation
			return nil
		})
		if err != nil {
			dictationError(w, err)
			return
		}
	}
	connected := false
	if translation == "" {
		c, err := p.load(owner)
		connected = err == nil && c.AccessToken != ""
	}
	writeJSON(w, 200, map[string]any{"text": text, "translation": translation, "can_translate": connected, "revision": revision})
}
