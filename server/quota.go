package main

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"syscall"
	"time"
)

type dailyTranslationQuota struct {
	Day             string `json:"day"`
	Attempts        int    `json:"attempts"`
	Month           string `json:"month,omitempty"`
	MonthAttempts   int    `json:"month_attempts,omitempty"`
	IncompleteMonth bool   `json:"incomplete_month,omitempty"`
}

// Ordinary translations retain their existing charge-on-admission semantics.
func (p *providerService) beginTranslation(user string, now time.Time) (func(), error) {
	consume, release, err := p.reserveTranslationPlan(user, now, 1)
	if err != nil {
		return nil, err
	}
	if err = consume(now); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// The cross-process account flock reserves capacity for the entire remaining
// plan without billing unsent work. Hold it until completion/cancellation. A
// process crash releases the reservation automatically; only durably consumed
// attempts survive. No compensating refunds or stale persisted holds are needed.
func (p *providerService) reserveTranslationPlan(user string, now time.Time, attempts int) (func(time.Time) error, func(), error) {
	consume, _, release, err := p.reserveTranslationPlanWithRepair(user, now, attempts)
	return consume, release, err
}

// Coach may admit one additional physical attempt after consuming its original
// plan. Reuse the held active fence, but check and durably charge fresh capacity
// only when repair is authorized; a daily limit of one still admits the first.
func (p *providerService) reserveTranslationPlanWithRepair(user string, now time.Time, attempts int) (func(time.Time) error, func(time.Time) error, func(), error) {
	return p.reservePlan(user, now, attempts, false)
}

func (p *providerService) reservePlan(user string, now time.Time, attempts int, podcastRetries bool) (func(time.Time) error, func(time.Time) error, func(), error) {
	monthly := 0
	if raw := os.Getenv("TRANSLATION_MONTHLY_ATTEMPTS"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 310000 {
			return nil, nil, nil, errors.New("monthly quota unavailable")
		}
		monthly = n
	}
	if attempts < 1 || attempts > podcastMaxSegments {
		return nil, nil, nil, errors.New("invalid translation reservation")
	}
	limit, err := strconv.Atoi(getenv("TRANSLATION_DAILY_ATTEMPTS", "100"))
	if err != nil || limit < 1 || limit > 10000 {
		return nil, nil, nil, errors.New("quota unavailable")
	}
	// Standalone upgrades preserve the original container environment, including
	// the retired 100/day default. Keep custom caps and other installations intact.
	if os.Getenv("KEINEMAGIE_STANDALONE") == "1" && limit == 100 {
		limit = math.MaxInt
	}
	dir := filepath.Join(p.dir, "quotas")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, nil, nil, err
	}
	path := filepath.Join(dir, sessionHash(user)+".json")
	active, err := os.OpenFile(path+".active", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, nil, nil, err
	}
	release := func() { _ = syscall.Flock(int(active.Fd()), syscall.LOCK_UN); _ = active.Close() }
	if err = syscall.Flock(int(active.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		active.Close()
		return nil, nil, nil, errors.New("translation already active")
	}
	lock := &historyStore{path: path}
	remaining := attempts
	repaired := false
	update := func(at time.Time, charge, repair bool) error {
		return lock.locked(func() error {
			var q dailyTranslationQuota
			b, e := os.ReadFile(path)
			if e != nil && !errors.Is(e, os.ErrNotExist) {
				return e
			}
			original := append([]byte(nil), b...)
			if e == nil {
				if e = coachValidStoredJSON(b); e != nil {
					return e
				}
				if e = json.Unmarshal(b, &q); e != nil {
					return e
				}
			}
			day := at.UTC().Format("2006-01-02")
			if q.Attempts < 0 || q.MonthAttempts < 0 || q.Day > day || q.Month > day[:7] {
				return errors.New("quota unavailable")
			}
			if q.Month == "" && q.MonthAttempts != 0 {
				return errors.New("quota unavailable")
			}
			if q.Month == "" && len(q.Day) == 10 && q.Day[:7] == day[:7] {
				q.Month = day[:7]
				q.MonthAttempts = q.Attempts
				// The legacy daily writer discarded earlier days. A day-one
				// record is the only complete same-month starting point.
				q.IncompleteMonth = q.Day[8:] != "01"
			}
			if q.Month != day[:7] {
				q.Month = day[:7]
				q.MonthAttempts = 0
				q.IncompleteMonth = false
			}
			if monthly > 0 && q.IncompleteMonth {
				return errors.New("monthly quota history incomplete")
			}
			if q.Day != day {
				q.Day = day
				q.Attempts = 0
			}
			if q.MonthAttempts < q.Attempts {
				return errors.New("quota unavailable")
			}
			needed := remaining
			if repair && podcastRetries {
				needed++ // Charge the retry without spending the slots reserved for later batches.
			} else if repair {
				if remaining != 0 || repaired {
					return errors.New("repair reservation exhausted")
				}
				needed = 1
			}
			if q.Attempts < 0 || needed < 1 || needed > limit-q.Attempts {
				return errors.New("daily quota exceeded")
			}
			if needed > math.MaxInt-q.MonthAttempts {
				return errors.New("quota unavailable")
			}
			if monthly > 0 && needed > monthly-q.MonthAttempts {
				return errors.New("monthly quota exceeded")
			}
			if !charge {
				return nil
			}
			q.Attempts++
			q.MonthAttempts++
			b, e = json.Marshal(q)
			if e != nil {
				return e
			}
			if len(original) != 0 {
				b, e = coachPreserveFields(original, b, reflect.TypeOf(q))
				if e != nil {
					return e
				}
			}
			f, e := os.CreateTemp(dir, ".quota-*")
			if e != nil {
				return e
			}
			defer os.Remove(f.Name())
			defer f.Close()
			if _, e = f.Write(b); e != nil {
				return e
			}
			if e = f.Sync(); e != nil {
				return e
			}
			if e = f.Close(); e != nil {
				return e
			}
			if e = os.Rename(f.Name(), path); e != nil {
				return e
			}
			directory, e := os.Open(dir)
			if e != nil {
				return e
			}
			defer directory.Close()
			if e = directory.Sync(); e != nil {
				return e
			}
			remaining = needed - 1
			if repair {
				repaired = true
			}
			return nil
		})
	}
	if err = update(now, false, false); err != nil {
		release()
		return nil, nil, nil, err
	}
	return func(at time.Time) error { return update(at, true, false) }, func(at time.Time) error { return update(at, true, true) }, release, nil
}
