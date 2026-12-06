package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestIntegratedLegacyAdmissionDefault(t *testing.T) {
	s, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.episode("owner", "https://example.invalid/a.mp3", "de", "", "", "", time.Now(), false, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if j.SegmentationVersion != "" {
		t.Fatal("default admission silently canonical", j.SegmentationVersion)
	}
}

func TestIntegratedWhitespaceProviderUnits(t *testing.T) {
	for _, text := range []string{"Hello. ", "Hello. \n\t", "“Hello!”\n😀 next.  ", "  😀 é. \n"} {
		t.Run(text, func(t *testing.T) {
			j := podcastJob{ID: "white", SegmentationVersion: canonicalVersion, Segments: []podcastSegment{{Start: 0, End: 1, Text: text}}}
			if err := canonicalizePodcast(&j); err != nil {
				t.Fatal(err)
			}
			if err := validateCanonicalSource(j); err != nil {
				t.Fatal(err)
			}
			joined := ""
			for _, u := range j.Segments {
				if strings.TrimSpace(u.Text) == "" {
					t.Fatal("whitespace provider unit", j.Segments)
				}
				joined += u.Text
			}
			if joined != text {
				t.Fatalf("exact raw lost %q != %q", joined, text)
			}
			if _, err := podcastTranslationBatches(j.Segments); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIntegratedCapabilityHTTP(t *testing.T) {
	ready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"version":1,"ready":true,"capacity":1}`))
	}))
	defer ready.Close()
	for i, tc := range []struct {
		enabled, consent bool
		cap              string
		want             string
	}{
		{false, false, "canonical-v1", ""}, {true, false, "canonical-v1", ""},
		{true, true, "", ""}, {true, true, "unknown", ""}, {true, true, "canonical-v2", ""},
		{true, true, "canonical-v1,unknown", ""}, {true, true, "canonical-v1", canonicalVersion},
	} {
		cfg, _, token, _, old := learningFixture(t)
		cfg.provider.key = make([]byte, 32)
		if err := cfg.provider.save(old.Owner, providerCredential{AccessToken: "synthetic", Expires: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
		p := &podcastService{cfg: cfg, store: s, remote: &podcastRemote{endpoint: ready.URL, token: "synthetic", http: ready.Client()}}
		p.running.Store(true)
		cfg.canonicalAdmissions = tc.enabled
		cfg.canonicalConsentedOwners = nil
		if tc.consent {
			cfg.canonicalConsentedOwners = map[string]bool{old.Owner: true}
		}
		req := httptest.NewRequest("POST", "/v1/podcasts", strings.NewReader(fmt.Sprintf(`{"url":"https://example.invalid/%d.mp3","source_language":"de"}`, i)))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Transcript-Capability", tc.cap)
		w := httptest.NewRecorder()
		p.handle(w, req)
		if w.Code != 202 {
			t.Fatalf("case %d: %d %s", i, w.Code, w.Body.String())
		}
		var j podcastJob
		json.Unmarshal(w.Body.Bytes(), &j)
		if j.SegmentationVersion != tc.want {
			t.Fatalf("case %d policy %q", i, j.SegmentationVersion)
		}
		// Retained replay precedes readiness and never changes segmentation or reserves twice.
		p.running.Store(false)
		req = httptest.NewRequest("POST", "/v1/podcasts", strings.NewReader(fmt.Sprintf(`{"url":"https://example.invalid/%d.mp3","source_language":"de"}`, i)))
		req.Header.Set("Authorization", "Bearer "+token)
		w = httptest.NewRecorder()
		p.handle(w, req)
		var replay podcastJob
		json.Unmarshal(w.Body.Bytes(), &replay)
		if w.Code != 202 || replay.ID != j.ID || replay.SegmentationVersion != tc.want {
			t.Fatal("mixed-version replay changed identity", w.Code, w.Body.String())
		}
		p.running.Store(true)
	}
}

func TestIntegratedWhitespaceRawBoundaries(t *testing.T) {
	raw := []podcastSegment{{Text: ""}, {Start: 0, End: 1, Text: " \n", Speaker: "A"}, {Start: 1, End: 2, Text: "Hello. ", Speaker: "B"}, {Start: 5, End: 6, Text: "\n\t", Speaker: "C"}, {Start: 8, End: 9, Text: "😀 next.\n", Speaker: "D"}, {Text: ""}}
	j := podcastJob{ID: "white-boundaries", SegmentationVersion: canonicalVersion, Segments: raw}
	if err := canonicalizePodcast(&j); err != nil {
		t.Fatal(err)
	}
	if err := validateCanonicalSource(j); err != nil {
		t.Fatal(err)
	}
	if len(j.Segments) != 2 || j.Segments[0].Text != " \nHello. \n\t" || j.Segments[1].Text != "😀 next.\n" {
		t.Fatalf("whitespace boundary lost: %+v", j.Segments)
	}
	if !reflect.DeepEqual(j.RawSegments, raw) {
		t.Fatal("raw mutated")
	}
	for _, raw := range [][]podcastSegment{{{Start: 0, End: 1, Text: " \n\t"}}, {{Text: ""}}} {
		j := podcastJob{SegmentationVersion: canonicalVersion, Segments: raw}
		if err := canonicalizePodcast(&j); err == nil || j.SourceVersion != "" {
			t.Fatal("empty source published")
		}
	}
}

// Opt-in local native transport fixture; no worker loop or provider dispatch.
func TestIntegratedNativeCapabilityFixture(t *testing.T) {
	readyPath := os.Getenv("KM_INTEGRATED_WIRE_READY")
	if readyPath == "" {
		t.Skip("local native capability fixture only")
	}
	cfg, _, token, _, old := learningFixture(t)
	cfg.canonicalAdmissions = true
	cfg.canonicalConsentedOwners = map[string]bool{old.Owner: true}
	cfg.provider.key = make([]byte, 32)
	if err := cfg.provider.save(old.Owner, providerCredential{AccessToken: "synthetic", Expires: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	// Publish a synthetic whitespace-bearing canonical source through the real store and GET handler.
	source := old
	source.SegmentationVersion = canonicalVersion
	source.Segments = []podcastSegment{{Text: ""}, {Start: 0, End: 1, Text: " \n", Speaker: "A"}, {Start: 1, End: 2, Text: "Hello. ", Speaker: "B"}, {Start: 5, End: 6, Text: "\n\t", Speaker: "C"}, {Start: 8, End: 9, Text: "😀 next.\n", Speaker: "D"}, {Text: ""}}
	if err := canonicalizePodcast(&source); err != nil {
		t.Fatal(err)
	}
	if err := s.lock.locked(func() error {
		d, err := s.read()
		if err != nil {
			return err
		}
		for i := range d.Jobs {
			if d.Jobs[i].ID == source.ID {
				d.Jobs[i].podcastJob = source
			}
		}
		return s.write(d)
	}); err != nil {
		t.Fatal(err)
	}
	ready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"version":1,"ready":true,"capacity":1}`))
	}))
	defer ready.Close()
	p := &podcastService{cfg: cfg, store: s, remote: &podcastRemote{endpoint: ready.URL, token: "synthetic", http: ready.Client()}}
	p.running.Store(true)
	stop := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__fixture/stop" {
			select {
			case stop <- struct{}{}:
			default:
			}
			return
		}
		p.handle(w, r)
	}))
	defer srv.Close()
	data, _ := json.Marshal(map[string]string{"url": srv.URL, "token": token, "whitespace_id": old.ID})
	if err := os.WriteFile(readyPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stop:
	case <-time.After(2 * time.Minute):
		t.Fatal("native fixture timeout")
	}
	jobs, err := s.list(old.Owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 3 {
		t.Fatalf("unexpected dispatch/admissions %d", len(jobs))
	}
	for _, j := range jobs {
		if j.ID != old.ID && (j.Attempts != 0 || j.State != "queued") {
			t.Fatal("fixture dispatched", j)
		}
	}
}

func TestIntegratedRejectWhitespaceProviderItem(t *testing.T) {
	if _, err := podcastTranslationBatches([]podcastSegment{{Text: " \n\t"}}); err == nil {
		t.Fatal("whitespace-only provider item accepted")
	}
}

func TestIntegratedConcurrentAnnotationsRestart(t *testing.T) {
	cfg, h, token, _, old := learningFixture(t)
	s, _ := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	_, err := s.episode(old.Owner, "https://example.invalid/concurrent.mp3", "de", "", "", "", time.Now(), false, func() error { return nil }, true)
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.claim(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "First."}, {Start: 2, End: 3, Text: "Second."}}
	if err = canonicalizePodcast(&j); err != nil {
		t.Fatal(err)
	}
	if err = s.update(j); err != nil {
		t.Fatal(err)
	}
	routes := []string{"/v1/learning/episodes/" + j.ID + "/transcript-units/" + transcriptUnits(j)[0].ID, "/v1/learning/episodes/" + j.ID + "/transcript-units/" + transcriptUnits(j)[1].ID, "/v1/learning/episodes/" + old.ID + "/passages/0"}
	done := make(chan int, len(routes))
	for _, route := range routes {
		go func(route string) { done <- authCall(h, "PUT", route, `{"favorite":true}`, token).Code }(route)
	}
	for range routes {
		if code := <-done; code != 200 {
			t.Fatal("concurrent write", code)
		}
	}
	cfg2 := &serverConfig{authPath: cfg.authPath, historyPath: cfg.historyPath}
	restarted, err := newHandler(cfg2)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		id   string
		want int
	}{{j.ID, 2}, {old.ID, 1}} {
		groups := readGroups(t, restarted, token, row.id)
		if len(groups.FavoriteSegmentIDs) != row.want {
			t.Fatal("restart lost marks", row.id, groups)
		}
	}
	// An old writer cannot mutate canonical index zero even after another device refreshes.
	w := authCall(restarted, "PUT", "/v1/learning/episodes/"+j.ID+"/passages/0", `{"favorite":false}`, token)
	if w.Code != 409 {
		t.Fatal("unversioned cross-client mutation accepted", w.Code)
	}
	if got := readGroups(t, restarted, token, j.ID); len(got.FavoriteSegmentIDs) != 2 {
		t.Fatal("failed old write changed marks")
	}
}

// Characterization of the parsed HTTP boundary: Go strips framing OWS.
// This must use TCP rather than injecting unparsed strings into Header.
func TestIntegratedCapabilityExactAndOwnerBound(t *testing.T) {
	for _, tc := range []struct {
		name, owner, headers     string
		enabled, consented, want bool
	}{
		{"exact", "owner", "X-Transcript-Capability: canonical-v1\r\n", true, true, true},
		{"framing-spaces", "owner", "X-Transcript-Capability:  canonical-v1  \r\n", true, true, true},
		{"framing-tabs", "owner", "X-Transcript-Capability:\tcanonical-v1\t\r\n", true, true, true},
		{"framing-mixed", "owner", "X-Transcript-Capability: \tcanonical-v1\t \r\n", true, true, true},
		{"header-name-case", "owner", "x-transcript-capability: canonical-v1\r\n", true, true, true},
		{"default-off", "owner", "X-Transcript-Capability: canonical-v1\r\n", false, true, false},
		{"no-consent", "owner", "X-Transcript-Capability: canonical-v1\r\n", true, false, false},
		{"foreign-owner", "intruder", "X-Transcript-Capability: canonical-v1\r\n", true, true, false},
		{"wildcard-not-consent", "*", "X-Transcript-Capability: canonical-v1\r\n", true, true, false},
		{"missing", "owner", "", true, true, false},
		{"empty", "owner", "X-Transcript-Capability: \t\r\n", true, true, false},
		{"duplicate", "owner", "X-Transcript-Capability: canonical-v1\r\nX-Transcript-Capability: canonical-v1\r\n", true, true, false},
		{"duplicate-name-case", "owner", "X-Transcript-Capability: canonical-v1\r\nx-transcript-capability: canonical-v1\r\n", true, true, false},
		{"duplicate-empty", "owner", "X-Transcript-Capability: canonical-v1\r\nX-Transcript-Capability:\r\n", true, true, false},
		{"token-case", "owner", "X-Transcript-Capability: CANONICAL-V1\r\n", true, true, false},
		{"unknown", "owner", "X-Transcript-Capability: canonical-v2\r\n", true, true, false},
		{"comma-same", "owner", "X-Transcript-Capability: canonical-v1, canonical-v1\r\n", true, true, false},
		{"comma-unknown", "owner", "X-Transcript-Capability: canonical-v1, canonical-v2\r\n", true, true, false},
		{"internal-space", "owner", "X-Transcript-Capability: canonical -v1\r\n", true, true, false},
		{"internal-tab", "owner", "X-Transcript-Capability: canonical\t-v1\r\n", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owners := ""
			if tc.consented {
				owners = " owner, *, other "
			}
			cfg := &serverConfig{canonicalAdmissions: tc.enabled, canonicalConsentedOwners: canonicalOwnerConsent(owners)}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if cfg.canonicalAdmission(tc.owner, r) {
					w.WriteHeader(http.StatusNoContent)
				} else {
					w.WriteHeader(http.StatusForbidden)
				}
			}))
			defer server.Close()
			conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err = conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err = fmt.Fprintf(conn, "POST /v1/podcasts HTTP/1.1\r\nHost: localhost\r\nContent-Length: 0\r\nConnection: close\r\n%s\r\n", tc.headers); err != nil {
				t.Fatal(err)
			}
			response, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if got := response.StatusCode == http.StatusNoContent; got != tc.want {
				t.Fatalf("admitted=%v want=%v status=%d", got, tc.want, response.StatusCode)
			}
		})
	}
}

func TestIntegratedRawWhitespaceStream(t *testing.T) {
	for _, canonical := range []bool{false, true} {
		j := podcastJob{ID: "stream", SourceLanguage: "de", Resume: &podcastResume{Bytes: 1}}
		if canonical {
			j.SegmentationVersion = canonicalVersion
		}
		path := filepath.Join(t.TempDir(), "audio")
		if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		raw := []podcastSegment{{Start: 0, End: 1, Text: ""}, {Start: 1, End: 2, Text: " \n", Speaker: "A"}, {Start: 2, End: 3, Text: "Hello. ", Speaker: "B"}, {Start: 3, End: 4, Text: "\t", Speaker: "C"}}
		checkpoint, _ := json.Marshal(map[string]any{"type": "checkpoint", "chunk_index": 0, "end_seconds": 10, "segments": raw})
		wire := string(checkpoint) + "\n" + `{"type":"complete","duration_seconds":10,"language":"de"}` + "\n"
		remote := &podcastRemote{endpoint: "http://synthetic.invalid", token: "synthetic", http: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/x-ndjson"}}, Body: io.NopCloser(strings.NewReader(wire))}, nil
		})}}
		err := remote.transcribeResumable(context.Background(), path, &j, func() error { return nil })
		if !canonical {
			if err == nil {
				t.Fatal("legacy raw acceptance changed")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(j.Segments, raw) {
			t.Fatal("stream changed raw bytes")
		}
		if err = canonicalizePodcast(&j); err != nil {
			t.Fatal(err)
		}
		if err = validateCanonicalSource(j); err != nil {
			t.Fatal(err)
		}
		if len(j.Segments) != 1 || j.Segments[0].Text != " \nHello. \t" {
			t.Fatal("stream provenance/whitespace lost", j.Segments)
		}
	}
}
