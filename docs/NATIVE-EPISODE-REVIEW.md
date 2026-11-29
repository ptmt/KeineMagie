# Native Episode candidate — isolated UI correction

## Status

**Local candidate built; NOT visually accepted, NOT published.** Native runtime before/after captures and UI execution are pending an explicit serial simulator handoff from the parent after AnyProgress worker `sa-0-dee0af6c`. KM004 worker remains independent. No simulator was booted, created, cloned, reset or shut down by this task.

Worktree: `/Users/tinyserve/Projects/KeineMagie-native-episode-review`, branch `candidate/native-episode-review`.
Verified base: `origin/main` at `8563838e300b0593cfc37e007c8814504b58d1a4`; application source milestone `cb114fce341425b741f54c9478dd70c3e1a14806`. The original dirty checkout's local main is older (`df309d4`), so the isolated branch was fast-forwarded to the verified remote-tracking main before implementation. No other worker's uncommitted files were copied or cherry-picked. No AGENTS.md was found in this checkout or its searched ancestors.

## Actual implementation and dataflow

The complained screen is **SwiftUI**, not a WebView diagnosis from pixels:

- `MainTabsView.navigationTab` owns the Podcasts `NavigationStack`. The existing native Back/interactive-pop path is retained.
- `PodcastLibraryView.jobDetail` resolves the latest job by ID from `PodcastStore.jobs`, falling back to the destination's original job. Root polling refreshes active jobs. The visible title uses saved episode metadata/subscription metadata before filename fallback.
- `EpisodeReaderView` owns transcript controls and learning presentation. `loadEpisodeLearning` performs saved-analysis and vocabulary GETs; `loadPassageGroups` reads groups. Both retain AppModel's session-generation/request fences. No analysis-generation call was added.
- Cancel still calls the existing `PodcastAPI.action(id:action:)`, followed by refresh, with the original post-response generation fence. The detail button additionally captures the generation **before** starting its Task, preventing an old destination tap from adopting a new owner at task admission.
- The strip's person icon actually opens the **learning/CEFR profile**, not account settings. Its duplicate strip placement is removed; the existing Recommendations profile action remains. Root Settings/Coach profile are unchanged.
- Root `DictationPlaybackCoordinator`, accessory, navigation path and media interruption rules are untouched. No autoplay or preparation is attached to section selection.

## Candidate composition

- Episode title has one prominent content heading below the existing inline native navigation title.
- Active preparation has a compact native progress/status group alongside a bordered Cancel; `ViewThatFits` allows a vertical fallback. Failure/cancelled state retains the existing explicit Retry workflow.
- Four localized section titles live in one native `Menu`/`Picker`, rather than a clipped horizontal strip. No new localization keys or raw helper copy were added.
- Empty Transcript uses `ContentUnavailableView` and does not instantiate search, match arrows, timestamp jump, timeline or the inapplicable transcript-navigation paragraph.
- Available Transcript preserves its existing search, timeline/jump, text selection, translations, citations, stars, study action and bounded row window.
- Visited section Lists remain mounted; inactive sections are non-hit-testing and hidden from accessibility. A library-owned, generation-scoped state cache retains section, search text, match, selected segment, time draft, timeline and citation return section across Back/reentry. Indices are bounded against current segment data.

## Real local verification

Receipts: `/Users/tinyserve/Projects/KeineMagie-native-episode-receipts/`.

- Baseline **Release build-for-testing succeeded** before presentation changes, with a synthetic `Montag ist frei` downloading + empty-transcript fixture. This is a built baseline, **not a captured runtime baseline**.
- Candidate final Release build-for-testing succeeded (including UI test compilation).
- Four source-level regression checks were observed RED then GREEN: empty controls, native chooser/mounted panels, adaptive status, admission-generation capture. These are structural guards, **not native UI acceptance**.
- Compiled/executed `episode_reader_state_harness.swift` passed state identity, per-episode separation, generation purge and empty/shrunken/out-of-range transcript windows. Initial missing-type/member compile failures are retained separately; they are not claimed as behavioral UI RED evidence.
- Full Swift Core: XCTest executed **132**, **6 skipped**, **0 failures**; Swift Testing **89 passed**.
- `git diff --check` passed.
- Original dirty-file preservation: fresh manifest **309 files**, all hashes identical at verification. No original files were edited. This is a dirty/untracked-file snapshot, not the older release's differently scoped 655-file manifest.
- Official Apple Menu, ContentUnavailableView and ProgressView documentation was consulted; native APIs also compiled against the installed SDK. Apple documents ContentUnavailableView from iOS 17, compatible with the project's minimum target. Initial configured web extraction failed; official documentation JSON retrieval succeeded.

## Pending gates — do not release

1. Parent must explicitly hand off one existing simulator slot. AP and KM004 ownership must be rechecked; no clones or shutdown of another owner's device.
2. Execute the preserved **baseline** first, export and inspect `episode-preparing` attachment. Its empty-tools/native-picker assertions are expected to fail. Then run the same candidate test and inspect the whole-screen composition before the longer suite.
3. Capture normal/small light/dark and maximum Dynamic Type. Inspect the real menu labels, status/cancel targets, empty-state hierarchy, tab safe area and populated transcript. Geometry alone is not approval.
4. Run `NativeEpisodeReviewUITests` (preparing, maximum text, ready/search/sections/tab switch/Back/reentry, Cancel, failed state, failed Cancel, late owner replacement), plus existing Podcast timeline/citation/profile/offline tests and PassageGroups tests. The migrated tests now open the native picker; their underlying outcomes were not removed.
5. Verify actual native swipe-back, all hidden-panel AX descendants, native scroll retention, exact citation return, and global player continuity with the existing real synthetic-media suite. **Arbitrary free-scroll offset after route destruction is not yet implemented/proven by the selected-segment cache.** This needs runtime investigation rather than a claim that mounted section Lists solve Back/reentry automatically.
6. Final independent scoped review, parent inspection of before/after screenshots and integration coordination with KM004 are still required. Only the two-line simulator transport hook overlaps a likely shared fixture file; do not import another worker's uncommitted work.

## Preserved executable artifacts and resume commands

Baseline xctestrun:
`/Users/tinyserve/.hermes/cache/scratch/episode-baseline-build/Build/Products/KeineMagie_iphonesimulator27.2-arm64-x86_64.xctestrun`

Candidate xctestrun:
`/Users/tinyserve/.hermes/cache/scratch/episode-candidate-build/Build/Products/KeineMagie_iphonesimulator27.2-arm64-x86_64.xctestrun`

After explicit slot handoff, substitute the approved existing UDID; never use an ambiguous `booted` destination:

```sh
xcodebuild test-without-building -xctestrun BASELINE_XCTESTRUN \
  -destination 'platform=iOS Simulator,id=APPROVED_UDID' \
  -parallel-testing-enabled NO -maximum-concurrent-test-simulator-destinations 1 \
  -only-testing:KeineMagieUITests/NativeEpisodeReviewUITests/testPreparingHasNativeChooserAndNoEmptyTools \
  -resultBundlePath /Users/tinyserve/Projects/KeineMagie-native-episode-receipts/baseline.xcresult
# Repeat against CANDIDATE_XCTESTRUN with a fresh result path, inspect captures,
# then run the complete class and existing regression gates serially.
xcrun xcresulttool export attachments --path RESULT.xcresult --output-path ATTACHMENTS
```

The baseline binary contains the initial four UI tests; the candidate contains the expanded suite. Use the common preparing test for differential captures. Scratch artifacts can expire after inactivity: preserve or rebuild deliberately, never overwrite the baseline with candidate source. No credentials, production jobs, provider requests, release push or Apple upload were used.
