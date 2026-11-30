# KM005 — selection clarification: bounded web state slice

Status: **in progress; state contract only, not a delivered selection UI**.
Base: `8563838e300b0593cfc37e007c8814504b58d1a4`.
Local branch: `feature/km005-selection-clarify`.

## Implemented

`createFollowupState` now exposes:

- `captureSelection({field, start, end})`: `field` is `source` or
  `translation`; offsets are zero-based UTF-16 code units, start inclusive,
  end exclusive, relative to the corresponding exact `currentDraft()` string.
  Returns an immutable snapshot or `null` for invalid/unavailable input.
  Both current strings must exist and fit the existing 8,000-code-point cap.
  Empty, reversed, fractional, out-of-bounds and split-surrogate ranges are
  rejected. No trimming, normalization, word search or grapheme expansion occurs.
- The snapshot contains `owner_id`, `history_id`, `field`, `start`, `end`,
  `selected_text`, `current_source`, `current_translation`, `expected_turns`.
  Private WeakMap bindings associate the exact object with the creating state,
  owner epoch, selection epoch and serialized history record. Copies/forgeries
  are not accepted. No snapshot is persisted and capture performs no request.
- `sendSelection(capture, question)` is the explicit send boundary. It rejects
  missing/nonstring/blank questions, foreign captures, changed source/output,
  changed history/thread, any history reselection (including away-and-back),
  and changed owner (including logout-and-back), before invoking transport.
  Invalid sends are resolved no-ops, like existing generic validation; no new
  UI error presentation is part of this slice.
- `invalidateSelection()` invalidates all prior captures without I/O. Future
  editors **must call it on every source/output edit or replacement**, including
  undo/redo and applying a revision. This is necessary to detect edits restored
  to identical text between callback reads. The callback alone cannot observe
  intermediate edits. History selection already calls it; owner epochs also
  fence old captures automatically.

## Existing wire contract, not a new endpoint

The inspected server `followupInput` rejects unknown JSON fields and accepts a
paired current source/output. Selection therefore travels as JSON **inside the
existing question string**, not as a new top-level API field:

```json
{"question":"Почему это слово?","selection":{"field":"translation","unit":"UTF-16","start":9,"end":12,"text":"bow"}}
```

The existing `/v1/translation-followups` POST retains `history_id`, `request_id`,
`locale`, `expected_turns`, `current_source`, `current_translation`, CSRF and abort
signal. The complete serialized question, including selection metadata and JSON
escaping, must fit 2,000 code points. It is never silently truncated.

Selection uses the same dispatch/response validation, pending-send coalescing,
retry fingerprint, six-turn limit, readiness and owner-response fencing as generic
clarify. A different occurrence of the same word changes the fingerprint. A failed
unchanged retry retains the request ID. A successful response only saves the
existing followup record; neither original text nor output is auto-replaced, and
an unrelated generic question draft is retained. Generic `draft()` / `send()`
behavior and mounted controls are unchanged.

## Executed local receipts

All tests use the real state and the existing injected fake-transport pattern.
No server/provider calls, paid inference, browser, simulator, deploy or push.

Sequential production changes followed observed failing tests:

| Slice | Observed RED (`node --test web/tests/translator-followup.test.mjs`) | GREEN |
| --- | --- | --- |
| Snapshot + explicit existing-contract send | 7 pass / 1 fail: missing `captureSelection` | 8 pass |
| Range/pair validation | 8 pass / 1 fail: missing-entry capture dereferenced null | 9 pass |
| Stale/foreign capture fencing | 10 pass / 11 fail (includes parent/subtests): stale sends reached fake transport (`1 !== 0`) | 21 pass |
| Question admission | 21 pass / 1 fail: five invalid questions reached fake transport | 22 pass |
| Edit/undo invalidation hook | 24 pass / 1 fail: missing `invalidateSelection` | 25 pass |

Retry/coalescing and existing admission/late-owner response regression tests were
also exercised without requiring production changes.

Final combined execution:

- `node --test web/tests/translator-followup.test.mjs`: **25 pass, 0 fail**, 72.501375 ms (includes nested tests).
- `node --test web/tests/*.test.mjs`: **246 tests; 245 pass, 0 fail, 1 skip**, 700.022959 ms.
- The skip is the existing opt-in real Go wire profile-sync test. Existing Node
  localStorage experimental warnings and a synthetic translation-failure diagnostic
  appeared; these were not test failures.
- `node --check web/translator-followup.mjs`: exit 0.
- `git diff --check`: exit 0.

## Pending acceptance / explicit caveats

- No DOM selection extraction, action menu, focus/selection retention, accessible
  confirmation UI, locale copy, preview, cancellation UI or browser verification.
- No wiring of `invalidateSelection()` to actual editor/apply/undo events yet.
  Callers must discard captures on these events and owner changes. A caller-held
  immutable snapshot cannot be retroactively erased by logout.
- Raw JSON question history presentation is intentional for this state-only slice;
  friendly question display and a dedicated selection question draft remain UI work.
- UTF-16 is explicit: combining sequences are preserved, not snapped to graphemes.
  Mapping contenteditable DOM ranges to exact draft offsets remains unimplemented.
- Server Go tests were not rerun; no server code/schema changed. Fake transport
  verifies the emitted contract, not actual model interpretation or answer quality.
  In a real connected app an explicitly confirmed send uses the existing paid
  clarification path; capture/invalidation never do. This work made no such calls.
- iOS selection capture, context action, confirmation and native tests are pending.
- No auto-apply, UI delivery, production release, CI result or KM005 completion is
  claimed. KM004 and the shared task tracker were not changed.
