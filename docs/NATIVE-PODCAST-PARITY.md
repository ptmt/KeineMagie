# Native podcast parity — uploaded to Apple

Authorized by explicit “продолжай и публикуй все что можно”. Native-only publication; no backend deployment or paid application calls. Private receipts: `../KeineMagie-native-podcast-parity-receipts`.

## Integrated scope and preservation

- Covers `6c7e07b`, resilience `603404a`, summary/localization/scrolling-header integration `b8552f6`, selection fix `f92d9b5`. Current integration `3d3405854047f2241bece5e19e7f642f85efb915` retains summary hotfix `31480aa`, live web hotfix `1eb2ca6`, and remote documentation through `30b3147`. No server/web delta against remote; no backend changes needed.
- Original main **309** and summary **11** dirty files retain exact HEAD/status/hashes; covers/resilience originals unchanged. No other candidate worktree or AnyProgress release changed.
- Catalog **533 → 544** keys, all old keys preserved. Existing `episode.summary` Russian label and `episode.not.generated` copy updated; new keys include de/en/ru/es/fr. No destructive catalog regeneration.
- Complete translated uncertain imports permit only explicit summary creation when eligible; translation retry/delete remain blocked. Server retains checkpoint/identity authority. Same-generation late summary HTTP 401 takes precedence over readiness/content guards; **142/142 lifecycle tests** and independent follow-up passed, and these files remain unchanged by the selection fix.

## Observed Menu defect and bounded native replacement

- Retained v3 failure: SE light 14/14, dark 13/14. Failure PNG/video (`SE-dark-v3-images`, `menu-failure-frames.png`) shows Menu still open after an in-bounds summary tap, not a committed selection resetting. Explicit Binding/center-tap attempts were insufficient.
- Cold preparing/Russian/maximum-text regression fails at iteration 2 even with a five-second selection wait. Instrumented reproduction fails at iteration 0 with **no Picker binding write**, while host updates overlap the action. Delaying only subsequent synthetic library GETs passes **20 cold launches** with the same geometry/action/assertion; direct Menu Button actions still fail. This isolates the polling/hosted-Menu interaction boundary, without claiming undocumented SwiftUI internals. Extra AX snapshots altered timing; a separate offscreen Transcript probe was identified as a harness error and excluded from evidence for the original defect.
- Only section presentation changed: a native pushed, scrollable selection List is owned outside the repeatedly updated panel. Existing reader state, mounted panels, polling, cancellation, labels and Dynamic Type remain. Selection exposes checkmarks/selected AX traits; native Back abandons selection. No extra permanent controls, overlay interception, fake tabs or reduced labels. Temporary probes removed.
- Apple navigation guidance supports registering destinations outside lazy lists. Independent read-only code review found **no P1/P2 issues** in selection, ownership, accessibility or polling (`selection-independent-review.txt`). Native rendered light/dark screenshots were inspected, including maximum text; this is not physical-device or spoken VoiceOver acceptance.

## Final exact-native-source verification

- **Four coherent Release cells: SE light 15/15, SE dark 15/15, iPhone 17 light 15/15, iPhone 17 dark 15/15 — 60/60.** Includes **80 cold one-tap selections** across refresh phases, plus ready/running/attention/empty/stopped summaries, covers/footer/source identity, recovery/uncertainty, five locales, maximum text, reader drafts/back/swipe and owner reset. Original geometry/selection assertions retained, no retry-until-green acceptance.
- **Policy-2 global player: 4/4** across the same device/theme matrix. Actual loopback Go handlers and cached synthetic PCM; cross-tab clock, single accessory, Stop, draft and spent-start retention verified. No paid provider used.
- `matrix-v4-verified.json`: all **175 native Swift source/test files** unchanged across the matrix and final integration (later merges were web/documentation only). `matrix-v4.json`, `policy2-final.json`, xcresults and exported PNGs retain exact evidence. Fresh native discovery: **90 tests, one expected opt-in skip, no failures**; Core, Go→Swift wire, processed plist and shell checks passed. The obsolete Menu-only source assertion now requires root-owned selection and selected AX traits instead of prescribing the failed widget.
- Reused only SE `56A70197-59DE-4410-9E76-25272244E9C8` and iPhone 17 `93E1113F-6736-4CCB-827D-0E2F1C3876EA`, serial/no clones. Both restored and shut down; synthetic fixture exited successfully and port 8799 released. Local simulator slot is released.

## Publication

**iOS 1.0 (2885.3.47) uploaded to Apple on November 30, 2026 at 19:18:07 UTC.** Exact source `e9482f33d307c65fc8e21761ddad7cb018fcba42`; normal non-force push verified by remote readback. Push validation `46489272331` succeeded. Exactly one explicit `publish=UPLOAD` dispatch: **46489304067**; validate job **142101541768**, upload job **142108687683**, both successful. Actual job markers: `ARCHIVE SUCCEEDED` 19:14:59 UTC, `EXPORT SUCCEEDED` 19:15:04 UTC, **`UPLOAD SUCCEEDED with no errors, 1 warning`** 19:18:07 UTC. Build number extracted from actual archive `CURRENT_PROJECT_VERSION`, not inferred from time. No duplicate dispatch.

Machine-readable proof: `native-podcast-parity-release-evidence.json`; private sanitized markers: `apple-upload-markers.json`, full job/step metadata: `upload-run-metadata.json`. Apple warning **90725** requires iOS 27 SDK/Xcode 27 by April 2027; it did not block this upload. Processing, tester availability, physical-device/live-provider acceptance remain unverified. Local simulator slot released; next independent parent task is KM-005. Backend and AnyProgress unchanged.
