package main

import "sort"

const coachSelectionPolicy = "balanced-source-v1"

// Read assessment evidence from the same transaction that reserves the turn.
func coachPracticeSelection(d *coachData, sources []coachSource, language string) coachSource {
	// The two sides of an unchunked pair share an ID, not a version.
	type sourceKey struct{ id, language string }
	base := map[sourceKey]coachSource{}
	for _, s := range sources {
		if s.Focus == nil || s.Focus.Field == "source" {
			base[sourceKey{s.ID, s.Language}] = s
		}
	}
	for i := range d.Turns {
		t := &d.Turns[i]
		if t.Result == nil {
			continue
		}
		if s, ok := base[sourceKey{t.Result.SourceID, t.Language}]; ok {
			if item, ok := coachMistake(d, t, s); ok {
				sources = append(sources, item)
			}
		}
	}
	// A fixed cloze would reproduce the same task verbatim. Keep it for
	// a later review, after the learner has seen another exercise.
	lastPrompt := ""
	for i := len(d.Turns) - 1; i >= 0; i-- {
		if x := d.Turns[i].Result; x != nil && x.Prompt != "" {
			lastPrompt = x.Prompt
			break
		}
	}
	eligible := make([]coachSource, 0, len(sources))
	for _, s := range sources {
		if s.Focus == nil || s.Focus.prompt() != lastPrompt {
			eligible = append(eligible, s)
		}
	}
	return coachSelectSource(d, eligible, language)
}

// Least-recently reserved family gives equal turns regardless of family size.
// Attempts, including unknown/failed/canceled ones, consume a rotation slot.
// Reset clears learning evidence, not reservations or fairness history.
func coachSelectSource(d *coachData, sources []coachSource, language string) coachSource {
	families := map[string][]coachSource{}
	lastKind := map[string]int{}
	lastFocus := map[coachFocus]int{}
	lastManual, lastAuto := 0, 0
	var previous coachSource
	for _, s := range sources {
		if language == "" || s.Language == language {
			family := coachFamily(s.ID)
			if s.Focus != nil {
				family = "vocabulary"
			}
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
		family := coachFamily(id)
		if t.Selected != nil {
			previous = *t.Selected
			if f := t.Selected.Focus; f != nil {
				family = "vocabulary"
				lastAuto = clock
				lastKind[f.Kind] = clock
				lastFocus[*f] = clock
			} else if family == "vocabulary" {
				lastManual = clock
			}
		} else {
			previous = coachSource{ID: id}
		}
		familyLast[family] = clock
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
	same := func(s coachSource) bool {
		return s.Text == previous.Text || coachOrigin(s.ID) == coachOrigin(previous.ID)
	}
	if family == "vocabulary" {
		var manual []coachSource
		groups := map[string][]coachSource{}
		for _, s := range candidates {
			if s.Focus == nil {
				manual = append(manual, s)
			} else {
				groups[s.Focus.Kind] = append(groups[s.Focus.Kind], s)
			}
		}
		if len(manual) > 0 && (len(groups) == 0 || lastManual <= lastAuto) {
			candidates = manual
		} else {
			kind := ""
			different := map[string]bool{}
			for k, items := range groups {
				for _, item := range items {
					if !same(item) {
						different[k] = true
						break
					}
				}
			}
			for _, k := range []string{"selection", "coach", "dictation", "translation"} {
				if len(groups[k]) == 0 {
					continue
				}
				// Prefer a different original on ties. A single dictation
				// immediately before each vocabulary slot must still get a turn.
				if kind == "" || lastKind[k] < lastKind[kind] || (lastKind[k] == lastKind[kind] && different[k] && !different[kind]) {
					kind = k
				}
			}
			candidates = groups[kind]
		}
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
		if a != nil && coachAnswerQuestion(a.Answer) {
			continue
		}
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
		if same(a) != same(b) {
			return !same(a)
		}
		if a.Focus != nil && b.Focus != nil && lastFocus[*a.Focus] != lastFocus[*b.Focus] {
			return lastFocus[*a.Focus] < lastFocus[*b.Focus]
		}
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
