# Podcast read wall and durable waiting — implementation history

**Published 4 December 2026:** exact `eff417ba0e04b19109e7b31d6b1535e9882a58cb`
received distinct post-push Codex APPROVED, was fast-forwarded to main and
verified on the actual CI registry image. See [publication and current limits](PODCAST-QUEUE-PUBLICATION.md).
The rejected b6a24f52 and earlier candidate-only/pending statements below are
historical evidence, not current release status. Final summary owner-two removal
retains global32; no automatic paid generation is authorized.

Base `7ec11f55b1b63be537cd64293daec045dcb6767e`; branch
`fix/podcast-queue-read-pressure`; fresh owned worktree only. No applicable
AGENTS.md was found in the worktree or ancestor directories. Read the shared
TODO and podcast web, quota, resilience, refresh, checking-flash, Kribbel and
coherence contracts. Own NEW TODO row: `KM-PODCAST-QUEUE-READ-PRESSURE`.

## Diagnosis before production changes

The screenshot contains only “Подкасты” and “Слишком много запросов.
Попробуйте позже.” It establishes a generic 429 presentation, not its endpoint,
request method, owner, timing or upstream cause. No production credentials,
private prose, application logs or stores were read. Repository ops has a
publication/lifecycle workflow, not an established allowlisted aggregate
request-rate diagnostic; no ad hoc production probe was substituted.

Ranked hypotheses, with falsifiable predictions:

| Rank | Hypothesis | Prediction and local finding |
| --- | --- | --- |
| 1 | Library GET local shared limiter (IP/auth vs owner) | Exact `GET /v1/podcasts` returns generic 429 after other podcast traffic consumes the minute bucket; no POST/provider required. Proven locally. `podcastService.handle` authenticates first, then uses **owner**, not IP, plus `podcasts` as the shared key. Subscription reads, detail, artwork and mutations all consumed its 60/minute budget. Same-IP second owner remains readable. Auth endpoint throttles do not wrap this GET. |
| 2 | Admission POST concurrency | Third distinct explicit job returns typed `podcast_active_limit`; library GET remains readable. Separately reproduced: queued jobs were counted against the two-active admission gate. This is a requested queue behavior defect, not evidence for the screenshot. |
| 3 | Provider HTTP429 | Requires admitted processing/provider traffic and persisted job failure/recovery evidence. Library GET does not forward provider 429: worker readiness changes only `worker_available`. No provider failure was inferred or paid probe made. |
| 4 | Frontend refresh storm | Network trace would show excess overlapping GETs or repeated activation/poll chains. Existing library load was already single-flight and normal polling bounded. Detail GETs were not coalesced; Retry-After was discarded and polling stopped on any read error. Those local defects were reproduced; an actual user storm remains unproven. |

## Vertical RED / GREEN receipts

Before the corresponding production edits, executed these tight tests:

- `cd server && go test -run '^TestPodcastLibraryReadPressure$' -count=1 .`
  **RED:** `library wall at read 1: status=429 body={"error":"podcast rate limited"}`.
  Test uses the actual authenticated handler and exact wall endpoint, exhausting
  shared traffic first; no worker/provider network. Final GREEN additionally
  covers artwork fanout, preserved read cap/Retry-After, 401 priority, another
  owner on the same IP, minute-window expiry, and zero jobs/budgets from GETs.
- `TestPodcastAdmittedJobsWaitDurably` **RED:** `explicit job 3 must wait durably:
  Two podcast preparations are already active; wait or cancel one.`
  **GREEN:** four accepted identities persist across reopen; fifth is rejected;
  foreign cancellation fails, canceled jobs never rearm, other jobs claim once.
- `node --test web/tests/podcast-read-pressure.test.mjs` initially **0 pass / 3
  fail**: Retry-After absent, no read-recovery timer (`0 !== 1`), duplicate detail
  requests (`2 !== 1`). All three turned GREEN before extending the next slice.
- Dequeued retry **RED:** owner switch issued reads (`4 !== 2`). **GREEN:**
  timer-generation fence also covers pause and pending cancel. Late detail and
  library responses cannot restore queued state over a cancellation.
- Post-cancel detail coalescing **RED:** a new read joined the old generation
  (`1 !== 2`). **GREEN:** coalescing keys include read generation and obsolete
  429 responses cannot install a cooldown after cancellation.
- Header-level 401 **RED:** stalled error body left phase `loading`, expected
  `guest`. **GREEN:** headers synchronously clear private rows and invalidate
  sibling 429/backoff before body completion.

Final focused Go output and browser/Node/full-race receipts are in
[evidence](evidence/podcast-queue-read-pressure/). The full Node output includes
all eight new read-pressure tests. No baseline failures are called successes.

## Scoped behavior

- `server/podcast.go`: independent **60/minute per-owner** read, artwork and
  mutation buckets. The aggregate HTTP allowance is intentionally separated by
  traffic class; this is not unlimited reads. Each rejection has a typed code
  and a `Retry-After` matching the existing fixed minute window via
  `server/provider.go`. Authentication still precedes rate checks; Origin,
  browser-cookie/native-bearer separation and mutation CSRF remain intact.
- `server/podcast_admission.go`: queued identities no longer reject ordinary
  explicit admission at two active jobs. Reuses `jobs.json` and the existing
  file lock, FIFO claim scan, global worker flock and synchronous one-job
  `runBatch`; no second queue, goroutine pool or increased processing parallelism.
  The legacy `max_active:2`/`active` wire fields are retained for compatibility;
  `active` still includes waiting jobs and is no longer an admission ceiling.
  Actual execution remains one global worker. Daily **4**, retained owner **30**,
  global unsettled **32**, global retained **500**, audio/store ceilings and all
  attempt, personal budget, provider and cost accounting remain unchanged.
- Duplicate identity still precedes readiness/admission under the durable lock.
  Unknown paid attempts are never automatically resent. No worker/recovery,
  summary, Kribbel v1/v2, bootstrap, compact reader or coherence code changed.
- `web/core.mjs`: owner-scoped in-flight GET coalescing; Retry-After seconds or
  HTTP date preserved. Read 429 keeps loaded rows and retries reads only, with
  5/10/20/40/60 second fallback plus up to 999ms jitter, never earlier than the
  server window. At most five automatic recoveries and the existing 120-round
  bound. Windows over ten minutes stop automatic timers instead of being
  shortened. Manual activation/read cannot bypass an unexpired cooldown.
  Pause/hidden/owner/cancel/generation boundaries fence timers and responses;
  401 headers clear private data first. No mutation/provider request is retried.
- Existing Russian **“В очереди”** is used only for a server-accepted `queued`
  job. No positions, admission promises or queued work are invented from GET
  errors, views, RSS discovery or rejection responses.

## Prior candidate acceptance (before presentation correction)

- Full Go production-source race suite: `go test -race -count=1 ./...`:
  **PASS**, `ok diktat/server 229.941s`. Final additional/extended HTTP tests
  separately ran under race: **PASS**, `ok diktat/server 1.945s`.
  `go vet ./...` and `git diff --check`: PASS.
- Real HTTP synthetic burst: 16 concurrent submissions for four distinct
  identities => exactly **4 durable jobs / 4 admissions / 4 readiness checks /
  0 provider calls**; duplicate replays coalesce. Fifth rejected at daily cap;
  cancellation after the decoded response does not remove accepted work;
  reopen/startup preserves jobs; claim/cancel settles each once, with no later
  claim. This historical test does not prove a lost acknowledgement or real
  worker drain; the hardening below supplies separate acceptance. Existing 20-request
  same-identity burst, readiness-order, owner/guest, Origin and CSRF tests pass.
- Full Node: **291 tests, 290 pass, 1 existing skip, 0 failures**.
- **Unmodified existing** `web/tests/podcast_refresh_browser.py`: PASS in
  Chromium + WebKit, eight light/dark × narrow/desktop configurations, plus
  pending/partial/error/success, CSRF, POST-before-GET and zero AI admission.
- New `web/tests/podcast_read_pressure_browser.py`: PASS in both engines at
  390/light and 1440/dark. Actual initial GET wall recovers automatically,
  loaded list survives later 429, route churn sends no GET during cooldown,
  no automatic POST, four explicit preparations display Russian queued status,
  fifth rejection creates no job, explicit cancel settles, no overflow/page
  errors. All APIs synthetic; non-local requests blocked. No paid dispatch.
- Personally inspected real screenshots: Chromium mobile retained wall/accepted
  queue, WebKit desktop dark retained wall/accepted queue, and existing refresh
  mobile/desktop captures. Four representative PNGs are committed with receipts.

Initial full HTTP run required supported escalation for localhost binding.
Initial browser environment had no Playwright module/matching WebKit; installed
only into ignored `.build/podcast-queue/`. Initial new browser harness selected
an overflow menu for an active row; corrected the harness to the actual existing
Russian `Отмена` button, then reran all four configurations. These are harness
failures, not hidden product successes. Temporary test-generated lock/pycache
files were removed; no other worktree or old PTY touched.

## Publication and limits

- [x] Local diagnosis, RED/GREEN implementation and synthetic acceptance.
- [x] Own NEW shared TODO row and repository diagnostic/evidence.
- [ ] Distinct **parent independent post-push gate**, exact candidate SHA review.
- [ ] Parent-controlled integration/publication only after that gate.

This candidate is not deployed and does not establish recovery in the screenshot
session. No actual provider 429 or real signed-in production journey was tested.
No native/iOS build, production read/mutation, paid call, main push, deployment,
quota reset, provider reconfiguration or saved-result rewrite was performed.
Only the named candidate branch is authorized for a non-force push. The coordinator
exclusively owns external TODO consolidation; this correction writes repository
evidence only. Exact remote SHA verification is returned in the completion response.

## Read-waiting presentation correction from c3769ff

The prior browser assertions explicitly expected the generic red 429 message.
Their PASS proved recovery behavior, not removal of the reported presentation.
The retained historical wall PNGs and receipts above remain evidence of that
limitation. The original production screenshot incident remains unproven.

Before implementation, changed the **actual Chromium UI assertion** to require
`Повторим загрузку автоматически.`. It failed against the exact old wall:
`Actual value: Слишком много запросов. Попробуйте позже.` and
`class="error-text"`. The first sandbox attempt failed on localhost binding;
the supported escalated run produced the genuine UI RED. Both receipts are
retained in `evidence/podcast-queue-read-pressure/ui-correction/`.

The correction retains the read failure internally. A neutral waiting status is
shown only when a bounded automatic read retry is actually scheduled (or its
read is running). Cold reads retain the same three existing skeleton DOM nodes;
loaded feeds remain visible. Russian copy is concise:
`Загружаем подкасты. Повторим загрузку автоматически.` No GET error is labeled
`В очереди`. That label still requires a durable accepted queued job.

Only untyped or `podcast_read_rate_limit` GET 429s qualify. Provider and hard-cap
codes, mutation rejections (including a rejection overlapping read recovery),
and refresh failures stay errors. Exhausted budget, unsupported long cooldown,
unavailable timer, pause, owner change, and cancellation remove the retry
promise. Exhaustion keeps phase `error` and the actionable genuine message;
there is no indefinite skeleton. Cancellation prevents cooldown rearm after
settlement. Explicit later reads still honor cooldown. The existing five-retry,
120-round, jitter, 401 clearing and generation fences remain; zero autoPOST.

No Go source or Go test changed in this correction. The already tested removal
of the former two-active admission gate is intentionally retained: ordinary
explicit operations wait durably. Legacy `max_active:2` is a compatibility
field, **not an enforced ordinary import/retry admission cap**; `active` includes
queued jobs. The separate summary-continuation handler still enforces its own
cap, described below. Daily4,
owner storage30, global unsettled32, global storage500, provider/cost safeguards
and the single global worker remain unchanged. No further cap was expanded.

Final-source verification receipts and settled PNGs are in the correction
subdirectory. Full Node: **294 tests, 293 pass, 1 existing skip, 0 failures**.
Focused actual Go handler race tests: **PASS (1.835s)**; vet: **PASS**.
Both actual Chromium/WebKit browser harnesses cover four pressure and eight
refresh configurations respectively. Browser APIs are explicitly
synthetic and block external hosts; they are **UI proof, not integrated
Go+browser proof**. Actual Go handler tests separately cover admission/queue
behavior. The previous full Go race receipt remains applicable because all Go
source/tests are byte unchanged; that multi-minute suite was not repeated.

Coordinator-reported safe production metadata (not independently read here):
container `fed190c7992e`, OCI revision
`1f7d75b644e3ed037e11067cd85ffc42fd2bb279`, health 200 / podcast guest 401,
public `core.mjs` bytes equal base `7ec11f5`. This is separate provenance,
not private traces or evidence of the original screenshot cause. No production
access or paid calls were made here. No main push or deployment; independent
parent post-push review remains pending.


## Final acceptance hardening from 65005e2

Changes in this hardening are tests and repository evidence only. Production
Go/web sources remain byte identical to
`65005e29a003a99ac3a6ddfd7b862ada163f67a7`. No regression required a policy or
production change. The earlier exact-production-source full-race and browser
receipts remain retained evidence; **no new full suite or browser run is
claimed**. The new Go test file was not part of that earlier full-suite run.

New bounded tests in `server/podcast_queue_acceptance_test.go`:

- `TestPodcastWorkerFIFOFailureDrainStopHandoff`: four distinct store admissions,
  real `p.run` ownership/startup recovery, OS worker flock, `runBatch`, `process`
  and durable settlement. The first synthetic source blocks longer than one
  scheduler tick; the other three stay `queued` with zero worker attempts and a
  second service with a freshly reopened store cannot acquire ownership. Fence
  the first lifecycle, release its current batch and join it; the standby then
  acquires ownership and drains the remaining pending jobs. Exact source order
  equals admission order, each source is invoked once, maximum simultaneous
  source work is one, all four finish with one attempt and the deliberately
  supplied terminal failure. A synthetic retained completed result is readable
  through authenticated library GET and detail GET while blocked and after
  drain, with identical transcript/translation. Final reopen and future claim
  find no runnable work. This is **failure-drain proof**, not four successful
  imports. Admissions here use the real store API; HTTP admission is separately
  tested. Handoff uses two in-process services and actual flock descriptors,
  not SIGKILL or two OS processes. Existing subprocess evidence is not expanded.
- `TestPodcastWorkerCheckpointSuccessDrain`: actual `p.run` recovers the existing
  fixture's interrupted translated-transcript checkpoint, claims via `runBatch`
  and completes through the production worker using one synthetic summary
  response. Reopen preserves the completed summary and identical segments;
  worker attempt count does not increase on resume and no future claim exists.
  Source and recognition calls are forbidden. This proves checkpoint success,
  not fresh audio decoding, real recognition, or provider inference quality.
- `TestPodcastHTTPLostAdmissionResponseReplay`: real authenticated handler commits
  a new admission into a private response recorder, then the loopback wrapper
  hijacks/closes the socket without sending headers or body. Client `Do` returns
  a transport error and no response. Reopen and replay return the identical job;
  durable store bytes stay identical, with one job, zero worker attempts, one
  daily reservation, one readiness call total and zero provider calls. No
  scheduler runs in this test. This is a deliberately injected lost acknowledgement
  after commit, not a cancellation after decoding a successful response.

All external-looking fixture URLs are inert identities or intercepted synthetic
transports. Only the lost-response client uses a loopback listener. No production
or paid traffic, production data access, saved-summary rewrites, or external
TODO/Obsidian edits occurred.

The initial new-test race invocation passed failure-drain but failed to bind the
loopback HTTP listener under the intact sandbox (`operation not permitted`). The
supported approve-for-me escalation enabled the loopback test; all three then
passed. After adding authenticated root-library assertions, the final focused
race receipt includes all three new tests and six existing handler/store tests.
Final result: **9 top-level tests + 5 security subtests PASS**,
`ok diktat/server 9.471s`; `go vet ./...` and `git diff --check`: PASS.
See `evidence/podcast-queue-read-pressure/acceptance-hardening-focused-race.log`;
`acceptance-hardening-race.log` records the preceding three-test pass. Vet output
is in `acceptance-hardening-vet.log` (empty on success). No test failures are
silently counted as passes.

**Remaining separate cap:** `server/podcast_summary.go` still returns
`summary_queue_full` when `ownerActive >= 2` or global active jobs `>= 32` for
summary continuation. This cap includes queued jobs. The ordinary import/retry
queue fix does **not** remove all podcast caps. Summary/coherence/recovery policy
is untouched. Authentication, Origin/CSRF, daily4, owner storage30, global
unsettled32, global retained500 and cost/provider safeguards remain intact.

Only this candidate branch may receive the non-force push. The parent must
perform an independent post-push gate against the returned exact remote SHA;
this hardening does not satisfy that independent gate and authorizes no main
integration or deployment.


## Post-push corrections from b6a24f52 — in-review, unpublished

Read the exact reviewer verdict, review, reproducer JS and JSON before changes.
Sole Codex implementation writer; no delegated or independent author review is
claimed. Starting branch HEAD was `b6a24f52b6a50d7236c14459ecd67a33cf20263c`;
remote main remains `7ec11f55b1b63be537cd64293daec045dcb6767e` at pre-push check.
No applicable worktree or ancestor AGENTS.md exists. Compact/lazy, Kribbel and
summary v1/v2 coherence contracts remain present; their source was not edited.

Each regression was added to production tests and run RED before its fix.
Raw receipts remain in scratch under `podcast-correction-*`. Repository log
copies normalize trailing whitespace only. Receipts are in [postpush-correction evidence](evidence/podcast-queue-read-pressure/postpush-correction/):

| Vertical | RED | GREEN behavior |
| --- | --- | --- |
| Read429 then503 | `mixed-red.log`: zero-delay retry | One failed library round consumes one recovery, across all-503 and alternating failures; five recoveries maximum, positive bounded fallback, no automatic POST. |
| Late GET429 after daily rejection | `action-red.log`: reset message replaced | Action error survives either completion order and successful later reads; neutral read waiting cannot hide it. |
| Held GET, cancel A, B queued | `cancel-red.log`: fresh read count 4 instead of 6 | Abort/invalidate old GET flight; one current-generation library flight; obsolete finalizer cannot clear it; B retains one bounded poll and canceled A stays canceled. |
| Summary owner-two boundary | `summary-red.log`: 409 at 2 and 31 active | Explicit eligible continuations queue with daily import budget exhausted; global 32 still rejects. |
| Summary/import FIFO | `summary-fifo-red.log`: summary retained old queue position | Atomic continuation admission moves that episode to the existing durable FIFO tail. No new queue or worker parallelism. |
| Cancel during cooldown with another accepted job | `cancel-cooldown-red.log`: zero timers for B | Stop obsolete recovery when no other accepted job remains; otherwise retain one bounded read-only recovery honoring cooldown. |
| Response-specific Retry-After | `retryafter-red.log`, `retryafter503-red.log` | Longer sibling server window wins; subsequent 503 server window also honored. Timer floor is positive even for expired windows. |
| Action rejection versus active-job polling | `action-poll-red.log`: no timer for accepted B | Read error and displayed action error have separate state; retained action rejection does not stall accepted work. |

`server/podcast_summary_queue_test.go` reuses actual summary/worker fixtures.
`TestSummaryQueueLostACKRestartWorkerFIFO` drops an authenticated HTTP response
before any headers/body reach the client, after the production summary handler
commits. A fresh store open and replay leave bytes identical. Actual
`run`/flock/startup recovery/`runBatch`/`process` execute two imports, then summary,
then another owner's import, in exactly that order, with maximum concurrent
instrumented source/summary work one and no duplicate work. Imports deliberately
settle synthetic source failures; summary completes with one intercepted synthetic
summary response. Final reopen retains source/translation and summary, spends no
new import admission for summary, and finds no runnable work. This is not a
fresh-audio success test, process SIGKILL, or real-provider quality proof.

`TestSummaryKnownOutcomeConsentQueuesBehindImports` additionally proves known
received rejection can join behind two imports only with explicit current consent;
unknown outcome/forged consent remain rejected. Original attempted work and
summary receipts, translated segments, translation uncertainty and daily budget
are retained. Reopen/replay neither duplicates nor reorders admitted consent.
Existing guards still enforce holds, retained expense caps, personal budgets,
source hashes, immutable consent history and unknown-send non-replay. No daily,
storage, global-active, attempt, request-size or provider ceiling was expanded.

Final verification:

- Full Node: **300 tests, 299 passed, 1 existing skip, zero failures**
  (`node-settled.log`). New reviewer regressions live in
  `web/tests/podcast-read-pressure.test.mjs`.
- Full Go production-source race: **PASS, 243.325s** (`full-race.log`).
  Focused handler/queue/worker/summary boundary/lost-ACK/restart and v1/v2/single-leaf
  race suite: **PASS, 16.826s** (`focused-race.log`). The subsequently added
  known-outcome consent test passed separately under race, **1.786s**
  (`summary-consent-race.log`); it was not part of that earlier full-suite compile.
- `go vet ./...` and `git diff --check`: PASS. The historical tracked
  `ui-correction/chromium-ui-red.log` whitespace is outside this correction.
- Existing Chromium/WebKit pressure: four mobile-light/desktop-dark cases PASS.
  Existing refresh: eight engine/theme/width cases PASS. Synthetic APIs only.
- Reused the independent reviewer's real Go+Chromium TLS fixture, extended by
  this implementation writer with held-library-GET cancellation and late GET429
  versus daily rejection. Final actual handler/browser run under race PASS:
  **4 durable jobs / 4 admissions / 9 readiness checks / 0 actual provider calls**.
  Readiness is not provider dispatch. A cancels; B is synthetically completed in
  the temporary store and becomes visible via exactly one fresh GET pair while
  the obsolete server snapshot is held; releasing it cannot resurrect A.
  Fifth admission truthfully rejects, and its UTC-reset message survives a later
  held GET429. Cold read recovers with retained skeletons. No real worker runs in
  this browser fixture; real worker evidence is the separate Go test above.
  Sources/overlay and all detailed receipts remain in scratch under
  `podcast-correction-integrated-*`; committed settled Go/browser logs remain
  separate. Personally inspected TLS mobile cancel/B-completed and WebKit dark
  accepted queue screenshots. No live user session or native acceptance inferred.

Preserved setup failures: the first new worker test had a compile-only Hijack
arity mistake; next run hit the expected sandbox localhost bind restriction.
Supported scoped approval enabled the listener. Its first fixture run correctly
hit daily4 because existing fixture setup already used two admissions; the later
import now belongs to a second synthetic owner, preserving daily4. Browser
reruns initially lacked WebKit in the default cache; using the already installed
workspace runtime fixed setup without installation or permission bypass. Final vet including the consent test also required supported approval after
the sandbox denied the existing Go build cache; approved vet passed. Initial
networkless `ls-remote` failed DNS; scoped approved read verified the exact refs.
No denied operation was rerouted through a different executor.

Limits: existing podcast whole-body deadlines were not expanded. Retry budgets
bound completed failures, not stalled bodies. No native build, production access,
paid inference, main push or deployment. Test-created lock/pycache artifacts are
excluded. Other worktrees and original PTYs 655/309 were untouched. Parent owns
external TODO consolidation; this owned repository TODO remains **in-review**.
The new exact pushed SHA requires a NEW DISTINCT parent post-push review and is
not approved or deployed by this implementation report.
