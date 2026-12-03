# Priority incident: Kribbelgruppe import boundary

## Open acceptance / TODO (do not close as the Montag summary repair)

- [x] Diagnose the actual 1582-source / zero-translation record read-only.
- [x] Reproduce and fix the summary/translation continuation boundary locally.
- [x] Independent post-push Codex CLI review APPROVED exact `bcb7e827516f7e8782298327254b52268aa14c33`; static review plus separate verified RED/GREEN receipts.
- [x] Code-only publication verified December 3, 08:25 UTC: normal positive-generation-ACK lifecycle, fresh six-volume/86-file baseline, current completed summaries and every job/budget byte preserved. See [publication and remaining user action](KRIBBEL-PIPELINE-PUBLICATION.md).
- [ ] After release, only the user's explicit Continue translation action may reopen this terminal record. No operator retry, new summary POST, paid probe, quota change or hold release was authorized/executed here.
- [ ] Verify actual saved translation after that action; synthetic tests do not establish user recovery. A later new summary attempt remains a separate explicit additional-usage consent.
- [ ] UI follow-up: distinguish temporary recognition-worker occupancy from configuration failure, and expose the recognized summary rejection before explicit continuation without mutating forensic stored state. This candidate intentionally does not relabel every unknown summary or add an automatic migration.

## Fresh provenance

Investigation started December 3, 2026 at 08:40:52 CET (07:40:52 UTC).
Remote main was freshly fetched at `a622c038c51d8db1865f74752accf87f293fc169`.
Live backend OCI revision remained `2c2158117d00f1a3d5602cff9ce5302fafdec4ae`,
started December 2 at 22:49:23 UTC. Isolated branch `fix/kribbel-pipeline`;
no original dirty checkout, production store, configuration or container changed.

The original recorded 655-file and 309-file hash sets were independently
rechecked and both had zero changed files. No claim is made that historical
aggregate counts form a fresh deployment baseline while the user is active.

## Actual persisted evidence (no private text or identity output)

The target was created December 1 at 20:34:14.691419792 UTC, last updated
20:52:20.824771574 UTC. This is not a new December 3 attempt despite appearing
in the new screenshot. Root `failed / summary_outcome_unknown`; summary
`attention / summary_outcome_unknown`; `attempts=1`, `recovery_policy=1`,
`recovery_attempts=1`, recovery due 20:52:22.858585689 UTC.

- 1582 source segments, zero saved translations; recognition complete.
- Summary work `attempted=true`, one saved step, two response receipts,
  original contract (no replacement-recovery chain, not summary-only).
- Step 0, leaf, received 20:51:39.467347101 UTC, 3879 output bytes, `valid`.
- Step 1, leaf, received 20:51:57.166948837 UTC, 4992 output bytes, `citation`.
- Pure current-source audit: transcript hash matches; work context valid;
  saved step validates against current source/plan; 12 planned steps.
  Full translated checkpoint is correctly false. New narrow received-rejection
  predicate recognizes this record without changing any bytes.

Read-only audit ran as UID/GID 65532, read-only production data mount,
network disabled, all capabilities dropped. It never opened application stores,
read credentials, invoked a worker, or emitted transcript/provider prose.
The planner's first diagnostic invocation rejected the terminal root state;
the corrected audit sets only its local planning copy to `translating` and does
not change durable state or pretend the root is currently translating.

## Confirmed cause and forensic limits

`finishImportTranscript` summarizes before translating. The second summary leaf
was received and locally rejected for citation validation. This is a known
completed-invalid response, not an unknown summary send. The historical code
retained `Attempted=true` intentionally as a paid-attempt fence and proceeded
to translation.

The translation recovery counter/due time establish that translation then
encountered one definite `provider_invalid_output` or `provider_transient`
failure and scheduled its admitted bounded continuation. The specific subtype
was not retained: scheduling clears the root error. Zero saved translations
does NOT prove no translation request occurred. No raw rejected response is
retained, so the precise original citation mismatch and translation response
cannot be reconstructed from current evidence. Billing is not audited.

On the next claim, the summary-uncertain predicate treated any attempted marker
as uncertainty, replaced the known `summary_invalid_output` with
`summary_outcome_unknown`, and failed the entire job before translation could
continue. Claim classification occurs before the recovery due-time check,
explaining why the last update precedes that due time. This is a cross-stage
continuation defect; there is no evidence for attributing it to a user Stop,
process cancellation, or deployment interruption.

## Separate global preparation banner

Configuration names/presence were inspected without dumping values. The one
backend and one private recognizer were running. A correctly authenticated,
versioned, private GET readiness probe initially returned 503 while another
actual user job was transcribing. Worker code deliberately defines readiness
as model-ready AND not BUSY. A subsequent identical probe returned
`200 / version=1 / ready=true / capacity=1`. This establishes transient current
occupancy/recovery, not a persistent missing-worker/provider configuration.
It cannot establish the exact historical occupancy at screenshot capture.
No no-Origin public 503 was used as evidence of a defect.

During the investigation another user import was active and Montag was queued
by external user activity; neither was submitted or clicked by this task.
Do not replace the backend on an assumption that the earlier two-job state
still describes production. Final readback observed both externally admitted
jobs completed: 767/767 with six saved summary steps, and 1848/1848 with 12 saved
summary steps at 08:00:02.567750014 UTC. The latter retains four historical
previous-work nodes (three typed response receipts and the oldest attempted
node without a response receipt). This task did not submit those operations.
Kribbelgruppe remained unchanged at 1582/0 with its original failure timestamp.

## Scoped candidate

The new preparation predicate bypasses only this job's original-import summary
fence when strict receipts prove the rejected current step: complete recognized
source, exact hash/context, valid saved checkpoints, consecutive ordered
response steps, valid digests, nonempty response sizes/models, expected leaf or
reduction stage and allowlisted rejection reason. Replacement attempts,
summary-only work, legacy translation policy, twins, missing/extra receipts,
changed source/context and unknown/inflight outcomes remain fenced.

The summary worker restores only the known failure classification and skips
summary dispatch; all attempted markers, receipts, saved steps and source bytes
remain intact. Translation's independent uncertainty fence still applies.
Terminal jobs are NOT auto-queued on startup/read/claim. The existing explicit
owner retry can continue translation after release; already-admitted scheduled
translation continuations also survive restart. No accounting or retry caps
are changed.

## Verification

- Exact 1582/0 synthetic stored shape failed before the production change with
  `known rejected summary stranded independently admitted translation`.
- Explicit authenticated POST retry -> store reopen -> startup recovery ->
  claim -> real worker -> GET completes synthetic translation without any
  summary resend, retaining summary work digest/source hash.
- GET/startup/claim of the terminal record are byte-identical with zero sends.
- Unknown/missing/stale/extra/out-of-order receipt, changed source/context,
  invalid checkpoint, replacement/summary-only and twin guards pass.
- Independent translation uncertainty remains blocked.
- Definite translation rejection -> already-admitted automatic continuation ->
  reopen/claim completes synthetically without overwriting the summary receipt.
- Full `go test ./...` and focused race tests pass. No real provider acceptance
  or actual user recovery is claimed. No deploy performed; review is pending.
