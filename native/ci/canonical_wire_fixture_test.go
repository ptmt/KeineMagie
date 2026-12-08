// Native-owned Go overlay; production tracked files are never changed.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNativeCanonicalWireFixture(t *testing.T) {
	root := os.Getenv("KM_CANONICAL_WIRE_DIR")
	if root == "" {
		t.Fatal("fixture directory required")
	}
	cfg, h, token, _, j := learningFixture(t)
	store, e := openPodcastStore(filepath.Join(filepath.Dir(cfg.historyPath), "podcasts", "jobs.json"))
	if e != nil {
		t.Fatal(e)
	}
	save := func() {
		t.Helper()
		if e := store.lock.locked(func() error {
			d, e := store.read()
			if e != nil {
				return e
			}
			for i := range d.Jobs {
				if d.Jobs[i].ID == j.ID {
					d.Jobs[i].podcastJob = j
				}
			}
			return store.write(d)
		}); e != nil {
			t.Fatal(e)
		}
	}
	dump := func(name string, value any) {
		b, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(root, name+".json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	read := func(name string) {
		w := authCall(h, "GET", "/v1/podcasts/"+j.ID, "", token)
		if w.Code != 200 {
			t.Fatalf("GET %d %s", w.Code, w.Body)
		}
		if e := os.WriteFile(filepath.Join(root, name+".json"), w.Body.Bytes(), 0600); e != nil {
			t.Fatal(e)
		}
	}
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Echo", Translation: "Один"}, {Start: 1, End: 2, Text: "Echo.", Translation: "Два"}}
	save()
	read("legacy")
	j.SegmentationVersion = "canonical-v1"
	save()
	read("protected-checkpoint")
	j.SegmentationVersion = ""
	save()
	starGroup(t, h, token, j.ID, 1, true)
	dump("mixed", readGroups(t, h, token, j.ID))
	units := transcriptUnits(j)
	route := "/v1/learning/episodes/" + j.ID + "/transcript-units/" + units[0].ID
	w := authCall(h, "PUT", route, `{"favorite":true}`, token)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	dump("marked", readGroups(t, h, token, j.ID))
	read("reload")
	j.SegmentationVersion = "canonical-v1"
	j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Dr."}, {Start: 1, End: 2, Text: "Ada sieht 😀 é."}, {Start: 2, End: 3, Text: "Weiter geht es."}}
	save()
	read("raw")
	if e := canonicalizePodcast(&j); e != nil {
		t.Fatal(e)
	}
	j.Segments[0].Translation = "Первый точный перевод"
	j.Segments[1].Translation = "Второй точный перевод"
	save()
	read("canonical")
	if _, e := store.saveSubscription(j.Owner, "", podcastDiscovery{URL: "https://example.com/feed", Title: "Canonical subscription", Episodes: []podcastEpisode{{ID: "canonical-episode", Title: "Montag ist frei", URL: j.URL}}}, time.Now()); e != nil {
		t.Fatal(e)
	}
	subscription := authCall(h, "GET", "/v1/podcasts/subscriptions", "", token)
	if subscription.Code != 200 {
		t.Fatalf("subscriptions %d %s", subscription.Code, subscription.Body)
	}
	if e := os.WriteFile(filepath.Join(root, "subscriptions.json"), subscription.Body.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	old := j
	old.Segments = append([]podcastSegment(nil), j.Segments...)
	old.SourceVersion = ""
	old.SegmentationVersion = ""
	old.RawSegments = nil
	old.TranscriptUnits = nil
	for i := range old.Segments {
		old.Segments[i].CanonicalID = ""
		old.Segments[i].Provenance = nil
	}
	dump("old-server", old)
	// Reuse actual production transaction fault/replay regression coverage.
	TestTranscriptUnitAtomicMarks(t)
	TestTranscriptUnitAtomicFailureAndExistingAnchors(t)
	TestCanonicalRawAnnotationsBlockedBeforePublication(t)
	TestCanonicalLegacyWriteRoutesRequireSourceVersion(t)
	TestTranscriptExactUTF16QuoteOccurrence(t)
	if os.Getenv("KM_CANONICAL_UI_FIXTURE") == "1" {
		j.Title = "Montag ist frei"
		save()
		canonical := j
		var mu sync.Mutex
		failNext := false
		requests := []string{}
		transport := []map[string]any{}
		// Synthetic readiness only; no worker loop or provider endpoint exists.
		ready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`{"version":1,"ready":true,"capacity":1}`))
		}))
		defer ready.Close()
		cfg.canonicalAdmissions = true
		cfg.canonicalConsentedOwners = map[string]bool{j.Owner: true}
		cfg.provider.key = make([]byte, 32)
		if e := cfg.provider.save(j.Owner, providerCredential{AccessToken: "synthetic", Expires: time.Now().Add(time.Hour)}); e != nil {
			t.Fatal(e)
		}
		service := &podcastService{cfg: cfg, store: store, remote: &podcastRemote{endpoint: ready.URL, token: "synthetic", http: ready.Client()}}
		service.running.Store(true)
		done := make(chan struct{})
		listener, e := net.Listen("tcp", "127.0.0.1:18881")
		if e != nil {
			t.Fatal(e)
		}
		fixture := &http.Server{}
		fixture.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			reply := func(value any) { w.Header().Set("Content-Type", "application/json"); json.NewEncoder(w).Encode(value) }
			switch r.URL.Path {
			case "/_fixture/stop":
				reply(map[string]bool{"ok": true})
				close(done)
				return
			case "/_fixture/fail-read":
				failNext = true
				reply(map[string]bool{"ok": true})
				return
			case "/_fixture/state":
				jobs, err := store.list(j.Owner)
				if err != nil {
					t.Error(err)
				}
				queued, attempts := 0, 0
				for _, job := range jobs {
					if job.State == "queued" && job.SegmentationVersion == canonicalVersion {
						queued++
					}
					if job.ID != canonical.ID {
						attempts += job.Attempts
					}
				}
				reply(map[string]any{"requests": requests, "marks": readGroups(t, h, token, j.ID), "transport": transport, "owner": j.Owner, "source_version": j.SourceVersion, "queued_canonical": queued, "dispatch_attempts": attempts})
				return
			case "/_fixture/whitespace":
				requests = nil
				transport = nil
				j = canonical
				j.SourceVersion = ""
				j.TranscriptUnits = nil
				j.RawSegments = nil
				j.Segments = []podcastSegment{{Text: ""}, {Start: 0, End: 1, Text: " \n", Speaker: "A"}, {Start: 1, End: 2, Text: "Hello. ", Speaker: "B"}, {Start: 5, End: 6, Text: "\n\t", Speaker: "C"}, {Start: 8, End: 9, Text: "😀 next.\n", Speaker: "D"}, {Text: ""}}
				if err := canonicalizePodcast(&j); err != nil {
					t.Error(err)
					http.Error(w, "fixture", 500)
					return
				}
				j.Segments[0].Translation = "Whitespace provenance translation"
				save()
				reply(map[string]bool{"ok": true})
				return
			case "/_fixture/long-legacy", "/_fixture/long-canonical":
				requests = nil
				transport = nil
				j = canonical
				j.SourceVersion = ""
				j.SegmentationVersion = ""
				j.RawSegments = nil
				j.TranscriptUnits = nil
				j.Segments = make([]podcastSegment, 120)
				for i := range j.Segments {
					j.Segments[i] = podcastSegment{Start: float64(i * 10), End: float64(i*10 + 8), Text: fmt.Sprintf("Synthetic reader sentence %d.", i), Translation: fmt.Sprintf("Синтетический перевод %d.", i)}
				}
				if strings.HasSuffix(r.URL.Path, "long-canonical") {
					j.SegmentationVersion = canonicalVersion
					for i := range j.Segments {
						j.Segments[i].Translation = ""
					}
					if err := canonicalizePodcast(&j); err != nil {
						t.Error(err)
						http.Error(w, "fixture", 500)
						return
					}
					if j.SourceVersion == "" || len(j.Segments) != 120 {
						t.Error("long canonical fixture did not publish 120 canonical sentences")
						http.Error(w, "fixture", 500)
						return
					}
					for i := range j.Segments {
						j.Segments[i].Translation = fmt.Sprintf("Синтетический перевод %d.", i)
					}
				}
				save()
				reply(map[string]bool{"ok": true})
				return
			case "/_fixture/canonical":
				j = canonical
				save()
				reply(map[string]bool{"ok": true})
				return
			case "/_fixture/legacy":
				requests = nil
				cfg.learningStore(j.Owner).transaction(func(d *learningData) error {
					kept := []learningPassage{}
					for _, p := range d.Passages {
						if p.JobID != j.ID {
							kept = append(kept, p)
						}
					}
					d.Passages = kept
					return nil
				}, true)
				j = canonical
				j.SourceVersion = ""
				j.SegmentationVersion = ""
				j.RawSegments = nil
				j.Segments = []podcastSegment{{Start: 0, End: 1, Text: "Echo", Translation: "Один"}, {Start: 1, End: 2, Text: "Echo Echo.", Translation: "Два"}}
				save()
				starGroup(t, h, token, j.ID, 1, true)
				reply(map[string]bool{"ok": true})
				return
			case "/v1/auth/session":
				reply(map[string]any{"user": map[string]string{"id": j.Owner}, "expires_at": "2099-12-01T00:00:00Z"})
				return
			}
			if r.Method != "GET" && !(r.Method == "POST" && r.URL.Path == "/v1/podcasts") && !(r.Method == "PUT" && strings.Contains(r.URL.Path, "/transcript-units/")) && !(r.Method == "POST" && r.URL.Path == "/v1/learning/vocabulary") {
				http.Error(w, "fixture disallows generation", 403)
				return
			}
			requests = append(requests, r.Method+" "+r.URL.Path)
			if r.Method != "GET" {
				data, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
					http.Error(w, "fixture", 500)
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(data))
				var body map[string]any
				if err := json.Unmarshal(data, &body); err != nil {
					t.Error(err)
				}
				transport = append(transport, map[string]any{"method": r.Method, "path": r.URL.Path, "body": body, "owner": r.Header.Get("X-Passage-Owner"), "capability": r.Header.Get("X-Transcript-Capability")})
			}
			if failNext && r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/passage-groups") {
				failNext = false
				http.Error(w, "synthetic failed readback", 503)
				return
			}
			r.Header.Set("Authorization", "Bearer "+token)
			if r.URL.Path == "/v1/podcasts" {
				service.handle(w, r)
			} else {
				h.ServeHTTP(w, r)
			}
		})
		go fixture.Serve(listener)
		fmt.Println("CANONICAL_UI_READY")
		<-done
		fixture.Close()
	}

}
