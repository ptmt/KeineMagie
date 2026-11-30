# KM005 independent review and release

## Independent review — 2026-11-30

Reviewed candidate `4289f26505c00550d105c06a9e9871a87a51176c` against fresh remote main `6fa8e47fb02cd360ae56b165f103346fec667c46`: server selection validation and provider-data boundary; browser exact occurrence capture/acknowledgement, owner/history/edit epochs, explicit Send/Apply; native capture, persisted retry, response validation and UI; Docker COPY and public allowlist. Prior summary/session/native-parity hotfixes remain ancestors. No covert inference, paid acceptance, secret changes or cap changes.

Two native review findings received actual RED→GREEN regressions:
- Immutable original source/translation acknowledgement previously used Swift canonical-equivalent equality. It now requires exact UTF-16 for both strings.
- Retained selection retry previously compared the question canonically, reusing old bytes/request identity after a byte-different edit. It now compares exact UTF-16.

The four-file correction was independently reviewed read-only by a separate Codex context: PASS, no concrete security/logic defect. Receipt: `/Users/tinyserve/.hermes/cache/scratch/km005-review-fix-verdict.txt`. No unrelated changes were included.

Executed after correction: full native CI discovery 90 tests (one expected built-plist skip), actual AppModel lifecycle 144 tests, Swift Core 143 XCTest cases (six existing dedicated-runner skips) plus 95 Swift Testing tests, targeted Go selection race suite, browser followup Node 28 tests — zero failures. Earlier RED logs remain retained. Original candidate's actual xcresults were read again with xcresulttool: normal and SE followup classes each 5 passed / 0 failed. These UI runs predate the two equality-only corrections; no UI changes were made by the correction. Inspected SE question/keyboard and WebKit mobile proposal screenshots: readable plain question, single composer and explicit proposal action.

## Live 503 investigation

Fresh certificate-validating probes: `/health` 200; raw no-Origin `/v1/translations` 503 `TTS_AUTH_TOKEN is required`; the same path with browser Origin 401; native session-shaped synthetic invalid bearer (43 characters) 401; `/v1/web/session` 401. A malformed short bearer follows the legacy path and also returns 503. No valid user credential or paid request was used.

Live source is `1eb2ca67a6dfa93df151b243db5c996ffc6f991f`, image `sha256:7154eb75423d767cb5fce3cea9f126921028c977efdcf0d252befa88157c8e8a`. Read-only Docker presence inspection confirms shared `TTS_AUTH_TOKEN` and `OPENAI_API_KEY` are empty and WEB_ORIGIN/private worker URL configured; values were not printed. This matches the intentionally disabled legacy shared-provider mode documented in DEPLOYMENT-LOCAL.md. `pairing.go` routes browser Origin/cookie to local session authentication; `translations.go` routes a session-shaped bearer to account translations before the shared-token guard. Thus the observed guest 503 is the legacy guard, not evidence of broken native/browser owner authentication or a failed worker. No secret mount/selector regression established, and no credentials were replaced or invented. The user's private signed-in failure remains unverified; health 200 and guest401 do not prove successful translation.

## Publication gates

- [x] Independent feature review and RED→GREEN review corrections.
- [x] Fresh original dirty checkout archive: 309 files, no edits; private receipt directory `/Users/tinyserve/Projects/KeineMagie-km005-release-receipts/`.
- [x] Updated exact PR head CI and ordinary match-head merge.
- [x] Immutable registry artifact acceptance and positive-generation-ACK guarded deploy; six-volume fresh backup and preservation.
- [x] Public health/private-auth and exact live asset readback.
- [x] Exactly one explicit native UPLOAD workflow with actual Apple success receipt: `46517026009`, source `92e560141e73f9f53922bc8b413473f3d976f865`, completed successfully.
- [x] Concise Obsidian publication note.

## Web/backend published

PR #1 merged normally after updated-head server/native checks passed, at **2026-11-30 21:22:11 UTC**. Merge source **`92e560141e73f9f53922bc8b413473f3d976f865`** has exactly the reviewed candidate tree. Registry CI **46516008647**, job **142191654455**, success; immutable image **`ghcr.io/ptmt/diktat-server@sha256:e5d6ee7d930859a72b820f427245877a551b738d60cab75ae7d7366670ab2812`** passed real-image isolated drain and launch-handoff acceptance.

Normal positive-generation-ACK deploy started the replacement at **21:26:25 UTC**; independent external verification completed **21:27:00 UTC**. All **37 public assets** match exact source bytes. HTTPS health **200**, protected history/Dictation/session **401**. **82 durable files across six volumes** retain exact bytes and metadata, fresh archive digests verified, no serialization exception. Unrelated services, private worker, mounts and environment unchanged; original **309 dirty files** unchanged.

Actual deployed HTTPS selection UI passed **8 Chromium/WebKit × width/theme configurations**, all private API calls intercepted to synthetic responses. First external harness run incorrectly blocked same-origin `blob:` module loads; only the external harness was corrected to allow these local blob GETs, then the whole matrix passed with unchanged assertions. Initial failed receipt retained. No production security change or paid call.

Fresh post-deploy translation probes retain the documented distinction: raw legacy request **503**, browser Origin and session-shaped synthetic invalid bearer **401**. The previously missing selection module is now **200**. This publishes KM005, not a claim that the user's private authenticated translation problem was reproduced or fixed.

Private receipts: `KeineMagie-km005-release-receipts/publication-verified.json`, `preservation-summary.json`, `live-route-readback.json`, `live-selection/browser-results.json`, and `deploy-live/20261130T212616-b2d5799f7cbf/verified.json`. Runtime screenshots are under `live-selection/`.

## Native Apple publication

Exactly one explicit `publish=UPLOAD` run **46517026009** at the same source completed **success**. Validate job **142205432016** and signing/upload job **142213685203** passed; signing cleanup also passed. Actual archive/export markers and build-number lines establish **1.0 (2886.3.14)**. Apple reported **`UPLOAD SUCCEEDED with no errors, 1 warning` at 2026-11-30 22:03:26 UTC**. The warning is **90725**, the previously known requirement to move to iOS27 SDK/Xcode27 starting April2027. Upload is confirmed; Apple processing, tester availability and physical-device installation are not.

Machine-readable sanitized receipt: `docs/KM005-PUBLICATION.json`. Full job metadata and narrowly extracted archive/export/upload lines: `KeineMagie-km005-release-receipts/apple-publication.json`, `apple-receipt-lines.log`, `run-46517026009.json`. No second dispatch or paid acceptance was performed.

No first-stop/bootstrap reuse, old-writer rollback, historical data restore, provider retry or budget/hold mutation is authorized by this record. Coach10/Dictation10 remain unchanged. KM001 is the next separate parent dispatch, not part of this release.
