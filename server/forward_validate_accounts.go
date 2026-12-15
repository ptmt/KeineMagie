package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

func forwardAuth(d authData) (bool, error) {
	users := forwardIDs{}
	for key, id := range d.Users {
		subject, ok := strings.CutPrefix(key, "https://appleid.apple.com\x00")
		if !ok || strings.TrimSpace(subject) == "" || strings.ContainsRune(subject, 0) || !users.add(id) {
			return false, errForwardStore
		}
	}
	for key, s := range d.Sessions {
		if !forwardHash.MatchString(key) || !users[s.UserID] || s.Expires.IsZero() || s.Kind != "" && s.Kind != "browser" {
			return false, errForwardStore
		}
	}
	return false, nil
}

func forwardHistory(records []translationRecord) (bool, error) {
	ids := forwardIDs{}
	for _, r := range records {
		if !ids.add(r.ID) || r.CreatedAt.IsZero() || strings.TrimSpace(r.Text) == "" || strings.TrimSpace(r.Translation) == "" || !learningLanguage(r.SourceLanguage) || !learningLanguage(r.TargetLanguage) || r.SourceLanguage == "ru" && r.TargetLanguage == "ru" {
			return false, errForwardStore
		}
		requests := forwardIDs{}
		for _, f := range r.Followups {
			if !validSelection(f.Selection, f.CurrentSource, f.CurrentTranslation) || (f.CurrentSource == nil) != (f.CurrentTranslation == nil) || !requests.add(f.RequestID) || f.CreatedAt.IsZero() || strings.TrimSpace(f.Question) == "" || strings.TrimSpace(f.Answer) == "" {
				return false, errForwardStore
			}
		}
	}
	return false, nil
}

func forwardProfiles(d translationProfiles) (bool, error) {
	ids := forwardIDs{}
	revisions := map[int64]bool{}
	if d.Revision != int64(len(d.Receipts)) || len(d.Receipts) > 100000 {
		return false, errForwardStore
	}
	for key, digest := range d.Receipts {
		if !profileIdentifier.MatchString(key) || !forwardHash.MatchString(digest) {
			return false, errForwardStore
		}
	}
	for _, p := range d.Items {
		if !ids.add(p.ID) || !profileIdentifier.MatchString(p.ID) || p.ID == "friendly" || p.ID == "formal" || p.ID == "normal" || p.Revision < 1 || p.Revision > d.Revision || revisions[p.Revision] {
			return false, errForwardStore
		}
		revisions[p.Revision] = true
		if p.Deleted {
			if p.Title != "" || p.Instruction != "" {
				return false, errForwardStore
			}
		} else if strings.TrimSpace(p.Title) == "" || runeCount(p.Title) > 60 || strings.TrimSpace(p.Instruction) == "" || runeCount(p.Instruction) > 1000 {
			return false, errForwardStore
		}
	}
	if d.Revision > 0 && !revisions[d.Revision] {
		return false, errForwardStore
	}
	return false, nil
}

func forwardLearning(d learningData) (bool, error) {
	if d.PassageGroupVersion < 0 || d.PassageGroupVersion > 1 {
		return false, errForwardStore
	}
	for id, at := range d.StudiedEpisodes {
		if id == "" || at.IsZero() {
			return false, errForwardStore
		}
	}
	for k, p := range d.Profiles {
		if !learningLanguage(k) || p.Language != k || !learningLevel(p.CEFR) || p.Progress.Saved < 0 || p.Progress.Learning < 0 || p.Progress.Known < 0 || p.Progress.Favorites < 0 {
			return false, errForwardStore
		}
		for _, a := range p.SelfAssessments {
			if !learningLevel(a.CEFR) || a.AssessedAt.IsZero() {
				return false, errForwardStore
			}
		}
	}
	ids := forwardIDs{}
	for _, v := range d.Vocabulary {
		if !ids.add(v.ID) || v.JobID == "" || !learningLanguage(v.Language) || v.SegmentID < 0 || v.Quote == "" || v.Term == "" || v.Kind != "word" && v.Kind != "idiom" || !learningStatus(v.Status) || v.Start < 0 || v.End <= v.Start || v.CreatedAt.IsZero() || v.UpdatedAt.IsZero() || len(v.History) == 0 || v.History[len(v.History)-1].Status != v.Status {
			return false, errForwardStore
		}
		if (v.FromUTF16 == nil) != (v.ToUTF16 == nil) || v.FromUTF16 != nil && (*v.FromUTF16 < 0 || *v.ToUTF16 <= *v.FromUTF16) {
			return false, errForwardStore
		}
		for _, a := range v.History {
			if !learningStatus(a.Status) || a.At.IsZero() {
				return false, errForwardStore
			}
		}
	}
	type mark struct {
		job string
		pos int
	}
	marks := map[mark]bool{}
	for _, p := range d.Passages {
		key := mark{p.JobID, p.SegmentID}
		if p.JobID == "" || p.SegmentID < 0 || p.Quote == "" || marks[key] {
			return false, errForwardStore
		}
		marks[key] = true
	}
	groups := forwardIDs{}
	for _, g := range d.PassageGroups {
		if d.PassageGroupVersion != 1 || !groups.add(g.ID) || g.JobID == "" || len(g.SegmentIDs) == 0 || g.Start < 0 || g.End <= g.Start {
			return false, errForwardStore
		}
		for i, n := range g.SegmentIDs {
			if n < 0 || i > 0 && n != g.SegmentIDs[i-1]+1 || !marks[mark{g.JobID, n}] {
				return false, errForwardStore
			}
		}
	}
	return false, nil
}

// Pending foreground requests survive a crash as evidence. Never treat a
// canceled send or missing provider completion as proof of non-dispatch.
func forwardAssessment(state, code string, sent, result bool) (bool, error) {
	switch state {
	case "pending", "failed", "canceled":
		if result {
			return false, errForwardStore
		}
		return state == "pending" || sent || code == "completion_unknown", nil
	case "completed":
		if !result || code != "" {
			return false, errForwardStore
		}
		return false, nil
	}
	return false, errForwardStore
}

func forwardCoach(d coachData) (bool, error) {
	uncertain := false
	turns, receipts, attempts, spoken, days := forwardIDs{}, forwardIDs{}, forwardIDs{}, forwardIDs{}, forwardIDs{}
	for _, r := range d.Receipts {
		if !receipts.add(r.ID) || !forwardHash.MatchString(r.Digest) {
			return false, errForwardStore
		}
	}
	for _, v := range d.Turns {
		if !turns.add(v.ID) || v.At.IsZero() || (v.State == "completed") != (v.Result != nil) {
			return false, errForwardStore
		}
		switch v.State {
		case "completed":
		case "pending", "failed", "canceled":
			uncertain = true
		default:
			return false, errForwardStore
		}
		if v.Attempt != nil {
			v.PriorAttempts = append(v.PriorAttempts, *v.Attempt)
		}
		for _, a := range v.PriorAttempts {
			if !attempts.add(a.ID) || a.At.IsZero() {
				return false, errForwardStore
			}
			if a.AssessmentState == "" {
				if a.Sent || a.Assessment != nil || a.AssessmentError != "" {
					return false, errForwardStore
				}
				continue
			}
			u, e := forwardAssessment(a.AssessmentState, a.AssessmentError, a.Sent, a.Assessment != nil)
			if e != nil {
				return false, e
			}
			uncertain = uncertain || u
		}
	}
	// Daily claims are consumed date tombstones, never a worker lease.
	for _, c := range d.DailyClaims {
		if !days.add(c.Day) || !forwardDate(time.DateOnly, c.Day) || !turns[c.TurnID] {
			return false, errForwardStore
		}
	}
	for _, v := range d.Spoken {
		if !spoken.add(v.ID) || v.Revision < 0 || v.Bytes < 0 || v.Seconds < 0 || v.ExpiresAt.IsZero() || v.Digest != "" && !forwardHash.MatchString(v.Digest) {
			return false, errForwardStore
		}
		switch v.State {
		case "prepared", "dispatched", "unknown":
			uncertain = true
		case "expired", "canceled":
			uncertain = uncertain || v.Digest != ""
		case "ready", "released_never_sent", "completed", "source_changed":
		default:
			return false, errForwardStore
		}
		if v.State != "canceled" && v.State != "expired" && (v.ID != v.TurnID || !turns[v.TurnID] || !turns[v.OriginalTurnID]) {
			return false, errForwardStore
		}
	}
	return uncertain, nil
}

// A checkpoint has no source transcript. Validate the same result schema as
// learningDecodeResult, excluding only the times added by that decoder.
func forwardCheckpoint(c learningCheckpoint) (bool, error) {
	schema := learningSchema()
	for _, r := range c.Steps {
		raw, e := json.Marshal(r)
		if e != nil {
			return false, errForwardStore
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		value, e := learningJSONValue(decoder)
		if e != nil || !forwardCitationTimes(value) || !learningValidateSchema(value, schema) {
			return false, errForwardStore
		}
	}
	return false, nil
}

func forwardCitationTimes(value any) bool {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if !forwardCitationTimes(item) {
				return false
			}
		}
	case map[string]any:
		if id, ok := v["segment_id"].(json.Number); ok {
			n, e := id.Int64()
			start, _ := v["start"].(json.Number).Float64()
			end, _ := v["end"].(json.Number).Float64()
			if e != nil || n < 0 || start < 0 || end <= start {
				return false
			}
			delete(v, "start")
			delete(v, "end")
		}
		for _, item := range v {
			if !forwardCitationTimes(item) {
				return false
			}
		}
	}
	return true
}
