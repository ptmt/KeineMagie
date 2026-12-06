package main

import "sort"

const coachSelectionPolicy = "balanced-source-v1"

// Least-recently reserved family gives equal turns regardless of family size.
// Attempts, including unknown/failed/canceled ones, consume a rotation slot.
// Reset clears learning evidence, not reservations or fairness history.
func coachSelectSource(d *coachData, sources []coachSource, language string) coachSource {
	families := map[string][]coachSource{}
	for _, s := range sources {
		if language == "" || s.Language == language {
			family := coachFamily(s.ID)
			if family != "" {
				families[family] = append(families[family], s)
			}
		}
	}
	familyLast := map[string]int{}
	sourceLast := map[string]int{}
	chunkLast := map[string]int{}
	clock := 0
	for _, t := range d.Turns {
		if t.SelectionPolicy == "context-v1" {
			continue
		}
		id := ""
		if t.Selected != nil {
			id = t.Selected.ID
		} else if t.Result != nil {
			id = t.Result.SourceID
		}
		if coachFamily(id) == "" {
			continue
		}
		clock++
		familyLast[coachFamily(id)] = clock
		sourceLast[coachOrigin(id)] = clock
		chunkLast[id] = clock
	}
	family := ""
	for _, f := range []string{"podcast", "translation", "dictation", "vocabulary"} {
		if len(families[f]) > 0 && (family == "" || familyLast[f] < familyLast[family]) {
			family = f
		}
	}
	candidates := families[family]
	if len(candidates) == 0 {
		return coachSource{}
	}
	// Candidate origins (not chunk count) define overdue and cooldown windows.
	origins := map[string]bool{}
	for _, s := range candidates {
		origins[coachOrigin(s.ID)] = true
	}
	versions := map[string]bool{}
	for _, s := range candidates {
		versions[s.ID+":"+s.Version] = true
	}
	recentText := map[string]bool{}
	for i, n := len(d.Turns)-1, 0; i >= 0 && n < 2; i-- {
		if s := d.Turns[i].Selected; s != nil {
			recentText[s.Text] = true
			n++
		}
	}
	weak := map[string][]string{}
	for _, t := range d.Turns {
		a := t.Attempt
		if t.Selected == nil || !versions[t.Selected.ID+":"+t.Selected.Version] || t.State != "completed" || t.Result == nil || a == nil || a.AssessmentState != "completed" || a.Assessment == nil || a.Assisted || t.Assisted || a.Excluded || a.ReviewedAt != nil || len(t.PriorAttempts) > 0 || (d.ResetAt != nil && !a.At.After(*d.ResetAt)) {
			continue
		}
		id := t.Result.SourceID
		if a.Assessment.Verdict == "incorrect" || a.Assessment.Verdict == "partially_correct" {
			weak[id] = []string{t.Result.Target}
		} else if a.Assessment.Verdict == "correct" {
			delete(weak, id)
		}
	}
	rank := func(s coachSource) int {
		last := sourceLast[coachOrigin(s.ID)]
		chunk := chunkLast[s.ID]
		overdue := max(8, 2*len(origins))
		if last == 0 {
			return 5
		}
		if clock-last >= overdue || chunk == 0 || clock-chunk >= overdue {
			return 4
		}
		if len(origins) > 1 && recentText[s.Text] {
			return 0
		}
		if len(origins) > 1 && clock-last < 2 {
			return 0
		}
		if len(weak[s.ID]) > 0 {
			return 2
		}
		return 1
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if rank(a) != rank(b) {
			return rank(a) > rank(b)
		}
		if sourceLast[coachOrigin(a.ID)] != sourceLast[coachOrigin(b.ID)] {
			return sourceLast[coachOrigin(a.ID)] < sourceLast[coachOrigin(b.ID)]
		}
		// Rotate long-record chunks using exact chunk reservation history.
		if chunkLast[a.ID] != chunkLast[b.ID] {
			return chunkLast[a.ID] < chunkLast[b.ID]
		}

		return a.ID < b.ID
	})
	selected := candidates[0]
	selected.PreferredTargets = weak[selected.ID]
	return selected
}
