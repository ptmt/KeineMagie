package main

import "net/http"

// Reference writers already use auth -> history/dictation. Podcast mutations
// use podcast -> learning -> auth. Match both orders, and hold the final exact
// source check through the Coach commit, never through a provider call.
func (cfg *serverConfig) coachWriteSource(r *http.Request, owner, id string, sources []coachSource, fn func(*coachData) error) error {
	if id == "" {
		return cfg.coachWrite(r, owner, fn)
	}
	var source *coachSource
	for i := range sources {
		if sources[i].ID == id {
			source = &sources[i]
			break
		}
	}
	if source == nil {
		return errCoachConflict
	}
	commit := func(d *coachData) error {
		if err := validateCoachEvidence(d, *source); err != nil {
			return err
		}
		return fn(d)
	}
	if family := coachFamily(id); family == "translation" || family == "dictation" {
		return cfg.auth.store.lock.locked(func() error {
			d, e := cfg.auth.store.read()
			if e != nil {
				return e
			}
			session := d.Sessions[sessionHash(bearerSession(r))]
			if session.UserID != owner || !cfg.auth.now().Before(session.Expires) {
				return errCoachUnauthorized
			}
			return cfg.coachOriginalFence(owner, id, source, func(coachSource) error { return cfg.coachStore(owner).transaction(true, commit) })
		})
	}
	return cfg.coachOriginalFence(owner, id, source, func(coachSource) error { return cfg.coachWrite(r, owner, commit) })
}
