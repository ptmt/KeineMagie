package main

import (
	"errors"
	"net/http"
	"time"
)

// Desired-state update of all server-derived members in ONE owner transaction.
// A persistence failure exposes no partially updated member set.
func (cfg *serverConfig) learningTranscriptUnitHTTP(w http.ResponseWriter, r *http.Request, owner, id, unitID string) {
	if r.Method != "PUT" {
		writeError(w, 405, "method not allowed")
		return
	}
	var in struct {
		Favorite *bool `json:"favorite"`
	}
	if !learningDecode(w, r, &in) {
		return
	}
	if in.Favorite == nil {
		writeError(w, 400, "favorite required")
		return
	}
	stale := errors.New("transcript unit changed")
	unauthorized := errors.New("session revoked")
	out, err := cfg.passageTransaction(owner, id, func(d *learningData, j podcastJob) error {
		session, e := cfg.auth.store.lookup(bearerSession(r), time.Now())
		if e != nil || session.UserID != owner || r.Context().Err() != nil {
			return unauthorized
		}
		if canonicalSourcePending(j) {
			return errCanonicalSourcePending
		}
		var members []int
		for _, u := range transcriptUnits(j) {
			if u.ID == unitID {
				members = u.SegmentIDs
				break
			}
		}
		if len(members) == 0 {
			return stale
		}
		selected := map[int]bool{}
		for _, i := range members {
			selected[i] = true
		}
		kept := make([]learningPassage, 0, len(d.Passages)+len(members))
		found := map[int]bool{}
		for _, m := range d.Passages {
			if m.JobID != id || !selected[m.SegmentID] {
				kept = append(kept, m)
				continue
			}
			if *in.Favorite && !found[m.SegmentID] && m.Quote == j.Segments[m.SegmentID].Text {
				kept = append(kept, m)
				found[m.SegmentID] = true
			}
		}
		if *in.Favorite {
			for _, i := range members {
				if !found[i] {
					kept = append(kept, learningPassage{JobID: id, SegmentID: i, Quote: j.Segments[i].Text})
				}
			}
		}
		if len(kept) > 10000 {
			return errors.New("passage limit")
		}
		d.Passages = kept
		return nil
	})
	switch {
	case errors.Is(err, errPodcastNotFound):
		writeError(w, 404, "podcast not found")
	case errors.Is(err, unauthorized):
		writeError(w, 401, "authentication failed")
	case errors.Is(err, errCanonicalSourcePending):
		writeError(w, 409, "source sentences are not ready")
	case errors.Is(err, stale):
		writeError(w, 409, "transcript unit changed; reload episode")
	case err != nil:
		writeError(w, 503, "could not save transcript unit")
	default:
		writeJSON(w, 200, map[string]any{"job_id": id, "unit_id": unitID, "favorite": *in.Favorite, "passage_groups": out})
	}
}
