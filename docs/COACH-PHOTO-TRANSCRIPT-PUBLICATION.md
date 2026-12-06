# Coach photo intent and parallel transcript — published 6 December 2026

## Exact publication

- Live source: `7e51acf43518faa77fa7ba2a22bceafdab098ea3`.
- Immutable registry image: `ghcr.io/ptmt/diktat-server@sha256:284e1f63152a4c6af565df3738fa1ab79c3b3da44e0385d83d27409c54b880f4`.
- **Build server docker image** run **47619164533**, attempt **1**, job **145986079210**, success. CI publication receipt, registry digest and running OCI revision agree.
- Container: `739387bcad833fec17dc2035488e3dc9f2b5c6f5c22778e6087d16aeac4751e3`, started **06:45:20 UTC**. Public verification after deployment and again after browser acceptance: HTTPS `/health` **200**; `/v1/history`, `/v1/learning/dictations`, `/v1/web/session` **401**.
- Fresh remote main was `9dd506dc9bd485425cdaba15ad6c0994d4ebeddf`, unchanged since independent review. An ordinary non-force fast-forward published the approved candidate, and remote main readback confirmed the full SHA. All intervening user commits are ancestors, not overwritten. Subsequent publication documentation does not require another deployment.

## Delivered behavior and review

Photo selection during an unanswered Coach exercise now selects **message + image**, not exercise assessment. Explicit click and Enter dispatch the question with the normalized synthetic image in browser acceptance. Selection alone does not upload. Independent answer and discussion drafts survive mode changes and reload; remove restores the answer; text-only submission remains an answer. Existing request identity, failure/retry, cancellation and owner fences remain.

Transcript sentence groups use paired source/translation columns at desktop and tablet widths, source before translation at narrow widths, while retaining original segment controls and anchors. Boundary search, NFC-equivalent text, overlapping matches and exact UTF-16 occurrence selection remain checked. Cross-segment selection stays blocked, including after selection disappears, until explicitly cleared.

The distinct post-push independent review of exact `7e51acf` was **APPROVED**, recorded in `/Users/tinyserve/.hermes/cache/scratch/keinemagie-7e51-independent/REVIEW.md`; actual read-only Codex CLI exited 0 with APPROVED. Coverage is cumulative: the audited `a494d0e → 9dd506d` user base, scoped approved transcript `66db16d`, and the new integrated photo correction. The confirmed photo blocker is fixed. The artwork cache concern was **not reproduced as an authorization leak**, and is not asserted as one.

Independent source gates: Node **312 pass / 1 skip**; photo **12**, separate Enter **12**, answer **12** browser cases; search/selection both engines; Swift XCTest **146 executed / 6 skipped**, Swift Testing **95 passed**. All **340 backend/Go/module files** match audited main, so the earlier full Go race/vet evidence is reused, **not called a fresh full rerun**. The four transcript production files match approved `66db16d` exactly. The unsigned app build is writer evidence, not installed native UI acceptance.

## Fresh deployed-asset acceptance

All tests below loaded actual HTTPS production documents/modules/styles, with **every application API intercepted before bootstrap and forwarded only to disposable loopback fixtures**. Non-allowlisted destinations were denied. No authenticated production requests, application POST/PUT/Delete/logout, real photos, inference, retries or paid calls were made.

| Live HTTPS assets + synthetic APIs | Fresh result |
| --- | --- |
| Coach photo click matrix, Chromium/WebKit | 12 passes |
| Coach photo Enter matrix, Chromium/WebKit | 12 passes |
| Literal text answer, independent draft and cancellation/error matrix | 12 passes |
| Transcript layout, both engines × 320/375/768/1280 × light/dark × 1/2 density | 32 passes |
| Transcript search | Both engines pass boundary mounting, stable original anchors, history, NFC and overlap |
| Transcript selection | Both engines pass exact occurrence `[8,12)`, retained selection, stale owner/source reads and sticky unsupported-selection blocking |

Density/viewport cases are not physical browser zoom. Actual Chromium/WebKit photo previews and desktop/mobile transcript screenshots were directly inspected. The mobile transcript tab strip is horizontally scrolled to Transcript, not clipped transcript content.

Fresh inventory found **37 public and packaged assets**, all exact source SHA-256 matches, and **23 relative import targets** present in the image. Actual HTTPS bytes match all 37 files. Strict CSP matches committed policy; no unsafe script directives were added. Public edge responses are `no-store, no-cache, must-revalidate, max-age=0`, including the more restrictive edge override for bootstrap.js. No cache purge or security weakening was needed.

Retained harness issues: the first async-route adapter used an incompatible internal method signature and failed before application startup; the adapter was corrected to the generated asynchronous API wrapper, without changing fixture latency or assertions, and the full photo rerun passed. The first bootstrap cache verifier expected the origin's `public` directive and rejected the edge's stricter `no-store`; actual headers were inspected and all assets reverified accepting the stricter policy. Neither failure is presented as a passing original run.

## Drain, persistence and cleanup

The installed managedCompose lifecycle guard was read back at its actual local port **7070**. The committed normal **deploy** runner required a fresh, same-generation positive completion ACK before TERM and a new one-use startup-intent handoff. No bootstrap reuse, forced interruption, rearm, old-writer restart or historical-data rollback occurred.

The **actual registry image** passed isolated synthetic concurrent-handler/background drain, maintenance startup refusal, root-to-nonroot handoff, parent-death barriers, uncertain receipt preservation and replay/no-rearm rejection. A fresh private snapshot containing only terminal jobs was also exercised network-disabled on the exact image; jobs/budgets stayed unchanged and no queue was generated.

Fresh locked inventories and archives preserve **85 durable files in six volumes**, all **five completed jobs**, saved translations/summary work, budgets, holds, attempts, account/settings/provider data and **two uncertain foreground receipt files**. All six locked archive digests were rehashed; final durable comparison has **zero exceptions**. Worker/configuration, mount/security settings and unrelated container identities/state are unchanged. Original dirty checkout historical **655/309** hashes and separately current **HEAD/status/index/all 655 file contents** are exact.

The newer artwork cache is bounded **in-memory, additive and rebuildable**; it adds no disk cache or durable-data exemption. Durable changes were not waived as cache writes. No paid job or inference was initiated by deployment or verification.

Owned image/drain/handoff/snapshot fixtures are stopped and removed; disposable volumes were archived before removal. Original evidence, dirty source, unrelated worktrees and containers are retained. Current candidate, docs worktree and receipts remain available for parent readback; no broad cleanup was performed.

## Limits and remaining work

- Native intent-helper/CoachView code is on main, but **the native fix is not installed or uploaded in this release**. The automatically triggered iOS run **47619164500** was cancelled; its TestFlight job executed no steps. No workflow dispatch/upload was requested. Previous build availability and physical installation remain separate.
- Existing native source-contract failures and wire-fixture setup issue remain documented baseline findings; this server/web release does not claim them repaired.
- The pre-existing star PUT-success / coverage-GET-failure recovery UX remains **unfinished**. This release must not be reported as fixing it.
- Physical Safari/camera, live vision/language quality, signed-in owner integration and real paid race acceptance are untested. No spending authorization is implied.

Sanitized receipt: [publication.json](evidence/coach-photo-transcript-publication/publication.json).
Private evidence: `/Users/tinyserve/Projects/KeineMagie-coach-photo-transcript-release-receipts/`, normal lifecycle receipt `deploy-live/20261206T064507-72eeb7e87723/`.
