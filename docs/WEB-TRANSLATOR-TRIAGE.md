# Urgent web Translator triage — 2026-11-30

## Confirmed defect and narrow candidate

Browser POSTs have no native outbox receipt. `accountTranslations` therefore
performed mandatory remote model-catalog discovery before inference, while
receipt-bearing native submissions already used `preferredTranslationModel`
directly. A failed catalog caused HTTP 502 with zero inference calls despite a
valid browser identity, CSRF and saved provider connection. This contradicts the
web UI's existing advisory-catalog behavior.

Real loopback HTTP regression through the cookie/CSRF adapter failed before the
fix: `status=502 catalogs=1 inference=0`. The candidate removes the legacy-only
catalog preflight: explicit translations consistently use the existing preferred
model. No authentication, quota, receipt, owner or retry policy changes.

## Live read-only evidence (starting 10:37 UTC)

- Running container revision: `da90249fc98b048dfa12745ea43ae38643bdd95f`, started
  `2026-11-30T06:51:43.336735627Z`; candidate base is documentation commit
  `c3408dc7016c81973491a0589ffffef08c275d4f`.
- Public `/health`: HTTP 200; unauthenticated `/v1/web/session`: HTTP 401.
- Lifecycle process state is running; maintenance/complete records absent;
  both expected ingress/private networks attached. No drain repair justified.
- Public `app.mjs` SHA-256 equals candidate base bytes:
  `9b717882482f1cfdc8a2809f30fc3d529e20edb180ea99c812f3b38a47bd810b`.
- Fresh unauthenticated browser settles to Sign in and disabled editor/action,
  as expected. No user cookies or authentication were accessed.
- Four-hour logs, parsed into exact allowlisted route counts only: 8 translation
  GETs, 9 web-session GETs, 2 provider GETs, **zero translation POSTs**. Existing
  request logger lacks response status. This does not establish the reporting
  user's historical error or distinguish a stale client from expired identity.
- Python urllib was blocked with 403; curl and the real browser succeeded.
  That probe-client difference is not proof of an application outage.

## Verification

- RED then GREEN: `TestBrowserTranslationDoesNotRequireAdvisoryCatalog`, real
  HTTP cookie/CSRF, synthetic upstream only; missing CSRF remains 403, explicit
  valid submission becomes 201 with one inference fixture and zero catalog calls.
- Focused Go translation/account/provider/history tests passed (35.603s).
- `go vet ./...` passed; `git diff --check` passed.
- Node account/core tests: 22 passed.
- Existing translation-response browser fixtures: Chromium 76 checks passed;
  WebKit 76 checks passed. Covers distinct 401/502/network/invalid responses,
  accepted-result recovery without resubmission and retained drafts. Same public
  app bytes, synthetic APIs only; no claim of live paid success.

## TODO — urgent owner: web Translator repair

- [x] Check public ingress, actual deployed revision/assets and maintenance fence.
- [x] Reproduce and repair mandatory browser catalog preflight with real HTTP test.
- [x] Focused tests and Chromium/WebKit fixture checks; preserve original dirty tree.
- [ ] Parent independent review and integrate narrow commit with parallel podcast
  release. No independent push/deploy performed.
- [ ] Establish user's exact symptom before claiming their incident resolved.
  Ask one question: «Пришли, пожалуйста, скриншот переводчика сразу после
  нажатия „Перевести“, чтобы было видно кнопку и сообщение об ошибке».

No production mutation, provider refresh, credential retrieval, user-content
read, paid translation, quota increase, retry or reset was performed.
