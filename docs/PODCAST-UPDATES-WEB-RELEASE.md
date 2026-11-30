# Web-first podcast + Translator integration — 2026-11-30

## Publication ownership and scope

User urgently prioritized web/backend over native. Integration worktree: `/Users/tinyserve/Projects/KeineMagie-podcast-updates-release`, branch `release/podcast-updates-web`. Base/fresh remote main: `c3408dc7016c81973491a0589ffffef08c275d4f`.

Explicit web/backend-only source artifacts:
- `b854a3644a006930d6a002e9b69491d5567513d9`: web/server/docs scope of covers `e45b4c6aadf7fd45e2379e908763ddb47ee7644c` (including its implementation ancestors).
- `d4a01ea636b957e461b69c91285be9de9771134d`: web/server/docs scope of resilience `603404a217bc9c0d7214b279b4231b547a90fb8d`.
- `9ee608361e7466f9ee940f1ab6ed97c5e7c8257f`: summary web/backend commit `453bec0`, merged additively with recovery fields.
- `c252d1025355ae1b962c70ab53b932b8b42d6ad4`: independent-review P1 correction: refuse deletion of an attempted, uncheckpointed summary. RED canceled/completed tests both reproduced identity loss; GREEN preserves bytes and reimport identity across reopen.
- `86d616f7f65f299968f980c1eb9e0d4a6fb63e3b`: Translator narrow repair from `5f048ed04388b2e826f39f230a808bc3904600eb`. Browser uses the same preferred model as native instead of making catalog discovery mandatory. This fixes a reproduced defect, not proof of the reporting user's exact historical failure.

Native files are deliberately absent from this branch's changes. Native summary remains dirty/preserved in `/Users/tinyserve/Projects/KeineMagie-import-summary`, with a fresh SE geometry RED→GREEN scrolling-header candidate; no iOS publication readiness is claimed. No additional native suite after urgent reprioritization. Existing simulators are shut down. Covers/resilience native source remains in its original branches. Do not silently discard these when later integrating iOS.

## Combined verification

Receipts: `/Users/tinyserve/Projects/KeineMagie-podcast-updates-release-receipts/`.

- Full initial combined Go race + vet passed before the retention/Translator follow-ups. Final combined Go race + vet after both follow-ups completed exit 0: `go-race-final.log`, `go-vet-final.log`. Production source is unchanged by the later browser assertion/documentation commit.
- Full Node after integration: 247 tests, 246 passed, one existing skip, zero failures (`node-final.log`).
- Existing operator fixture suite: 39 tests passed (`ops-existing.log`). This is NOT proof the runner incorporates the prior production serialization/edge recovery lessons.
- Summary real Chromium/WebKit: eight desktop/mobile × light/dark outcomes; zero page errors, one explicit summary POST per case, none on mount/citation navigation (`summary-browser.json`, `summary/`).
- Covers real Chromium/WebKit: eight desktop/mobile × light/dark outcomes; five locales, flat rows/art preference/fallback/footer, ordering, routes/Back/reload, retained focus, refresh failure, empty and late-owner fences (`covers-browser-merged.log`, `covers/`). Historical assertion expected obsolete Retry copy; merged suite explicitly checks the new Continue translation button. Failed attempts retained; no production change for this fixture correction.
- Recovery actual-app synthetic browser: 12 checks, normal/mobile light/dark, retained 1816/1848 coverage, bounded explicit retry once, no automatic UI POST, uncertainty has no resend/delete shortcuts (`recovery/checks.json`, four PNGs).
- Independent Codex read-only combined source review found the summary-delete P1 above. Follow-up found no concrete remaining P0/P1 in the correction or Translator change, with CSRF/quota/uncertainty safeguards preserved. Reviews are source/test inspection, not independent test execution.

## Publication execution — web/backend only

The user explicitly authorized finishing publication, including narrow reviewed runner repairs. Native files and Apple upload remain outside this release. No paid acceptance or live retry is authorized or performed.

The lifecycle runner now incorporates the previous production lessons: the sole pinned Coach path may differ only by duplicate-free, lossless JSON serialization with exact numeric lexemes/types, unknown fields, array ordering and file size/mode/UID/GID preserved. Fresh tar digest/member and live bytes are verified at startup and again before edge restoration. All other durable files remain exact. A bounded, explicitly non-routed edge probe establishes the Host route before public TLS health 200/private 401; failure disconnects edge and verifies absence.

Actual runner fixtures RED→GREEN: 47 tests pass on macOS and Linux Python 3.12. The first Linux invocation used a noexec tmpfs and failed before runner preflight; the corrected fixture-only executable tmpfs passed unchanged source. Independent read-only scoped review PASS (`runner-independent-review.txt`); RED/GREEN/Linux receipts retained privately. Fresh real Go browser-Translator synthetic backend fixture passed with race detection; it is not proof of a real user's translation.

Fresh prepublication runtime readback at 10:50 UTC: source `da90249`, two completed podcast jobs, zero resume-pending, running lifecycle generation without maintenance/complete markers. Installed guard, effective Compose hash, six-volume mounts/environment, worker idle and writer exclusion passed. Original dirty checkout 309 files freshly archived and verified. No inference calls were made.

Publication uses normal non-force main push, exact server CI registry receipt, actual immutable-artifact drain/handoff acceptance, then `deploy` with generation-matched positive ACK. First-stop bootstrap consent is consumed and cannot be reused. Coach10/Dictation10, uncertain holds, keys, six volumes and private worker remain preservation boundaries. Old typed-writer rollback and historical data restore are forbidden. Final release SHA/image/CI/UTC and public asset evidence follow. KM-005 and AP are untouched.

## Published — 2026-11-30

- **Web/backend release source:** `d03f8f9f67b84e3ae7ef5e1b0abc9d2177268ce6`. Normal non-force main push; exact server CI **46404873474**, build job **141800495582**, attempt 1 succeeded. No iOS dispatch.
- **Immutable image:** `ghcr.io/ptmt/diktat-server@sha256:7e8486df34b8be98f755b9bbdab5fb97c090bddfe2541060c10605fad9863f4c`.
- **Actual registry artifact:** isolated network-disabled synthetic HTTP/background drain showed no premature ACK, matching completion, explicit TERM exit 0 and restart refusal. Handoff checked root→nonroot, parent death, wrong/unowned/concurrent/replayed launch refusal and unchanged ambiguous holds. No live provider calls.
- **Deployment:** reviewed `deploy`, not bootstrap. Positive current-generation ACK verified again before TERM; successor started **11:02:23.675986016 UTC**, container `13614ddfbd0eabddbc6c23b13079934226a7ae02f3ba4007acdb3104931c6a56`. Private receipt `deploy-live/20261130T110215-607e45ebc9ec/verified.json`.
- **Preservation:** fresh locked six-volume backup, **82 durable files byte/metadata-exact**, zero normalization exceptions needed this time. Two terminal podcast jobs and two uncertain foreground files preserved; quarantine zero. Separate Coach $10/UTC month and Dictation $10 unchanged, no holds refunded/retried. Mounted keys/config/environment exact except intended launch token/image; unrelated container configuration/runtime identities and private worker unchanged. Original dirty **309 files**, HEAD/status and fresh archive verified unchanged.
- **External readback at 11:02:46 UTC:** public TLS `/health` **200**; `/v1/history`, `/v1/learning/dictations`, `/v1/web/session` **401**. All **36** current allowlisted public assets match committed bytes. Actual browser guest page renders Translator and Translate with the released modules; no authenticated user translation is claimed.
- **Feature scope shipped:** podcast artwork/library, explicit-import short summaries, bounded recovery/Continue translation, browser Translator advisory-catalog repair. Combined browser matrices and full Go race/vet remain valid; fresh Node **246 pass/1 existing skip**, fresh race-enabled Translator backend fixture PASS.
- **Native remains pending:** candidates and original dirty worktrees retained; no native changes, simulator activity or Apple dispatch in this release. KM-005/AP untouched. No paid acceptance.

Sanitized proof copies: `docs/evidence/podcast-updates-web/`. Full private receipts/backups: `/Users/tinyserve/Projects/KeineMagie-podcast-updates-release-receipts/`, including `publication-verified.json`, `publication-preservation.json`, exact CI/image receipt, runner RED/GREEN/Linux logs, independent review, and registry artifact fixtures. Keep current release and all unique backups/failed receipts; do not restart pre-policy writers or restore historical data.
