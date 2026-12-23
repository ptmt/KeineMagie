package main

import (
	"encoding/json"
	"time"
)

// Metadata only: no rejected provider prose, transcript, credentials or PII logs.
// OutputDigest hashes JSON-encoded text, using the existing digest convention.
type podcastSummaryResponse struct {
	Step         int                    `json:"step"`
	Stage        string                 `json:"stage"`
	Model        string                 `json:"model"`
	ReceivedAt   time.Time              `json:"received_at"`
	OutputDigest string                 `json:"output_digest"`
	OutputBytes  int                    `json:"output_bytes"`
	Reason       string                 `json:"reason"`
	Citation     *learningCitationError `json:"citation,omitempty"`
}

// One explicitly authorized bounded replacement plan. This is not a refund or
// proof of provider billing. The rejected attempt (including Attempted) remains
// immutable private history; only the new work owns a new dispatch marker.
type podcastSummaryRecovery struct {
	Continuation    *continuationConsent   `json:"continuation,omitempty"`
	Final           *finalReductionConsent `json:"final_reduction,omitempty"`
	Token           string                 `json:"token"`
	AcceptedAt      time.Time              `json:"accepted_at"`
	TranscriptHash  string                 `json:"transcript_hash"`
	MaxSteps        int                    `json:"max_steps"`
	PreviousSummary podcastSummary         `json:"previous_summary"`
	PreviousWork    *podcastSummaryWork    `json:"previous_work"`
}

// The legacy invalid-output code is written only after a completed transport
// response. Unknown/missing outcomes and any historical twin stay fail-closed.
func podcastSummaryRecoveryToken(d podcastData, j podcastJob) string {
	if j.State != "completed" || j.Summary == nil || j.Summary.State != "attention" || j.Summary.ErrorCode != "summary_invalid_output" || j.SummaryWork == nil || !j.SummaryWork.Attempted || j.Summary.TranscriptHash != podcastTranscriptHash(j) || !podcastSummaryCheckpointReady(j) {
		return ""
	}
	// Each consent creates one new bounded attempt, never a lifetime reset.
	// Keep the full immutable chain; any missing/unknown historical outcome
	// remains a permanent fence, even if the latest work says invalid output.
	for work := j.SummaryWork; work.Recovery != nil; work = work.Recovery.PreviousWork {
		receipt := work.Recovery
		if receipt.Token == "" || receipt.AcceptedAt.IsZero() || receipt.MaxSteps != 12 || receipt.TranscriptHash != j.Summary.TranscriptHash || receipt.PreviousWork == nil || !receipt.PreviousWork.Attempted || receipt.PreviousSummary.State != "attention" || receipt.PreviousSummary.ErrorCode != "summary_invalid_output" || receipt.PreviousSummary.TranscriptHash != j.Summary.TranscriptHash {
			return ""
		}
		prior := j
		prior.SummaryWork = receipt.PreviousWork
		if !summaryWorkContextValid(prior) {
			return ""
		}
	}
	for _, other := range d.Jobs {
		if other.ID != j.ID && podcastSameEpisode(storedPodcast(other), j) && ((other.SummaryWork != nil && other.SummaryWork.Attempted) || (other.Summary != nil && (other.Summary.ErrorCode == "summary_outcome_unknown" || other.Summary.ErrorCode == "summary_invalid_output")) || other.State == "completed" || podcastActive(other.State)) {
			return ""
		}
	}
	plan, _, err := learningPlanBounded(j, 512)
	if err != nil || len(plan) > 12 || len(j.SummaryWork.Steps) >= len(plan) || !podcastSummaryStepsValid(j, plan) {
		return ""
	}
	return learningDigest([]any{"summary-recovery-v2", summaryEvidenceContext(j), j.Owner, j.ID, j.Summary, j.SummaryWork})
}

// Revalidate saved summary steps against THIS plan and digest, not a learning
// checkpoint from another profile/context. Provider schema omits server times.
func podcastSummaryStepsValid(j podcastJob, plan []learningStep) bool {
	if !summaryWorkContextValid(j) {
		return false
	}
	for i, result := range j.SummaryWork.Steps {
		if i >= len(plan) {
			return false
		}
		allowed := map[int]bool{}
		children := []learningResult{}
		for _, id := range plan[i].IDs {
			allowed[id] = true
		}
		for _, child := range plan[i].Children {
			if child >= i {
				return false
			}
			children = append(children, j.SummaryWork.Steps[child])
			learningResultIDs(j.SummaryWork.Steps[child], allowed)
		}
		b, e := json.Marshal(result)
		if summaryEvidenceContract(j.SummaryWork.Contract) {
			evidence, err := summaryEvidenceForStep(j, plan[i], children)
			if err != nil || !summaryEvidenceCheckpointValid(j, result, evidence) {
				return false
			}
		}
		if e != nil {
			return false
		}
		var value any
		if json.Unmarshal(b, &value) != nil {
			return false
		}
		var stripTimes func(any)
		stripTimes = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				if _, ok := x["segment_id"]; ok {
					delete(x, "start")
					delete(x, "end")
					delete(x, "evidence_id")
				}
				for _, child := range x {
					stripTimes(child)
				}
			case []any:
				for _, child := range x {
					stripTimes(child)
				}
			}
		}
		stripTimes(value)
		b, e = json.Marshal(value)
		if e != nil {
			return false
		}
		decoded, e := learningDecodeResult(string(b), j, allowed, learningProfile{CEFR: "unknown"}, nil)
		if summaryEvidenceContract(j.SummaryWork.Contract) {
			// The legacy decoder checks the unchanged public result schema and
			// exact quotations; restore only previously verified evidence IDs.
			for n := range decoded.Narrative {
				for k := range decoded.Narrative[n].Citations {
					decoded.Narrative[n].Citations[k].EvidenceID = result.Narrative[n].Citations[k].EvidenceID
				}
			}
			for n := range decoded.Topics {
				for k := range decoded.Topics[n].KeyPoints {
					for c := range decoded.Topics[n].KeyPoints[k].Citations {
						decoded.Topics[n].KeyPoints[k].Citations[c].EvidenceID = result.Topics[n].KeyPoints[k].Citations[c].EvidenceID
					}
				}
			}
		}
		if e != nil || learningDigest(decoded) != learningDigest(result) || len(children) > 0 && !summaryChildCitations(decoded, children) {
			return false
		}
	}
	return true
}
