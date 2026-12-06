# Native canonical transcript evidence — 2026-12-06

Candidate only. Parent arranges distinct independent post-push review, integration and upload. No release approval, activation, production generation, main push, autodeploy merge or upload is claimed. See the [native contract and release BLOCK](../../NATIVE-CANONICAL-TRANSCRIPT.md).

## Scope and ancestry

Only native source, native tests/harnesses and documentation were changed. Server/web tracked files are unchanged relative to the starting integration. No other worktree was edited. No cherry-pick was performed: only the old presentation helper in `9c77e25` was read selectively. Its posthoc grouping and clipped membership were not adopted.

| Item | Exact identity |
| --- | --- |
| Starting integration / candidate commit parent | `e120e4910cd76680cecd8ba798a6288bcecf7826` |
| Integration first parent / main merge base | `8be4978f7f5df5b6bfc4ae786ac618321ae63240` |
| Integration second parent / canonical counterpart | `fecb0c1bbcc9f50bd815a2952ec51bb200b27b96` |

The final pushed candidate SHA and remote equality check are supplied in the handoff; embedding a commit's own SHA in its contents is impossible. Shipped Coach code and receipts remain untouched. Existing localization entries were compared as parsed JSON and are identical; ten new transcript labels were added without rewriting their contents.

## Runtime contract exercised

- Typed canonical/legacy/raw units, canonical IDs, source and segmentation versions, raw strings, speaker fields, exact provenance, finite ordered timestamps, and detached canonical timings. Native preserves every constituent's own translation, with no positional remapping or flattened translation string.
- Exactly one complete first-to-last range, one 44-point star and one ellipsis per complete server unit. Membership is never clipped at a page edge. Raw units use numeric membership for view identity because their annotation IDs are intentionally empty. Explicit legacy checkpoints retain their annotation meaning independently of the original admission policy field.
- Mixed legacy marks use a half-filled star. One explicit desired-state PUT updates the server-derived membership. Old servers with absent `transcript_units` retain singleton presentation and the old individual route. Canonical dotted IDs pass through the unit route unchanged.
- Canonical-equivalent search returns exact original UTF-16 ranges, including emoji and decomposed accents. Tests bind the second occurrence in a nonfirst legacy constituent. Exact requests include the full source, actual constituent, offsets and canonical version where present. Manual requests have no invented occurrence and are restricted to singleton units. Translation/cross-member saves are unavailable in the form and rejected by the request builder used by the submit handler.
- Real AppModel tests cover acknowledged marks with failed GET readback, lost ACK followed by validated reload, old revision dominance, source replacement, owner/session reset, cancellation and actual same-owner HTTP 401. Existing local readiness cancellation behavior is retained; no local 401 is synthesized.
- Numeric summary/citation/search anchors and historical cache formats retain their meaning. Only the scroll destination resolves to the enclosing reading unit. Reading and background refresh issue no new generation requests.

## Strict vertical TDD log index

Raw evidence is preserved under this worktree's ignored `.build/native-canonical/` directory. Initial environment/permission failures are separate from expected failures. Tests were not declared RED until their expected missing behavior or assertion failure was observed.

| Slice | Expected failure | Green evidence |
| --- | --- | --- |
| Canonical wire / old-server fallback / mixed membership | `wire-red-expected.log`: missing native unit API; initial `wire-red.log` separately records compiler-cache sandbox denial | `wire-green.log` |
| Atomic opaque dotted unit route | `atomic-red.log`: absent atomic request builder | `atomic-green.log` |
| Exact Unicode ranges and version-bound vocabulary | `selection-red.log`: missing exact selection APIs | `selection-green-final.log`; `live-vocabulary-wire.log` |
| One server unit / one control / complete membership UI | `ui-red.log` | `ui-green.log` |
| Source-side selection form | `selection-ui-red.log` | `selection-ui-green.log` |
| Late source replacement | `model-fence-red.log`: stale receipt publishes `[0]` | `model-fence-green.log`; full model suite |
| ACK followed by failed readback and lost ACK reload | `ack-red.log`: missing warning/readback; reload also demonstrated the need to revalidate readiness after a real network loss | `model-full.log`: both ACK and source replacement tests pass |
| Actual Release UI | `ui-red.xcresult`: no canonical fixture; `iphone17.xcresult`: row AX identifier hid child star/menu identifiers | Final sequential results below |
| Wide columns / landscape reading | `iphone17-reviewed.xcresult`: landscape controls/geometry; `landscape-red.log`: measured-width rule missing | Final landscape geometry and full-screen captures below |
| Compact navigation performs no annotation | `navigation-red.xcresult`: time navigation implicitly activated a List-row annotation action | Independent borderless tool buttons; final Release assertion requires no save warning after navigation |
| Acknowledged-save warning wording | `ack-message-red.log`: old text said the save was unconfirmed | Full model suite requires `episode.passage.refresh.error`; warning is fixed outside the scrolling List |
| Canonical metadata requires a version | `version-fence-red.log`: canonical ID without source version decoded | Full core suite rejects the detached metadata |
| Protected historical admission policy | `historical-policy-red.log`: explicit legacy checkpoint was incorrectly read-only | Actual Go `protected-checkpoint.json` and full native suite preserve its legacy meaning |
| Legacy constituent pairing | `pair-red/Release.xcresult`: the second source preceded the first translation | Per-constituent source/translation rows inside one shared unit; frame-order assertion passes on both devices |
| Existing passage HTTP receipt | `passage-compat/red.xcresult`: old simulator proxy blocked atomic units; obsolete swipe expectations | `passage-compat/green.xcresult`: one native star produces exactly one real atomic unit PUT |
| Pending raw view identity | `raw-identity-red.log` | `raw-identity-green.log` |

Additional intermediate logs remain preserved, including a native-owned fixture shallow-copy error (clearing old-server canonical IDs accidentally shared a slice), an overly strict port bind probe encountering normal TCP TIME_WAIT, Xcode already shutting a device down, and AX reporting `43.99999999999994` for a 44-point frame. The fixture now copies its slice, the runner refuses active listeners instead of treating TIME_WAIT as ownership, shutdown checks current state, and the UI assertion compares against 44 with a millionth-point floating tolerance. The product frame remains exactly 44 points. None of these corrections changes production server policy or the optional Dictation expectations.

## Commands and final verification

Native CI commands were discovered from `.github/workflows/ios-testflight.yml`, `native/test-core.sh`, the existing Go overlay wire runners, and the real AppModel harness. Full logs include the executable commands and normal compiler diagnostics.

| Verification | Result / evidence |
| --- | --- |
| `python3 -m unittest discover -s native/ci -v` | 93 tests, one existing skip, no failures; `discovery-complete-final.log` |
| `swift test --package-path native/Core` | 158 XCTest cases, eight opt-in skips, no failures; 95 Swift Testing tests pass; `core-complete-final.log` |
| Actual production AppModel harness (`test_connection_lifecycle.main`) | 147 tests pass; `model-full.log`; final discovery also reruns the actual model |
| `python3 native/ci/verify_podcast_wire.py` | Six existing historical Go/Swift wire cases pass; `historical-wire-shipping.log` |
| `python3 native/ci/verify_canonical_wire.py` | Twelve canonical Swift cases pass against actual Go HTTP JSON and live native vocabulary POSTs; production atomic persistence failure/replay, raw annotation fencing, versioned old routes and UTF-16 occurrence tests also pass; `live-vocabulary-wire.log` |
| `git diff --check` | Pass; `diff-check.log` |
| Optional actual-Go Dictation integration | **Known failure reproduced; unchanged**. Seven related issues, including `fragment.plannedStarted == 2` with actual 3. `optional-dictation.log`; fixture Go test itself passes in 106 seconds. No Dictation assertion or implementation was weakened or edited |

The default core/model suites have opt-in fixture paths. Their ordinary pass is not presented as proof the optional Dictation scenario passed: that scenario was explicitly enabled and failed as above.

The new native-owned Go overlay compiles against the actual existing server package. It runs real HTTP handlers, authentication, podcast/learning stores, mixed marks, desired-state update, reload, failed persistence, idempotent replay, raw/version fences and exact vocabulary occurrence checks. Its UI server accepts only reads, atomic unit marks and vocabulary creation; all generation mutations are explicitly denied. Canonical fixtures contain two prepared source units. There are zero paid provider calls. No tracked server file is copied over or edited.

## Actual Release UI and screenshots

Discovery found 42 GiB free before work and the existing iOS 27.2 devices below, both shut down. No active xcodebuild was present. Sandbox-only simulator discovery failed; supported routine automatic-review escalation then discovered the real existing devices. No simulator was created or cloned, and no active external process/device was taken over.

| Device | Existing UUID |
| --- | --- |
| iPhone 17 — KeineMagie Dictation final isolated | `93E1113F-6736-4CCB-827D-0E2F1C3876EA` |
| iPhone SE (3rd generation) — KeineMagie profiles integrated isolated | `56A70197-59DE-4410-9E76-25272244E9C8` |

Reproduce sequentially on these idle devices:

```sh
python3 native/ci/run_canonical_ui.py \
  --device 93E1113F-6736-4CCB-827D-0E2F1C3876EA \
  --device 56A70197-59DE-4410-9E76-25272244E9C8 \
  --evidence .build/native-canonical/acceptance-ui
```

The runner refuses booted/unrecognized devices, other xcodebuild processes and active fixture listeners. It starts a fresh actual-Go fixture per device, runs `xcodebuild ... -configuration Release ... -parallel-testing-enabled NO ... ONLY_ACTIVE_ARCH=YES test`, exports attachments, and restores shutdown state. Build products and `.xcresult` bundles remain in ignored scratch, not this commit.

Both final exact-product-source runs passed: two tests per device, zero failures, zero skips. iPhone 17 finished before SE started (xcresult epoch timestamps: 1796548885.552 < 1796548892.086). Both devices were restored to shutdown. See `acceptance-ui/result.json`, `iphone17-results.json` and `se-results.json` in the raw evidence.

| Capture | iPhone 17 | SE |
| --- | --- | --- |
| Tall source, portrait | [image](iphone17-canonical-portrait.png) | [image](se-canonical-portrait.png) |
| Landscape reading | [source left / translation right](iphone17-canonical-landscape.png) | [readable narrow stack](se-canonical-landscape.png) |
| Real Go mixed legacy mark and paired constituents | [image](iphone17-actual-go-legacy-mixed.png) | [image](se-actual-go-legacy-mixed.png) |
| ACK retained after failed GET | [image](iphone17-actual-go-ack-retained.png) | [image](se-actual-go-ack-retained.png) |
| Cold reload | [image](iphone17-actual-go-legacy-reload.png) | [image](se-actual-go-legacy-reload.png) |
| Real Go canonical source | [image](iphone17-actual-go-canonical.png) | [image](se-actual-go-canonical.png) |

These are unedited actual captures, visually inspected. Long text wraps and scrolls, with no horizontal overflow in the representative captures. SE portrait naturally shows the translation below the fold; SE landscape exposes the complete long stacked pair. The wide geometry assertion verifies source is left of translation, and the legacy geometry assertion verifies each translation precedes the next constituent's source. Unit stars retain exact 44-point frames and one control/range/menu per unit. Full AX captures accompany the images; [screenshots.json](screenshots.json) records original attachment identifiers and device IDs.

The native vocabulary API was also exercised live against the actual Go handlers: a second occurrence in legacy constituent 1 persisted offsets 5–9, and canonical manual saving returned the matching source version without invented offsets. `live-vocabulary-wire.log` records all 12 passing cases. A test-only async XCTest autoclosure setup error was corrected and its initial log preserved separately; no product workaround was needed.

[Tested source hashes](tested-source-sha256.json) cover native code/configuration/tests and actual server Go sources. Server/web trees remain identical to the starting integration. The independent durable evidence archive is `/Users/tinyserve/.hermes/cache/scratch/native-canonical-evidence-20261206-e120e49`; it contains raw logs, final `.xcresult` bundles and historical RED bundles, separate from this commit. Generated build products are excluded.

## Limits and release responsibilities

- This is synthetic local content, not a live user transcript or an assessment of historical translation quality. Existing wrong translations are not repaired or retransmitted.
- The UI tests cover real mixed marks, one atomic request, acknowledgement retention after failed GET, reload, canonical source, tall text, full ranges, exact control geometry and original-left/translation-right landscape order. The exact UIKit selection menu gestures are not exhaustively automated; exact occurrence, source-side/membership/version rejection and payload fidelity are covered at the native request/handler path and actual Go HTTP boundary.
- No physical iPad, physical phone, audio-quality evaluation, production account, TestFlight upload, activation or deployment was used. iPad uses the same measured-width layout, but no iPad runtime result is claimed.
- The existing larger passage navigation/locale suite was adapted to the new control and atomic fixture route; its focused real-HTTP star receipt was rerun. No claim is made that every preexisting UI suite was executed.
- The known optional Dictation failure remains a separate limitation. Shipped Coach code/receipts and all existing localization entries remain unchanged.
- **Release BLOCK:** installed older native clients cannot safely annotate canonical sources. Parent/backend review must require explicit supported native capability before activating canonical admissions, pending native update rollout. Backend capability gating was not modified here. Older-writer fencing and forward-only storage constraints also remain parent release responsibilities.
- Distinct independent review of the exact pushed candidate remains pending with the parent. This work does not merge an autodeploy branch or approve final integration/upload.
