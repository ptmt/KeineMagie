# Explicit summary / retained translation hotfix — 2026-11-30

## Confirmed regression

Live source was verified as `d03f8f9f67b84e3ae7ef5e1b0abc9d2177268ce6`; fresh main/documentation base `c9f67f45a33173b6053d253024b55b5eb11d2f04`.

Network-disabled read-only volume inspection found two jobs: completed 2,113/2,113 and failed 1,848/1,848. Both passed the complete source/timestamp/translation checkpoint predicate. The affected row retained translation uncertainty, resume-pending, complete recognition, and summary pending/only; summary attempted was false and saved summary steps zero. No owner IDs, transcript text, credentials or provider payloads were exposed.

An explicit summary POST requeued a legacy (`recovery_policy=0`) completed job. On the following read, the legacy interrupted-translation heuristic manufactured a translation uncertainty flag from that queued state. Scheduler claim then rejected the independent summary before any provider request. A subsequent summary POST required root `completed` and therefore returned 409 for the now-failed job. The browser collapsed that POST failure into its generic load error.

## Scoped repair

- Complete checkpointed summary-only jobs do not acquire a new legacy translation-uncertainty flag and are admitted independently of translation resend fences. Existing uncertainty flags are never cleared.
- A fresh explicit summary POST may recover the narrowly identified terminal failure after complete checkpoint validation. No startup, view, refresh or automatic recovery queues the failed row.
- Summary uncertainty is fenced across same-owner/source historical twins both at POST and claim. Completed/active twins reject with an actionable conflict before queuing. Source-hash, owner and durable claim barriers remain in place.
- Typed summary POST/storage/source/queue errors and five-language copy are separate from analysis GET failures. Actual pending/uncertain work cannot be resubmitted. The affected fully translated row displays stopped summary creation, not translation failure, and offers explicit continuation.
- Existing installed native DTOs remain unchanged: no field removals, type changes or new state enum values. This release has no native changes/build/upload; the independent native-parity worker owns that release. KM-005 and AP are untouched.

## Deployment preservation

The affected terminal row retains `resume_pending=true`. The runner previously quarantined it although both recovery and claim ignore failed rows. A narrow byte-preserving classification exception now requires the exact terminal summary-rejection shape **and a positive matching generation ACK**; clearance rechecks that generation. Missing/stale/operator-reset ACKs still retain the barrier. The exception changes no job bytes, translation markers, summary identities, holds or budgets and cannot reuse bootstrap consent. All existing preservation, serialization, ingress and no-old-writer rollback gates remain.

## Verification

- RED on the exact deployed-source Go overlay: 1,848-segment completed legacy → explicit POST → claim produced `provider_outcome_uncertain`; retained failed row POST returned 409.
- GREEN synthetic provider wire through production POST/worker/GET: 1,848-segment summary completes across its bounded plan, zero translation resends; historical uncertainty retained. No live paid acceptance was run.
- Tests cover historical uncertain/completed twins, interrupted summary receipt retention, source/owner/claim barriers, exact failed-row reopen/recovery/claim/cleanup byte equality, deletion and translation retry refusal, typed source POST and storage GET errors. The old vacuous interrupted-summary assertion now checks the original retained row explicitly.
- Full final `go test -race -count=1 ./...` passed (181.098s); `go vet ./...` passed. An earlier full run failed because a fault-test subprocess compiled while this task was still editing test imports; the unchanged-source final rerun supersedes it.
- Node: 251 tests, 250 passed, one existing skip, zero failures. Real Chromium and WebKit synthetic suites: no page errors; each exercises the 1,848-segment terminal pending row, pending/uncertain guards, typed errors, stale owner handling, and five-locale actual-app header/library states. No production API calls.
- Final macOS operator suite: 48 tests passed. Linux operator container exited 0, but its foreground attachment timed out before capturing output; exact-source CI remains the authoritative Linux gate.
- Independent read-only review initially found ACK-binding and completed-twin admission defects; both received RED→GREEN corrections. Follow-up PASS: no remaining P0/P1. Review is source inspection, not independent execution.

## Registry publication / live gate

Hotfix source `31480aabb70b48c47ab0ff12ed31db194a40f4c0` is on remote main. Exact **Build server docker image** CI **46460212963**, job **141994058891**, attempt 1 succeeded at **2026-11-30 16:21:19 UTC**, including the complete Linux operator suite. Registry image `ghcr.io/ptmt/diktat-server@sha256:71bc73dc150e50ab753f7d20e9b2044e64326954bff75714a828869ad5b54eb6` is pulled locally; arm64 OCI revision matches exactly. CI receipt is `/Users/tinyserve/.hermes/cache/scratch/summary-hotfix-ci-46460212963/image-receipt.json`.

**Not yet deployed.** A tool approval is pending for preparing private receipt-script copies and the original-dirty prepublication archive. That dependency was not retried or bypassed. No maintenance fence, production state mutation, old-writer restart or paid call occurred. Public health remains 200 and protected history 401 on the old source. After approval: prepare private evidence, run the exact registry artifact drain/handoff fixtures using the reviewed current runner, then normal ACK-bound deploy and full source/assets/preservation readback. No further product decision or spending authorization is requested.

## Owned release TODO

- [x] Isolated fresh-main worktree; original dirty checkout untouched.
- [x] Reproduce exact regression and verify isolated repair.
- [x] Independent backend/ops review and browser/race gates.
- [ ] Exact CI registry artifact and isolated real-image drain/handoff acceptance.
- [ ] Normal ACK-bound `deploy`; fresh six-volume exact preservation and public TLS health/private-auth/assets readback.
- [ ] Record publication proof and brief Obsidian update. No paid canary or unsolicited user summary request.

The user should explicitly continue/create the summary after verified publication. This document does not claim the user's summary has been generated.
