package main

import (
	"net/http"
	"strings"
)

// Exact source retrieval is owner scoped and requires prior durable disclosure
// (or a submitted attempt). GET never changes assistance or starts inference.
func (cfg *serverConfig) coachExactSource(w http.ResponseWriter, r *http.Request, owner, id string) {
	var turn coachTurn
	e := cfg.coachStore(owner).transaction(false, func(d *coachData) error {
		v := coachFind(d, id)
		if v == nil || v.Result == nil || (v.SourceReveals == 0 && v.Attempt == nil) {
			return errCoachConflict
		}
		turn = *v
		return nil
	})
	if e != nil {
		coachError(w, e)
		return
	}
	s, e := cfg.coachDisclosureSource(owner, turn)
	if e != nil {
		coachError(w, errCoachConflict)
		return
	}
	s.Family = coachFamily(s.ID)
	s.Focus = nil
	writeJSON(w, 200, s)
}
func (cfg *serverConfig) coachRevealSource(w http.ResponseWriter, r *http.Request, owner string, in coachInput) {
	var turn coachTurn
	e := cfg.coachStore(owner).transaction(false, func(d *coachData) error {
		v := coachFind(d, in.TurnID)
		if v == nil {
			return errCoachConflict
		}
		turn = *v
		return nil
	})
	if e != nil {
		coachError(w, e)
		return
	}
	source, e := cfg.coachDisclosureSource(owner, turn)
	if e != nil {
		coachError(w, errCoachConflict)
		return
	}
	e = cfg.coachWriteSource(r, owner, source.ID, []coachSource{source}, func(d *coachData) error { return coachChatMutation(d, in, cfg.auth.now().UTC()) })
	if e != nil {
		coachError(w, e)
		return
	}
	cfg.coachRead(w, owner)
}

func (cfg *serverConfig) coachDisclosureSource(owner string, turn coachTurn) (coachSource, error) {
	var source coachSource
	if turn.Result == nil {
		return source, errCoachConflict
	}
	err := cfg.coachSourceFence(owner, turn.Result.SourceID, turn.Selected, func(s coachSource) error {
		if s.Language != turn.Language || turn.Result.Quote == "" || !strings.Contains(s.Text, turn.Result.Quote) {
			return errCoachConflict
		}
		source = s
		return nil
	})
	return source, err
}
