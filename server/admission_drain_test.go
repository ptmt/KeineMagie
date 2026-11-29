package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestDrainFenceWaitsForAdmittedWork(t *testing.T) {
	l := newAdmissionLifecycle()
	release, ok := l.admit()
	if !ok {
		t.Fatal("initial admission refused")
	}
	l.fence()
	if _, ok := l.admit(); ok {
		t.Fatal("admitted work after fence")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(l.wait(ctx), context.Canceled) {
		t.Fatal("acknowledged while work active")
	}
	release()
	if err := l.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := l.admit(); ok {
		t.Fatal("drain reopened admission")
	}
}

func TestDrainFenceWrapsAllHTTP(t *testing.T) {
	cfg := &serverConfig{historyPath: filepath.Join(t.TempDir(), "history.json"), lifecycle: newAdmissionLifecycle()}
	h, err := newHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.lifecycle.fence()
	defer cfg.lifecycle.wait(context.Background())
	for _, path := range []string{"/health", "/", "/v1/auth/apple/challenge", "/v1/web/session", "/v1/provider/bootstrap/complete", "/tts", "/v1/translations", "/v1/podcasts", "/v1/learning/coach", "/unknown"} {
		for _, method := range []string{"GET", "POST", "OPTIONS"} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != http.StatusServiceUnavailable || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s %s: %d", method, path, w.Code)
			}
		}
	}
}

func TestDrainHTTPDoesNotCancelAdmittedContext(t *testing.T) {
	l := newAdmissionLifecycle()
	entered, settle, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	h := l.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-settle
		if r.Context().Err() != nil {
			t.Error("maintenance canceled paid work")
		}
		w.WriteHeader(201)
	}))
	go func() {
		defer close(done)
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/paid", nil))
	}()
	<-entered
	l.fence()
	select {
	case <-l.idle:
		t.Fatal("completion while handler active")
	default:
	}
	close(settle)
	<-done
	if err := l.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestDrainJoinsWorkerAndRejectsNestedClaims(t *testing.T) {
	l := newAdmissionLifecycle()
	entered, settle := make(chan struct{}), make(chan struct{})
	l.start(func() { close(entered); <-settle })
	<-entered
	l.fence()
	ran := false
	l.start(func() { ran = true })
	select {
	case <-l.idle:
		t.Fatal("completion while worker active")
	default:
	}
	close(settle)
	if err := l.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if ran {
		t.Fatal("worker admitted after fence")
	}
}

func TestDrainFailureNeverAcknowledgesSuccess(t *testing.T) {
	l := newAdmissionLifecycle()
	l.fail(errors.New("storage unavailable"))
	if err := l.wait(context.Background()); err == nil {
		t.Fatal("failed lifecycle acknowledged success")
	}
	if _, ok := l.admit(); ok {
		t.Fatal("error left admission open")
	}
}

func TestDrainProtocolGenerationAndPersistentFence(t *testing.T) {
	root := t.TempDir()
	p, err := openDrainProtocol(root)
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	if _, err := openDrainProtocol(root); err == nil {
		t.Fatal("second process acquired protocol")
	}
	if err := p.markMaintenance(); err != nil {
		t.Fatal(err)
	}
	l := newAdmissionLifecycle()
	release, _ := l.admit()
	l.fence()
	if err := p.complete(l); err == nil {
		t.Fatal("published completion with active work")
	}
	if _, err := os.Stat(filepath.Join(root, "complete.json")); !os.IsNotExist(err) {
		t.Fatal("premature acknowledgment")
	}
	release()
	if err := p.complete(l); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "complete.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 || p.generation == "" {
		t.Fatal("missing generation")
	}
	p.close()
	if _, err := openDrainProtocol(root); err == nil {
		t.Fatal("restart bypassed persistent maintenance fence")
	}
}

func TestDrainProtocolRejectsRemoteBusyAndPublicationErrors(t *testing.T) {
	for _, mode := range []string{"remote-busy", "publication-error"} {
		t.Run(mode, func(t *testing.T) {
			p, err := openDrainProtocol(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer p.close()
			l := newAdmissionLifecycle()
			if err := p.markMaintenance(); err != nil {
				t.Fatal(err)
			}
			if mode == "remote-busy" {
				// A returned backend request does not prove the remote decoder released
				// its workspace/processes. Its authenticated readiness must confirm idle.
				l.checks = append(l.checks, func() error { return errors.New("worker still busy") })
			} else {
				if err := os.Mkdir(filepath.Join(p.root, "complete.json"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			l.fence()
			if err := p.complete(l); err == nil {
				t.Fatal("false completion acknowledgment")
			}
			if mode == "remote-busy" {
				if _, err := os.Stat(filepath.Join(p.root, "complete.json")); !os.IsNotExist(err) {
					t.Fatal("busy remote acknowledged")
				}
			}
		})
	}
}

func TestDrainProtocolReplacesGenerationAfterOfflineClearance(t *testing.T) {
	root := t.TempDir()
	p, err := openDrainProtocol(root)
	if err != nil {
		t.Fatal(err)
	}
	generation := p.generation
	if err := p.write("complete.json", "complete"); err != nil {
		t.Fatal(err)
	}
	p.close()
	// Simulate explicit offline clearance while holding the existing lock.
	lock, err := os.OpenFile(filepath.Join(root, "process.lock"), os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"process.json", "complete.json"} {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := podcastSyncDir(root); err != nil {
		t.Fatal(err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	q, err := openDrainProtocol(root)
	if err != nil {
		t.Fatal(err)
	}
	defer q.close()
	if generation == q.generation {
		t.Fatal("generation reused")
	}
	if _, err := os.Stat(filepath.Join(root, "complete.json")); !os.IsNotExist(err) {
		t.Fatal("stale ack survived startup")
	}
}

func TestDrainAdmittedDictationSettlesWithoutLedgerRewrite(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		t.Run(fmt.Sprint("uncertain=", uncertain), func(t *testing.T) {
			dictationPaidTestConfig(t)
			cfg, setup := dictationTestAPI(t)
			if w := setup("POST", "", `{"id":"drain-paid","title":"Test","text":"Hallo.","language":"de"}`); w.Code != 200 {
				t.Fatal(w.Code)
			}
			cfg.lifecycle = newAdmissionLifecycle()
			h, err := newHandler(cfg)
			if err != nil {
				t.Fatal(err)
			}
			token, _, err := cfg.auth.store.create("lifecycle-owner", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			entered, settle := make(chan struct{}), make(chan struct{})
			cfg.dictationSpeech = func(ctx context.Context, c dictationOpenAIConfig, text string) ([]byte, error) {
				if err := c.beforeAttempt(ctx); err != nil {
					return nil, err
				}
				close(entered)
				<-settle
				if ctx.Err() != nil {
					t.Error("maintenance canceled paid Dictation")
				}
				if uncertain {
					return nil, errors.New("synthetic lost receipt after send")
				}
				return append([]byte("RIFF0000WAVE"), make([]byte, 40)...), nil
			}
			req := httptest.NewRequest("POST", "/v1/learning/dictations/drain-paid/audio/0", strings.NewReader("{}"))
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() { defer close(done); h.ServeHTTP(w, req) }()
			<-entered
			cfg.lifecycle.fence()
			select {
			case <-cfg.lifecycle.idle:
				t.Fatal("paid call not joined")
			default:
			}
			close(settle)
			<-done
			if (!uncertain && w.Code != 200) || (uncertain && w.Code != 409) {
				t.Fatalf("settlement %d: %s", w.Code, w.Body.String())
			}
			if err := cfg.lifecycle.wait(context.Background()); err != nil {
				t.Fatal(err)
			}
			root := filepath.Dir(cfg.historyPath)
			monthDir := filepath.Join(root, "dictations", "paid-months")
			files, err := os.ReadDir(monthDir)
			if err != nil {
				t.Fatal(err)
			}
			snapshots := map[string][]byte{}
			for _, f := range files {
				if strings.HasSuffix(f.Name(), ".json") {
					path := filepath.Join(monthDir, f.Name())
					snapshots[path], err = os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			if len(snapshots) == 0 {
				t.Fatal("no paid ledger")
			}
			// A distinct Coach10 ledger must not be repurposed by lifecycle control.
			coach := filepath.Join(root, "coach-transcription-budget.json")
			if err := os.WriteFile(coach, []byte("separate Coach10 ledger fixture"), 0600); err != nil {
				t.Fatal(err)
			}
			snapshots[coach], _ = os.ReadFile(coach)
			p, err := openDrainProtocol(filepath.Join(root, "lifecycle"))
			if err != nil {
				t.Fatal(err)
			}
			defer p.close()
			if err := p.markMaintenance(); err != nil {
				t.Fatal(err)
			}
			if err := p.complete(cfg.lifecycle); err != nil {
				t.Fatal(err)
			}
			for path, before := range snapshots {
				after, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(before, after) {
					t.Fatalf("drain rewrote paid ledger %s", filepath.Base(path))
				}
			}
			retry := httptest.NewRecorder()
			h.ServeHTTP(retry, req.Clone(context.Background()))
			if retry.Code != 503 {
				t.Fatal("paid admission reopened")
			}
		})
	}
}

func TestDrainFeedBatchJoinsChildrenAndFencesLaterClaims(t *testing.T) {
	store, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{}, 4)
	settle := make(chan struct{})
	var hits atomic.Int32
	f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		entered <- struct{}{}
		<-settle
		if r.Context().Err() != nil {
			t.Error("maintenance canceled admitted feed")
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, `<rss><channel><title>Fixture</title></channel></rss>`)
	})
	for i := 0; i < 4; i++ {
		sub, e := store.saveSubscription("owner", "", podcastDiscovery{URL: fmt.Sprintf("http://fixture.example/%d", i), Title: "Fixture"}, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		forceFeedDue(t, store, sub.ID)
	}
	l := newAdmissionLifecycle()
	p := &podcastService{cfg: &serverConfig{lifecycle: l}, store: store, sourceFetcher: &f}
	l.start(func() {
		if err := p.refreshDue(context.Background(), time.Now()); err != nil {
			t.Error(err)
		}
	})
	<-entered
	<-entered
	l.fence()
	select {
	case <-l.idle:
		t.Fatal("nested feed requests not joined")
	default:
	}
	close(settle)
	if err := l.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("new feed claims after fence: %d", hits.Load())
	}
	if err := p.refreshDue(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatal("scheduler restarted after drain")
	}
	// A fenced podcast batch must not even touch an unavailable store or worker.
	p.store = nil
	p.runBatch(context.Background())
}

func TestDrainProtocolRequiresOwnMaintenanceFence(t *testing.T) {
	p, err := openDrainProtocol(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	l := newAdmissionLifecycle()
	l.fence()
	if err := p.complete(l); err == nil {
		t.Fatal("completion without persistent fence")
	}
	other := drainRecord{Version: 1, PID: os.Getpid(), Generation: "other-generation", State: "fenced"}
	b, _ := json.Marshal(other)
	if err := os.WriteFile(filepath.Join(p.root, "maintenance.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.complete(l); err == nil {
		t.Fatal("completion borrowed another generation's fence")
	}
}

func TestDrainPodcastBatchFinishesWithoutMaintenanceCancellation(t *testing.T) {
	store, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.create("owner", "http://fixture.example/audio.mp3", "de", time.Now()); err != nil {
		t.Fatal(err)
	}
	l := newAdmissionLifecycle()
	entered, settle, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	remote := &podcastRemote{endpoint: "http://worker.invalid", http: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		close(entered)
		<-settle
		if r.Context().Err() != nil {
			t.Error("maintenance canceled admitted podcast batch")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"version":1,"ready":true,"capacity":1}`)), Header: http.Header{}}, nil
	})}}
	var fetches atomic.Int32
	p := &podcastService{cfg: &serverConfig{lifecycle: l}, store: store, remote: remote, fetchAudio: func(context.Context, string, string) error {
		fetches.Add(1)
		return errors.New("synthetic fetch must not start after fence")
	}}
	go func() { defer close(done); p.runBatch(context.Background()) }()
	<-entered
	l.fence()
	select {
	case <-l.idle:
		t.Fatal("podcast batch not joined")
	default:
	}
	close(settle)
	<-done
	if err := l.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	jobs, err := store.list("owner")
	if err != nil || len(jobs) != 1 || jobs[0].State != "queued" || jobs[0].Claim != "" || jobs[0].Attempts != 0 || fetches.Load() != 0 {
		t.Fatalf("podcast claimed after fence: %+v, %v", jobs, err)
	}
}

func TestDrainConfiguredRemoteMustConfirmIdle(t *testing.T) {
	l := newAdmissionLifecycle()
	l.fence()
	remote := &podcastRemote{endpoint: "http://worker.invalid", http: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(`{"version":1,"ready":false,"capacity":0}`)), Header: http.Header{}}, nil
	})}}
	p := &podcastService{cfg: &serverConfig{lifecycle: l}, remote: remote}
	p.startWorkers() // Registers the check but admits no loops after the fence.
	protocol, err := openDrainProtocol(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer protocol.close()
	if err := protocol.markMaintenance(); err != nil {
		t.Fatal(err)
	}
	if err := protocol.complete(l); err == nil {
		t.Fatal("busy configured worker acknowledged")
	}
	if _, err := os.Stat(filepath.Join(protocol.root, "complete.json")); !os.IsNotExist(err) {
		t.Fatal("busy configured worker left completion")
	}
}

func TestDrainQueuedStartupSignalBeforeProducers(t *testing.T) {
	for _, sig := range []os.Signal{syscall.SIGUSR1, syscall.SIGTERM, os.Interrupt} {
		t.Run(sig.String(), func(t *testing.T) {
			signals := make(chan os.Signal, 8)
			signals <- sig
			l := newAdmissionLifecycle()
			l.bindSignals(signals)
			var started atomic.Bool
			l.start(func() { started.Store(true) })
			w := httptest.NewRecorder()
			l.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(201) })).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			l.fence()
			if err := l.wait(context.Background()); err != nil {
				t.Fatal(err)
			}
			if started.Load() || w.Code != 503 {
				t.Fatalf("queued startup signal admitted producer=%v HTTP=%d", started.Load(), w.Code)
			}
		})
	}
}
func TestDrainProtocolPriorProcessBlocksRestartAfterFenceFailure(t *testing.T) {
	root := t.TempDir()
	p, err := openDrainProtocol(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "maintenance.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := p.markMaintenance(); err == nil {
		t.Fatal("injected publication failure did not fail")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(root, "process.json"))
	if err != nil {
		t.Fatal(err)
	}
	p.close()
	q, err := openDrainProtocol(root)
	if err == nil {
		q.close()
		t.Error("restart admitted after failed fence publication")
	}
	after, err := os.ReadFile(filepath.Join(root, "process.json"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("prior generation restart barrier overwritten")
	}
}
func TestDrainNormalUnsubscribeDoesNotFence(t *testing.T) {
	for _, phase := range []string{"before-claim", "during-fetch"} {
		t.Run(phase, func(t *testing.T) {
			s, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
			if err != nil {
				t.Fatal(err)
			}
			sub, err := s.saveSubscription("owner", "", podcastDiscovery{URL: "http://fixture.example/feed", Title: "Original"}, time.Now().Add(-2*time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			entered, settle := make(chan struct{}), make(chan struct{})
			f := podcastPipeFetcher(t, func(w http.ResponseWriter, r *http.Request) {
				close(entered)
				<-settle
				fmt.Fprint(w, `<rss><channel><title>Late</title></channel></rss>`)
			})
			l := newAdmissionLifecycle()
			p := &podcastService{cfg: &serverConfig{lifecycle: l}, store: s, sourceFetcher: &f}
			if phase == "before-claim" {
				if err := s.removeSubscription("owner", sub.ID); err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan error, 1)
			go func() {
				_, err := p.refreshFeedMode(context.Background(), "owner", sub.ID, time.Now(), true)
				done <- err
			}()
			if phase == "during-fetch" {
				<-entered
				if err := s.removeSubscription("owner", sub.ID); err != nil {
					t.Fatal(err)
				}
				close(settle)
			}
			if err := <-done; !errors.Is(err, errPodcastNotFound) {
				t.Fatalf("expected unsubscribe outcome: %v", err)
			}
			release, ok := l.admit()
			if !ok {
				t.Fatal("normal unsubscribe globally fenced service")
			}
			release()
		})
	}
}
func TestDrainNormalJobOutcomesDoNotFence(t *testing.T) {
	for _, outcome := range []string{"cancel", "fetch-failure", "deadline", "own-deadline"} {
		t.Run(outcome, func(t *testing.T) {
			s, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.create("owner", "http://fixture.example/audio.mp3", "de", time.Now()); err != nil {
				t.Fatal(err)
			}
			j, err := s.claim(time.Now())
			if err != nil || j.ID == "" {
				t.Fatal("missing claim", err)
			}
			l := newAdmissionLifecycle()
			p := &podcastService{cfg: &serverConfig{lifecycle: l}, store: s}
			p.fetchAudio = func(ctx context.Context, _, _ string) error {
				if outcome == "cancel" {
					_, err := s.mutate("owner", j.ID, "cancel", time.Now())
					if err != nil {
						t.Error(err)
					}
				}
				return errors.New("synthetic terminal fetch failure")
			}
			ctx := context.Background()
			if outcome == "deadline" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer cancel()
			}
			if outcome == "own-deadline" {
				ctx = drainExpiredDeadlineContext{ctx}
			}
			p.process(ctx, j)
			jobs, err := s.list("owner")
			expected := "failed"
			if outcome == "cancel" {
				expected = "canceled"
			}
			if outcome == "deadline" {
				expected = "queued"
			}
			if err != nil || len(jobs) != 1 || jobs[0].State != expected {
				t.Fatalf("terminal outcome: %+v %v", jobs, err)
			}
			release, ok := l.admit()
			if !ok {
				t.Fatal("ordinary terminal job outcome globally fenced service")
			}
			release()
		})
	}
}

func TestDrainProtocolSyncFailureKeepsBarrierWithoutPositiveAck(t *testing.T) {
	for _, name := range []string{"maintenance.json", "complete.json"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			p, err := openDrainProtocol(root)
			if err != nil {
				t.Fatal(err)
			}
			defer p.close()
			before, err := os.ReadFile(filepath.Join(root, "process.json"))
			if err != nil {
				t.Fatal(err)
			}
			p.syncDir = func(string) error { return errors.New("synthetic directory sync failure") }
			if err := p.write(name, "fenced"); err == nil {
				t.Fatal("publication failure reported success")
			}
			_, err = os.Stat(filepath.Join(root, name))
			if name == "maintenance.json" && err != nil {
				t.Fatal("sync failure erased negative fence")
			}
			if name == "complete.json" && !os.IsNotExist(err) {
				t.Fatal("sync failure left positive ack")
			}
			p.close()
			q, err := openDrainProtocol(root)
			if err == nil {
				q.close()
				t.Fatal("restart after publication failure")
			}
			after, err := os.ReadFile(filepath.Join(root, "process.json"))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("restart replaced prior process record")
			}
		})
	}
}

// A synthetic parent advertises an expired deadline before delivering its own
// cancellation. WithTimeout must expire the child's processing context now.
type drainExpiredDeadlineContext struct{ context.Context }

func (drainExpiredDeadlineContext) Deadline() (time.Time, bool) { return time.Unix(1, 0), true }

func TestDrainJobStorageFailureStillFences(t *testing.T) {
	s, err := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.create("owner", "http://fixture.example/audio.mp3", "de", time.Now()); err != nil {
		t.Fatal(err)
	}
	j, err := s.claim(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	l := newAdmissionLifecycle()
	p := &podcastService{cfg: &serverConfig{lifecycle: l}, store: s, fetchAudio: func(context.Context, string, string) error {
		if err := os.WriteFile(s.lock.path, []byte("corrupt synthetic store"), 0600); err != nil {
			t.Error(err)
		}
		return errors.New("synthetic fetch failure")
	}}
	p.process(context.Background(), j)
	if release, ok := l.admit(); ok {
		release()
		t.Fatal("storage failure left admission open")
	}
	if err := l.wait(context.Background()); err == nil {
		t.Fatal("storage failure acknowledged")
	}
}
