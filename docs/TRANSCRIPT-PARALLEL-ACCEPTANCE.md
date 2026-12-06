# Web transcript parallel reading candidate — 2026-12-05

> User correction, 6 December 2026: the presentation-only groups described below did not satisfy pre-translation sentence units or one atomic block star. That historical acceptance is retained as history. The separate backend/web candidate and native contract are documented in [Canonical transcript](CANONICAL-TRANSCRIPT.md); it requires its own independent review and is not deployed.

> Historical candidate-stage evidence below. Superseded for release status on 6 December 2026: integrated `7e51acf` independently APPROVED, main fast-forwarded and web/backend deployed. See [verified publication](COACH-PHOTO-TRANSCRIPT-PUBLICATION.md). Native installation/upload and the pre-existing star readback recovery gap remain separate. Earlier pending-review/no-deployment statements describe the writer stage, not current live state.

Branch `candidate/transcript-parallel-20261205`, isolated worktree based on `9dd506dc9bd485425cdaba15ad6c0994d4ebeddf`. Fresh origin/main fetch near finish still returned that exact SHA; no incoming commits or overlaps. This is a candidate, not a main merge or deployment. The parent must independently review the exact pushed SHA before integration. No subagent review is claimed.

Read README, PRODUCT, WEB, WEB-UI, WEB-PODCASTS, the compact-transcript acceptance/publication records and the relevant source/tests first. No AGENTS.md was found in the worktree or its scratch parent. All edits, synthetic APIs and evidence are inside this isolated scratch worktree. The original repository working files, Obsidian, native and backend source were not edited. Shared Git fetch/commit/push metadata uses supported approval controls. No production/private content writes, real account login, inference, upload or deployment occurred.

The initial `b7a7898` candidate was **NOT APPROVED** by the independent review. This worktree repairs its four functional findings and lifecycle coverage gap. A **new distinct review of the exact newly pushed SHA remains required** before main integration. No release approval is claimed.

## Reading behavior

The synthetic before screenshot was captured from the unchanged actual app before implementation and visually inspected. It reproduced four 3-second clauses with stacked translation and individual ellipsis/star controls. The new actual runtime renders clauses 0/1 as **0:30–0:36**, and clauses 2/3 as **0:36–0:42**. Original is left and matching translation is right at 768 and 1280 CSS px. Below 600 CSS px, one column retains readable 18px text: tested at 320/375 and 160/187 CSS px under 200% reflow emulation. No repeated visible column headings; column language names are accessible groups. Controls remain at least 44px.

`transcriptParagraphs` in existing `episode.mjs` groups neighboring immutable original segments. It ends a paragraph at sentence punctuation, including closing quotation marks; common German abbreviations and initials do not end one, nor do commas. Joining requires complete source/translation, valid timestamps, a gap <=1.5s, overlap <=0.25s, stable speaker and language fields, at most six segments, <=24s, and <=680 combined source/translation UTF16 units including inserted separators. A single already-large original segment remains indivisible. Missing text/translation, invalid timing and changed speaker/language isolate segments. This deterministic heuristic is not linguistic parsing or generated rewriting.

Both columns contain exact original strings in constituent spans with one added space separator. Each original source span keeps `episode-segment-{originalIndex}`; each translation keeps the same `data-segment` mapping despite different string lengths. No IDs, stored text, translations, timestamps or citation offsets are changed. Group timestamps are the first-to-last rendered constituent; time jumps/citations still focus the exact original anchor. Original-segment pagination remains 100 initially, +100 per explicit More and a 100-segment distant chunk for citations/time jumps. Search mounts every constituent match chunk, replacing the prior search-only chunks on navigation. Boundary probes at 99/100 and 1999/2000 render 200/300 originals rather than all 2113. Back/Forward restores all match chunks; group IDs use the full immutable group’s first index even when rendered membership is clipped. New modules were avoided: existing `episode.mjs`, `episode-view.mjs`, `episode-i18n.mjs`, and `episode.css` are already in `server/static.go` and Docker COPY. Backend/Go code is unchanged; Go tests were not run.

## Stars, vocabulary and selection

Traced `server/learning_passages.go` and `learning_passage_groups.go` before implementation. Each mark is one `PUT .../passages/{originalIndex}` followed by coverage readback. The server separately derives saved adjacent groups and counts original segments. Presentation groups never become save entities. Every constituent retains an always-reachable quiet timestamp/star/ellipsis control under its paragraph; mixed ☆/★ states stay distinguishable. There is no bulk PUT, optimistic count change or invented multi-request transaction. Vocabulary stays on its separate POST route, with full exact original segment quote and source ID.

DOM Range provenance is measured from the selected node to its original span, using UTF16 offsets across search `<mark>` nodes. The second `Echo` after `😀` resolves to [8,12), not the first text match. Both columns return an explicit field, original segment index and exact local UTF16 range, including duplicate words, combining characters, search marks and ZWJ emoji. Captured terms retain their offsets and are read-only until the explicit clear action. A selection crossing original segments is explicitly unsupported by the existing single-segment vocabulary endpoint: the form explains the boundary, disables saving, and guards submission itself. Collapsing the DOM range, typing a source word, or closing/reopening does not clear selection intent. The visible “Clear selection and enter a source word” action resets it. Open stale forms react to new cross-segment selection and submission independently rechecks it.

**Translation limitation:** inspected `server/learning_vocabulary.go`: quote must occur exactly in the source segment, term must occur within that quote, and the saved language is the job’s source language. There is no selected-side or offset contract. Translation-origin selection is captured locally, displayed read-only, and blocked from saving even if its text also happens to occur in the source. The UI shows the exact original context and explains that word correspondence is unavailable. It never guesses a German term or posts Russian selected text as German vocabulary. Server files remain unchanged.

**Persistence limit:** the existing vocabulary API has no character-offset field. The form says it saves the word with the original segment as context and does not store character positions. Exact occurrence offsets are local UI provenance only; there is no claim of persisted repeated-occurrence identity. No schema/API/migration was added.

Coverage-only refresh retains mounted panels, source nodes, body selection, quote drafts/input selection and focus. Changed source data invalidates old quote closures, analysis and pending view responses, and performs only fresh GETs. Request coalescing keys include the view/source epoch so an old pending GET cannot be reused as a fresh source read. Existing owner and logout fences remain. Loading, resizing and tab switching do not start generation.

Native comparison: `native/App/EpisodeReaderView.swift` still iterates original segments in a List, stacks source above translation and offers original per-segment swipe/context-menu passage controls. **Native is unchanged**, including its existing window and source IDs.

## Verification and retained failures

Committed log copies normalize trailing whitespace only; untouched raw logs remain in the local evidence directory. Committed evidence: [evidence/transcript-parallel](evidence/transcript-parallel/sha256.json). Full raw screenshots, fixtures and intermediate captures remain locally at `evidence/transcript-parallel/` in this scratch worktree. No external evidence destination was overwritten. Representative images were inspected directly before long suites and again after implementation.

| Check | Actual result |
| --- | --- |
| Complete `node --test web/tests/*.test.mjs` | **310 passed, 1 existing skip, 0 failed** (311 tests) |
| New algorithm/search tests within that suite | **9 passed**: grouping/abbreviations/bounds, independent timing/speaker/language/missing-data fences, immutable Unicode, full-data phrases, canonical offsets, overlapping phrases, accent-sensitive canonical bounds |
| Standard actual-app layout | **32/32**, Chromium/WebKit × 320/375/768/1280 × light/dark × 1x/2x |
| Long German/Russian layout | **32/32**, same matrix; no page overflow |
| Header matrix | **194/194**, Chromium/WebKit, long en/de/ru titles and four job states; keyboard Menu/Delete hit tests, Escape/focus, cover delay/breakage, no deletion |
| Existing save/actions, adapted structural selectors | **2 engines pass** for the grouped fixture during this repair (original fixture passed in initial implementation); 7 PUT attempts per engine, single original index each, delay/readback, failure/retry, mixed stars, separate vocabulary save/reload, exact citation/search at segment 2012, owner/logout fences |
| Selection/search/source-version | **2 engines pass**; actual full-data phrase across 2011/2012 with <=200 mounted originals, repeated Unicode occurrence, blocked cross-edge submission, explicit clearing, body selection, source replacement, late PUT and pending GET fences |
| Current pipeline regression | **2 engines pass**; two synthetic authorized POST steps, inactive-panel progress, mounted draft/focus/selection through coverage refresh, completion, no tab restart |
| Prior navigation (not rerun in repair) | PASS: history, search, distant chunk, citation return, time target, profile and four widths; 33 requests, zero page errors |
| Prior true tabs (not rerun in repair) | PASS: keyboard/history/citations, 10 locale/width cases, mounted panels, 2113-segment full search, zero AI POSTs |
| Existing owner suite | PASS: synchronous purge on identity/logout, late response fenced |
| Syntax / whitespace | JS checks and `git diff --check` pass |

Strict vertical TDD logs preserve executed RED before the relevant implementation and GREEN afterward: grouping, layout, cross-edge search, exact selection, source-save readback fence, highlighted-body-selection retention, cross-edge form retry, edited-range invalidation, stale rendered analysis, pending-read coalescing fence, and unsupported-submit guard. Early green attempts that exposed missing German closing quotes and 160px overflow are retained. The final selection suite is `selection-verified.log`; Node is `node-verified-final.log`; layout is `layout-verified.log`; grouped save is `actions-final.log`; progress is `progress-final.log`.

Harness corrections are recorded rather than hidden: the header harness initially asserted before the lazy artwork request arrived; a bounded wait now observes the actual request without changing its assertions. The isolated body-selection test now explicitly opens its transcript panel before selecting visible text. The new pipeline fixture initially returned its initial analysis again on GET after completion; it now maintains synthetic saved steps for readback.

The historical lifecycle harness now uses current Recommendations controls and numeric saved-step progress. Fresh Chromium and WebKit runs cover internal Back during held generation, saved 1/3 checkpoint visibility, retained query/time/quote draft/input selection, completion with exactly three synthetic POSTs, route leave cancellation after one POST, return without silent resume, explicit restart followed by logout while a request is held, and no third POST after logout. No provider requests occur. Its earlier retired-selector failures remain as historical evidence.

## Blocker repair evidence (untracked)

Root: `evidence/transcript-parallel/repair/`. Earlier independent review evidence is preserved unchanged under `postpush-independent/`.

| Vertical test | RED before production change | GREEN |
| --- | --- | --- |
| NFC/NFD and overlapping search | `search-red.txt` | `search-green.txt` |
| Boundary mounting and highlight union, both engines | `search-browser-red.txt` | `search-browser-green.txt` |
| Exact uncomposed-mark bounds and accent preservation | `canonical-bounds-red.txt` | `canonical-bounds-green.txt` |
| Both-language capture, stale/cross-segment form guard | `intent-red.txt`, `intent-red/results.json` | `intent-final.txt`, `intent-final/results.json` |
| Complete match restoration on Back | `history-red.txt` | `history-green.txt` (also exact 100/200/300 prefix membership) |
| Mounted group/constituent identity on expansion | `stable-member-red.txt` | `search-final.txt` |
| Current numeric checkpoint progress | `lifecycle-red.txt` | `lifecycle-final.txt` |

Search normalizes an ephemeral NFC buffer and maps each normalized code point’s decomposed constituents to ORIGINAL UTF16 bounds. Persisted text is never normalized. `Echo Echo Echo` / `Echo Echo` retains offsets 0 and 5, count and navigation; highlights merge coverage. Tests preserve accent distinctions and exact uncomposed-mark bounds. Grouping fences now first assert an unfenced join, then vary only the fence under test.

Final verification logs: `node-final.txt`, `layout-final.txt` (32 cases), `layout-long-final.txt` (32), `header.txt` (194), `actions-final.txt`, `selection-final.txt`, `owner.txt`, `progress.txt`, `intent-final.txt`, `history-green.txt`, `search-final.txt`, `lifecycle-final.txt`. Both browser engines pass every listed browser suite. The actions harness now targets the submit button explicitly because forms also contain the explicit clear control; no acceptance assertion was removed.

Inspected fresh screenshots: `layout/after-chromium-1280-light-1x.png`, `layout-final/after-webkit-768-dark-1x.png`, `layout-long-final/after-webkit-375-light-1x.png`, `header/webkit-320-en-failed-light-original-repro-overflow.png`, `lifecycle-green/webkit-running.png`, and `intent-final/intent-webkit.png`. An initial WebKit long capture caught the real 200ms page fade-in; final layout harness waits for computed opacity 1 and both complete 32-case matrices were rerun. Earlier captures and harness failures remain preserved. A stable-node probe initially navigated through a different chunk and unmounted its target; `search-anchor-invalid.txt` retains that invalid identity expectation. The corrected probe then exposed a real sibling-insertion replacement (`stable-member-red.txt`). Transcript-only prealignment now preserves keyed mounted paragraphs and both-column constituents when earlier siblings are inserted; the final probe checks stable anchor and DOM identity.


The final post-identity-fix rerun is under `repair/verified/`: `matrix-results.json` records both 32-case layouts, `header-results.json` records the 194-case header suite, and `regressions-results.json` records search, intent, selection/source fences, owner, progress, lifecycle and grouped actions. Each entry has exit code 0; each suite’s adjacent `.txt` contains its raw output. `source-sha256.json` identifies the exact tested source files. The full Node rerun remains `repair/node-final.txt` (310 passed, one existing skip). Final long-mobile and translation-limitation screenshots were inspected again from `verified/layout-long/after-webkit-375-light-1x.png` and `verified/intent/intent-webkit.png`.

## Images and reproduction

- [Before desktop](evidence/transcript-parallel/before-desktop.png) → [after desktop](evidence/transcript-parallel/after-desktop.png)
- [Tablet dark](evidence/transcript-parallel/after-tablet-dark.png), [WebKit desktop dark](evidence/transcript-parallel/after-desktop-webkit-dark.png)
- [320 mobile](evidence/transcript-parallel/after-mobile-320.png), [375 long text](evidence/transcript-parallel/after-mobile-375-long.png)
- [WebKit header Delete hit-test surface](evidence/transcript-parallel/header-delete-webkit.png)

Current installed Python/Playwright: `/Users/tinyserve/.cache/uv/archive-v0/8OW5a5GVfnnsYs9x/bin/python`, with `PYTHONDONTWRITEBYTECODE=1`. All browser servers bind loopback and use synthetic APIs. Use supported approval controls if loopback/browser processes are denied. Initial loopback and Git metadata sandbox denials were handled through those controls, not another executor.

```sh
node --test web/tests/*.test.mjs
EVIDENCE_DIR=evidence/transcript-parallel/reproduce MODE=after python web/tests/transcript_parallel_browser.py
EVIDENCE_DIR=evidence/transcript-parallel/reproduce-long LONG=1 python web/tests/transcript_parallel_browser.py
python web/tests/transcript_parallel_selection_browser.py
python web/tests/transcript_parallel_progress_browser.py
EVIDENCE_DIR=evidence/transcript-parallel/reproduce-intent python web/tests/transcript_parallel_intent_browser.py
EVIDENCE_DIR=evidence/transcript-parallel/reproduce-search python web/tests/transcript_parallel_search_browser.py
EVIDENCE_DIR=evidence/transcript-parallel/reproduce-lifecycle python web/tests/episode_tabs_lifecycle_browser.py
PARALLEL_FIXTURE=1 EVIDENCE_DIR=evidence/transcript-parallel/reproduce-actions python web/tests/transcript_compact_actions_browser.py
KM_EPISODE_HEADER_EVIDENCE=evidence/transcript-parallel/reproduce-header python web/tests/episode_header_browser.py
```

200% here means halved CSS viewport with doubled device density (or the existing header harness's halved viewport). It is **reflow emulation**, not true browser zoom. No physical device, real Safari application, screen-reader audio, real owner persistence, successful-PUT/failed-GET scenario, live backend or paid generation acceptance is claimed. No native build/upload was needed or performed. All evidence is synthetic; it establishes client behavior, not production data persistence or linguistic quality.

| Owner | TODO | Status |
| --- | --- | --- |
| Parent reviewer | Independently review exact remote candidate SHA before any main integration/deploy; re-fetch main again at integration | Pending; candidate must not push main |
