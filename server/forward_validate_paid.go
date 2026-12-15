package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Mirror spokenBudgetRead without opening the configured volume. A receipt
// may be retained on an intent even when its charge could not be settled.
func forwardSpokenBudget(d spokenBudgetLedger) (bool, error) {
	if d.Version != 1 || len(d.Attempts) > spokenLedgerMax {
		return false, errForwardStore
	}
	seen := forwardIDs{}
	uncertain := false
	for _, a := range d.Attempts {
		if !forwardHash.MatchString(a.Owner) || strings.TrimSpace(a.Request) == "" || len(a.Request) > 128 || !seen.add(a.Owner+"/"+a.Request) || a.Model != "gpt-transcribe" || a.Rate != spokenRateRevision || !forwardDate("2006-01", a.Month) || a.Hold != 4500 || a.Charged < 0 || a.Charged > a.Hold {
			return false, errForwardStore
		}
		if a.UsageBytes < 0 || a.UsageBytes > 32768 || len(a.UsageReceipt) > 1024 {
			return false, errForwardStore
		}
		if a.UsageSHA256 == "" {
			if a.UsageBytes != 0 || a.UsageReceipt != "" {
				return false, errForwardStore
			}
		} else if !forwardHash.MatchString(a.UsageSHA256) || a.UsageBytes == 0 || a.UsageReceipt != "" && (len(a.UsageReceipt) != a.UsageBytes || sessionHash(a.UsageReceipt) != a.UsageSHA256) {
			return false, errForwardStore
		}
		switch a.State {
		case "intent":
			if a.Charged != a.Hold || a.UsageSeconds != "" {
				return false, errForwardStore
			}
			uncertain = true
		case "settled":
			raw := json.RawMessage(a.UsageReceipt)
			cost, ok := spokenUsageCharge(raw)
			var receipt struct {
				Seconds json.Number `json:"seconds"`
			}
			if !ok || cost != a.Charged || json.Unmarshal(raw, &receipt) != nil || string(receipt.Seconds) != a.UsageSeconds {
				return false, errForwardStore
			}
		default:
			return false, errForwardStore
		}
	}
	return uncertain, nil
}

func forwardMonthly(d dictationMonthlyLedger, month string) (bool, error) {
	if _, e := dictationMonthlyAccounted(&d, month); e != nil {
		return false, errForwardStore
	}
	uncertain := false
	keys := forwardIDs{}
	for _, v := range d.Entries {
		if v.OwnerHash != "" && !forwardHash.MatchString(v.OwnerHash) {
			return false, errForwardStore
		}
		if v.Usage == nil {
			if v.ActualMicroUSD != 0 {
				return false, errForwardStore
			}
		} else if cost, ok := dictationUsageMicroUSD(*v.Usage); !ok || cost != v.ActualMicroUSD {
			return false, errForwardStore
		}
		a := v.Attempt
		if a == nil {
			when, e := time.Parse("20060102T150405.000000000", v.ID)
			if e != nil || when.Format("2006-01") != month {
				return false, errForwardStore
			}
			uncertain = uncertain || v.Settlement == nil
			continue
		}
		id, e := hex.DecodeString(v.ID)
		if e != nil || len(id) != 16 || hex.EncodeToString(id) != v.ID || !forwardHash.MatchString(a.Key) || a.Day != "" && !strings.HasPrefix(a.Day, month+"-") {
			return false, errForwardStore
		}
		if a.State != "released" && !keys.add(a.Key) {
			return false, errForwardStore
		}
		uncertain = uncertain || a.State == "prepared" || a.State == "attempted"
	}
	return uncertain, nil
}

// Match only the canonical mono PCM emitted by dictationRealtime. The
// cutover also requires the exact owner/history ready set and pinned bytes.
func forwardDictationAudio(name string, raw []byte) error {
	index, err := strconv.Atoi(strings.TrimSuffix(name, ".wav"))
	n := len(raw) - 44
	if err != nil || index < 0 || index > 120 || strconv.Itoa(index)+".wav" != name || n <= 0 || n > 180*48000 || n%2 != 0 {
		return errForwardStore
	}
	u32 := func(i int) uint32 { return binary.LittleEndian.Uint32(raw[i:]) }
	u16 := func(i int) uint16 { return binary.LittleEndian.Uint16(raw[i:]) }
	if string(raw[:4]) != "RIFF" || u32(4) != uint32(36+n) || string(raw[8:16]) != "WAVEfmt " || u32(16) != 16 || u16(20) != 1 || u16(22) != 1 || u32(24) != 24000 || u32(28) != 48000 || u16(32) != 2 || u16(34) != 16 || string(raw[36:40]) != "data" || u32(40) != uint32(n) {
		return errForwardStore
	}
	return nil
}

func forwardDictations(d dictationData) (bool, error) {
	if d.Generations < 0 || d.Day == "" && d.Generations != 0 || d.Day != "" && !forwardDate(time.DateOnly, d.Day) || len(d.Items) > 30 {
		return false, errForwardStore
	}
	for id, b := range d.Deleted {
		if !dictationID.MatchString(id) || !b {
			return false, errForwardStore
		}
	}
	for id, digest := range d.Mutations {
		if !dictationID.MatchString(strings.TrimSuffix(id, "/pacing")) || !forwardHash.MatchString(digest) {
			return false, errForwardStore
		}
	}
	for k, b := range d.AssessmentCanceled {
		id, rev, _ := strings.Cut(k, ":")
		n, e := strconv.Atoi(rev)
		if !b || !dictationID.MatchString(id) || e != nil || n < 0 || strconv.Itoa(n) != rev {
			return false, errForwardStore
		}
	}
	ids := forwardIDs{}
	uncertain := false
	for _, v := range d.Items {
		_, e := time.Parse(time.RFC3339, v.Created)
		if e != nil || !ids.add(v.ID) || !dictationID.MatchString(v.ID) || d.Deleted[v.ID] || v.Language != "de" || strings.TrimSpace(v.Title) == "" || strings.TrimSpace(v.Text) == "" || v.Mode != "sentences" && v.Mode != "whole" || v.Revision < 0 || v.Replays < 0 || v.Step < 0 || len(v.Plan) == 0 || v.PlaybackPolicyVersion < 0 || v.PlaybackPolicyVersion > 2 {
			return false, errForwardStore
		}
		if v.Playback.Active != nil || v.Playback.Revision < 0 || v.PacingHistory != nil && v.PacingHistory.Playback.Active != nil {
			return false, errForwardStore
		}
		assets := map[int]bool{}
		for _, s := range v.Plan {
			if s.Asset < 0 || s.Kind == "" {
				return false, errForwardStore
			}
			assets[s.Asset] = true
		}
		for _, n := range v.Ready {
			if !assets[n] {
				return false, errForwardStore
			}
			delete(assets, n)
		}
		if a := v.Assessment; a != nil {
			_, e := time.Parse(time.RFC3339Nano, a.At)
			if e != nil || !v.Checked || a.Revision < 0 || a.ID != v.ID+":"+strconv.Itoa(a.Revision) || a.Source != v.Text || a.Answer != v.Draft {
				return false, errForwardStore
			}
			if a.State == "not_requested" {
				if a.Sent || a.Result != nil || a.Error != "" {
					return false, errForwardStore
				}
				continue
			}
			u, e := forwardAssessment(a.State, a.Error, a.Sent, a.Result != nil)
			if e != nil {
				return false, e
			}
			uncertain = uncertain || u
		}
	}
	return uncertain, nil
}
