# First-handoff decision: existing binary cannot positively drain

## Outcome

The release gate is an engineering blocker, not a denied tool approval. Do not run the prepared `deploy-combined.py`: its top-level guard remains in place. Do not push the paired feature, publish its image, or dispatch iOS before a preservation-safe backend handoff is established.

Fresh production inspection on 2026-11-29 confirms source `cb114fce341425b741f54c9478dd70c3e1a14806`, image `sha256:78a8ff8598aa96d67b1e2b83d07b8ca24f90f2ae7208f011eabb386eb971bc6b`, container `b9bffb1e6b70e58849900f6f348778dd4be614f7ba3e2f70f2682219915a9974`, running. Public HTTPS health returned 200; unauthenticated `/v1/history` returned 401. The retained combined source is `e4a9332711be8239dd9dfc9df26eb60e5ab73734`. Remote main remains `8563838e300b0593cfc37e007c8814504b58d1a4`.

## Exact-image reproduction, not a timing-based idle inference

`reproduce-deployed-drain.py` ran the **actual image, default entrypoint and nonroot user**, with a disposable Linux volume, synthetic WAV/job, synthetic loopback TTS/recognition peers, and Docker `network=none`. There were no production mounts or credentials and no paid traffic. Both an actual `/tts` handler and actual background `podcastService.process` reached blocked peers before the signal. Explicit control files released the synthetic operations; delays only polled observed events and were never treated as safety evidence.

Final evidence: `exact-drain-20261129T220439Z/result.json`.

- SIGTERM exited 143 in 0.053 seconds while both peers were unfinished.
- Durable job remained `transcribing` after exit.
- Restart of the same image automatically re-entered transcription with attempts 1 → 1, without a new HTTP admission for that job.
- Synthetic peer failure was then explicitly released and persisted before removing the fixture containers. Synthetic evidence was retained. Earlier harness failures and the root-user exploratory run were retained, not passed off as the final exact-user run.

The `/tts` path is a real handler in the exact binary but **not enabled in live configuration**: sanitized readback found both legacy token and API-key values absent. This repro is not a claim of live legacy TTS availability. The simultaneously exercised podcast runner is configured in live production. No production job was interrupted.

## Source audit

At exact deployed revision:

- `main.go:74–109`: no signal handler, no `http.Server.Shutdown`, no handler/worker join. Its retention ticker has no runtime stop/join channel. The deferred feed cancellation is not run by the default terminating signal.
- `podcast_worker.go:30–48,99–148`: worker uses `context.Background`, election flock is held for its entire lifetime including idle, startup recovery precedes polling. Environment switches are read at initialization, not runtime pause mechanisms.
- `podcast_refresh_scheduler.go`: its internal batch joins do not expose global maintenance control; the scheduler can acquire new claims after an ingress fence.
- `podcast_resume.go:27–49`: interrupted claims are requeued conservatively. Recovery is not completion and can cause later background execution.
- Auth locks are released before whole handlers return. Already-authenticated handlers can create new durable owner/request paths later; provider channel locks are invisible to flock scans. Blocking store flocks are not joined by socket disappearance or context cancellation.
- Spoken intents/dispatched receipts, Dictation holds, Coach claims, translation receipts and playback receipts must stay intact. No reset/refund/retry follows merely from a restart or apparent inactivity.
- Exact deployed-source offline regression run passed: `deployed-uncertainty-tests.log` (5 top-level tests, 15.654s under race). Spoken prepared/budget-intent/dispatch-intent cuts and Dictation settlement replay retain conservative accounting. **Podcast translation recovery is materially different:** `TestPodcastSIGKILLRecovery/translation` explicitly verifies that an interrupted batch is sent again (`providerCalls == 3`, repeated segment ID 64). Those were synthetic local fixture calls, not live provider traffic. Therefore an authorized maintenance stop must NOT be followed by blindly enabling startup processing of ambiguous podcast translation work. Preserve the record and keep replacement admission fenced until that recovery risk has its own reviewed handling/explicit owner decision. A source test passing recovery does not establish no-repeat semantics.

Independent audit: `drain-bootstrap-independent-review.txt` agrees no existing global positive drain path was found. Scheduled no-use reduces fresh foreground work but does not prove already-admitted work or schedulers have stopped.

## Actual deployment service constraints

Installed `tinyserve` is v0.1.21. Its exact tag source was fetched into the `tinyserve-*` evidence files. `internal/api/api.go:833–889` regenerates configuration, pulls, performs Compose Up, then automatically restores prior configuration on health failure. It has no application admission/drain handshake. `--timeout` is a health-wait timeout, not an application completion acknowledgment. The registered service still says `keinemagie:local`, while production uses an explicit pinned image through the established original Compose base plus durable override; the private-worker override is not automatically loaded by `tinyserve deploy`.

Therefore blind `tinyserve deploy` is not safe or equivalent to this service's current configuration. A larger stop grace period does not change existing signal behavior. Do not invoke generic rollback: pre-camera typed writers are not preservation-safe after camera fields become writable. Preserve original Compose base, worker/unrelated container IDs, mounts/security/routing/environment and pin only a reviewed forward recovery image. This audit did not change the service registry or orchestrator.

## Unavoidable first-install decision

**Under the current prohibition on interrupting jobs, leave production running.** New drain code cannot retroactively give `cb114fce` a completion acknowledgment. A scheduled maintenance window alone is not a mathematical solution to that bootstrap gap.

The smallest honest question is: **“For the first installation only, do you authorize a scheduled maintenance window with possible interruption of already-admitted foreground/background work, preserving all uncertain receipts and holds, or must replacement remain deferred?”** A useful scheduling follow-up is the chosen window. This is permission for a changed operational risk, not a request to bypass review.

Even with that permission, first establish an independently reviewed exception runbook: fence every ingress route, prevent unintended old-generation restart, inventory authoritative outstanding jobs/claims/intents without rewriting them, obtain fresh recoverable backups and configuration baselines, define exact conservative recovery/no-auto-paid-retry behavior, prove the forward artifact and preservation checks in isolation, and arrange supported explicit backend-only Compose application with no old-writer fallback. If these cannot be met, stay blocked. Do not call interruption “graceful drain,” use a lock scan as completion proof, or infer permission to kill jobs from ordinary release authorization.

## Future drain implementation

An isolated worktree `/Users/tinyserve/Projects/KeineMagie-drain-bootstrap`, branch `fix/positive-deployment-drain`, carries the scoped future lifecycle implementation and tests. It is separate from the accepted feature source and does not authorize the first production stop. Its integrated future code is independently approved (`drain-code-final-review.txt`), full Go race passed 176.373s, full vet passed, and targeted drain tests passed ten repetitions. The actual future Linux arm64 executable passed event-controlled isolated runtime verification (`future-drain-20261129T222037Z/result.json`): no ACK while handler/worker active, matched ACK after both returned, persistent fence, explicit TERM exit 0, restart rejected. Rebuilding final source produced a byte-identical executable. The peer was synthetic, not real ML; this is not a registry/release artifact or bootstrap proof. Native/browser source is unchanged; existing acceptance is reused.

## Preservation

`drain-preservation-before.json` is a fresh read-only observation, **not a quiescence proof**: original dirty checkout 309 file hashes; production `/app/data` 78 durable file hashes, other named-volume hashes and configuration fingerprint; separate Coach cap 10,000,000 micro-USD. Dictation remains independently capped at 10,000,000 micro-USD in source. Final readback confirmed the same live container/image, original HEAD/status and all 309 original dirty-file hashes, configuration and separate budget/hold/key hashes. The only changed durable-file hash is `podcasts/jobs.json` while the live scheduler remained running. These are read-only non-atomic observations; no all-stores-byte-identical claim or attribution of individual job-object changes is possible from file hashes alone. Public health remains 200/private history 401. No production-changing command, source publication, workflow dispatch, paid acceptance call, ledger reset or old-image rollback was performed.
