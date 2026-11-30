# First-stop authorization and independently reviewed bootstrap plan

**Execution outcome (2026-11-30):** the guarded one-time bootstrap and forward verification are complete; backend/web are serving the exact combined image. See [CAMERA-EPISODE-PUBLICATION.md](CAMERA-EPISODE-PUBLICATION.md). The earlier blocked-state paragraphs below are historical, not the current deployment state.

The user explicitly authorized the one-time old-generation interruption risk (reply «разрешаю»). This resolves the earlier consent blocker. It does not authorize automatic ambiguous paid resume, old-writer rollback, future forced stops, or bypassing tooling approval.

## Fresh verified starting state — 2026-11-30 UTC

- Clean candidate `36eed007460e0e107ce2c7a8aeae8ee62aa0dbb8` includes accepted Camera/Episode `e4a9332711be8239dd9dfc9df26eb60e5ab73734`; freshly fetched remote main `8563838e300b0593cfc37e007c8814504b58d1a4` remains an ancestor.
- Actual running container `b9bffb1e6b70e58849900f6f348778dd4be614f7ba3e2f70f2682219915a9974`, source `cb114fce341425b741f54c9478dd70c3e1a14806`, image `sha256:78a8ff8598aa96d67b1e2b83d07b8ca24f90f2ae7208f011eabb386eb971bc6b`.
- Restart policy already `no`; no published ports. Networks: `tinyserve_edge` plus internal `tinyserve_podcast_private`; the latter has exactly backend and private worker.
- Public health 200; private history 401. Read-only podcast observation: one completed and one failed job, not a stable post-stop classification and not proof of zero in-flight work.
- Fresh original dirty manifest: 309 files. Six mounted volumes retain 78 data files plus four key/auth files and an empty cache. Coach cap remains 10,000,000 micro-USD; no money changes.
- Private read-only manifest: `drain-preservation-authorized-bootstrap-before.json`.

## Independent review

`authorized-bootstrap-plan-review.txt` conditionally approves the design, with concrete execution gates. It explicitly does not approve stop before those gates. No original source changes or production commands were delegated to the reviewer.

## Required executable sequence

1. Establish one service-specific lifecycle runner using the exact existing Compose project/base/full durable override, no dependencies or unrelated-service recreation. Prevent competing tinyserve deploy/webhook/edit-with-deploy/apply/rollback, and keep old/replacement restart automation disabled.
2. Preserve private exact effective configuration, every mount and key, dirty manifest and a pre-stop snapshot. A live snapshot is non-atomic, not a stable backup.
3. Normal non-force source publication, exact server CI, pull immutable registry artifact; prove actual artifact barrier refusal and lifecycle behavior in isolated synthetic runtime without production credentials or paid calls.
4. Apply an explicit persistent ingress-maintenance fence. Edge disconnect of only the old backend is acceptable after ingress coverage proof, but does not drain old work. The replacement must remain disconnected in its effective Compose configuration too.
5. Persist an operator-imposed lifecycle maintenance hold. Never manufacture an old `complete.json`. Perform the explicitly authorized FIRST interruption, verify actual process exit and absence of writers, then take stable private complete backups and inventories.
6. Classify outstanding identities and every receipt/hold without rewriting them. Any active, queued, resume-pending, unreadable, malformed or unclassified podcast keeps the FULL startup barrier. No automatic recognition/translation replay; no deletion/reset/refund. RSS metadata claim recovery is not paid recovery.
7. Only if classification proves no automatic ambiguous work: acquire existing lifecycle lock offline, archive barrier/classification, clear only specifically authorized lifecycle records, fsync, launch exact policy-aware image while ingress remains fenced. Any ambiguous identity needs reviewed quarantine before release; historical snapshots cannot substitute.
8. Verify durable data, per-job objects and separate budget/hold bytes; allow only reviewed RSS metadata changes after startup. Verify configuration/security/mounts, other container IDs, worker readiness, private 401, exact assets, sanitized logs and lifecycle generation. Restore ingress only after safe startup; verify public TLS health 200.
9. Future runner must require actual generation-matched running/fenced/complete ACK before stop and explicit offline clearance. Never use timeout or idle scan as ACK. Failure retains barrier and data, never old-writer rollback.
10. Only after backend verification, exactly one explicit iOS publish dispatch; follow actual Apple upload success, archive marketing/build/source/UTC/job receipts. Do not claim tester availability.

## Integration verification — 2026-11-30 UTC

The managedCompose guard is now durably installed and read back with its pinned
binary/launcher/plist hashes. Application containers were unchanged by that
installation. The runner uses a canonical service lock and one-time ledger,
compares the existing Compose config hash before interruption, and binds the
immutable image to the exact CI run/attempt publication receipt. Quoted launcher
paths are parsed as single arguments. Portable fixtures honor TMPDIR.

Local host tests and Linux Python 3.12 container fixtures passed (39 tests). Full
Go race tests passed in 175.650 seconds and full vet passed after the one-use
handoff change. Native/web source remains the accepted combined source. These
are source-level gates, not evidence of deployment or an Apple upload. Exact
registry artifact/runtime acceptance and post-stop classification remain required.

## Historical integration boundary (superseded by guarded installation) — not another request for first-stop permission

Installed tinyserve v0.1.21 (`aae5b25`) has no drain hook or no-rollback integration. Registry still specifies `keinemagie:local`; generic deploy regenerates configuration without the complete private-worker override and calls Compose Up before health checks; health failure invokes old-config rollback and stack-wide Up. Merely changing image cannot fix that. Remote v0.1.23 comparison contains backup and launchd changes, not a deployment-hook fix.

The independent reviewer accepts explicit service-specific Compose as the narrow deployment primitive, but it must not be represented as lifecycle-aware `tinyserve deploy`. The requested supported tinyserve flow and durable exclusion of its unsafe mutation/rollback paths have not been implemented or proven. A shared-daemon lifecycle/guard change, or an explicitly accepted Compose-managed exception with enforceable exclusion, is a new infrastructure boundary. No shared daemon replacement or unguarded workaround was attempted.

Production remains running and unfenced. No stop, quarantine, source push, image release, Apple dispatch, paid call, or owner-data rewrite occurred in this attempt. The old `deploy-combined.py` guard remains intact. This document is an actionable reviewed design, not an execution receipt.
