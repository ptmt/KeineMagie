# Podcast queue / read pressure — code published

Published 4 December 2026. Independent public readback: **09:51:15 UTC**. This is code delivery, not a real signed-in trace or new paid-quality acceptance.

## Exact release

- Source **`eff417ba0e04b19109e7b31d6b1535e9882a58cb`**, distinct post-push read-only Codex APPROVED, no material findings. Ordinary non-force fast-forward of remote main from freshly verified **`7ec11f55b1b63be537cd64293daec045dcb6767e`**; exact main read back. No product edits after review. Coherence v1/v2, compact transcript, lazy bootstrap and Kribbel source retained.
- **Build server docker image** CI **47309520299**, job **144960979922**, attempt 1, success. Actual downloaded CI publication receipt and pulled immutable arm64 image: **`ghcr.io/ptmt/diktat-server@sha256:1e78dcf2afb9fa2a87fc5661d79dd0571ffdc4def66d1f558e9a7a479be9cfbd`**. OCI revision and actual runtime match.
- Container **`ab995bb86bab24183486b358d492094e9d5c9ff9738777481cf4c4e67971ca4c`**, started **09:50:52 UTC**. Normal `ops/keinemagie_lifecycle.py deploy`, installed managedCompose guard at port 7070, positive same-generation ACK rechecked before TERM. Receipt **`20261204T095038-4fdd2fcd553e`**. No bootstrap, first-stop reuse, forced interruption, historical restoration, automatic generation or old-writer rollback. Existing guarded Compose exception, not automatic tinyserve deployment.

## Delivered behavior and native compatibility

Read/artwork/mutation buckets remain bounded independently; read throttles carry Retry-After. Cold bounded retry shows neutral waiting and retained skeletons, while loaded lists remain visible. Coalesced reads, owner/generation fencing, cancellation and bounded mixed-error backoff preserve action errors and other-job progress.

Explicit imports/retries and explicitly consented existing-episode summary continuations no longer enforce the former owner-two occupancy limit. Summary continuation joins the durable FIFO tail only on new admission; replay does not move or rewrite it. No new job is created by deployment. Global unsettled **32**, retained owner **30** / global **500**, daily import **4**, single-worker execution and all expense/uncertainty controls remain unchanged.

Native source and request/response job models are unchanged. Existing routes, identity, CSRF, checkpoint and admission identities remain; the rate-limit code/header is additive and legacy `max_active:2` remains a compatibility field, not an ordinary occupancy gate. Shared-handler security/admission tests were part of the exact-source review. No native build/upload is required for this compatible web/backend release; physical-device acceptance is not claimed.

## Evidence actually executed

- Exact candidate independent review: Node **299 pass / 1 existing skip**; focused Go race **25 top-level + 33 subtests**; boundary **8 + 5 security subtests**; adversarial last-global-slot/replay/cancel/reopen **eight repetitions**, no provider calls. Distinct real Go TLS + Chromium cancellation/held-GET and late-429 cap fixtures passed, preserving four jobs/four admissions. These are retained prepublication receipts, **not rerun during deployment**.
- Prior exact-source full race **243.325s** is reused, not presented as fresh. Independent read-only Codex's sandbox-denied optional probes were not tests.
- Fresh lifecycle operator suite **48 passed**. Actual immutable image passed outstanding HTTP/background drain, matching-generation ACK, startup maintenance refusal, root/nonroot one-use handoff/replay/concurrent-start refusal and ambiguous-hold preservation. Network-disabled fresh current five-job snapshot passed no-rearm/job-budget preservation across startup, scheduler ticks and drain.
- **37/37 packaged and public HTTPS assets exact**, **23 relative import targets packaged**. `/health` **200**; history, Dictation and browser-session guest endpoints **401**.
- Fresh actual live HTTPS assets + intercepted synthetic-only API: **four Chromium/WebKit mobile/desktop configurations** passed unchanged cold-throttle/skeleton identity, retained list, cooldown coalescing, four explicit queued admissions, fifth daily-cap rejection and cancellation assertions. No page errors or horizontal overflow. Cold Chromium mobile and canceled WebKit desktop screenshots visually inspected. All application APIs were routed to loopback before bootstrap; no production app mutation or provider call.
- Supplemental live-core pure repro execution and Obsidian vault discovery were grouped in a tool command that is **pending approval and has not run**. Retained exact-source integrated race evidence above is not relabeled as fresh live-core execution.

## Fresh state, not the historical snapshot

Fresh preflight and locked deployment inventories contain **85 non-runtime durable files across six volumes**, not the previous release's 86. Fresh state already contained **five completed jobs**, including intervening user activity; no historical snapshot was restored. Both locked preservation boundaries and independent final comparison passed with **zero serialization exceptions**. All six fresh archive digests were rehashed. Jobs, budgets, holds, receipts, settings, configuration, worker and unrelated containers are preserved. Historical **655/309-file** manifests and separately fresh original **HEAD/status** all match.

Montag remains **1848/1848 source/translations, 12 saved steps**; Folge 35 **767/767, six steps**. Fresh Kribbel is now **completed, 1582/1582, one saved step**—the prior failed/zero-translation state is historical. Two other completed jobs have **2113/2113** and **961/961** fragments. These were observed before replacement and preserved; the release did not generate or repair them, and no new semantic-quality claim follows.

## Retained handles and limits

Sanitized receipt: `docs/evidence/podcast-queue-publication/publication.json`.
Private evidence root: `/Users/tinyserve/Projects/KeineMagie-podcast-queue-release-receipts/`:

- `postpush-approved.md`, `ci/image-receipt.json`, `ci-run.json`, `ops.log`;
- `registry-drain-20261204T094935Z/result.json`, `registry-handoff-20261204T094939Z/result.json`, `terminal-image-result.json`, `artifact-evidence.json`, `image-assets.json`;
- `deploy-live/20261204T095038-4fdd2fcd553e/verified.json`, `drain-ack.json`, locked inventories and six archives;
- `publication-verified.json`, `preservation-summary.json`, `fresh-preflight-summary.json`, `live-browser.py`, `live-browser.log`, `live-browser/results.json` and PNGs.

Owned image fixtures stopped/removed and disposable volumes archived/removed; receipt scripts and release worktree retained for parent readback. Existing coherence PTY/worktrees untouched. No actual user trace, new paid provider quality, automatic resume, bulk queueing or native upload. Whole-request/body deadlines remain a preexisting limitation: retry bounds constrain completed failures, not stalled bodies. CI retains its existing Node-action deprecation annotation.
