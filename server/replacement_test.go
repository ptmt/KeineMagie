package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRecurringChild(t *testing.T) {
	op := os.Getenv("KM_TEST_CHILD")
	if op == "" {
		t.Skip("subprocess only")
	}
	os.Args = []string{"server"}
	if op != "serve" {
		os.Args = append(os.Args, op)
	}
	main()
}

func TestRecurringRestartMatrix(t *testing.T) {
	for _, size := range []int{0, 1, 7, 93} {
		d := podcastData{Jobs: []podcastStoredJob{}, Budgets: map[string]podcastBudget{}}
		for i := range size {
			row := podcastStoredJob{Owner: "owner", podcastJob: podcastJob{ID: fmt.Sprint(i), State: "failed", TranslationPending: true}}
			d.Jobs = append(d.Jobs, row)
		}
		if !restartIdle(d) {
			t.Fatal("inert rows blocked", size)
		}
		d.Subscriptions = []podcastStoredSubscription{{RefreshClaim: "active"}}
		if restartIdle(d) {
			t.Fatal("manual feed claim ignored")
		}
		d.Subscriptions = nil
		if size > 0 {
			for _, state := range []string{"queued", "translating", "unknown"} {
				d.Jobs[size-1].State = state
				if restartIdle(d) {
					t.Fatal(state)
				}
			}
			d.Jobs[size-1].State = "failed"
			d.Jobs[size-1].ResumePending = true
			if restartIdle(d) {
				t.Fatal("resume pending")
			}
		}
	}
}

func TestRecurringGenerations(t *testing.T) {
	root := forwardFixture(t)
	data := filepath.Dir(root)
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/internal/podcast/ready" || r.Header.Get("Authorization") != "Bearer "+testAttempt {
			t.Error("unexpected dispatch")
			w.WriteHeader(403)
			return
		}
		io.WriteString(w, `{"version":1,"ready":true,"capacity":1}`)
	}))
	defer worker.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(data, "token"), []byte(testAttempt), 0600))
	jobs := filepath.Join(data, "podcasts", "jobs.json")
	must(os.Mkdir(filepath.Dir(jobs), 0700))
	auth, err := openAuthStore(filepath.Join(data, "auth.json"))
	must(err)
	token, session, err := auth.create("synthetic", time.Now())
	must(err)
	owner := session.UserID
	d := podcastData{Jobs: []podcastStoredJob{doubleUnknown(t, owner, 1009)}, Budgets: map[string]podcastBudget{sessionHash(owner): {Day: "2026-01-01", Attempts: 2}}}
	before, err := json.Marshal(d)
	must(err)
	must(os.WriteFile(jobs, before, 0600))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	addr := listener.Addr().String()
	must(listener.Close())
	child := func(op, key, who string) *exec.Cmd {
		c := exec.Command(os.Args[0], "-test.run=^TestRecurringChild$")
		c.Dir = data
		c.Env = []string{"KM_TEST_CHILD=" + op, "PODCAST_CANONICAL_ADMISSIONS=1", "PODCAST_CANONICAL_CONSENTED_OWNERS=" + who, "HISTORY_PATH=" + filepath.Join(data, "history.json"), "AUTH_PATH=" + filepath.Join(data, "auth.json"), "PODCAST_WORKER_URL=" + worker.URL, "PODCAST_WORKER_TOKEN_FILE=" + filepath.Join(data, "token"), "PORT=" + strings.Split(addr, ":")[1], "KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN=" + key, "GORACE=atexit_sleep_ms=0"}
		return c
	}
	key, attempt := testForwardKey, testAttempt
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	for i := range 3 {
		c := child("serve", key, owner)
		c.Stderr = os.Stderr
		must(c.Start())
		defer c.Process.Kill()
		held := waitDrainRecord(t, filepath.Join(root, "held.json"))
		if held.PID != c.Process.Pid {
			t.Fatal("wrong generation")
		}
		if err := child("serve", key, owner).Run(); err == nil {
			t.Fatal("parallel writer")
		}
		publishFixture(t, root, "activate.json", string(forwardWire(key, "activate", attempt, fmt.Sprintf(":%s:%d", held.Generation, held.PID))))
		sign := func(op, n string) string {
			m := hmac.New(sha256.New, []byte(key))
			fmt.Fprintf(m, "%s-v2:%s:%s", op, held.Generation, n)
			return fmt.Sprintf("%x", m.Sum(nil))
		}
		call := func(method, path, n, proof string) string {
			r, e := http.NewRequest(method, "http://"+addr+path, nil)
			must(e)
			r.Header.Set("X-Forward-Nonce", n)
			r.Header.Set("X-Forward-Proof", proof)
			resp, e := client.Do(r)
			if e != nil {
				return "offline"
			}
			defer resp.Body.Close()
			if resp.StatusCode != 200 {
				return resp.Status
			}
			b, e := io.ReadAll(resp.Body)
			must(e)
			return string(b)
		}
		deadline := time.Now().Add(6 * time.Second)
		for call("GET", "/internal/forward-ready", attempt, sign("probe", attempt)) != sign("ready", attempt) {
			if time.Now().After(deadline) {
				t.Fatal("not ready")
			}
			time.Sleep(20 * time.Millisecond)
		}
		if call("GET", "/v1/podcasts", "", "") != "401 Unauthorized" {
			t.Fatal("guest access")
		}
		r, err := http.NewRequest("GET", "http://"+addr+"/v1/podcasts", nil)
		must(err)
		r.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(r)
		must(err)
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		must(err)
		if resp.StatusCode != 200 || !bytes.Contains(body, []byte(`"double"`)) {
			t.Fatal("owner session lost", resp.StatusCode)
		}
		if call("POST", "/internal/forward-idle", attempt, "bad") != "401 Unauthorized" {
			t.Fatal("unprotected fence")
		}
		if i == 2 {
			must(c.Process.Signal(syscall.SIGTERM))
			must(c.Wait())
			if _, err := os.Lstat(filepath.Join(root, "replacement.json")); !os.IsNotExist(err) {
				t.Fatal("signal bypassed conditional fence")
			}
			break
		}
		idle := func(n, s string) string { return call("POST", "/internal/forward-idle", n, s) }
		if child("recurring-check", "", "missing").Run() == nil {
			t.Fatal("preview accepted absent owner")
		}
		if e := child("recurring-check", "", owner).Run(); e != nil {
			t.Fatal("candidate preview failed", e)
		}
		publishFixture(t, filepath.Dir(jobs), "jobs.json", `{"unexpected":1,`+string(before[1:]))
		if idle(attempt, sign("prepare", attempt)) != sign("busy", attempt) {
			t.Fatal("accepted incompatible scheduler wire")
		}
		publishFixture(t, filepath.Dir(jobs), "jobs.json", string(before))
		var ticket string
		for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("idle budget exhausted")
			}
			nonce := fmt.Sprintf("%x", sha256.Sum256([]byte(randomAuthToken())))
			proof := idle(nonce, sign("prepare", nonce))
			if proof == sign("busy", nonce) {
				continue
			}
			if len(proof) != 128 || proof[64:] != sign("idle", nonce+":"+proof[:64]) {
				t.Fatal("not idle", proof)
			}
			ticket = proof[:64]
			stamp := fmt.Sprint(time.Now().Unix()+60) + ":"
			result := idle(ticket, stamp+sign("fence", stamp+ticket))
			if result == sign("busy", ticket) {
				continue
			}
			if result != sign("fenced", ticket) {
				t.Fatal("uncertain fence")
			}
			break
		}
		ack := waitDrainRecord(t, filepath.Join(root, "complete.json"))
		if ack.State != "complete" {
			t.Fatal("invalid acknowledgement")
		}
		ack.State = "held"
		if ack != held {
			t.Fatal("wrong complete")
		}
		next, req := fmt.Sprintf("%064x", i+1), fmt.Sprintf("%064x", i+11)
		handoff := func(who, challenge string) error {
			h := child("recurring-handoff", "", who)
			h.Stdin = strings.NewReader(strings.Join([]string{key, attempt, held.Generation, challenge, next, req}, "\n") + "\n")
			return h.Run()
		}
		if handoff(owner, ticket) == nil {
			t.Fatal("writer lock ignored")
		}
		must(c.Process.Signal(syscall.SIGTERM))
		must(c.Wait())
		if handoff("other", ticket) == nil || handoff(owner, attempt) == nil {
			t.Fatal("unbound handoff")
		}
		lock := filepath.Join(root, "process.lock")
		must(os.Rename(lock, lock+".original"))
		must(os.WriteFile(lock, nil, 0600))
		if handoff(owner, ticket) == nil {
			t.Fatal("accepted substituted writer lock")
		}
		must(os.Rename(lock+".original", lock))
		must(os.WriteFile(jobs, append(bytes.Clone(before), '\n'), 0600))
		if handoff(owner, ticket) == nil {
			t.Fatal("accepted drift since drain")
		}
		must(os.WriteFile(jobs, before, 0600))
		must(handoff(owner, ticket))
		for _, name := range []string{"process", "held", "maintenance", "complete", "replacement", "admitted"} {
			_, err := os.Stat(filepath.Join(root, "retired", attempt, name+".json"))
			must(err)
		}
		if handoff(owner, ticket) == nil {
			t.Fatal("handoff replay")
		}
		if child("serve", key, owner).Run() == nil {
			t.Fatal("old writer restarted")
		}
		if child("serve", next, "other").Run() == nil {
			t.Fatal("wrong owner")
		}
		key, attempt = next, req
	}
	after, err := os.ReadFile(jobs)
	must(err)
	if !bytes.Equal(before, after) {
		t.Fatal("job or quota changed")
	}
}
