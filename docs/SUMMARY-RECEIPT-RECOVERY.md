# Receipt-preserving explicit summary recovery

**Superseded live status:** the user's replacement was admitted on 2026-12-01 at 15:34:06 UTC and stopped after one completed leaf response rejected for `citation` grounding. The plan is consumed; sign-in is not the cause of this recurrence. See [the fresh recurrence audit and UI-only correction](SUMMARY-RECURRENCE-CITATION.md). No working summary or provider-output repair is claimed.

## Candidate / authorization boundary

Base: `b77ae08e59293831afad50d545ca513032d37f1a` (fresh origin/main). Worktree: `KeineMagie-live-summary-diagnosis`, branch `fix/live-summary-diagnosis`. Web flicker and KM001 source remain included, with no native/ops/quota/provider-selection changes.

The user's additional-usage consent is resolved: «да, давай. И потом после пуша фикса отдельно сделай ревью». Scope is **one bounded replacement summary plan**, at most 12 additional summary requests under existing limits, preserving translations and previous receipts. It is not consent for vocabulary/full analysis, translation retries, raised limits, an unknown-outcome retry, or unlimited repair.

**This stage stops after candidate push.** Parent must dispatch the requested distinct independent **post-push review**, then a release worker. Implementer checks below are not that review. No production mutation, deployment or real paid request occurred here. Existing diagnosis describes the previously observed live state, not a fresh production read in this implementation stage.

## What changed

- Authenticated `GET /v1/learning/episodes/:id/summary` offers `recovery_token` only for a terminal completed job with a known `summary_invalid_output`, retained attempted marker, exact current transcript hash and full translation checkpoint. The offer is read-only. Same-episode historical uncertainty/active/completed twins deny an offer.
- An explicit POST with `{"recovery_token":"<exact GET token>","accept_additional_usage":true}` atomically records acceptance and replaces only current summary work. The original summary and **complete original work, including attempted=true and saved steps**, remain in private `summary_work.recovery.previous_summary` / `previous_work`. The new work has its own attempted marker. Owner and exact job are bound by the authenticated route and token digest; transcript, previous receipt and checkpoint contents are also bound.
- Repeated/concurrent POSTs with the accepted token return current state without admitting another plan, including after reopen, terminal invalid/unknown response or cancellation. Terminal replays return 200 and `job_state`, not a misleading new-admission 202. Only one recovery receipt is supported; a second invalid response requires review, not another automatic offer.
- The worker rechecks transcript/plan bounds and all reused checkpoints against the exact summary context, schema, source citations, timestamps and reduction-child provenance. Separate profile/vocabulary analysis checkpoints are never borrowed. It reserves only the remaining summary steps through the unchanged account quota. No extra repair call is hidden inside a step. Each consumed request still uses the existing write-ahead attempted marker and quota path.
- Original translation pending/uncertainty, resume data, transcript/translations, import budget and provider limits are preserved. Recovery receipts prevent deletion even when the new plan finishes. Existing worker claim/cancel/owner fences remain in force.
- New completed responses retain **private metadata only**: step, leaf/reduction stage, selected model, receive timestamp, output byte count, digest of JSON-encoded text, and typed validation reason (`schema`, `citation`, `recommendations`, `child_citation`, or `valid`). No rejected raw response, credentials, transcript or PII is logged or added to public API output. These are local response observations, not provider invoice/usage receipts. A crash or canceled owner before saving this metadata remains conservative uncertainty.
- Reader provides an explicit retry action with localized additional-usage confirmation in all five locales. It fetches an offer only on click; mount, locale changes, GET retry and owner changes never resend. The server still decides eligibility. Declining confirmation sends nothing. Stale owner offers/results are fenced.

### Forensic limit / no invented root cause

The old first completed response was rejected locally, but its schema/grounding subtype and text were not retained. We cannot identify or repair that particular output. This change enables a consented, receipt-preserving replacement and better diagnostics; it does **not** claim a proven model/schema mismatch was fixed. Schema, grounding, child-citation checks and model selection are unchanged. No automatic invalid-output repair is justified by the retained evidence. Another invalid response will stop with its typed private metadata; do not disable validation to obtain a result.

## Executed evidence (synthetic only)

- Baseline full `go test ./...`: PASS, 113.627s before production changes.
- RED: explicit recovery test failed on missing GET offer. GREEN: POST → reopen → claim → worker → GET completes, preserves prior attempted receipt and translation uncertainty.
- RED: live-shaped schema/citation tests lacked typed private response evidence. GREEN: distinguish these synthetic rejection types without claiming either was the actual provider answer.
- RED: corrupt saved checkpoint was offered recovery. GREEN: full context/schema/provenance revalidation denies it.
- RED: terminal idempotent replay returned misleading 202. GREEN: current terminal state is returned with 200 and no resend.
- RED browser: completed invalid output had no recovery button. GREEN Chromium + WebKit: five localized consent dialogs, decline zero POSTs, accept exactly one bounded-admission POST, no page-open POST, no late-owner offer send, full-app five-locale navigation unchanged, zero page errors.
- Final full `go test -race -count=1 -json ./...`: PASS, 187.801s; **1,055 passing test/subtest events, 27 skips, zero failures**. This includes 40 summary test/subtest passes. Counts include subtests, not 1,055 top-level tests. Private tool output: `/Users/tinyserve/.hermes/cache/scratch/summary-recovery-final-go-race.jsonl`.
- `go vet ./...`: PASS.
- `node --test web/tests/*.test.mjs`: 271 pass, 1 existing skip, zero failures; existing Node localStorage experimental warnings.
- `python3 -m unittest discover -s ops/tests -v`: 48 pass; fake-Docker tests, not actual artifact deployment acceptance.
- Twelve-step synthetic 1,848-segment cases complete with 12 new requests, or 11 when one exact-context validated step is retained. Every synthetic send asserts summary-only instructions. Translation resends: zero. Eight concurrent POSTs admit one plan. Unknown, stale/missing consent, changed source, wrong owner, historical twin, corrupt checkpoint and over-bound plan are blocked. Cancellation, attempted-before-restart, quota refusal and second invalid/unknown response preserve prior receipts without replay.
- Original dirty checkout verified against the existing prepublication manifest: **309/309 hashes, HEAD and full status unchanged**. No edits there.

Reproduce from repository root:

```sh
(cd server && go test -race -count=1 ./... && go vet ./...)
node --test web/tests/*.test.mjs
uv run --with playwright python web/tests/episode_summary_browser.py
python3 -m unittest discover -s ops/tests -v
```

The system `python3` lacks Playwright; the existing `uv run --with playwright` environment was used. The first interpreter failure and expected RED browser failure were not reported as passing tests.

## Post-review P2 correction — fixed locally, pending independent recheck

The independent review of `9ae6abf595568e5c267f60f2663c68df54996971` was **NOT APPROVED** because canceling recovery consent lost keyboard focus to BODY. It found no P0/P1 in its reviewed scope. This correction does not turn the implementer's checks into independent approval; the parent must request a separate review of the corrected pushed SHA before deployment or paid recovery.

- Reproduced the reviewer's exact real-keyboard failure before editing production code: `p2-reviewer-red.log` records BODY and zero POSTs. Added the committed Enter → decline → same-action-focus assertion and observed its RED (`p2-committed-red.log`). Subsequent stale route and away/return tests also failed before their view fences were added (`p2-stale-red.log`, `p2-route-return-red.log`).
- The recovery action alone opts into focus restoration after the shared busy flag clears and the action is enabled again. It uses a stable action ID, captures the owner/job epoch, mounted host, URL, history entry, selected section and route generation, and does not override deliberately moved focus. The same view fence discards delayed recovery offers before confirmation/admission when navigation has changed. Explicit accepted consent retains the same POST body and contract.
- Real Chromium and Playwright WebKit: all five locales pass keyboard cancellation/focus assertions in both the module harness and the full application with intercepted synthetic APIs. Cancellations issue zero POSTs; explicit acceptance issues exactly one consent-bearing POST. Six delayed-offer transitions per engine (owner, job, route, away/return, section, host) issue no prompt/POST and preserve destination focus. Offer failure returns focus to the enabled action; deliberate focus movement is preserved. Zero page errors. These are synthetic browser tests, not physical Safari or live authenticated recovery.
- Fresh Node suite: **271 pass, 1 existing skip, zero failures**. `git diff --check` passes. English Chromium and Russian WebKit narrow runtime screenshots were inspected; the same recovery action visibly retains its keyboard focus ring.
- Reused the independent backend receipts instead of repeating unchanged suites: Go race **1,055 passing test/subtest events / 27 skips**, vet PASS, operator **48 pass**, security overlay **two tests / six subtests pass**. Exact unchanged Git trees: `server` = `7ad6b1cd48d6b375a206e98a77e47ad247e3d521`, `ops` = `2280772d5479db217a5b64c57be6747782d1dec1`. No backend contracts, recovery budget, quota, provider or native changes.
- Original dirty checkout reverified: **309/309 hashes, HEAD and full status exact** against the preserved preflight manifest. No other worktree writes. No deployment, production mutation, credentials access or paid application calls.

Private evidence under `/Users/tinyserve/.hermes/cache/scratch/`: `p2-browser-final.log`, `p2-node-final.log`, `p2-preservation.json`, `p2-receipt-hashes.json`, `p2-{chromium,webkit}-{en,de,ru,es,fr}.png`, and the RED logs above. Prior independent report: `independent-9ae6-review.md`; prior backend receipts: `independent-9ae6-go.jsonl`, `independent-9ae6-ops.log`, `independent-9ae6-extra.txt`. Receipt hashes bind reused logs to this correction's evidence.

## Required post-push independent review

Review the pushed branch's exact SHA against base above, particularly `podcast_summary.go`, `podcast_summary_recovery.go`, store deletion retention, typed validator reasons and the reader consent flow. Independently examine admission atomicity, unknown/twin fences at claim, immutable old receipt, restart/cancel/owner races, exact-context checkpoint reuse, no quota changes and no translation/full-analysis dispatch. Run the tests; do not interpret this implementer's passing run as the user's separate review.

## Subsequent release (NOT executed here)

After independent approval, integrate against freshly fetched main without losing KM001/web changes. Publish through the normal server-image workflow on main; branch push alone does not publish an image. Pin exact successful `Build server docker image` run and immutable image receipt. Run actual registry-artifact startup/drain/receipt preservation fixtures before live replacement. Use the existing reviewed `ops/keinemagie_lifecycle.py deploy`, **not bootstrap**, generic tinyserve deploy, direct Compose or an older writer:

```sh
python3 ops/keinemagie_lifecycle.py deploy \
  --sha "$REVIEWED_SHA" --image "$REVIEWED_DIGEST" --ci-run "$SERVER_CI_RUN" \
  --source "$REVIEWED_SOURCE_TREE" --allowed-ancestor "$LIFECYCLE_BASELINE_SHA" \
  --receipts "$PRIVATE_PERSISTENT_RECEIPTS" \
  --guard-url "$VERIFIED_INSTALLED_GUARD_STATUS_URL" \
  --guard-installation "$PRIVATE_GUARD_INSTALLATION_JSON" \
  --artifact-evidence "$PRIVATE_ARTIFACT_EVIDENCE_JSON"
```

All evidence values must come from actual readback, not this template. Discover the installed guard port; do not blindly use the README example. Require positive same-generation ACK, fresh locked backup/classification, exact durable bytes/configuration/worker preservation and public health/auth verification. Do not waive terminal/active/uncertain gates or reset receipts. Once recovery fields are written, pre-recovery binaries are unsafe typed writers: forward-only policy-aware recovery, no old-image or historical-store rollback. No Apple upload is needed for this web/backend patch.

## Subsequent real summary recovery (NOT executed here)

1. Re-read the authoritative owner/job/current digest and original immutable rejection privately after release. Confirm still exactly the intended completed transcript, invalid summary and at most 12-step plan. No other owner/job/backlog is authorized by this task.
2. Use the existing legitimate signed-in web session: open that episode → **Краткое Содержание → Повторить создание…** → the explicit additional-usage confirmation. This invokes the supported GET-offer then consent POST contract above. No auth bypass or extraction/minting of session/provider credentials from stores. If no legitimate session is available, retain the blocker and request user sign-in, not another spending decision.
3. For an already-authorized automated HTTP client, the same endpoint can be used with credentials/CSRF/Origin/expected-owner supplied through its existing private request configuration, never shell arguments or logs. An exact endpoint-specific curl config may be used without printing the private URL or credentials:

```sh
curl --config "$PRIVATE_SUMMARY_REQUEST_CONFIG" --request GET \
  --output "$PRIVATE_RECOVERY_OFFER"
# Build a private JSON body from that exact offer: recovery_token plus
# accept_additional_usage=true. Do not substitute any token or another job.
curl --config "$PRIVATE_SUMMARY_REQUEST_CONFIG" --request POST \
  --header 'Content-Type: application/json' --data-binary "@$PRIVATE_RECOVERY_BODY" \
  --output "$PRIVATE_RECOVERY_ADMISSION"
curl --config "$PRIVATE_SUMMARY_REQUEST_CONFIG" --request GET \
  --output "$PRIVATE_RECOVERY_STATUS"
```

The private config must target the exact authenticated summary endpoint and validate TLS. This is not permission to create credentials or reuse another owner's session. Poll GET only, bounded by the current plan; an admission response alone is not generation success.
4. Verify completed summary GET with grounded result, old receipt unchanged, transcript/translations and old uncertainty markers unchanged, exactly bounded new summary attempts, zero translation/full-analysis resends and unchanged caps/holds. Preserve both old and new receipts. If invalid/unknown/budget/session failure occurs, stop and report its typed stage/reason; do not issue another recovery plan. Do not publish raw private job IDs, transcript, output or credentials in chat.

## Actual publication — 2026-12-01; owner recovery blocked on sign-in

The historical candidate-stage boundaries above are now superseded for publication, **not for actual summary generation**.

- Independent post-push correction review approved exact `99f30cbf306f87f3a8080b0bf1e3266dd9f16581` (`independent-99f3-review.md`), reusing the unchanged backend/operator evidence from `independent-9ae6-review.md`. Its nonblocking P3 initial-navigation test-harness race remains documented; the original failed receipt was not discarded and the unmodified harness was not called green.
- Fresh main was `b77ae08e59293831afad50d545ca513032d37f1a`; ordinary fast-forward push published the exact reviewed candidate without force, preserving KM001 and web flicker. **Build server docker image** run **46675303314**, job **142741375919**, succeeded. Immutable image: `ghcr.io/ptmt/diktat-server@sha256:7d42a46ad63591bd2ad5f3594a3856d69a3efdb8b8298f6c2bb6824ca025a63c`.
- That actual registry image passed isolated synthetic startup-maintenance refusal, outstanding HTTP/background drain, matching-generation ACK, launch-intent handoff/replay rejection and uncertain-receipt preservation. No production credentials/provider traffic were used. Owned fixture containers exited; synthetic volumes were archived and removed.
- Normal supported `deploy`, with installed guard at `http://127.0.0.1:7070/status`, completed after positive same-generation ACK. Backend started **15:13:02 UTC**; independent exact-image/public verification completed **15:13:24 UTC**. **37/37 public assets exact**; HTTPS health **200**, history/Dictation/session **401**. Six fresh backup hashes independently verified; **82 durable files across six volumes** byte/metadata-identical, no serialization exception. Worker/unrelated containers/configuration and original **309/309 dirty files + HEAD/status** preserved. No bootstrap, old writer, rollback, cap/hold adjustment or iOS upload.
- Actual live static bytes with fully intercepted synthetic APIs passed Chromium and WebKit across five locales, focus/cancel/stale-offer fences, zero page errors and zero full-app POSTs. The scratch-only reviewer navigation-settling precondition is retained; no production test weakening. This is **synthetic rendering, not real signed-in owner recovery**.
- Fresh network-disabled read-only audit of authoritative jobs, using the exact production pure transcript-hash/checkpoint/plan functions, still finds the intended **1,848/1,848**, exact digest, full checkpoint, **12-step plan**, **zero saved steps**, attempted=true, `summary_invalid_output`, **no result and no recovery receipt**. jobs.json remains byte-identical to the fresh predeployment inventory. No translation/source/old receipt changes.
- **Actual recovery was not invoked.** The available legitimate browser session returns **401** both before and after deployment; the supported sign-in dialog is available and browser vault contains **no saved logins**. No authenticated endpoint-specific client configuration was supplied. There is no documented unauthenticated operator substitute. User must sign in through the supported browser/iPhone pairing flow in the execution browser; do not extract sessions from stores, mint credentials or hand-edit the job. Additional-usage authorization remains resolved for this one plan; do not ask for it again.
- **New real paid summary requests: 0. Summary saved/validated: no.** Provider invoice cost was not audited; no cost is inferred for historical attempts. Old rejection subtype remains unrecoverable. Once legitimate authentication exists, follow the bounded recovery procedure above and stop on any new invalid/unknown failure rather than retrying blindly.

Private receipts: `/Users/tinyserve/Projects/KeineMagie-summary-recovery-release-receipts/`, especially `ci/image-receipt.json`, `artifact-evidence.json`, `publication-verified.json`, `preservation-summary.json`, `readonly-summary-result.json`, `live-assets-synthetic-summary.log`, and `deploy-live/20261201T151255-49bd684cf79f/verified.json`. Current release checkout is retained pending owner recovery and parent verification; original dirty checkout remains untouched.
