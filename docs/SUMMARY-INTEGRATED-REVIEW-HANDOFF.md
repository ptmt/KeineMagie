# Summary integration — historical review handoff

**Closed 2 December 2026:** independent post-push review APPROVED exact `3a29391`; hosted CI and normal positive-ACK production deployment completed. See [publication and remaining recovery decision](SUMMARY-INTEGRATION-PUBLICATION.md). Historical pending gates below are superseded; actual summary is still not recovered.

Date: 2026-12-02. Owner: `deleg_5d24dc4c/task-0`. Worktree: `/Users/tinyserve/Projects/KeineMagie-summary-integrated`, branch `candidate/summary-integrated`.

## Exact inputs and review status

- Common base / observed remote main: `56621e10382b8abf5bc94bc7eb0b67396da8c168`.
- Backend: `f82983aa77d736f7c97f2af7905974787f72aba5` (`fix/summary-contract-forensics`), including its preceding `b937403` commit and removal of the never-deployed sidecar feature. Existing independent post-push review `deleg_72bbf846` found no actionable issues; durable receipt is `SUMMARY-NIGHTLY-RECHECK-2026-12-02.md` in the preserved backend worktree.
- UI: `e75b1c212d2d319b555c1f2fc9c8997326d432c3` (`fix/summary-validation-root`). Located actual independent post-push review `deleg_2db62a1c/task-0`: PASS in UI-only scope after real source, scoped Go/Node and Chromium/WebKit checks; log retained under the default profile's delegation cache.
- Read TODO, the fresh recurrence audit and candidate docs first. Owned process list, delegation manifests, worktree registry and remote summary refs showed no other active integration/review worker. This worker alone owns this integration branch, not deployment.
- Merge preserves ancestry of both existing candidates, with no conflict and no reimplementation. Every changed input path is byte-identical to its respective candidate (8 UI paths, 12 backend paths). No new production logic or assertions were written. Prior RED/GREEN evidence remains in the candidates' documents; the results below are fresh integrated regression evidence, not a new TDD claim.
- **The integrated candidate has NOT received its distinct independent post-push review.** Parent must dispatch a fresh reviewer against the exact remote-verified SHA returned at handoff, using the common base above. Standalone reviews and this implementer's checks do not close that gate. No main merge or deployment in this stage.

## What the integration does and does not establish

The existing source contract uses original global zero-based segment IDs, with exact source strings serialized into the user message. The summary instructions request original IDs and verbatim quotations, including source-language phrases. Leaf schema now whitelists exactly supplied IDs; reduction schema whitelists IDs from validated children, sharing one citation definition. Strict schema decoding, allowed/range checks, exact source substring matching and exact reduction child pairs remain mandatory. No normalization, quote replacement, discarded evidence or fabricated summary.

Typed private response metadata distinguishes `segment_id` from `quote_not_verbatim`, retaining the legacy broad `citation` reason, digest and byte count. No raw rejected prose, sidecar writer, expiry loop, backup exclusion or new storage health gate. Existing raw-discarded receipts remain ambiguous. Source-ID whitelisting closes a proven structural contract gap; it does not prove which historical branch failed or guarantee model quotation accuracy.

UI reads the authenticated GET offer before presenting retry, hides consumed/unavailable offers, and offers GET-only refresh after a status-read error. Automatic validation failure is explained without asking the user to check their transcript. Existing explicit consent, owner/job/navigation/focus fences and no automatic paid dispatch remain. Native UI is not modified.

## Fresh integrated execution

Private logs/screenshots: `/Users/tinyserve/.hermes/cache/scratch/summary-integrated/`.

- `go test -race -count=1 -timeout=300s -json ./...`: package PASS, **187.978s; 1082 test/subtest passes, 28 skips, zero failures**. JSON counts parsed, including both separate 1848-segment/12-step recovery pipelines (UI and backend), metadata-only rejection, unused sidecar lifecycle, typed branches and source-schema bounds/reduction tests. The optional private audit is skipped in this full run and executed separately below.
- `go vet ./...`: exit 0, empty diagnostic log.
- `node --test web/tests/*.test.mjs`: **271 pass, 1 existing skip, zero failures**; existing localStorage experimental warning.
- Existing `web/tests/episode_summary_browser.py`: Chromium and Playwright WebKit PASS against actual integrated assets with synthetic intercepted APIs. Five full-app locales per engine, five module and five full-app keyboard-cancel focus locales, six stale-view cases, moved-focus preservation and one explicit consent-bearing synthetic accept. Full-app POST count **0**, page errors **0**. Module harness intentionally sends synthetic requests in authorized-action cases; these are not paid provider calls.
- Directly inspected actual narrow WebKit Russian consumed-offer screenshot: readable automatic validation explanation, technical investigation rather than user verification, no retry button, no clipped error copy. This is a local synthetic render, not live authenticated production or physical Safari verification. Separate independent integrated source review remains pending.
- `SUMMARY_AUDIT_SNAPSHOT=.../summary-recurrence-reaudit/jobs-private.json go test -count=1 -run '^TestSummaryPrivateSourceContractAudit$' -v .`: PASS, read-only snapshot with no store-open/network. Verified 1848 source segments, exact digest/checkpoint, eight leaves, twelve planned steps and exact-source synthetic citations through the strict validator. This does not reconstruct the discarded output. Only aggregate counts/ranges were logged.
- `git diff --check`, staged check, no unmerged paths, changed-file conflict marker scan: PASS. Actual JS dictionary import: all five locales have the same 104 keys and all four recovery/status keys. Input path equality proves no source was lost during integration. `ops`, `compose.yaml`, runtime lifecycle and `.github` unchanged against base.

Setup issues preserved: system Python lacks Playwright; the guessed legacy Hermes Python path does not exist. The existing `km-session-venv/bin/python` successfully ran the unchanged complete browser harness. Neither setup failure was a product failure or claimed browser pass. No dependency installation or assertion weakening.

## Preservation and historical limit

Fresh pre/post manifests confirm HEAD, full status and every captured tracked/untracked nonignored file identical in the original checkout (655 files), UI candidate (3342), backend candidate including its existing untracked docs/lock (3351), and recurrence re-audit checkout (3341). Only an own empty generated test lock was removed after tests exited and lsof showed no holder. Existing foreign locks and worktrees were not modified.

No production access or mutation, provider call, recovery POST, accounting/hold change, limit change, six-volume/backups modification or original translation/receipt rewrite was performed here. Production preservation is based on non-interference plus the preceding fresh read-only audit, not a new six-volume hash claim.

Latest production observation remains the separate **2026-12-02 12:23:23 UTC** audit: running image `7d42a46ad635`, source `99f30cbf306f87f3a8080b0bf1e3266dd9f16581`; replacement accepted **2026-12-01 15:34:06.283842003 UTC**, response **15:34:23.296941203 UTC**, leaf step 0, 3719 bytes, schema passed, `citation`, zero saved steps. Entire target job/1848 source+translation segments and archived original attempt remained equal to its previous snapshot. **The user's summary is not recovered.** Rejected output was discarded; invalid ID versus non-verbatim quote is not historically provable.

Standing publish approval covers reviewed code, not another paid generation. The single authorized replacement is consumed. Hold publication for the independent integrated verdict; never rearm/retry this job or widen consent as part of implementation or review.
