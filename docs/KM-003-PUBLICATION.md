# KM003 — spoken answer publication

## Authority and source

The user explicitly authorized a **separate $10/month Coach transcription allowance** ("давай тоже 10 долларов") and incremental native/web/backend publication. Dictation's independent $10/month remains unchanged. This authorizes recognition only after the user's explicit record/transcribe actions, not unsolicited paid acceptance calls.

Release source: `cb114fce341425b741f54c9478dd70c3e1a14806`. Fresh remote main was `dbd3d27ddee8c8d39a44452150c64ae374d9d67a`, already an ancestor; no new integration was needed. Normal non-force push and remote ref readback succeeded. The original dirty checkout remained untouched: 655 files, HEAD and porcelain status match the fresh publication manifest.

## Backend and web — deployed

- Registry run **46289795653**, build job **141430570478**, succeeded; native push-validation run **46289795602**, validate job **141430569956**, succeeded without upload.
- Actual deployed arm64 image and registry digest: `sha256:78a8ff8598aa96d67b1e2b83d07b8ca24f90f2ae7208f011eabb386eb971bc6b`.
- Verified deployment: **2026-11-29 17:42:23 UTC**. The supported existing backend-only Compose lifecycle changed only the pinned image and five explicit Coach selectors; worker/unrelated container IDs, mounts, security/resources, routing, networks and existing environment remained exact. This is the established Compose override lifecycle, not a new tinyserve registry registration or tunnel change.
- Public HTTPS `/health` **200**; `/v1/learning/coach/spoken`, `/v1/learning/dictations`, `/v1/web/session` **401** without identity. All **35 public assets** match source bytes. Actual Chromium guest Coach page renders the sign-in boundary without page errors.
- Actual registry-image offline acceptance passed **5 top-level tests / 17 subtests** with generated WAV, Opus WebM, ordinary AAC M4A and fragmented M4A, real packaged decoder and loopback synthetic provider; corrupt/overlong media rejected. Network disabled, nonroot/read-only root, no production credentials or volumes. This repeats the local packaged-image boundary against the published artifact.

### Explicit active configuration

`COACH_TRANSCRIPTION_PROVIDER=openai`, `COACH_TRANSCRIPTION_MODEL=gpt-transcribe`, `COACH_TRANSCRIPTION_MONTHLY_MICRO_USD=10000000`, `COACH_TRANSCRIPTION_DECODER=/app/spoken-ffmpeg`; the explicit `COACH_TRANSCRIPTION_API_KEY_FILE` selects the same existing billed project key file as the established Dictation operator route. No key value is reproduced or extracted.

Sanitized running-container readback confirms the exact $10 cap, selector equality, read-only secret mount and regular/nonempty/bounded/readable key-file metadata at the service UID. The accounting month is the reviewed UTC calendar month. The official $0.0045/minute rate was rechecked before activation. These are application admission limits, not provider invoice guarantees.

The separate ledger path is `coach-transcription-budget.json`, never `dictations/paid-months/*.json`. The Coach ledger is **absent until the first explicit admitted attempt**: it was not fabricated or initialized for acceptance. The existing Dictation month ledger, all holds and private jobs are preserved. No paid request, refund, replay, cap change to Dictation or ledger reset was performed. Durable pre-send intent, uncertain holds and fail-closed/no-auto-retry behavior remain the reviewed implementation.

### Preservation and recovery

Fresh store/account locks and idle checks preceded stopping only the backend; its runner fence was acquired after stop. **77 live durable files** were backed up and remained byte-identical under locks through replacement. Post-startup readback at 17:42:58 UTC found no durable changes; paid podcast job objects and all existing budget/hold files remained exact. KM002 scheduler source/configuration is preserved; it was not disabled or reset.

Private locked backup: `/Users/tinyserve/Library/Application Support/tinyserve/services/keinemagie/deployment/km003-release-20261129T174221Z/`.

Recovery must use that directory's `compose.policy-safe-recovery.yml` and the pinned current image. The old image lacks spoken policy fields and is forensic-only; its automatic restart was disabled before replacement. Never restart an older typed writer or restore historical budget/user data.

## Native and browser acceptance

- Exact production-source hashes match the reviewed candidate; retained Go race/vet, Swift/Core and native-CI results remain applicable. Fresh Node: **227 passed / 1 expected skip / 0 failures**. Hosted native validation reran CI contracts, Swift tests, unsigned build and effective plist gates successfully.
- Fresh integrated Release native UI: **7/7** (six grant cases and one actual simulator permission-denial case), existing iPhone 17 pool device `93E1113F-6736-4CCB-827D-0E2F1C3876EA`, no clones. Actual xcresults were read and screenshots inspected. Permission reset and only the borrowed device shut down. Earlier SE evidence remains historical rather than a claimed new SE run.
- Fresh Chromium/WebKit: four complete capture/Stop/natural playback/transcribe/edit/reload/protected-draft/Apply/reopen/Check flows, two cancellation and two permission-denial flows, both locally and against deployed HTTPS assets. All production private APIs were intercepted to the local synthetic fixture before bootstrap; no owner session or paid inference was used.
- Initial live WebKit interception omitted Blob bytes from Playwright's multipart request body, although direct loopback passed. The external harness now forwards the actual browser-created Request clone's bytes and Content-Type, not substitute media. The full matrix passed unchanged assertions. Original diagnostic failures are retained; production media validation/CSP were not weakened.
- Native and deployed mobile preview screenshots show separate original transcript and editable preview, explicit Apply/Close, and no configuration-required broken exercise in the synthetic configured fixture. The existing native main-thread audio-session warning and WebKit media-control stylesheet CSP diagnostics remain recorded.

## Apple publication

Exactly one explicit `publish=UPLOAD` dispatch: **46291159064**, bound to the release source above, after backend verification. Validate job **141434850339** and upload job **141436746177** succeeded. The archived version is **1.0 (2875.90.23)**. Actual Apple **UPLOAD SUCCEEDED** marker: **2026-11-29 17:55:16 UTC**; signed archive and export markers also verified. Warning **90725** concerns the future iOS 27 SDK requirement, not a failed upload. **Apple processing, tester availability and physical-device installation remain unverified.**

## Evidence and limits

Concise sanitized receipts are in `docs/evidence/km003-publication/`. Full task receipts: `/Users/tinyserve/Projects/KeineMagie-km003-receipts/publication-*`; historical `production-closeout.json` remains the pre-authorization checkpoint.

**Not tested:** physical microphone capture, live OpenAI recognition quality/entitlement/billing, authenticated production owner transcription, Apple processing, tester availability or device installation. Synthetic provider results are not evidence of those boundaries. No KM004 work was started.
