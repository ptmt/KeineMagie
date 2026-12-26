package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func articleBody(text string, preview bool) string {
	b, _ := json.Marshal(map[string]any{"id": "zeitung", "title": "Nachrichten", "text": text, "preview": preview})
	return string(b)
}

func TestDictationArticleRepeatShortSentences(t *testing.T) {
	f := newAssessmentFixture(t)
	w := dictationAssessmentCall(f, "POST", "/article", articleBody(strings.Repeat("Ja! ", 100), false))
	var got struct{ Items []dictationRecord }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Items) != 2 {
		t.Fatal(w.Code)
	}
	for i, v := range got.Items {
		w = dictationAssessmentCall(f, "POST", "/"+v.ID+"/attempts", `{"id":"repeat_`+[]string{"first", "second"}[i]+`","playback_policy_version":2}`)
		var attempt dictationRecord
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &attempt) != nil || len(attempt.Plan) != len(v.Plan) {
			t.Fatalf("part %d: %d steps, HTTP %d", i, len(v.Plan), w.Code)
		}
	}
}

func TestDictationArticlePreview(t *testing.T) {
	f := newAssessmentFixture(t)
	first := strings.Repeat("Über ", 94) + "Berlin.\r\n\r\n"
	text := first + strings.Repeat("Heute ", 105) + "Ende!"
	w := dictationAssessmentCall(f, "POST", "/article", articleBody(text, true))
	var got struct {
		Parts     []struct{ ID, Title, Text string }
		Remaining int
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Remaining != 30 || len(got.Parts) != 2 || got.Parts[0].Text != first || got.Parts[0].Text+got.Parts[1].Text != text || got.Parts[0].ID == got.Parts[1].ID || got.Parts[0].Title == got.Parts[1].Title {
		t.Fatal(w.Code, w.Body.String())
	}
	w = dictationAssessmentCall(f, "GET", "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"items":[]`) || f.calls.Load() != 0 {
		t.Fatal(w.Body.String())
	}
}
func TestDictationArticleCreate(t *testing.T) {
	f := newAssessmentFixture(t)
	text := strings.Repeat("Straße ", 210)
	post := func(text string, preview bool) string {
		w := dictationAssessmentCall(f, "POST", "/article", articleBody(text, preview))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	var preview struct{ Parts []dictationArticlePart }
	if json.Unmarshal([]byte(post(text, true)), &preview) != nil || len(preview.Parts) != 2 {
		t.Fatal("preview")
	}
	body := post(text, false)
	var got struct{ Items []dictationRecord }
	if strings.Contains(body, "Straße") || json.Unmarshal([]byte(body), &got) != nil || len(got.Items) != 2 {
		t.Fatal("expected two redacted records")
	}
	if post(text, false) != body {
		t.Fatal("retry changed response")
	}
	for i, v := range got.Items {
		if v.ID != preview.Parts[i].ID || v.TextID != v.ID || v.Title != preview.Parts[i].Title || v.Language != "de" || v.PlaybackPolicyVersion != 2 || v.Mode != "sentences" || v.Pacing == nil || *v.Pacing != (dictationPacing{Repeats: 3, GapSeconds: 3}) || len(v.Plan) != 5 {
			t.Fatal(v)
		}
	}
	w := dictationAssessmentCall(f, "GET", "", "")
	var list struct{ Items []dictationRecord }
	if json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Items) != 2 || list.Items[0].ID != got.Items[0].ID || f.calls.Load() != 0 {
		t.Fatal(w.Body.String())
	}
	for _, changed := range []string{text + "Heute", strings.Repeat("Straße ", 105), strings.Repeat("Straße ", 315)} {
		if w := dictationAssessmentCall(f, "POST", "/article", articleBody(changed, false)); w.Code != 409 {
			t.Fatal(w.Code)
		}
	}
}
func TestDictationArticleCapacity(t *testing.T) {
	f := newAssessmentFixture(t)
	post := func(words int, preview bool, code int) string {
		w := dictationAssessmentCall(f, "POST", "/article", articleBody(strings.Repeat("und ", words), preview))
		if w.Code != code {
			t.Fatalf("%d words: got %d want %d", words, w.Code, code)
		}
		return w.Body.String()
	}
	var got struct {
		Parts     []dictationArticlePart
		Remaining int
	}
	if json.Unmarshal([]byte(post(3500, true, 200)), &got) != nil || len(got.Parts) <= 30 || got.Remaining != 30 {
		t.Fatal(len(got.Parts), got.Remaining)
	}
	post(3500, false, 409)
	if json.Unmarshal([]byte(post(3150, true, 200)), &got) != nil || len(got.Parts) != 30 || got.Remaining != 30 {
		t.Fatal(len(got.Parts), got.Remaining)
	}
	if post(3150, false, 200) != post(3150, false, 200) {
		t.Fatal("full retry failed")
	}
	if json.Unmarshal([]byte(post(110, true, 200)), &got) != nil || got.Remaining != 0 || len(got.Parts) != 1 {
		t.Fatal(got.Remaining)
	}
}
func TestDictationArticleBoundaries(t *testing.T) {
	f := newAssessmentFixture(t)
	for _, text := range []string{strings.Repeat("Ja! ", 100), strings.Repeat("ä", 1800) + " Morgen", strings.Repeat("Glück ", 111), strings.Repeat("Grüße ", 97) + "Ende! " + strings.Repeat("Danke ", 102), strings.Repeat("übermorgen ", 280)} {
		w := dictationAssessmentCall(f, "POST", "/article", articleBody(text, true))
		var got struct{ Parts []dictationArticlePart }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Parts) < 2 {
			t.Errorf("%q: status %d parts %d", text[:8], w.Code, len(got.Parts))
			continue
		}
		var joined string
		for _, p := range got.Parts {
			if runeCount(p.Text) > 1800 || len(dictationWords.FindAllString(p.Text, -1)) > 300 || len(dictationPacingPlan(p.Text, nil, 3)) > 179 {
				t.Errorf("invalid plan or size for %q", text[:8])
			}
			joined += p.Text
		}
		if joined != text {
			t.Fatal("source changed")
		}
		if strings.Contains(text, "Ende!") && !strings.HasSuffix(got.Parts[0].Text, "Ende! ") {
			t.Fatal("sentence split")
		}
	}
}
func TestDictationArticleAdmission(t *testing.T) {
	f := newAssessmentFixture(t)
	for _, body := range []string{articleBody(strings.Repeat("Ö", 1801), false), articleBody(strings.Repeat("a ", 9001), true), articleBody(strings.Repeat("Worte ", 9000)+"!", false), articleBody("...", false), `{"id":"a","title":"A","text":"Tag"}`, articleBody("Tag", false) + "{}", `{"id":"a","title":"A","text":"Tag\ud800","preview":false}`, articleBody("Tag", false) + strings.Repeat(" ", 384<<10)} {
		if w := dictationAssessmentCall(f, "POST", "/article", body); w.Code != 400 {
			t.Errorf("%q status %d", body[:min(len(body), 70)], w.Code)
		}
	}
	f.token = "invalid"
	for _, preview := range []bool{false, true} {
		if w := dictationAssessmentCall(f, "POST", "/article", articleBody("Hallo", preview)); w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
}
