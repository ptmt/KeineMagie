package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestOfflineLaunchIntentHandoff(t *testing.T) {
	root := t.TempDir()
	intent := []byte(`{"version":1,"state":"launch-intent","token":"one-use","generation":"offline"}`)
	if err := os.WriteFile(filepath.Join(root, "process.json"), intent, 0600); err != nil {
		t.Fatal(err)
	}
	if p, err := openDrainProtocol(root); err == nil {
		p.close()
		t.Fatal("intent must block unowned startup")
	}
	t.Setenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN", "wrong")
	if p, err := openDrainProtocol(root); err == nil {
		p.close()
		t.Fatal("wrong owner must fail")
	}
	t.Setenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN", "one-use")
	p, err := openDrainProtocol(root)
	if err != nil {
		t.Fatal(err)
	}
	p.close()
	if p, err = openDrainProtocol(root); err == nil {
		p.close()
		t.Fatal("token must never replay a running record")
	}
}

func TestOfflineLaunchIntentDoesNotBypassMaintenance(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "process.json"), []byte(`{"version":1,"state":"launch-intent","generation":"offline","token":"one-use"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "maintenance.json"), []byte(`operator imposed`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN", "one-use")
	if p, err := openDrainProtocol(root); err == nil {
		p.close()
		t.Fatal("maintenance still blocks")
	}
	if err := os.Remove(filepath.Join(root, "maintenance.json")); err != nil {
		t.Fatal(err)
	}
	p, err := openDrainProtocol(root)
	if err != nil {
		t.Fatal("valid intent should work after offline maintenance clearance:", err)
	}
	p.close()
}

// Use the real signal loop and file protocol in a separate process, with no
// listener sockets or provider credentials. The registry artifact needs its own
// equivalent isolated acceptance test before the host runner may use it.
func TestOfflineLaunchIntentActualProcess(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "process.json"), []byte(`{"version":1,"state":"launch-intent","generation":"offline","token":"one-use"}`), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestDrainSignalProcessHelper$", "-test.timeout=15s")
	cmd.Env = append(os.Environ(), "KM_DRAIN_TEST_ROOT="+root, "KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN=one-use")
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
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
	// The helper may not yet have replaced the intent when the file first exists.
	deadline := time.Now().Add(5 * time.Second)
	for process.State != "running" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		process = waitDrainRecord(t, filepath.Join(root, "process.json"))
	}
	if process.State != "running" || process.PID != cmd.Process.Pid {
		t.Fatal("intent not consumed by intended process")
	}
	replay := exec.Command(os.Args[0], "-test.run=^TestDrainSignalProcessHelper$", "-test.timeout=5s")
	replay.Env = cmd.Env
	if err := replay.Run(); err == nil {
		t.Fatal("concurrent replay accepted")
	}
	if err := cmd.Process.Signal(syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	complete := waitDrainRecord(t, filepath.Join(root, "complete.json"))
	fence := waitDrainRecord(t, filepath.Join(root, "maintenance.json"))
	if complete.Generation != process.Generation || fence.Generation != process.Generation || complete.State != "complete" {
		t.Fatal("generation ACK mismatch")
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	err := cmd.Wait()
	waited = true
	if err != nil {
		t.Fatalf("signal loop failed: %v %s", err, output.String())
	}
	replay = exec.Command(os.Args[0], "-test.run=^TestDrainSignalProcessHelper$", "-test.timeout=5s")
	replay.Env = cmd.Env
	if err := replay.Run(); err == nil {
		t.Fatal("same intent replayed after exit")
	}
}
