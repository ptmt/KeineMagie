# KeineMagie lifecycle owner

[Standard TinyServe delivery](TINYSERVE_DEPLOY.md) requires an ordinary service; it cannot upgrade a protected writer.

For an already-activated canonical owner, see [Forward v2](FORWARD.md).
The ordinary deploy/bootstrap paths are not canonical ON upgrade paths.
The candidate requires separate artifact acceptance, review and authorization.

`keinemagie_lifecycle.py` is the host CLI for the `keinemagie` managedCompose
exception. It uses the existing `tinyserve` project, original `BASE`, complete
`OVERRIDE`, and a durable `compose.lifecycle.yml` layer in the deployment directory.
It applies only `keinemagie` with `up -d --no-deps --pull never`. There is no rollback,
forced termination, pruning, ledger repair, refund, or ambiguous-resume command.

Bootstrap authorization applies once to source
`cb114fce341425b741f54c9478dd70c3e1a14806`, image
`sha256:78a8ff8598aa96d67b1e2b83d07b8ca24f90f2ae7208f011eabb386eb971bc6b`.
It is consumed durably before TERM; failure does not reset it. Every future
`deploy` requires live, same-generation `process.json` (running),
`maintenance.json` (fenced), and `complete.json` (complete), read again immediately
before TERM. A timeout leaves the fence, never means ACK, and never escalates to
KILL. Worker readiness/idle is an additional check, never a substitute for ACK.

## Installation and artifact evidence

The other agent's tinyserved guard must first be installed durably. This runner
does not install or modify the daemon. A temporary process is insufficient.
The private `--guard-installation` JSON pins the independently reviewed install:

```json
{
  "binary": "/absolute/path/to/installed/tinyserved",
  "binary_sha256": "<reviewed installed binary SHA-256>",
  "launcher": "/absolute/path/to/installed/tinyserved",
  "launcher_sha256": "<reviewed launcher SHA-256>",
  "plist": "/absolute/path/to/LaunchAgents/org.example.tinyserve.plist",
  "plist_sha256": "<reviewed plist SHA-256>",
  "launchd_label": "org.example.tinyserve"
}
```

Absent `launchd_domain` (or `"gui"`) selects only `gui/<uid>/<label>`. The
LaunchAgent must name the pinned launcher in `ProgramArguments[0]`, enable
`RunAtLoad` and `KeepAlive`, and be running from that plist. A separately
pinned legacy wrapper must have both exec paths pointing to the pinned binary.
The local HTTP `--guard-url` must end in `/status`.

For Tinyserve `36a67bb` first authority, a **new** reviewed installation must
explicitly include `"launchd_domain": "system"`, label `dev.tinyserve.daemon`,
plist `/Library/LaunchDaemons/dev.tinyserve.daemon.plist`, and the same reviewed
`/Library/Keinemagie/tinyserved` path and digest for binary and launcher. Follow
Tinyserve's `docs/FIRST_AUTHORITY.md` and customized `first-authority.plist`.
The guard checks protected root-owned nodes, the nonroot `first-launchd` job,
loaded arguments, environment and socket, and the same PID, executable inode
and listener ownership around direct `http://127.0.0.1:7070/status` readback.
Unknown domains or missing evidence fail closed; neither path probes the other.
This requires a new server publication and independently reviewed host evidence;
never rewrite a prior published runner, guard file or signed subject.

Live readback must advertise exactly:

```json
{"lifecycle_exception":{"service":"keinemagie","mode":"managedCompose","policy_version":"keinemagie-managed-compose-v1","automatic_up_excluded":true}}
```

The compiled guard must exclude deploy, webhook, edit-with-deploy, apply, rollback,
and indirect shared-stack recreation of this service/protected resources.
Installation hashes are operator evidence inputs, not signatures or independent
proof of guard correctness. Parent integration must verify the installed binary,
loaded service, guard paths and daemon tests. Readback is repeated at critical
boundaries; no daemon repository changes are made here.

Normal publication must provide successful **Build server docker image** CI for
exactly `--sha`, and an arm64 image pinned as
`ghcr.io/ptmt/diktat-server@sha256:…` with that exact OCI revision. The SHA must
descend from the accepted Camera/Episode commit and every `--allowed-ancestor`
(include the reviewed lifecycle/policy baseline). The runner and protocol source
must match those committed bytes exactly. Uncommitted code cannot pass this gate.

The parent must test the **actual registry artifact** against isolated synthetic
volumes with no production credentials or paid calls: maintenance startup refusal,
full lifecycle/worker ACK, ambiguous receipt preservation, launch-intent consumption
and replay rejection. Preserve commands, results and evidence links privately.
Only after acceptance, supply `--artifact-evidence` with these fields:

```json
{
  "source_sha": "<exact 40-character SHA>",
  "image": "ghcr.io/ptmt/diktat-server@sha256:<digest>",
  "startup_maintenance_refused": true,
  "lifecycle_ack": true,
  "startup_intent_handoff": true,
  "preservation_fixtures": true,
  "no_paid_calls": true
}
```

These are attestations to actual operator evidence. Source tests and fake Docker
fixtures do not establish artifact acceptance. No production lifecycle command or
real-artifact acceptance test has been run in this implementation task.

## Operator command

Run from the integrated reviewed source tree. Receipt/evidence directories must
be private, persistent, and outside that tree. Substitute actual reviewed values:

```sh
python3 ops/keinemagie_lifecycle.py bootstrap \
  --sha "$REVIEWED_SHA" --image "$REVIEWED_DIGEST" --ci-run "$SERVER_CI_RUN" \
  --source "$REVIEWED_SOURCE_TREE" --allowed-ancestor "$LIFECYCLE_BASELINE_SHA" \
  --receipts "$PRIVATE_PERSISTENT_RECEIPTS" \
  --guard-url http://127.0.0.1:9876/status \
  --guard-installation "$PRIVATE_GUARD_INSTALLATION_JSON" \
  --artifact-evidence "$PRIVATE_ARTIFACT_EVIDENCE_JSON"
```

For future generations use `deploy` with the same evidence arguments. Defaults
retain existing base/full override paths. The host uses standalone
`docker-compose`; `--compose-executable` can select another compatible executable.
The durable layer always has `restart: no` and
`networks: !override {podcast_private: {}}`. Startup never declares edge. The runner
reconnects edge only after health and comparisons pass. A short-lived edge
probe container explicitly labeled `traefik.enable=false` triggers Traefik Docker
route rediscovery and polls the actual proxy `/health` with
`Host: keinemagie.tinyserve.org` within a 15-second retry window (2-second requests, 30-second host command limit).
Only a real 200 permits public TLS checks: `/health` 200 and `/v1/history` 401.
Timeouts fail closed. Any release failure disconnects edge and reads back its
absence; failed disconnect/readback creates `FENCE-READBACK-REQUIRED.txt`. A later external restart of a
lifecycle-aware generation is blocked by its existing process record.

The host `lifecycle.lock` flock covers the whole command and cleanup. Compose
hashes are pinned before preflight; resolved volume names/destinations/write modes
and configured environment must match the live backend before stop. Hashes are
rechecked with effective configuration and
the daemon guard before stop, clearance, startup and ingress restoration. The
runner rejects published backend ports, alternate networks, extra private-network
callers, and other running containers writing protected volumes, including bind
source aliases. Full configs, Docker inspection and source/owner evidence remain
private. Credential-bearing command output is never forwarded to the terminal.

After explicit process-exit readback and writer exclusion, the script runs as a
Linux helper in `python:3.12-alpine`: data at `/state`, five other volumes below
`/volumes`, receipts at `/backup`, script at `/runner.py`. It acquires existing
`process.lock` plus existing advisory writer locks and retains them through backup,
classification, lifecycle archival and offline clearance. It never unlinks
`process.lock`. Full tars preserve metadata; inventories are hashed before/after
backup, archive member bytes are compared with source, and every archive is hashed
twice. Config copies are protected by repeated hash readback. Source bytes, dirty
status and binary diff are also preserved. The source bundle is a pre-stop
worktree snapshot, not an atomic live-data backup.

Classification reads authoritative JSON after stop. Only completed/failed
podcasts with valid unique identities and no resume-pending flag qualify. Missing,
malformed, unreadable, queued, active, canceled or unknown jobs retain the **full**
barrier. Quarantine inventories hashed identities without changing jobs. Foreground
pending/prepared/dispatched/intent receipts are inventoried; holds, charges and
original budget bytes remain intact. Classification never proves drain or
permission to retry an uncertain foreground operation.

Under its flock, the helper archives lifecycle records and classification. It
atomically replaces `process.json` with a one-use launch intent **before** removing
maintenance/complete records. The intended backend consumes the private token
under that same lock and atomically replaces the intent with its running record.
There is no interval with neither lock nor marker. Helper EOF after clearance
leaves the intent. Maintenance always blocks startup, including with the token.
Wrong tokens, existing running generations and token replay fail. Lifecycle
ownership is retained for the nonroot backend; lock files are never unlinked.

Before edge restoration, checks cover image/revision, environment, security,
resources, mounts, routing labels, unrelated IDs, a fresh lifecycle generation,
worker idle, internal health and private-route 401. All six durable inventories
are compared after startup and again immediately before edge restoration; only
lifecycle records and advisory lock files are excluded. Every other file must
match exactly except the reviewed Coach JSON path in volume `keinemagie-data`,
whose relative-path SHA-256 is
`77bb58113ae335fe71c478754abab9f38f5eba2a2caeb529cdd95cf636812a83`.
For that path alone, a changed byte hash requires exact size/mode/UID/GID,
before bytes from the fresh digest-verified tar (including member metadata),
and after bytes from a read-only, network-disabled volume container. Both byte
hashes must match their inventories. Duplicate-free, lossless JSON equality
preserves all unknown fields, types, exact numeric lexemes and array order;
object-key order may differ. This is never a generic hash-ignore rule.
Sanitized `serialization-exceptions.startup.json` and
`serialization-exceptions.before-edge.json` retain only the path hash, before/after
byte hashes and reason; full inventories remain private. Unexpected RSS metadata
or receipt-sweep changes still require separate review while fenced. Never resolve a comparison failure by
removing receipts, changing holds or weakening classification.

## Failure, recovery and retention

Original bootstrap and incomplete backups/receipts have **indefinite retention by
default**. There is no pruning. Never remove them to retry or substitute historical
backups for fresh authoritative classification.

An incomplete command records private progress/failure evidence and leaves ingress
fenced where it can confirm the fence. `FENCE-READBACK-REQUIRED.txt` requires private
live inspection because fence confirmation failed. A helper may finish backup
after parent death, retaining its flock and fences; do not kill it or unlink locks.
A started replacement may remain running behind the fence, with its process record
blocking replay after exit.

There is no automatic recovery/resume subcommand. After partial failure preserve
current stores/evidence, inspect container/network/lock/marker state privately, and
review forward recovery with an accepted policy-aware image. Internal helper
subcommands provide the concrete lock/backup/archive/intent protocol, but manual
use requires independently confirmed exit, writer exclusion and current
classification. Never start the original bootstrap image, restore old ledgers,
fabricate completion, erase a running/intent record, reset jobs, refund uncertainty,
or rerun the first interruption. A broader recovery workflow needs separate review.

## Local validation and remaining gates

```sh
python3 -m unittest discover -s ops/tests -v
cd server
GOCACHE=/private/tmp/keinemagie-lifecycle-go-cache \
  go test -race -count=1 -run 'TestOfflineLaunchIntent|TestDrain' .
```

Python fixtures use a stateful fake Docker executable, real helper subprocesses,
temporary volumes, real flock contention, tar/hash checks and EOF interruption.
Host-runner fixtures cover the Coach serialization exception and rejection cases,
both preservation boundaries, actual edge-probe code under optimized Python with synthetic HTTP/time,
public health/auth failures and failure-fence readback. The test harness replaces
only the Coach path hash with a synthetic path; a separate test pins the production
constant. No fixture contacts Docker, public networks or paid providers.
Guard HTTP is stubbed because this sandbox denies listener sockets. Go tests cover
actual protocol/subprocess signals, one-use intent, worker join, readiness failure
and persistent restart fencing. Full `go test ./...` fails on TCP fixture listeners
in this sandbox. Actual Linux helper/image behavior, nonroot ownership, installed
daemon exclusion, registry-artifact acceptance, and full-suite socket tests remain
parent execution gates.

## Candidate-only canonical-owner activation

The separately reviewed, fixed-image activation option and its private consent,
structured independent runner approval, exact future command and forward-only
recovery requirements are specified in
[CANONICAL_OWNER_ACTIVATION.md](CANONICAL_OWNER_ACTIVATION.md). Ordinary image-only
operation retains its original source/image binding. An activation attempt blocks
later generic entry; never restore old configuration or use an old writer to clear
canonical policy, even when new admissions are disabled. This documentation grants
no production execution permission.
