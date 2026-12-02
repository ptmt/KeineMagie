# Summary integration published — 2 December 2026

**Follow-up candidate, not deployed:** the user's subsequent request to fix unusable retry is implemented in [repeatable explicit retry](SUMMARY-REPEATABLE-RETRY-HANDOFF.md). It replaces the lifetime one-replacement restriction with receipt-preserving, user-confirmed bounded attempts; separate post-push review and deployment remain required. The historical production facts below are unchanged. No new live paid attempt has been authorized or sent by the implementer.

## Delivered code, not a recovered summary

Independent post-push review approved exact source `3a29391ffc8024e6d5021e33c0530e17fb3b2d02` against `56621e10382b8abf5bc94bc7eb0b67396da8c168`. The review inspected all 20 preserved backend/UI parent paths and fresh regressions. Its approval is code-quality/admission evidence, **not real-provider success**. This supersedes the pending-review/publication status in the integration handoff.

Fresh main was still `56621e1`; ordinary non-force fast-forward published the approved source unchanged, preserving KM001, web flicker and all intervening work. Hosted **Build server docker image** run **46883953987**, build job **143470048737**, attempt 1 **succeeded**. Exact immutable image:

`ghcr.io/ptmt/diktat-server@sha256:e6e0a8960bf918f6428779c893f35e8337031501932293b4d0eab7bbeaf98aa4`

The actual registry image passed isolated startup-maintenance refusal, outstanding HTTP/background drain, matching-generation ACK, one-use launch handoff and uncertain-receipt preservation. A separate network-disabled exact-runtime copy of the current private job snapshot preserved all job/budget objects across startup, repeated scheduler ticks and drain: terminal summary never rearmed. Focused race-enabled source tests and UI tests separately verified recovery/claim/replay and no automatic POST. All owned fixture containers exited and were removed; disposable volumes were archived before removal. No production credentials or network were available to the isolated tests.

## Production release and verification

Normal `ops/keinemagie_lifecycle.py deploy` completed, using the installed managedCompose guard at port 7070. The old generation's positive ACK was validated and rechecked before TERM. No bootstrap, forced interruption, old-writer rollback, historical restore, cap/hold adjustment or iOS upload.

- Old source/image: `99f30cbf306f87f3a8080b0bf1e3266dd9f16581` / `7d42a46ad635`.
- Replacement started **12:48:10 UTC**; independent exact-image/public verification **12:48:33 UTC**.
- **37/37 public assets** match committed source bytes. HTTPS health **200**; history, Dictation and session **401**. Translation GET: browser-Origin and invalid session-shaped bearer **401**; disabled legacy no-Origin route **503**, unchanged behavior.
- Six fresh archive digests independently verified. **83 current durable files across six volumes** byte/metadata-identical at both startup and before ingress restoration, with **no serialization exceptions**. Existing/new receipts, holds, budgets, keys and cache retained. Environment/caps, mounts, worker and unrelated containers unchanged.
- Original dirty checkout **309/309 files plus HEAD/status exact**; no other worktree reset or edited.
- Chromium and Playwright WebKit passed the complete live-static-assets/synthetic-API matrix, five locales, focus/cancel/stale-offer fences, zero full-app POSTs and zero page errors. Russian narrow consumed-state screenshot inspected: no retry button, readable automatic format/citation-validation explanation and technical-investigation copy. Module tests intentionally exercise intercepted synthetic POSTs; none reach production. This is **not authenticated private owner-flow or real-provider verification**.

One independent verification script initially compared runtime lifecycle/lock records too and failed. Reusing the committed `durable_inventory` filter confirmed the exact 83-file durable comparison; no deployment rerun, weakened production gate or data edit occurred. Original receipts retained.

## Actual job and remaining recovery decision

Fresh post-deploy network-disabled read-only audit: root job `completed`, summary `attention / summary_invalid_output`, one completed **leaf citation** rejection, **zero saved steps**, attempted=true, no result. The one authorized replacement remains consumed. All job objects and podcast budgets equal the fresh pre-stop snapshot; old attempt and replacement receipt unchanged, **zero new paid attempts observed**. Source/translation count **1848/1848**, raw segment-array SHA-256:

`5f50270fe598156b0fed37f340d2cf6cd26acc39e05cb3b3915a7c14e7dc7967`

The exact-source pure audit independently validates the transcript digest/checkpoint and 8-leaf/12-step plan. Rejected response text was discarded; invalid segment ID versus non-verbatim quotation remains unknowable. Whitelisted source IDs and typed metadata improve the contract/diagnostics but do not guarantee future model correctness.

**There is currently no supported additional-attempt route for this consumed recovery.** `podcastSummaryRecoveryToken` refuses any existing recovery; replaying its accepted token is idempotent and cannot enqueue another plan. Normal creation and duplicate episode paths retain their uncertainty/identity fences. Re-login or clicking again cannot resolve this.

Next decision is whether to authorize a separately specified, bounded, receipt-preserving additional-attempt capability and its independent review, then give **new explicit additional-usage consent** for the exact owner/job/transcript and bounded plan before execution through legitimate authentication. Such a capability is **not implemented or approved here**; no marker/token resets, old-receipt rewrites, unbounded retry, alternate import workaround or paid experiment was performed. Consent alone does not make the exhausted endpoint work. Keep the actual-summary task open.

## Evidence

Private persistent receipts: `/Users/tinyserve/Projects/KeineMagie-summary-integration-release-receipts/`:
`ci/image-receipt.json`, `artifact-evidence.json`, `terminal-image-result.json`, `publication-verified.json`, `preservation-summary.json`, `readonly-summary-result.json`, `readonly-contract-audit.log`, `request-routes.json`, `live-assets-synthetic-summary.log`, `screenshots/`, and `deploy-live/20261202T124802-4a0428115566/` (positive ACK, six backups, inventories, verified runtime).

Independent review: `/Users/tinyserve/.hermes/cache/scratch/summary-integration-independent-3a29391/REVIEW.md`. Current release checkout retained for parent verification; foreign candidates and original dirty checkout untouched.
