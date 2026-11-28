# Compact Dictation fragments — local candidate

Base: fetched `origin/main` `09d7f50fbd5b1a5b73a4708c9c96914820149a49` (shipped source `c3334db432e18ee81c50723fe2e0d312494124bb`). Worktree `/Users/tinyserve/Projects/KeineMagie-compact-fragments`, branch `candidate/compact-fragments`. **Not published.**

## Scope

- Native and web retain the whole ordered plan. Multiple actual fragments become quiet inline numeric markers, wrapping at available width; a singleton becomes the sentence row itself, with the same current/completed/partial status and accessible fragment identity/progress. No buttons/chips, nested scrolling, truncation, font shrinking or source-text reveal.
- Source sentence/fragment provenance and contiguous phase order are authoritative. Unmapped legacy phases remain flat. Repeated readings do not create fragment markers; sharing an audio asset does not merge phases.
- Intro/final phases, transport, repeat settings, menus, assistance, confirmation, drafts and planned-ended completion rules remain. No backend, budget, protocol, generation or provider changes.
- Native future/status text is more readable: representative rendered light text changed from RGB 138/138/142 (3.44:1 against white) to 105/105/112 (5.45:1); completed text uses adaptive readable green. See `native-contrast.json`.

## Data audit

Both renderers enumerate all non-repeat phase anchors, with no child/sentence cap. Policy-2 generation already emits explicit sentence/fragment identities and repeated steps with the same identity. The existing conservative punctuation/conjunction heuristic is unchanged.

Read-back of the **local synthetic Go fixture**, not production: nine sentences with eight actual fragments in sentence 1 produces 50 planned steps, 18 phase anchors (16 fragments plus intro/final), and three repetitions. The two-fragment fixture retains all nine sentences and ten actual fragments. Public plans contain no source text. `plan-audit.json` records the real returned metadata.

The supplied screenshot alone does not establish extra logical fragments in its underlying saved plan. That private attempt was not fetched or regenerated. If its source plan contains one fragment per sentence, this change displays one sentence row rather than inventing additional segments. A segmentation-policy change would require separate evidence/authorization.

## Verification receipts

Evidence is under `docs/evidence/compact-fragments/`; raw local xcresults/fixture are under `/Users/tinyserve/.hermes/cache/scratch/compact-fragments/`.

- RED: native Release runtime screenshot and failed singleton-child assertion on the shipped layout; matching mounted-browser RED. GREEN: native compact two-fragment geometry and all nine sentence rows.
- Native eight-fragment wrapping: eight sequential Release cases on existing iPhone 17 `93E1113F-6736-4CCB-827D-0E2F1C3876EA` and SE `56A70197-59DE-4410-9E76-25272244E9C8`: normal light/dark and Russian maximum Accessibility Dynamic Type in both themes. All eight passed (`native-matrix.json` plus `native-extra-matrix.json`). Earlier normal-light capture precedes the final contrast refinement; later SE-light and normal-AX captures include it. No simulator clones.
- Browser compact matrix: 36 mounted Chromium/WebKit cases, mapped/mixed/flat plans, nine sentences, 2/8 fragments, duplicate assets, three repeats, ready/partial/active/writing/stopped/finished. Five locales on active mapped cases, 375/1100 widths, light/dark and enlarged text; all pass, with no implicit POSTs and stable phase DOM identity.
- Existing broader state matrix: 60 mounted Chromium/WebKit cases passed, including interspersed legacy mappings, 24 fragments, owner/attempt reset, partial/extra/unknown receipt distinction, focus, selection and scroll preservation.
- Real Go/media full-plan browser regression passed in Chromium and WebKit: nine actual phases, natural synthetic-WAV ended events, middle playback, stable rows and durable reload. This is a synthetic bearer bridge, not production authentication or speech quality.
- Node: 200 pass, one existing opt-in skip. Swift Core: 116 XCTest cases (six environment skips, zero failures) plus 89 Swift Testing cases passed. Two Go provenance/redaction tests passed.

- Final native Release regression: **5/5 passed** on iPhone 17 — two/eight-fragment geometry, full singleton plan through middle playback, manual Next/gap/writing/extra replay, optional final reading and explicit Check. A separate **1/1** natural-media partial-Stop test confirms a singleton retains accessible `Fragment 1.1`, visible `Played through: 1 of 3`, and no completion check after Stop. See `native-regression.json`, `native-stop.json` and inspected PNGs.

- Isolated browser manual-media rerun **passed** after both simulators were shut down: two/three repeats, gap, extra replay, lost Stop acknowledgement/reload, explicit final, five locales, draft and assistance. Earlier runs timed out at varying audio boundaries on **both this candidate and unchanged base** while simulator tests were running; logs are retained. Serializing the host's native/browser audio runs resolved this verification run, but the precise host/media contention cause was not established.

## Boundaries

The original worktree's 304 dirty paths were not edited; the separate unsent swipe candidate remains clean at `48e5da16885bc0ab59f5f76d541946d44c3d6294`. No push, deployment, Apple upload, production mutation or paid API calls. Native's existing main-thread audio-session warning remains. Native mixed-legacy behavior has source review and browser parity coverage, not a new native mixed-legacy fixture. Spoken VoiceOver and physical-device behavior are unverified.

## Reproduce

Use Playwright 1.60.0 with its installed Chromium/WebKit binaries and explicit scratch output overrides:

```sh
node --test web/tests/*.test.mjs
COMPACT_EVIDENCE=/path/to/evidence python web/tests/dictation_compact_fragments_browser.py
DICTATION_TIMELINE_STATES_EVIDENCE=/path/to/states python web/tests/dictation_timeline_states_browser.py
DICTATION_FULL_EVIDENCE=/path/to/media python web/tests/dictation_full_timeline_browser.py
DICTATION_MANUAL_EVIDENCE=/path/to/manual python web/tests/dictation_manual_pacing_browser.py
swift test --package-path native/Core
```

Native: existing `TestDictationNativeIntegrationFixture` bound to `127.0.0.1:8799`; pass `TEST_RUNNER_KM_DICTATION_NATIVE_FIXTURE_PATH`. Run `DictationManualUITests/testCompactFragmentsGeometry` and `testCompactManyFragmentsWrap` in Release with parallel testing disabled. Many-fragment matrix accepts test-runner `KM_COMPACT_THEME` (`Light`/`Dark`), `KM_COMPACT_LOCALE` (`en`/`ru`) and `KM_COMPACT_LARGE=1`. The normal media regression additionally exercises the existing full-plan, manual-next/replay and optional-final tests. Never use a production session or real provider to reproduce these fixtures.
