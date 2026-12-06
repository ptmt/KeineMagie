# Integrated canonical compatibility candidate — 2026-12-06

Implementation starts from `db3f84b3b04bbeb3bd29cab519dbb61e029563d5`, preserving the integrated backend/web and native work. This is implementation evidence, **not the required distinct independent post-push review**. The parent must arrange that review against the final exact pushed candidate SHA.

## Admission and installed-client contract

The server defaults to legacy admissions. Canonical admission requires all three conditions at the authenticated, owner-bound HTTP import boundary:

1. `PODCAST_CANONICAL_ADMISSIONS=1` in server startup configuration (every other value is off).
2. The exact authenticated owner ID occurs in `PODCAST_CANONICAL_CONSENTED_OWNERS`, a comma-separated administrator-maintained list backed by an independently recorded explicit owner consent receipt. `*` is never a wildcard. This is a startup configuration contract, not an activation endpoint.
3. Exactly one `X-Transcript-Capability: canonical-v1` header. Missing, unknown, combined or duplicated tokens do not qualify. Supported web/native transports advertise capability; this header does **not** create consent, add an owner, or activate the feature.

A nonqualifying new request remains legacy, including requests from an older client of a consented owner. Summary admission intent remains separate. Discovery and ordinary store admissions default legacy. Retained identity lookup and alias replay still precede readiness, admission reservation and quota checks; capabilities never upgrade/downgrade retained jobs. Retry, restart and reading do not convert old sources. No request-time feature negotiation makes paid calls or automatically retries work.

**Installed-client compatibility is preserved by default only.** An activated owner may create canonical work on web and subsequently open it on installed iOS 2932.86.23. That phone cannot safely annotate it. No raw-to-canonical index mapping is attempted: a cached index, including one read before conversion, is ambiguous. Raw canonical progress stays read-only. Published canonical index passage and vocabulary writes require the exact source version; an absent version returns HTTP 409 with `code: update_required` and an instruction to update and refresh. Other stale versions remain conflicts. The installed binary may still present its old generic error UI; a new release alone cannot change already installed binaries. New native uses opaque unit IDs and exact version-bound selections. Owner activation remains **unfinished / blocked** until the consent and operational prerequisites below are independently satisfied; this candidate does not approve activation.

## Whitespace and provenance

Executable RED reproduces raw `"Hello. "` yielding a separate whitespace unit. Sentence separators now remain attached to their meaningful preceding unit. Leading/trailing whitespace, closing quotes, newlines, emoji and decomposed accents retain exact UTF-16 spans. Separate whitespace records attach to a meaningful neighbor while retaining their own raw index/timing/provenance; whitespace carries no meaningful speaker attribution, so meaningful speaker/gap boundaries remain distinct. Empty raw records stay in the immutable raw snapshot with zero consumed code units, and produce no provider item. A wholly whitespace/empty source fails before source publication or paid work. Both persisted unit validation and provider batching reject whitespace-only units. If whitespace cannot fit a meaningful unit under the existing 600 UTF-16 / 24-second bounds, conversion fails closed rather than discarding bytes, exceeding bounds or dispatching an empty item.

## Forward-only deployment prerequisites — not executed

Before activating **any** owner, an operator must inventory and exclude **ALL** incompatible writers against the shared volumes: API replicas, background recognition/translation/summary/feed workers, administrative scripts, maintenance/repair/import utilities, scheduled jobs and manual tools. Stopping only the request path, or adding this header gate, is insufficient. Record exact writer binary/source identities, stopped processes/jobs, revoked write access and verified compatible replacements. A deployment receipt must establish exclusion; this local task supplies no production exclusion proof.

Verify a backup and a source-compatible recovery procedure before canonical work. Deployment is forward-only. **No old-binary rollback** may write these stores, even with admission disabled; existing canonical jobs must retain their interpretation. Turning the flag off affects only future admissions and does not downgrade canonical jobs. Recovery requires a compatible reader/writer, preserving immutable admission intent, dispatch-attempt/uncertainty state, budgets, source IDs, resume checkpoints and annotation revisions.

Pending records require separate inventory: queued/processing records admitted by the earlier always-canonical candidate retain their stored policy when this flag is off; interrupted raw records remain read-only until publication; historical translation/checkpoint/summary work is protected from conversion. Do not silently clear pending policy fields or rewrite historical records. No production pending-record inventory or rewrite occurred here.

Current writers preserve unknown nested JSON and exact numbers for surviving records through the existing schema-aware merge. This is **not** universal serializer compatibility: older typed writers can discard unknown fields, deleted records stay deleted, and arbitrary unknown array/object transformations do not acquire a stable identity by inference. Current preservation does not authorize mixed old/new writers. Native read models are not lossless store serializers. No rewrite, migration or old-index alignment is authorized by this receipt.

## Evidence location and TDD

All raw logs and local fixture artifacts are under `.build/canonical-integrated/`. Initial sandbox/cache/listener failures are setup evidence, not assertion RED. Approved local tests retain the standard sandbox configuration; no `--disable-sandbox`, denial bypass, production access, provider dispatch, upload, deployment, main push or autodeploy branch mutation is used.

| Vertical behavior | Executable RED | GREEN |
| --- | --- | --- |
| Legacy admission default and exact `Hello. ` whitespace regression | `initial-red.log` | `initial-green.log` |
| Exact capability plus separate owner consent / flag | `capability-red-assertion.log` (case 6 stays legacy before gate wiring; earlier compile/setup logs preserved) | `capability-green.log` |
| Web capability, unchanged import JSON | `web-capability-red.log` | `web-capability-green.log` |
| Native capability, unchanged import JSON | `native-capability-red-approved.log` | `native-capability-green.log` |
| Empty/whitespace raw records at speaker/gap boundaries | `whitespace-boundaries-red.log` | `whitespace-boundaries-green.log` |
| Clear unversioned canonical mutation error | `update-required-red.log` | `capability-green.log` |
| Whitespace-only provider item defense | `provider-empty-red.log` | `provider-empty-green.log` |

Additional integration checks exercise old/new request shapes for the same owner through real Go HTTP and native URLSession, cached raw reads followed by source publication and stale annotation refresh, concurrent canonical and legacy marks followed by a handler/store restart, and failed old-client writes preserving confirmed membership. Existing durable identity, translation checkpoint, cancellation, budget and retry suites remain intact.

## Native evidence boundary

No simulator is started: CI27 owns that runner. Prior [Release UI acceptance](../native-canonical/followup/README.md) records two tests each on iPhone 17 and SE. Only unchanged product/view sources may reuse that evidence. Native admission **transport changed** in `Podcasts.swift`; targeted Release UI transport acceptance remains outstanding. The new actual Go/native capability fixture is separate from `native/ci`, and all native CI tests/workflows/runners are preserved. The optional Dictation integration's previously documented failure is not erased or claimed green.

Final suite counts, published-main preservation, tested-source hashes and remote equality are appended after final verification. The final exact SHA is reported in the chat handoff; no separate final output file serves as this receipt.
