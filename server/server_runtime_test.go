package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

func waitDrainRecord(t *testing.T, path string) drainRecord {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(path)
		if err == nil {
			var r drainRecord
			if err = json.Unmarshal(b, &r); err != nil {
				t.Fatal(err)
			}
			return r
		}
		if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("completion acknowledgment never arrived")
	return drainRecord{}
}

func TestDrainRuntimeWaitsForHTTPAndWorkersUntilExplicitStop(t *testing.T) {
	p, err := openDrainProtocol(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	listener := newDrainTestListener()
	defer listener.Close()
	l := newAdmissionLifecycle()
	entered, settle, workerEntered, workerSettle := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	l.start(func() { close(workerEntered); <-workerSettle })
	server := &http.Server{Handler: l.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-settle
		if r.Context().Err() != nil {
			t.Error("drain canceled admitted request")
		}
		w.WriteHeader(201)
	}))}
	signals := make(chan os.Signal, 8)
	stopped := make(chan error, 1)
	go func() { stopped <- serveUntilStopped(server, listener, l, p, signals) }()
	response := make(chan error, 1)
	go func() {
		client := &http.Client{Transport: &http.Transport{DialContext: listener.dial, DisableKeepAlives: true}}
		resp, e := client.Get("http://fixture.invalid/paid")
		if e == nil {
			resp.Body.Close()
			if resp.StatusCode != 201 {
				e = errors.New("admitted operation failed")
			}
		}
		response <- e
	}()
	<-entered
	<-workerEntered
	signals <- syscall.SIGUSR1
	<-l.stop
	if _, err := os.Stat(filepath.Join(p.root, "complete.json")); !os.IsNotExist(err) {
		t.Fatal("ack while HTTP and worker active")
	}
	// Repeated maintenance cannot become a forced stop.
	signals <- syscall.SIGUSR1
	close(settle)
	if err := <-response; err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.root, "complete.json")); !os.IsNotExist(err) {
		t.Fatal("ack while worker active")
	}
	close(workerSettle)
	r := waitDrainRecord(t, filepath.Join(p.root, "complete.json"))
	if r.Generation != p.generation || r.PID != os.Getpid() || r.State != "complete" || r.Version != 1 {
		t.Fatalf("wrong ack: %+v", r)
	}
	fence := waitDrainRecord(t, filepath.Join(p.root, "maintenance.json"))
	if fence.Generation != r.Generation {
		t.Fatal("fence generation mismatch")
	}
	select {
	case <-stopped:
		t.Fatal("maintenance spontaneously exited")
	default:
	}
	if _, ok := l.admit(); ok {
		t.Fatal("maintenance spontaneously reopened")
	}
	signals <- syscall.SIGTERM
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}

func TestDrainRuntimeStopDuringWorkStillJoinsOnFailure(t *testing.T) {
	p, err := openDrainProtocol(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	listener := newDrainTestListener()
	defer listener.Close()
	l := newAdmissionLifecycle()
	release, _ := l.admit()
	signals := make(chan os.Signal, 8)
	stopped := make(chan error, 1)
	go func() {
		stopped <- serveUntilStopped(&http.Server{Handler: l.wrap(http.NotFoundHandler())}, listener, l, p, signals)
	}()
	l.fail(errors.New("uncertain worker outcome"))
	signals <- syscall.SIGTERM
	signals <- syscall.SIGTERM
	select {
	case <-stopped:
		t.Fatal("forced exit with active work")
	default:
	}
	if _, err := os.Stat(filepath.Join(p.root, "complete.json")); !os.IsNotExist(err) {
		t.Fatal("error acknowledged")
	}
	release()
	if err := <-stopped; err == nil {
		t.Fatal("error reported success")
	}
	if _, err := os.Stat(filepath.Join(p.root, "complete.json")); !os.IsNotExist(err) {
		t.Fatal("failed drain left acknowledgment")
	}
}

func TestDrainIdleRuntimeLoopsJoin(t *testing.T) {
	cfg := &serverConfig{lifecycle: newAdmissionLifecycle(), historyPath: filepath.Join(t.TempDir(), "history.json")}
	p, err := newPodcasts(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p.startWorkers()
	cfg.lifecycle.start(func() { cfg.runRetention() })
	cfg.lifecycle.fence()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := cfg.lifecycle.wait(ctx); err != nil {
		t.Fatal(err)
	}
	if p.feedRunning.Load() || p.running.Load() {
		t.Fatal("worker loop remained active")
	}
}

// Exercise net/http Serve and Shutdown without opening any host sockets.
type drainTestListener struct {
	connections chan net.Conn
	closed      chan struct{}
	once        sync.Once
}

func newDrainTestListener() *drainTestListener {
	return &drainTestListener{connections: make(chan net.Conn), closed: make(chan struct{})}
}
func (l *drainTestListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.connections:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}
func (l *drainTestListener) Close() error   { l.once.Do(func() { close(l.closed) }); return nil }
func (l *drainTestListener) Addr() net.Addr { return drainTestAddress("in-memory") }
func (l *drainTestListener) dial(ctx context.Context, network, address string) (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case l.connections <- server:
		return client, nil
	case <-l.closed:
		client.Close()
		server.Close()
		return nil, net.ErrClosed
	case <-ctx.Done():
		client.Close()
		server.Close()
		return nil, ctx.Err()
	}
}

type drainTestAddress string

func (a drainTestAddress) Network() string { return "pipe" }
func (a drainTestAddress) String() string  { return string(a) }

func TestDrainSignalProcessHelper(t *testing.T) {
	root := os.Getenv("KM_DRAIN_TEST_ROOT")
	if root == "" {
		return
	}
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGUSR1, syscall.SIGTERM, os.Interrupt)
	defer signal.Stop(signals)
	p, err := openDrainProtocol(root)
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	l := newAdmissionLifecycle()
	listener := newDrainTestListener()
	if err := serveUntilStopped(&http.Server{Handler: l.wrap(http.NotFoundHandler())}, listener, l, p, signals); err != nil {
		t.Fatal(err)
	}
}

func TestDrainActualProcessSignalsAndRestartFence(t *testing.T) {
	root := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestDrainSignalProcessHelper$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "KM_DRAIN_TEST_ROOT="+root)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	process := waitDrainRecord(t, filepath.Join(root, "process.json"))
	if process.PID != cmd.Process.Pid || process.Generation == "" {
		t.Fatal("wrong process record")
	}
	if err := cmd.Process.Signal(syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	complete := waitDrainRecord(t, filepath.Join(root, "complete.json"))
	if complete.PID != process.PID || complete.Generation != process.Generation || complete.State != "complete" {
		t.Fatal("wrong completion generation")
	}
	if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatal("maintenance process exited")
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	err := cmd.Wait()
	waited = true
	if err != nil {
		t.Fatalf("child: %v %s", err, output.String())
	}
	if _, err := openDrainProtocol(root); err == nil {
		t.Fatal("restart admitted without offline fence clearance")
	}
}

func TestDrainQueuedStartupStopIsRemembered(t *testing.T) {
	p, err := openDrainProtocol(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	signals := make(chan os.Signal, 1)
	signals <- syscall.SIGTERM
	l := newAdmissionLifecycle()
	l.bindSignals(signals)
	// A queued stop consumed before producer registration must survive into the
	// control loop, rather than requiring a second stop signal.
	stopped := make(chan error, 1)
	go func() {
		stopped <- serveUntilStopped(&http.Server{Handler: l.wrap(http.NotFoundHandler())}, newDrainTestListener(), l, p, signals)
	}()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queued startup stop was lost")
	}
	waitDrainRecord(t, filepath.Join(p.root, "complete.json"))
}
