package main

import (
	"net/http"
	"path/filepath"
	"strings"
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
	if r.Method == "POST" {
		if !learningDecode(w, r, &struct{}{}) {
			return
		}
		unlock, err := p.lockOwner(r.Context(), owner)
		if err != nil {
			writeError(w, 408, "request canceled")
			return
		}
		defer unlock()
	}
	var text, translation string
	err := cfg.dictationAuthorized(r, owner, false, func(d *dictationData) error {
		v, err := previewAttempt(d, id)
		if err != nil {
			return err
		}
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
	writeJSON(w, 200, map[string]any{"text": text, "translation": translation, "can_translate": connected})
}
