# Coach selected-photo candidate — 2026-12-06

> Historical candidate-stage evidence below. Superseded for release status on 6 December 2026: integrated `7e51acf` independently APPROVED, main fast-forwarded and web/backend deployed. See [verified publication](COACH-PHOTO-TRANSCRIPT-PUBLICATION.md). Native installation/upload and the pre-existing star readback recovery gap remain separate. Earlier pending-review/no-deployment statements describe the writer stage, not current live state.

Candidate branch: `candidate/coach-photo-transcript-20261206`. Product commit: `bce1bb2` (this record is a later documentation commit). Stage: locally verified candidate, prepared for ordinary candidate-only push and a NEW distinct independent post-push review by the parent. No deployment approval or native installation/release is established here.

Starting approved transcript: `66db16d5b0657fe675133c9318a23533b0840cb5`, including audited main `9dd506dc9bd485425cdaba15ad6c0994d4ebeddf`. Read the actual base deployment audit and actual transcript post-push `REVIEW.md` in scratch, plus the original photo and Coach browser scripts and their imported fixture. No AGENTS.md exists in this checkout or its ancestor directories. The original dirty project product files and other worktrees/evidence were not edited; Git's linked-worktree metadata is necessarily shared.

A selected photo now puts the web composer in message mode, including when an unanswered exercise exists. Removing or acknowledging the photo restores the owned answer draft. Discussion text and answer text remain independent; cached photo text is captured/restored from the discussion draft rather than the answer draft. Selection makes no upload. Explicit send uses the existing durable image/request identity and failure/retry fences. Cancellation continues to target the exact pending request.

Native uses a small tested Core intent helper in the actual CoachView `answering` property. Both its field and send button therefore select message mode with a photo; text-only owned exercises remain answers. AppModel is unchanged: only explicit message dispatch constructs an image action, persists before dispatch, verifies owner/generation/request/bytes/expiry, retains the photo on failure and clears only a matching acknowledgement. No authentication, provider, server, cache-artwork or transcript code was changed.

## Test-first evidence

Raw untracked evidence is retained in this isolated worktree at `evidence/coach-photo/`; previous external receipts were not rewritten.

- Before product edits, the adapted actual-asset external repro failed its corrected message+image assertion in BOTH Chromium and WebKit: one answer request, exercise ID, no image. `red-browser-final.log`, `red-browser/receipt.json`, both screenshots. Initial dependency/sandbox setup failures remain separately retained.
- `red-node.log`: two newly committed mounted-composer regressions failed on the old product. `red-swift-tests.log`: 2 Core intent tests executed, 1 failed because the legacy resolver returned the exercise despite a photo. RED tests were committed as `d8e02e7` before the fix commit.
- Expanded actual-browser regression was committed as `d382faa` before the restore repair. `acceptance-current.log` and `restore-selected-answer-red.log` retain the failing reload assertions (empty question, then wrong answer text). The committed browser test now covers the complete corrected path.

## Verified results on final product bytes

| Check | Result | Raw evidence |
| --- | --- | --- |
| Full Node suite | 313 tests: 312 pass, 1 skip, 0 failures | `final-node.log` |
| Photo browser suite | 12 passes: Chromium/WebKit × success, failure/retry, removal/text-only answer, owner replacement, exact cancellation, reload | `verified-browser.log`, `verified-browser/results.json` |
| Existing external answer matrix, adapted paths only | 12 passes: both engines × desktop-light/mobile-dark × completed/pending/error; literal text, independent drafts and exact cancel receipt | `final-answer-browser.log`, `answer-browser/receipt.json` |
| Fresh Swift Core | XCTest 146 executed, 6 skipped, 0 failures; Swift Testing 95 passed | `green-swift-full-network.log` |
| Existing actual AppModel synthetic harness | 28 tests passed | `green-appmodel.log` |
| Focused native camera contracts | 5 passed | `native-camera-contract.log` |
| Actual SwiftUI app unsigned generic simulator build | BUILD SUCCEEDED for simulator architectures, signing disabled; no simulator created/launched/installed | `native-build-full.log` |
| Preservation | 340 backend/Go/module files byte-identical to audited main; server tree `4ecf6b433c36e73cc58dc0e9e539132a24a273b2`; four transcript PRODUCT files byte-identical to approved 66db | `source-verification.json` |

Browser APIs are synthetic loopback only, external requests denied, zero paid calls. The fixtures decode a real synthetic PNG, exercise the production normalizer, verify decoded submitted JPEG dimensions, and capture real UI screenshots. Chromium success and WebKit failure/retry preview screenshots were directly inspected: image, question, exercise and send control are visible without clipping. Browser coverage is not production provider-quality or physical Safari acceptance.

The full Core suite initially failed loopback transport tests under the restricted sandbox; a fresh allowed-loopback run passed. A broader native source-contract discovery ran 15 tests with 3 obsolete UI-source assertions failing and 1 Go wire import/setup error. An untouched approved-66db archive reproduced the same three assertions and same wire-test setup category (`native-contracts-approved-baseline.log`). These are not reported as passing or repaired here. The relevant AppModel harness, Core suite, camera contracts and actual app compilation above passed. Backend race/vet suites were not repeated because the audited backend bytes are unchanged.

## Remaining TODO / gates

| Owner | TODO | Status |
| --- | --- | --- |
| Candidate writer | Fresh main discovery, non-destructive integration if advanced, scoped commits, normal candidate push, exact remote SHA verification | Final push gate; retain raw receipt separately |
| Parent independent reviewer | NEW distinct post-push review of exact resulting candidate SHA, transcript preservation and photo/draft/owner/cancel behavior | Required before any release decision |
| Native acceptance owner | Native UI interaction acceptance on an existing uncontended device/simulator and release process if later authorized | Separate; app compiled only, no native install/release claim |
| Separate follow-up | Unconfirmed artwork cache concern; pre-existing star PUT-success/GET-failure recovery UX | Deferred; no scope expansion or authentication weakening |

No main push, deployment, production mutation, paid inference, TestFlight upload or simulator creation was performed or authorized by this record.
