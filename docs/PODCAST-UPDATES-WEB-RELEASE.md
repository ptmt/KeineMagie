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

## Current publication status / next owner

At this checkpoint: **no push, CI dispatch, production mutation, maintenance fence, deployment, or Apple upload** by this integration worker. No paid acceptance or live retry. Parent must coordinate single publication ownership.

Before publication, commit final fixture/documentation changes; confirm final race/vet completion and review receipts. Publish normal non-force through server CI, then use the exact immutable image and artifact evidence. Native checks must not block this web-only release, and no Apple publish should be dispatched for this scope.

Deployment prerequisite is material: current `ops/keinemagie_lifecycle.py` supports positive generation ACK, but lines around its post-start inventory and public health still require incorporating the serialization-order-only forward comparison and explicit non-routed edge health probe described in `docs/CAMERA-EPISODE-PUBLICATION.md`. Do not invoke it blindly and rediscover an outage after startup. Independently review/test those changes before deployment. Current binary already supports positive ACK; first-stop bootstrap consent is consumed and cannot be reused. Preserve Coach10/Dictation10, all uncertain holds, six volumes, private worker, original dirty worktree, and exclude old typed writers/rollback after accepting new fields. Require public TLS health 200, protected 401, exact runtime source/image/assets readback. KM-005 and AP are untouched.
