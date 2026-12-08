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

The private approval file has exactly `subject`, `pull_request` (positive integer),
`review_id` (positive integer) and `reviewer` (GitHub login). Its `subject` is:

```json
{
  "version": 1,
  "mode": "canonical-owner-activation",
  "runner_sha": "<remote independently reviewed full commit SHA>",
  "blobs_sha256": {
    "ops/keinemagie_lifecycle.py": "<SHA-256 of exact committed bytes>",
    "server/drain_protocol.go": "<SHA-256 of exact unchanged committed bytes>"
  },
  "image_source_sha": "2e132740446101887897eccc36d14d3750afd8cb",
  "image": "ghcr.io/ptmt/diktat-server@sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1",
  "image_id": "sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1"
}
```

This is not accepted on local attestation alone. The runner reads that PR and
review from the fixed `ptmt/KeineMagie` repository through authenticated `gh api`.
The PR head and APPROVED review commit must both equal `runner_sha`, the reviewer
must match the recorded login and differ from the PR author, and the entire review
body must be duplicate-free JSON equal to `subject`. A comment, stale review,
self-review or plain SHA is insufficient. A local Codex post-push verdict is a
separate candidate-integration gate; it does not automatically create this GitHub
execution approval. Creating or submitting public review messages is outside this
implementation task. Publishing a later PR can trigger image-build validation;
coordinate that separately rather than treating candidate push as publication.

Consent, approval and evidence inputs are checked before writes and under the
host lock, then again at lifecycle boundaries, including while the Linux helper
holds the process and writer locks before clearance. Input identity, mode and bytes
are checked; lifecycle-layer absence is a pinned state too. A layer appearing
concurrently must fail, not silently join the baseline. Effective configuration
and live environment are read before any activation delta. Only disabled/absent
admissions and an empty/absent consented-owner setting qualify as the initial
baseline. Exactly the two policy fields plus the standard fresh launch token are
carried through generated config and both runtime comparisons. Every other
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
inventories. Linux additionally executes the unwrapped script with a real
127.0.0.1 guard server inside a network-disabled, read-only Python container.
No production volume, credential or provider is mounted. RED/GREEN logs and
sanitized detailed receipts live outside source under
`/Users/tinyserve/.hermes/cache/scratch/canonical-owner-activation-validation/`.

Before integration: remote exact-SHA independent review and parent acceptance.
Before execution: explicit parent execution authorization, owner-bound private
consent, authenticated structured GitHub approval, unchanged-image actual artifact
acceptance, fresh live guard/all-writers audit and same-image/baseline proof.
Synthetic acceptance does not complete these gates. No production activation,
new canonical admission, migration, resume or paid operation is claimed here.
