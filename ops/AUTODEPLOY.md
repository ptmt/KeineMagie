# Candidate automatic deployment adapter

**Not installed. Parent independent review is required before main merge or host
installation. Artifact acceptance remains incomplete.** No production command,
container lifecycle operation, hook/secret change or paid call was performed.
Existing native CI and the lifecycle runner are unchanged.

## Mechanism and comparison

The actual comparison, `weirdstats/.github/workflows/docker.yml`, builds then
Bearer POSTs `https://api.tinyserve.org/webhook/deploy/weirdstats` using
`TINYSERVE_DEPLOY_TOKEN`. KeineMagie's managedCompose guard deliberately rejects
that generic deploy path, apply and rollback. This adapter never calls them.

Configure a **GitHub repository webhook**, selecting `workflow_run`, JSON and
HMAC SHA256, to `https://api.tinyserve.org/hooks/keinemagie/workflow-run`.
No extra Actions workflow is needed: `server-docker.yml` already publishes the
exact digest in `server-image-receipt`. No raw push/PR delivery triggers deployment.
`keinemagie_autodeploy.application` is a WSGI receiver. It accepts only completed,
successful `Build server docker image`, exact workflow ID and
`.github/workflows/server-docker.yml`, event `push`, branch `main`, repository and
head repository `ptmt/KeineMagie`, full SHA and positive integer run/attempt.

Ingress validates a maximum 1 MiB body, constant-time HMAC comparison and UUID
GitHub delivery ID before SQLite enqueue. Delivery/body identities and run/attempt
uniqueness survive restarts. Changed content under a reused delivery ID conflicts.
A 202 means durably queued, **not deployed**. Signature-valid hints are not authority.
The worker independently uses fixed `gh api --method GET` calls for the workflow,
latest run and exact attempt, repository, successful conclusion, current main,
commit tree objects and artifact provenance. It downloads the artifact by numeric
artifact ID, bounds ZIP contents, and checks its exact run/attempt/SHA/digest.
No request supplies a URL, filesystem path or shell command.

Local Git objects must already exist in the configured read-only source tree;
the adapter never fetches/checks out code or executes candidate scripts. Current
main must descend from the release. A docs-only advance is allowed only if the
`server`, `web`, `ops` trees and server workflow blob are identical; missing objects
or changed relevant trees fail closed. Force-pushed/divergent history cannot
establish ordering. Eligibility is checked again after acceptance preflight.
GitHub main can move after that final read; this is a point-in-time authorization,
not a lock on future GitHub pushes.

SQLite WAL + synchronous FULL retain jobs, bounded backoff and the accepted SHA.
A lifetime `flock` serializes workers. The newest eligible descendant supersedes
older pending releases; delayed events cannot revert the checkpoint. Live backend
revision must also be a strictly older ancestor. Busy worker/lifecycle-lock checks
are read-only: retry up to six times with 5/10/20/40/80/160-second delays (capped
at 300), persisted across ticks. Retry exhaustion and missing acceptance become
`blocked_gate`. A fresh delivery of the same run/attempt cannot reset a job.

Before invoking the runner, `inflight` is durably committed. Any invocation failure
blocks the entire execution queue; restart converts leftover `inflight` to
`blocked_execution`. Even a crash between that commit and process spawn is
ambiguous. There is no automatic retry/reconciliation/reset command. Preserve the
DB, WAL, receipts and locks indefinitely; parent must inspect surviving runner,
container, generation and fence state before separately reviewed forward recovery.
Never erase evidence or clear lifecycle markers to retry. New jobs may enqueue
while execution is blocked. Run/attempt-specific receipt directories also prevent
reusing an earlier execution's success receipt.

## Acceptance and trust boundary

The adapter invokes only the installed, hash-pinned `keinemagie_lifecycle.py deploy`.
It checks committed runner and `server/drain_protocol.go` bytes against those
reviewed installed bytes and requires configured reviewed ancestor SHAs. It never
uses bootstrap, force interrupt, rollback or blind mutable-tag restart.
The existing runner independently enforces guard installation, fresh same-generation
ACK, live worker checks, six existing volumes, fresh inventories/backups, dynamic
budget/store preservation, one-use startup intent and fenced failures. Queue
execution rearms only after successful runner exit **and** matching `verified.json`;
container restart policy stays under the existing runner (`restart: no`).

For **each exact release SHA and digest**, parent must perform actual registry
artifact acceptance on isolated synthetic volumes with no production credentials
or paid calls, as described in `ops/README.md`. This candidate supplies an
executable acceptance consumer, **not an artifact acceptance generator**. It cannot
automatically accept future images. Without separately provisioned real evidence,
automated rollout is intentionally incomplete and stops before runner invocation.
Tests' fixture booleans/logs are never registry acceptance.

In the private acceptance directory, provision `<SHA>-<64 hex digest>.json`:

```json
{
  "source_sha": "<40 hex SHA>",
  "image": "ghcr.io/ptmt/diktat-server@sha256:<64 hex digest>",
  "migration": "compatible",
  "review": "<independent artifact acceptance reference>",
  "evidence": {"path": "/private/acceptance/evidence.json", "sha256": "<file hash>"},
  "reports": [{"path": "/private/acceptance/results.log", "sha256": "<file hash>"}]
}
```

Evidence JSON is the runner's existing exact-SHA/image format with actual boolean
`startup_maintenance_refused`, `lifecycle_ack`, `startup_intent_handoff`,
`preservation_fixtures`, `no_paid_calls`. Reports must be nonempty and hash-matched.
Unknown migration status blocks; do not infer compatibility from successful CI.
Acceptance must stage the actual accepted arm64 image locally. Read-only inspection
requires exact RepoDigest, OCI revision and OCI source
`https://github.com/ptmt/KeineMagie`. Hashes/review references attest to operator
inputs; they cannot prove the operator actually ran the tests. Protect acceptance
writes from the receiver account. No evidence is synthesized by this module.

Authorizing future main successes as automation **does not mean each push receives
human independent review**. Repository writers and build dependencies are within
the product publication trust boundary. Protect main/workflow changes accordingly.
The installed receiver/runner/protocol, host config, acceptance writes and installer
remain independently reviewed host authority: automation must not self-update them.
A release changing runner/protocol bytes blocks until a separately reviewed host
upgrade. Do not put an auto-pull/auto-install step in the worker.

## Activation proposal — parent review pending

1. Independently review this candidate, tinyserved's installed managedCompose guard
   and lifecycle runner. Establish an accepted live lifecycle generation first;
   this adapter cannot bootstrap it. Confirm all guard tests and durable installation.
2. Install an immutable reviewed source copy containing receiver, runner and protocol
   outside any auto-updated checkout. Keep private state/acceptance/config outside
   source, mode 0700 directories and 0600 files. Pin actual installed bytes below.
   Source Git objects must include the release, current main, live backend SHA and
   accepted ancestors. Maintain those objects through a separately controlled process.
3. Provision a private config JSON (placeholders must be replaced, not executed):

```json
{
  "database": "/private/autodeploy/queue.sqlite",
  "baseline": "<accepted current live source SHA>",
  "workflow_id": 0,
  "receiver_sha256": "<installed receiver file hash>",
  "runner_sha256": "<installed runner file hash>",
  "protocol_sha256": "<installed protocol file hash>",
  "secret_file": "/private/autodeploy/webhook-secret",
  "source": "/private/reviewed-git-source",
  "acceptance": "/private/artifact-acceptance",
  "receipts": "/private/autodeploy/receipts",
  "allowed_ancestors": ["<reviewed lifecycle/policy baseline SHA>"],
  "guard_url": "http://127.0.0.1:9876/status",
  "guard_installation": "/private/guard-installation.json"
}
```

4. Resolve the real positive workflow ID from GitHub, verify the baseline against
   the live image and set existing host `gh` read access for contents/actions/artifacts.
   Provision webhook secret and exact artifact acceptance separately under parent
   authorization. No token, ID, secret or evidence file was created by this task.
5. Proposed local listener only: a supervised WSGI process loading
   `keinemagie_autodeploy:application`, `PYTHONPATH=<installed>/ops`, environment
   `KEINEMAGIE_AUTODEPLOY_CONFIG=<private config>`, bound **only** to
   `127.0.0.1:19876`. For example stdlib `wsgiref.simple_server.make_server` can host
   that callable; choose/review the actual supervisor and HTTP server before install.
   Existing api-host proxy: route only POST `/hooks/keinemagie/workflow-run` to
   `http://127.0.0.1:19876` preserving path/body/signature/delivery/event headers;
   reject other methods, cap body at 1 MiB and set bounded request/header timeouts.
   No new public port, tinyserved endpoint change or guard bypass.
6. Proposed separate supervisor timer every 10 seconds:
   `python3 <installed>/ops/keinemagie_autodeploy.py --config <private config> tick`.
   Do not configure timeouts that terminate an active lifecycle command. `status`
   prints sanitized durable job states. Configure the repository webhook URL above,
   select only `workflow_run`, enable SSL verification, use the matching secret.
   Repository-admin webhook setup replaces any need to edit native CI.
7. Validate signed GitHub delivery through the actual proxy and exact-attempt artifact
   API/registry acceptance on isolated resources before enabling production execution.
   Review safe reconciliation and alerting for blocked jobs. None of these host,
   GitHub, proxy, listener or installation actions were performed here.

## Local verification

`python3 -m unittest discover -s ops/tests -v`

Tests exercise the real WSGI handler, SQLite persistence, real Git ancestry/tree
objects, bounded artifact parser, ordering/retry/crash semantics and pinned adapter
gates with synthetic authority transports. A signed delivery also runs the actual
existing deploy runner in a subprocess against fake Docker and six temporary
volumes, proving one invocation and a real fixture `verified.json`. No test contacts
GitHub, registry, production Docker or providers. Actual HMAC transport/proxy,
GitHub artifact API compatibility, installed guard, registry-artifact behavior and
production activation remain parent execution gates.
