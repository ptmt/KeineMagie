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
- [ ] Independent parent review of the exact candidate. Nested reviewer tooling was not exposed to this worker; self-review is not an independent verdict.
- [x] Normal non-force branch publication; remote exact source ref `f364c3100d896ba986fb5ae2a0d6b90506a0628e` read back. Web/server commit is `5796c5938d4491284c20ddab64c895d619c5bef4` (plus existing contract `b8b375a`); native is a separate commit for incremental release.
- [ ] PR / CI / merge after independent review, subject to existing Hermes guard. No fabricated approval or bypass.
- [ ] Production server publication only via the established positive-ACK guarded runner, with current durable-data preservation and exact live asset readback. No first-stop or old-writer rollback.
- [ ] Native TestFlight signing/archive/upload through existing CI after review. Local simulator success is not Apple upload or TestFlight availability.
- [ ] KM001 remains outside this scope.

Remote main readback remained `6fa8e47fb02cd360ae56b165f103346fec667c46` at this checkpoint. Public curl probes returned `/health` 200, `/v1/translations` 503 (`TTS_AUTH_TOKEN is required`), and `/translator-selection.mjs` 404. This is a separate observed live routing/service issue; no production routing or credentials were changed. Do not equate health 200 with a working application release.

The original optional process-listing denial was not retried. It did not prevent implementation or permitted tests. Earlier failed logs remain local for diagnosis; only verified synthetic evidence belongs in the candidate.
