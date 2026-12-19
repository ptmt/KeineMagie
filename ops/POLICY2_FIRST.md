# Local first migration: policy 2 / restart-1

This is a **one-way local experiment**, not an installed receiver, a production
command, or `km-compatible-v1` evidence. The policy-2 writer can persist a
journal the predecessor rejects. Do not mark the prior-reader/writer check
true, feed this result into ordinary admission, or attempt a data rollback.
No existing gate imports this code.

## Reproduce

On the ARM64 Docker test host, with the two cached test images and the
original offline acceptance directory (index, extracted `published`, `fwd/prior`,
`fwd/suite`, `fixtures/next`, checksummed Go module cache in `input/mod`):

```sh
bash ops/tests/policy2_local.sh "$ACCEPTANCE_DIRECTORY"
```

This streams only synthetic data and selected files into nonroot, network-none,
read-only containers with disposable executable tmpfs. No host mounts or
pulls. It checks the archive's index and executable hashes, not a fresh
registry attestation. `prior` is the recorded Linux rebuild of 2e132740,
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
helper, tokens, backups and mount identities. A service-specific first-only
admission and recovery adapter must independently bind verified publication,
current private inventory and uncertainties, review and maintenance authority;
repeat preflight under exclusion and preserve the original attempt on failure.
Real worker readiness, private routing, ingress fencing and external health
remain untested. Future compatible releases still need their own ordinary
admission against a policy-aware predecessor.
