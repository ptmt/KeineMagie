# Camera + Native Episode publication — 2026-11-30

## Runtime identity

- Reviewed source: `da90249fc98b048dfa12745ea43ae38643bdd95f` (normal non-force main push), retaining combined feature `e4a9332711be8239dd9dfc9df26eb60e5ab73734` and future lifecycle baseline `36eed007460e0e107ce2c7a8aeae8ee62aa0dbb8`.
- Server CI `46368732993`, build job `141680376698`, successful exact-digest publication receipt.
- Image: `ghcr.io/ptmt/diktat-server@sha256:192397d3f64697a6721dbb054ce26301be6922da2de9e02102b3022efc860919`.
- Runtime container `e6cfaebcb9ae2dd517845bc5930dd4aa45c4e188da2ffb89d9ff40235c22100d`, started `2026-11-30T06:51:43.336735627Z`; kept ingress-fenced during verification.
- Public HTTPS health **200**, private history **401**, all **36** allowlisted public assets byte-exact to source. Independent fresh probes passed at **07:01:32 UTC** and **07:06:57 UTC**. Source/config/key-selector readback is private; no credentials copied here.

## Authorized first-install exception

The user explicitly accepted the old-generation interruption risk with «разрешаю». Consent was recorded at 06:51:19 UTC; the original reply's exact timestamp was not supplied. This allowed only the first interruption, not ambiguous paid retries, subsequent forced stops or old-writer rollback.

The service-specific managedCompose exclusion was already installed durably and verified against binary, launcher and launchd hashes. It excludes this service from unsafe generic tinyserve mutation/rollback paths. This deployment used the explicitly reviewed service-specific Compose runner, **not** a claim that ordinary tinyserve deploy supports drain. Unrelated containers, private worker, mounts, routing and configured secrets were preserved.

The runner fenced ingress, imposed the startup barrier, consumed its canonical one-time ledger, issued one TERM, verified exit/writer exclusion, then held Linux advisory locks through fresh six-volume backups and conservative classification. Two podcast jobs were terminal; none required active-work quarantine. Two uncertain foreground receipt files remain preserved; no automatic resubmission, refund, budget reset or inference-completion claim follows from this maintenance.

The root helper wrote a one-use launch intent before clearing the maintenance marker. The exact new nonroot artifact consumed it under the lifecycle lock. Future generations retain persistent restart protection and require matching running/fenced/complete ACK plus explicit offline release. No old-generation completion receipt was fabricated.

## Actual preservation exception and forward recovery

The initial runner stopped verification after startup because **one Coach JSON byte hash changed**. Original files/backups and the failed receipt were retained. Independent review approved a separate forward-only verifier, not another bootstrap attempt:

- Exact file path hash and before/after byte hashes pinned; duplicate-free, lossless, type-sensitive JSON equality (including exact numeric lexemes) proved serialization order only.
- File size/mode/UID/GID unchanged; every other durable file, paid job, budget, hold and key unchanged at release.
- Exact successor container/start time/generation pinned; relevant configuration, networks, running state and restart identity of every unrelated container rechecked.
- Worker idle, private health/auth and all preservation boundaries repeated before ingress restoration.

The first public probe after edge reconnect timed out and the verifier disconnected edge again. A short-lived explicitly non-routed edge health probe established the actual Host-header proxy route; public HTTPS then returned 200/401. No backend, worker or proxy restart was repeated. The initial failure and subsequent forward verification are both retained.

The original dirty checkout's **309 files**, HEAD and status match its fresh manifest and recoverable tar. Coach transcription remains **$10 per UTC calendar month**, separately from Dictation **$10**. Existing mounted secret selectors remain present and key bytes unchanged. Paid acceptance calls: **none**. After ingress release, ordinary legitimate runtime writes are possible; the preservation assertion is bound to the recorded release checks, not a claim that live stores never change.

## Verification and client scope

- Fresh full Go race: PASS, 175.650s; full vet PASS after the handoff change.
- Operator fixture suite: 39 tests PASS on macOS and actual Linux Python 3.12 container; hosted Ubuntu CI also passed.
- Exact registry executable: event-controlled HTTP + worker drain, no premature ACK, generation-matched ACK, explicit TERM exit 0, persistent startup refusal.
- Exact registry handoff: attachment-parent SIGKILL before/after clearance, root→UID65532 ownership, unowned/wrong-token/concurrent/replayed starts refused, ambiguous synthetic job/hold bytes preserved, private-network health 200/auth 401. Synthetic only, no production credentials or paid peers.
- Accepted native/web source is unchanged; existing Camera/Episode UI acceptance is reused. Hosted iOS push-validation `46368733055` passed full discovery/Core/unsigned build/effective plist.
- Physical camera capture, live provider vision/recognition, owner inference, Apple processing and tester availability are not claimed.

## Apple publication

Exactly one authorized publish dispatch: **46370572699**, attempt 1, exact source above, after verified compatible backend. Validate job **141686183033**, upload job **141690029281** both succeeded. Actual Apple **UPLOAD SUCCEEDED — 2026-11-30T07:17:36.5355980Z**, app **1.0 (2880.71.1)**. Archive/export markers were also verified in the exact job log. Processing and tester availability remain unverified. Receipt: `publication-apple-46370572699.json`. Do not dispatch a duplicate.

## Evidence and operating boundary

Private root: `/Users/tinyserve/Projects/KeineMagie-camera-episode-receipts/`.

- `server-publication-46368732993/image-receipt.json`
- `artifact-evidence-da90249.json`
- `registry-drain-20261130T064913Z/result.json`
- `registry-handoff-20261130T065013Z/result.json`
- `bootstrap-execution-authorization.json`
- `bootstrap-live/20261130T065135-0da977a1eb2f/INCOMPLETE.json` (preserved initial failure)
- `bootstrap-live/20261130T065135-0da977a1eb2f/verified-forward.json` (successful release)
- `publication-backend-da90249.json`, `public-assets-da90249.json`
- `original-dirty-execution-fresh-309.tar`, `drain-preservation-execution-fresh-before.json`

Do not rerun `bootstrap`, remove lifecycle markers by hand, invoke blind tinyserve deploy/rollback, restart the old writer or restore old data. Restart policy is deliberately `no`; a host restart is fail-closed and requires the reviewed lifecycle procedure. Before a future release, incorporate the demonstrated serialization/edge-probe handling in the operator workflow under review; do not weaken preservation checks. Retain the pinned forward artifact and all original snapshots indefinitely. KM-005, AP and other applications are outside this release.
