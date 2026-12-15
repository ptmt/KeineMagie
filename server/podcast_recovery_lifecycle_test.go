package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func checkPodcastLifecycle(t *testing.T, st *podcastStore, safe bool) {
	t.Helper()
	root := filepath.Dir(filepath.Dir(st.lock.path))
	cmd := exec.Command("python3", "-I", "-B", "-c", `
import runpy, sys
result = runpy.run_path("../ops/keinemagie_lifecycle.py")["classify"](sys.argv[1])
assert result["podcast_preserved"] == 1 and not result["malformed_files"], result
assert result["safe_to_start"] == (sys.argv[2] == "true"), result
`, root, strconv.FormatBool(safe))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("lifecycle classifier: %v %s", err, out)
	}
}

func TestPodcastGrantLifecycle(t *testing.T) {
	for _, phase := range []string{"restart", "cancel", "failed", "canceled"} {
		t.Run(phase, func(t *testing.T) {
			p, _, owner, calls := batchFixture(t, false)
			st := p.store
			rows, e := st.list(owner)
			if e != nil {
				t.Fatal(e)
			}
			j := rows[0]
			in := batchRecoveryRequest{Action: "continue", Token: j.TranslationRecovery.Token}
			now := time.Now()
			if phase == "failed" || phase == "canceled" {
				d, e := st.read()
				if e != nil {
					t.Fatal(e)
				}
				r := &d.Jobs[0]
				r.State, r.ResumePending, r.Claim, r.Lease = phase, true, "", time.Time{}
				if e = st.write(d); e != nil {
					t.Fatal(e)
				}
				checkPodcastLifecycle(t, st, false)
				if _, e = st.queueTranslation(owner, j.ID, in, now); e != errTranslationConflict {
					t.Fatal("poisoned generation usable before repair", e)
				}
			} else {
				if _, e = st.queueTranslation(owner, j.ID, in, now); e != nil {
					t.Fatal(e)
				}
				if phase == "cancel" {
					if _, e = st.mutate(owner, j.ID, "cancel", now); e != nil {
						t.Fatal(e)
					}
				}
			}
			if phase != "cancel" {
				st, e = openPodcastStore(st.lock.path)
				if e != nil {
					t.Fatal(e)
				}
				if e = st.recoverInterrupted(now); e != nil {
					t.Fatal(e)
				}
			}
			if c, e := st.claim(now.Add(time.Hour)); e != nil || c.ID != "" {
				t.Fatal("replayed", e)
			}
			checkPodcastLifecycle(t, st, true)
			rows, e = st.list(owner)
			if e != nil {
				t.Fatal(e)
			}
			got := rows[0]
			if got.State != "failed" || got.ResumePending || got.Claim != "" || !got.Lease.IsZero() || got.Journal.Queued != nil || got.TranslationRecovery == nil || got.TranslationRecovery.Token == in.Token || !reflect.DeepEqual(got.Journal.Attempts, j.Journal.Attempts) || !reflect.DeepEqual(got.Segments, j.Segments) || len(*calls) != 1 {
				t.Fatal("unsafe recovery", got.State, got.ResumePending)
			}
			if _, e = st.queueTranslation(owner, j.ID, in, now); e != errTranslationConflict {
				t.Fatal("stale authorization", e)
			}
		})
	}
}

func checkOwnerRetention(t *testing.T, p *podcastService, token, id string) {
	t.Helper()
	for _, suffix := range []string{"", "/" + id} {
		req := httptest.NewRequest("GET", "/v1/podcasts"+suffix, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		p.handle(w, req)
		type item struct {
			ID         string
			Prohibited bool `json:"deletion_prohibited"`
		}
		var body struct {
			item
			Items []item
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil {
			t.Fatal("owner read", w.Code)
		}
		found := false
		for _, row := range append(body.Items, body.item) {
			if row.ID == id && row.Prohibited {
				found = true
			}
		}
		if !found {
			t.Errorf("missing deletion prohibition on %q for %s", suffix, id)
		}
	}
	raw, e := os.ReadFile(p.store.lock.path)
	if e != nil || strings.Contains(string(raw), "deletion_prohibited") {
		t.Fatal("persisted projection", e)
	}
}

func TestPodcastRetentionTwin(t *testing.T) {
	p, token, owner, _ := batchFixture(t, false)
	d, e := p.store.read()
	if e != nil {
		t.Fatal(e)
	}
	twin := d.Jobs[0]
	twin.ID, twin.Journal, twin.TranslationPending = "twin", nil, false
	d.Jobs = append(d.Jobs, twin)
	if e = p.store.write(d); e != nil {
		t.Fatal(e)
	}
	checkOwnerRetention(t, p, token, twin.ID)
	// Round-trip a projected row through the writer as well.
	rows, e := p.store.list(owner)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range rows {
		if row.ID == twin.ID {
			d.Jobs[1].podcastJob = row
		}
	}
	if e = p.store.write(d); e != nil {
		t.Fatal(e)
	}
	checkOwnerRetention(t, p, token, twin.ID)
	if _, e = p.store.mutate(owner, twin.ID, "delete", time.Now()); e == nil {
		t.Fatal("deleted twin")
	}
	// A retained summary replacement also protects a clean sibling.
	d.Jobs[0].Journal, d.Jobs[0].TranslationPending = nil, false
	d.Jobs[0].SummaryWork = &podcastSummaryWork{Recovery: &podcastSummaryRecovery{PreviousWork: &podcastSummaryWork{Attempted: true}}}
	if e = p.store.write(d); e != nil {
		t.Fatal(e)
	}
	checkOwnerRetention(t, p, token, twin.ID)
	if _, e = p.store.mutate(owner, twin.ID, "delete", time.Now()); e == nil {
		t.Fatal("deleted summary twin")
	}
	d.Jobs[0].Owner = "different-owner"
	if e = p.store.write(d); e != nil {
		t.Fatal(e)
	}
	rows, e = p.store.list(owner)
	if e != nil || len(rows) != 1 || rows[0].DeletionProhibited {
		t.Fatal("cross-owner retention", e)
	}
	if _, e = p.store.mutate(owner, twin.ID, "delete", time.Now()); e != nil {
		t.Fatal(e)
	}
}

func TestPodcastRejectedLastBatch(t *testing.T) {
	p, token, owner, calls := batchFixture(t, false, 429)
	load := func() podcastJob {
		r, e := p.store.list(owner)
		if e != nil {
			t.Fatal(e)
		}
		return r[0]
	}
	j := load()
	run := func(index int) {
		t.Helper()
		v := load().TranslationRecovery
		if v == nil {
			t.Fatal("lost recovery")
		}
		in := batchRecoveryRequest{Action: "continue", Token: v.Token}
		if index >= len(v.Blocked) {
			t.Fatal("missing blocked batch", index)
		}
		if index >= 0 {
			in.Action, in.BatchID, in.ConfirmDuplicate = "retry", v.Blocked[index].BatchID, true
		}
		if _, e := p.store.queueTranslation(owner, j.ID, in, time.Now()); e != nil {
			t.Fatal(e)
		}
		c, e := p.store.claim(time.Now())
		if e != nil || c.ID != j.ID {
			t.Fatal("claim", e)
		}
		p.process(context.Background(), c)
		if _, e = p.store.queueTranslation(owner, j.ID, in, time.Now()); e != errTranslationConflict {
			t.Fatal("reused token", e)
		}
	}
	// The first continuation gets a definite 429. Finish untouched batches,
	// then explicitly replace the earlier unknown send before the rejection.
	run(-1)
	run(-1)
	if len(*calls) != 6 {
		t.Fatal("unexpected continuation", len(*calls))
	}
	run(1)
	v := load().TranslationRecovery
	if len(*calls) != 7 || v == nil || v.ContinueBatches != 0 || len(v.Blocked) != 1 || v.Blocked[0].Cause != "definite_rejection" || !reflect.DeepEqual((*calls)[0], (*calls)[6]) {
		t.Fatal("last gap stranded")
	}
	if _, e := p.store.queueTranslation(owner, j.ID, batchRecoveryRequest{Action: "continue", Token: v.Token}, time.Now()); e != errTranslationConflict {
		t.Fatal("continued rejected batch", e)
	}
	retry := batchRecoveryRequest{Action: "retry", Token: v.Token, BatchID: v.Blocked[0].BatchID}
	if _, e := p.store.queueTranslation(owner, j.ID, retry, time.Now()); e != errTranslationConflict {
		t.Fatal("unconfirmed last batch", e)
	}
	run(0)
	var e error
	p.store, e = openPodcastStore(p.store.lock.path)
	if e != nil {
		t.Fatal(e)
	}
	if e = p.store.recoverInterrupted(time.Now()); e != nil {
		t.Fatal(e)
	}
	if c, e := p.store.claim(time.Now().Add(time.Hour)); e != nil || c.ID != "" {
		t.Fatal("restart replay", e)
	}
	retry.ConfirmDuplicate = true
	if _, e = p.store.queueTranslation(owner, j.ID, retry, time.Now()); e != errTranslationConflict {
		t.Fatal("replayed after restart", e)
	}
	done := load()
	if len(*calls) != 8 || !reflect.DeepEqual((*calls)[1], (*calls)[7]) || done.State != "completed" || done.TranslationPending || done.Journal.Queued != nil || done.ResumePending || done.TranslationRecovery != nil || !done.Journal.uncertain() || !podcastSummaryCheckpointReady(done) {
		t.Fatal("incorrect settlement")
	}
	checkPodcastLifecycle(t, p.store, true)
	checkOwnerRetention(t, p, token, j.ID)
	if _, e = p.store.mutate(owner, j.ID, "delete", time.Now()); e == nil {
		t.Fatal("lost retained uncertainty")
	}
}

func TestPodcastRetentionLegacy(t *testing.T) {
	p, token, owner, _ := batchFixture(t, false)
	d, e := p.store.read()
	if e != nil {
		t.Fatal(e)
	}
	row := &d.Jobs[0]
	row.Journal, row.RecoveryPolicy, row.TranslationPending = nil, 0, false
	if e = p.store.write(d); e != nil {
		t.Fatal(e)
	}
	checkOwnerRetention(t, p, token, row.ID)
	if _, e = p.store.mutate(owner, row.ID, "delete", time.Now()); e == nil {
		t.Fatal("deleted legacy uncertainty")
	}
}
