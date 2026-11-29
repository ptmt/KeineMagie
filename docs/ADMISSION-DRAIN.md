# Future positive admission and drain protocol

This is a local implementation for a **future binary containing this change**.
It has not been deployed. It does not make the initial transition from
**`cb114fce`** safe; see the separate bootstrap limitation below.

The runtime uses one irreversible admission gate around the entire HTTP handler
(before browser/auth processing, including health, static files, OPTIONS, and
unknown routes), podcast startup recovery and processing batches, automatic feed
refresh claims, and retention sweeps. A claim admitted before the fence may finish
its transaction and work naturally. Later batches and claims cannot enter;
a readiness probe started earlier cannot authorize a later podcast claim.
Manual feed refresh children belong to their already admitted HTTP request.

Admission linearizes at the gate's mutex-protected decision, separately from OS
signal delivery and durable job publication. The runtime binds its signal queue
before the first startup sweep or producer registration. Binding and every later
admission consume already queued signals under that same mutex and fence before
accepting work; the control loop also consumes signals while the service is idle.
Thus a signal queued during initialization cannot be bypassed by startup workers
or HTTP. A signal delivered concurrently with a gate decision may be handled after
that decision: work already admitted may still publish its claim and settle after
the fence. Sending a signal is not itself proof that admission is fenced, nor is
it a completion acknowledgment. A podcast readiness poll owns only its poll;
a separate job admission after readiness must succeed before a claim can start.

The gate stops idle loops without canceling admitted operation contexts. HTTP
`Shutdown(context.Background())` closes the listener and waits for requests;
worker admission remains held through processing, persistence, cleanup, and joins.
Feed fan-out already joins its children. Podcast cancellation watchers and the
Dictation WebSocket cancellation callback now also join before their parents
return. No drain deadline, forced exit, new paid retry, cancellation, receipt
refund, ledger migration, or quota change is introduced. Existing client
cancellation and operation-specific deadlines still apply.

## Local control files and signals

The directory is **`<directory of effective HISTORY_PATH>/lifecycle`**, resolved
in the server's filesystem and working directory. With the existing container
path `/app/data/history.json`, it is `/app/data/lifecycle`. Keep it on the same
persistent local volume across generations, private to the service/operator;
new directories are 0700 and files 0600. Do not relocate the data root, use an
empty replacement volume, delete runtime files, or launch an unfenced old binary
to bypass maintenance. Advisory locks require a local filesystem and cooperating
processes. This protocol controls this backend generation, not arbitrary other
programs accessing the same data or worker.

- `process.lock`: held exclusively for the runtime's lifetime. A second runtime
  using the same directory refuses startup. Never unlink this lock file.
- `process.json`: version 1, PID in the **server's PID namespace**, random
  `generation`, and `state: "running"`. Written before starting application work;
  it identifies the instance, not readiness. Its presence (or inability to inspect
  it) blocks startup, even if `maintenance.json` was never published. It remains
  the prior generation's restart barrier after crashes, initialization failures,
  and failed fence persistence. Closing the process lock never clears it. Every
  replacement after a recorded generation, including an ordinary crash/restart,
  therefore requires explicit offline clearance; there is no automatic restart.
- `maintenance.json`: same identity, `state: "fenced"`. Persists through stop,
  crash, and replacement attempts. Its presence (or inability to inspect it)
  refuses startup **before retention, handler construction, or worker startup**.
- `complete.json`: same identity, `state: "complete"`. This is the only positive
  drain acknowledgment. Publication uses private temporary files, file sync,
  atomic rename, and directory sync. The publisher verifies the matching
  persistent maintenance record and zero active application work first. A failed
  directory sync removes a positive acknowledgment but preserves negative records;
  a failed fence publication also leaves the previously synced `process.json`.

`SIGUSR1` requests maintenance. `SIGTERM` or `SIGINT` requests drain **and stop**.
Repeated signals never force an early exit. After `SIGUSR1`, both successful and
failed drains remain alive and fenced until an explicit stop signal. Repeated
`SIGUSR1` does not retry a failed drain or reopen admission. A stop received while
work is active is remembered and honored only after all local work joins.

## Operator sequence for a binary that supports this protocol

1. Identify the exact executable/container instance and its effective data mount,
   `HISTORY_PATH`, PID namespace, and current generation. Capture `process.json`
   locally. Ensure it belongs to that actual running instance; a JSON PID alone
   is not sufficient identification. Disable health-triggered replacement and
   automated rollout/restart while doing maintenance. Use the actual binary PID,
   not a `go run`, shell, or orchestration wrapper PID. Health will become
   unavailable during drain.
2. In that PID namespace, send `kill -USR1 "$PID"` to the verified backend.
   Wait for **`complete.json`**. A stopped listener, 503, missing health response,
   successful signal delivery, zero-job snapshot, or `maintenance.json` by itself
   is **not** completion. Admission rejects with no-store 503 before listener
   shutdown; afterwards connections may simply fail.
3. Accept acknowledgment only when **all three records** have version 1 and
   identical PID and nonempty generation matching the captured current instance;
   their states must be `running`, `fenced`, and `complete` respectively. Recheck
   the actual process identity and persistent mount. The process must still be
   alive in maintenance. Never accept an old file based only on its existence,
   timestamp, PID, or an old generation. No acknowledgment means no permission
   to proceed with an operation requiring quiescence.
4. The acknowledgment means all admitted backend work has returned, its child
   work has joined, HTTP shutdown and Serve have returned, and worker loops and
   retention are stopped. If a private podcast worker is configured, its existing
   authenticated readiness check must also confirm idle/capacity after the join.
   An error, busy worker, or check timeout withholds acknowledgment. No new paid
   request is made by this check. The private worker must have this backend as
   its sole orchestrator; the protocol does not fence an independent worker client.
   This is a one-shot v1 readiness/idle check, not a remote generation fence. A
   transient check failure permanently withholds this drain's acknowledgment.
   Older v1 workers can pass readiness without supporting resumable transcription;
   readiness does not establish that newer capability or actual remote completion.
5. Perform only the separately authorized maintenance while the backend remains
   alive and fenced. Preserve all owner/config/secret/cache data, checkpoints,
   receipt evidence and ledgers. **Coach10 and Dictation10 remain separate**:
   Coach uses `coach-transcription-budget.json`; Dictation uses its existing
   `dictations/paid-months` ledger and other existing budget files. Do not merge,
   reset, refund, replay, or infer successful payment from the drain record.
6. When explicitly ready to stop, send `kill -TERM "$PID"` to the same verified
   process and wait for its exit. Keep restart automation disabled. The
   persistent maintenance marker still blocks a replacement binary from admitting.
7. Resuming service is a separate, explicit offline action: verify the old process
   has exited, acquire the existing `process.lock` exclusively without unlinking
   it, verify the records' generation, remove **only** `complete.json`,
   `maintenance.json`, and `process.json`, and sync the lifecycle directory. Release that lock, then
   start the intended verified binary with the unchanged paths/volumes/config.
   Observe its **new generation**. Do not clear markers while any generation is
   running, and do not clear a failed/incomplete drain as if it had succeeded.
   A failed drain needs diagnosis and a separately justified recovery decision.

Filesystem/lock/configuration/retention failures fence admission and prevent a
positive acknowledgment. Expected unsubscribe, cancellation, and stale claim
outcomes do not fence the service. Job fetch/inference failures and operation
deadlines retain ordinary durable failed/resumable outcomes; they do not disable
unrelated admissions. Publication,
HTTP shutdown, and final worker-check failures also prevent acknowledgment.
Ordinary request errors and durable terminal job outcomes are not claims of
successful provider completion: drain proves quiescence, not successful inference.
Uncertain paid receipts retain their existing conservative accounting. A hung
request, store lock, watcher, decoder, or worker prevents completion indefinitely;
there is no timer that turns uncertainty into a successful stop. External
SIGKILL, power loss, or a supervisor's forced kill cannot be made graceful by
this code and must not be used as evidence of drain completion.

## Separate bootstrap limitation: `cb114fce`

**`cb114fce` lacks this mechanism.** It has no positive all-admission fence,
HTTP shutdown, or complete worker join/acknowledgment protocol. Sending SIGUSR1
to that old executable is not a drain request and can terminate it. Absence of
these files, observed idleness, HTTP polling, or acquiring selected ledger/job
locks does not establish that all HTTP admissions, scheduler claims, retention,
and admitted paid work have stopped. A future binary cannot retroactively
acknowledge its predecessor's work.

The first installation therefore remains a separate **unresolved operational
bootstrap problem**, requiring independently authorized fencing and proof of
quiescence for that old process and its callers/background activity. This change
supplies no executable bootstrap procedure and makes no bootstrap-safety claim.
Do not recreate/restart the old service just to install this mechanism on the
strength of this document.

## Workflow boundary

Inspected repository workflows and existing deployment notes locally:
`.github/workflows/server-docker.yml` builds amd64/arm64 images and publishes on
matching main pushes; pull requests build without publishing. The existing
`docs/DEPLOYMENT-LOCAL.md` says the durable override must be included explicitly
and that normal `tinyserve deploy` local-image support was not established;
`docs/DEPLOYMENT.md` records historical base-plus-override releases. Those are
historical workflow records, not a current production-state inspection or a
positive bootstrap proof. A build, push, CI success, image publication, supported
registry workflow, and safe runtime transition are separate facts. None was
performed here. No production contact, existing-container operation, paid
network, UI/simulator, dispatch, push, or publication is part of this work.

## Verified local results (2026-11-29)

The integrated future implementation was independently approved after correcting
four review findings: queued startup signals, post-readiness queued-job admission,
normal cancellation/unsubscribe outcomes, and durable restart barriers after
fence publication failure. `drain-code-final-review.txt` records the independent
approval and explicitly does **not** approve bootstrapping the existing binary.

Executed outside the subordinate sandbox, from `server/`:

```sh
go test -race -count=1 -timeout=10m ./...
# PASS: ok diktat/server 176.373s
go vet ./...
# PASS: exit 0
go test -race -count=10 -run '^TestDrain' ./...
# PASS: ok diktat/server 21.159s
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o <private-receipts>/future-server-linux-arm64 .
# PASS: actual Linux arm64 executable exercised below.
```

The executable was mounted into the exact deployed runtime base, retaining its
nonroot user, with a disposable Linux volume and network-disabled synthetic
loopback peers. Real `/tts` and background podcast processing both entered held
operations. SIGUSR1 persisted the fence but withheld completion; finishing HTTP
alone still withheld completion. Releasing the synthetic recognition peer with
HTTP 503 allowed ordinary durable failure settlement, followed by a matching
positive completion record. The service stayed alive/fenced, explicit TERM
exited 0, and restart was rejected by persistent lifecycle state. This is actual
application-process behavior with **synthetic remote recognition**, not an actual
ML worker, paid provider, registry release image, or first-install proof.

Evidence root: `/Users/tinyserve/Projects/KeineMagie-camera-episode-receipts/`:

- `future-drain-20261129T222037Z/result.json`, `verify-future-drain.py`.
- `drain-go-race-final.log`, `drain-targeted-final.log`.
- `drain-code-independent-review.txt` (initial findings preserved),
  `drain-code-final-review.txt` (accepted integrated code).
- `drain-bootstrap-findings.md`, `drain-bootstrap-independent-review.txt`,
  `exact-drain-20261129T220439Z/result.json` (old binary fails to drain).

Earlier TDD observations caught post-fence HTTP admission, false remote-worker
completion, missing persistent fence, and a queued claim crossing readiness.
The subordinate sandbox later denied cache writes/loopback listeners/shared Git
metadata. Those failures are preserved in its summaries, not reported as passing
tests or as a production permission denial. The final race/vet/runtime results
above supersede its incomplete validation. Follow-up regression tests were
executed by the parent after the subordinate wrote them; do not misstate that
chronology as an independently observed test-first sequence.

Accepted native/browser feature tests are reused unchanged: this follow-up edits
only server lifecycle and its tests/docs; no new simulator runs or UI changes.
No source push, workflow dispatch, production restart, ledger mutation, or paid
acceptance call was performed. The first handoff remains blocked under the
current no-job-interruption constraint; see `DEPLOYMENT-BOOTSTRAP.md`.
