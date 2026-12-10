# Native podcast subscription detail — candidate receipt

Scope: isolated `ui/subscription-detail-20261210`, based on `b789d7b68d5e62947ca11ede9131aec7ec4532b6`. Local candidate only; independent review of the exact pushed SHA remains required. No main push, release, upload, deployment, backend edits, or production credentials.

## Design

The single-episode subscription destination starts with **Latest episode** (or **Episode** for an older episode), title, locale-formatted publication date, and a prominent import button. **All episodes** remains visible. Last refresh is secondary footer text. Refresh and Unsubscribe are in the native toolbar menu; unsubscribe uses a native confirmation alert with explicit Cancel. Completed imports open the existing reader; pending imports show Queued and disable repeat admission. Active and failed jobs keep their existing status/retry policy.

The native inset list has a 12-point top content margin, semantic text styles, wrapping titles, and native controls. The view uses the existing publication-date parser and owner-scoped model. The selected episode route is captured at the tap so import completion cannot swap the open detail into a reader. A destination-local observer follows subscription changes and dismisses a removed subscription. Global tabs and root player code are unchanged.

Five new copy keys are translated in de/en/ru/es/fr in the existing catalog and localization seed. Existing later catalog additions were preserved; the legacy generator was not run wholesale.

## RED → GREEN evidence

All presentation changes followed actual logged failures. Simulator-only fixture/appearance plumbing was added first to capture the old production layout using exactly **Radio RTW**, **Das große Werkzeugwichteln**, and **Tue, 08 Dec 2026 00:01:00 +0100**.

| Slice | Actual RED | Result |
| --- | --- | --- |
| Hierarchy/date/localization | Two new source tests failed; runtime hierarchy failed on missing Latest episode | Source checks GREEN; final runtime results below |
| Explicit unsubscribe cancellation | Early runtime could not find Cancel in the native confirmation popover | Native alert supplies Cancel; hierarchy/cancel test passed |
| Confirmed removal | Runtime retained Radio RTW destination after removal | Destination observation/dismissal fix; final results below |
| Stateful import | Runtime replaced the open detail with reader on completion | Stable value route; final results below |
| Feed-only preparation summary | New runtime regression could not find reader title with an empty library result | Resolve the captured job ID against the matching current feed/episode summary as fallback |

Early candidate full composition was exported and visually inspected before long acceptance. The initial appearance launch default did not set UIKit dark traits; those exploratory images are excluded. Verified baseline images use the existing simulator-only preferred-color-scheme override.

## Evidence and validation

Only the supplied iPhone 17 (`93E1113F-6736-4CCB-827D-0E2F1C3876EA`) and iPhone SE 3 (`56A70197-59DE-4410-9E76-25272244E9C8`) were used, sequentially with parallel testing disabled. No reset, creation, or clone. Process/disk checks preceded heavy gates: 76 GiB initially; 72 GiB before final runtime runs.

PNG originals are exported XCTest runtime screenshots. [Screenshot manifest](evidence/subscription-detail/screenshots.json) preserves attachment provenance and SHA-256 hashes. The before/after matrix includes dark normal type, light normal type, and dark Accessibility XXXL on each device. Additional captures cover states and all five locales at Accessibility XXXL. At this size the list scrolls; the strengthened locale gate verifies the entire All episodes row above the tab bar and navigates to an older episode after scrolling the lazy destination list. Its first SE attempt assumed the older row was materialized immediately; that test-only assumption was corrected and the locale gate rerun separately on both devices. No reconstructed or composited images.

- [Before: normal dark](evidence/subscription-detail/png/before-normal-dark-normal.png)
- [Before: small dark](evidence/subscription-detail/png/before-small-dark-normal.png)
- [Early full composition](evidence/subscription-detail/png/early-full-composition.png)

Normal-size checks: 11 podcast interaction/composition/regression cases passed. The added player test initially stopped during setup on the legacy `dictation-prepare` identifier; the test was corrected to the current combined `dictation-manual-transport` Prepare/Play control. No player implementation changed. The corrected normal-size player gate passed (1/1): real generated PCM continued on the Radio RTW subscription, All episodes stayed above the root accessory, and Stop/Open worked. The original bundle and subsequent focused player result are retained separately; the SE passed the other eight cases, including active root playback, and its corrected locale gate is recorded separately below.

- [After: normal dark](evidence/subscription-detail/png/after-normal-dark-normal.png)
- [After: normal light](evidence/subscription-detail/png/after-normal-light-normal.png)
- [After: normal Accessibility XXXL](evidence/subscription-detail/png/after-normal-dark-axxxl.png)
- [Pending import](evidence/subscription-detail/png/after-normal-pending-import.png)
- [Imported](evidence/subscription-detail/png/after-normal-imported.png)
- [Subscription with active root player](evidence/subscription-detail/png/after-normal-subscription-with-root-player.png)

Core: Xcode Swift executed 164 XCTest cases (154 passed, 10 explicitly skipped for separate Go fixtures) and 95 Swift Testing tests, all passing. The CLT-specific `native/test-core.sh` attempt failed with `no such module XCTest`; the installed Xcode toolchain supplied the successful complete run. The separate fixtures skipped by Core are not claimed as exercised by that command.

Native source discovery: 110 Python tests, 109 passed and one explicit built-app-plist environment skip. The skipped gate was then run against the actual candidate simulator app: all three app-metadata tests passed. Its nested synthetic Swift harnesses passed 10 and 155 tests. Focused actual AppModel/PodcastStore: 13 passed. Existing synthetic Go fence gate: seven top-level tests passed, including exact capability/owner consent, owner limits, atomic quota, lost-admission replay, and summary consent history/consumed shape. No backend source changes.

Final UI verdict: **22 distinct device/case checks passed in their latest run: 13 normal, nine small**. This includes the corrected player and lazy-list setup checks and the summary-only RED→GREEN regression. Exact per-run results and historical failures remain in [verification.json](evidence/subscription-detail/results/verification.json); no earlier failure is presented as a passing suite. The final normal four-case route gate passed, and both devices' dark/light/Accessibility XXXL composition PNGs were refreshed with the final application code.

- [After: small dark](evidence/subscription-detail/png/after-small-dark-normal.png)
- [After: small light](evidence/subscription-detail/png/after-small-light-normal.png)
- [After: small Accessibility XXXL](evidence/subscription-detail/png/after-small-dark-axxxl.png)
- [Small largest-type All episodes fully visible](evidence/subscription-detail/png/after-small-largest-all-episodes-en.png)
- [Small detail with active root player](evidence/subscription-detail/png/after-small-subscription-with-root-player.png)

## Reproduction

Generate with `xcodegen generate --spec native/project.yml`. Run `KeineMagieUITests/SubscriptionDetailUITests` with `-parallel-testing-enabled NO`, either supplied destination ID, and a task-owned `-derivedDataPath`. `testRootPlayerRemainsOnSubscriptionDetail` additionally requires the existing `TestDictationLocalFixture`, generated eight-second PCM from `native/UITests/Fixtures/generate_dictation_player_wav.py`, and `TEST_RUNNER_KM_SUBSCRIPTION_PLAYER_FIXTURE` pointing to its synthetic `fixture.json` directory. No real service is used. Without this explicit fixture only that player test skips.

Native source discovery: `python3 -m unittest discover -s native/ci -v`. Full Core: `swift test --package-path native/Core --jobs 2` with Xcode selected. Focused model: `python3 native/ci/run_podcast_refresh_model.py`. The checked-in UI suite is the executable interaction artifact.

## Boundaries and limitations

Debug iOS 27.2 Simulator acceptance; no physical-device, Release/TestFlight, real RSS, provider, or production-account verification is claimed. Dates follow the app locale and system time zone; invalid/missing publication dates are omitted. Source episodes and job states are synthetic; the player uses generated PCM through the existing local handler and real native audio coordinator. Existing Core fixture skips are explicitly retained above.

No new `.task`, `.onAppear`, artwork loader, transport, paid call, consent flag, or backend contract is added to the detail. Existing job matching, preparation coalescing, owner generation, coverage counts, worker gating, retry uncertainty, and independently recorded owner-consent fences remain authoritative. The source contracts and focused runtime/model/fence gates cover these boundaries; synthetic acceptance cannot prove real upstream service behavior.

Both repository workflows were inspected before branch publication: `ios-testflight.yml` only pushes on main and gates signing/upload on explicit main workflow_dispatch; `server-docker.yml` only pushes on main. A normal push of this candidate branch triggers neither workflow. No workflow_dispatch or PR publication is part of this task.

Cleanup: all task-owned DerivedData, Swift/Clang/Go caches and temporary packages, generated Xcode project, and duplicate raw test exports were removed after PNG/result export. The 57 original runtime PNGs and compact evidence remain committed. Both authorized simulators were verified Shutdown; no build/simctl/local fixture process remained. Simulator data and the protected original working tree were not reset or edited. [Cleanup receipt](evidence/subscription-detail/results/cleanup.json).
