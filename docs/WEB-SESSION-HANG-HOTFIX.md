# Browser session checking hotfix — 2026-11-30

## Diagnosis

Screenshot proves only Podcasts + “Проверка сеанса …”, not elapsed duration or browser version. Public guest `/v1/web/session` returned 401 in 0.127 s; public health was 200 and real Chromium guest route rendered sign-in. The current session handler only validates local cookie identity and produces session-bound CSRF; it does not call provider discovery. No private credentials, user cookies, sign-out, storage reset or paid call was used.

Confirmed deterministic client defect on fresh main `9d55609` (including deployed summary hotfix `31480aa`): removing optional `AbortSignal.timeout` in real shipped HTML/modules reproduces the exact permanent checking status. Setup throws before any HTTP request; the async function's synchronous finally then reads its still-uninitialized `task`, throwing `Cannot access 'task' before initialization`. This proves a code defect, not that the user's browser lacked that API.

## Narrow repair

Only `web/app.mjs` product code changes. Session/config/provider GETs use ordinary AbortController plus an independent eight-second promise deadline covering headers and body. Session work starts in a microtask after ownership assignment. Replaced readers and their finalizers cannot update successor state. Back-forward-cache restore replaces a suspended read immediately and keeps already verified same-owner content during background validation. No identity is restored from persistent storage. Current actual HTTP 401 is authoritative at headers even with a stalled body; it clears private owner content. Timeout/network failure gives neutral copy and an explicit localized retry, including feed routes. No automatic paid mutation or logout.

## Acceptance

- RED: missing timeout API → exact permanent Russian checking + initialization exception, zero session requests.
- RED: restored-page pending predecessor prevents new session request.
- RED: failed session lacks explicit retry label.
- Independent review found stalled-body 401 retention; RED proved it, then header-status handling corrected it.
- GREEN: Chromium + WebKit actual HTTP-loaded source/modules, synthetic owner APIs only: unsupported optional API, held history/provider independence, replacement admission, stale predecessor completion/finalizer, retained same-owner content, eight-second timeout, explicit retry, real status401 body stall, cold retry and transport failure, no late identity resurrection.
- Full Node suite: 251 tests, 250 pass, one existing skip, zero failures.
- Go `-race` actual browser cookie/CSRF/session/pairing targeted tests passed. No backend product code changes.

## Owned release TODO

- [x] Isolated fresh-main worktree; original dirty checkout untouched.
- [x] Reproduce actual indefinite checking and repair with RED→GREEN regressions.
- [x] Final independent review and exact-source CI.
- [x] Exact immutable registry artifact drain/handoff acceptance.
- [x] Normal positive-generation-ACK deployment (never first-stop/bootstrap), six-volume preservation, old-writer exclusion.
- [x] Exact live assets + public TLS health/private401 readback + live-assets synthetic Chromium/WebKit.
- [x] Brief Obsidian release note. AP/native parity and KM-005 queue are untouched.

## Published proof

Live source **`1eb2ca67a6dfa93df151b243db5c996ffc6f991f`**, exact **Build server docker image** run **46477342571**, job **142054941027**, attempt 1 succeeded. Immutable image **`ghcr.io/ptmt/diktat-server@sha256:7154eb75423d767cb5fce3cea9f126921028c977efdcf0d252befa88157c8e8a`** passed real-image isolated drain and handoff acceptance before maintenance.

Normal positive-ACK deployment completed; replacement started **2026-11-30 17:52:05 UTC**, publication readback **17:52:32 UTC**. All **36** allowlisted public assets exactly match the commit. Public TLS `/health` **200**; guest `/v1/web/session`, `/v1/history`, `/v1/learning/dictations` **401**. Six-volume comparisons passed with **zero serialization exceptions**; unrelated services/private worker, configuration, separate budgets/holds and **309 original dirty files** preserved. No old-writer rollback, first-stop reuse or paid acceptance.

The exact live-assets fixture reproduced the missing-timeout permanent checking **before** release, and full Chromium/WebKit lifecycle/cold-retry/stalled-body acceptance passed **after** release with zero page errors. These tests use synthetic APIs installed before bootstrap, not a real signed-in production owner. Actual public guest Podcasts renders sign-in. The user's particular browser cause and signed-in recovery remain unconfirmed; do not infer either from health 200.

Private receipts: `/Users/tinyserve/Projects/KeineMagie-web-session-hang-receipts/` (`publication-verified.json`, `browser-live-red.log`, `browser-live-green.jsonl`, `ci/`, and `deploy-live/20261130T175157-d8110081e981/verified.json`). Independent final static review: `/Users/tinyserve/Projects/KeineMagie-web-session-hang-receipts/km-session-review-final.txt`. No native release or unrelated queue change.
