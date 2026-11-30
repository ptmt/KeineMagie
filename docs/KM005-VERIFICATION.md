# KM005 implementation and acceptance — 2026-11-30

## Implemented

- Web and native selection clarification: an exact UTF-16 occurrence, immutable current source/translation pair, separate plain human question, explicit Send, and preview before explicit Apply.
- Structured top-level `selection` persists with followup history. Server validates ranges/surrogate boundaries/text before provider access; provider receives selection as untrusted user data. Replay identity includes selection metadata.
- Owner/history/edit-generation fences prevent stale capture sends and stale proposal application, including edit-then-undo. Subsequent generic answers do not reauthorize edited selection proposals. Native retry/acknowledgement comparisons preserve exact UTF-16, not Swift canonical equivalence.
- Browser selection composer preserves focus and retry question, shows errors, and hides the generic composer while open. Native uses UITextView system selection and a contextual menu action. All five interface languages have selection copy.
- Public asset allowlist and Docker COPY include the new module. The static-asset test first reproduced a 404 and then passed after packaging was corrected.

## Executed verification

All provider traffic in acceptance uses synthetic fixtures; no paid application calls.

| Check | Result |
| --- | --- |
| `cd server && go test ./...` | PASS, 111.199s final run |
| `go test -race ./... -run 'TestFollowupSelection' -count=1` | PASS, including real loopback HTTP/provider exchange |
| `go vet ./...` | PASS |
| `node --test web/tests/*.test.mjs` | 271 passed, 1 skipped, 0 failed |
| `web/tests/selection_browser.py` using scratch km004-browser-venv | PASS: Chromium/WebKit × desktop/mobile × light/dark; 8 configurations |
| `web/tests/followup_browser.py` | PASS: 37 checks |
| `cd native/Core && swift test` | 94 passed |
| `python3 -m unittest discover -s native/ci -v` | 43 run, 1 skipped; passed before final Unicode comparison tightening |
| Final `python3 native/ci/test_connection_lifecycle.py` | PASS after Unicode tightening |
| Release `TranslationFollowupUITests`, existing iPhone 17 | 5/5 PASS, `km005-normal-acceptance.xcresult` |
| Release `TranslationFollowupUITests`, existing iPhone SE (3rd gen) | 5/5 PASS, `km005-small-acceptance.xcresult` |

XCResults are under `/Users/tinyserve/.hermes/cache/scratch/`. Durable synthetic browser/native screenshots and parsed native summaries are in `docs/evidence/km005-selection/`. Native tests cover actual selection menu → question/keyboard → explicit send → proposal. A Dynamic Type history navigation failure was corrected by scrolling until the action clears the fixed toolbar, not by weakening the assertion. Both entire final UI classes passed after that correction.

## Boundaries and publication TODO

- [x] Working server/web/native implementation and actual runtime acceptance.
- [x] Existing simulators only; no clones. No process enumeration, sandbox expansion, secret/environment inspection, paid calls, old-worktree edits, data migration, budget/hold mutation or unsafe rollback.
- [x] Independent review completed; two exact-Unicode corrections passed RED→GREEN and a separate reviewer. See `KM005-REVIEW-RELEASE.md`.
- [x] Normal non-force branch publication; remote exact source ref `f364c3100d896ba986fb5ae2a0d6b90506a0628e` read back. Web/server commit is `5796c5938d4491284c20ddab64c895d619c5bef4` (plus existing contract `b8b375a`); native is a separate commit for incremental release.
- [x] Updated head `7a18ab8` passed server/native CI; PR #1 merged normally as `92e560141e73f9f53922bc8b413473f3d976f865`.
- [x] Production server published through the positive-ACK guarded runner; fresh six-volume preservation and all 37 live assets verified. See `KM005-REVIEW-RELEASE.md`.
- [x] Native TestFlight publication: exactly one UPLOAD `46517026009`, source `92e5601`; Apple confirmed 1.0 (2886.3.14) at 2026-11-30 22:03:26 UTC. Processing/tester availability unverified. Receipt: `KM005-PUBLICATION.json`.
- [ ] KM001 remains outside this scope.

At the original worker checkpoint remote main was `6fa8e47fb02cd360ae56b165f103346fec667c46`; raw public probes returned health200, translations503 and selection-module404. Subsequent independent investigation established the 503 is the intentionally disabled legacy shared-token route: browser-Origin and native session-shaped invalid-bearer probes return401. After publication the selection module is200 and exact. No credential repair was justified or performed. The user's private signed-in failure remains unverified; see `KM005-REVIEW-RELEASE.md` for current receipts.

The original optional process-listing denial was not retried. It did not prevent implementation or permitted tests. Earlier failed logs remain local for diagnosis; only verified synthetic evidence belongs in the candidate.
