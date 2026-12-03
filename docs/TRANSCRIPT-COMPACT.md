# KM-TRANSCRIPT-COMPACT

**Published and verified December 3, 2026.** Approved candidate `8c9b194f0e857e33516419ad02d56738e598b52e` was normally merged without product edits into `460cd9b238c09fa14e611af6af55e8dbc8bec13a`; server CI `47097877639` and normal positive-ACK deployment passed. See [publication receipt and limits](TRANSCRIPT-COMPACT-PUBLICATION.md). The implementation-stage account below is historical; its statements that review/merge/deployment had not occurred describe that earlier stage, not current status.

Candidate based on `addc0d758b1fc9e1901ec71de1ced85534f8c43e` (lazy bootstrap fix). Web only; no backend/native changes, migration, deletion, deployment or merge. Parent TODO left untouched. Distinct post-push review belongs to the caller and has **not** been performed here.

## Semantics traced before editing

- **Star / “Mark fragment”** are the **same existing action**, not different entities. `episode-view.mjs` uses `PUT /v1/learning/episodes/{job}/passages/{originalSegmentIndex}` with `{favorite:boolean}`, followed by `GET /v1/podcasts/{job}`. `learning_passages.go` stores owner-scoped `learningData.Passages` entries `{job_id,segment_id,quote}`; quote is the full original segment text. Coverage returns `favorite_segment_ids` and counts original marked segments, not adjacent groups. Existing passage groups/Coach source links remain unchanged. Translation/timestamps remain on the original job, not rewritten into the passage record.
- **Save quote** uses `POST /v1/learning/vocabulary`. The existing form saves an exact source term/expression, `kind` word/idiom, full segment quote, original job/segment IDs, favorite/status and notes. Server validation resolves source timestamps and keeps independent vocabulary history. Vocabulary `favorite` is separate from passage marks. It is not a generic whole-fragment bookmark or a new free-form annotation system.
- **Citations** validate exact quotes and navigate to original transcript IDs; they are source links, not either save action. **Mark transcript studied** is one episode-level `PUT .../studied` receipt; it is deliberately retained and is unrelated to repeated fragment controls.
- Source references: `web/episode-view.mjs`, `web/episode-i18n.mjs`, `server/learning.go`, `server/learning_vocabulary.go`, `server/learning_passages.go`, and `web/coach.mjs` source links. These server files are unchanged.

## Implementation

Timestamp and the existing passage action share a compact header. The action renders ☆/★ with its existing localized accessible name, pressed state and a stable focus ID using the existing owner/view-fenced focus helper. The same quote `<details>`/form remains behind a 44px ellipsis disclosure, with localized name/title; no extra menu system or endpoint. Original text precedes translation in DOM order. Both remain 18px in the existing font, with translation secondary through existing theme tokens. Both text gaps are 4px; star/disclosure targets remain 44×44px. A narrowly scoped wrapping header rule keeps episode account controls reachable at extreme zoom widths.

No menu-open request, inference action, optimistic data rewrite or new store. Save continues to disable while pending, coalescing double activation, then reads existing coverage. Failed writes leave the previous saved state. No changes to app/bootstrap/core/lazy optional modules. No production stores or original 655/309 hash inventories were accessed; no claim to have rehashed inaccessible/private stores. No credentials, native tools, paid AI calls or other worktrees were used.

No AGENTS/CLAUDE or unslop chart was present in this worktree or its Projects parent. Read the exact parent TODO record and local codex, TDD, unslop, design-review, web-product-design and interface-writing guidance. No new unrelated chart/docs/TODO entries.

## TDD and verification

Evidence root: `docs/evidence/transcript-compact/`. Failures remain alongside successful runs.

- `layout-red.log`: unchanged source failed because the whole-passage action rendered repeated text, not a star. Production edit followed this RED.
- Initial GREEN attempts exposed 200% timestamp wrapping and overflow (`layout-green.log`, `layout-green-fixed.log`, `zoom-diagnostic.log`, `layout-final.log`); captures retained. Initial CSS zoom does not adapt responsive media queries like browser zoom. Final harness uses halved CSS viewports/doubled pixel density, explicitly a browser-zoom **emulation**. Matching base captures were rerun with the same method. The real narrow-header overflow is fixed without hiding controls.
- `focus-red.log`: keyboard save lost focus after disabling/readback. GREEN uses the existing stable-ID focus restoration. Initial cross-engine fixture-state reuse failed (`focus-green.log`); resetting synthetic coverage per engine fixed the harness (`focus-green-isolated.log`).
- `locale-red.log`: expanded quote disclosure retained its previous accessible name after locale change. Minimal localization patch; `actions-final.log` passes both engines, including preserved draft/selection.
- `time-gap-red.log`: timestamp/source gap exceeded the requested compact 5px bound. Final CSS makes it 4px. `layout-verified.log`: **32/32** layouts pass, Chromium/WebKit × 375/768/1280/1920 physical widths × light/dark × 100%/200% emulation. Full-page and full viewport PNGs retained.
- `actions-verified.log`: Chromium Tab traversal passed; cached macOS WebKit plain Tab skipped the star. `keyboard-probe.json` records actual base/candidate Tab and Option+Tab results. WebKit Option+Tab reaches the star; the final suite uses this platform traversal without changing app tabindex or suppressing failures.
- `actions-complete.log`: held-readback check failed with its initial fixed 100ms observation. Replaced that sleep with a bounded wait for the **observed** request, preserving every disabled/pressed/count assertion. `actions-observed.log` and `actions-observed/results.json`: **both engines PASS**. Tests cover Tab/Option+Tab, Shift traversal, visible focus, Enter/Space, localized names/pressed state, slow PUT and slow GET/readback, no focus stealing, failure rollback/retry, double-click (one PUT), stable counts, existing mark/reload, vocabulary save/readback/reload, full-data translation search and source citation at original segment 2012, citation return focus, owner replacement/logout and late-save fences. RAF samples retain all 100 mounted rows, exact first-row source text and DOM identity, no checking state and **0px** row-position drift. Neither save path starts analysis/inference. Both request guards block non-loopback HTTP.
- Existing `episode_tabs_owner_browser.py` and `episode_navigation_browser.py`: PASS (`existing-owner.log`, `existing-navigation.log`). The latter accidentally wrote four PNGs to its pre-existing hard-coded scratch destination `/Users/tinyserve/.hermes/cache/scratch/episode-navigation-evidence/` before this was caught. No attempt to overwrite/restore unrelated evidence afterward. All new harness outputs are task-local.
- `node-focused-verified.log`: **11 pass**. `node-full-verified.log`: **282 pass / 1 existing skip / 0 fail**, all `web/tests/*.test.mjs`. Final production JS syntax and `git diff --check` pass.
- `unslop-verified.json`: changed production frontend only, **2 files scanned, zero findings**, no skipped/unreadable files.
- Optional existing `session_static_module_browser.py` rerun stalled before emitting any phase receipt. Stopped only its identified task-owned PID 28269 through supported approval; exit **143**, not a pass (`lazy-bootstrap.log` has no phase output). Lazy bootstrap product files are byte-identical to base and relevant Node tests pass. No full-browser bootstrap revalidation is claimed.
- Initial loopback bind and process-list sandbox denials were handled through supported approval, with no alternate executor or sandbox bypass.

## Screenshots and geometry

Exact matching base: `baseline-matched/baseline-readable-{chromium,webkit}-{375,768,1280,1920}-{light,dark}-{1,2}x.png`; final: `layout-verified/layout-{engine}-{width}-{theme}-{zoom}x.png`. `-viewport.png` companions show complete viewport captures; unsuffixed files are full-page. Earlier baseline images remain preserved. Russian expanded-quote captures: `actions-observed/{chromium,webkit}-ru-quote[-viewport].png`.

`comparison-verified.json` contains all 32 comparisons in CSS pixels. Both engines match these representative light measurements:

| Physical width / zoom | Before row | After row | Reduction |
| --- | ---: | ---: | ---: |
| 375 / 100% | 296.98 | 187.75 | 36.8% |
| 1280 / 100% | 237.61 | 128.38 | 46.0% |
| 375 / 200% | 445.42 | 336.19 | 24.5% |

Timestamp/source and source/translation gaps both change **8→4px**. DOM measurements verify full source/translation strings and unchanged 18px computed font sizes. Representative real baseline/final mobile light, zoom dark and desktop dark captures were inspected using the image tool before longer suites; expanded quote captures were inspected separately.

## Reproduction and limits

Matching cached Playwright Python used: `/Users/tinyserve/.cache/uv/archive-v0/QY_ucUdmk76F1Y6h/bin/python` (`PYTHONDONTWRITEBYTECODE=1`). Browser commands require supported loopback/process approval in this sandbox.

```sh
MODE=layout BROWSERS=chromium,webkit EVIDENCE_DIR=docs/evidence/transcript-compact/layout-verified PYTHONDONTWRITEBYTECODE=1 /Users/tinyserve/.cache/uv/archive-v0/QY_ucUdmk76F1Y6h/bin/python web/tests/transcript_compact_browser.py
BROWSERS=chromium,webkit EVIDENCE_DIR=docs/evidence/transcript-compact/actions-observed PYTHONDONTWRITEBYTECODE=1 /Users/tinyserve/.cache/uv/archive-v0/QY_ucUdmk76F1Y6h/bin/python web/tests/transcript_compact_actions_browser.py
node --test web/tests/episode.test.mjs web/tests/episode-summary.test.mjs web/tests/podcast-study.test.mjs
node --test web/tests/*.test.mjs
node /Users/tinyserve/.hermes/skills/creative/unslop-anything/scripts/detect.js web/episode-view.mjs web/episode.css --platform web --json
```

Synthetic HTTP fixtures retain saves across browser reloads in memory; this is not a new disk-persistence/backend acceptance claim. Browser zoom is emulated, not a physical Safari zoom command. No physical device, screen-reader audio, real account, production data or live paid service was tested. The unrelated legacy scratch-write mistake and incomplete optional bootstrap rerun remain limitations. No independent review, deployment or merge is claimed.
