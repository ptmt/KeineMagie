package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Real auth, stores, playback, assessment and HTTP. Only cached PCM and the
// outbound inference adapter are synthetic. Never loads production credentials.
func TestNativeActiveReaderFixture(t *testing.T) {
	dir := os.Getenv("DICTATION_NATIVE_INTEGRATION")
	if dir == "" {
		t.Skip("explicit local native fixture only")
	}
	f := newAssessmentFixture(t)
	// Same authenticated owner and real stores/handlers for both features.
	store, e := openPodcastStore(filepath.Join(filepath.Dir(f.cfg.historyPath), "podcasts", "jobs.json"))
	if e != nil {
		t.Fatal(e)
	}
	j, e := store.create(f.owner, "https://example.invalid/synthetic-reader.mp3", "de", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	j, e = store.claim(time.Now())
	if e != nil {
		t.Fatal(e)
	}
	var mu sync.Mutex
	var commands []map[string]any
	var requests []string
	family := ""
	seed := func(kind string) {
		j.Title = "Synthetic active reader"
		j.State = "completed"
		j.SourceVersion = ""
		j.SegmentationVersion = ""
		j.RawSegments = nil
		j.TranscriptUnits = nil
		j.Segments = make([]podcastSegment, 120)
		for i := range j.Segments {
			j.Segments[i] = podcastSegment{Start: float64(i * 10), End: float64(i*10 + 8), Text: fmt.Sprintf("Synthetic reader sentence %d.", i)}
		}
		if kind == "canonical" {
			j.SegmentationVersion = canonicalVersion
			if err := canonicalizePodcast(&j); err != nil {
				t.Fatal(err)
			}
			if j.SourceVersion == "" || len(j.Segments) != 120 {
				t.Fatal("canonical source publication missing")
			}
		}
		for i := range j.Segments {
			j.Segments[i].Translation = fmt.Sprintf("Синтетический перевод %d.", i)
		}
		// Fixture reseeding replaces stored synthetic source under the real lock;
		// store.update requires a live worker claim and is not a reseed API.
		if err := store.lock.locked(func() error {
			d, err := store.read()
			if err != nil {
				return err
			}
			for i := range d.Jobs {
				if d.Jobs[i].ID == j.ID {
					d.Jobs[i].podcastJob = j
				}
			}
			return store.write(d)
		}); err != nil {
			t.Error(err)
		}
		if err := f.cfg.learningStore(f.owner).transaction(func(d *learningData) error {
			kept := []learningPassage{}
			for _, p := range d.Passages {
				if p.JobID != j.ID {
					kept = append(kept, p)
				}
			}
			d.Passages = kept
			return nil
		}, true); err != nil {
			t.Error(err)
		}
		family = kind
	}
	seed("legacy")
	defer func() {
		if f.calls.Load() != 0 {
			t.Errorf("unexpected provider calls: %d", f.calls.Load())
		}
	}()
	f.reply = func(r *http.Request) (string, error) {
		var body struct {
			Input []struct {
				Content string `json:"content"`
			} `json:"input"`
		}
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			return "", e
		}
		if len(body.Input) != 1 {
			return "", errors.New("synthetic input shape")
		}
		var input struct {
			Answer    string             `json:"answer"`
			Alignment dictationAlignment `json:"alignment"`
		}
		if e := json.Unmarshal([]byte(body.Input[0].Content), &input); e != nil {
			return "", e
		}
		delay := 3 * time.Second
		// UI scrolling must observe a genuine pending response before completion.
		// Keep the HTTP-only fixture fast unless the UI runner opts into delay.
		if strings.Contains(input.Answer, "Cancel") || os.Getenv("DICTATION_NATIVE_INTEGRATION_SLOW_PROVIDER") == "1" {
			delay = 8 * time.Second
		}
		select {
		case <-r.Context().Done():
			return "", r.Context().Err()
		case <-time.After(delay):
		}
		if strings.Contains(input.Answer, "Fehler") {
			return "", errors.New("synthetic inference failure")
		}
		result := dictationAssessmentResult{Notes: []dictationAssessmentNote{}}
		for _, s := range input.Alignment.Spans {
			if s.Kind != "equal" && s.Kind != "unattempted" {
				result.Notes = append(result.Notes, dictationAssessmentNote{s.ID, "grammar", s.Original, s.Written, "Synthetic explanation for native testing. The source remains unchanged."})
				break
			}
		}
		b, _ := json.Marshal(result)
		return accountTranslationSSE(string(b), true, "response.completed"), nil
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		reply := func(value any) { w.Header().Set("Content-Type", "application/json"); json.NewEncoder(w).Encode(value) }
		switch r.URL.Path {
		case "/_fixture/legacy", "/_fixture/canonical":
			seed(strings.TrimPrefix(r.URL.Path, "/_fixture/"))
			reply(map[string]any{"owner": f.owner, "source_version": j.SourceVersion})
			return
		case "/_fixture/state":
			reply(map[string]any{"owner": f.owner, "family": family, "source_version": j.SourceVersion, "job_id": j.ID, "provider_calls": f.calls.Load(), "commands": commands, "requests": requests, "marks": readGroups(t, f.h, f.token, j.ID)})
			return
		}
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/playback") {
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				http.Error(w, "fixture body", 500)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
			var command map[string]any
			if err := json.Unmarshal(data, &command); err != nil {
				t.Error(err)
			}
			commands = append(commands, command)
		}
		bits := strings.Split(strings.TrimPrefix(r.URL.Path, "/v1/learning/dictations/"), "/")
		if r.Method == "POST" && len(bits) == 3 && bits[1] == "audio" {
			session, e := f.cfg.auth.store.lookup(bearerSession(r), time.Now())
			asset, ae := strconv.Atoi(bits[2])
			if e == nil && ae == nil {
				e = f.cfg.dictationTransaction(session.UserID, false, func(d *dictationData) error {
					v := dictationFind(d, bits[0])
					if v == nil {
						return errDictationMissing
					}
					for _, p := range v.Plan {
						if p.Asset == asset {
							path := dictationAssetPath(f.cfg.dictationRoot(session.UserID), v.ID, asset)
							if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
								return e
							}
							wav := playbackSilentWAV()
							if strings.HasPrefix(v.Title, "Global") {
								wav = append(wav, make([]byte, 599*16000)...)
								binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
								binary.LittleEndian.PutUint32(wav[40:], uint32(len(wav)-44))
							}
							if strings.HasPrefix(v.Title, "Timeline") {
								wav = append(wav, make([]byte, 4*16000)...)
								binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
								binary.LittleEndian.PutUint32(wav[40:], uint32(len(wav)-44))
							}
							return os.WriteFile(path, wav, 0600)
						}
					}
					return errDictationMissing
				})
				if e != nil {
					http.Error(w, "synthetic media unavailable", 404)
					return
				}
			}
		}
		f.h.ServeHTTP(w, r)
	})
	address := os.Getenv("DICTATION_NATIVE_INTEGRATION_ADDR")
	if address == "" {
		address = "127.0.0.1:0"
	}
	listener, e := net.Listen("tcp", address)
	if e != nil {
		t.Fatal(e)
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	defer srv.Close()
	go func() { _ = srv.Serve(listener) }()
	if e = os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(map[string]string{"url": "http://" + listener.Addr().String(), "native": f.token, "owner": f.owner, "store": filepath.Dir(f.cfg.historyPath)})
	if e = os.WriteFile(filepath.Join(dir, "fixture.json"), b, 0600); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(45 * time.Minute)
	for time.Now().Before(deadline) {
		if _, e = os.Stat(filepath.Join(dir, "done")); e == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("native fixture lifetime exceeded")
}
