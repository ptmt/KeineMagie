# Native Dictation library swipe deletion — local candidate

Date: 2026-11-28. Base: fetched `origin/main` = `09d7f50fbd5b1a5b73a4708c9c96914820149a49`, following coherent release `c3334db432e18ee81c50723fe2e0d312494124bb`. This is not an upload or deployment; published iOS baseline remains the documented 1.0 (2860.1.40).

## Implementation

- Existing real SwiftUI List, rounded grouping, spend footer and navigation retained.
- Native trailing swipe, `allowsFullSwipe: false`; ordinary red-tinted trash button avoids destructive-role optimistic disappearance.
- Reuses existing five-locale `history.delete`, existing confirmation strings/dialog, PodcastAPI deletion, revision/draft flush and owner-generation checks. Swipe never selects or opens the practice route.
- Confirmation captures the immutable attempt ID, not title/current selection. Library summaries may not exist in the full-detail draft cache; use their exact ID/revision as fallback, not a title lookup.
- Per-ID pending set coalesces deletion and disables only that library row. Detail controls are disabled while that attempt is being deleted. Matching playback uses existing interruption; no prepare/generation call is added.
- Retain row/draft until acknowledgement; 503/transport failure leaves retry available. Logout clears confirmation/pending presentation; late completion cannot mutate the replacement session. Existing unauthorized/conflict handling retained. Suppress refresh while deletion is in flight to avoid stale list resurrection.

## Executed evidence

All UI traffic used explicit simulator-only synthetic transport and loopback `native/ci/dictation_swipe_fixture.py` on 127.0.0.1:18884. No production data mutation, authentication or paid provider calls.

- RED `red3.xcresult`: **1 executed / 1 expected failure**, specifically missing native swipe Delete on the baseline. Earlier setup failures (wrong fixture route and Swift isolation) are not counted as RED.
- Initial GREEN `green3.xcresult`: native gesture → confirmation → outside-tap cancel → gesture → confirm → exactly one DELETE for `swipe-2` among duplicate titles → terminate/relaunch, row remains absent.
- Latest full normal-phone acceptance `acceptance2.xcresult`: **7 passed, 0 failures**. Includes actual pending-row tap (does not navigate), other row availability, logout before held response, 503 and transport-disconnect retention, retry, five compiled localized accessible Delete labels, maximum Dynamic Type, and detail failure/draft preservation across relaunch.
- Previous full normal dark `normal-dark-final.xcresult`: **6 passed**; small dark `small-final.xcresult`: **6 passed**. Final added detail-disable/relaunch test ran on normal phone; it was not rerun on SE.
- Light captures: normal `normal-final.xcresult` **5 passed**; SE `small-light.xcresult` **5 passed**. These precede the extra accessibility/detail tests; list presentation is unchanged afterward.
- `swift test` in native/Core: XCTest **116 executed, 6 fixture-dependent skips, 0 failures**; Swift Testing **89 passed**. Go bridge skips are explicit, not production-handler acceptance.
- Both approved devices reused serially; parallel simulator cloning disabled. No new device. Original **304 dirty files** retained exact SHA-256 contents.

Raw logs and xcresults: `/Users/tinyserve/.hermes/cache/scratch/dictation-swipe/`. Portable summaries and inspected unmodified fixture screenshots: `docs/native-dictation-swipe-evidence/`.

## Visual inspection / limitations

Inspected normal and small light/dark Russian swipe captures: native red trash action, localized label, rounded list and original footer retained. At accessibility XXXL the action remains visible/hittable and rows scroll; footer is below viewport, not claimed visible. Screenshots contain only synthetic rows, no redaction or fabricated UI.

XCTest's `isEnabled` was misleading on wrapped SwiftUI rows/fields; behavioral taps established that pending row does not open and pending detail does not summon the keyboard. The failed AX assertions remain in raw logs; final assertions test actual interaction rather than weakening to mere existence.

Unverified: active real-audio deletion/cancellation race, real-account HTTP 401/account replacement, concurrent external edits/409 and persistence-write failure during delete, VoiceOver spoken rotor operation, physical devices and TestFlight. Existing main-thread audio-session runtime warning in DictationPlayer remains. Synthetic loopback CRUD is not the production Go handler. No independent reviewer model or paid design-review inference was invoked; parent review remains appropriate before publication.

## Reproduce

Start `python3 native/ci/dictation_swipe_fixture.py` in this worktree, then `xcodegen generate` inside native. Run Release XCTest with the existing destination UUID, `-parallel-testing-enabled NO`, and `-only-testing:KeineMagieUITests/DictationSwipeUITests`. Use the two approved UUIDs serially, export attachments, restore appearance and shut down afterward. Never substitute a production session for the synthetic fixture.
