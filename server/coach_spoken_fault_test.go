package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Fault hooks exist only in a generated Go source overlay, never in shipping
// source. These process-kill cuts are not a claim about physical power loss.
func TestSpokenDurableTransitionFaultCuts(t *testing.T) {
	cwd, e := os.Getwd()
	if e != nil {
		t.Fatal(e)
	}
	original := filepath.Join(cwd, "coach_spoken_transport.go")
	source, e := os.ReadFile(original)
	if e != nil {
		t.Fatal(e)
	}
	cut := func(name string) string {
		return `if os.Getenv("KM_SPOKEN_FAULT_CUT")=="` + name + `" {if e:=os.WriteFile(os.Getenv("KM_SPOKEN_FAULT_MARKER"),[]byte("` + name + `"),0600);e!=nil{panic(e)};select{}}` + "\n"
	}
	modified := strings.Replace(string(source), `if record.State != "prepared" {`, cut("prepared")+`if record.State != "prepared" {`, 1)
	modified = strings.Replace(modified, `transcript, usage, code := spokenTranscribe(`, cut("dispatch_intent")+`transcript, usage, code := spokenTranscribe(`, 1)
	modified = strings.Replace(modified, `v.State = "dispatched"`, cut("budget_intent")+`v.State = "dispatched"`, 1)
	if modified == string(source) {
		t.Fatal("fault cut overlay did not match production transitions")
	}
	root := t.TempDir()
	overlaySource := filepath.Join(root, "transport.go")
	os.WriteFile(overlaySource, []byte(modified), 0600)
	overlay := filepath.Join(root, "overlay.json")
	b, _ := json.Marshal(map[string]any{"Replace": map[string]string{original: overlaySource}})
	os.WriteFile(overlay, b, 0600)
	binary := filepath.Join(root, "fault.test")
	build := exec.Command("go", "test", "-race", "-c", "-o", binary, "-overlay", overlay, ".")
	if output, e := build.CombinedOutput(); e != nil {
		t.Fatalf("fault build %v %s", e, output)
	}
	for _, phase := range []string{"prepared", "budget_intent", "dispatch_intent"} {
		t.Run(phase, func(t *testing.T) {
			f := newAssessmentFixture(t)
			spokenJSON(f, `{"action":"start","request_id":"crash","turn_id":"one"}`)
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				writeJSON(w, 200, map[string]string{"text": "Synthetic fixture"})
			}))
			defer provider.Close()
			marker := filepath.Join(t.TempDir(), "cut")
			child := exec.Command(binary, "-test.run=^TestSpokenCrashProcessHelper$", "-test.v")
			child.Env = append(os.Environ(), "KM_SPOKEN_CRASH_ROOT="+filepath.Dir(f.cfg.authPath), "KM_SPOKEN_CRASH_ENDPOINT="+provider.URL+"/v1/audio/transcriptions", "KM_SPOKEN_CRASH_OWNER="+f.owner, "KM_SPOKEN_CRASH_TOKEN="+f.token, "KM_SPOKEN_FAULT_CUT="+phase, "KM_SPOKEN_FAULT_MARKER="+marker)
			var output bytes.Buffer
			child.Stdout = &output
			child.Stderr = &output
			if e := child.Start(); e != nil {
				t.Fatal(e)
			}
			defer func() {
				if child.ProcessState == nil {
					child.Process.Kill()
					child.Wait()
				}
			}()
			deadline := time.Now().Add(8 * time.Second)
			for {
				if _, e := os.Stat(marker); e == nil {
					break
				}
				if time.Now().After(deadline) {
					child.Process.Kill()
					child.Wait()
					t.Fatalf("cut was not reached: %s", output.String())
				}
				time.Sleep(5 * time.Millisecond)
			}
			read := make(chan *httptest.ResponseRecorder, 1)
			go func() { read <- authCall(f.h, "GET", "/v1/learning/coach/spoken?id=crash", "", f.token) }()
			select {
			case <-read:
				t.Fatal("recovery bypassed the active producer fence")
			case <-time.After(25 * time.Millisecond):
			}
			if e := child.Process.Kill(); e != nil {
				t.Fatal(e)
			}
			child.Wait()
			w := <-read
			want := "ready"
			if phase == "dispatch_intent" {
				want = "dispatched"
			}
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"`+want+`"`) {
				t.Fatal("incorrect fault recovery", w.Code, w.Body.String())
			}
			f.cfg.spokenFixture = &spokenFixtureConfig{key: "km003-synthetic-no-credential", endpoint: provider.URL + "/v1/audio/transcriptions", client: provider.Client()}
			w = spokenPost(f, "crash", spokenWAV())
			wantCalls := int32(1)
			if phase == "dispatch_intent" {
				wantCalls = 0
			}
			wantStatus := 200
			if phase == "budget_intent" {
				wantCalls, wantStatus = 0, 409
			}
			if phase != "prepared" {
				ledger, err := f.cfg.spokenBudgetRead()
				if err != nil || len(ledger.Attempts) != 1 || ledger.Attempts[0].Charged != 4500 || ledger.Attempts[0].State != "intent" {
					t.Fatalf("crash lost conservative financial intent: %v", err)
				}
			}
			if w.Code != wantStatus || calls.Load() != wantCalls {
				t.Fatalf("unsafe cut continuation %d calls %d want %d %s", w.Code, calls.Load(), wantCalls, w.Body.String())
			}
		})
	}
}
