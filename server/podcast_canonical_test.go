package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestCanonicalBeforeProviderAndEvidence(t *testing.T) {
	j := podcastJob{ID: "synthetic", SegmentationVersion: "canonical-v1", Segments: []podcastSegment{
		{Start: 0, End: 1, Text: "Dr."}, {Start: 1, End: 2, Text: "Ada sieht 3.14"}, {Start: 2, End: 3, Text: "Sterne 😀 é."}, {Start: 3, End: 4, Text: "Weiter geht es."},
	}}
	if err := canonicalizePodcast(&j); err != nil {
		t.Fatal(err)
	}
	if len(j.Segments) != 2 || j.Segments[0].Text != "Dr. Ada sieht 3.14 Sterne 😀 é." {
		t.Fatalf("canonical sentence count %d", len(j.Segments))
	}
	batches, err := podcastTranslationBatches(j.Segments)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(batches[0])
	var wire []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	if json.Unmarshal(b, &wire) != nil || wire[0].ID != j.Segments[0].CanonicalID || wire[0].Text != j.Segments[0].Text {
		t.Fatal("provider did not receive canonical IDs/text")
	}
	if len(j.RawSegments) != 4 || j.SourceVersion == "" || len(j.Segments[0].Provenance) != 3 {
		t.Fatal("lost raw provenance")
	}
	before, _ := json.Marshal(j)
	if err := canonicalizePodcast(&j); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(j)
	if string(before) != string(after) {
		t.Fatal("resegmented persisted source")
	}
	if summarySegmentEvidence(j, 0)[0].ID == "e0.0" {
		t.Fatal("canonical evidence uses legacy identity")
	}
}

func TestTranscriptUnitAtomicMarks(t *testing.T) {
	cfg, h, token, other, j := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	if err := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			if d.Jobs[i].ID == j.ID {
				d.Jobs[i].Segments = []podcastSegment{{Start: 0, End: 1, Text: "Tiny", Translation: "Small"}, {Start: 1, End: 2, Text: "sentence.", Translation: "sentence."}}
				j = storedPodcast(d.Jobs[i])
			}
		}
		return s.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	units := transcriptUnits(j)
	if len(units) != 1 {
		t.Fatal("legacy fixture did not group")
	}
	starGroup(t, h, token, j.ID, 0, true)
	path := "/v1/learning/episodes/" + j.ID + "/transcript-units/" + units[0].ID
	if w := authCall(h, "PUT", path, `{"favorite":true}`, other); w.Code != 404 {
		t.Fatalf("cross-owner %d", w.Code)
	}
	for _, on := range []bool{true, true, false, false} {
		w := authCall(h, "PUT", path, fmt.Sprintf(`{"favorite":%t}`, on), token)
		if w.Code != 200 {
			t.Fatalf("atomic unit route %d", w.Code)
		}
		got := readGroups(t, h, token, j.ID)
		want := 0
		if on {
			want = 2
		}
		if len(got.FavoriteSegmentIDs) != want {
			t.Fatalf("partial unit: %v", got.FavoriteSegmentIDs)
		}
	}
	if w := authCall(h, "PUT", path+"bad", `{"favorite":true}`, token); w.Code != 409 {
		t.Fatalf("unverified group %d", w.Code)
	}
	reopened, _ := openPodcastStore(s.lock.path)
	rows, e := reopened.list(j.Owner)
	if e != nil || len(rows) != 1 || learningDigest(rows[0].Segments) != learningDigest(j.Segments) {
		t.Fatal("legacy source changed")
	}
}

func TestCanonicalUnknownStorageFieldsRetained(t *testing.T) {
	cfg, h, token, _, j := learningFixture(t)
	path := filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json")
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var d map[string]any
	json.Unmarshal(b, &d)
	d["future_root"] = map[string]any{"retained": true}
	job := d["jobs"].([]any)[0].(map[string]any)
	job["future_job"] = "keep"
	job["segments"].([]any)[0].(map[string]any)["future_segment"] = "keep"
	b, _ = json.Marshal(d)
	os.WriteFile(path, b, 0600)
	s, e := openPodcastStore(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.lock.locked(func() error {
		pd, e := s.read()
		if e != nil {
			return e
		}
		return s.write(pd)
	}); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(path)
	if !bytes.Contains(b, []byte(`"future_root"`)) || !bytes.Contains(b, []byte(`"future_job"`)) || !bytes.Contains(b, []byte(`"future_segment"`)) {
		t.Fatal("podcast writer lost unknown fields")
	}
	starGroup(t, h, token, j.ID, 0, true)
	lp := cfg.learningStore(j.Owner).lock.path
	b, _ = os.ReadFile(lp)
	json.Unmarshal(b, &d)
	d["future_learning"] = true
	d["passages"].([]any)[0].(map[string]any)["future_mark"] = "keep"
	b, _ = json.Marshal(d)
	os.WriteFile(lp, b, 0600)
	starGroup(t, h, token, j.ID, 0, true)
	b, _ = os.ReadFile(lp)
	if !bytes.Contains(b, []byte(`"future_learning"`)) || !bytes.Contains(b, []byte(`"future_mark"`)) {
		t.Fatal("learning writer lost unknown fields")
	}
}

func TestCanonicalBoundariesAndLegacyFences(t *testing.T) {
	for _, tc := range []struct {
		name     string
		segments []podcastSegment
		count    int
	}{
		{"abbreviation decimal", []podcastSegment{{Start: 0, End: 1, Text: "Prof."}, {Start: 1, End: 2, Text: "Ada liest 3.14"}, {Start: 2, End: 3, Text: "Seiten."}}, 1},
		{"Cyrillic abbreviations", []podcastSegment{{Start: 0, End: 1, Text: "В г."}, {Start: 1, End: 2, Text: "Берлине на ул."}, {Start: 2, End: 3, Text: "А."}, {Start: 3, End: 4, Text: "Мюллер живёт."}}, 1},
		{"punctuation", []podcastSegment{{Start: 0, End: 1, Text: "Fertig!"}, {Start: 1, End: 2, Text: "Neu?"}}, 2},
		{"gap", []podcastSegment{{Start: 0, End: 1, Text: "eins"}, {Start: 3, End: 4, Text: "zwei."}}, 2},
		{"speaker", []podcastSegment{{Start: 0, End: 1, Text: "eins", Speaker: "a"}, {Start: 1, End: 2, Text: "zwei.", Speaker: "b"}}, 2},
		{"duration", []podcastSegment{{Start: 0, End: 12, Text: "eins"}, {Start: 12, End: 25, Text: "zwei."}}, 2},
		{"size", []podcastSegment{{Start: 0, End: 1, Text: strings.Repeat("😀", 300)}, {Start: 1, End: 2, Text: "Ende."}}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := podcastJob{ID: "synthetic", SegmentationVersion: canonicalVersion, Segments: tc.segments}
			if e := canonicalizePodcast(&j); e != nil {
				t.Fatal(e)
			}
			if len(j.Segments) != tc.count {
				t.Fatalf("units %d", len(j.Segments))
			}
			for _, u := range j.Segments {
				if utf16Length(u.Text) > 600 {
					t.Fatal("size bound")
				}
				for _, p := range u.Provenance {
					raw := utf16.Encode([]rune(j.RawSegments[p.RawIndex].Text))
					unit := utf16.Encode([]rune(u.Text))
					if !reflect.DeepEqual(raw[p.From:p.To], unit[p.UnitFrom:p.UnitTo]) {
						t.Fatal("inexact UTF16 provenance")
					}
				}
			}
		})
	}
	for _, j := range []podcastJob{
		{Segments: []podcastSegment{{Text: "old", Translation: "saved"}}},
		{SegmentationVersion: canonicalVersion, Segments: []podcastSegment{{Text: "old", Translation: "saved"}}},
		{SegmentationVersion: canonicalVersion, Segments: []podcastSegment{{Text: "old"}}, SummaryWork: &podcastSummaryWork{}},
		{SegmentationVersion: canonicalVersion, Segments: []podcastSegment{{Text: "old"}}, TranslationPending: true},
		{SegmentationVersion: canonicalVersion, Segments: []podcastSegment{{Text: "old"}}, Resume: &podcastResume{Complete: false}},
	} {
		before, _ := json.Marshal(j)
		canonicalizePodcast(&j)
		after, _ := json.Marshal(j)
		if string(before) != string(after) {
			t.Fatal("legacy/checkpoint bytes changed")
		}
	}
}

func TestCanonicalExactProviderMapping(t *testing.T) {
	items := []podcastTranslationItem{{ID: 0, CanonicalID: "cs1_synthetic.u0", Text: "first"}, {ID: 1, CanonicalID: "cs1_synthetic.u1", Text: "second"}}
	for _, bad := range []string{`{"segments":[{"id":"cs1_synthetic.u0","text":"a"}]}`, `{"segments":[{"id":"cs1_synthetic.u0","text":"a"},{"id":"cs1_synthetic.u0","text":"b"}]}`, `{"segments":[{"id":0,"text":"a"},{"id":1,"text":"b"}]}`, `{"segments":[{"id":"cs1_synthetic.u0","text":"a"},{"id":"extra","text":"b"}]}`} {
		if _, e := decodePodcastTranslations(bad, items); e == nil {
			t.Fatal("accepted invalid ID mapping")
		}
	}
	got, e := decodePodcastTranslations(`{"segments":[{"id":"cs1_synthetic.u1","text":"second translated"},{"id":"cs1_synthetic.u0","text":"first translated"}]}`, items)
	if e != nil || got[0] != "first translated" || got[1] != "second translated" {
		t.Fatal("reordered exact mapping shifted")
	}
	// Synthetic structural misalignment: a positional zip would swap these two.
	positional := []string{"second translated", "first translated"}
	if positional[0] == got[0] {
		t.Fatal("fixture did not reproduce zip error")
	}
}

func TestTranscriptExactUTF16QuoteOccurrence(t *testing.T) {
	cfg, h, token, _, j := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			if d.Jobs[i].ID == j.ID {
				d.Jobs[i].Segments[0].Text = "😀 é Echo Echo"
				j = storedPodcast(d.Jobs[i])
			}
		}
		return s.write(d)
	})
	payload := map[string]any{"job_id": j.ID, "segment_id": 0, "quote": j.Segments[0].Text, "source_text": j.Segments[0].Text, "source_version": "", "term": "Echo", "kind": "word", "from_utf16": 11, "to_utf16": 15}
	b, _ := json.Marshal(payload)
	w := authCall(h, "POST", "/v1/learning/vocabulary", string(b), token)
	if w.Code != 201 {
		t.Fatalf("exact occurrence rejected %d", w.Code)
	}
	var saved map[string]any
	json.Unmarshal(w.Body.Bytes(), &saved)
	if saved["from_utf16"] != float64(11) || saved["to_utf16"] != float64(15) {
		t.Fatal("occurrence lost")
	}
	for _, patch := range []map[string]any{{"from_utf16": 1, "to_utf16": 2}, {"source_text": "stale"}, {"source_version": "stale"}} {
		bad := map[string]any{}
		for k, v := range payload {
			bad[k] = v
		}
		for k, v := range patch {
			bad[k] = v
		}
		b, _ = json.Marshal(bad)
		if w := authCall(h, "POST", "/v1/learning/vocabulary", string(b), token); w.Code != 409 {
			t.Fatalf("invalid exact source accepted %d", w.Code)
		}
	}
}

func TestCanonicalRejectUnboundedRawDurationBeforePlan(t *testing.T) {
	j := podcastJob{ID: "synthetic", SegmentationVersion: canonicalVersion, Segments: []podcastSegment{{Start: 0, End: 25, Text: "No invented word timestamps."}}}
	before := learningDigest(j)
	if e := canonicalizePodcast(&j); e == nil {
		t.Fatal("overlong raw timestamp interval admitted")
	}
	if learningDigest(j) != before {
		t.Fatal("failed segmentation mutated raw")
	}
}

func TestCanonicalSourceCannotChangeUnderClaim(t *testing.T) {
	cfg, _, _, _, legacy := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	_, e := s.episode(legacy.Owner, "https://example.invalid/canonical.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	if e != nil {
		t.Fatal(e)
	}
	j, e := s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Tiny"}, {Start: 1, End: 2, Text: "sentence."}}
	if e = canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	original := j.Segments[0].Text
	j.Segments = append([]podcastSegment(nil), j.Segments...)
	j.Segments[0].Text = "Changed"
	if e = s.update(j); e == nil {
		t.Fatal("immutable canonical source overwritten")
	}
	rows, _ := s.list(j.Owner)
	for _, v := range rows {
		if v.ID == j.ID && v.Segments[0].Text != original {
			t.Fatal("failed update changed source")
		}
	}
}

func TestTranscriptUnitAtomicFailureAndExistingAnchors(t *testing.T) {
	cfg, h, token, _, j := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for i := range d.Jobs {
			if d.Jobs[i].ID == j.ID {
				d.Jobs[i].Segments = []podcastSegment{{Start: 0, End: 1, Text: "Tiny", Translation: "Small"}, {Start: 1, End: 2, Text: "sentence.", Translation: "sentence."}}
				j = storedPodcast(d.Jobs[i])
			}
		}
		return s.write(d)
	})
	starGroup(t, h, token, j.ID, 0, true)
	quote := `{"job_id":"` + j.ID + `","segment_id":1,"quote":"sentence.","term":"sentence","kind":"word"}`
	if w := authCall(h, "POST", "/v1/learning/vocabulary", quote, token); w.Code != 201 {
		t.Fatal("legacy citation save")
	}
	path := cfg.learningStore(j.Owner).lock.path
	before, _ := os.ReadFile(path)
	dir := filepath.Dir(path)
	if e := os.Chmod(dir, 0500); e != nil {
		t.Fatal(e)
	}
	defer os.Chmod(dir, 0700)
	route := "/v1/learning/episodes/" + j.ID + "/transcript-units/" + transcriptUnits(j)[0].ID
	w := authCall(h, "PUT", route, `{"favorite":true}`, token)
	if w.Code != 503 {
		t.Fatalf("failed atomic mark acknowledged %d", w.Code)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("failed group mark lost existing marks/quotes")
	}
	os.Chmod(dir, 0700)
	for i := 0; i < 2; i++ {
		if w = authCall(h, "PUT", route, `{"favorite":true}`, token); w.Code != 200 {
			t.Fatal("replay failed")
		}
		if i == 0 {
			before, _ = os.ReadFile(path)
		} else {
			after, _ = os.ReadFile(path)
			if !bytes.Equal(before, after) {
				t.Fatal("idempotent group replay changed ledger")
			}
		}
	}
	w = authCall(h, "GET", "/v1/learning/vocabulary?job_id="+j.ID, "", token)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"segment_id":1`) {
		t.Fatal("legacy quote anchor lost")
	}
}

func TestCanonicalMixedStoreResumeCancelBytes(t *testing.T) {
	cfg, _, _, _, legacy := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	_, e := s.episode(legacy.Owner, "https://example.invalid/new-bytes.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	if e != nil {
		t.Fatal(e)
	}
	j, e := s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Tiny 😀 é"}, {Start: 1, End: 2, Text: "sentence."}, {Start: 2, End: 3, Text: "Second sentence."}}
	if e = canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	j.Segments[0].Translation = "Saved translation"
	j.SummaryWork = newSummaryEvidenceWork(j)
	evidence := summarySegmentEvidence(j, 0)[0]
	checkpoint := learningResult{Narrative: []learningPoint{{Text: "Synthetic evidence", Citations: []learningCitation{{EvidenceID: evidence.ID, SegmentID: 0, Quote: evidence.Text, Start: 0, End: 2}}}}}
	j.SummaryWork.Steps = []learningResult{checkpoint}
	if !summaryEvidenceCheckpointValid(j, checkpoint, []summaryEvidence{evidence}) {
		t.Fatal("canonical evidence did not resolve")
	}
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	source, work := learningDigest(j.Segments), learningDigest(j.SummaryWork)
	reopened, e := openPodcastStore(s.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	rows, e := reopened.list(j.Owner)
	if e != nil || len(rows) != 2 {
		t.Fatal("mixed reopen")
	}
	for _, row := range rows {
		if row.ID == legacy.ID && learningDigest(row.Segments) != learningDigest(legacy.Segments) {
			t.Fatal("legacy rewritten")
		}
		if row.ID == j.ID {
			if e = canonicalizePodcast(&row); e != nil || learningDigest(row.Segments) != source || learningDigest(row.SummaryWork) != work {
				t.Fatal("resume altered checkpoint bytes")
			}
		}
	}
	canceled, e := reopened.mutate(j.Owner, j.ID, "cancel", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if learningDigest(canceled.Segments) != source || learningDigest(canceled.SummaryWork) != work {
		t.Fatal("cancel altered saved checkpoint")
	}
	if e = s.update(j); !errors.Is(e, errPodcastClaimInvalid) {
		t.Fatal("stale canonical writer bypassed cancel")
	}
	if summarySegmentEvidence(legacy, 0)[0].ID != "e0.0" {
		t.Fatal("legacy evidence identity changed")
	}
}

func TestCanonicalRecognitionRetainsExactRawWhitespace(t *testing.T) {
	raw := podcastSegment{Start: 0, End: 1, Text: "  😀 é raw  ", Translation: "untrusted", CanonicalID: "untrusted", Provenance: []podcastProvenance{{RawIndex: 99}}, Speaker: "Ada"}
	got := podcastRecognitionSegment(raw, true)
	if got.Text != raw.Text || got.Translation != "" || got.CanonicalID != "" || len(got.Provenance) != 0 || got.Speaker != "Ada" {
		t.Fatal("raw payload text lost or derived metadata trusted")
	}
	legacy := podcastRecognitionSegment(raw, false)
	if legacy.Text != "😀 é raw" {
		t.Fatal("legacy ASR checkpoint changed")
	}
	j := podcastJob{ID: "synthetic", SegmentationVersion: canonicalVersion, Segments: []podcastSegment{got}}
	if e := canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	if j.RawSegments[0].Text != raw.Text || j.Segments[0].Text != raw.Text {
		t.Fatal("raw whitespace no longer recoverable")
	}
}

func TestCanonicalRawCheckpointResumeBeforePlanning(t *testing.T) {
	cfg, _, _, _, legacy := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	_, e := s.episode(legacy.Owner, "https://example.invalid/asr.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	if e != nil {
		t.Fatal(e)
	}
	j, e := s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	requests := 0
	remote := &podcastRemote{endpoint: "http://synthetic.invalid", token: "synthetic", http: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		wire := ""
		if requests == 1 {
			wire = "{\"type\":\"checkpoint\",\"chunk_index\":0,\"end_seconds\":600,\"segments\":[{\"start\":1,\"end\":2,\"text\":\"  😀 é raw  \",\"canonical_id\":\"untrusted\"}]}\n"
		} else {
			if r.Header.Get("X-Resume-Offset") != "600" {
				t.Error("ASR resumed wrong raw window")
			}
			wire = "{\"type\":\"checkpoint\",\"chunk_index\":1,\"end_seconds\":660,\"segments\":[{\"start\":650,\"end\":651,\"text\":\" Last. \"}]}\n{\"type\":\"complete\",\"duration_seconds\":660,\"language\":\"de\"}\n"
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/x-ndjson"}}, Body: io.NopCloser(strings.NewReader(wire))}, nil
	})}}
	p := &podcastService{store: s, remote: remote, fetchAudio: func(_ context.Context, _, path string) error {
		return os.WriteFile(path, []byte("synthetic media"), 0600)
	}}
	path, e := p.stageMedia(context.Background(), &j)
	if e != nil {
		t.Fatal(e)
	}
	if e = remote.transcribeResumable(context.Background(), path, &j, func() error { return s.update(j) }); e == nil {
		t.Fatal("incomplete ASR accepted")
	}
	raw := learningDigest(j.Segments)
	if j.Segments[0].Text != "  😀 é raw  " || j.Segments[0].CanonicalID != "" || j.SourceVersion != "" || j.SummaryWork != nil {
		t.Fatal("raw checkpoint processed too soon")
	}
	reopened, e := openPodcastStore(s.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	rows, e := reopened.list(j.Owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range rows {
		if v.ID == j.ID {
			j = v
		}
	}
	if learningDigest(j.Segments) != raw {
		t.Fatal("reopen changed raw bytes")
	}
	if e = remote.transcribeResumable(context.Background(), path, &j, func() error { return reopened.update(j) }); e != nil {
		t.Fatal(e)
	}
	if !j.Resume.Complete || j.SourceVersion != "" {
		t.Fatal("recognition completion resegmented raw")
	}
	if e = canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	if j.RawSegments[0].Text != "  😀 é raw  " || j.SourceVersion == "" {
		t.Fatal("completed ASR provenance missing")
	}
}

func TestCanonicalLanguageChangeCannotReuseSourceID(t *testing.T) {
	cfg, _, _, _, legacy := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	s.episode(legacy.Owner, "https://example.invalid/language.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	j, e := s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Sentence."}}
	if e = canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	j.TargetLanguage = "en"
	if e = s.update(j); e == nil {
		t.Fatal("language change reused canonical source identity")
	}
}

func TestCanonicalUnknownRawExtensionsStayWithProvenance(t *testing.T) {
	cfg, _, _, _, legacy := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	_, e := s.episode(legacy.Owner, "https://example.invalid/raw-extension.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	if e != nil {
		t.Fatal(e)
	}
	j, e := s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Tiny"}, {Start: 1, End: 2, Text: "sentence."}}
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(s.lock.path)
	var root map[string]any
	json.Unmarshal(b, &root)
	for _, v := range root["jobs"].([]any) {
		m := v.(map[string]any)
		if m["id"] == j.ID {
			m["segments"].([]any)[1].(map[string]any)["future_raw_extension"] = map[string]any{"retained": true}
		}
	}
	b, _ = json.Marshal(root)
	os.WriteFile(s.lock.path, b, 0600)
	if e = canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(s.lock.path)
	json.Unmarshal(b, &root)
	found := false
	for _, v := range root["jobs"].([]any) {
		m := v.(map[string]any)
		if m["id"] == j.ID {
			_, found = m["raw_segments"].([]any)[1].(map[string]any)["future_raw_extension"]
		}
	}
	if !found {
		t.Fatal("canonical conversion dropped durable raw extension")
	}
}

func TestCanonicalCorruptTimingAndSurrogateProvenanceRejected(t *testing.T) {
	j := podcastJob{ID: "synthetic", SegmentationVersion: canonicalVersion, Segments: []podcastSegment{{Start: 0, End: 1, Text: "😀"}}}
	if e := canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	if e := validateCanonicalSource(j); e != nil {
		t.Fatal(e)
	}
	j.Segments[0].Start = .5
	if e := validateCanonicalSource(j); e == nil {
		t.Fatal("canonical timing detached from raw provenance")
	}
	j.Segments[0].Start = 0
	j.Segments[0].Provenance = []podcastProvenance{{RawIndex: 0, From: 0, To: 1, UnitFrom: 0, UnitTo: 1}, {RawIndex: 0, From: 1, To: 2, UnitFrom: 1, UnitTo: 2}}
	if e := validateCanonicalSource(j); e == nil {
		t.Fatal("provenance splits surrogate pair")
	}
}

func TestCanonicalInsertedSeparatorsRespectEpisodeCharacterCap(t *testing.T) {
	raw := make([]podcastSegment, 3600)
	for i := range raw {
		raw[i] = podcastSegment{Start: float64(i), End: float64(i + 1), Text: strings.Repeat("a", 60)}
	}
	j := podcastJob{ID: "synthetic", SegmentationVersion: canonicalVersion, Segments: raw}
	before := learningDigest(j)
	if e := canonicalizePodcast(&j); e == nil {
		t.Fatal("canonical inserted spaces exceeded existing episode cap")
	}
	if learningDigest(j) != before {
		t.Fatal("rejected cap changed raw source")
	}
}

func TestCanonicalRepeatedUnitsKeepDistinctExtensions(t *testing.T) {
	cfg, _, _, _, legacy := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	s.episode(legacy.Owner, "https://example.invalid/repeated.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	j, e := s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: strings.Repeat("a", 1200)}}
	if e = canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(s.lock.path)
	var root map[string]any
	json.Unmarshal(b, &root)
	for _, v := range root["jobs"].([]any) {
		m := v.(map[string]any)
		if m["id"] == j.ID {
			for i, v := range m["segments"].([]any) {
				v.(map[string]any)["future_occurrence"] = i
			}
		}
	}
	b, _ = json.Marshal(root)
	os.WriteFile(s.lock.path, b, 0600)
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(s.lock.path)
	json.Unmarshal(b, &root)
	for _, v := range root["jobs"].([]any) {
		m := v.(map[string]any)
		if m["id"] == j.ID {
			for i, v := range m["segments"].([]any) {
				if v.(map[string]any)["future_occurrence"] != float64(i) {
					t.Fatal("identical unit strings shifted unknown occurrence metadata")
				}
			}
		}
	}
}

func TestCanonicalUnknownLargeNumbersRetainExactValue(t *testing.T) {
	cfg, _, _, _, _ := learningFixture(t)
	path := filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json")
	b, _ := os.ReadFile(path)
	var d map[string]json.RawMessage
	json.Unmarshal(b, &d)
	d["future_counter"] = json.RawMessage(`9007199254740993`)
	b, _ = json.Marshal(d)
	os.WriteFile(path, b, 0600)
	s, e := openPodcastStore(path)
	if e != nil {
		t.Fatal(e)
	}
	e = s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		return s.write(d)
	})
	if e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(path)
	json.Unmarshal(b, &d)
	if string(d["future_counter"]) != "9007199254740993" {
		t.Fatal("unknown number rounded during persistence")
	}
}

func TestCanonicalLegacyExtensionsSurviveEquivalentTimestampEncoding(t *testing.T) {
	cfg, _, _, _, _ := learningFixture(t)
	path := filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json")
	b, _ := os.ReadFile(path)
	b = bytes.Replace(b, []byte(`"start":2`), []byte(`"future_precision":"keep","start":2.0`), 1)
	if e := os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := openPodcastStore(path)
	if e != nil {
		t.Fatal(e)
	}
	e = s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		return s.write(d)
	})
	if e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(path)
	if !bytes.Contains(b, []byte(`"future_precision":"keep"`)) {
		t.Fatal("equivalent legacy timestamp dropped extension")
	}
}

func TestCanonicalRawAnnotationsBlockedBeforePublication(t *testing.T) {
	cfg, h, token, _, legacy := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	s.episode(legacy.Owner, "https://example.invalid/raw-annotations.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	j, e := s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Tiny"}, {Start: 1, End: 2, Text: "sentence."}}
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	// An installed client may cache raw index zero before source publication.
	rawRead := authCall(h, "GET", "/v1/podcasts/"+j.ID, "", token)
	if rawRead.Code != 200 || !strings.Contains(rawRead.Body.String(), "raw-recognition-v1") {
		t.Fatal("raw HTTP read failed")
	}
	units := transcriptUnits(j)
	unitID := units[0].ID
	if unitID == "" {
		unitID = "raw-pending"
	}
	for _, path := range []string{"/v1/learning/episodes/" + j.ID + "/passages/0", "/v1/learning/episodes/" + j.ID + "/transcript-units/" + unitID} {
		if w := authCall(h, "PUT", path, `{"favorite":true}`, token); w.Code != 409 {
			t.Fatalf("raw annotation accepted %d", w.Code)
		}
	}
	body := `{"job_id":"` + j.ID + `","segment_id":0,"quote":"Tiny","term":"Tiny","kind":"word"}`
	if w := authCall(h, "POST", "/v1/learning/vocabulary", body, token); w.Code != 409 {
		t.Fatalf("raw quote accepted %d", w.Code)
	}
	if units[0].Kind != "raw-recognition-v1" || units[0].ID != "" {
		t.Fatal("raw view offers mutable semantic IDs")
	}
	if e = canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	stale := authCall(h, "PUT", "/v1/learning/episodes/"+j.ID+"/passages/0", `{"favorite":true}`, token)
	if stale.Code != 409 || !strings.Contains(stale.Body.String(), "update_required") {
		t.Fatal("cached raw index retargeted", stale.Code)
	}
	refreshed := authCall(h, "GET", "/v1/podcasts/"+j.ID, "", token)
	if refreshed.Code != 200 || !strings.Contains(refreshed.Body.String(), j.SourceVersion) {
		t.Fatal("canonical refresh missing version")
	}
	route := "/v1/learning/episodes/" + j.ID + "/transcript-units/" + transcriptUnits(j)[0].ID
	if w := authCall(h, "PUT", route, `{"favorite":true}`, token); w.Code != 200 {
		t.Fatalf("published canonical annotation blocked %d", w.Code)
	}
}

func TestCanonicalLegacyWriteRoutesRequireSourceVersion(t *testing.T) {
	cfg, h, token, _, legacy := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	s.episode(legacy.Owner, "https://example.invalid/versioned-writes.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	j, e := s.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Tiny sentence."}}
	if e = canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	if e = s.update(j); e != nil {
		t.Fatal(e)
	}
	passage := "/v1/learning/episodes/" + j.ID + "/passages/0"
	if w := authCall(h, "PUT", passage, `{"favorite":true}`, token); w.Code != 409 || !strings.Contains(w.Body.String(), "update_required") {
		t.Fatalf("unversioned canonical passage accepted %d", w.Code)
	}
	if w := authCall(h, "PUT", passage, `{"favorite":true,"source_version":"`+j.SourceVersion+`"}`, token); w.Code != 200 {
		t.Fatalf("versioned canonical passage rejected %d", w.Code)
	}
	payload := map[string]any{"job_id": j.ID, "segment_id": 0, "quote": "Tiny sentence.", "term": "Tiny", "kind": "word"}
	b, _ := json.Marshal(payload)
	if w := authCall(h, "POST", "/v1/learning/vocabulary", string(b), token); w.Code != 409 || !strings.Contains(w.Body.String(), "update_required") {
		t.Fatalf("unversioned canonical quote accepted %d", w.Code)
	}
	payload["source_version"] = j.SourceVersion
	b, _ = json.Marshal(payload)
	if w := authCall(h, "POST", "/v1/learning/vocabulary", string(b), token); w.Code != 201 {
		t.Fatalf("version-bound manual quote rejected %d", w.Code)
	}
	payload["source_version"] = "stale"
	b, _ = json.Marshal(payload)
	if w := authCall(h, "POST", "/v1/learning/vocabulary", string(b), token); w.Code != 409 {
		t.Fatalf("stale canonical quote accepted %d", w.Code)
	}
}
