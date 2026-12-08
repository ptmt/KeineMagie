# Candidate canonical-owner activation contract

This is an ops-only candidate, not execution approval. Do not execute against
production until an independent reviewer has approved the remote exact candidate
SHA and blobs and the parent has accepted all operational gates below. No migration,
resume, provider call, app rebuild, Apple publication or production write is part
of preparing or testing this candidate.

## Fixed image and separate runner provenance

Activation accepts only image source
`2e132740446101887897eccc36d14d3750afd8cb`, registry reference
`ghcr.io/ptmt/diktat-server@sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1`,
and local arm64 image ID
`sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1`.
The existing safe publication receipt at
`/Users/tinyserve/.hermes/cache/scratch/webstable-release-20261207/ci/image-receipt.json`
records the registry reference, source SHA, CI run `47832522224`, attempt `1`.
The sanitized preflight separately records the local image ID and OCI source.
Identical digest text here does not make these identities interchangeable.
The runner checks registry RepoDigests, arm64 architecture, pulled image ID,
live container image ID and live/image OCI revision separately. It also retains
exact successful image CI, publication receipt and actual artifact evidence gates.
Neither a runner-only CI result nor fake registry fixtures replace image acceptance.

Ordinary image-only bootstrap/deploy retains the original strict source binding.
Activation is a typed deploy option, not a generic environment override or an
arbitrary alternative image source. It separately requires a structured approval
of a runner commit descended from the image source, changing only `ops/` and
`docs/`. The running script and protocol must match SHA-256 hashes of the exact
committed blobs. The protocol must also equal its blob at the image source.
All server, web, native and Docker inputs therefore remain unchanged; this change
needs no application-image rebuild. The `--sha` argument continues to mean image
source. There is deliberately no loose `--runner-sha` escape.

## Private inputs and independently recorded review

The operator supplies two existing, owned, regular, single-link mode-0600 files.
Symlink paths, including symlink ancestors, are refused. Do not place an owner ID
in a command, terminal output, error, source file, review body or committed receipt.
The private consent JSON must contain exactly these fields (the example uses
synthetic fixture data only):

```json
{"version":1,"owner":"synthetic-owner-only","explicit_consent":true,"old_client_warning_acknowledged":true}
```

The owner must be one exact identifier consisting of ASCII letters, numbers,
underscore or hyphen, starting with a letter/number, at most 128 characters.
No list, wildcard, delimiter, duplicate, inferred owner or false/missing consent
is accepted. The sanitized inventory does not identify the real owner. The future
operator must bind the private consent record to the authenticated owner and retain
the owner's explicit consent; the runner never reads production identity stores.
The existing installed client's generic canonical-annotation HTTP 409 behavior
must be explained to that owner. This candidate records that warning in the same
consent record; it does not infer a client upgrade from capability headers.

The candidate-only GitHub different-account requirement has been replaced by a
private approval issued by the **trusted supervising parent**. Installed guards
are unchanged. This is an out-of-band trust boundary: the runner cannot identify
which same-UID process authored a file. File ownership alone does not establish
review authenticity. The implementing writer must never issue a real approval,
claim actual review provenance, fabricate GitHub reviews, or prepare a real
`APPROVED` receipt. Only the trusted parent may issue its proof after independently
checking the actual review session and the user's consent in their original
trusted channels. Distinct caller-authored names or an `APPROVED` string do not
satisfy that procedure.

The executable construction contract is
[`canonical_parent_approval.py`](canonical_parent_approval.py). It has no review,
consent-generation or execution mode. It requires existing private inputs, checks
their exact schemas and bindings, verifies committed/local source, and publishes
one new owned 0600 approval without following symlinks or overwriting a file.
All test approvals and review metadata are explicitly synthetic fixtures.

The parent must first obtain the distinct postpush review of the final remote
candidate, authenticate its actual Codex run metadata and report, inspect its
findings, verify reviewer independence from both implementer and parent, and
independently verify the explicit user authorization and private owner binding.
A prepush review does not satisfy this gate. A correction invalidates approval for
the earlier SHA. No genuine final approval or provenance is supplied here.

The following schemas describe inputs; angle-bracket values are intentionally
unpopulated. All objects reject duplicate or unknown fields. Hashes are lowercase
full hex with no surrounding whitespace. Identities must be nonempty ASCII tokens
without whitespace. `version`/exit/CI fields are integers, never booleans.

`subject` has exactly:

```json
{
  "version": 1,
  "mode": "canonical-owner-activation",
  "runner_sha": "<final independently reviewed remote commit SHA>",
  "blobs_sha256": {
    "ops/keinemagie_lifecycle.py": "<SHA-256 of exact committed bytes>",
    "server/drain_protocol.go": "<SHA-256 of exact committed bytes>"
  },
  "blobs_git": {
    "ops/keinemagie_lifecycle.py": "<Git blob ID of exact committed bytes>",
    "server/drain_protocol.go": "<Git blob ID of exact committed bytes>"
  },
  "image_source_sha": "2e132740446101887897eccc36d14d3750afd8cb",
  "image": "ghcr.io/ptmt/diktat-server@sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1",
  "image_id": "sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1",
  "ci_run": 47832522224,
  "ci_attempt": 1
}
```

The genuine reviewer receipt must have exactly `version: 1`, `verdict` (must be
`APPROVED` after review), `reviewed_sha`, `base_sha` (fixed image source),
`runner_blob`, `runner_sha256`, and `actual_codex`. The latter contains exactly
`version` (actual CLI version), `mode: "exec --sandbox read-only"`, `process`
(actual reviewer run/session identity), `exit_code: 0`, and `report_sha256` (hash
of actual nonempty report bytes). The parent must obtain this receipt from the
independent review, rather than recasting an implementer assertion as provenance.
Retain original tool metadata alongside the receipt for the parent's verification.

The private user authorization document has exactly `version: 1`,
`explicit_activation_consent: true`, `owner_consent_sha256` (hash of the separate
private owner consent bytes), and `subject` (the complete exact subject above).
The parent must verify that this document faithfully records the user's explicit
consent, including the installed-client warning in the owner consent. It must not
infer this authorization from code review or from synthetic testing permission.

The **parent-issued trusted proof** must contain exactly:

```json
{
  "version": 1,
  "subject": "<complete subject object above>",
  "provenance": {
    "tool": "codex",
    "version": "<actual CLI version>",
    "mode": "exec --sandbox read-only",
    "process": "<actual independent reviewer session ID>",
    "implementer_process": "<actual implementing session ID>",
    "parent_process": "<actual supervising parent session ID>",
    "exit_code": 0
  },
  "review_report_sha256": "<SHA-256 of actual independent report>",
  "review_receipt_sha256": "<SHA-256 of actual independent receipt>",
  "user_consent_sha256": "<SHA-256 of verified explicit user authorization>",
  "owner_consent_sha256": "<SHA-256 of separate private owner consent>",
  "review_provenance_verified": true,
  "reviewer_independent": true,
  "user_authorized": true
}
```

The three process identities must differ. The authenticated reviewer identity,
version, mode and successful exit must match the receipt. Report digest, receipt
digest, reviewed commit, runner Git blob and SHA-256 must all match. Parent proof
flags are affirmative attestations by the trusted parent after verification, not
an arbitrary CLI reviewer-name argument. The constructor never generates them.

After those checks, the parent can run this command from the clean final reviewed
checkout. All referenced evidence/proof/consent files must already be regular,
owned, single-link mode 0600 files with no symlink ancestors; retain them unchanged
for the later lifecycle operation. Output must be absent in an existing private
directory. Paths contain no owner identifier:

```sh
python3 ops/canonical_parent_approval.py \
  --trusted-parent-proof "$PRIVATE_PARENT_PROOF" \
  --review-report "$ACTUAL_INDEPENDENT_REVIEW_REPORT" \
  --review-receipt "$ACTUAL_INDEPENDENT_REVIEW_RECEIPT" \
  --user-consent "$PRIVATE_EXPLICIT_USER_AUTHORIZATION" \
  --owner-consent "$PRIVATE_OWNER_CONSENT" \
  --source "$REVIEWED_RUNNER_SOURCE_TREE" \
  --output "$PRIVATE_NEW_APPROVAL_FILE"
```

The output adds exactly one `evidence` object mapping `review_report`,
`review_receipt`, and `user_consent` to their captured absolute paths. The lifecycle
runner reopens those private files without symlinks, verifies all hashes and
schemas, then retains immutable captured bytes and rechecks file identity/content
at each boundary. No public review submission or second GitHub identity is needed.

Consent, approval and evidence inputs are checked before writes and under the
host lock, then again at lifecycle boundaries, including while the Linux helper
holds the process and writer locks before clearance. Input identity, mode and bytes
are checked; lifecycle-layer absence is a pinned state too. A layer appearing
concurrently must fail, not silently join the baseline. Effective configuration
and live environment are read before any activation delta. Only disabled/absent
admissions and an empty/absent consented-owner setting qualify as the initial
baseline. Exactly the two policy fields plus the standard fresh launch token are
carried through generated config and both runtime comparisons. Generated layer bytes
remain immutable in memory; staged identity/content is checked before and after
resolution/review lookup. Both recovery and startup publish those same bytes
atomically through symlink-free directory descriptors, with private permissions.
Published bytes and identity are checked immediately before Compose under flock. Every other
configuration/environment comparison remains exact.

## Future operator command (not executed here)

From the clean exact reviewed runner checkout, after parent execution approval:

```sh
python3 ops/keinemagie_lifecycle.py deploy \
  --sha 2e132740446101887897eccc36d14d3750afd8cb \
  --image ghcr.io/ptmt/diktat-server@sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1 \
  --ci-run 47832522224 \
  --source "$REVIEWED_RUNNER_SOURCE_TREE" \
  --allowed-ancestor 2e132740446101887897eccc36d14d3750afd8cb \
  --receipts "$PRIVATE_PERSISTENT_RECEIPTS" \
  --guard-url http://127.0.0.1:9876/status \
  --guard-installation "$PRIVATE_GUARD_INSTALLATION_JSON" \
  --artifact-evidence "$PRIVATE_UNCHANGED_IMAGE_ARTIFACT_EVIDENCE_JSON" \
  --activate-canonical-owner /private/operator/canonical-owner-consent.json \
  --activation-approval /private/operator/canonical-runner-approval.json
```

Do not preedit base, override or the installed lifecycle layer. The command must
prove the live Compose hash, volumes and environment before planning its delta.
No owner ID appears in this command. Provision the private files out of band.
Use canonical deployment paths and the independently installed all-writers daemon
guard. Preserve all original runbook prerequisites in [README.md](README.md).

## Forward recovery and old-writer audit

Before ingress fencing, activation durably writes a separate
`compose.canonical-recovery.yml` containing the unchanged image, private-only
network, `restart: no`, fresh launch token and BOTH canonical policy fields. It
then consumes `canonical-activation-attempt.json`, binding recovery-layer hash,
runner SHA, image source and private receipt directory. Even a crash between those
two writes leaves a recovery file that blocks another command. The effective live
lifecycle layer is replaced only at the existing startup boundary. A failed drain
or backup retains existing process/maintenance barriers. A failed start retains
the one-use launch intent; a failed health or public restore retains ingress
exclusion with readback or the existing explicit readback-required warning.

After an attempt, both activation retries and ordinary deploy/bootstrap entry are
refused. Do not delete the marker/recovery layer or restore old Compose config to
get around this check. Do not restore an old config that clears either policy
field. Do not reuse the saved launch token blindly. There is no recovery/resume
command, repeated lifecycle, old backup substitution or automatic rollback.
Recovery requires independent inspection of current generation, container exit,
locks, writer exclusion, all six current stores and retained receipts, followed by
a separately reviewed forward-only procedure with a policy-aware image. Retain
both policy fields and all existing bytes even if new admissions are later turned
off under a separate approved policy change.

Old-writer audit: disabling admissions affects future jobs only. Existing canonical
rows retain raw provenance, canonical IDs/source versions and annotation semantics.
A pre-policy writer can drop unknown fields or misinterpret those rows even with
the flag off. All protected-volume aliases, background workers, direct/indirect
Compose recreation, daemon deploy/edit/apply/rollback/webhook paths and unowned
restart paths therefore remain excluded. An old writer is never safe rollback.
No job, raw segment, receipt, uncertain hold, budget, setting or metadata is
rewritten to manufacture acceptance. Six fresh full archives, generation-matched
positive ACK, writer locks, startup barrier, launch-token handoff and both durable
preservation comparisons remain mandatory.

## Validation and outstanding gates

Synthetic tests execute the operator CLI against fake Docker/Compose/GitHub
registry-publication commands and real helper subprocesses, flock, tars and volume
inventories. Native macOS and isolated Linux execute the unwrapped script with a real
127.0.0.1 guard server. Linux fixtures use a network-disabled, read-only Python container.
No production volume, credential or provider is mounted. RED/GREEN logs and
sanitized detailed receipts live outside source under
`/Users/tinyserve/.hermes/cache/scratch/canonical-owner-activation-validation/`.

Before integration: remote exact-SHA independent review and parent acceptance.
Before execution: explicit parent execution authorization, owner-bound private
consent, trusted-parent private approval with authenticated actual review provenance, unchanged-image actual artifact
acceptance, fresh live guard/all-writers audit and same-image/baseline proof.
Synthetic acceptance does not complete these gates. No production activation,
new canonical admission, migration, resume or paid operation is claimed here.


## Fix3 validation matrix and evidence classification

| Gate | Required evidence |
|---|---|
| Baseline | Original 62 ops tests at `ad4021bb7d680138033a46bdde7ab693852de6b2` |
| Staged race RED/GREEN | Actual unwrapped CLI, mutation on final source-review lookup before Compose; owner, flag, launch token and symlink variants; no writer start, durable intent/recovery retained |
| Parent approval | Supported constructor and full CLI; hashes, exact tuple, stale source, real-receipt schema, independence, user/owner binding, duplicate/unknown fields, permissions and symlinks |
| Native host | Full ops suite on native Mac filesystem with real loopback guard; six nonempty stores and all original fence/backup/recovery assertions |
| Linux drift | Original bind-path CLI probe with fixed logical labels and changed identity fields; failed receipts preserved, no private contents |
| Publication | Source manifest bound to tested committed blobs, normal candidate push, remote SHA readback; distinct parent postpush independent review remains required |

Fix3 sanitized logs and manifests are retained outside source in
`/Users/tinyserve/.hermes/cache/scratch/canonical-owner-activation-fix3-evidence/`.
The earlier Linux failure remains preserved in
`canonical-owner-activation-validation/GREEN-linux-final.log`. A successful fresh
probe alone cannot identify the old changed file or prove a filesystem cause.
Drift failures now emit only a logical input label and changed stat fields and/or
SHA-256 values; they never print document bytes, owner IDs or credentials.
