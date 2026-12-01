# KM-001 — Native Dictation options

Current review route (2026-12-01): the user explicitly authorized direct checking without Portal. The historical 403 below is retained as evidence, not a current release blocker. Direct vision/runtime review and the separate source review replace that route; no provider/global configuration changes or Portal retry.

## Scope and authorization

User standing instruction: «продолжай и публикуй все что можно». This task is native-only: replace the transient options Menu with a stable large native sheet, preserve every existing action and playback/draft/owner contract, verify and upload iOS once ready. No server deployment, maintenance, paid inference, allowance changes or unrelated features are authorized here.

Base: `d5e0c5b71beb65ed8cccb608d0d9bcd3e2277ae2`, freshly read from GitHub main. It includes KM005 release source `92e560141e73f9f53922bc8b413473f3d976f865` and the published podcast root selector. Original dirty checkout stays untouched; private preflight hashes cover 309 files.

## Implementation contract

- One `.sheet(item:)` is attached to the owning Dictation NavigationStack, outside the conditionally rendered attempt/player rows. Its UUID, attempt ID and owner generation do not change with phase/timing/pacing responses.
- Native scrollable Form at `.large` only; playback (inline mode, segmented speed/repeats, longer gaps), answer/assistance, audio details, and existing new/delete actions. Done and swipe-down retain immediate existing-route edits. Opening and ordinary dismissal only change presentation/focus state.
- Reveal/delete/new attempt/extra replay intentionally dismiss first, then execute the existing action through an owner/attempt/path-fenced pending command. Reveal still requires confirmation and existing assistance accounting. Cancellation does not reveal or alter the draft.
- Playback controller, global accessory host predicate, timing, manual Next/Stop, admitted starts and ended-completion evidence are unchanged.
- **Default three already exists in the actual native creation path.** `DictationCreateRequest` and `DictationAttemptRequest` request policy 2; current production handlers supply `{repeats:3,gap_seconds:3}` when unset. No native independent saved preference exists. Existing `pacing.repeats` is authoritative, and nil on a legacy plan is not a new preference: compatibility fallback/explicit legacy upgrade remain two. No migration or plan/audio rewrite is performed just to change a displayed fallback.

## Verification evidence

Private receipts: `/Users/tinyserve/Projects/KeineMagie-native-dictation-options-receipts/`.

- Actual released-source Release UI RED: 1 executed failure, missing persistent sheet/Done; baseline PNG is an anchored transient Menu. This proves the missing-sheet requirement, not a separately measured spontaneous dismissal interval.
- First normal-device GREEN: 1/1, new default3, explicit2 close/reopen, real locally generated PCM playing→writing wait while sheet stays open, speed selection, Next and Stop, no duplicate detail accessory.
- Final local native discovery with the actual Release app plist: **90/90, zero skips**, including **144/144** actual-model lifecycle tests. Core: **95/95 Swift Testing**, **143 XCTest / 6 optional skips / zero failures**. Default/legacy/manual-pacing production-handler regressions: **8/8**. Full exact-source runtime matrix is recorded separately below.
- Final independent read-only source review found no actionable production/test defects. Coverage gaps are recorded, not claimed exercised: live owner/logout/navigation races during dismissal, deferred extra replay, and legacy/checked sheet states. Existing model/owner regressions are not a substitute for these specific native gestures.
- Retained harness failures: initial unprefixed environment did not reach XCTest (fixed with `TEST_RUNNER_`); large-text tab `.tap()` chose y=792.11 above actual button minY=795 (recorded synthesized event/AX/video; corrected to observed element center without changing product navigation). Native Done hit-frame 36pt caught by strict 44pt test; label-contained frame/contentShape/plain style passed. The system launch zoom could scale synthetic touch coordinates outside the tab; tests now wait for foreground plus the bounded native animation. Drag-dismiss uses the observed native handle after sheet presentation. Native popovers may omit a Cancel row, so cancellation is tested through their outside-tap behavior; neither confirmation action is invoked. The complete large-text draft/Done/swipe/reveal-cancel/delete-cancel/back/reopen/cold-restore regression passed 1/1 before the final matrix.

## Independent UI review blocker — 2026-11-30 23:00 UTC

The authorized isolated `nous/openai/gpt-6-astra`, max-effort reviewer was actually invoked. Catalog/routing preflight passed, but inference returned **HTTP 403: Your ChatGPT connection has expired. Reconnect ChatGPT in the portal to continue.** The framework requests owner sign-in with `hermes portal`. `design-review.log` retains the exact failure and audit: one exact Astra/max wire request, no response model, no tools, `completed:false`. No alternate provider/model, credential extraction or auth bypass was attempted. This is **not** a completed independent UI review. The earlier stale private skill-preload import was repaired using the current public tuple API; offline launcher tests and real catalog check passed before this distinct auth failure.

## Matrix failure diagnosis

The first `iphone17-full-light.xcresult` actually executed **15: 14 passed, 1 failed, 0 skipped**; the other three cells did not run. Activities pinpointed the failure to the final New attempt assertion in `testOptionsRemainLargeAcrossSelectionAndPlayback`: the test expected **Prepare audio**, while the actual transport was **Play**.

A fresh, independently owned loopback fixture reproduced the exact failure (`fresh-options-red.xcresult`, **0/1**), ruling out expiry/history-capacity as its cause. Allowlisted handler readback proved that New attempt succeeded: a distinct ID retained cached ready assets 0–3, default repeats 3 and zero whole starts; its source retained explicit repeats 2 and one start. The unchanged `server/dictation_lifecycle.go` intentionally hard-links matching cached assets into new attempts. The regression expectation was wrong, not the product's cache or options action.

Only that UI-test expectation changed: await the new zero-start allowance before requiring enabled Play (the previous stopped attempt also says Play), require the sheet dismissed, and retain the new-default3/old-explicit2 coverage. No production fix, cache deletion, allowance change or increased timeout was needed. Fresh targeted GREEN: **1/1**, zero skips; focused native structural guards: **8/8**. Evidence: `matrix-diagnosis.json`, `fresh-options-{red,green}-state.json`, and both xcresults. The original failed artifacts remain intact.

The next full run passed iPhone 17 light **15/15** and dark **2/2**, but SE light was **4/5**. Its draft test's grabber drag started at y=28; the actual video shows **Notification Center**, not sheet dismissal. A title-bar-only probe also did not dismiss (retained as a failed probe despite its `*-green` filename). Pulling the actual native Form from its top content instead passed the entire SE draft/swipe/confirmation/restore/reveal/delete test **1/1** (`se-form-drag.xcresult`), without changing any product code or dismissal assertions. `options-after-drag` now retains the actual resulting PNG. Final acceptance must use the subsequent `verified-v2-*` artifacts, not either incomplete earlier matrix.

Final acceptance uses `run_matrix_final.py`: the same two existing simulators serially, no clones, fresh explicitly synthetic loopback fixture per cell, 30-minute cell bound below the fixture's unchanged 45-minute lifetime, source hashes checked across all native tracked files, fixture `done`/graceful exit and credential cleanup, then borrowed-device shutdown. Its `verified-v2-matrix-results.json` is distinct from the original failed `matrix-results.json` and intermediate `final-matrix-results.json`.

## Final runtime gate — complete; independent UI review still blocked

| Exact-source serial Release cell | Passed | Failed | Skipped |
| --- | ---: | ---: | ---: |
| `verified-v2-iphone17-full-light` | 15 | 0 | 0 |
| `verified-v2-iphone17-options-dark` | 2 | 0 | 0 |
| `verified-v2-se-options-light` | 5 | 0 | 0 |
| `verified-v2-se-options-dark` | 2 | 0 | 0 |
| **Total** | **24** | **0** | **0** |

All four xcresults were read back independently after the runner exited 0. `verified-v2-closeout.json` records final verification. The **265-file native manifest** was immutable throughout: SHA-256 `7b1ad8dce92ed619785e52280fb57ae8b8423ee1cf868a1c33de48b6a296e7ec`. `DictationView.swift` remains `9512ec58e0dbc3632e15f0a0b6578d66ae5fa53e8938de3124c6e287bcd5d303`; final UI test is `a71d7ea1476a3be94bf0e989a213a7d3521972669fe8558d03d83c4808e9e9ed`. Production was unchanged during this diagnosis; only the two incorrect test interactions/expectations were repaired. Earlier offline/source-review gates remain applicable to the unchanged production source.

**Pixels:** inspected the released-source anchored Menu and **28 final-source native options PNGs** spanning both devices/appearances, initial/media-ended states, maximum Dynamic Type, repeats, actions, and the actual post-swipe retained draft. `verified-v2-images.json` and `preview-manifest.json` retain original image hashes. Six convenient byte-identical previews live beside the receipts: `preview-before-menu.png`, `preview-iphone17-full-light.png`, `preview-iphone17-options-dark.png`, `preview-se-options-light.png`, `preview-se-options-dark.png`, and `preview-se-dark-large-actions.png`. These are real simulator captures with synthetic data, not design mockups or live-account acceptance. Full-size controls are reachable by scrolling; offscreen neighboring content is not a missing action. Review consideration retained for the independent reviewer: the draft keyboard can remain visible during scrolling of the options sheet; it is visible in the large-text repeat captures. This inspection is **not** the requested independent Astra/max design approval.

**Preservation/cleanup:** original **309/309 hashes and HEAD/status exact**; all **544 prior localization entries exact**, two section keys added. Server/web/MainTabs/Translator unchanged. Every owned final-cell fixture exited successfully via its `done` marker; fixture credentials were removed, loopback port 8799 is closed, and both borrowed simulators are shut down. No clones, production data changes, backend deploy or paid calls. The pre-existing synchronous audio-session runtime warning remains outside this scope.

## Nightly checkpoint — 2026-12-01 03:00 CET

Read-only reconciliation confirmed remote main remains `d5e0c5b71beb65ed8cccb608d0d9bcd3e2277ae2`. Fresh SHA-256 checks of the five changed tracked files match `verified-v2-closeout.json` exactly (DictationView, localization, both native CI guards and DictationManualUITests). Existing runtime results therefore remain applicable; no suites or simulators were rerun. No Codex/Claude/xcodebuild/swift-test/node-test/go-test workers were found by the scoped process check. The independent UI review remains blocked pending owner reconnection; no inference retry, alternate route or authentication change was attempted.

Canonical TODO had stale native-parity and KM005 blocked entries. Fresh GitHub checks and actual upload logs confirmed their prior successful Apple uploads; the queue was reconciled rather than reimplementing or republishing completed work. KM001 is the only remaining unfinished feature, blocked rather than actively running. This candidate, untracked evidence and ignored build outputs are retained. Nothing was deleted; no push/upload/deploy or paid calls occurred. Next permitted step remains the same authorized independent UI review after owner reconnection, followed by publication only after PASS.

## Direct review — PASS, 2026-12-01 09:23 UTC

The user's «можешь без портала сам проверять как-то?» explicitly replaces the blocked Portal route. This assistant inspected **20 actual native PNGs** (released Menu, final-source normal light/dark, and fresh keyboard/scroll/dismissal states) and performed fresh real scripted XCTest interactions. Desktop capture had no shareable window and the Simulator GUI bundle was absent; the functioning simctl/XCTest runtime supplied the interaction route. No desktop-click coverage, Portal provider, reviewer effort or upstream model attestation is claimed.

Fresh scoped Release review: **4/4, no failures/skips** — short and long draft, SE light and iPhone 17 dark, maximum Dynamic Type. Actual typing → sheet → scroll/repeat selection → Done → reopen/Form pull → reveal cancel → delete cancel → Back/reopen → cold restore → explicit reveal/delete. Entire target bounds were checked against the current keyboard top, title and viewport, not only hittability. The separately performed source review in `source-review-final.{txt,log}` remains applicable to unchanged production; its coverage limitations above remain explicit.

**Keyboard concern:** persistent overlap was not reproduced in either short- or long-draft flows. Inspected fresh sheet frames have no keyboard; Done/swipe return the intact draft with its final typed line/caret above the restored keyboard. Playback settings, assistance and destructive actions are readable and reachable by scrolling; Done remains visible. This does not erase the older keyboard-visible frame or prove its cause. No production fix was justified. **No material issues found in the inspected scope.**

Receipts: `direct-review-closeout.json`, `direct-review-{se,17}{,-short}-keyboard.xcresult`, exported images, `direct_review{,_short}.py`. The temporary review-only test was removed and the complete **265-file manifest restored exactly**, SHA-256 `7b1ad8dce92ed619785e52280fb57ae8b8423ee1cf868a1c33de48b6a296e7ec`; the prior independently re-read **24/24** matrix and offline green gates remain valid without repetition. All four fresh fixture servers exited 0, credential files were removed, port 8799 is closed, both borrowed devices shut down, no clones. Original **309/309 + HEAD/status exact**. The local simulator slot is released.

## Publication

**Uploaded to Apple: 1.0 (2890.32.62), 2026-12-01 09:59:02 UTC.** Exact release source `ad577a59061230121b7bd1004eca928f3bbbbc40`; native candidate `2b640630ccdf1789e422b7b7fa4b89b5104d9f21`, merged with fresh main/web publication closeout `744e7df4ff8066a2a8eb4a72704388c3e09ec238`. Normal non-force push was read back; native manifest remains exact, web/server/ops/workflows equal the preserved fresh main.

One explicit `UPLOAD`: **46616199163**, attempt 1, success; validate job **142540238110**, signing/upload job **142547862821**. Actual Apple log: `2026-12-01T09:59:02.0586880Z UPLOAD SUCCEEDED with no errors, 1 warning`. Archive/export and signing cleanup succeeded. Push-validation **46616164907** also succeeded. Hosted macOS capacity caused queue waits; no failed product gate, second dispatch or runner/config change was needed.

Sanitized receipt: `docs/KM001-PUBLICATION.json`; private `publication-verified.json` and `apple-upload-markers.txt`. Warning **90725** is the existing iOS 26.5 SDK notice requiring iOS 27 SDK/Xcode 27 starting April 2027, not an upload failure. **Apple processing, TestFlight tester availability, installation, physical-device behavior and spoken VoiceOver remain unverified.** No backend deploy, paid application calls, budget/hold changes or other worktree edits. Original **309/309 + HEAD/status exact** rechecked after upload. Retain this release worktree and private evidence for parent verification; no other worktree or prior artifact was removed.
