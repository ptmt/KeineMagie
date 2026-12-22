# Automatic server delivery — standard TinyServe webhook

`server-docker.yml` classifies the entire main push, not just its last commit.
PRs only validate. Native-only pushes do not publish; lifecycle-only publications
retain SHA evidence without moving `latest` or deploying. The multi-platform
build passes `GIT_SHA` to `server/Dockerfile` and links it into the Go binary.
The six-field `server-image-receipt/image-receipt.json` is unchanged.

`server-deploy.yml` runs after successful `ptmt/KeineMagie` main push builds
(workflow 230136481). Keep `KM_PROTECTED_DEPLOY=true` as the existing enable
switch and `KM_FIRST_SOURCE` as the full SHA of the installed baseline. Only
strict descendants with runtime changes and no intervening runtime change on
main qualify. The read-only scope job excludes unrelated runs from contention.
Inside one non-cancelling release group, recheck eligibility, workflow identity,
run attempt, artifact hash and receipt. Promote the receipt's exact GHCR index
by digest to **`ghcr.io/ptmt/diktat-server:latest`**. Only this workflow should
write that tag. Both workflows must be on their first attempt for delivery.

Before enabling, configure the ordinary `keinemagie` service to pull that tag,
with registry access, and provision a service-scoped `TINYSERVE_KM_DEPLOY_TOKEN`
Actions secret separately. A protected managedCompose registration denies the
ordinary route before authentication. Resolve host eligibility separately;
this workflow neither migrates data nor bypasses the guard.

* One empty Bearer-authenticated HTTPS POST to
  `api.tinyserve.org/webhook/deploy/keinemagie`. Require HTTP 200 JSON with
  `status=deployed` and `service=keinemagie`. No agent or status protocol.
* Without credentials, require `keinemagie.tinyserve.org/health` HTTP 200,
  `status=ok` and `revision` exactly matching the receipt's full source SHA,
  then `/v1/history` HTTP 401. Health exposes only status, time and revision.
* The deployment job has a 20-minute limit. No redirects, polling or retries.
  A timeout, unexpected response or failed readback is not proof of rollback.
  Inspect the registry, service and public revision before any new release;
  never replay an uncertain POST. The public revision verifies source, not a
  remote image digest or host lifecycle state.

## Historical protected adapter (not used by Actions)

The remaining notes describe the former candidate only, not current setup.

**Do not enable on the installed host.** The original generic `tinyserved` baseline
`91ce85ea6a5f70c01d86f98fd09da35832428ae2` reports `managedCompose`,
`keinemagie-managed-compose-v1`, `automatic_up_excluded: true` for `keinemagie`.
`internal/api/api.go:HandleWebhookDeploy` calls `denyManagedService` (403)
**before** token validation. No token fixes this. Keep that denial for generic
operations, including webhook, apply, edit, rollback and indirect recreation.
The registered `keinemagie:local` is not the running image. Do not repoint it.

## What runs

* On main, classify the entire push by `before..after` (full checkout,
  no rename folding). This avoids truncated path filters and catches a
  runtime edit followed by a native commit. Keep `runtime()` aligned with
  `server/Dockerfile` and the Go package. Native-only changes do not publish
  or deploy. Changes only to reviewed lifecycle sources retain publication
  evidence but cannot request a swap. PR validation is read-only.
* `server-docker.yml` publishes full-SHA tags, not `latest`. Buildx supplies
  the immutable index digest in the unchanged six-field `server-image-receipt`.
  The title `Server from <before>` transports the push base, not authority.
  GitHub can return that title in both `name` and `display_title`. Check
  workflow 230136481 independently via the workflow API (ID, path and
  `Build server docker image`); `gh run view` exposes `workflowDatabaseId`
  and `workflowName`. Only the workflow name belongs in the receipt. Older
  verified lifecycle runs can have a commit subject as their display title;
  it cannot supply a deployment range.
* `server-deploy.yml` runs only after a successful main push build because
  the receiver independently requires the final conclusion. It uses trusted
  main code and read-only GitHub permissions. Check workflow 230136481, path,
  repositories, run, latest attempt, commit, main ancestry and intervening
  runtime changes. Verify a unique unexpired GitHub artifact, its ZIP hash
  and exact data-only JSON member in memory. The ZIP hash is **not** the
  image digest. Never execute artifacts or check out PR code with secrets.
* Submit that exact receipt plus `service=keinemagie` and
  `protocol=managedCompose-v2` to `api.tinyserve.org` via authenticated HTTPS
  POST `/webhook/deploy/keinemagie`. No redirects. For exact 202 queued,
  running or busy, POST the identical body to `/status` under that route,
  never resubmit. At most 90 polls, ten seconds apart, within a 16-minute
  scheduling budget. Only exact HTTP 200 `verified` with generation SHA-256
  plus independent unauthenticated HTTPS `/health` 200 status ok and
  `/v1/history` 401 count. A recorded duplicate is not fresh generation proof.
  Failure or timeout does not cancel durable work; inspect the host ledger.

## Host contract and remaining activation gates

1. The pre-transition writer `2e132740446101887897eccc36d14d3750afd8cb` requires the
   separately authorized **one-time** [canonical forward transition](FORWARD.md).
   This webhook cannot authorize it. Neither bootstrap, ordinary deploy, nor
   reusing a forward approval/attempt is a subsequent upgrade path.
2. Independently review and pin the **recurring** adapter below. Use Tinyserve’s reviewed v2
   dedicated authenticated protocol handler on the existing Tinyserve
   route, separate from the generic deploy handler. Reject legacy requests.
   Reverify guard, worker, installed pins, compatibility and actual ARM64
   artifact acceptance. Independently validate successful main build, unique
   exact-attempt artifact, digest, OCI revision and monotonic ancestry versus
   live and current main under the host lock; recheck before mutation. Deduplicate
   durably by publication and deployed identity. Never execute repository code
   from the request. Never accept CI as approval for a migration.
3. Defer active jobs before disruption; retain only the newest eligible pending
   work and freshly revalidate before execution. Require positive generation
   drain and clean exit, locked six-volume preservation and verified archives,
   held startup and authenticated admission/readiness. Preserve all uncertain
   attempts, receipts, budgets, claims and holds. No paid replay, automatic
   rollback, force stop, restore, or retry after uncertain admission. Keep
   recovery separate. Exercise busy, crash, duplicate and stale paths offline.
4. Accept only the six fields from `server-image-receipt/image-receipt.json`
   (`repository`, `workflow`, `source_sha`, immutable `image`, integer `run_id`
   and `run_attempt`) plus `service: keinemagie`, `protocol: managedCompose-v2`
   as JSON. This is the offline wire contract, not a change to the installed
   guard policy. Only after exact running digest/revision, fresh generation,
   internal/edge/public checks and durable receipt readback return HTTP 200
   with precisely those fields plus `state: verified` and `generation_sha256`
   (lowercase SHA-256 of generation bytes). CI then independently requires
   `/health` 200 JSON status `ok` and `/v1/history` 401 over public TLS, without
   credentials. On exact HTTP 202 (`queued`, `running`, `busy` plus all eight
   fields) CI sends the identical authenticated JSON POST to
   `/webhook/deploy/keinemagie/status` only, every ten seconds, at most
   90 polls within a 16-minute scheduling budget. No resubmission. A duplicate
   may return a recorded receipt, not fresh host proof. HTTP 409, 403, redirects,
   malformed responses, timeout and failed probes never count as verified.
   Inspect the ledger; CI failure does not cancel durable work.
5. Only after these gates, protect main and workflow edits, provision a
   `keinemagie`-only `TINYSERVE_KM_DEPLOY_TOKEN` Actions secret (at least 32 high-entropy printable non-space ASCII bytes) and set repository
   variable `KM_PROTECTED_DEPLOY=true` last. No host/provider credentials in CI.
   Disabling the variable prevents future requests, not an in-flight operation.

## Fixed process protocol

Build in a private full detached clone of the accepted transition revision:

```sh
go build -trimpath -ldflags "-X 'main.installDir=$(pwd -P)/ops'" -o ops/km-recurring ops/recurring_launcher.go
```

Use a canonical path without single quotes. The daemon executes a private
snapshot in its queue directory; the launcher must locate modules via its
baked-in absolute directory, not the snapshot path. A missing path fails closed. Tinyserve pins
the absolute executable path and SHA-256. Run as the deployment owner with
**no arguments**, no shell. The launcher checks embedded module bytes, uses
isolated system Python, the account home and a fixed PATH. Provision normal
keychain-backed read access to GitHub Actions, repository and GHCR, local
Docker context and Compose. Keep installation, Git metadata and parent paths
private, free of bytecode caches and immutable to other principals. Never check
out the triggering revision or pass tokens, paths, commands or approvals.

Authenticate and validate the webhook **before** dispatch. Write exactly the
eight fields in item 4 as one UTF-8 JSON object (8192 bytes maximum, positive
integer run ID and attempt, no duplicates or extras), then close stdin.
For a **new Homebrew epoch** only, the daemon with the `keinemagie-v2`
seal wraps that object on private stdin (not HTTP) as
`{"protocol":"km-descendant-v1","first":<first publication>,"validator":<first validator SHA-256>,"candidate":<publication>}`.
The 8192-byte limit includes the envelope. Rebuild and pin this launcher,
modules and workflow together before the first transition. The verified
installation must match the pinned first source, image and validator. After
first commitment, readback and reconciliation, set repository variable
`KM_FIRST_SOURCE` independently to the installed first commit before enabling
`KM_PROTECTED_DEPLOY`. Both sender stages require strict descent from it;
the adapter checks against the actual deployed head, not CI run ordering.
A repeated head in this mode is rejected before execution; use HTTP status
for existing jobs. The legacy flat invocation retains readback semantics.

Tinyserve owns retry: after busy it submits the exact publication to the
adapter again after one minute or on restart. **No competing host timer.**
Neither the executable nor HTTP accepts a generic `action:retry`. Serialize dispatch under both locks; client disconnects
must not cancel work.

Require exit zero and one newline-terminated JSON object on stdout:

| Output | Tinyserve behavior |
| --- | --- |
| Original eight fields plus `"state":"verified"` and `"generation_sha256":"<64 lowercase hex>"` | 200 after exact comparison and durable recording. |
| `{"state":"deferred"}` | Busy; HTTP 202 with full publication, not success. |
| Eight fields plus `state: stale` or `rejected` | Conclusive initial policy refusal, HTTP 409; no swap. |
| `{"state":"blocked"}`, unknown, malformed or nonzero exit | Uncertain: fence the whole queue, HTTP 409, offline reconciliation only. |

A runtime push can reach the host without qualifying for a compatible swap.
Unclassified failures, including provenance I/O errors, deliberately fail
closed; a failed check during execution is not a pre-dispatch refusal.

## Installation prerequisites (no bootstrap in this protocol)

The [first-release gate](RELEASE_ADMISSION.md) requires independently provisioned
pins for a published integrated restart-1 revision. Transition directly from
`2e132740`; `590c1eb3` is refused. No publication pins are shipped and no
external exclusion provider is enabled. Require fresh exact-image acceptance,
independent review, consent and separate authorization.
The protected queue needs its own `TINYSERVE_KM_TOKEN_SHA256`,
`TINYSERVE_KM_ADAPTER`, and `TINYSERVE_KM_ADAPTER_SHA256`.


Install the reviewed guard with all generic exclusions intact and protected
dispatch disabled. Complete the genuine [one-time forward operation](FORWARD.md)
with the idle-fence-capable server, reviewed recurring sources and accepted ARM64 artifact.
The first transitional writer must already contain the conditional admission
fence, drain ACK, held-start and authenticated activation implementation.
Pin the v2-capable daemon and stable launch configuration in that transition;
changing pinned files later invalidates the guard. Provisioning enabled settings
without changing those pins needs a separately reviewed installation plan. An older
transition without this fence requires a separate reviewed handoff. The
adapter cannot supply consent, upgrade the old canonical writer, bless a
changed guard or resume an incident.

A trusted installer must verify original approvals and receipts, then provision
`recurring/` (0700) in the canonical deployment directory with these owned,
nonsymlink 0600 files. The adapter has no initialization or reset command.

* `guard.json`: the exact bytes hashed by `subject.guard` for a same-guard
  transition. For a preauthorized system → GUI handback only, use the exact
  bytes hashed by `subject.handback_guard` instead. The adapter verifies the
  original system bytes in the first receipt’s `guard-installation.json`
  against `subject.guard`, and checks the GUI job, PID, executable inode and
  listener around direct `http://127.0.0.1:<port>/status` readback. It never
  selects a domain by availability. Retain the original Compose base and
  override paths and hashes.
* `policy.json`: exactly `version` (integer 2), `authority_sha256`
  (SHA-256 of `authority.pem`), `attempt` and `verified`
  (SHA-256 of `canonical-forward-attempt.json` and the referenced receipt's
  `verified.json`), `subject` (original bare forward subject, not a new
  approval), `guard_url` (actual local status endpoint), and `runner_sha256`
  (relative path → SHA-256 for exactly `recurring_host.PINNED`). Installed
  sources must also match their Git blobs at `subject.sha`. Do not edit an
  existing transition, ledger, or guard to make it qualify. Review and pin the
  final combined sources, including the sender and preservation validators,
  before that transition.
* `authority.pem`: the independent compatibility service’s RSA public key
  (2048–4096 bits, PEM SubjectPublicKeyInfo); provision out of band. The private
  key must be inaccessible to this host, webhook, publishing job and candidate.
  Pin `/usr/bin/openssl` through trusted system provisioning. Keep a private
  `contracts/` directory, with no request-controlled paths or executable files.
* `state.json`: exactly `armed:null`, `pending:null`, `head` equal to
  `recurring_host.describe(original_receipt_directory, original_publication,
  subject.image_id)`. Use an absolute `Path` and original verified six-field
  receipt plus protocol and service. This binds generation, container, attempt,
  start time, decision, layer and effective Compose configuration. Never seed
  from the webhook or recreate the ledger. Keep all receipts/backups private.

## Compatibility and failure boundaries

Two classes are eligible. Web-only releases must preserve the **current**
server layer and executable hash, including after any backend upgrade. Changed
Go implementations may touch only `recurring_host.BACKEND` (explicit feature
files), optionally with assets. Neither class permits Dockerfile, module,
pinned lifecycle/runner or publishing/deploy workflow changes. Native or test
changes can accompany either. Re-read the successful main push, unique exact
attempt artifact (including ZIP SHA-256, size and image digest), ancestry,
runtime currency and push range before the fence. Check Linux ARM64 digest,
OCI revision, runtime defaults, base and decoder layers, and final directory
layers. The pinned Dockerfile ends in server, four web and two directory COPYs.
A backend release must change the server layer. Extract `/app/server` from an
unstarted network-none container; verify against independent evidence **before**
using it for locked store validation. Never learn the permitted hash from the
candidate. No migration, automatic rescue, refresh of uncertainty pins or paid
replay. A changed historical store still requires review.

### Independent machine contract (backend only)

Before a backend swap, a separately trusted verifier must finish real acceptance
of the exact published ARM64 image, including a reproduced build, unchanged
schema/reader/writer contract, preservation, idle refusal, drain, held-start,
activation, controller death and repeated upgrade tests without provider calls.
The adapter verifies its signed result; it is **not** the issuer. No key,
issuer, relay or credential is installed by this repository.
A workflow success, OCI label, signature by the publisher, or the handler's
own test fixtures cannot replace this control. Protect the verifier from
candidate code and keep the signer outside the acceptance sandbox.

**Automatic retrieval (after the one-time installation only).** In addition to
`authority.pem` and its policy pin, provision a deployment-owner 0600 Unix
stream socket `~/.km-verifier.sock` (account home, not a workflow setting).
Use a separately trusted relay to an authenticated independent acceptance
service; keep any relay credential off CI and inaccessible to candidate code.
The service needs read access to GitHub/GHCR, its own trusted acceptance
harness and isolated ARM64 sandbox, the reviewed transition and runner hashes,
and prior image identity. It must independently resolve and test the publication,
not sign requester-provided verdicts. No signing key on the deployment host.

After provenance and change classification, under the lifecycle lock, the
adapter sends one compact object with exactly `protocol`, `publication`,
`transition`, `pins`, `previous` as defined below, then half-closes its write
side. No checks, executable hash, commands or secrets are sent. Return one
UTF-8 signed envelope (≤16384 bytes), then EOF within 600 seconds. The relay
must not need the deployment lock. No polling, URL, shell hook, flag-based
approval or new CI secret. Missing relay without a valid cached proof,
timeout, unsigned flags or invalid reply reject before dispatch, **not** busy;
no automatic retry of this refusal. Precompute acceptance independently on
publication if needed to fit the deadline. CI can time out before durable host
work finishes; inspect the queue, do not resubmit blindly.

The host validates the signature and context, rechecks provenance and the
installation, then atomically writes and reads back the private 0600 cache
`contracts/<sha256(compact(publication))>.json` under `recurring/`. Existing
independently delivered proofs still work. Missing, expired or prior-head
proofs can be fetched on initial admission or a fresh busy retry, never at the
pre-fence recheck. Actual image ID and executable checks remain mandatory. Here
`compact` is `forward_cutover.compact` (sorted keys, compact JSON, ASCII
escapes, no LF); all hashes except image identifiers are bare lowercase hex.
Exactly two fields: `proof` and `signature` (lowercase hex RSA PKCS#1 v1.5
SHA-256 over `compact(proof)`). `proof` has exactly:

* `protocol: km-compatible-v1`, `publication`: exact eight-field request,
  `image_id`: Docker ARM64 image ID (`sha256:…`), `validator`: SHA-256 of the
  accepted `/app/server`, `expires`: integer Unix seconds.
* `transition`: SHA-256 of compact original subject, `pins`: SHA-256 of compact
  `runner_sha256`, `previous`: exactly `source_sha`, `image`, `image_id` of the
  last verified head. The signer needs only the hashes and identities, not
  the sensitive subject, ledger or live store contents.
* `checks`: exactly the names in `recurring_host.CHECKS`, each JSON true.

Missing or invalid authority at the initial check rejects without dispatch.
Revalidate on busy retry and before the conditional fence. Never rotate or
remove evidence during an attempt: drift, expiry or uncertain execution may
fence the queue. The deadline is the earlier of proof expiry and 900 seconds.
Each successful recurring receipt additionally binds `compatibility.json`,
including the proof and executable hash. Duplicates recheck live identity and
health without relaunching or needing a new compatibility signature.

The helper checks the previous held/admitted records, launch MAC, generation,
writer identities, fresh six-volume snapshot and strict validator before
disruption. A single-use 120-second server challenge spans preview. The server
also checks the signed absolute attempt expiry under its admission mutex. Owner
admission, podcast writes, media deletion or actual retention changes invalidate
it; no-op retention sweeps do not. Concurrent HTTP or
scheduler work rejects the fence under the admission mutex. Idle scheduler
loops remain joined for drain. The authenticated conditional fence replaces
USR1 only here. It is **not** the ACK: require matching process, maintenance
and complete records, live lock and clean TERM exit. Verify archives before
rotating with [restart-1](../server/REPLACEMENT.md). Run the pinned candidate's
`recurring-check` on a read-only data volume before arming. After clean exit
and backup, release only the process lock to the candidate's non-root
`recurring-handoff`, retaining all writer locks and continuous external
exclusion. The candidate verifies `replacement.json`, archives six records
under `retired/<prior-attempt>` and writes the signed replacement intent last.
Neither the legacy forward intent nor a signal-only ACK can substitute. Require a rotated key,
fresh held generation, challenge-bound activation, authenticated readback,
private, edge and public probes and durable receipt readback. No rollback.

Every attempt has a distinct receipt directory. Before sending the conditional
fence, durably arm the ledger. Only known pre-send expiry, positive busy refusal
or verified completion may clear it. A crash or uncertain send blocks further
automatic work, even if the site looks healthy. Exact duplicates are checked
against the running deployment. Pending releases must be monotonic; the Tinyserve worker
revalidates each time. The synthetic suite drives a real initial handoff then
two different newly built Go executables (synthetic signing key and image
transport), intervening HTTP admission without a disconnect, timer retry,
locks, ACKs, archives and authenticated loopback probes. Exercise the guard,
queue, lost-client behavior, Docker/Compose and edge on disposable infrastructure
before enabling. No live acceptance is implied.

Offline checks (full checkout, cached Go dependencies, private scratch TMPDIR):

```sh
actionlint .github/workflows/server-*.yml
GOWORK=off GOPROXY=off GOSUMDB=off python3 -B -m unittest discover -s ops/tests -v
```

For the cross-repository gate, from the reviewed Tinyserve checkout run
`KM_TEST_CHECKOUT=/absolute/path/to/KeineMagie GOPROXY=off go test -race ./internal/api -run '^TestProtectedPythonLoopback$' -count=1 -v`.
Expect about one minute: real Go HTTP and SQLite retry, pinned copied launcher,
Python parse/ledger and CI sender from `workflow_run` through ZIP and exact
attempt checks. The disposable build uses synthetic Git/GitHub data, substitutes
synthetic dispatch for host verification and cutover, and local health/auth
endpoints. Separately `test_forward_cutover` exercises the Unix relay with
signed disposable fixtures and two real compiled replacements, not a live issuer.
The separate TLS test uses a disposable loopback certificate and synthetic webhook;
there is no production POST, live swap, provider call or host readiness claim.
