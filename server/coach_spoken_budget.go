package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const spokenRateRevision = "openai-gpt-transcribe-2026-11-29-4500-microUSD-minute"
const spokenLedgerMax = 4096

var errSpokenBudget = errors.New("spoken_budget_exhausted")
var errSpokenLedger = errors.New("spoken_budget_unavailable")
var errSpokenDuplicate = errors.New("spoken_identity_attempted")

type spokenBudgetAttempt struct {
	Owner        string `json:"owner"`
	Request      string `json:"request"`
	Model        string `json:"model"`
	Month        string `json:"month"`
	Rate         string `json:"rate"`
	Hold         int64  `json:"hold"`
	Charged      int64  `json:"charged"`
	State        string `json:"state"`
	UsageSeconds string `json:"usage_seconds"`
	UsageReceipt string `json:"usage_receipt"`
	UsageSHA256  string `json:"usage_sha256"`
	UsageBytes   int    `json:"usage_bytes"`
}
type spokenBudgetLedger struct {
	Version  int                   `json:"version"`
	Attempts []spokenBudgetAttempt `json:"attempts"`
}

func (cfg *serverConfig) spokenBudgetPath() string {
	return filepath.Join(filepath.Dir(cfg.historyPath), "coach-transcription-budget.json")
}

// Validate exact JSON field spelling and uniqueness before Go's case-insensitive
// decoder sees the document. Arrays, nulls and trailing documents fail closed.
func spokenStrictJSON(b []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var walk func(reflect.Type) error
	walk = func(t reflect.Type) error {
		token, e := d.Token()
		if e != nil {
			return e
		}
		switch t.Kind() {
		case reflect.Struct:
			if token != json.Delim('{') {
				return errSpokenLedger
			}
			fields := map[string]reflect.Type{}
			seen := map[string]bool{}
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				fields[f.Tag.Get("json")] = f.Type
			}
			for d.More() {
				k, e := d.Token()
				if e != nil {
					return e
				}
				s, ok := k.(string)
				ft, exists := fields[s]
				if !ok || !exists || seen[s] {
					return errSpokenLedger
				}
				seen[s] = true
				if e = walk(ft); e != nil {
					return e
				}
			}
			if len(seen) != len(fields) {
				return errSpokenLedger
			}
			end, e := d.Token()
			if e != nil || end != json.Delim('}') {
				return errSpokenLedger
			}
		case reflect.Slice:
			if token != json.Delim('[') {
				return errSpokenLedger
			}
			for d.More() {
				if e := walk(t.Elem()); e != nil {
					return e
				}
			}
			end, e := d.Token()
			if e != nil || end != json.Delim(']') {
				return errSpokenLedger
			}
		default:
			if t == reflect.TypeOf(json.Number("")) || t.Kind() == reflect.Int || t.Kind() == reflect.Int64 {
				if _, ok := token.(json.Number); !ok {
					return errSpokenLedger
				}
			} else if t.Kind() == reflect.String {
				if _, ok := token.(string); !ok {
					return errSpokenLedger
				}
			}
			if token == nil {
				return errSpokenLedger
			}
			if _, ok := token.(json.Delim); ok {
				return errSpokenLedger
			}
		}
		return nil
	}
	if e := walk(reflect.TypeOf(target).Elem()); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return errSpokenLedger
	}
	return json.Unmarshal(b, target)
}
func (cfg *serverConfig) spokenBudgetRead() (spokenBudgetLedger, error) {
	d := spokenBudgetLedger{Version: 1, Attempts: []spokenBudgetAttempt{}}
	f, e := os.Open(cfg.spokenBudgetPath())
	if os.IsNotExist(e) {
		return d, nil
	}
	if e != nil {
		return d, errSpokenLedger
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 32<<20+1))
	if e != nil || len(b) > 32<<20 || spokenStrictJSON(b, &d) != nil || d.Version != 1 || len(d.Attempts) > spokenLedgerMax {
		return d, errSpokenLedger
	}
	seen := map[string]bool{}
	for _, a := range d.Attempts {
		key := a.Owner + "/" + a.Request
		month, e := time.Parse("2006-01", a.Month)
		if len(a.Owner) != 64 || a.Request == "" || len(a.Request) > 128 || a.Model != "gpt-transcribe" || a.Rate != spokenRateRevision || e != nil || month.Format("2006-01") != a.Month || a.Hold != 4500 || a.Charged < 0 || a.Charged > 4500 || seen[key] {
			return d, errSpokenLedger
		}
		if (a.State != "intent" && a.State != "settled") || (a.State == "intent" && a.Charged != a.Hold) {
			return d, errSpokenLedger
		}
		if a.UsageBytes < 0 || a.UsageBytes > 32768 || len(a.UsageReceipt) > 1024 {
			return d, errSpokenLedger
		}
		if a.UsageSHA256 == "" {
			if a.UsageBytes != 0 || a.UsageReceipt != "" || a.State == "settled" {
				return d, errSpokenLedger
			}
		} else {
			hash, err := hex.DecodeString(a.UsageSHA256)
			if err != nil || len(hash) != sha256.Size || a.UsageBytes == 0 {
				return d, errSpokenLedger
			}
			if a.UsageReceipt != "" {
				sum := sha256.Sum256([]byte(a.UsageReceipt))
				if len(a.UsageReceipt) != a.UsageBytes || hex.EncodeToString(sum[:]) != a.UsageSHA256 {
					return d, errSpokenLedger
				}
			}
		}
		if a.State == "settled" {
			var receipt struct {
				Seconds json.Number `json:"seconds"`
			}
			if len(a.UsageSeconds) > 32 || json.Unmarshal([]byte(a.UsageReceipt), &receipt) != nil || string(receipt.Seconds) != a.UsageSeconds {
				return d, errSpokenLedger
			}
			cost, validReceipt := spokenUsageCharge(json.RawMessage(a.UsageReceipt))
			if !validReceipt || cost != a.Charged {
				return d, errSpokenLedger
			}
			raw, err := json.Marshal(struct {
				Type    string          `json:"type"`
				Seconds json.RawMessage `json:"seconds"`
			}{"duration", json.RawMessage(a.UsageSeconds)})
			charge, valid := spokenUsageCharge(raw)
			if err != nil || !valid || charge != a.Charged {
				return d, errSpokenLedger
			}
		} else if a.UsageSeconds != "" {
			return d, errSpokenLedger
		}
		seen[key] = true
	}
	return d, nil
}
func (cfg *serverConfig) spokenBudgetIntent(owner, id string, seconds float64, cap int64, now time.Time) error {
	if id == "" || len(id) > 128 || seconds <= 0 || seconds > spokenMaxSeconds || math.IsNaN(seconds) || math.IsInf(seconds, 0) || cap <= 0 {
		return errSpokenBudget
	}
	return (&historyStore{path: cfg.spokenBudgetPath()}).locked(func() error {
		d, e := cfg.spokenBudgetRead()
		if e != nil {
			return e
		}
		month := now.UTC().Format("2006-01")
		used := int64(0)
		for _, a := range d.Attempts {
			if a.Owner == sessionHash(owner) && a.Request == id {
				return errSpokenDuplicate
			}
			if a.Month == month {
				if a.Charged > cap-used {
					return errSpokenBudget
				}
				used += a.Charged
			}
		}
		hold := int64(math.Ceil(seconds/60)) * 4500
		if len(d.Attempts) >= spokenLedgerMax || hold > cap-used {
			return errSpokenBudget
		}
		d.Attempts = append(d.Attempts, spokenBudgetAttempt{Owner: sessionHash(owner), Request: id, Model: "gpt-transcribe", Month: month, Rate: spokenRateRevision, Hold: hold, Charged: hold, State: "intent"})
		// At most 4,096 bounded records (< 32 MiB), including maximum escaped
		// raw receipts for every future terminal transition. No pruning: identities survive month changes and local expiry.
		return learningAtomicJSON(cfg.spokenBudgetPath(), d)
	})
}
func spokenUsageCharge(usage json.RawMessage) (int64, bool) {
	var u struct {
		Type    string      `json:"type"`
		Seconds json.Number `json:"seconds"`
	}
	if spokenStrictJSON(usage, &u) != nil || u.Type != "duration" {
		return 0, false
	}
	number := string(u.Seconds)
	if len(number) > 32 {
		return 0, false
	}
	if i := strings.IndexAny(number, "eE"); i >= 0 {
		exponent, e := strconv.Atoi(number[i+1:])
		if e != nil || exponent < -12 || exponent > 2 {
			return 0, false
		}
	}
	r, ok := new(big.Rat).SetString(number)
	if !ok || r.Sign() < 0 || r.Cmp(big.NewRat(60, 1)) > 0 {
		return 0, false
	}
	r.Mul(r, big.NewRat(75, 1))
	n := new(big.Int).Quo(r.Num(), r.Denom())
	if new(big.Int).Mod(r.Num(), r.Denom()).Sign() != 0 {
		n.Add(n, big.NewInt(1))
	}
	return n.Int64(), true
}
func (cfg *serverConfig) spokenBudgetSettle(owner, id string, usage json.RawMessage) error {
	if len(usage) == 0 {
		return nil
	}
	if len(usage) > 32768 {
		return errSpokenLedger
	}
	sum := sha256.Sum256(usage)
	digest := hex.EncodeToString(sum[:])
	raw := ""
	if len(usage) <= 1024 && utf8.Valid(usage) {
		raw = string(usage)
	}
	charge, valid := spokenUsageCharge(json.RawMessage(raw))
	var u struct {
		Seconds json.Number `json:"seconds"`
	}
	if valid && json.Unmarshal(usage, &u) != nil {
		return errSpokenLedger
	}
	return (&historyStore{path: cfg.spokenBudgetPath()}).locked(func() error {
		d, e := cfg.spokenBudgetRead()
		if e != nil {
			return e
		}
		for i := range d.Attempts {
			a := &d.Attempts[i]
			if a.Owner == sessionHash(owner) && a.Request == id {
				if a.UsageSHA256 != "" {
					if a.UsageSHA256 == digest && a.UsageBytes == len(usage) && a.UsageReceipt == raw {
						return nil
					}
					return errSpokenLedger
				}
				if a.State != "intent" {
					return errSpokenLedger
				}
				// Retain evidence even for unsupported schemas and after owner
				// revocation. Large/invalid-UTF8 evidence is hash-and-size only;
				// it can never reduce the hold. No transcript is retained here.
				a.UsageReceipt, a.UsageSHA256, a.UsageBytes = raw, digest, len(usage)
				if valid {
					a.State, a.Charged, a.UsageSeconds = "settled", charge, string(u.Seconds)
				}
				return learningAtomicJSON(cfg.spokenBudgetPath(), d)
			}
		}
		return errSpokenLedger
	})
}

func (cfg *serverConfig) spokenBudgetStatus() string {
	_, cap, ok := cfg.spokenTransport()
	if !ok {
		return "spoken_configuration_required"
	}
	e := (&historyStore{path: cfg.spokenBudgetPath()}).locked(func() error {
		d, e := cfg.spokenBudgetRead()
		if e != nil {
			return e
		}
		used := int64(0)
		month := time.Now().UTC().Format("2006-01")
		for _, a := range d.Attempts {
			if a.Month == month {
				used += a.Charged
			}
		}
		if len(d.Attempts) >= spokenLedgerMax || used > cap || cap-used < 4500 {
			return errSpokenBudget
		}
		return nil
	})
	if errors.Is(e, errSpokenBudget) {
		return "spoken_budget_exhausted"
	}
	if e != nil {
		return "spoken_budget_unavailable"
	}
	return ""
}
