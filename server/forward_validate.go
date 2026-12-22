package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"time"
)

var errForwardStore = errors.New("invalid or unresolved forward store")
var forwardHash = regexp.MustCompile("^[0-9a-f]{64}$")

func forwardDate(layout, s string) bool {
	t, e := time.Parse(layout, s)
	return e == nil && t.Format(layout) == s
}

type forwardIDs map[string]bool

func (ids forwardIDs) add(id string) bool {
	if strings.TrimSpace(id) == "" || ids[id] {
		return false
	}
	ids[id] = true
	return true
}

// Match exact volume-relative names. Never normalize a path into the allowlist.
// A pin may acknowledge retained evidence, never bypass a validation error.
func validateForward(path string, raw []byte) (uncertain bool, err error) {
	parts := strings.Split(path, "/")
	hash := forwardHash.MatchString
	file := func(s string) bool { return strings.HasSuffix(s, ".json") && hash(strings.TrimSuffix(s, ".json")) }
	switch {
	case path == "providers/host":
		if !regexp.MustCompile(`^urn:uuid:[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`).Match(raw) {
			return false, errForwardStore
		}
		return false, nil
	case len(parts) == 2 && parts[0] == "providers" && strings.HasSuffix(parts[1], ".enc"):
		// Private stdin frame: 32 raw key bytes, owner, NUL, ciphertext.
		if len(raw) < 33 || len(raw) > 1<<20 {
			return false, errForwardStore
		}
		user, sealed, ok := bytes.Cut(raw[32:], []byte{0})
		if !ok || len(user) == 0 || sessionHash(string(user))+".enc" != parts[1] {
			return false, errForwardStore
		}
		block, err := aes.NewCipher(raw[:32])
		if err != nil {
			return false, errForwardStore
		}
		g, err := cipher.NewGCM(block)
		if err != nil || len(sealed) < g.NonceSize() {
			return false, errForwardStore
		}
		clear, err := g.Open(nil, sealed[:g.NonceSize()], sealed[g.NonceSize():], user)
		if err != nil {
			return false, errForwardStore
		}
		return forwardRead(clear, func(c providerCredential) (bool, error) {
			if c.ClientID == "" || c.Subject == "" || c.AccessToken == "" || c.RefreshToken == "" || !strings.EqualFold(c.TokenType, "Bearer") || c.ExpiresIn <= 0 || c.Expires.IsZero() {
				return false, errForwardStore
			}
			return false, nil
		})
	case path == "auth.json":
		return forwardRead(raw, forwardAuth)
	case path == "history.json" || len(parts) == 2 && parts[0] == "users" && file(parts[1]):
		return forwardRead(raw, forwardHistory)
	case path == "podcasts/jobs.json" && len(raw) <= podcastStoreMaxBytes:
		return forwardRead(raw, forwardPodcasts)
	case path == "coach-transcription-budget.json" && len(raw) <= 32<<20:
		return forwardRead(raw, forwardSpokenBudget)
	case len(parts) == 4 && parts[0] == "dictations" && hash(parts[1]) && dictationID.MatchString(parts[2]):
		return false, forwardDictationAudio(parts[3], raw)
	case path == "dictations/paid-budget.json" && len(raw) <= 4096:
		return forwardRead(raw, func(d dictationPaidBudget) (bool, error) {
			if !forwardDate(time.DateOnly, d.Day) || d.Requests < 0 || d.Seconds < 0 || d.Characters < 0 {
				return false, errForwardStore
			}
			return false, nil
		})
	case len(parts) == 2 && file(parts[1]):
		switch parts[0] {
		case "coach":
			if len(raw) <= 8<<20 {
				return forwardRead(raw, forwardCoach)
			}
		case "learning":
			if len(raw) <= 32<<20 {
				return forwardRead(raw, forwardLearning)
			}
		case "translation-profiles":
			if len(raw) <= 32<<20 {
				return forwardRead(raw, forwardProfiles)
			}
		}
	case len(parts) == 3 && parts[0] == "providers" && parts[1] == "quotas" && file(parts[2]):
		return forwardRead(raw, func(q dailyTranslationQuota) (bool, error) {
			if !forwardDate(time.DateOnly, q.Day) || q.Attempts < 0 || (q.Attempts > 10000 && (q.Month != q.Day[:7] || q.MonthAttempts < q.Attempts)) {
				return false, errForwardStore
			}
			return false, nil
		})
	case len(parts) == 4 && parts[0] == "providers" && parts[1] == "translation-receipts" && hash(parts[2]) && file(parts[3]):
		return forwardRead(raw, func(r translationReceipt) (bool, error) {
			if !hash(r.Digest) {
				return false, errForwardStore
			}
			return !r.Completed, nil
		})
	case len(parts) == 3 && parts[0] == "learning" && len(raw) <= 32<<20 && hash(parts[1]) && file(parts[2]):
		return forwardRead(raw, forwardCheckpoint)
	case len(parts) == 3 && parts[0] == "dictations" && hash(parts[1]) && parts[2] == "history.json" && len(raw) <= 8<<20:
		return forwardRead(raw, forwardDictations)
	case len(parts) == 3 && parts[0] == "dictations" && parts[1] == "paid-months" && strings.HasSuffix(parts[2], ".json") && len(raw) <= dictationMonthlyMaxBytes:
		month := strings.TrimSuffix(parts[2], ".json")
		if forwardDate("2006-01", month) {
			return forwardRead(raw, func(d dictationMonthlyLedger) (bool, error) { return forwardMonthly(d, month) })
		}
	}
	return false, errForwardStore
}

// Go's decoder accepts case aliases, missing fields and null scalars. Walk
// the wire shape first, then use the real decoder for ranges, dates and
// custom unmarshalers. The caller also checks duplicate keys.
func forwardRead[T any](raw []byte, check func(T) (bool, error)) (bool, error) {
	var v T
	if !profileLosslessJSON(raw) {
		return false, errForwardStore
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	s := forwardSchema{d, make(map[reflect.Type]map[string]forwardField)}
	if !s.read(reflect.TypeFor[T](), 0, false) || json.Unmarshal(raw, &v) != nil {
		return false, errForwardStore
	}
	return check(v)
}

type forwardField struct {
	typ                reflect.Type
	optional, nullable bool
}
type forwardSchema struct {
	d     *json.Decoder
	cache map[reflect.Type]map[string]forwardField
}

func (s forwardSchema) fields(t reflect.Type) map[string]forwardField {
	if fields := s.cache[t]; fields != nil {
		return fields
	}
	fields := map[string]forwardField{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if f.Anonymous && name == "" {
			for k, v := range s.fields(f.Type) {
				fields[k] = v
			}
			continue
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		// These fields are emitted as null by the server, including nudge
		// results and the two optional revisions of a follow-up.
		nullable := t == reflect.TypeFor[translationFollowup]() && (name == "revised_text" || name == "revised_source_text") ||
			t == reflect.TypeFor[coachResult]() && (name == "answers" || name == "incorrect_answers") ||
			// A historical grant stopped before dispatch persists attempts:null.
			// validTranslationJournal confines this to the sealed failed plan.
			t == reflect.TypeFor[translationJournal]() && name == "attempts"
		fields[name] = forwardField{f.Type, opts == "omitempty", nullable}
	}
	s.cache[t] = fields
	return fields
}

func (s forwardSchema) read(t reflect.Type, depth int, nullable bool) bool {
	if depth > 128 {
		return false
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == reflect.TypeFor[json.RawMessage]() {
		var usage json.RawMessage
		if s.d.Decode(&usage) != nil {
			return false
		}
		_, ok := spokenUsageCharge(usage)
		return ok
	}
	tok, e := s.d.Token()
	if e != nil {
		return false
	}
	if tok == nil {
		return nullable
	}
	if t == reflect.TypeFor[time.Time]() {
		_, ok := tok.(string)
		return ok
	}
	switch t.Kind() {
	case reflect.Map, reflect.Struct:
		if tok != json.Delim('{') {
			return false
		}
		var fields map[string]forwardField
		if t.Kind() == reflect.Struct {
			fields = s.fields(t)
		}
		seen := map[string]bool{}
		for s.d.More() {
			key, e := s.d.Token()
			k, ok := key.(string)
			if e != nil || !ok || strings.TrimSpace(k) == "" || seen[k] {
				return false
			}
			seen[k] = true
			if fields != nil {
				f, found := fields[k]
				if !found || !s.read(f.typ, depth+1, f.nullable) {
					return false
				}
			} else if !s.read(t.Elem(), depth+1, false) {
				return false
			}
		}
		for k, f := range fields {
			if !f.optional && !seen[k] {
				return false
			}
		}
		end, e := s.d.Token()
		return e == nil && end == json.Delim('}')
	case reflect.Slice:
		if tok != json.Delim('[') {
			return false
		}
		for s.d.More() {
			if !s.read(t.Elem(), depth+1, false) {
				return false
			}
		}
		end, e := s.d.Token()
		return e == nil && end == json.Delim(']')
	case reflect.String:
		_, ok := tok.(string)
		return ok
	case reflect.Bool:
		_, ok := tok.(bool)
		return ok
	case reflect.Int, reflect.Int64, reflect.Uint64, reflect.Float64:
		_, ok := tok.(json.Number)
		return ok
	}
	return false
}
