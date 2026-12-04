# TestFlight upload — 4 December 2026

Explicit user request: publish latest main to TestFlight. **Apple upload succeeded at 21:35:12 UTC: 1.0 (2920.42.76)**, source **`189a319f2c20bc0b3bb89f553f3311511340e982`**. This supersedes the December 1 upload `ad577a5` / `2890.32.62`; it does not establish processing completion or tester availability.

## Exact publication receipt

- One `ios-testflight.yml` dispatch on `main`, explicit `publish=UPLOAD`: **47427760573**, attempt **1**, final **success**. No duplicate dispatch or rerun.
- Fresh remote main and both hosted checkout provenance match the source above. Validate job **145372657229**, upload job **145378158043**, both success.
- Actual upload job log:
  - `2026-12-04T21:31:32.3100640Z Archiving build 2920.42.76 with manually validated signing`
  - `2026-12-04T21:31:33.2374150Z CURRENT_PROJECT_VERSION = 2920.42.76`
  - `2026-12-04T21:32:53.4484780Z ** ARCHIVE SUCCEEDED **`
  - `2026-12-04T21:32:57.7314470Z ** EXPORT SUCCEEDED **`
  - `2026-12-04T21:35:12.6586620Z UPLOAD SUCCEEDED with no errors, 1 warning`
- Marketing version `1.0` is the exact source's `native/project.yml` setting, also verified in the local processed Release app plist; archive logs show processing its `Config/Info.plist`. The workflow does not retain a separate archived-plist artifact.
- Existing pinned Xcode 26.6/manual app-scoped signing and protected environment were unchanged. Apple warning **90725** says the iOS 26.5 SDK will no longer suffice starting April 2027; upload was accepted now.
- Upload/trap and the always-run signing cleanup step both completed successfully. The cleanup script restores the previous search list, deletes the owned keychain and installed profiles, and removes its credential directory. No signing assets were downloaded locally or retained as artifacts.

## Source scope and verification

Native changes since the last confirmed Apple upload: status-first podcast rows and cover strip, compact retry action, synced transcript-studied state, supporting localization/fixtures/tests. Latest user/backend changes are included in source ancestry; backend was already deployed and was not redeployed.

- Distinct read-only **Codex post-push review APPROVED** the exact native delta `ad577a5..189a319`; 12 reviewer-selected offline checks passed. No source fixes were needed.
- Fresh full native CI discovery: **90 tests, 1 skip**, including actual AppModel harness **144 passed**. Swift core: XCTest **144 executed, 6 skipped**, plus Swift Testing **95 passed**. Shell syntax, tracked plist lint and generated-project checks passed.
- Fresh Release **PodcastOverviewUITests: 8/8 on iPhone 17 and 8/8 on iPhone SE (3rd generation)**. Actual xcresults parsed: zero failed/skipped. Includes all five locales at maximum Dynamic Type, cover/feed navigation, reader keyboard/Profile, studied/untouched states, explicit cancel/retry and retained refresh error.
- Fresh effective Release plist tests: **3/3 passed**. Hosted discovery, Swift core, unsigned simulator build and effective metadata checks all passed on the uploaded source.
- Existing iPhone17 `93E1113F-6736-4CCB-827D-0E2F1C3876EA` and SE `56A70197-59DE-4410-9E76-25272244E9C8` reused sequentially without clones; both shutdown afterward. Local slot released before hosted CI.
- Normal-size and Russian maximum-text iPhone screenshots directly inspected. Normal layout is readable; maximum text visibly wraps the compact status into narrow fragments and truncates long titles. The passing suite is not a claim of flawless accessibility layout, physical-device VoiceOver, or a measured 44pt compact retry hit frame. No unrelated UI redesign was added to this publication.

Prior push run **47383823306** was an infrastructure failure: no validate steps, explicit runner-acquisition/capacity annotations, upload skipped. It was not reused as a passing native receipt. This publication waited for a runner and succeeded on its first attempt.

## Availability and retained evidence

App Store Connect read-only browser check redirected to login; saved vault handles **0**, no local ASC environment or standard private-key directory. **Processing, tester availability and installation remain unknown.** No tester-group changes, external review submission or App Store production release occurred.

Sanitized receipt: `/Users/tinyserve/.hermes/cache/scratch/km-testflight-receipt-20261204/publication.json`. Local logs/review and both xcresults: `/Users/tinyserve/.hermes/cache/scratch/km-testflight-*20261204*`; watcher `km-testflight-watch-47427760573.log`. Isolated release worktree: `/Users/tinyserve/.hermes/cache/scratch/keinemagie-testflight-20261204`. Retained for parent readback; original dirty checkout and unrelated worktrees untouched. Production app mutations, paid inference and backend redeploy: **zero**.
