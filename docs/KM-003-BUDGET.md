# KM003 — transcription admission and settlement

Production transcription has a separately authorized $10/month policy; exact activation and publication receipts are in [KM-003-PUBLICATION.md](KM-003-PUBLICATION.md). This supersedes the financial/configuration gaps in the original [spoken-answer candidate](KM-003-SPOKEN-ANSWER.md). KM002 and the existing Dictation budget are unchanged. Decoder packaging and verification are documented in [KM-003-PRODUCTION-READINESS.md](KM-003-PRODUCTION-READINESS.md).

## Explicit authority, existing project

The application requires `COACH_TRANSCRIPTION_PROVIDER=openai`, `COACH_TRANSCRIPTION_MODEL=gpt-transcribe`, an absolute `COACH_TRANSCRIPTION_API_KEY_FILE`, and a positive integer `COACH_TRANSCRIPTION_MONTHLY_MICRO_USD`. There is **no default financial cap** and no ambient/Dictation credential fallback. The explicit file selector can point to the **existing authorized project's mounted key**; a new project or credential is not required by the implementation. Operator wiring is not authorization to expand spending scope.

The pre-activation names/presence-only inspection of the existing running backend found `DICTATION_OPENAI_API_KEY_FILE`, `OPENAI_API_KEY`, and the read-only Dictation secret mount; no `COACH_TRANSCRIPTION_*` selectors were present. No key contents, credential store, cookie, provider log or private audio were inspected. This establishes an existing configured credential route, not live transcription entitlement. No production configuration was changed.

**User authorization:** separate Coach transcription **$10 per UTC calendar month**, configured explicitly as `COACH_TRANSCRIPTION_MONTHLY_MICRO_USD=10000000`, using the existing billed OpenAI mounted credential route. Existing Dictation $10/month remains separate and unchanged. Feature calls require the user's explicit record/transcribe action; no unsolicited paid acceptance call is authorized. Actual publication/configuration readback is recorded in `KM-003-PUBLICATION.md`.

## Rates and durable accounting

The [official model page](https://developers.openai.com/api/docs/models/gpt-transcribe), fetched on 2026-11-29, states $0.0045 per audio minute. Revision `openai-gpt-transcribe-2026-11-29-4500-microUSD-minute` pins that rate. A validated recording of at most 30 seconds reserves one rounded-up minute: 4500 microUSD. Valid duration receipts are charged with exact rational arithmetic, rounding up to integer microUSD at 75 microUSD/second. This is conservative application accounting, **not an invoice guarantee**: taxes, provider price changes and unrelated project traffic are outside this ledger. Revalidate the rate before production activation; changing the model/rate requires a preservation-safe reviewed migration.

`coach-transcription-budget.json`, adjacent to history, is independent of Dictation. A stable sidecar flock serializes cooperating processes. The existing atomic writer commits with file fsync, rename and directory fsync. Each permanent row binds hashed owner and original request identity to model, UTC admission month, rate revision, original hold, current charged amount, usage evidence and state. IDs survive expiry, restart and month rollover; rows are not pruned to gain allowance.

Intent is committed before transport and before the Coach dispatch-state commit. A crash between those commits therefore cannot redispatch or lose its hold. A canceled context before intent consumes no hold. Once intent exists, uncertainty remains conservatively charged: local write failure, timeout, cancellation, expiry, revocation and restart do not refund it. There is no automatic retry.

Only valid HTTP 200 duration usage can settle. Receipt persistence happens before interpreting transcript content and before auth/source-fenced publication. Invalid text, cancellation and revoked sessions therefore do not lose billable evidence. Exact receipt replays are idempotent; a different receipt, even with the same rounded amount, is rejected without mutation. Non-200 responses cannot settle. Missing, ambiguous, malformed, negative, unsupported or over-bound usage retains the hold.

The private billing ledger retains exact usage bytes up to 1024 bytes plus SHA256 and original size. Larger or invalid-UTF8 usage retains only hash/size and never reduces the hold. This is usage metadata, not transcript/audio. Local canceled Coach rows retain only the prior safe duration summary. Settlement persistence failure prevents publication; it does not authorize replay.

## Preservation and bounds

Exact schema fields/casing, duplicate keys and identities, nulls, trailing JSON, numeric types and version are validated. Unknown/corrupt ledgers remain unchanged and fail closed. At most 4096 permanent rows are admitted; the 32 MiB read/write bound accommodates all maximum-size escaped terminal receipts, including worst-case request IDs. Exhaustion is an explicit storage/admission failure, not pruning or a financial cap change. A regression actually writes and reads the fully populated worst-case ledger.

Errors distinguish `spoken_configuration_required` (503), `spoken_budget_exhausted` (429), `spoken_identity_attempted` (409), and `spoken_budget_unavailable` (503). Existing owner/authentication/source/CSRF fences remain intact.

## Verification

Worker-local RED/GREEN evidence is retained under `docs/evidence/km003-budget/`; its sandbox TCP bind failure is historical, not the final result. The parent reran all seven new real-loopback receipt cases successfully, including unsupported usage after revocation, on the host and inside the actual Linux image with networking disabled except container loopback. Actual process-kill cuts cover prepared audio, committed budget intent before Coach dispatch persistence, and committed Coach dispatch before HTTP; the two post-intent cuts retain the hold and issue no second provider request. These are process-death tests, not physical power-loss tests.

Independent review found missing startup decoder wiring and lost unsupported usage; both have behavioral RED/GREEN regressions. Follow-up review found escaped receipt headroom; the maximum-ledger RED/GREEN regression fixes that too. See the production-readiness document and external receipts for exact final test/review results. No paid transcription occurred. The original readiness continuation made no production mutation, cap change, push, deployment or Apple upload; the subsequently authorized activation and publication are recorded separately in [KM-003-PUBLICATION.md](KM-003-PUBLICATION.md).
