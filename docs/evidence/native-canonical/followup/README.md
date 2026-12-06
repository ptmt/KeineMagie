# Native candidate follow-up — 2026-12-06

Follow-up to pushed candidate `7110fad73df9474b637e882242435e6ef5c66210`, in the same isolated worktree with one writer. Changes are confined to native source/tests and this evidence. All earlier [receipts](../README.md), tests and screenshots remain preserved. Parent owns independent review and capability-gated backend release; no backend/web edits, main push, upload, paid call or release occurred.

## Regressions and vertical TDD

Raw logs are retained at `.build/native-canonical/followup/`. The initial sandbox denial (`summary-red.log`) is environment evidence, not the expected test failure.

| Slice | RED | GREEN / behavior |
| --- | --- | --- |
| Actual Go canonical subscription preparation | `summary-red-runtime.log`: actual production HTTP subscription JSON throws native `invalidResponse` | `summary-green.log`, `wire-final.log`: nested preparation context decodes read-only; raw metadata stays preserved; no reading units or vocabulary writes. The identical truncated bytes still fail full-job decoding. |
| Overlapping occurrence search | `search-red.log`: banana reports two rather than four ranges; repeated emoji and decomposed accents lose the second overlapping range; full-source reader test sees two rather than four highlights | `search-green.log`, then `search-joined-emoji-red.log` / `search-joined-emoji-green.log`: the first fix still skipped the second woman inside a joined emoji; advance one original Unicode scalar from match start, retaining original UTF-16 offsets. Full-source navigation still visits each matching constituent once, including indices 2113/2114 outside the initial window, and searches translations. |
| Attached job deletion during passage write | `deletion-red.log`: late receipt publishes `[0]` after removal | `deletion-green.log`: capture whether the job was in the library; require continued presence for late reads/writes. Existing detached reader tests remain valid. |
| Vocabulary receipt after deletion or same-generation content reset | `vocabulary-pending-red.log`: both cases return success and repopulate deleted/reset learning state | `vocabulary-pending-green.log`: capture initial library presence and content epoch, rejecting late receipt publication. |
| Sheet draft capture | `draft-ui-red.log`: both capture sites and captured-submit wiring absent. `draft-red.log`: expected missing AppModel capture/submit API (compile RED, not a runtime assertion) | `draft-ui-green.log`, `draft-green.log`, full discovery: immutable job/unit/range plus owner, generation, content epoch and library presence captured when the sheet opens. Submit validates before HTTP. Actual AppModel tests cover old-server same-index/full-source replacement with the same selected term, canonically equivalent but byte-different source, canonical version replacement, deletion, reset with identical restored job, and owner change. Valid detached drafts preserve exact source/offset payloads. |

The Go fixture uses production `subscriptions()` and the authenticated HTTP handler through a native-owned Go overlay; production server files are unchanged. In this actual fixture the truncated preparation retains `source_version` and `raw_segments`; `transcript_units` is absent because it is derived for full-job HTTP views. The decoder also preserves optional typed metadata if present. No full-transcript validator rule was relaxed; canonical/raw provenance and protected historical checkpoints retain their existing checks.

A request already sent before a reset/deletion cannot be recalled; its late local receipt is discarded, and stale draft submissions are blocked before transport.

Reader search intentionally counts matching constituent rows, rather than counting occurrences as navigation stops. The actual Release reader test searches three `Echo` occurrences in two constituents, checks `1 / 2`, `2 / 2`, wrap to `1 / 2`, and verifies no annotation POST/PUT from navigation. Source highlighting uses the tested overlapping matcher.

## Final acceptance

The checked-in receipt manifest records source and raw-log SHA256 hashes. Full core tests contain opt-in skips; actual canonical Go wire enables the affected tests with no skips. Optional Dictation integration's previously recorded seven-issue failure remains preserved and unchanged; it was not weakened or claimed green by these ordinary suite results. Physical-device, iPad and live production-owner behavior remain outside this acceptance.

Release still requires independent exact-candidate review and explicit supported-native capability gating before canonical backend admissions. This candidate does not approve backend activation or iOS upload.

| Final check | Result | Raw log |
| --- | --- | --- |
| `swift test --package-path native/Core` | 161 XCTest cases, nine opt-in skips, zero failures; 95 Swift Testing tests pass | `core-final.log` |
| Full `unittest` discovery, with AppModel scratch redirected into this worktree | 94 Python tests, one existing skip; 151 actual AppModel tests pass | `discovery-complete-final.log` |
| `python3 native/ci/verify_podcast_wire.py` | Actual Go store fixture and six native wire tests pass, no skips | `podcast-wire-final.log` |
| `python3 native/ci/verify_canonical_wire.py` | Actual Go HTTP fixture and 15 native tests pass, no skips | `wire-complete-final.log` |

Discovery used the ordinary `unittest.defaultTestLoader.discover('native/ci')` suite and unfiltered AppModel harness. Only the harness scratch destination was redirected to `.build/native-canonical/followup/final-discovery-model`; the launcher is preserved as `.build/native-canonical/followup/discover_isolated.py`. Compiler/Python caches and temporary fixture files were kept in this worktree.

The first Release diagnostic (`ui/`, `ui-run.log`) failed to find the original episode title after the new fixture subscription changed the library row's displayed title to “Canonical episode.” Its actual failure hierarchy confirms a successfully rendered linked subscription row, rather than a decoder failure. The native-owned fixture episode title now matches the same “Montag ist frei” episode used by the existing UI test. The subscription remains present, so final actual-Go UI acceptance also covers nested subscription decoding. No product behavior or assertion was weakened to accommodate this fixture correction. Both diagnostic bundles and their attachments remain retained, including the SE runner's restart after the unsuccessful launch.


Visual review of the next run (`ui-final/`, both tests reported passing) caught a further evidence gap: SE's capture named “actual-go-canonical” still showed cached legacy `Echo` text. Waiting for the common star/time range did not prove canonical refresh had arrived. The final UI assertion now waits for the exact canonical source `Dr. Ada sieht 😀 é.` before capture. The `ui-final/` bundles and original attachments remain preserved as diagnostics; only the stronger subsequent run is final UI acceptance.


## Final Release UI and visual inspection

The final stronger run is `.build/native-canonical/followup/ui-reviewed/`; both actual `.xcresult` bundles and all original exported attachments remain there. `run_canonical_ui.py` used Release, the existing UUIDs below, no cloning, and `-parallel-testing-enabled NO`. Each device had a fresh actual-Go fixture lifetime. The complete simulator UUID set is unchanged, and both requested devices were restored to Shutdown.

| Device | Existing UUID | Result |
| --- | --- | --- |
| iPhone 17 | `93E1113F-6736-4CCB-827D-0E2F1C3876EA` | 2 passed, 0 failed, 0 skipped |
| iPhone SE (3rd generation) | `56A70197-59DE-4410-9E76-25272244E9C8` | 2 passed, 0 failed, 0 skipped |

Actual result timestamps prove sequential execution: iPhone 17 finished at `1796551095.425`, before SE started at `1796551102.025`. No product source changed between these device runs.

All 14 retained final PNGs were visually inspected; their original attachment metadata, device IDs and byte hashes are in [screenshots.json](screenshots.json). Matching AX text files accompany every capture. Canonical source is now visibly correct on both devices, including [SE](se-actual-go-canonical.png). [iPhone 17 search](iphone17-actual-go-search-navigation.png) shows all three source occurrences highlighted with two constituent-navigation stops. Both devices retain mixed stars, acknowledged marks and the readback warning; SE wraps the warning. Portrait reading stacks/wraps source and translation; landscape uses wide columns on iPhone 17 and stacked text on SE. SE portrait's lower constituents/translations require ordinary vertical scrolling. No horizontal overflow was observed in these captures.

The full native core/discovery/AppModel/Go-wire acceptance above ran on the final product source. Subsequent test-only edits strengthened the UI canonical-refresh assertion and nested-summary isolation assertions. The exact UI test then ran on both final Release devices; `summary-context-final.log` and `core-context-final.log` reran all 15 canonical HTTP tests and the full core suite, respectively, with the same passing counts above. All 585 recorded source hashes match the final worktree. Prior receipt files outside this new follow-up directory remain byte-unchanged. The final candidate commit and exact remote SHA equality are reported in the handoff.
