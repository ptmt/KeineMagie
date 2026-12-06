# Candidate automatic deployment

Candidate implementation only. **Not installed or activated.** No production
container operations, secrets, webhook settings, ingress, native CI or tinyserve
repository changes were made. Parent review precedes installation.

## Automatic path and compatibility policy

A repository `workflow_run` webhook sends JSON with HMAC SHA256 to
`/hooks/keinemagie/workflow-run`. The receiver accepts only completed successful
main push runs of `Build server docker image`, workflow ID 230136481, path
`.github/workflows/server-docker.yml`, repository/head repository
`ptmt/KeineMagie`. A 202 means durably queued. Signature-valid hints are not authority.
The worker independently verifies the live workflow, latest run, exact attempt,
current main, commit trees and exact-attempt `server-image-receipt` artifact.
Artifact ZIP contents, SHA, immutable digest, numeric run and attempt are bounded
and checked. Native CI and existing publication workflows are unchanged.

`keinemagie_acceptance.py` pulls that exact successful CI digest and checks arm64,
RepoDigest, OCI source and revision. It runs the pinned registry drain/handoff
fixtures adapted from the discovery references. These execute the actual image's
default nonroot entrypoint, with UUID-named disposable volumes, synthetic data,
network=none and loopback-sharing peers, no production mounts, provider keys or
paid calls. The synthetic key string cannot leave the network-disabled namespace.
A digest-pinned Python helper performs fixture setup and readback.

Real observations must establish HTTP/background-worker drain boundaries,
same-generation positive ACK, maintenance startup refusal, graceful post-ACK
exit, helper parent death before/after clearance, preserved uncertain jobs/holds,
root-to-nonroot intent consumption, concurrent/wrong-token/stale replay refusal,
and health 200/private route 401. Only successful scripts plus validated reports
produce evidence. A failed/interrupted fixture produces no acceptance evidence.
Logs/reports/tars remain private; task-owned synthetic containers and volumes are
cleaned up. Ordinary allowed releases need no per-release human acceptance file,
flags, pre-staged image or fabricated booleans. Each acceptance executes afresh.

**Initial policy supports web/static product changes only.** Every server byte,
including persistence/schema/protocol code, dependencies, worker and Dockerfile,
must be identical both to the reviewed compatibility baseline and the live
revision. Other build inputs and the workflow must be identical. Non-image ops,
docs and README changes are ignored by this migration comparison because the
reviewed Dockerfile copies only server/ and web/. Release lifecycle runner and
protocol bytes must still exactly match installed hash-pinned bytes. Everything
else fails closed. This is not a general backend migration proof. A backend or
build-policy change requires a separately reviewed compatibility/host upgrade.
Even a server test-only change is conservatively blocked.

The independently reviewed installed receiver, acceptance scripts/peers, lifecycle
runner and protocol stay pinned. No candidate source script is executed on the
host. Protect the installed tree/config and repository publication authority;
trusted successful CI images execute only inside the synthetic Docker boundary
before lifecycle acceptance. Main writers/build dependencies remain a trust input.

## Future source and monotonic authority

The installer provisions a **new owned bare mirror** at a dedicated state path.
Every eligible tick fetches main from the literal fixed origin
`https://github.com/ptmt/KeineMagie.git`, with explicit refspec, hooks disabled,
no recursive submodules and no candidate checkout/execution. Absent release/live
objects are fetched by full SHA from that same origin. Network failures and
missing objects remain retryable; only an actual merge-base exit 1 proves
nonancestry. No run-ID/time ordering substitutes for ancestry. The original dirty
repository is never used or updated.

The exact release is materialized into a unique owned snapshot by reading Git
blob objects, rejecting symlinks/submodules/unsafe paths and avoiding archive
export-subst and checkout filters. That snapshot and its local Git objects are
passed to the pinned lifecycle runner for source preservation.

Before eligibility or acceptance, the worker reads the live running backend's
revision and durable process generation, checks that revision descends from the
checkpoint, and advances the durable checkpoint to that authoritative manual
release. Unknown/divergent/regressed live state or an unexplained same-SHA
changed generation blocks for reconciliation. Missing objects/network defer.
A newer manual release therefore supersedes older queued events. Acceptance
rechecks container/revision/generation; the expected revision and generation
are then checked again by the lifecycle runner **under its lifetime lock**,
before lifecycle mutations. This closes the manual-release preflight race.

SQLite WAL/synchronous FULL retain delivery replay identities, run/attempt jobs,
SHA/generation checkpoint, retry counters and due times. One flock serializes
ticks. Read-only busy/unavailable preflight rearms automatically at 5, 10, 20, 40,
80, 160, then 300 seconds indefinitely. Retry windows remain bounded; jobs are
never discarded for prolonged busyness. Deferred unknown events hold back older
writers until the next window. Failed registry access also defers safely.

`inflight` is committed before lifecycle invocation. Any runner failure or
interrupted invocation becomes `blocked_execution`, blocking the execution queue;
it is never automatically retried, including a crash before process spawn.
Policy rejection is `blocked_gate`. Preserve DB/WAL, receipts and locks indefinitely.
No automatic reset, rollback, forced termination or ambiguous replay is provided.
The existing lifecycle runner retains its same-generation ACK, fresh backups,
store comparisons, one-use intent, managedCompose guard and ingress fencing.

## Executable serving and reviewable install artifacts

`python3 ops/keinemagie_autodeploy.py --config /private/state/config.json serve`
is the executable HTTP adapter. It binds **only 127.0.0.1:19876**, with an eight
connection backlog, five-second socket timeout and ten-second absolute connection
lifetime covering headers/body. Headers are bounded; body cap is 1 MiB. Duplicate
length/signature/delivery/event headers and transfer encoding are rejected.
Only the POST hook path reaches authenticated enqueue. No listener was installed.

`render_autodeploy_install.py` renders config with actual installed code hashes,
launchd serve/tick plists and an executable dedicated-mirror initialization script.
It writes review artifacts only; it does not install, load launchd, create secrets,
initialize mirrors or change routing. Example (all paths are proposed):

```sh
python3 ops/render_autodeploy_install.py \
  --output /private/tmp/km-install-review \
  --installed-root /Users/tinyserve/reviewed-keinemagie-host \
  --state /Users/tinyserve/private-keinemagie-autodeploy \
  --baseline '<accepted live SHA>' --compatibility-baseline '<reviewed policy SHA>' \
  --workflow-id 230136481 --guard-installation /private/guard-installation.json \
  --helper-image python@sha256:c5ba3deef00c7758561a0f03c26f44f10589263d40e732b8748e0d1f38f6dd89
```

Parent must verify the live baseline/generation and install the immutable reviewed
copy, private mode-0700 state and mode-0600 config/secret, dedicated mirror and
existing durable managedCompose guard. Config's compatibility baseline and allowed
ancestors are installation policy inputs, not per-release flags. State/acceptance
bind directories must be accessible to Docker (Colima does not share /private/tmp
on this host). Serve is supervised with KeepAlive; the separate tick job runs
every ten seconds and has no kill timeout on an active lifecycle command.

**Routing is still a separately authorized integration task.** The current
`api.tinyserve.org` route goes directly to `host.docker.internal:7072`; it cannot
reach a new host loopback listener by itself. Parent must authorize a secure
existing-daemon forwarding extension or private ingress. `FORWARDING.txt` specifies
the exact POST path, preserved raw body/HMAC headers and limits. No new public
listener or implied working proxy route is supplied or installed here.

## Verification

```sh
python3 -m unittest discover -s ops/tests -v
```

The complete ops suite includes signed ingress, real Git objects/snapshots,
missing-object retries, monotonic live baselines, indefinitely rearmed busyness,
actual loopback HTTP parsing, interrupted worker exclusion, and the actual
lifecycle subprocess using fake Docker and temporary stores. These tests are
separate from registry artifact acceptance.

`synthetic_signed_e2e.py` is an explicit opt-in integration harness: signed ingress
through the real queue/worker/GitHub verifier into real registry acceptance. Its
execution stage records acceptance only; it never invokes the production runner.
See [evidence](evidence/autodeploy-synthetic-20261206/result.json) for the actual
successful run and exact image. This proves synthetic artifact behavior and the
acceptance path, not installed forwarding or automatic production activation.
