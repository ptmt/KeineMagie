# Local first migration: policy 2 / restart-1

This is a **one-way local experiment**, not an installed receiver, a production
command, or `km-compatible-v1` evidence. The policy-2 writer can persist a
journal the predecessor rejects. Do not mark the prior-reader/writer check
true, feed this result into ordinary admission, or attempt a data rollback.
No existing gate imports this code.

## Reproduce

On the ARM64 Docker test host, with the two cached test images and the
original offline acceptance directory (`receipt.zip`, index, ARM64 manifest,
config, all `layerN` files, `inspect.json`, extracted `published`, `fwd/prior`,
`fwd/suite`, `fixtures/next`, checksummed Go module cache in `input/mod`):

```sh
bash ops/tests/policy2_local.sh "$ACCEPTANCE_DIRECTORY"
```

The fixture builds and process-only cases use network-none containers and
executable tmpfs. The Docker cutover uses the isolated sandbox below. No
host mounts, published ports or pulls. It checks the pinned receipt, OCI index → ARM64 manifest → config,
each layer and its unpacked digest, Docker inspection and the sole server
entry against the extracted executable. This is not a fresh registry attestation. `prior` is the recorded Linux rebuild of 2e132740,
not an extraction from a running service. `published` is the extracted
86bd783 server. The first Go probe actually rewrites the mixed six-job
fixture with the predecessor's store and exercises interrupted recovery and
claim. The second uses a synthetic transport to produce a real unknown
policy-2 batch and its 15-attempt quota, in a **different** fixture.

## Invariants and limits

`policy2_first.py` runs in a process separate from the controller. It only
accepts first `observe` or explicit `recover`, never a compatibility flag.
The local supervisor serializes sessions, verifies the prior process binary,
runs the exact target's forward validator and restart preview, then publishes
a no-clobber, synced floor outside the six stores **before** reporting ready.
It binds the published target, denied predecessor, private attempt digest,
volume and lock identities. The launch guard always denies everything except
the pinned target, even on a fresh instance. It requires the floor, one-use
signed forward intent and fresh preflight, and records launch consumption
before executing a sealed snapshot. An ambiguous launch is not retried.
Missing, replaced or inconsistent evidence must fail closed; never remove
the floor after success. No old image is a recovery candidate.

The unchanged helper owns positive drain, locked validation, six backups,
proof authentication, held launch and challenge verification. SIGKILL of the
controller after intent publication permits an explicit recovery with the
original unexpired binding, not another migration. Death at the pending
activation challenge requires revalidating proof, locks, archive and stores,
the same held target and a new challenge. Admission and health are checked
separately. Tests cover process death, not power loss. A killed **admitted
writer** is different: even a passing `recurring-check` does not clear a stale
process record. That path stays stopped for separately reviewed offline
recovery. No stale evidence is deleted or stale quota restored.

The test supervisor enforces policy for its own launch path. Same-UID test
processes are not an OS security boundary. Do not use this on real data.
Before real use an independent protected host owner must enforce the floor
across every start, rollback, apply, webhook, direct runtime and reboot path,
including controller loss; exclude competing writers; and protect guard state,
helper, tokens, backups and mount identities. The host adapter below cannot provide that exclusion itself.
Real worker readiness, private routing, ingress fencing and external health
remain untested. Future compatible releases still need their own ordinary
admission against a policy-aware predecessor.

## Private host integration (not installed)

`policy2_admin.transition(config, archive)` is an internal entry for a protected
launcher with umask 077. No CLI, approval generator, installer or fallback.
Use only immutable trusted code and configuration. It consumes the existing
root publication manifest (`restart-1` describes the **target runtime**),
production v2 subject, independent report/review and consent. The separately
pinned artifact must instead describe `first-policy2-restart-1`, the exact
predecessor and successor, and explicitly mark both `unchanged_store_contract`
and `prior_reader_and_writer_compatible` **false**. The first-only checks in
`accept` replace neither the runner's positive checks nor any recurring rule.
An ordinary artifact cannot enter this path; this artifact cannot enter ordinary
admission. No real acceptance or authority files are produced by these tests.

The adapter preserves `first_host.publication` (including exact current main,
workflow history and receipt), source pins, guard and activation provenance.
The archive is not the trust root. The exact target and helper images must
already be available for the read-only previews. `release_admission.dispatch`
compares the two observations across acquisition. Before entering the unchanged
`host_runner` → `forward_host.cutover`, the adapter writes an exclusive, synced
`policy2-only.json` in deployment state, requires independent target-only
commitment and readback, and rechecks captured evidence. This file is a local
witness, **not** control of Docker. The runner separately consumes its attempt,
fences ingress, requires positive generation ACK and confirmation before TERM,
verifies six locked archives and signed intent, starts held and challenges the
exact replacement before activation. Never remove the witness on failure.

### Explicit missing prerequisite

An independent service owner must provide `/Library/Keinemagie/first-authority.sock`.
The client authenticates the endpoint by root ownership and protected directory
ancestry. This assumes trusted administrators, no writable ACLs, and protected
launcher, interpreter, inputs, deployment and runtime. The broker must authenticate
the caller and independently compare the exact service, reviewed host code hashes,
policy, subject, review/report, consent, expiry and current observation against its
own authorization. Self-reported hashes, a guard status or an echo server are not
such authorization. No broker is supplied or inferred from the installed guard.

One connection per operation: compact JSON line with `operation`, random `nonce`
and `record` (binding, service, policy, adapter hashes, session, incident digest or
null). Only the exact compact affirmative `authorized` response bound by
`request_sha256` to the request excluding LF succeeds. `acquire` must durably
exclude competing service writes; `check` verifies custody; `commit-target-only`
must durably prohibit *every* reopening of the predecessor before `readback`.
The already-running predecessor may only continue to the reviewed drain. The
owner must enforce unique session, denial of old start/apply/rollback/reboot,
protected publication and inputs, and custody through the entire runner even
on client loss. The pinned runner does not poll this socket mid-cutover. No
auto-release or retry on timeout, ambiguous response or failure. A partial
commit requires external reconciliation, not deleting records.

`recover-held` requires separate authorization bound to the exact incident file,
original unexpired commitment and consumed attempt. The unchanged `host.recover`
requires the private running held identity, proof and incident review. It does
not launch a missing target, recover a dead admitted process or reopen the old
one. Recovery *before* held launch is exercised only by the disposable supervisor.

### Test boundary

`test_host_cutover` runs admission dispatch, controller, helper and a synthetic
readiness worker in a disposable observer. `policy2_docker.py` handles fixed
verbs over stdin/stdout, not a Docker socket mount. The prior and guarded
published executables run in distinct nonroot containers sharing the observer's
PID namespace, six fresh store volumes and a seventh lab volume for code,
backup and guard state. A network-none initializer sets volume ownership.
Both Docker bridges are internal. The test disconnects the prior from edge,
drains and stops it, archives all six stores, replaces it privately, verifies
signed generation readiness and checks health/401 from an edge-only client
after reconnect. Cleanup removes and checks only the random run label.

This tests the pinned binaries inside cached Python harnesses, not Compose
or production image configuration. PID mapping, service exclusion authority,
worker idleness and public TLS/proxy routing remain test substitutes.
`tests/test_policy2_admin.py` separately exercises the host handoff with mocked
external inputs/runner and rejection of an untrusted socket. Neither test proves
installed authority, actual private volumes, current publication eligibility,
production ingress, a complete live handoff or reboot exclusion.
