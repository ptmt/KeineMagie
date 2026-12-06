package main

import (
	"net/http"
	"strings"
)

// This administrator-maintained list represents independently recorded explicit
// owner consent. A client capability is never consent and never changes this map.
func canonicalOwnerConsent(raw string) map[string]bool {
	owners := map[string]bool{}
	for _, owner := range strings.Split(raw, ",") {
		if owner = strings.TrimSpace(owner); owner != "" && owner != "*" {
			owners[owner] = true
		}
	}
	return owners
}

// Go has already removed HTTP framing OWS. Require exactly one parsed,
// case-exact token: no duplicates, comma lists, unknowns or internal spaces.
// Flag and independently recorded owner consent remain separate conditions.
func (cfg *serverConfig) canonicalAdmission(owner string, r *http.Request) bool {
	values := r.Header.Values("X-Transcript-Capability")
	return cfg.canonicalAdmissions && cfg.canonicalConsentedOwners[owner] && len(values) == 1 && values[0] == canonicalVersion
}
