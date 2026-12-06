package main

// Derived legacy units never overwrite source segments. IDs bind exact strings,
// timing and membership; canonical sources are always rendered as singletons.
type podcastTranscriptUnit struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	SegmentIDs []int  `json:"segment_ids"`
}

func transcriptUnits(j podcastJob) []podcastTranscriptUnit {
	out := []podcastTranscriptUnit{}
	if canonicalSourcePending(j) {
		for i := range j.Segments {
			out = append(out, podcastTranscriptUnit{Kind: "raw-recognition-v1", SegmentIDs: []int{i}})
		}
		return out
	}
	for i, s := range j.Segments {
		g := len(out) - 1
		join := j.SourceVersion == "" && g >= 0 && s.Translation != "" && j.Segments[i-1].Translation != "" && !canonicalSentenceEnd(j.Segments[i-1].Text) && s.Speaker == j.Segments[i-1].Speaker && s.SpeakerID == j.Segments[i-1].SpeakerID && s.Start >= j.Segments[i-1].End-0.25 && s.Start-j.Segments[i-1].End <= 1.5 && s.End-j.Segments[out[g].SegmentIDs[0]].Start <= 24 && len(out[g].SegmentIDs) < 6
		if join {
			size := utf16Length(s.Text) + utf16Length(s.Translation)
			for _, k := range out[g].SegmentIDs {
				size += utf16Length(j.Segments[k].Text) + utf16Length(j.Segments[k].Translation) + 2
			}
			join = size <= 680
		}
		if join {
			out[g].SegmentIDs = append(out[g].SegmentIDs, i)
		} else {
			out = append(out, podcastTranscriptUnit{Kind: "legacy-view-v1", SegmentIDs: []int{i}})
		}
	}
	for i := range out {
		u := &out[i]
		if j.SourceVersion != "" {
			u.Kind = canonicalVersion
			u.ID = j.Segments[u.SegmentIDs[0]].CanonicalID
		} else {
			u.ID = "lv1_" + learningDigest(struct {
				Job      string
				Indices  []int
				Segments []podcastSegment
			}{j.ID, u.SegmentIDs, unitSegments(j, *u)})
		}
	}
	return out
}
func unitSegments(j podcastJob, u podcastTranscriptUnit) []podcastSegment {
	s := []podcastSegment{}
	for _, i := range u.SegmentIDs {
		s = append(s, j.Segments[i])
	}
	return s
}
