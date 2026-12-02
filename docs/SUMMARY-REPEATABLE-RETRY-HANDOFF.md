# Repeatable explicit summary retry — candidate handoff

**Closed 2 December 2026:** independent POST-PUSH review APPROVED exact `cfa4456`; hosted CI and normal positive-ACK production deployment completed. See [publication and actual-user pending step](SUMMARY-REPEATABLE-PUBLICATION.md). Historical candidate/pending-review wording below is superseded. No real paid attempt was made; actual summary remains pending.

Date: 2 December 2026. Branch: `fix/summary-repeatable-consent`.
Base: `1cfc8d3440fa4ac9a158417316bb8df69dbbd87a` (documentation atop live source `3a29391ffc8024e6d5021e33c0530e17fb3b2d02`).
Worktree: `/Users/tinyserve/Projects/KeineMagie-summary-repeatable`.

## Outcome and authority

The user's request to fix the unusable Retry authorizes this implementation, **not an agent-initiated paid attempt**. The candidate makes a known completed-but-invalid summary retryable after each such terminal failure, including the already-consumed replacement. Every new attempt still requires the authenticated user's actual **Повторить создание → cost confirmation**. There is no lifetime one-replacement restriction, automatic repair loop, raised account limit, or unknown-outcome resend.

**Candidate only. Parent must request the distinct independent POST-PUSH review of the exact remote SHA before integration/deployment.** Implementer tests and direct visual inspection are not that review. Production has not been changed and the user's actual summary has not been generated. No live owner authentication or provider request was used.

## Architecture

- Retain the existing consent token as the attempt ID. Its digest binds owner, job, exact transcript/summary/current work, including immutable prior history. The next known failure has a different work/response/acceptance chain and therefore a distinct offer. GET is read-only and never authorizes or queues work.
- Under the existing cross-process store lock, validate fresh explicit consent, archive the complete current summary/work as `recovery.previous_summary` / `previous_work`, and create one new bounded work record. Existing nested receipts remain byte-equivalent as serialized objects; original attempted flags, response observations, saved checkpoints and accepted timestamps are never cleared to obtain permission.
- Search **all accepted historical tokens** for replay before considering fresh admission. Concurrent/restarted/current/old-token POSTs return the current job state without writing or creating another plan. A consumed token never authorizes a later attempt.
- A fresh offer requires terminal completed root, known `summary_invalid_output`, attempted=true, full translation checkpoint, exact source hash, valid current summary checkpoints and production plan <=12 steps. Validate the entire archived consent chain: known-invalid previous summaries, matching transcript hashes, existing attempted previous work, accepted timestamps and unchanged 12-step bounds. Missing/unknown history blocks. Existing same-episode historical twin, active/completed identity, owner and stale-source fences remain intact.
- Every accepted attempt uses the existing reservation/consume path and at most the remaining steps in that <=12-step plan. No model selection, budget, hold, translation, import, worker, scheduler, deletion or provider-transport policy change. Strict source-ID schema and verbatim/source/child-citation validation are unchanged.
- Legacy original invalid-output records without response metadata remain eligible under the existing completed-response error-code contract; new history is retained, not retroactively fabricated. A lost/unknown transport outcome is never inferred to be a completed rejection.

## Actual usable UI path

- Existing offer-driven action now works for the consumed state because the backend offers fresh consent. Russian action is **Повторить создание**. All five confirmations explicitly disclose potential additional cost and up to 12 requests within existing limits. Cancel restores focus and sends nothing.
- A refused stale offer performs only a fresh GET and does not permanently disable a newly valid action. Another click and confirmation are required; the refused POST never becomes an automatic retry.
- Unknown outcome has a specific localized explanation: retry is blocked to prevent duplicate charges; saved transcript remains; support must inspect that attempt. Normal known validation failures use the retry workflow, not a technical-permission conversation.
- Reader header says **Расшифровка и перевод готовы** when those are complete but summary is not. This is a label-only scope correction, not a state rewrite.
- The full-app acceptance exposed two additional defects inside this workflow: `createEpisodeView` was not given its read-only refresh callback, leaving accepted work visually stuck; library polling then spread `segments:null` over an already loaded transcript. The candidate wires the existing read-only library load and explicitly retains loaded segments under counts-only redaction. Working → failed/retry or saved summary now updates through normal polling, **without requiring reload**; reload also retains the saved result and citations. No RSS refresh POST is used.

## Executed verification

Evidence retained privately at `/Users/tinyserve/Projects/KeineMagie-summary-repeatable-receipts/` (copied from scratch `summary-repeatable/`). All browser content/providers/authentication are explicitly synthetic except the separate read-only snapshot audit.

- RED: consumed-shaped 1848-segment record had no GET offer. GREEN: second explicit consent stops at a completed leaf citation rejection; third distinct consent completes and persists all 12 steps. Each admission is submitted concurrently eight times. Reopen, scheduler recovery, all historical-token replays and terminal reads preserve receipt/state bytes; synthetic dispatch counts are 1 + 12, **zero translation calls**. All 1848 synthetic source/translation records are hash-identical.
- RED: unknown/missing/source-changed/over-budget archived history still produced offers after removal of the lifetime restriction. GREEN: all denied, plus current unknown, stale source, wrong owner, missing consent and historical twin guards. No state write/provider dispatch on guard refusal.
- Existing rejection HTTP tests now require a **different fresh offer** after a known failure instead of the superseded lifetime prohibition; their no-replay, no-automatic-claim, metadata and source/history assertions remain.
- Pure read-only audit against the saved actual consumed snapshot: exactly one matching 1848-segment, 3719-byte leaf/citation receipt, zero saved steps, existing recovery; fresh nonreplayed offer produced, snapshot and source/history unchanged. No token, content or private identifier printed; no store-open or dispatch. This is the preserved snapshot, not a new live production audit or paid attempt.
- Full backend: `go test -race -count=1 -timeout=300s -json ./...` **PASS, 1093 test/subtest passes, 30 skips, 0 failures**, 194.646s. Two opt-in private audits and the browser fixture are skipped by the ordinary suite; consumed-offer audit and browser fixture were separately run. `go vet ./...` and `git diff --check` PASS.
- Full Node: **273 pass, 1 existing skip, 0 failures** (274 tests); existing localStorage experimental warning. Added RED→GREEN tests for plain cost disclosure, unknown copy mapping and null-redacted transcript preservation.
- Existing Chromium + Playwright WebKit regression: five locales, module/full-app keyboard cancel and focus, six stale-view transitions, unknown/no-offer/read-failure guards, stale-admission GET refresh, zero page errors. Full-app cancellation matrix sends **0 POSTs**; module tests intentionally exercise intercepted synthetic POSTs.
- New full-app browser test against the **real Go summary handler/store/planner/worker/validator**: both Chromium and WebKit pass initial consumed state → decline/focus/no POST → second consent/working/known rejection → third consent/working/saved grounded result. Normal polling updates both terminal states without reload; persisted GET and reload show the result and citation buttons. Each engine has **2 new explicit consents, 13 synthetic summary dispatches, 0 translation dispatches, 12 saved steps, 1848 records hash-preserved, no external requests and no page errors**. Existing consumed history remains unchanged. Authentication and provider responses are synthetic; this does not verify physical Safari or live model accuracy.
- Direct non-Portal visual inspection of narrow Russian WebKit retry and saved screens: clear enabled action and focus, scoped ready label, readable validation copy, saved summary/citations, no clipped main action. Independent source review remains the parent's next gate.
- Original dirty checkout: **655 captured tracked/untracked file hashes, HEAD and full status exact** (includes the protected original dirty work). Other worktrees were not modified. No production store, backup, receipt, cap or hold was changed.

Test-harness issues were retained rather than called green: initial cancellation checked visibility before re-enabled focus; permalink reload initially lacked SPA/API resolution routes; exact paragraph matching incorrectly included appended citation text; local WebKit blob URLs were initially misclassified as external. Corrected the synthetic fixture/waits without weakening cost, consent, persisted-result, citation or preservation assertions. `browser9`/`browser10` captured the genuine refresh/null-redaction product failures; final `browser11` passes the complete no-reload flow.

Reproduce:

```sh
(cd server && go test -race -count=1 -timeout=300s ./... && go vet ./...)
node --test web/tests/*.test.mjs
/Users/tinyserve/.hermes/cache/scratch/km-session-venv/bin/python web/tests/episode_summary_browser.py
SUMMARY_REPEATABLE_EVIDENCE="$PRIVATE_EVIDENCE_DIR" \
  /Users/tinyserve/.hermes/cache/scratch/km-session-venv/bin/python web/tests/summary_repeatable_browser.py
# Optional pure audit: set SUMMARY_AUDIT_SNAPSHOT privately, never to a live writable store.
```

## Post-review stale-library correction

Independent review of `f5ff0c9b5be86ee9eab4406e53d22e8f22e52b93` found a P2 ordering defect: the reader's post-admission `load()` joined a pre-admission library GET. Its old terminal row stopped polling and hid the next real retry offer. That candidate was **not approved**.

The correction is limited to product code in `web/core.mjs` and `web/app.mjs`: the reader now calls read-only `reconcile()`, which increments a read version, discards obsolete library results/errors, drains the previous single flight, then performs an owner-epoch-checked fresh GET. Concurrent reconciliation callers share the fresh load. There are no new POSTs, sleeps, polling intervals, or changes to the existing 120-round polling bound, transcript merge, backend, consent or accounting. A late completion after owner switch/signout cannot publish or start a new owner's read.

Correction evidence: `/Users/tinyserve/Projects/KeineMagie-summary-repeatable-receipts/stale-library-fix/`.

- Independently supplied delayed-list probe reproduced the exact dead end **RED in Chromium and WebKit** against the real synthetic Go fixture, with one admission POST and a fresh backend offer but no enabled UI retry. The committed delayed mode also failed before the production fix, waiting for the missing Retry.
- `SUMMARY_DELAY_LIBRARY=1` runs the committed full-app regression in both engines: holds each pre-admission list response, confirms exactly once, observes working, releases the old snapshot, and runs the synthetic worker. Known invalid output exposes fresh Retry; the next distinct confirmation persists the 12-step synthetic success. Both terminal transitions work without reload and the saved result survives reload. Explicit event/DOM barriers and 12-second terminal waits replace arbitrary delay sleeps. Seven list reads per engine; two admissions total (one per confirmation), 13 synthetic summary dispatches, zero translations/external requests/page errors, 1848 records hash-preserved and original consumed work unchanged.
- Delayed mode additionally asserts loaded transcript row count, exact reader-tab focus identity and scroll position across both transitions. Normal full-app mode and the existing five-locale/two-engine stale-view/cancel/GET-only browser suite also pass.
- Five new Node regressions cover obsolete success/error snapshots, coalesced reconciliation, null-redacted transcript retention, authoritative empty arrays, and late owner/signout completion with no hidden read. Full Node suite: **278 pass, 1 existing skip, 0 failures**.
- All **314 reviewed server file hashes** match the independent review manifest exactly, and the complete server tree is unchanged. Reuse its **1093 pass / 30 skip** Go race-suite, vet, financial and operator evidence; no redundant full Go run. The actual Go browser fixture was rerun for normal and delayed cases. Original checkout HEAD/status and all **655** recorded hashes remain exact.

Reproduce the correction from this worktree (with Playwright installed):

```sh
(cd web && node --test tests/*.test.mjs)
SUMMARY_DELAY_LIBRARY=1 SUMMARY_REPEATABLE_EVIDENCE="$PRIVATE_EVIDENCE_DIR" \
  /Users/tinyserve/.hermes/cache/scratch/km-session-venv/bin/python web/tests/summary_repeatable_browser.py
```

This remains implementer evidence, **not approval**. Parent must request a new independent post-push review of the exact corrected remote SHA. No deployment or real paid call was performed.

## Required post-push review and release handoff

1. Parent dispatches a **separate independent reviewer** for the exact remote-verified candidate SHA against the base above. Inspect history/replay atomicity, unknown/twin/source fences, unchanged 12-step/account budgets, stale-offer/focus/owner races and read-only full-app polling. Review all new tests including the actual-shape optional audit. Do not equate this implementer's results with approval.
2. Only after approval, integrate without losing fresh main work, publish the exact server image and record its actual CI run/digest. Use the existing normal `ops/keinemagie_lifecycle.py deploy` flow, not bootstrap or direct Compose. Run the exact registry binary against an isolated network-disabled consumed snapshot; require startup/claim/drain no-rearm, positive matching-generation ACK and fresh locked durable-byte/backup/config/worker preservation. The deployed root can retain stale resume flags: preserve them and use only the already reviewed ACK-bound terminal classifier, never reset them.
3. Keep all receipts/holds/archives and both historical attempts. No old-writer rollback, historical restore, cap adjustment, migration clearing recovery, or paid probe. Native/iOS is unchanged and no Apple upload is required.
4. After release the minimum remaining user action is: in their legitimate signed-in session open the episode → **Краткое Содержание → Повторить создание → confirm the displayed additional cost**. Do not ask for the same consent again in chat. This task does not authorize the agent to accept that dialog. A later known rejection offers another separately confirmed bounded attempt; an unknown outcome remains fenced.
5. Actual completion can be claimed only after the actual owner's summary GET contains a persisted validated result, with old receipts and all 1848 translations retained. Synthetic success proves the supported workflow, not that the real user's summary already exists.
