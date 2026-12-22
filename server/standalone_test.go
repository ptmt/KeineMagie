package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func standaloneFixture(t *testing.T, data string) string {
	t.Helper()
	auth, err := openAuthStore(filepath.Join(data, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, s, err := auth.create("synthetic", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	d := podcastData{Jobs: []podcastStoredJob{doubleUnknown(t, s.UserID, 1009)}, Budgets: map[string]podcastBudget{sessionHash(s.UserID): {Day: "2026-01-01", Attempts: 2}}}
	for i := 1; i < 8; i++ {
		d.Jobs = append(d.Jobs, podcastStoredJob{Owner: s.UserID, podcastJob: podcastJob{ID: fmt.Sprint(i), State: "completed", Segments: []podcastSegment{{Start: 0, End: 1, Text: "Hallo", Translation: "Hello"}}}})
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(data, "podcasts"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(data, "podcasts/jobs.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	provider := providerService{dir: filepath.Join(data, "providers")}
	release, err := provider.beginTranslation(s.UserID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	release()
	return s.UserID
}

func standaloneEnv(t *testing.T, data, owner string) {
	t.Helper()
	for k, v := range map[string]string{
		"KEINEMAGIE_STANDALONE":              "1",
		"KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN":  "",
		"PODCAST_CANONICAL_ADMISSIONS":       "1",
		"PODCAST_CANONICAL_CONSENTED_OWNERS": owner,
		"AUTH_PATH":                          filepath.Join(data, "auth.json"),
		"HISTORY_PATH":                       filepath.Join(data, "history.json"),
		"TTS_CACHE_DIR":                      filepath.Join(data, "cache"),
		"PODCAST_WORKER_URL":                 "",
		"PROVIDER_KEY_FILE":                  "",
		"HOST":                               "127.0.0.1",
		"PORT":                               "0",
	} {
		t.Setenv(k, v)
	}
}
func standaloneStop(t *testing.T) error {
	t.Helper()
	cfg, e := loadConfig()
	if e != nil {
		return e
	}
	signals := make(chan os.Signal, 1)
	signals <- syscall.SIGTERM
	if e = runServer(cfg, signals); e != nil {
		return e
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Transcript-Capability", canonicalVersion)
	if cfg.forwardGeneration != "" || !cfg.canonicalAdmission(os.Getenv("PODCAST_CANONICAL_CONSENTED_OWNERS"), r) || cfg.canonicalAdmission("other", r) {
		t.Fatal("wrong admission policy")
	}
	return nil
}
func TestStandaloneImportAndCleanRestart(t *testing.T) {
	data := t.TempDir()
	standaloneEnv(t, data, standaloneFixture(t, data))
	read := func(name string) []byte {
		b, e := os.ReadFile(filepath.Join(data, name))
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	quota := filepath.Join("providers", "quotas", sessionHash(os.Getenv("PODCAST_CANONICAL_CONSENTED_OWNERS"))+".json")
	a, j, q := read("auth.json"), read("podcasts/jobs.json"), read(quota)
	for range 2 {
		if e := standaloneStop(t); e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(q, read(quota)) || !bytes.Equal(a, read("auth.json")) || !bytes.Equal(j, read("podcasts/jobs.json")) {
			t.Fatal("import changed")
		}
	}
}

func TestStandaloneEmpty(t *testing.T) {
	standaloneEnv(t, t.TempDir(), "")
	t.Setenv("PODCAST_CANONICAL_ADMISSIONS", "0")
	for range 2 {
		cfg, err := loadConfig()
		if err != nil {
			t.Fatal(err)
		}
		signals := make(chan os.Signal, 1)
		signals <- syscall.SIGTERM
		if err = runServer(cfg, signals); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStandaloneRefusals(t *testing.T) {
	for _, kind := range []string{"old-empty", "old-complete", "crashed", "managed", "missing-ack", "mixed", "locked", "wrong-owner", "queued", "intent", "bad-flag"} {
		t.Run(kind, func(t *testing.T) {
			data := t.TempDir()
			standaloneEnv(t, data, standaloneFixture(t, data))
			root := filepath.Join(data, "lifecycle")
			must := func(e error) {
				if e != nil {
					t.Fatal(e)
				}
			}
			switch kind {
			case "crashed":
				cfg, e := loadConfig()
				must(e)
				p, e := openStandalone(cfg, root)
				must(e)
				p.close()
			case "old-empty":
				must(os.Mkdir(root, 0700))
			case "old-complete":
				p, e := openDrainProtocol(root)
				must(e)
				must(p.markMaintenance())
				must(p.write("complete.json", "complete"))
				p.close()
			case "wrong-owner":
				t.Setenv("PODCAST_CANONICAL_CONSENTED_OWNERS", "wrong")
			case "queued":
				path := filepath.Join(data, "podcasts/jobs.json")
				raw, e := os.ReadFile(path)
				must(e)
				must(os.WriteFile(path, bytes.ReplaceAll(raw, []byte(`"state":"completed"`), []byte(`"state":"queued"`)), 0600))
			case "intent":
				t.Setenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN", testForwardKey)
			case "bad-flag":
				t.Setenv("KEINEMAGIE_STANDALONE", "yes")
			default:
				must(standaloneStop(t))
				switch kind {
				case "managed":
					must(os.WriteFile(filepath.Join(root, "held.json"), nil, 0600))
				case "missing-ack":
					must(os.Remove(filepath.Join(root, "complete.json")))
				case "mixed":
					must(os.WriteFile(filepath.Join(root, "complete.json"), []byte(`{}`), 0600))
				case "locked":
					p, e := lockForwardProtocol(root)
					must(e)
					defer p.close()
				}
			}
			if standaloneStop(t) == nil {
				t.Fatal("unsafe launch")
			}
		})
	}
}
func TestStandaloneSealedQueue(t *testing.T) {
	data := t.TempDir()
	owner := standaloneFixture(t, data)
	standaloneEnv(t, data, owner)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := loadConfig()
	must(err)
	root := filepath.Join(data, "lifecycle")
	proc, err := openStandalone(cfg, root)
	must(err)
	path := filepath.Join(data, "podcasts/jobs.json")
	store, err := openPodcastStore(path)
	must(err)
	d, err := store.read()
	must(err)
	saved := &d.Jobs[2]
	saved.RecoveryPolicy, saved.Attempts = 2, 1
	saved.Journal = &translationJournal{Generation: "gen", Attempts: []translationAttempt{{Positions: []int{0}, Outcome: "saved", Action: "import", ModelHash: learningDigest("m")}}}
	saved.Journal.Seal = saved.Journal.digest(storedPodcast(*saved))
	must(store.write(d))
	now := time.Now()
	first, err := store.episode(owner, "https://example.invalid/new.mp3", "de", "", "", "", now, false, func() error { return nil }, true)
	must(err)
	_, err = store.create(owner, "https://example.invalid/next.mp3", "ru", now)
	must(err)
	before, err := os.ReadFile(path)
	must(err)
	must(proc.markMaintenance())
	must(proc.write("complete.json", "complete"))
	must(proc.write(standaloneReceipt, "standalone-stop"))
	proc.close()
	if _, err = restartFile(path, "podcasts/jobs.json", map[string]bool{owner: true}); err == nil {
		t.Fatal("managed replacement admitted queue")
	}
	freshRoot := filepath.Join(data, "other-lifecycle")
	for _, kind := range []string{"fresh", "unsealed"} {
		if p, e := openStandalone(cfg, freshRoot); e == nil {
			p.close()
			t.Fatalf("accepted %s queue", kind)
		}
	}
	must(os.WriteFile(path, bytes.Replace(before, []byte(`"state":"queued"`), []byte(`"State":"queued"`), 1), 0600))
	if p, e := openStandalone(cfg, root); e == nil {
		p.close()
		t.Fatal("accepted wire alias")
	}
	for name, mutate := range map[string]func(*podcastData, *podcastStoredJob){
		"journal":     func(d *podcastData, _ *podcastStoredJob) { d.Jobs[2].Journal.Seal = "invalid" },
		"claim":       func(_ *podcastData, j *podcastStoredJob) { j.Claim = "stale" },
		"lease":       func(_ *podcastData, j *podcastStoredJob) { j.Lease = now.Add(-time.Hour) },
		"attempt":     func(_ *podcastData, j *podcastStoredJob) { j.Attempts = 1 },
		"resume":      func(_ *podcastData, j *podcastStoredJob) { j.ResumePending = true },
		"translation": func(_ *podcastData, j *podcastStoredJob) { j.TranslationPending = true },
		"summary": func(_ *podcastData, j *podcastStoredJob) {
			j.SummaryWork = &podcastSummaryWork{Attempted: true, Steps: []learningResult{}}
		},
		"owner": func(d *podcastData, j *podcastStoredJob) {
			j.Owner = "unknown"
			d.Budgets[sessionHash(j.Owner)] = d.Budgets[sessionHash(owner)]
		},
		"twin": func(d *podcastData, j *podcastStoredJob) {
			d.Jobs[1].URL = j.URL
			d.Jobs[1].SourceLanguage = j.SourceLanguage
		},
		"budget": func(d *podcastData, j *podcastStoredJob) {
			d.Budgets[sessionHash(owner)] = podcastBudget{Day: now.UTC().Format(time.DateOnly), Attempts: 1}
		},
	} {
		var d podcastData
		must(json.Unmarshal(before, &d))
		mutate(&d, &d.Jobs[len(d.Jobs)-2])
		raw, err := json.Marshal(d)
		must(err)
		must(os.WriteFile(path, raw, 0600))
		if p, e := openStandalone(cfg, root); e == nil {
			p.close()
			t.Fatalf("accepted %s", name)
		}
		after, err := os.ReadFile(path)
		must(err)
		if !bytes.Equal(raw, after) {
			t.Fatalf("changed %s", name)
		}
	}
	must(os.WriteFile(path, before, 0600))
	for range 2 {
		must(standaloneStop(t))
		must(store.recoverInterrupted(time.Now()))
		after, err := os.ReadFile(path)
		must(err)
		if !bytes.Equal(before, after) {
			t.Fatal("restart changed queue, journal or budgets")
		}
	}
	claimed, err := store.claim(time.Now())
	must(err)
	if claimed.ID != first.ID || claimed.Attempts != 1 || claimed.Claim == "" {
		t.Fatal("lost FIFO or first claim")
	}
	if standaloneStop(t) == nil {
		t.Fatal("accepted active claim")
	}
}
