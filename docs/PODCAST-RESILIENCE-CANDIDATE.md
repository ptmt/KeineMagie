# Podcast translation resilience — candidate, not published

## Priority / integration boundary

- [x] P0 user-requested recovery for an already explicitly admitted episode; isolated `candidate/podcast-resilience` worktree.
- [x] Base verified against remote main: `c3408dc7016c81973491a0589ffffef08c275d4f`, runtime parent `da90249fc98b048dfa12745ea43ae38643bdd95f`.
- [ ] Parent integration with the independent podcast-covers candidate. Both touch small sections of `web/app.mjs`, `web/styles.css`, `native/App/PodcastLibraryView.swift` and localized resources; retain both changes. Covers, KM-005 and AP priorities are not removed or reset.
- [x] Native Release UI acceptance after covers released its slot: exact-final-source 2/2 tests on iPhone 17 and 2/2 on SE, sequentially, existing devices only. Tests exercise failed/recovering/uncertain states and actual explicit cancel/continue. Both devices are shut down; no new devices/clones.
- [ ] Parent-controlled publication only. Preserve `docs/CAMERA-EPISODE-PUBLICATION.md` and the reviewed lifecycle/drain runner. Do not bootstrap again, blind-deploy, roll back to an old typed writer, reset quota, refund attempts, restore old data, or automatically retry a production job.

## Exact symptom and supported diagnosis

The supplied public screenshot shows “Montag ist frei”, `1816 / 1848`, and `personal translation returned invalid segment mapping; saved progress retained`. Current live job state was **not read or changed**. Do not label a synthetic success as recovery of that job.

Source trace: `translatePodcastBatch` -> `readPodcastTranslationSSE` accepts a completed response -> `decodePodcastTranslations` rejects its schema/ID mapping -> `provider_invalid_output` -> `process` previously made the job immediately terminal. Valid earlier batches were already atomically checkpointed. The resilience defect is immediate terminal handling of a proven completed-but-invalid response, not evidence that the stored translations were lost.

Ranked hypotheses and evidence:
1. Missing/duplicate/renamed IDs in completed model output: plausible; reproduced with synthetic duplicate IDs in a tail batch.
2. Wrong schema/extra or duplicate JSON keys/empty values: equally supported by this coarse error; existing strict wire tests reject these.
3. Tail batch IDs reset to zero or wrong batch boundary: possible model-output cause, not proven. Requests use original episode indices; no per-batch rebasing is introduced.
4. Out-of-order output alone: excluded by the existing `reordered` wire regression, which succeeds by ID.
5. Timeout, refusal, or missing terminal SSE: does not produce this exact mapping error in this source path. Such outcomes must not be inferred from the screenshot.

No original source text, model output, credentials or private content were collected. The exact malformed response subtype remains unknown; no invented explanation is attached to the real job.

## Implemented policy

- At most **three automatic recovery schedules per job**, durably retained across restart and explicit manual retry. Reissue only untranslated batches; no whole-episode replay, ASR restart, ID repair, partial salvage, or batch splitting. No batch explosion.
- Eligible responses: completed invalid mapping, and HTTP 429 with explicit `rate_limit_exceeded`. Backoff is 2/4/8 seconds plus stable small per-job jitter; valid Retry-After is respected. If Retry-After exceeds ten minutes, stop instead of shortening it or silently holding an indefinite automatic retry.
- **5xx remain uncertain**, not automatically resubmitted: a gateway/server error does not prove that upstream paid work did not run. This is a deliberate conservative boundary, not a claim that generic transient-5xx recovery has been implemented.
- Existing account quota reservation and charge-before-send remain authoritative. Each actual attempt in the synthetic success/exhaustion tests is counted; no cap increases, refunds, new provider scope or token-cost claims. The personal provider currently uses an attempt quota, not a newly introduced monetary receipt ledger.
- Persist dispatch intent before network send. Completed validated output and cleared intent commit together with original segment IDs/text/timestamps preserved. A crash before checkpoint can conservatively leave an uncertain outcome; it cannot cause silent resubmission.
- Unknown outcomes block automatic retry, manual retry and deletion of their sole retained identity. Historical same-episode twins are also fenced before retry/claim. Legacy ambiguous translation records without dispatch metadata fail closed; a legacy `provider_invalid_output` terminal record is known-completed and can enter the new policy through explicit Continue if its existing limits allow it. Older writers do not preserve these fields and are not valid rollback targets.
- Cancellation and superseded claims cannot publish or schedule recovery. Scheduled jobs remain active/queued, release account reservations, retain saved coverage, and are claimed only after their durable due time. Maintenance continues to use the existing global worker and lifecycle boundaries.
- The already failed production episode is **not** automatically swept/requeued by this candidate. After reviewed release and fresh safe eligibility checks, one explicit Continue may resume its retained untranslated tail; it is not necessary to recreate or retranslate the saved episode.

## Client presentation

Web: outlined 44px Continue translation / Continue preparation control with retry icon, localized in five languages; quiet “Повторяем…” while automatic recovery is queued. Existing saved counts remain authoritative. Saved-translation wording appears only with actual translation evidence. Technical error detail is secondary. Uncertain rows offer no resend/delete shortcut. Reader and library reuse the same status renderer.

Native: same recovery/uncertainty/manual eligibility, saved-progress explanation, secondary technical details, and contextual bordered icon-labelled Continue. Real hit-target assertion found a 34.3pt button despite its outer 44pt frame; moving minimum geometry into the label fixed it. Exact-final-source Release runs and actual screenshots passed on existing 17 dark / SE light. Direct-import uncertain deletion is blocked by the tested Core policy and the swipe guard. No iOS publication is claimed.

## Verification receipts

Durable synthetic evidence: `/Users/tinyserve/Projects/KeineMagie-podcast-resilience-receipts/evidence/`. Actual screenshot gallery: `../preview/index.html` under that receipts root, 14 original PNGs with SHA-256 manifest and 14/14 browser-decoded images. Overview regression evidence is in `../overview/`. No reconstructed app screens.

- Tight RED: exact retained-tail HTTP fixture failed with `state=failed calls=1` before implementation. GREEN: completed-invalid -> durable queued recovery -> reopen store -> completed with saved IDs never resent.
- Synthetic real-HTTP scenarios: recover, exhaustion across reopens, cancel/foreign-owner/late-write fences, EOF uncertainty, rate-limit Retry-After, insufficient-quota refusal, 503 uncertainty. Exhaustion permits one explicit manual continuation, rejects duplicate admission, and does not reset the automatic budget; actual quota attempts equal calls.
- Safety RED->GREEN: refusal fragment/nonterminal HTTP, delete-reimport uncertainty, legacy interrupted translation, historical same-episode twin retry/claim bypass.
- Real subprocess SIGKILL translation test now proves **no** repeat paid dispatch after lost acknowledgement; download/recognition recovery remains separate.
- Independent Codex read-only review identified four initial P1 paths and one historical-twin bypass. Each received a failing regression and correction. Final review: no remaining P0/P1 in the inspected paid/restart/cancellation scope; source/test inspection only, not independent test execution.
- Chromium real-app synthetic recovery: **12 checks**, light/dark at 390/1440, visible bordered button, correct coverage, quiet recovery, uncertainty blocked, exactly one manual POST; four inspected captures.
- Existing real-app overview/navigation suite: **39 checks**, five locales, 288–1440 widths, focus, Back/reload, zero unsolicited generation, late-owner responses.
- Full Go `go test -race -count=1 ./...` passed (221.666s); `go vet ./...` passed. Full Node: 246 pass, 1 existing skip, 0 failures (247 tests). Full Swift: 141 XCTest, 6 existing skips, 0 failures; 89 Swift Testing passed. Native podcast contract tests: 8/8.
- Native exact-final-source xcresults: `native-17-exact-final.xcresult`, `native-SE-exact-final.xcresult`; machine summaries in `native-final-outcomes.json` record 2/2 each, no skips/failures. Initial RED and intermediate geometry/grouped-number failures are retained. A prior successful 17 wrapper exited 149 only because cleanup attempted to shut down an already-shutdown simulator; the subsequent complete exact-source serial command exited 0. Russian grouping is normalized in the numeric test, not removed from the UI.

No production data mutations, paid acceptance calls, live job retries, deployment or Apple uploads. Native fixtures are simulator-only and explicitly synthetic.

## Parent integration gates

- Preserve covers head `e45b4c6aadf7fd45e2379e908763ddb47ee7644c` flat rows/artwork/footer, not this candidate’s older grouped layout. Merge state renderers/controls, native fixture additions and tests explicitly; do not replace whole files. The import-summary worker `sa-0-06b879cb` also changes job contracts: reconcile its typed fields and dispatch/checkpoint paths with this policy before final combined tests.
- Parent reported historical covers build process `proc_78156c6a9386` exit 65. This candidate’s successful native results do not reconcile that separate build. Require fresh exact-combined-source build/runtime and preserve the failed provenance.
- Original dirty checkout and covers worktree were not written. No runtime/cap changes were made. Future publication must follow the preserved lifecycle/drain procedure, including new-field writer compatibility; no independent deployment.
