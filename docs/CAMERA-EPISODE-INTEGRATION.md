# KM004 + NativeEpisode integration — 2026-11-29

**Local integration verified; publication blocked before mutation.**

Combined in isolated `release/camera-episode` from `8563838e300b0593cfc37e007c8814504b58d1a4`:
- KM004 `db7d6c5dc762f35f19b88be509bdeac8e46bf95c`.
- NativeEpisode `85bced9` + approved `d52bfbbdd246f4315ad9072d32417fbb2800a311`.
- `SimulatorSessionFixture.swift` retains camera turns/request deduplication **and** Episode review hooks. Candidate test names/localization keys were preserved; 309 original dirty/untracked files match the pre-integration private snapshot.

## Verified locally

| Gate | Actual result |
|---|---|
| Native CI, including built-app metadata | 89 passed |
| Swift Core | XCTest: 140 executed, 6 skipped, 0 failures; Swift Testing: 89 passed |
| Go | `go test -race ./...` and `go vet ./...` passed |
| Web unit | 245 passed, 1 skipped, 0 failed |
| Actual browser image flows | Chromium/WebKit × light/dark: 4/4 passed, real Go handlers, synthetic provider |
| Final native runtime | iPhone 17 / SE, serial light/dark: 24/24 outcomes, no skips/failures |
| Actual native evidence | 38 unaltered screenshots with source/test/SHA-256 manifest |

Camera runtime checks cover unavailable-camera fallback/cancel, oriented synthetic image preview, literal question association, send, removal retaining text, tab-return/cold-relaunch draft retention, and maximum Dynamic Type. Native Episode smoke covers mounted sections/search/selection, free-scroll across native swipe-back, and completed-empty tools. Real synthetic-audio playback verifies root-owned transport and stop/draft policy across tabs on both sizes. Light native runs retain a `DictationPlayer` main-thread responsiveness warning in their raw receipts; this was not a test failure. Owner/expiry/error/deduplication protections also retain the candidate model/server/web checks; do not describe those as additional native UI scenarios.

Fixed and reproduced before repair:
- SE maximum-text action-word truncation and transcript bleed behind photo actions: adaptive layout and full-width semantic background; failing XCTest receipts retained.
- ResizeObserver feedback: defer/coalesce layout writes and recheck current reading intent. A separate failing interleaving test found receipt-only renders could discard queued image growth; pending growth now survives those renders and clears on owner change.
- Synthetic owner's initial tab replacement: the UI harness retries entry up to three times and still requires the actual composer. The failed run remains in receipts; final rebuilt runner passed the full matrix.

The runtime uses synthetic images/provider responses and disposable local audio. **Physical camera, live vision capability and paid provider inference were not tested. No vision/transcription calls were purchased.** Unsupported provider responses retain the explicit fail-closed path; synthetic acceptance is not evidence of live vision support. Coach speech and Dictation remain separate, unchanged $10 monthly UTC limits. No configuration, credentials, ledgers, RSS scheduler or worker policy was changed.

## Publication safety blocker

Independent deployment review found no verified global admission fence plus positive completion acknowledgment in the currently deployed binary (`cb114fce341425b741f54c9478dd70c3e1a14806`). Enumerating existing durable sidecar locks once can miss locks/work created later by already-admitted handlers. Socket counts and fixed delays do not prove quiescence.

The prepared deployment script is disabled before mutation. **No push/merge, registry publication, container replacement or iOS publish dispatch occurred.** There is no new Apple upload marker, build number or tester-availability claim. The combined release needs a verified admission/drain precondition before publication; this gate was not bypassed. KM005 remains pending.

## Local receipts and preview

Root: `/Users/tinyserve/Projects/KeineMagie-camera-episode-receipts/`

- `native-finalv3-results.json`, `finalv3-*-summary.json`, raw `.xcresult` bundles.
- `final-source-binary.json`: exact tested source and simulator executable hashes.
- `preview/index.html`, `preview/images.json`: actual native screenshots, not mockups.
- `browser-final/results.json`, `node-finalv2.log`, `native-ci-finalv3.log`, `swift-core.log`, `go-race.log`, `go-vet.log`.
- `largest-red-summary.json`, `bleed-red-summary.json`, `resize-interleave-red.log` and corresponding green receipts.
- `independent-final-source.txt`, `independent-interleave-verdict.txt`, `independent-closeout.txt`, `deploy-drain-review.txt`, `publication-blocker.json`.

The two released simulators were reused serially without clones; appearance was restored and both were shut down. Only the disposable test fixture was stopped.
