# Explicit-import episode summary — local checkpoint

Base: `c3408dc7016c81973491a0589ffffef08c275d4f` (documentation over runtime `da90249fc98b048dfa12745ea43ae38643bdd95f`). Isolated worktree `/Users/tinyserve/Projects/KeineMagie-import-summary`, branch `candidate/import-summary`. Original dirty worktree untouched. No publication or paid acceptance.

## Implemented behavior

- New explicit `/v1/podcasts` imports persist `summary: pending` in the same durable admission as the episode. Existing/idempotently replayed jobs are returned unchanged. RSS subscription/discovery/refresh does not acquire this intent.
- After complete ASR, the existing claimed import worker generates the summary before translation. It runs synchronously inside the same drain admission and cancellation watcher; no detached summary worker. The original transcript/translation remains usable if summary encounters quota/connection/uncertain-result attention.
- Summary checkpoints and attempted-send marker are stored in `summary_work` (private wire-hidden field); summary state/result is owner-scoped. Source-language, target-language and original timestamped transcript determine the hash. A source mismatch refuses generation rather than overwriting.
- Attempt marker is durable before quota consumption/send. An attempted-but-uncheckpointed request is never blindly replayed after restart/retry. Completed steps resume without repetition. Unknown or invalid paid results require review; no automatic reset/refund.
- Existing personal ChatGPT transport/model selection/account limits remain. No cap increases or billed-key substitution. Summary has no CEFR/vocabulary dependence and returns no recommendations.
- Separate bounded summary map/reduce: original 12,000-character input bound retained, up to 512 original segments per map (rather than full-analysis 64). Every original segment is covered; reduction fan-in remains three; citations must be exact original quotes and reduction quotes must already occur in children. Original full-analysis contract remains unchanged. The 1,848-short-segment synthetic fixture proves the existing full plan has 44 stages and the summary plan is smaller; this is not a measured count for the user's private episode.
- Prompt requests a meaningful concise target-language summary and interesting original-language phrases in parentheses, verbatim from actual evidence, sparingly; no invented quotations or word-by-word glossing. Optional full-analysis prompt gains the same phrase instruction.
- Explicit `/v1/learning/episodes/:id/summary` POST queues existing completed episodes in the same durable worker without redoing ASR/translation. GET does nothing. Idempotent pending/completed replay is retained; uncertain attempted work refuses continuation. Existing-work queue checks retain owner/global active limits, not new-import storage/day limits. Provider quota still applies.
- Web hides Copy link but leaves permalink/router functions intact; exact Russian tab is **Краткое Содержание**. Summary hides remaining requests, saved-stage counters and verbose implementation consent. Shows actual pending/attention state and explicit Create/Continue where safe. Existing saved analysis is preferred, not overwritten. Broader analysis action remains explicit under Recommendations, with cancellation/progress.
- Native Core decodes imported summary and exposes explicit creation request; native reader renders summary fallback and creation action. Existing native Menu/Picker remains unchanged.

## Verified so far

- Observed RED then GREEN for durable import intent and actual worker generation; manual summary route; existing-summary continuation after exhausted daily import budget.
- Final full `go test -race -count=1 ./...` passed (186.532s), followed by `go vet ./...`; targeted summary/HTTP selection: 10 top-level tests passed.
- Real loopback HTTP: subscription GET → explicit import POST → synthetic completed transcript checkpoint → production worker + synthetic SSE provider → saved summary GET → idempotent import/read replay, one generation request.
- Restart uncertainty, cancellation before publication, source/claim fences, complete segment coverage and exact child-citation provenance tests.
- Web Node: 245 passed, one existing opt-in skip, zero failures.
- Real Chromium + Playwright WebKit, desktop/mobile × light/dark: 8 matrix outcomes, 16 screenshots, no page errors, one explicit summary POST and none on mount/citation navigation. Actual episode modules/styles with synthetic API, not production auth/provider acceptance.
- Existing optional full-analysis browser flow: 7 checks passed after updating navigation to Recommendations (completion, cancel, explicit resume, navigation cancellation).
- Swift Core final: 140 XCTest cases (6 expected skips), zero failures; 91 Swift Testing tests passed, including two new summary tests. Native Release `build-for-testing` for generic iOS Simulator passed with signing disabled.
- Independent Codex source review found incorrect new-import limits on existing-summary continuation; RED→GREEN fix applied. Focused follow-up: no remaining concrete blocking issues. Static review, not live acceptance.

## Continuation after explicit localization authorization

The user explicitly approved the pending localization write. The ordinary guarded `execute_code` → `patch` retry succeeded. Added `episode.summary.create`, `.running`, `.attention` in all five locales, updated the source Russian label to **Краткое Содержание**, and replaced the obsolete web-only instruction with “Not created yet.” Generated these entries through `native/ci/generate_localizations.py` in isolated scratch output, then patched only the owned catalog keys. **Do not run that generator directly over the live tree:** its source contains only 270 keys while the pre-change catalog has 533, including 266 catalog-only entries; direct regeneration also overwrites InfoPlist permission strings. Unrelated catalog entries were preserved. A whole-file write was refused by the partial-read protection; its suggested targeted patch path succeeded, with no approval bypass.

- Localization tests: 8 passed. Full native CI discovery completed exit 0; `native-ci-after-localization.log` retains the actual receipt.
- Added simulator-only summary ready/running/uncertain-attention/empty fixtures and `ImportSummaryUITests.swift`. Actual Release UI runs executed sequentially on existing iPhone 17 `93E1113F-6736-4CCB-827D-0E2F1C3876EA` and SE `56A70197-59DE-4410-9E76-25272244E9C8`, without clones. Each final initial suite passed one test containing eight normal/maximum-text state iterations plus Back/reentry. Actual xcresult summaries confirm one pass, zero failures for each device. These are synthetic UI checks, not provider acceptance.
- Initial failing fixture used an unsupported `uncertain` wire field; corrected it to actual `error_code: summary_outcome_unknown`. Failed receipts retained.
- **Runtime visual blocker:** inspected SE maximum-text screenshot shows the long Russian Menu label clipped outside its button. Added a geometry regression; actual SE run now fails eight bound assertions (for example label y=213.5…401 against button y=227…387.5). Existing state-only green receipts do not satisfy this stronger gate.
- Tried plain button styling plus vertical fixed-size Menu: geometry passed but the enlarged fixed header displaced running/attention/empty content; six assertions failed. Reverted only that unsuccessful layout experiment. The geometry regression remains intentionally RED. Do not claim native accessibility acceptance or commit/publication readiness.
- Both shared simulators are shut down. No production writes, paid calls, integration worktree, commit, push, deployment, or Apple upload occurred in this continuation.

Receipts under `/Users/tinyserve/Projects/KeineMagie-import-summary-receipts/`: `native-summary-red.xcresult`, `native-summary-17.xcresult` (fixture failure), `native-summary-17-final.xcresult`, `native-summary-SE-final.xcresult`, `native-summary-SE-geometry.xcresult` (actual layout RED), `native-summary-SE-geometry-green.xcresult` (failed attempted fix; filename is not a success claim), and matching logs. Eight exported SE images in `native-summary-SE-images/`; inspected maximum-text ready image `BDA97B8E-16C7-42D8-83F2-92790344E870.png`.

Fresh remote main readback was still `c3408dc7016c81973491a0589ffffef08c275d4f`. Remaining: repair actual constrained native geometry without hiding content/shrinking readability; rerun native final gates; scoped summary commit; isolated three-feature integration, independent paid-state/lifecycle review, fresh combined suites, reviewed positive-ACK deployment and one Apple publication. Preserve the uncommitted implementation and test-generated `server/coach/`; do not stage test data.

## Urgent web-first handoff (2026-11-30)

User explicitly prioritized web/backend publication and Translator repair over further native gates. No additional native suites are being started. Translator worker owns `/Users/tinyserve/Projects/KeineMagie-web-translate-repair`; do not edit that tree.

- Reproduced original geometry RED again: `native-summary-SE-resumed-red.xcresult`, actual exit 65, same 213.5 versus 227.0 bound failure.
- Root cause: fixed outer title/progress plus section Menu compete with the mounted reader for constrained accessibility height. Candidate moves title/progress and Menu into each existing native List at accessibility sizes; ordinary layout retains headers. No text size cap, clipping, or replacement of mounted reading state.
- Strengthened real viewport regression (bounded scrolling, full control frames, horizontal bounds, minimum 44pt targets; oversized prose beginning/end reachable) passed SE Release: `native-summary-SE-scroll-v1.xcresult`, one test, eight state/size iterations, zero failures, exit 0. New candidate is **not iOS release-ready**: independent review, screenshot inspection and normal-device/combined gates remain. Simulator is shut down.
- Native changes remain local. No push, CI dispatch, deployment or Apple upload in this continuation. Fresh remote main remains `c3408dc7016c81973491a0589ffffef08c275d4f`.
- Web/backend split must use explicit scoped artifacts, preserving summary intent/uncertain-work fences and all covers/resilience fields. Do not wait for native visual approval to release compatible reviewed web/backend.
- Deployment must follow the positive generation-matched ACK path, never bootstrap: first-stop consent already consumed. Incorporate lossless serialization comparison and edge-route probe handling from `docs/CAMERA-EPISODE-PUBLICATION.md`; budgets/holds and old-writer exclusion remain mandatory.

## Integration contracts

- Overlap with covers: `web/episode-view.mjs`, native `Podcasts.swift` (additive summary field). Preserve their art/title work and current native Menu.
- Overlap with resilience: `server/podcast_store.go` and `podcast_resume.go`. Preserve their translation pending/mapping/retry fences; summary's `SummaryWork` must survive every stored-job reconstruction and claim/recovery path. Do not drop either branch's durable fields.
- Existing lifecycle `runBatch` admission spans all summary work and checkpoints. Do not launch additional goroutines or acknowledge drain while it is active.
- Additive durable fields require policy-aware forward recovery: older typed writers may discard `summary_work`. Do not roll back to an older writer after accepting new intents.
- No retroactive subscription backlog, no generation on view/tab/refresh, no mass backfill, no changes to KM-005 or AP.

Durable evidence: `/Users/tinyserve/Projects/KeineMagie-import-summary-receipts/` contains 16 browser screenshots (representative desktop/mobile images visually inspected), final Core/Node/Go logs, targeted Go JSON test receipts, Release build log and both independent source reviews. No currently running task-owned background jobs remain. `server/coach/` is test-generated untracked state, not implementation; do not stage it.
