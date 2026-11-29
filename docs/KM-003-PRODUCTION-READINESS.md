# KM003 — production-readiness continuation

**Spending authorization received:** separate Coach transcription **$10 per UTC calendar month** (`10000000` microUSD), using the existing billed OpenAI credential route. Dictation's independent $10/month allowance is unchanged. The backend/web are deployed and iOS 1.0 (2875.90.23) is uploaded to Apple; see `KM-003-PUBLICATION.md` for the exact completed release boundaries. This does not authorize unsolicited paid acceptance calls.

## Integration and preservation

The original candidate `633277674fa1091115225072f763fbb4236899fc` is integrated in isolated branch `fix/km003-production-readiness`, worktree `/Users/tinyserve/Projects/KeineMagie-km003-production`, on verified `origin/main=dbd3d27ddee8c8d39a44452150c64ae374d9d67a`. That base includes shipped KM002 source `3a115077b8fde7566343bed3b83af265db623b86`. The only cherry-pick conflict combined KM002's scheduler lifecycle field with KM003's independent configuration fields. KM002 source tests remain present.

The original dirty checkout was never edited. A fresh 655-file nonignored archive was created and restoration hashes verified at `/Users/tinyserve/ProjectArchives/km003-production-continuation/original-nonignored.tar.gz`. The original KM003 candidate and KM002 worktrees remain preserved. Only KM003's queue section was updated; KM004 was not started.

## Completed engineering gaps

- Explicit production key-file/provider/model/policy wiring; no ambient credential fallback, invented cap, shared Dictation charge or billing activation.
- Separate durable transcription admission, permanent owner/request identities, conservative unknown outcomes, usage settlement before local validation/auth publication, strict ledger preservation and maximum terminal-storage headroom. See [financial contract](KM-003-BUDGET.md).
- Actual decoder in the final distroless image, read from `COACH_TRANSCRIPTION_DECODER=/app/spoken-ffmpeg` at startup. Decoder configuration alone cannot activate paid traffic.

The decoder is FFmpeg **9.1**, downloaded from `https://ffmpeg.org/releases/ffmpeg-9.1.tar.xz` and pinned to SHA256 `1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433`. Its build is fully specified in `server/Dockerfile`: no autodetected external libraries, network or file protocols; only pipe/fd protocols, Matroska/MOV demuxers and the required AAC/Opus/Vorbis decoding plus PCM output. FFmpeg's LGPL license is included under `/app/licenses/ffmpeg`; the pinned source and build instructions above correspond to the shipped decoder binary.

Original compressed bytes are preserved for explicit transcription. WebM validation reads stdin. Ordinary M4A with a trailing `moov` needs seeking: the parent creates a 0600 file in the private owner directory, **unlinks it before writing any audio**, then passes only the open descriptor as fd 3. Even a pre-unlink crash can leave at most an empty file, not audio. The decoder receives no input pathname and an explicit scrubbed environment. Format, output, thread count and six-second execution limits remain enforced. Pipe/fd allowlists are protocol boundaries, not a claim of an OS exploit sandbox.

An initial real-image test caught the pipe-only M4A failure; the fd implementation fixed it without enabling filesystem or network protocols. Actual final-image acceptance used Linux arm64, nonroot, read-only root, `--network none`, all capabilities dropped, no-new-privileges, 64 PID/512 MiB/2 CPU bounds, and a private writable test tmpfs. No production volumes, provider credentials or private audio were mounted.

## Offline verification

Receipts: `/Users/tinyserve/Projects/KeineMagie-km003-receipts/production-*`.

- `production-container.log`: actual packaged decoder accepts generated PCM WAV, Opus WebM, ordinary AAC M4A and fragmented M4A; rejects corrupt and overlong media; confirms the packaged protocol list and no named validation-media leftovers.
- The same real-image run exercises four complete authenticated handler → actual decoder → original-byte multipart → **synthetic loopback provider** → durable receipt → completed preview paths, with idempotent replay. It also executes seven receipt/cancel/revoke/unsupported-usage cases and production startup wiring. No external network is available to that container. This proves the offline pipeline, not OpenAI recognition quality or entitlement.
- Host race tests include actual subprocess-kill cuts before/after durable budget intent and dispatch intent. Unknown outcomes cannot dispatch twice or lose their hold.
- Full Node: 227 passed, one expected skip. Swift core: 126 XCTest passed/six skipped plus 89 Swift Testing passed. Native CI: 78 passed/one expected skip. Integrated unsigned Release iOS Simulator build succeeded. No simulator was created, cloned, booted or occupied in this continuation; earlier real UI acceptance remains explicitly historical.
- Full final Go race: **445 top-level tests passed, 25 explicit skips** (908 passes including subtests); `go vet ./...` passed. The real image's default server process returns health 200 and protected spoken API 401 with no key configured. Independent review findings are all fixed; the last scoped re-review is PASS. `docs/evidence/km003-production/verification.json` binds exact source hashes, counts and receipts; external `production-closeout.json` records the continuation. Review fixes retain behavioral RED/GREEN receipts, including maximum-size escaped ledger receipts and bounded duration proof.

The local Docker CLI initially lacked buildx; legacy builds failed before building. A task-local official buildx 0.39.1 binary was verified against its GitHub release asset digest and used without changing global Docker configuration or bypassing tool approval. The worker sandbox could not bind loopback; host/container reruns resolved that test-environment limitation. Original failures are retained, not counted as successes.

## Authorized activation and release boundary

The user authorized **$10 per UTC calendar month separately for Coach transcription**, using the existing mounted billed OpenAI key. No new project/key is required, and Dictation's independent $10/month policy remains untouched. The official $0.0045/minute model rate was rechecked before activation; this remains conservative application accounting rather than an invoice guarantee.

The tested candidate was published via normal non-force push and registry CI, then the backend was replaced through the existing Compose lifecycle with only the pinned image and five explicit Coach selectors changed. Fresh store/account locks, private backups, byte-preservation checks and policy-aware forward recovery protect existing jobs, budgets and holds. No ledger was reset or initialized merely for acceptance. See [publication receipts](KM-003-PUBLICATION.md) for the exact deployed image, configuration readback, public assets and Apple upload boundary.

Physical microphone capture and live provider recognition/permission/billing remain unverified. Neither spending authorization nor publication authorizes an unsolicited paid acceptance call. Production guest probes and live-assets synthetic API/browser tests are explicitly distinct from an authenticated owner inference test.
