# Native Episode — runtime-verified local candidate

## Status and preview

**Runtime acceptance completed; NOT user/parent visually approved, NOT published.** The parent assigned the existing iPhone 17 + SE serial slot after AP relinquished it. Both borrowed simulators were shut down after attachment export; the pool is released for KM004. No devices were created, cloned or reset, and no other worker's run was killed.

- Worktree: `/Users/tinyserve/Projects/KeineMagie-native-episode-review`, branch `candidate/native-episode-review`; resumed `85bced9ec597c9aa3abf8bb532de5391ccf767fa` on base `8563838e300b0593cfc37e007c8814504b58d1a4`.
- **Actual before/after preview:** `/Users/tinyserve/Projects/KeineMagie-native-episode-receipts/preview/index.html`.
- **32 paired conditions / 64 unmodified PNGs:** iPhone 17 and SE 3 × light/dark × default/accessibility XXXL × downloading/completed-empty/populated/error. The gallery also links focused interaction captures. All fixtures are explicitly **imaginary synthetic data**, not a private episode or a live provider result.
- `preview/selected-pairs.json` identifies the exact chosen source attachments; `preview/image-receipts.json` hashes the raw copies. Contact sheets are labeled, scaled derivatives for inspection, not replacement app screenshots.

## Implementation and retained contract

The complained screen is SwiftUI, not a WebView. The existing root Podcasts `NavigationStack` and native interactive Back gesture remain. The detail resolves current jobs by identity; owner/generation request APIs are unchanged.

- Compact native progress/status and bordered Cancel, with a vertical `ViewThatFits` fallback; existing explicit Retry remains. Cancel captures session generation before Task admission as well as retaining the existing completion fence.
- Four existing localized section names in a native Menu/Picker instead of clipped link-like tabs. The learning/CEFR profile remains in Recommendations; account settings and Coach profile are unaffected.
- Empty transcript uses `ContentUnavailableView`, without search, timestamp, timeline or match controls. Completed-empty is a separate fixture, not another downloading state.
- Populated transcript retains original segment identities/windowing, translations, text selection, search, timeline/jump, citations, stars/groups and explicit study/activity semantics. No inference or preparation is added to section navigation.
- Visited Lists remain mounted. An ordinary UIView containment boundary around the hosting child excludes inactive descendants from native AX and hit testing; opacity alone did not suffice in runtime tests.
- Library-owned, generation-scoped state retains section, search/match, selected segment, time draft, timeline and citation return state across Back/reentry. Root playback ownership and dictation drafts remain untouched.
- **Arbitrary transcript free-scroll is separate from selection:** stable segment geometry plus a real viewport offset survives section changes and native swipe Back/reentry. It does not pretend that the selected citation is the reading position. Collection index paths are not persisted.
- Every explicit selection assignment, including the same citation ID, clears old scroll restoration and advances navigation intent. Deferred restoration is fenced by intent, snapshot, lifecycle, active panel and native dragging/deceleration. Proxy scrolling is deferred outside `updateUIView` to avoid the reproduced render-pass crash.
- At accessibility sizes, transcript tools scroll with the native List rather than consuming the reading viewport. Maximum-size menu/content naturally scrolls; the test requires the entire original passage text inside the visible reading region, not merely an AX element below the screen.

## Measured acceptance

Receipts root: `/Users/tinyserve/Projects/KeineMagie-native-episode-receipts/`.

| Receipt set | Executed | Passed | Failed | Skipped |
| --- | ---: | ---: | ---: | ---: |
| Reviewed candidate iPhone 17/light | 20 | 17 | 3 | 0 |
| Reviewed candidate iPhone 17/dark | 1 | 1 | 0 | 0 |
| Reviewed candidate SE/light | 12 | 11 | 1 | 0 |
| Reviewed candidate SE/dark | 1 | 1 | 0 | 0 |
| Final focused iPhone 17 supplement | 5 | 5 | 0 | 0 |
| Final focused SE supplement | 3 | 3 | 0 | 0 |
| Selected baseline capture runs | 4 | 4 | 0 | 0 |

**All 34 distinct candidate device/theme/test outcomes are now passing**, after the 8/8 focused supplement resolved all four initial failures. This is not a claim that the initial 34-test matrix was wholly green: its 30/34 result and every failed receipt remain preserved. `acceptance-runtime-summary.json` enumerates each final outcome and its actual run. Production source was unchanged between that matrix and the supplement; only three UI-test harness files changed:

1. Maximum-text drags moved to the list gutter rather than child fields/slider. Original full-visibility/bounds assertions stayed intact; both devices then passed and produced real reading captures.
2. PassageGroups now asserts that Back/reentry retains Summary, then explicitly chooses Transcript. The old test assumed the reset this change intentionally removes. All original persistence, owner, star/index and HTTP assertions remain.
3. Podcast menu choices are scoped to the native menu collection, avoiding ambiguity between its Transcript item and the current Transcript picker label.

Coverage includes preparing/empty/error, Cancel and failed Cancel, late owner replacement, search/citation/section/tab/Back retention, real swipe-back free-scroll (within 3 points), repeated same-ID citation overriding free-scroll, profile save and offline cache. Production-loopback passage tests cover original indices through 2112, group bridge/split, search, native swipe/context actions in five locales, failed writes/revocation and explicit study/activity. The section-change HTTP assertion verifies no new episode-learning requests. The real synthetic-media global-player test verifies playback/time continuity across tabs, Stop, playback ownership and retained draft.

Additional verification:
- Final Release `build-for-testing` succeeded, including all changed UI tests.
- Five source composition checks passed; compiled state harness passed identity, per-episode separation, generation purge, range handling and repeated navigation.
- Earlier unchanged-Core receipt retained: XCTest 132 executed / 6 skipped / 0 failures; Swift Testing 89 passed. Not rerun as unrelated work during runtime closure.
- Real RED evidence retained: baseline empty-controls/chooser assertions, `scroll-red.xcresult`, `repeated-citation-red.xcresult`, repeated-navigation state and stable-anchor/intent-fence source checks. `reviewed-scroll-green2.xcresult` separately passed the three focused navigation/scroll tests after the render-pass fix.
- Independent reviews: `independent-runtime-review.txt` identified the intent/anchor/fence defects; `independent-final-review.txt` verified their source fixes and actual scroll frames. `independent-acceptance-review.txt` independently checked current hashes, matrix/failure receipts, normal 5/5 and actual images; it found no concrete product blocker or weakened assertions. Its remaining SE verification condition was subsequently closed by `acceptance-small.xcresult` (3/3), with the full reading screenshot inspected locally.
- `git diff --check` passed. Both fresh original-checkout manifests still match **309/309** dirty/untracked files; nothing was restored or edited there.

## Source and executable provenance

- `reviewed-runtime-source-hashes.json`: source used for the full reviewed matrix.
- `acceptance-source-hashes.json`: final scoped source/test/document hashes; application source remains identical to the reviewed matrix.
- `binary-artifact-hashes.json`: SHA-256 and byte counts for preserved original baseline, differential baseline, reviewed candidate and final acceptance runners/app/test executables.
- `differential-baseline-source.json`: same fixture/test infrastructure, with reader and library presentation restored from exact base `8563838e300b0593cfc37e007c8814504b58d1a4` in scratch. This makes the state captures comparable without replacing baseline UI with candidate UI.
- `original-preservation-final.json`, `acceptance-runtime-summary.json`, `closeout.json`: preservation, exact final outcomes and final commit/pool receipts.

## Preserved runners and reproducible commands

All runner filenames below are `Build/Products/KeineMagie_iphonesimulator27.2-arm64-x86_64.xctestrun` under `/Users/tinyserve/.hermes/cache/scratch/`:

- `episode-baseline-build/`: original pre-change baseline, including common preparing RED test.
- `episode-differential-build/`: baseline presentation plus current four-state screenshot harness.
- `episode-reviewed-build/`: final production source/full reviewed matrix runner.
- `episode-acceptance-build/`: same production source with final corrected test harness.

Existing approved UDIDs: iPhone 17 `93E1113F-6736-4CCB-827D-0E2F1C3876EA`; SE 3 `56A70197-59DE-4410-9E76-25272244E9C8`. Reacquire the parent slot before any future run; it is now released. Never use an ambiguous `booted` destination or overwrite archived result bundles.

```sh
# From the review worktree; build into a deliberately selected cache.
xcodebuild build-for-testing -project native/KeineMagie.xcodeproj \
  -scheme KeineMagie -configuration Release \
  -destination 'generic/platform=iOS Simulator' -derivedDataPath NEW_BUILD_CACHE
xcodebuild test-without-building -xctestrun APPROVED_RUNNER \
  -destination 'platform=iOS Simulator,id=APPROVED_UDID' \
  -parallel-testing-enabled NO -maximum-concurrent-test-simulator-destinations 1 \
  -only-testing:KeineMagieUITests/NativeEpisodeReviewUITests \
  -resultBundlePath NEW_RESULT.xcresult
xcrun xcresulttool get test-results summary --path NEW_RESULT.xcresult
xcrun xcresulttool export attachments --path NEW_RESULT.xcresult --output-path NEW_ATTACHMENTS
```

`run_reviewed_matrix.py` and `run_acceptance_supplement.py` in receipts preserve exact selections, themes, simulator handling and fixture environment. Use fresh result names for another execution. `export_preview.py` regenerates the raw-image gallery. Scratch build caches can expire; durable xcresults, screenshots and hashes are outside scratch.

## Remaining release gates and coordination

**Parent must inspect the actual preview before any shipping.** No push, deployment, Apple upload or paid provider acceptance was performed. Physical-device/VoiceOver speech and real private-episode/provider behavior are not claimed.

KM004 `db7d6c5dc762f35f19b88be509bdeac8e46bf95c` and its compiled cache were not changed or integrated. Read-only overlap inspection found shared `SimulatorSessionFixture.swift`: retain both Episode's actor/helper dispatch and KM004's camera state/coach-camera branch during integration; combined runtime checks belong to the parent. No generation API or global transport ownership change is needed. Local synthetic fixture servers were stopped after verification; the borrowed simulator pool is explicitly released for KM004.
