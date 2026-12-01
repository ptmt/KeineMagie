# Web podcast cold-load checking flash — published, 2026-12-01

## Scope and diagnosis

User confirmed **web**. Exact label: **«Проверка сеанса …»** (background: «Проверка сеанса в фоне …»). Native was not changed or tested. Fresh remote HEAD was `d5e0c5b71beb65ed8cccb608d0d9bcd3e2277ae2`, incorporating last published source `92e560141e73f9f53922bc8b413473f3d976f865`. Work is isolated in `KeineMagie-podcast-checking-flash`, branch `fix/podcast-checking-flash`. Original checkout and pending KM001 worktree were not edited.

Fresh certificate-validated IPv4 retrieval verified **31/31 top-level HTML/JS/MJS/CSS assets byte-identical** to that base. This is not a claim about all binary assets. Initial urllib retrieval returned 403; ordinary IPv4 curl succeeded. Retrieved live assets, not an assumed historical checkout, were served on loopback with intercepted, manually released synthetic identity/config/library GET responses in real Chromium and WebKit. No owner credentials, provider inference or paid API calls.

**Observed before:** one cold session request, one checking-state entry, full content root **1 mount / 0 unmounts**, primary library list **1 mount / 0 unmounts**. Thus **three repeated auth checks or full-screen remounts were not reproduced**. The slow fixture instead establishes three visual transitions:

1. Empty podcast body and invisible checking label (`opacity:0`).
2. Existing CSS reveals that checking label after its 800ms delay/300ms fade; body is still empty.
3. Identity resolution adds three skeleton blocks and changes the label to «Загрузка подкастов …»; library resolution then replaces the skeletons with rows and collapses the status space.

Counting the states explicitly: blank → checking-only → skeletons → list = **three presentation transitions**, not three auth validations. On same-owner background revalidation, mounted list top moves **191 → 230.4375 → 191 px** at 390px width even though its DOM and focus survive. Causes are split identity/library loading presentations plus delayed checking CSS and `#podcast-notice:empty{display:none}`. The reconciler also overwrote fresh `aria-busy` with the old mounted value (`false` during loading).

These synthetic transitions match the reported class of flicker; the user's exact browser/timing has not been instrumented.

## Narrow correction

- Render the same **non-private skeleton shell** in static HTML, unknown-identity checking and first library load; reconcile those exact nodes rather than clearing the surface between readiness phases.
- Remove only Podcasts' delayed checking-label animation; no new delay/minimum-duration masking.
- Retain one status line of geometry when its text becomes empty, so same-owner background checks do not move rows.
- Reconcile the newly calculated accessible busy state instead of restoring the stale value.
- Auth admission, 8-second full-read deadline, AbortController ownership/cleanup, current HTTP401 revocation, owner-change fencing and all backend code remain unchanged. No private reads occur before the synthetic identity is validated. Owner change/401 still clear old private rows. The web podcast reader has no podcast audio player; this task makes no new playback-verification claim.

## RED → GREEN evidence

`web/tests/podcast_checking_browser.py` loads the actual HTML/module graph through loopback HTTP. It observes DOM transitions, notices, primary-list/full-content mounts, shell node identity, accessible busy state, geometry, focus and scroll. All API requests are intercepted; any non-GET fails the fixture.

- **RED on retrieved live assets, Chromium + WebKit:** initial shell count 0, checking opacity 0 then 1, loading busy incorrectly false, missing shell identity preservation. Receipt `evidence/podcast-checking-flash/before.json`. Separate second RED established the background row displacement before its CSS correction.
- **GREEN: 8/8 cases**, Chromium/WebKit × 390/1280px × config-first/session-first completion order. Initial skeleton count 3, checking opacity 1 throughout, same skeleton nodes through identity/config completion, one shell→list replacement. One initial checking entry/session request. Full content and primary list each 1 mount/0 unmounts through same-owner refresh. Focus and `scrollY=320` retained; list top constant at **230.4375px mobile / 224.4375px desktop**. Owner-change and HTTP401 clearing passed in every case; zero page errors. Receipt `after.json`.
- Existing `session_hang_browser.py`: **Chromium + WebKit passed** final-source lifecycle/cold retry, unavailable `AbortSignal.timeout`, coalescing/replacement, stale finalizers, real eight-second timeout, stalled success/error bodies, and header-level HTTP401 clearing.
- Full Node suite: **272 tests, 271 pass, 1 existing skip, 0 failures**; exact-base archived suite has the same result. Baseline archive initially omitted `server/static.go`/`server/Dockerfile` required by the shipping test; adding those exact-base files corrected the harness, not product code.
- `node --check web/app.mjs`, Python compile and `git diff --check` passed.
- Representative before/after PNGs are checked in beside the JSON; imagery is real browser runtime, not a reconstruction. All 31 downloaded code-asset hashes retained in `live-assets.json`.

Reproduce (Playwright with installed Chromium/WebKit):

```sh
uv run --with playwright python web/tests/podcast_checking_browser.py
WIDTH=1280 ORDER=session-first uv run --with playwright python web/tests/podcast_checking_browser.py
uv run --with playwright python web/tests/session_hang_browser.py
node --test web/tests/*.test.mjs
```

Use `ASSET_ROOT` to run the same regression against the downloaded baseline and `EVIDENCE_DIR` to retain independent receipts. Loopback API fixtures are **not live signed-in acceptance**.

## Owned TODO / publication gates

- [x] Confirm web, fresh remote/base, current live source asset equality.
- [x] Reproduce before fix, distinguish visual states from auth calls/remounts.
- [x] Minimal correction and final-source Chromium/WebKit/state/security regressions.
- [x] Repository evidence and brief Obsidian candidate note.
- [x] Independent source review: direct reviewer inspection plus separate read-only Codex context, PASS; 49 relevant local tests passed there. Identity admission, timeout/401 and owner fences unchanged.
- [x] User explicitly authorized direct non-Portal review. Reviewer generated and inspected actual local Chromium/WebKit before/after cold, slow, library-load, populated and scrolled background-refresh screens. No Portal launch or Astra/max claim. Independent browser rerun retained shell/list identity, focus and scroll; Chromium Tab/Shift+Tab returned to the title. macOS Playwright WebKit skips links with plain Tab (also on baseline); programmatic focus retention passed. Initial harness keyboard assumption and relative-root failures retained, followed by explicit-root bounded-bootstrap rerun. No material release-blocking visual/source issues found.
- [x] Normal CI/release/deployment and exact live readback completed.

## Publication and independent readback

Published source **`5f425e25cea847f2e16628af9de4cde944398b9f`**, preserving candidate `cf8b5d961232f4b43779e81ee2a3bc64c166895a` product bytes. Fresh main was fetched before ordinary fast-forward push; no force/reset or native-worker edits. Server CI **46614559037**, build job **142528153173**, success. Immutable image **`ghcr.io/ptmt/diktat-server@sha256:5c3dfee90cee17f2c78725a78aabe7421c96d79f709938592340aa581f6ba745`** passed actual isolated-image drain, startup barrier, launch handoff and uncertain-receipt preservation gates.

Normal `deploy` used the installed exclusion guard and positive generation-matched ACK. Replacement started **2026-12-01 09:18:55 UTC**; independent HTTPS/assets verification completed **09:19:16 UTC**. **37/37 public assets** match source bytes; health **200**, history/Dictation/session **401**. Browser-Origin and synthetic invalid-session bearer translation probes remain **401**; intentionally disabled legacy no-Origin mode remains **503**. No real owner/provider call was made.

Fresh backup digests and **82 durable files across six volumes** match bytes/metadata; no serialization exception. The three expected lifecycle-record differences were excluded only by the existing reviewed runtime-record rule. Private worker, unrelated containers, mounts, environment and original **309 dirty files** were independently compared unchanged. No cap/hold changes, first-stop/bootstrap, old-writer rollback or historical restore.

Independent final-source reruns: Node **271 pass / 1 existing skip**, operator tests **48 pass**, session-hang browsers **Chromium + WebKit pass**. Actual deployed assets with all APIs intercepted passed **4 configurations** (Chromium/WebKit, mobile config-first and desktop session-first), with shell identity, one initial identity check, focus/scroll retention, owner/401 clearing and no page errors. Runtime screenshots were inspected directly. This proves live static-asset behavior with synthetic identity/library, not real signed-in production data or physical Safari.

Private receipts: `/Users/tinyserve/Projects/KeineMagie-web-flash-release-receipts/`, especially `publication-verified.json`, `preservation-summary.json`, `auth-route-probes.json`, `live-mobile/transitions.json`, `live-desktop/transitions.json`, and `deploy-live/20261201T091846-6f6c5810302b/verified.json`. Sanitized publication receipt: `evidence/podcast-checking-flash/publication.json`. The current release checkout is temporarily retained for parent verification; native KM001 remains independently owned. **No Apple upload was dispatched for this web-only release.**

Original checkout still reports 309 expanded dirty entries at `df309d46d8760c61442220d10aac78049fe5e59c`; this task made no writes there. KM001 is excluded and remains pending independently. No native upload, credential-store access, spending-limit/hold changes, auth shortcut or legacy no-Origin 503 change.
