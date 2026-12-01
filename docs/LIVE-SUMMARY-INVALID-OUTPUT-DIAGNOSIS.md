# Live summary failure: invalid first response

Historical read-only diagnosis checkpoint. Additional-usage consent was subsequently given; the implementation, tests and mandatory post-push review/release boundary are recorded in `SUMMARY-RECEIPT-RECOVERY.md`. The original forensic limits below remain unchanged.

## Verified scope

- Fresh remote main: `b77ae08e59293831afad50d545ca513032d37f1a`.
- Running backend OCI source: `5f425e25cea847f2e16628af9de4cde944398b9f`.
- Isolated worktree `KeineMagie-live-summary-diagnosis`, branch `fix/live-summary-diagnosis`. Original dirty checkout was not modified.
- User screenshot has “Ещё не создано” and generic summary-attention text, with no recovery action.

## Actual durable state (read-only)

Network-disabled, read-only volume mount, UID/GID 65532, all capabilities dropped. No provider/identity stores, credentials, logs, episode identities or transcript text printed. First root-UID read was denied; retried as the actual service UID without changing permissions.

Two jobs, both completed. One has 2,113 segments/translations and no summary. The only summary-attention job has:

- 1,848 segments and 1,848 nonempty translations;
- `recovery_policy=0`, retained `translation_pending=true`, `resume_pending=false`;
- summary `state=attention`, `error_code=summary_invalid_output`, no result;
- summary work `only=true`, `attempted=true`, zero saved steps;
- exact production `podcastTranscriptHash` matches the saved hash;
- production full-checkpoint predicate passes;
- summary plan contains 12 steps, none saved;
- current exact-context learning-analysis checkpoint does not exist. One owner analysis-checkpoint file exists, but is not the current job/context digest. It is not a recoverable current summary.

The Go audit directly reads JSON and calls pure production hash/plan/checkpoint predicates. It does NOT open the store API (which chmods and creates locks), run workers or call a provider. jobs.json was byte-identical across the audit.

## Confirmed boundary, and what cannot be known

`podcast_summary.go` writes this code only after `learningGenerate` succeeds and either output decoding/grounding fails or reduction citations fail. With zero saved steps, this is the first leaf, so reduction-child validation cannot be the cause. `readPodcastTranslationSSE` only succeeds after HTTP 200 and a consistent nonempty completed-response text snapshot. Thus the persisted state supports **a received first response rejected by the local schema/grounding validator**, not an authentication, queue, translation, model-discovery or network-timeout failure.

The validator collapses schema/JSON, citation and unwanted-recommendation errors to one error. The caller persists only `summary_invalid_output`, not its subtype or rejected response. The original response is not a saved summary/checkpoint and the request sets `store:false`. No retained response receipt/retrieval ID exists in the summary schema. We therefore cannot identify which validation rule failed or reconstruct a valid summary without guessing or making another provider request. Provider billing/settlement was NOT audited; a completed response is not proof of invoice cost.

The previous `31480aa` hotfix got the operation past its old pre-dispatch failure. It cannot fix this different post-response rejection. Retained translation uncertainty is not currently preventing the summary worker.

## Local verification, no production mutation

`go test -count=1 -run '^TestSummaryInvalidFirstResponseLiveStoredShape$' -v .` PASS: two synthetic cases, schema-invalid and ungrounded citation, produce the same exact relevant durable shape through explicit POST → store reopen → scheduler claim → worker → GET. Both make exactly one synthetic summary request, no translation request, then reject another explicit POST with 409 `summary_outcome_unknown`. Restart/recovery/claim leave the terminal job and attempted marker byte-identical, with zero resend.

This test explains why the stored generic code cannot distinguish the actual invalidity. It does not claim either synthetic response was the user's response and does not prove production generation works.

## Recovery boundary / precise remaining decision

There is no saved valid summary to publish and no supported current action that can safely resume this row. The existing POST intentionally blocks the attempted marker, including invalid-output cases. Do NOT clear it, remove the job, retry translation, or reinterpret frustration as consent for another paid call.

An actual new summary attempt needs explicit user consent acknowledging additional provider usage. Any implementation must retain an immutable record of the rejected attempt, distinguish a known completed-but-invalid response from unknown outcome, fence same-episode twins, preserve all translation data/markers, and submit only after a fresh explicit action. Do not promise this is already supported. No production code change, release, paid request, cap/hold adjustment or user-data mutation was performed in this diagnosis.
