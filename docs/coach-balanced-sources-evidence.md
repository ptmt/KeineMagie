# Balanced Coach sources — execution evidence

Base inspected: `0721b61a07aaf16455606e93c08220516e10aee4`, isolated worktree `/Users/tinyserve/.hermes/cache/scratch/keinemagie-coach-balanced-20261206`, candidate branch `feat/coach-balanced-sources-20261206`. The protected original working tree was not edited. No production history/inference, paid provider calls, migration, generator, canonical activation, autodeploy, signed build or upload was used.

The exact implemented contract and its limits are in [coach-balanced-sources-contract.md](coach-balanced-sources-contract.md). Raw command output and synthetic browser receipts are in [coach-balanced-evidence](coach-balanced-evidence/). Logs containing `EXIT_CODE` were captured by a temporary subprocess wrapper which records the actual command, combined output and return code; earlier direct red/green logs contain actual Go/Swift/Node test output. A shell which printed a failed test log could itself exit zero; `FAIL` in those logs is the test result, not a claimed successful shell receipt.

## Repository inspection and implementation

Before design, inspected `server/coach.go`, `coach_podcast.go`, assessment/daily/receipt/storage code, source store ownership contracts, web routing/rendering and native DTO/model/navigation. Confirmed the max-six podcast/max-twelve shortlist and `coachPracticeSources` translation suppression. Inspected both `.github/workflows` files: push triggers are restricted to `main`; candidate branch push triggers neither image publication nor TestFlight. No workflow/config/signing/runtime-minimum changes are included.

Production changes are concentrated in source enumeration/chunking, the deterministic selector, exact-source fencing/retrieval with existing store lock orders, atomic Coach/daily admission, and web/native source metadata/navigation. Existing request receipts, physical budget consumption, repair accounting, owner-day claims, canonical default-off and legacy result fields remain authoritative. Existing Go-browser selectors were updated to the current single composer and retained-podcast activity contract after real failures exposed stale assertions.

## TDD receipts

Exact direct red commands/cwd mappings are retained in [tdd-commands.json](coach-balanced-evidence/tdd-commands.json); later wrapper logs include their command and actual exit code.

Each row records an executed failing test before the corresponding implementation, followed by its actual green run. Compile-red additions introduced the new production API/DTO; they are distinguished from behavioral failures.

| Slice | Red | Green |
| --- | --- | --- |
| Stop suppressing other families | `go test -run '^TestCoachBalancedPracticeDoesNotSuppressFamilies$' -count=1 .`: got 1, want 3 | `01-green.log` |
| Dictation reference inclusion | `go test -run '^TestCoachBalancedDictationReferenceAndLongTranslation$' -count=1 .`: reference family absent | `02-green.log` |
| Durable family rotation API | `03-red.log`: undefined selector / Selected field (compile red) | `03-green.log` |
| Changed translation publication fence | `04-red.log`: changed translation published stale generation | `04-green.log` |
| Deletion before repair | `05-red.log`: deleted source caused 2 paid synthetic transport calls, want 1 | `05-green.log` |
| Deleted-source disclosure | `07-red.log`: deleted source disclosed, HTTP 200 | `07-green.log` |
| Web labels/new original links | `09-red.log`: missing exported label API (module compile red) | `09-green.log` |
| Swift provenance/legacy fallback DTO | `10-red-retry.log`: missing CoachSourceReference (compile red); first attempt was a sandbox cache failure | `10-green.log` |
| Changed version must not inherit weak target | `13-red.log`: inherited grammar.case | `13-green.log` |
| Daily receipt/source atomicity even when quota-blocked | `18-red.log`: daily receipt had no reserved source | `18-green.log` |
| Real browser vocabulary link at segment zero | `25-browser.log`: label/reference visible but original link absent (zero index omitted) | `25-browser-validated.log` / `browser/receipt.json` |
| Weak chunk must not starve sibling | `41-red.log`: only weak chunk selected | `41-green.log`, then broader coverage below |
| Overdue chunks must not starve unseen chunks/records | `42-red.log`: unseen chunk and record both starved | `42-green.log` |
| Native human labels resolve in the actual catalog table | `65-red-concise.log`: labels looked up in Localizable rather than CoachSources | `65-green.log`: 9 localization/login tests pass |
| Future passage schema guard retained in read-only selection | `58-red.log`: future schema interpreted | `58-green.log` |
| Existing owner/reference lock ordering | `48-red.log`: new grounded-write API missing (compile red) | `48-green.log`: overlapping authorized reference writers/publication and targeted race tests pass |
| Abbreviation is not a completed sentence | `43-red.log`: unfinished “Dr. Müller wartet noch” accepted | `43-green.log` |

The browser development retries also record fixture corrections: translation language/array validation and a complete dictation plan. These were synthetic fixture defects, not evidence that production validators should be relaxed. The app typecheck caught a Bool/String error-handling assignment; it was corrected and rechecked. A localization integration test then caught the missing named table on dynamic native source labels; the actual CoachSources table is now explicitly used. None of these failures is omitted from the raw evidence.

## Executed validation

- `go test ./...` initially could not write the shared Go cache; a `/tmp/km-balanced-go-cache` was used thereafter. The sandboxed suite then could not bind httptest loopback ports. Supported automatic-review escalation allowed the synthetic local listeners. `08-suite.log` exposed one literal legacy-index validation regression (fixed) and tests requiring updates for the newly required durable preflight replay/source prerequisites (`12-regressions.log` passes).
- `GOCACHE=/tmp/km-balanced-go-cache go -C server test -race ./...`: `22-go-race-retry.log`, PASS, 395.060 seconds, exit 0. Later exact-code full/focused runs are recorded below before publication.
- `go -C server vet ./...`: `32-vet-final.log`, PASS, exit 0.
- `node --test web/tests/*.test.mjs`: `31-web-all.log`, PASS, 317 passed, one existing skip, exit 0.
- `swift test --disable-sandbox --package-path native/Core --scratch-path /tmp/km-balanced-swift` with temporary module caches: `20-swift-suite-retry.log`, PASS, exit 0 (XCTest plus 95 Swift Testing tests). The first sandboxed run failed four loopback transport/listener checks; the permitted local-listener retry passes.
- `python3 native/ci/test_coach_wire.py`: `33-wire-final.log`, PASS, exit 0. Fourteen **actual authenticated Go-handler JSON** snapshots decoded by production Swift DTOs, including new dictation and vocabulary provenance, explicit disclosure, zero segment, legacy, assessment, reset and camera states. No handwritten replacement JSON is presented as a Go receipt.
- `python3 native/ci/test_coach_daily_ux.py`: `28-native-model.log`, PASS, 31 tests, exit 0. Added actual native-model source GET/navigation, stale-source rejection and late-response logout fencing checks. Synthetic transport and Keychain-forbidden stubs only.
- Core module emitted for `arm64-apple-ios17.0-simulator` against installed SDK 27.2 (`19-ios-core-retry.log`), then all `native/App/*.swift native/Shared/*.swift` typechecked with Swift 6 against that module (`39-ios-app-final.log`, final localized binding in `66-ios-app-localized-final.log`). Initial macro-plugin sandbox restriction required supported escalation. Existing Sendable-conversion warnings remain; no SDK, deployment target or signing settings were changed.
- `uv run --with playwright python web/tests/coach_balanced_browser.py`: `25-browser-validated.log`, PASS, exit 0. Real Go handlers, disposable stores, all four human labels, no original link before disclosure, working original destinations, no browser page errors, **zero provider calls**. Source/original screenshots and exact hrefs are retained in `browser/receipt.json`.
- `uv run --with playwright python web/tests/coach_go_browser.py`: `34-existing-go-browser-validated.log`, PASS, exit 0. Real handler generation/assessment through a synthetic Responses transport (two synthetic calls), literal learner answer and retained activity. Its obsolete input selector and unsupported-podcast expectation were corrected to current repository behavior.
- `uv run --with playwright python web/tests/coach_actions_browser.py`: `36-existing-actions-browser.log`, PASS, exit 0; contextual actions, duplicate/rapid-tap behavior, drafts, mobile dark/reduced motion and control targets.

Additional backend tests cover unequal 3-/4-family real-store counts across repeated handler reopen, concurrent replay at catalog preflight, pending/failed/canceled restart replay, 1-/2-/3-/4-family availability, language filtering, origin/chunk starvation, exact UTF-8 offsets with Unicode/newlines, actual vocabulary sentence/occurrence validation, owner fencing, deletion/change during generation **and** assessment for all four families, pre-repair deletion, completed/assisted/recheck/cancel/reset/review evidence, and exact-source HTTP access after disclosure. Existing full-suite tests cover owner-day/DST/daily explicit entry, budget/repair caps and default-off canonical operation.

Final source enumeration reads the podcast/learning snapshot once under their established locks, avoiding per-vocabulary rereads or relationship-write transactions. `53-snapshot-final.log` verifies the unchanged inclusion/fencing contracts after that bounded read refactor.

## Baseline browser failures and native UI boundary

Three archival browser scripts still fail, and were actually rerun against an untouched `git archive` export of base `0721b61…` under `/tmp/km-balanced-baseline`:

| Script | Candidate result | Exact-base result |
| --- | --- | --- |
| `coach_parity_browser.py` | `35-existing-parity-browser.log`: expects removed `.coach-exercise input` | `35-baseline-parity-browser.log`: same line 39 timeout |
| `coach_composer_keyboard_browser.py` | `37-composer-browser.log`: old discussion-message assertion | `37-baseline-composer-browser.log`: same line 51 assertion |
| `coach_menu_browser.py` | `38-menu-browser.log`: expects five menu items | `38-baseline-menu-browser.log`: same line 28 assertion |

These are known pre-existing failures, not green gates or ignored candidate regressions. They were not weakened/reworked as part of this source-selection change. The new real-handler source flow and existing actions/updated Go flow above do pass. Broader archival browser-suite cleanup remains separate work.

`xcrun simctl list devices --json` first failed under the sandbox; the approved read-only retry found four existing, available, shutdown simulators and no active `xcodebuild` PID. No device was created, cloned, booted or modified. **No native simulator UI test was run**: this isolated worktree has no generated candidate Xcode project/app, and project regeneration/upload was outside the authorized validation constraints. Native source navigation is covered by package/model tests and actual iOS SDK typechecking, not a claimed UI receipt. Live model quality, signed/device execution, VoiceOver/manual native navigation, and deployment are untested.

## Frozen implementation gates

The final complete backend gate is `59-go-race-frozen.log`: `go -C server test -race ./...`, PASS in **408.288 seconds**, actual exit 0. `60-vet-frozen.log`, `61-browser-frozen.log` (four source families, correct original tabs, zero provider calls), and `62-wire-frozen.log` (14 actual Go-handler snapshots) also exit 0. After the one-line native catalog-table binding correction, `65-green.log` passes all nine localization/login contracts, and `66-ios-app-localized-final.log` typechecks every app/shared Swift source against SDK 27.2/iOS 17 with actual exit 0. Package/model/web-node checks above remain applicable; their production source files were unchanged by the final backend/label-binding fixes.

The native-label red command was `python3 -m unittest discover -s native/ci -p test_localization.py -v` from the repository root (`65-red-concise.log`); it failed before the named-table binding change. Source enumeration's future-schema red command is recorded in the TDD manifest (`58-red.log`). No failed baseline browser script is represented as passing.

Staged source/documentation whitespace validation (`69-staged-source-diff-check.log`) passes, excluding the raw evidence directory. An unfiltered staged whitespace check flags whitespace printed by upstream compiler/Playwright diagnostics; those raw logs are retained verbatim rather than normalized and presented as unchanged output.

## Publication record / review gates

The pre-push check `git ls-remote --heads origin refs/heads/feat/coach-balanced-sources-20261206` returned no branch and exit 0 (`63-remote-before.log`). The origin was inspected without logging credentials and is `github.com/ptmt/KeineMagie`. Final commit/push and local-to-remote verification are recorded below after the scoped commit exists. A report cannot contain its own enclosing commit SHA; implementation-SHA receipts and the final candidate tip are distinguished explicitly. Publication stops at the candidate branch. Main requires a distinct independent post-push exact-SHA review; neither a self-review nor these tests satisfies that gate. No main push, merge, PR-triggered build publication, workflow dispatch, deployment, migration or canonical activation is authorized by this report.


### Verified implementation publication

Tested implementation commit: `f1969ca4aa4bce0054fd49e21da92dc7e69adb61`.

Executed `git push --set-upstream origin HEAD:refs/heads/feat/coach-balanced-sources-20261206`: new candidate branch created, actual exit 0; raw output in [70-candidate-push.log](coach-balanced-evidence/70-candidate-push.log). Executed `git ls-remote --heads origin refs/heads/feat/coach-balanced-sources-20261206`: remote SHA exactly equaled local `f1969ca4aa4bce0054fd49e21da92dc7e69adb61`, actual exit 0; structured receipt in [71-implementation-remote.json](coach-balanced-evidence/71-implementation-remote.json).

The follow-up publication commit adds only this report and the two publication receipts. Production code, tests, configuration and validation artifacts are identical to the tested implementation commit. The final candidate tip is the enclosing Git commit containing this receipt; its non-force push and a second independent `ls-remote` comparison are reported in the final response, avoiding a self-referential commit hash. The required independent post-push review must target that **final candidate tip**, not merely the implementation ancestor.

Main was not pushed or merged. No pull request, workflow dispatch, deployment, migration, canonical activation, signed build or upload was performed. Candidate workflow triggers were inspected before either push.

## Independent-review corrections and completed-source acceptance (2026-12-06)

This follow-up starts at exact candidate `0b0439d61e39e2ab9cab41c53915073eac8f4011`, with base/main `0721b61a07aaf16455606e93c08220516e10aee4`. The original reports and failure logs above remain historical evidence. The 408-second archival race run is not reused as a source-bound passing gate.

The two source-derived findings now have executable behavioral RED logs (`occurrence-red.log`, `short-red.log`) and GREEN (`findings-green.log`). These exercise actual authenticated exact-source HTTP plus source assessment validation: Bankerin before Bank, repeated Bank after emoji and combining marks, unique/ambiguous legacy occurrences, invalid ranges, combining/number boundaries, and long translation/dictation/podcast records composed entirely of complete short sentences, including late chunks. Vocabulary's meaningful-context minimum remains separate. The actual vocabulary POST writer stores UTF-16 code-unit offsets in the full exact source quote; Coach converts those boundaries without normalization. Selection and every publication/disclosure fence share the same validator.

Fresh local execution is preserved in `/Users/tinyserve/.hermes/cache/scratch/coach-balanced-fix-logs/`:

| Gate | Actual execution |
| --- | --- |
| Complete Go `-race -count=1 -json ./...` | 480.316 seconds; 632 top-level passes, 1,333 passes including subtests, 35 skips, zero failures; exit 0 |
| Go vet | Exit 0 |
| Actual Go HTTP → production Swift DTO | 14 handler snapshots decoded; exit 0 |
| Swift Core | XCTest: 164 executed, 154 passed, ten skipped; Swift Testing: 95 passed; exit 0 |
| Affected AppModel/Daily harness | 31 tests passed after exact full-detail Dictation loading; exit 0 |
| Node | 317 passed, one skipped, zero failures; exit 0 |
| Native localization | Nine passed; exit 0 |
| Real-handler Chromium source navigation | All four human labels, links and original destinations; zero provider calls and page errors; exit 0 |

`go-source-before-final.json` and `go-source-final-receipt.json` bind the full race execution to every Go source/test file and module inputs, with before/after equality. Native source/build hashes and exact xcresult execution counts are recorded in the separate final evidence receipt below. SwiftPM sandboxing was retained for fresh runs; the existing AppModel runner's historical disable flag was removed from the in-memory invocation and replaced with an explicit scratch cache path, without changing its test assertions. Scratch contains the actual runner and logs.

The missing native acceptance fixture is now explicit `coach-balanced-local`: loopback-only transport preserves complete query strings and owner headers for the real Go handlers and their synthetic four-family stores. The fixture ledger records HTTP methods, paths, queries and action names without learner text; inference actions are forbidden. A captured real exact-source reply is deliberately delivered after cancellation for logout/replacement-owner tests. The replacement owner receives empty Coach content and no departed-owner datasets.

Real Release execution exposed two previously untested navigation defects. Dictation routes now fetch the exact full record (history rows redact plans/drafts), check owner/session again, and accept it through the existing draft-preserving journal before routing. Initial vocabulary navigation now mounts its selected section before presenting the reader. Both were fixed after failing real UI assertions. The obsolete source-control absence test now positively requires Open original after disclosure. The new six-test suite asserts all four exact destinations, actual section/content, Back/Done and both retained Coach drafts/exercise controls, plus delayed source replies after logout and replacement owner. The two existing compact/disclosure tests remain selected alongside it.

Failed native artifacts are retained: `native-red.xcresult` (missing fixture), `iphone17-first.xcresult` (two navigation failures), and `iphone17-final.xcresult` (fixture's outer default 10-minute Go timeout during execution). The fixture was restarted with explicit `-timeout 60m`; no assertion was skipped or removed to resolve that infrastructure failure. Final device results are in `iphone17-verified.xcresult`, `se-verified.xcresult` and the detailed final receipt.

The three archival browser failures in the earlier baseline table remain failures. They were not freshly rerun or represented as a wholly passing browser suite in this follow-up. Unchanged DictationPlayer runtime warning code, any emitted native warnings, full failed runs, and screenshot inspection limits remain disclosed in the final receipt. No live model quality, maximum Dynamic Type, other-locale/theme or VoiceOver acceptance is inferred from these English Release runs.

Detailed final receipt: `/Users/tinyserve/.hermes/cache/scratch/coach-balanced-fix-evidence.md`. Final chat capture uses a different path. Source manifests are checked against committed blobs after publication, so the final exact pushed SHA is reported there rather than embedded self-referentially in this commit.

The optional pre-push Codex CLI reviewer did not execute: initialization was sandbox-denied, and the supported escalation was rejected by automatic approval review because private-source egress to that external model destination lacked specific authorization. No alternate executor, indirect review route or sandbox bypass was used. This is not an independent approval. Candidate-only publication remains subject to a NEW distinct independent post-push review initiated by the parent against the exact remote-verified SHA. Main, deployment, paid feature inference, upload, canonical activation and migration remain outside scope. Older-writer recovery is forward-only on a compatible writer that preserves provenance, reservations and uncertain receipts; see the updated contract.

Final parsed native results: **iPhone 17 8 passed / 0 failed / 0 skipped; SE 8 passed / 0 failed / 0 skipped**, run sequentially on exactly the two assigned UDIDs. The built plist independently confirms Xcode 27.2 (27B52), SDK `iphonesimulator27.2`, minimum OS `17.0`. Both devices are shutdown afterward. The final native ledger has **12 exact-source GETs and zero provider calls**. `native-source-final-receipt.json` binds 284 native build inputs, xcresult identities and screenshot hashes; `native-build-receipt.json` hashes the actual app executable. Both final summaries retain two DictationPlayer main-thread audio-session runtime warnings. `unchanged-warning-source.json` proves that file is byte-identical to both starting candidate and main base; it does not assert a fresh baseline warning reproduction. Source-navigation acceptance passes; this is not a warning-free or wholly green application/browser-suite claim. The synthetic legacy vocabulary record has blank gloss/status and displays `episode.status.` in its destination; this fixture limitation does not establish polished vocabulary-status UI or live linguistic quality. The real saved term/context, selected section, human Coach source labels and retained drafts are independently asserted and inspected.

The final source additionally confines a legacy unique whole-word fallback to an exact span of its saved quote. A quote containing Bank only inside Bankerin cannot borrow Bank from another sentence. `legacy-quote-red.log` records that executable failure; `findings-final-green.log` includes the corrected case and actual HTTP 409 abstention for invalid legacy disclosures, with zero provider calls. The complete Go race suite, wire, browser and both native device runs were repeated against this final backend. The earlier 462.637-second race (`go-source-receipt.json`) and earlier `*-green` native bundles remain archived and are not the final backend source-binding evidence. Native client bytes and the Release executable are unchanged between these rounds; final current-backend bundles are `*-verified.xcresult`.
