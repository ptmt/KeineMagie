# Integrated canonical compatibility candidate — 2026-12-06

Implementation starts from `db3f84b3b04bbeb3bd29cab519dbb61e029563d5`, preserving the integrated backend/web and native work. This is implementation evidence, **not the required distinct independent post-push review**. The parent must arrange that review against the final exact pushed candidate SHA.

## Admission and installed-client contract

The server defaults to legacy admissions. Canonical admission requires all three conditions at the authenticated, owner-bound HTTP import boundary:

1. `PODCAST_CANONICAL_ADMISSIONS=1` in server startup configuration (every other value is off).
2. The exact authenticated owner ID occurs in `PODCAST_CANONICAL_CONSENTED_OWNERS`, a comma-separated administrator-maintained list backed by an independently recorded explicit owner consent receipt. `*` is never a wildcard. This is a startup configuration contract, not an activation endpoint.
3. Exactly one parsed `X-Transcript-Capability` value equal to case-exact `canonical-v1`. HTTP framing OWS (surrounding spaces/tabs) is permitted: Go removes it before admission. Missing/empty, unknown, wrong-case, comma-combined or duplicate values, and internal semantic spaces/tabs do not qualify. Header field names remain case-insensitive. Supported web/native transports advertise capability; this header does **not** create consent, add an owner, or activate the feature.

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
| Actual canonical resumable NDJSON preserves empty/whitespace raw records; legacy unchanged | `raw-stream-red.log` | `raw-stream-green.log` |
| Native decodes actual Go HTTP source with whitespace provenance across speaker boundaries | `native-whitespace-wire-red.log` (`invalidResponse`) | `native-whitespace-wire-green.log`, then final `native-wire-acceptance.log` |

Additional integration checks exercise old/new request shapes for the same owner through real Go HTTP and native URLSession, cached raw reads followed by source publication and stale annotation refresh, concurrent canonical and legacy marks followed by a handler/store restart, and failed old-client writes preserving confirmed membership. Existing durable identity, translation checkpoint, cancellation, budget and retry suites remain intact.

## Native evidence boundary

No simulator is started: CI27 owns that runner. Prior [Release UI acceptance](../native-canonical/followup/README.md) records two tests each on iPhone 17 and SE. Only unchanged product/view sources may reuse that evidence. Native admission **transport changed** in `Podcasts.swift`, and `CanonicalTranscript.swift` now allows whitespace-only provenance to carry its own raw speaker while retaining strict speaker equality for meaningful text. Targeted Release UI transport/provenance acceptance remains outstanding. The old whole-app source manifest does not match this complete candidate: 571 of its 585 entries match; 14 changed (two native product files, native tests, one inherited CI27 runner, and backend files). All unchanged native App/view files retain their prior hashes; only those unchanged components reuse prior layout/flow evidence. The new actual Go/native capability fixture is separate from `native/ci`, and all native CI tests/workflows/runners are preserved. The optional Dictation integration's previously documented failure is not erased or claimed green.

## Published main integration and preservation

Fresh `git fetch origin main` found published main `1968dd56aabe2bcac25cbd53d428587943ada5f6`, adding commits `23972c4`, `15daea7`, and `1968dd5` since the common main ancestor `8be4978`. Merge `f3c0741` integrates it into this candidate without conflicts. All six changed CI27 files exactly match published main; all 65 other inherited native CI files remain byte-identical to `db3f84b`. The original native candidate additions and modifications remain intact. See [CI27 preservation hashes](ci27-preservation.json). No implementation edits were made to `.github` or `native/ci`; merged upstream changes are explicitly preserved.

## Final acceptance

The final source passes the acceptance checks below. The final exact SHA is reported in the chat handoff; no separate final output file serves as this receipt.

| Acceptance command / scope | Result | Raw log under `.build/canonical-integrated/` |
| --- | --- | --- |
| `node --test web/tests/*.test.mjs` | 317 tests: 316 pass, one existing opt-in skip, zero failures | `node-acceptance.log` |
| `go test -count=1 -timeout 15m ./...` in `server` | Pass, 141.014 seconds | `go-full-acceptance.log` |
| `go test -race -count=1 -timeout 10m -run 'Test(Integrated\|Canonical\|TranscriptUnit\|TranscriptExactUTF16\|Podcast.*(Admission\|Retry\|Budget\|Identity\|Resume\|Restart\|Duplicate))' -v .` | 53 top-level passes; opt-in browser/native fixtures skip in this command and run separately; zero failures, 33.055 seconds | `go-race-acceptance.log` |
| `go vet ./...` | Pass | `go-vet-acceptance.log` |
| `swift test --package-path native/Core` | 163 XCTest cases, 10 opt-in skips, zero failures; 95 Swift Testing tests pass | `swift-core-acceptance.log` |
| Full ordinary `unittest` discovery of `native/ci`, AppModel scratch redirected into this worktree | 103 Python tests, one existing skip, zero failures; 151 actual AppModel tests pass | `native-discovery-acceptance.log`; launcher `discover_isolated.py` |
| `python3 scripts/verify_integrated_capability.py` | One native test passes against actual Go HTTP, same owner old/new admissions plus raw/whitespace canonical source decoding; Go fixture verifies queued jobs have no dispatch attempts | `native-wire-acceptance.log`, `native-wire/go.log` |
| Preserved `python3 native/ci/verify_canonical_wire.py` | Actual Go HTTP fixture and all 16 native tests pass, no skips | `native-canonical-wire-acceptance.log` |
| Preserved `python3 native/ci/verify_podcast_wire.py` | Actual Go store fixture and six native wire tests pass, no skips | `native-podcast-wire-acceptance.log` |
| Actual Go HTTPS + Chromium/WebKit, each with functional and matrix fixture lifetimes | Both engines pass; 12 legacy/canonical viewport cases across 320/375/1280; no page errors | `browser-complete.log`, `browser-complete/browser-results.json`, four `browser-go-*-*.log` files |
| `git diff --check` and tested-source verification | Pass | `final-verification.log` |

Swift commands set `CLANG_MODULE_CACHE_PATH` and `SWIFTPM_MODULECACHE_OVERRIDE` to workspace `.build/canonical-integrated` cache directories. Native discovery uses `PYTHONDONTWRITEBYTECODE=1` and replaces only the harness scratch destination before ordinary unfiltered discovery; no CI source is edited. Browser command uses `EVIDENCE_DIR=$PWD/.build/canonical-integrated/browser-complete /Users/tinyserve/.cache/uv/archive-v0/8OW5a5GVfnnsYs9x/bin/python web/tests/run_canonical_transcript_browser.py`. Browser fixtures use production handlers, static allowlist, actual secure cookie/CSRF, persisted jobs and annotation transactions, with an in-process synthetic provider transport only. Four fixture lifetimes mean four synthetic translation responses, zero production provider calls. No test claim relies on an installed replacement native release.

Every rendered block in the matrix has one full first-to-last time range, one 44px star and one ellipsis. The first block additionally has visible range/header, paired original/translation columns, a hit-tested star, and no document horizontal overflow. All 12 final matrix screenshots were visually inspected. Narrow text wraps into readable paired columns with the complete range visible; the legacy first block retains both constituent source/translation pairs and mixed membership. Representative captures: [legacy Chromium 320](legacy-matrix-chromium-320.png), [legacy WebKit 375](legacy-matrix-webkit-375.png), [canonical WebKit 320](canonical-matrix-webkit-320.png), [canonical Chromium 1280](canonical-matrix-chromium-1280.png). Functional checks also cover exact second occurrence `[segment 1, UTF16 5,9)`, cross-source/translation selection fences, Unicode pagination search, atomic mark/reload, acknowledged-write/readback failure, and late owner/source/revision responses.

The first expanded browser run reached HTTP 429 when matrix navigation shared the existing functional owner's read allowance (`browser.log`). Separate synthetic fixture lifetimes fixed test isolation without weakening production limits. The supplemental native wire's first setup used the secure endpoint default with a local HTTP fixture and failed `insecure`; the fixture now uses the pre-existing explicit loopback-only `allowLocalHTTP` test option. Actual whitespace wire RED is separately recorded as `invalidResponse`, after that setup issue was resolved. Initial Swift cache/standard sandbox and local Go-listener restrictions were resolved through supported automatic approval review; no rejected escalation was bypassed, and no sandbox-disabling flag was used.

[842 tested source hashes](tested-source-sha256.json), [prior native source comparison](native-prior-source-comparison.json), and [raw log/artifact hashes](raw-evidence-sha256.json) bind these claims to bytes. Hashing excludes build caches/binaries. All historical receipts remain preserved. A fresh final main fetch still reports `1968dd56aabe2bcac25cbd53d428587943ada5f6`; main is merged and all six CI27 files remain byte-equal to it. Candidate publication is a non-force push to `candidate/canonical-integrated-compat-20261206` only. Exact post-push remote equality is reported in the final handoff and retained in local `remote-equality.log`. Deployment, owner activation, targeted new Release UI acceptance and the parent's distinct independent exact-SHA review remain outstanding.


## Parsed-header correction and final release gates

The direct Header-map whitespace assertion bypassed Go HTTP parsing and did not establish wire behavior. It is replaced by 20 actual HTTP/1.1 TCP cases covering framing spaces/tabs, exact parsed value, duplicate fields (including mixed-case names and an empty duplicate), comma lists, missing/empty/unknown/wrong-case/internal-whitespace values, default OFF and independent owner consent. These cases passed against unchanged admission logic before the scoped contract/comment correction: **characterization, not assertion RED or a policy relaxation**. No raw-socket middleware was added; TCP is used only by the test client.

Fresh final release logs, failures, xcresults and separately exported screenshots are recorded in `/Users/tinyserve/.hermes/cache/scratch/canonical-final-release-receipt.md` and `canonical-final-*` scratch artifacts. The earlier native evidence boundary above describes its historical run. The new Release test additionally exercises actual Go whitespace-bearing source decoding, native import capability/unchanged JSON, and a version-bound manual vocabulary payload. Current UI results and totals must be read from the fresh receipt; historical counts are not added to them. Owner/cancellation and shared Coach regressions are selected separately. SDK27 pins and the merged `db09dea4ba5337c1a055bad42c2e7c2416af42af` documentation are preserved.

This correction does not authorize activation. Default OFF, explicit recorded owner consent and capability remain independent. The old-installed-client generic-error limitation remains unaccepted; the parent must arrange a **new distinct post-push review of the corrected exact remote SHA** before any release.
