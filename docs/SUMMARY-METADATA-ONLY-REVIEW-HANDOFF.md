# Metadata-only correction — independent recheck required

Branch: `fix/summary-contract-forensics`.
Correction base: `b937403d2d4314c9a33c37f118d50c3dad23f436`.
Complete candidate base: `56621e10382b8abf5bc94bc7eb0b67396da8c168`.
The post-push handoff identifies the exact SHA and verifies it against the remote ref. This document is implementation evidence, **not an independent PASS verdict**.

## Decision and scope

Remove the never-deployed private raw-response sidecar feature, rather than grow lifecycle/backup infrastructure. P1/P2's writer, readiness gate and cleanup implementation are completely removed. There is no claim to have repaired the removed expiry algorithm. Startup/periodic runtime is identical to the complete candidate base. Existing source whitelists, exact citation validator, distinct typed ID/quote failure reasons and bounded existing receipts remain.

No new private payload storage, backup exclusions, deletion/migration of existing data, archive erasure promise, marker reset, paid retry or summary/recovery-cap change. Existing six-volume backup preservation is untouched. No already-deployed sidecars from this unshipped feature require migration. See `SUMMARY-SOURCE-CONTRACT-AUDIT.md` for the backup decision and forensic limits.

## Executed evidence

- Exact independent P1/P2 tests were re-run in `/Users/tinyserve/.hermes/cache/scratch/postpush-b937-probe/server`: both RED as reported (global admission fenced; malformed record blocked independent expiry). No provider calls. The original probes/log remain preserved.
- Added `TestSummaryRejectedResponseMetadataOnlyHTTP`: RED before removal, GREEN after. Synthetic loopback production HTTP/SSE/validator checks three rejection types; exact source enum; no sidecar directory; no raw/base64 output in durable fixture files; receipt field allowlist, digest/length and exact typed branch/ID; sanitized public GET; attempted marker and byte-identical persisted job after reopen/recovery/claim; no second dispatch.
- Added `TestSummaryUnusedSidecarsDoNotAffectLifecycle`: RED before removal, GREEN after for an obstruction, malformed-plus-expired synthetic records and symlink. Verifies live unrelated admission before/after obstruction removal, unchanged existing target data and paid job bytes, zero provider calls. It does not claim periodic cleanup exists: runtime is restored exactly to base.
- Preserved/enhanced `TestSummaryContractRecoveryCitationRejectionHTTPPipeline`: 1,848-segment/12-step synthetic recovery; exact `segment_id`/1847 versus `quote_not_verbatim`/0; prior work/source/summary preservation, consumed-consent replay and no reclaim.
- Final `go test -race -count=1 -json ./...`: **1,079 passing test/subtest events, 28 skips, zero failures**, package `diktat/server` passed. Log: `/Users/tinyserve/.hermes/cache/scratch/summary-no-sidecars-full.json`. Reduced count relative to old candidate reflects removal of tests for the deleted storage feature, not suppressed test failures. Private snapshot audit remains opt-in/skipped in this run.
- `go vet ./...` and `git diff --check` succeeded. Per-file tool lint cannot resolve Go package dependencies; the actual complete-package vet/test commands above succeeded.
- Source comparison: `server/server_runtime.go`, `ops`, `compose.yaml`, `web` unchanged against complete base; `learning_analysis.go`, source-schema implementation/tests and citation-contract tests unchanged against correction base.
- Original dirty checkout: all 655 captured tracked/untracked file hashes, full status and HEAD unchanged (includes the user's original dirty files). UI checkout: all 3,342 captured hashes, status and HEAD unchanged at `e75b1c212d2d319b555c1f2fc9c8997326d432c3`. Snapshot receipt: private scratch `summary-no-sidecars-preservation.json`.

## Reviewer acceptance / remaining gates

Independently verify absence of raw writes and lifecycle/backup coupling, preserved whitelist/schema and strict local grounding, non-content typed receipts, consumed consent and no new dispatch/recovery paths. Review both correction and complete candidate diffs. The removed expiry/owner-capacity APIs are not expected to compile in the old probe suite; use the preserved old archive to reproduce those findings and current committed regressions to verify removal semantics.

No integration, deployment, Portal access, live inference, recovery submission or production mutations occurred. The approved UI candidate is still unmerged. Parent must dispatch a fresh independent post-push recheck, then integrated review before release. Additional paid generation remains unauthorized; historical root cause and successful live summary remain unproven.
