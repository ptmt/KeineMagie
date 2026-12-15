package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

var testForwardKey = strings.Repeat("ab", 32)
var testAttempt = strings.Repeat("cd", 32)

func controllerRecord(state, attempt, suffix string) string {
	h := hmac.New(sha256.New, []byte(testForwardKey))
	fmt.Fprintf(h, "%s-v2:%s%s", state, attempt, suffix)
	return fmt.Sprintf(`{"version":2,"state":"%s","attempt":"%s","mac":"%x"}`, state, attempt, h.Sum(nil))
}

func publishFixture(t *testing.T, root, name, data string) {
	t.Helper()
	tmp := filepath.Join(root, "controller.tmp")
	if err := os.WriteFile(tmp, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(root, name)); err != nil {
		t.Fatal(err)
	}
}

func forwardFixture(t *testing.T) string {
	t.Setenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN", testForwardKey)
	root := filepath.Join(t.TempDir(), "lifecycle")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	publishFixture(t, root, "process.lock", "")
	publishFixture(t, root, "process.json", controllerRecord("forward", testAttempt, ""))
	return root
}

func TestForwardConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic")
	if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COACH_TRANSCRIPTION_API_KEY_FILE", path)
	t.Setenv("COACH_TRANSCRIPTION_PROVIDER", "openai")
	t.Setenv("COACH_TRANSCRIPTION_MODEL", "gpt-transcribe")
	t.Setenv("COACH_TRANSCRIPTION_MONTHLY_MICRO_USD", "100")
	t.Setenv("PODCAST_CANONICAL_ADMISSIONS", "1")
	t.Setenv("PODCAST_CANONICAL_CONSENTED_OWNERS", "only-owner")
	cfg, err := loadConfig()
	if err != nil || cfg.spokenPaid != nil {
		t.Fatal("credential initialized before gate")
	}
	for _, flag := range []string{"true", "0", ""} {
		t.Setenv("PODCAST_CANONICAL_ADMISSIONS", flag)
		if _, err := loadConfig(); err == nil {
			t.Fatal("accepted ambiguous policy")
		}
	}
}

func TestForwardRejectStartup(t *testing.T) {
	valid := controllerRecord("forward", testAttempt, "")
	for _, name := range []string{"process.lock", "process.json", "complete.json", "maintenance.json", "activate.json", "held.json", "admitted.json", "mode", "link", "legacy", "newline", "mac", "attempt", "token", "off", "off-mixed"} {
		t.Run(name, func(t *testing.T) {
			root := forwardFixture(t)
			lock := filepath.Join(root, "process.lock")
			switch name {
			case "process.lock", "process.json":
				if err := os.Remove(filepath.Join(root, name)); err != nil {
					t.Fatal(err)
				}
			case "mode":
				if err := os.Chmod(lock, 0644); err != nil {
					t.Fatal(err)
				}
			case "link":
				if err := os.Link(lock, lock+".alias"); err != nil {
					t.Fatal(err)
				}
			case "legacy":
				publishFixture(t, root, "process.json", `{"version":1,"state":"launch-intent","generation":"offline","token":"`+testForwardKey+`"}`)
			case "newline":
				publishFixture(t, root, "process.json", valid+"\n")
			case "mac":
				publishFixture(t, root, "process.json", strings.Replace(valid, testAttempt, testForwardKey, 1))
			case "attempt":
				publishFixture(t, root, "process.json", controllerRecord("forward", strings.ToUpper(testAttempt), ""))
			case "token":
				t.Setenv("KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN", "")
			case "off-mixed":
				publishFixture(t, root, "process.json", strings.TrimSuffix(valid, "}")+`,"version":1,"state":"launch-intent","generation":"offline","token":"`+testForwardKey+`"}`)
			case "off":
			default:
				publishFixture(t, root, name, "stale")
			}
			if p, err := startDrainProtocol(root, !strings.HasPrefix(name, "off"), nil); err == nil {
				p.close()
				t.Fatal("admitted")
			}
			if name == "process.lock" {
				if _, err := os.Stat(lock); !os.IsNotExist(err) {
					t.Fatal("bootstrapped")
				}
			}
		})
	}
}

func TestForwardHold(t *testing.T) {
	for _, name := range []string{"success", "signal", "process.lock", "process.json", "held.json", "maintenance.json", "newline", "generation", "pid", "attempt"} {
		t.Run(name, func(t *testing.T) {
			root := forwardFixture(t)
			signals := make(chan os.Signal, 1)
			done := make(chan error, 1)
			go func() {
				p, err := startDrainProtocol(root, true, signals)
				if p != nil {
					p.close()
				}
				done <- err
			}()
			held := waitDrainRecord(t, filepath.Join(root, "held.json"))
			running := waitDrainRecord(t, filepath.Join(root, "process.json"))
			if held.State != "held" || running.State != "running" || held.Generation == "" || held.PID != os.Getpid() || held.Version != 1 {
				t.Fatal("bad records")
			}
			held.State = "running"
			if held != running {
				t.Fatal("mismatched generation")
			}
			select {
			case <-done:
				t.Fatal("did not wait")
			case <-time.After(60 * time.Millisecond):
			}
			suffix := fmt.Sprintf(":%s:%d", held.Generation, held.PID)
			attempt := testAttempt
			switch name {
			case "signal":
				signals <- syscall.SIGUSR1
			case "process.lock", "process.json", "held.json", "maintenance.json":
				data, err := os.ReadFile(filepath.Join(root, name))
				if err != nil && name != "maintenance.json" {
					t.Fatal(err)
				}
				publishFixture(t, root, name, string(data))
			case "generation":
				suffix = ":other:" + fmt.Sprint(held.PID)
			case "pid":
				suffix = ":" + held.Generation + ":0"
			case "attempt":
				attempt = testForwardKey
			}
			activation := controllerRecord("activate", attempt, suffix)
			if name == "newline" {
				activation += "\n"
			}
			if name != "signal" {
				publishFixture(t, root, "activate.json", activation)
			}
			select {
			case err := <-done:
				if (err == nil) != (name == "success") {
					t.Fatalf("unexpected result %v", err)
				}
			case <-time.After(3 * time.Second):
				signals <- syscall.SIGTERM
				t.Fatal("blocked")
			}
			data, err := os.ReadFile(filepath.Join(root, "admitted.json"))
			if name == "success" {
				if err != nil || string(data) != activation {
					t.Fatal("missing admission")
				}
				if _, err := os.Stat(filepath.Join(root, "activate.json")); !os.IsNotExist(err) {
					t.Fatal("activation remains")
				}
				if p, err := startDrainProtocol(root, true, nil); err == nil {
					p.close()
					t.Fatal("replayed")
				}
			} else if !os.IsNotExist(err) {
				t.Fatal("unexpected admission")
			}
			if _, err := os.Stat(filepath.Join(root, "complete.json")); !os.IsNotExist(err) {
				t.Fatal("unexpected ACK")
			}
		})
	}
}

func TestForwardRuntimeAbortsBeforeStartup(t *testing.T) {
	root := forwardFixture(t)
	t.Setenv("PORT", "99999")
	cfg := &serverConfig{historyPath: filepath.Join(filepath.Dir(root), "history.json"), canonicalAdmissions: true}
	signals := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() { done <- runServer(cfg, signals) }()
	waitDrainRecord(t, filepath.Join(root, "held.json"))
	lock, err := os.OpenFile(filepath.Join(root, "process.lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != syscall.EWOULDBLOCK {
		t.Fatalf("lock not held: %v", err)
	}
	signals <- syscall.SIGTERM
	select {
	case err := <-done:
		if err != errInterrupted || cfg.lifecycle != nil || cfg.provider != nil {
			t.Fatalf("startup crossed hold: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("signal ignored")
	}
	for _, name := range []string{"maintenance.json", "complete.json", "admitted.json"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s", name)
		}
	}
}

func TestForwardPublicationFaults(t *testing.T) {
	for _, fault := range []string{"early activation", "sync running", "sync held", "sync admission", "replace after rename"} {
		t.Run(fault, func(t *testing.T) {
			root := forwardFixture(t)
			p, err := lockForwardProtocol(root)
			if err != nil {
				t.Fatal(err)
			}
			defer p.close()
			activation := controllerRecord("activate", testAttempt, fmt.Sprintf(":%s:%d", p.generation, os.Getpid()))
			count := 0
			p.syncDir = func(dir string) error {
				count++
				switch count {
				case 1:
					if fault == "sync running" {
						return syscall.EIO
					}
					if fault == "early activation" {
						publishFixture(t, root, "activate.json", activation)
					}
				case 2:
					if fault == "sync held" {
						return syscall.EIO
					}
					if fault == "early activation" {
						t.Fatal("published held over stale activation")
					}
					publishFixture(t, root, "activate.json", activation)
				case 3:
					if fault == "sync admission" {
						return syscall.EIO
					}
					if fault == "replace after rename" {
						publishFixture(t, root, "admitted.json", activation)
					}
				}
				return syncDrainDirectory(dir)
			}
			if err = p.awaitForward(testForwardKey, nil); err == nil {
				t.Fatal("admitted across publication fault")
			}
			if strings.HasPrefix(fault, "sync") && err != syscall.EIO {
				t.Fatalf("missed sync failure: %v", err)
			}
		})
	}
}

// Cross-check the synthetic controller against Python hmac.digest with the
// lowercase hexadecimal token used directly as ASCII key bytes.
func TestForwardPythonVectors(t *testing.T) {
	for _, tc := range []struct{ state, suffix, mac string }{
		{"forward", "", "e3a7b86ea3267c016cb4bb97ef64fedeb7eb5854ae3f92d88b94a29880f2babb"},
		{"activate", ":gen-_ABC:123", "5e89a2976d4428bd433e11840a6f31a9eeea7addc70080899dee0fb28ae93809"},
	} {
		want := `{"version":2,"state":"` + tc.state + `","attempt":"` + testAttempt + `","mac":"` + tc.mac + `"}`
		if string(forwardWire(testForwardKey, tc.state, testAttempt, tc.suffix)) != want {
			t.Fatalf("incorrect %s bytes", tc.state)
		}
	}
}
