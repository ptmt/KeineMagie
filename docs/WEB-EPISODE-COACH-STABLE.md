# Isolated web episode / Coach candidate — 2026-12-07

Base: `a5d74cb842af1a06c0ae690d61d463611b8b4c1f`. Branch: `candidate/web-episode-stable-20261207`.
The [machine-readable receipt](WEB-EPISODE-COACH-STABLE-RECEIPT.json) contains the changed-file list, exact measured asset hashes, timings, and limits. Detailed local receipts/screenshots remain in `.scratch/episode-stable/`; they are not committed. `codex-final.txt` is a separate, concise publication receipt.

## Implementation and observed causes

The actual stack is native browser ES modules, dynamic `import()`, and imperative DOM reconciliation: `index.html` loads `bootstrap.js`, styles, and `app.mjs`; `app.mjs` statically imports `core.mjs`/`i18n.mjs`, then lazily imports the episode and Coach graphs. There is no package manifest or React/Suspense boundary in `web/`.

**Episode:** the deep-link route previously serialized identity → reader graph → episode GET. The reader graph is now prefetched as public local code, while the independent episode GET starts after the cookie session has supplied a validated owner and CSRF token. The resolved job is passed into library activation, avoiding its redundant detail GET. Library/history/provider/learning context cannot gate the full detail or selected source. Metadata-only library rows do not become false empty transcripts.

A public template appears before modules/identity, including on legacy SPA job routes. It contains no title, transcript, account data, or persistent private cache. Existing validated same-owner readers remain mounted during revalidation; replacement identity and 401 purge private panels. GET/body/module reads have eight-second deadlines and explicit read-only recovery, including transports ignoring abort. Mutation deadlines/retry semantics remain unchanged. Compatibility fallbacks let new readers/controllers use a cached old core without missing-export failures.

The shared grid uses an 80px cover plus 16px gap on desktop, 56px plus 12px on mobile, a 24px wrapping title, a 4px metadata/tab gap, 44px tabs, and a 16px content gutter. Tab label/underline padding is intentionally 12px. Loading notices remain accessible without adding a second visual loading surface. Keyed panel alignment prevents a background error paragraph from replacing mounted inputs/selections. Transcript membership/search-all, original groups, exact UTF16 ranges, citations, star state, and mounted panels are preserved.

**Coach:** bootstrap's catalog calls Coach `Тренер` in Russian and `Entrenador` in Spanish; the old lazy controller hardcoded `Coach`. It now uses the same catalog, and the shell also binds cached old controller headings. The existing public header/thread/composer nodes are reused. The available-height layout and reserved thread-end gutter prevent module arrival or exercise chips from moving the input. Skeleton geometry is static rather than shimmering. Same-owner refresh keeps drafts, focus and scroll. History reads have bounded recovery; failed history cannot admit an entry. Repeated same-day visibility/readiness changes no longer add daily-entry POSTs; the server remains the authoritative daily admission boundary. No new generation trigger was introduced.

Saved learner answers and ordinary messages now both compute to 15px system sans. The exercise remains ~17.7px serif, and original quotations retain serif. A quiet CSS `border-inline-start` marks the exercise/quote, without changing source text. The permanent source link/descriptor moved into a keyboard-accessible ellipsis disclosure, under the same reveal/assistance rules. Opening it makes no request; explicit activation preserves the exact existing source destination. Historical `More` and model prose remain literal.

## Comparable local timings

These are **single synthetic local runs**, not real-user latency or statistical benchmarks. The same 1,848-segment fixture and delays were used for exact archived base and candidate: identity 400ms, reader module 600ms, episode body 500ms. The library fixture returns metadata only. Instrumentation is installed before modules, and times below subtract `PerformanceNavigationTiming.responseStart` (navigation commit). Raw JSON includes request starts/counts, resource timings, FCP, DOM observations, animation-frame observations, warm state, and asset SHA256s.

| Route / engine | Base header + transcript DOM | Candidate | Cold episode GETs |
| --- | ---: | ---: | ---: |
| Deep link / Chromium | 1622.6ms | 998.8ms | 2 → 1 |
| Deep link / WebKit | 1676.0ms | 1001.0ms | 2 → 1 |
| SPA job / Chromium | 1119.2ms | 970.0ms | 2 → 2 |
| SPA job / WebKit | 1169.0ms | 995.0ms | 2 → 2 |

Deep-link cold API GET count is 11 → 10; SPA is 11 → 11. The SPA improvement is smaller because its existing independent detail work already overlapped some loading. Both engines retained the exact same warm header/input nodes and draft/selection while identity was held, and retained them after revalidation. Initial public FCP stays early; this change improves private-content readiness and shell stability, not an asserted universal FCP reduction.

An initial real-browser baseline was captured and visually inspected before implementation (`baseline/`, initial header ~1.71–1.75s). The comparable table above uses the later source-pinned archived base with the final identical metadata-only benchmark fixture (`pinned-base-*` versus `release-*`). Candidate asset-set SHA256: `2b5de69b632f921c251b9168a7424dd33cbd23f1474255c47714a191e4d54bb9`.

Coach's before/after receipts are separate: `coach-baseline2/`, `coach-release/`, `coach-source-matrix3/`, and `coach-lifecycle4/`. The public-to-mounted composer shifted 15px on the base at 1024px; it stays at the same position/72px height on the candidate. At 390px, held locale/module/identity/history and exercise arrival also preserve its position. The styled Russian heading remains `Тренер`; the earlier unstyled prepaint DOM mutation is not reported as a painted title.

## RED → GREEN receipts

Each vertical behavior was exercised failing before its fix. Local logs preserve the failures rather than overwriting them.

| Behavior | RED receipt | GREEN coverage |
| --- | --- | --- |
| Episode full-read deadline, abort/late completion, stalled 401 body | `deadline-red.log` | Node deadline tests; `recovery.log` (eight browser cases) |
| Public shell | `shell-red/`, `spa-shell-red.log` | deep and SPA held lifecycle suites; cold traces |
| Parallel critical path | `speed-red.log` | source-pinned `release-deep/` |
| Compact metadata/tab gap | `layout-red.log` | `header-final/` |
| Selected distant transcript independent of learning reads | `lifecycle-red.log` | deep/SPA held lifecycle suites |
| Warm draft after background errors | `lifecycle-debug2.log` | keyed-node lifecycle checks in both engines |
| Coach answer font / localized shell / source menu | `coach-font-red.log`, `coach-startup-red.log`, `coach-menu-red.log` | `coach-release/`, source matrix |
| Coach repeated daily admission | `coach-admission-red.log` | mounted Node regression; synthetic browser ledgers |
| Coach history/module deadlines | `coach-read-red.log`, `coach-module-red.log` | Node read test; module recovery and held lifecycle |
| Cached old core export compatibility | `core-compat-red.log` | episode and Coach mixed-asset suites |

## Verification

- Node: **322 passed, 0 failed, 1 skipped**, 323 tests. The skip is the opt-in live Go translation-profile wire fixture, not an episode/Coach failure. Syntax checks and `git diff --check` passed.
- Final episode header matrix: **194 passed**, Chromium + WebKit; 320/375/1440px and 200% reflow emulation; English/German/Russian long titles; failed/queued/translating/completed; light/dark; delayed/broken covers; 44px targets; menu hit testing; keyboard tabs; no document overflow. Actual final desktop/mobile/header and reflow screenshots were inspected.
- Source menu: **160 passed**, both engines × four source families × five locales × 320/1280px × light/dark. Bounds/hit tests, 44px controls, Escape/outside click/focus return, serif/sans computed fonts, no menu-open requests, eight exact one-GET explicit navigation actions.
- Actual Go-handler synthetic original navigation: all four families in **both engines**, **zero provider calls** (`balanced-chromium/`, `balanced-webkit/`).
- Passed existing browser regressions: tabs/AX/history/search; three-step authorized analysis lifecycle in both engines; owner isolation; navigation/profile/readback; 20-case locale/width review; UTF16 occurrence/group selection and stale-source fencing in both engines; summary admission/recovery in both engines; session hangs and held optional graphs in both engines; Coach menu, and four light/dark desktop/mobile keyboard/composer variants per engine.
- Candidate/base compatibility: five episode asset combinations + reader failure per engine; eight Coach combinations per engine. New HTML/old controller and old HTML/new controller remain usable.
- New held lifecycle suites: module/session/catalog/history held separately, full-body timeout, retry, late completion ignoring abort, same-owner preservation, replacement owner, 401 before held module completion, distant segment 1800 with at most 200 mounted constituents, and no added POSTs from readiness/localization/recovery.

Some inherited browser fixtures needed corrections to exercise current behavior: the source-star fixture needs an actual writable synthetic unit; grouped selections require reselecting one constituent after clearing; source controls are siblings of source spans; empty transcripts cannot authorize summary generation; current Coach has camera/photo menu commands and a single answer/discussion composer. Assertions were adjusted to those existing contracts, with actual regressions retained.

Two untouched historical suites still fail on **both exact base and candidate**: `episode_browser.py` assumes 100 ungrouped rows; `coach_presentation_browser.py` waits for an obsolete `Awaiting answer` label. They are **not counted as passing** (`base-episode.log`, `base-coach-presentation.log`). New/current grouped-source, source-navigation, history/draft and keyboard checks supply the affected coverage.

## Reproduction, scope and publication

Use the existing Python Playwright environment (here `/private/tmp/km-balanced-uv/archive-v0/7gjpISjulpnBTZ9u/bin/python`) and installed Chromium/WebKit. All test APIs/accounts/model replies are synthetic. New tests require `EVIDENCE_DIR` under a scratch directory; `episode_stable_browser.py` accepts `MODE=baseline|shell|speed|layout|context-error` and `ENTRY=deep|spa`. `coach_stable_browser.py` defaults to all font/shell/menu checks; `MODE=module` adds the eight-second module timeout. `PW_TEST_SCREENSHOT_NO_FONTS_READY=1` is used for pre-load WebKit captures because a deliberately held module delays its font-ready barrier; there are no web fonts in this fixture.

Native browser UI zoom and text-only zoom were **not executed**. The existing 200% matrix explicitly emulates 1280→640 CSS-pixel reflow; it is not device scale or a claimed native browser zoom test. No spoken screen-reader session, real owner/provider performance, paid API, deploy, upload, native/SDK change, or main integration was performed.

Only this worktree's web source/tests and these two documentation files are candidates for the commit. The original dirty checkout, task brief, scope-update file, final-output file, and generated screenshots/logs are excluded. Both repository workflows were inspected: pushes are restricted to `main`; a normal push to this candidate branch does not trigger image publication or TestFlight. No PR or workflow dispatch is part of this task. Remote exact-SHA readback is recorded separately after the ordinary candidate push. **The parent's distinct post-push independent review remains pending.**

## Correction after review of `52c8739` (2026-12-07)

The preceding verification describes the earlier candidate, not an unconditional release approval. Its post-push review found a detail-first SPA race: a full job removed the public shell before `episode-view.mjs` was available. A module deadline then left no explicit recovery. The correction keeps the same public shell until both full detail and the reader are available, records module failure separately from library failure, and retries the module without repeating the detail GET. Completion handlers are shared per owner/route; expired completions cannot mount, and replacement identity clears the prior failure. Canonicalizing a legacy job URL preserves the resolved job operation instead of starting another permalink read.

The unmodified starting app failed actual Chromium and WebKit shell and deadline assertions. The correction's browser tests cover both completion orders, an indefinitely held module, late release, failed module/body, body timeout, double-click retry, route-away, owner replacement, 401 and independently failed SPA library/feed context. Final runs, hashes, screenshots and exact tested/pushed SHA are recorded separately at `.scratch/episode-stable/correction-resumed/receipt.json`; historical failure logs remain intact. Native 200% zoom remains unverified.

Compatibility investigation distinguishes three boundaries. A static core held before app evaluation leaves only the public shell and cannot start the app's identity timer. A stalled session body after evaluation reaches bounded recovery and cannot admit a late identity. WebKit may reuse an evaluated core module across same-page navigations without re-entering the fixture route; the timing matrix verifies the evaluated exports and explicitly records whether a requested delay actually ran.

A fresh Coach compatibility diagnostic captured `net::ERR_CONNECTION_RESET` on `coach-presentation.mjs`, followed by the expected optional-module retry. This is a local fixture transport failure, not evidence of an incompatible export. Compatibility fixtures now fulfill the complete pinned public static graph through Playwright, alongside their existing archived-module overrides, so unrelated loopback dependency failures cannot masquerade as version skew. Synthetic API requests still cross the HTTP boundary; deliberate asset holds/failures and real browser module evaluation remain tested. This changes test transport only and does not change application retry semantics.

The two historical Chromium episode bootstrap hangs have no retained boundary trace sufficient to prove their exact cause. Passing a controlled matrix does not erase those failures or establish that the observed connection reset caused them. They remain a review gate, alongside the parent's **new independent review on the exact pushed correction SHA**, before main integration or publication. No deployment, main push or canonical activation is authorized by this correction.


## Final limited correction of `f09a677` (2026-12-07)

Independent review demonstrated a pre-existing public bootstrap gap: failure of a mandatory static import such as `profile-sync.mjs` prevents `app.mjs` evaluation, so its session deadline never starts. This also affects the base. The two retained historical Chromium hangs remain causally unresolved; this demonstration does not prove their cause.

`bootstrap.js` now owns a ten-second public watchdog outside the app dependency graph. It shows a localized alert and keyboard-accessible explicit page reload, with no automatic reload or private data access. The app optionally acknowledges handoff after queuing the bounded session read. Handoff clears the watchdog and removes any public recovery notice, including when a held module arrives late. A cached older app can instead hand off through its settled identity/error header marker; the existing eight-second session deadline remains responsible for stalled reads. A cached older bootstrap also works with the new app's optional acknowledgement. The CSP and owner fences are unchanged.

The ordering fixture now supplies the same owner-specific title in list and detail. Its owner replacement case deliberately releases the replacement list after detail and awaits the settled library render before asserting isolation. Both engines failed with the original generic list title before this fixture correction; no production ownership logic was weakened.

Fresh RED/GREEN artifacts, commands, exact source hashes, browser results and screenshots are recorded separately in `.scratch/episode-stable/final-correction-resumed/receipt.json`. The prior `final-correction/receipt.json` DNS blocker is retained. The resume uses the parent's remote receipt for the starting refs, explicitly distinguished from local remote verification. Native browser zoom remains unverified, and a distinct independent review of the exact published correction SHA remains pending. Earlier timing tables are historical measurements of their recorded bytes, not new performance measurements of this correction.

Final completion evidence is in `.scratch/episode-stable/final-correction-finish/finish-receipt.json`: the exact approved bootstrap command completed 34/34 cases with test-only `PW_TEST_SCREENSHOT_NO_FONTS_READY=1`; recovery is asserted before capture and late-ready capture follows removal of every visible alert. Fresh header 194/194 and source-menu 160/160 matrices passed. Source-matched earlier runs supply Node 322 passed/1 skipped, ordering 18/18, mixed-version 32/32 and affected recovery/lifecycle coverage. All prior failure logs and blocker receipts remain preserved. Publication status and the final commit SHA are recorded separately; the parent’s new distinct exact-SHA post-push review is still mandatory.
