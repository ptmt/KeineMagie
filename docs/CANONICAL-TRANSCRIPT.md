# Canonical transcript candidate contract

Status: integrated compatibility candidate. See [current admission, activation and forward-only deployment contract](evidence/canonical-integrated/README.md). Historical acceptance below is retained as historical evidence; current verification is recorded there. Independent exact-candidate post-push review and deployment remain separate.

Canonical admissions default OFF. Only genuinely new explicit HTTP import admissions with exactly one parsed, case-exact `X-Transcript-Capability` value `canonical-v1` (HTTP framing spaces/tabs are permitted and removed by Go; duplicate fields, comma lists, unknown values and internal semantic spaces/tabs do not qualify), startup feature flag and separately consented owner allowlist opt into `canonical-v1` before recognition. Capability alone never activates an owner. Existing jobs (including queued jobs), resumable recognition, translations, summary plans, citations and saved indices keep their original interpretation. Opted-in recognition checkpoints remain raw until recognition completes; canonicalization happens once, durably, before summary planning or translation. Interrupted raw recognition is resumed unchanged. Opt-in raw progress is read-only: `transcript_units` contains `raw-recognition-v1` singletons with empty IDs until source publication. Both passage routes and vocabulary creation reject raw annotations with 409, so raw indices cannot become saved anchors that canonicalization would retarget. Completed canonical units are never regrouped in the web view.

Native counterpart contract (additive): `source_version` identifies the immutable canonical source, `segmentation_version` selects the opt-in policy, `raw_segments` retains recognized strings/times, and each public segment has `canonical_id` plus `provenance` spans (`raw_index`, `from_utf16`, `to_utf16`, `unit_from_utf16`, `unit_to_utf16`). Spans copy exact strings; inserted separating spaces have no raw provenance. Numeric array indices remain valid for existing anchors, quotes and summary citations. New translator requests use canonical string IDs; legacy requests keep integer IDs. Responses resolve through exact IDs, never positional zipping; valid reordered exact-ID mappings are accepted.

Every owner job read exposes `transcript_units`: immutable canonical singletons or reversible `legacy-view-v1` groups with exact `segment_ids` and deterministic source-bound IDs. Legacy grouping makes no claim to repair historical semantic translation alignment. It changes no saved strings or indices and makes no provider calls.

Atomic mark API: `PUT /v1/learning/episodes/{job}/transcript-units/{unit}` with `{ "favorite": true|false }`. Unit membership is derived and verified under the podcast lock; the caller cannot supply members. Auth, ownership, CSRF and session recheck apply. Response includes `job_id`, `unit_id`, `favorite`, and `passage_groups` with the full authoritative `favorite_segment_ids` and revision. Replaying a desired state is idempotent. Mixed legacy marks remain visible; starring a mixed unit marks all constituents, unstarring a fully marked unit removes all. Existing individual passage routes and citations retain their legacy meaning; canonical index writes additionally require the matching source version.

Storage assessment: both podcast and learning stores rewrite typed JSON atomically. Historical binaries silently discard unknown fields. Release MUST stop and fence ALL older writers (workers, API replicas, maintenance tools) before admitting canonical work; rolling mixed-version writes and rollback to an older writer against this volume are unsupported. Preserve a backup; rollback requires a reader/writer with this contract. This writer preserves unknown stored JSON fields recursively when modifying surviving records, matching canonical units by ID and carrying raw extensions into `raw_segments` on canonical conversion. Known deleted records stay deleted. Deployment remains separately gated by independent review.

No historical screenshot alone establishes the cause of an incorrect translation. This task did not inspect a live user transcript or establish a historical provider cause. A synthetic reversed response demonstrates how positional zipping would shift translations; the existing and new exact-ID mapping correctly retain their respective meanings.

## TODO correction

| Work | Status |
| --- | --- |
| User correction: larger source sentences BEFORE provider dispatch, one unit/one time range/one 44px star/one ellipsis, atomic legacy marks | Implemented in this separate candidate; local verification passed; independent review pending. Earlier presentation grouping acceptance is not evidence this requirement was completed |

## Source and planning rules

`prepareResumable` → raw NDJSON checkpoint persistence → complete recognition → `finishImportTranscript` → canonical source persistence → summary evidence/planning → translation batching. This ordering deliberately precedes **both** consumers. Recognition checkpoints are not paid semantic plans: newly opted-in interrupted ASR resumes the exact accepted raw strings and windows, then creates the source once at recognition completion. Existing jobs without the opt-in field never acquire it through retry, GET, lookup or discovery. Even an opted-in job with any translation, dispatch intent or summary work keeps that work's source interpretation.

Canonical v1 is deterministic, without AI preprocessing. It joins unfinished clauses across adjacent recognition fragments, recognizes terminal punctuation and closing quotes, and handles common German/English/Russian abbreviations, Unicode initials and decimal punctuation. Speaker or speaker-ID changes, a gap over 1.5 seconds, overlap over 0.25 seconds, 24 seconds of duration or 600 UTF-16 code units end a unit. Overlong text splits at a Unicode code-point boundary; it can split an overlong word/grapheme at the hard limit. Recognizer intervals are inherited, including a shared interval when one raw fragment supplies multiple units. It does not invent word timing. A raw interval longer than 24 seconds is rejected **before** any paid plan, preserving raw recognition. Existing 3,600-unit, 216,000-character, provider batch and durable store caps remain; inserted separators count toward the character cap. These are bounded heuristics, not a linguistic or translation-quality guarantee.

`source_version` is `cs1_` followed by the SHA-256 identity of job, source/target languages and exact recognized raw fields (text, timing and speaker data). Unknown extensions are retained without changing those defined identity fields. Canonical segment IDs append `.u{zeroBasedOrdinal}`. The source version, languages, raw records, source text, IDs, timings and provenance are immutable under worker updates; translations may fill independently. Read validation rejects unsupported versions, detached timings and inconsistent UTF-16 provenance. Completed canonical blocks never pass through legacy regrouping.

Each raw span contains the exact UTF-16 bounds in its raw string and its canonical unit. Inserted single separating spaces are explicit gaps in provenance. Persisted raw strings are not trimmed for new opt-in admissions; recognizer-supplied translations, canonical IDs and provenance are discarded. Legacy ASR retains its historical trimming behavior. Emoji surrogate pairs are not split by segmentation or accepted as split selection/provenance boundaries. Combining characters remain exact code points with exact UTF-16 offsets.

New translator schemas carry canonical **string** IDs and permit only the supplied ID enum. Legacy translators keep integer episode indices. The strict decoder rejects missing, extra, duplicate, mistyped and ambiguous IDs/keys; a reordered response is valid only through exact-ID lookup. No positional zip is used. Physical dispatch intent, reservation, uncertain outcomes, bounded invalid-output recovery, daily limits, holds and cancellation/claim fences remain in the existing pipeline. No new automatic paid retry is introduced.

Summary evidence for canonical sources is `{canonical_id}.e{from_rune}`. Existing `e{segmentIndex}.{from_rune}` IDs remain unchanged for old sources. The same evidence resolver and validators derive exact spans from the retained source; old numeric `segment_id` citations, quotations and timestamps continue to resolve. Rune offsets in evidence IDs and UTF-16 offsets in selection/provenance are distinct units.

## Derived legacy units and marks

Legacy view v1 retains old source and translation strings exactly and derives groups bounded by six constituents, 24 seconds and 680 combined source/translation UTF-16 units. Completed adjacent clauses may join across up to 1.5 seconds with stable speakers. A preexisting long individual segment remains indivisible in the legacy view. The unit ID is `lv1_` plus the hash of job, indices and exact member records. Group membership is independent of which constituents were previously marked. The web uses complete server-provided membership even at a pagination edge, so a group star never silently targets only the visible subset.

The UI labels old blocks as a **legacy reading view** and new blocks as source sentences prepared before translation. Each block has exactly one start–end time range (first member start through last member end), one 44px star and one ellipsis. Original is left and translation right, including 320px and 375px views. A half-filled star with `aria-pressed="mixed"` exposes partial old membership; it does not erase or silently expand individual marks on read. Star applies true to all; a fully marked block's unstar applies false to all. Existing `passage-groups` are adjacent **saved-mark runs**, distinct from `transcript_units` reading groups, and retain their original contract.

The group route holds the podcast/source lock followed by one owner learning-store transaction, rechecks session/cancellation and derives the supplied unit ID itself. Unknown, changed or caller-invented groups return 409; a foreign job returns 404; malformed/missing desired-state input returns 400. Expected owner and browser CSRF protection remain. It performs one durable ledger write, never a sequence of client PUTs. Replay does not duplicate marks or bump revision. Failed pre-rename persistence leaves the original complete ledger bytes untouched, including old quotes and mixed marks. Unknown large JSON numbers retain exact values and equivalent timestamp encodings retain their original extension records. The inherited atomic-rename/directory-fsync contract can commit an entire transaction before reporting a post-rename sync/ACK failure; it cannot expose a half-marked group. Read back before treating an uncertain failure as absent.

The web applies an acknowledged full membership snapshot and then reads the job. A failed readback retains that acknowledged state, shows an on-screen fixed warning even at a distant source anchor and offers a GET-only retry. Coverage revisions prevent old receipts/readbacks or library snapshots from undoing newer confirmed marks. Owner, source-version, source-content and view generations fence late responses. No marks/quotes become paid preparation actions.

## Exact selection contract for native counterpart

`POST /v1/learning/vocabulary` retains the old payload. Exact source selections additionally send:

```json
{
  "job_id": "owner-job",
  "segment_id": 1,
  "quote": "Echo Echo.",
  "term": "Echo",
  "kind": "word",
  "source_text": "Echo Echo.",
  "source_version": "",
  "from_utf16": 5,
  "to_utf16": 9
}
```

The example is the **second** occurrence in a legacy constituent. `quote`/`source_text` contain the full exact source segment; canonical callers supply the actual `source_version`. Both offsets are required together, end-exclusive, measured in that source string. The server verifies exact term bytes, surrogate boundaries, current source/version/languages and session under source/learning locks, then persists and returns both offsets. A stale/invalid exact occurrence returns 409. Old clients may omit all exact-selection fields for legacy sources and retain their previous meaning; no old quote is inferred or migrated to a particular occurrence. Numeric legacy anchors remain valid.

For **canonical** sources, every vocabulary creation includes the matching `source_version`, even a manually typed term with no occurrence offsets. Version-bound manual entries retain contextual-term semantics and never invent a repeated occurrence. The old index passage route accepts `{ "favorite": true, "source_version": "<actual canonical source version>" }`; missing/mismatched versions return 409. This fences an older client's stale raw index after source publication. Updated native clients should prefer the atomic `transcript-units/{canonical_id}` route. Existing clients can continue reading new units, but must adopt this version contract before annotating canonical sources; legacy sources keep their old request payloads unchanged. Canonical IDs contain `.uN` and must not pass through an older job-ID-only validator that rejects dots. Treat IDs as opaque and retain both numeric anchors and source version.

In a legacy grouped block, a source selection selects its **true constituent**, including a nonfirst member. Cross-constituent selection and translation-side saves are blocked in the form and submit handler. Manual unselected typing is restricted to singleton blocks. There is no lexical alignment guess between source and translation. Search normalization maps NFC/NFD results back to exact original UTF-16 spans, including repeated words, emoji and combining marks, and retains original anchors across pagination.

## Verification and release limits

Raw evidence is outside the repository at `/Users/tinyserve/.hermes/cache/scratch/canonical-transcript-evidence`. The [committed evidence index](evidence/canonical-transcript/README.md) records final results and representative actual browser screenshots. The runner is `web/tests/run_canonical_transcript_browser.py`; set `EVIDENCE_DIR` and use Python with Playwright and installed Chromium/WebKit. It starts one disposable HTTPS Go fixture per engine and tears it down even on assertion failure. Each fixture uses the production `newHandler`, static allowlist, actual secure browser cookie/CSRF, podcast and learning stores. The provider HTTP transport is fully synthetic: it inspects exactly two complete canonical request units before returning a deliberately reordered exact-ID result. Fixture controls only inject an explicit one-shot readback failure or stop the local test; they are not production routes.

The extended harness initially shared one owner across engines and hit the existing 60-read allowance. Independent fixture lifetimes fixed test isolation without weakening production admission/rate limits. Earlier RED/setup failures remain in the raw evidence directory. A WebKit harness teardown error came from removing DOM still owned by the running app; the fence probe now appends its own host and leaves app DOM intact. Final ordinary Go, full Go race, vet, Node and Chromium/WebKit checks pass; exact coverage and commands are in the evidence index. Screenshots use the app’s supported reduced-motion preference to settle entrance animations.

No native build, native installation, live account, paid provider, audio quality assessment, Docker image build, main merge or deployment is claimed. Historical semantic translation errors are neither repaired nor retransmitted. Sentence and abbreviation heuristics cannot certify semantic correctness. The deployment must separately review all older-writer fencing and forward-only storage constraints above; the parent arranges a distinct independent review of the exact pushed candidate.

## Base drift and integration

The candidate preserves base `88452deb813f5cb75f72f4af27ea6023c2738c22`. The final fetch found main at `8be4978f7f5df5b6bfc4ae786ac618321ae63240`: `0363e5f` adds five native test/harness files and `8be4978` adds three separate native-publication documents. No overlap with this server/web/docs candidate was found. This task does not rebase, rewrite or edit that work. The exact candidate SHA and final remote check belong in the handoff after verification and push.

## Final acceptance

- `go test -count=1 ./...`: passed, 164.021 seconds.
- `go test -race -count=1 -timeout 20m ./...`: passed, 391.749 seconds, final backend source unchanged through completion.
- `go vet ./...`: passed.
- `node --test web/tests/*.test.mjs`: 315 passed, 1 existing opt-in profile-sync wire skip, 0 failed (316 tests).
- Production Go + Chromium/WebKit: both pass at 1280/375/320px. Legacy mixed mark is visible as one two-tone star; atomic star/unstar persists across reload; canonical source contains exactly the two pre-provider units; the fixed readback warning stays in view and GET retry recovers; Unicode cross-pagination search and second-occurrence UTF-16 saves pass; canonical manual saves carry source version; raw annotations and unversioned canonical index writes are blocked. Late source/owner and real newer-revision response probes pass. Both fixtures reopen storage and assert one synthetic translation call each.
- `git diff --check`: passed. No native file edits, main merge, live data access, paid provider request or deployment occurred.

The full code/test hash manifest and actual runtime captures are [in evidence](evidence/canonical-transcript/README.md). Historical RED and intermediate logs remain at `/Users/tinyserve/.hermes/cache/scratch/canonical-transcript-evidence`; the final handoff supplies the exact remote-verified candidate SHA. This is completion of the separate corrected candidate, not release approval or a claim that the earlier presentation-only task fulfilled this requirement.

## Narrow time-range correction after `3de83f5`

Actual browser assertions first failed on both canonical (`0:00` instead of `0:00–0:03`) and legacy (`0:00` instead of `0:00–0:02`) blocks. The header now renders the full group range in exactly one `time` element, including the legacy group spanning indices 99/100. No backend code changed. The complete Node and production Go Chromium/WebKit harnesses were rerun; the prior full Go/race/vet results are reused only after matching every recorded backend hash and verifying the entire server tree against `3de83f5`. See the evidence index for correction-specific logs, screenshots and hashes. Distinct independent review remains pending with the parent.

Task-owned evidence was copied to the directory above with originals preserved. All new scratch (including Go cache and fixture temporary storage) is inside that directory.
