# Summary source contract and metadata-only rejection diagnostics

## Outcome / limits

This is a backend contract-hardening and metadata-only diagnostics candidate, **not proof that the historical live summary is repaired**. No production application requests, paid model calls, recovery submissions, deployment, quota changes, marker resets or merge were made. The one authorized replacement remains consumed. The discarded response cannot be recovered from its digest.

Fresh base: `56621e10382b8abf5bc94bc7eb0b67396da8c168` (`origin/main`). Worktree: `/Users/tinyserve/Projects/KeineMagie-summary-contract-forensics`, branch `fix/summary-contract-forensics`. The independent `e75b1c2` UI candidate and original dirty checkout are not inputs to a merge and were not edited. No TODO/shared planning files changed. Post-push independent review of this exact candidate is required before merge/deployment.

## Historical evidence (private snapshot, not a new live observation)

Read the existing `SUMMARY-RECURRENCE-CITATION.md` in the preserved candidate and the sanitized receipts in the private `summary-recurrence` scratch directory. The replacement was accepted on **December 1, 2026 at 15:34:06.283842003 UTC**. A completed response arrived **15:34:23.296941203 UTC**, leaf step 0, 3,719 bytes, strict schema passed, broad rejection `citation`, zero saved steps, one completed response. Original summary/work remain archived. It is still unknown whether the output used an unavailable segment ID or a non-verbatim quote. This investigation did not reread production or audit an invoice.

## Audit: what actually reaches the provider and validator

- `podcast_summary.go` builds leaf `segments` as `{id, text}` from the original **global zero-based** array index, not a chunk-relative index. The allowlist comes from the same `step.IDs`. Reduction sends no raw segments, only validated child summaries; its allowed IDs come from child citations. No translation text is substituted for source text.
- `podcastSummaryInstructions` asks for original segment IDs and verbatim source citations; reduction must keep exact child citations. The input field is named `id` and output field `segment_id`; there is no hidden quote-tag syntax, generated citation token, source substring truncation, or omitted ID table. The schema describes the output structure, not the source-ID mapping. Prompt instructions are not a structural guarantee.
- `learningGenerate` marshals JSON source input into a user-message string, then marshals the Responses envelope. `text.format` is `json_schema`, `strict:true`, name `episode_learning`; `store:false`, `stream:true`, `max_output_tokens:12000`. The summary-specific instructions replace the learning prompt. Input JSON is bounded at 300,000 bytes. The local leaf plan uses 12,000 **source runes**, at most 512 whole segments; it does not split a segment across chunks.
- `readPodcastTranslationSSE` accepts only a completed terminal snapshot, checks streamed deltas against it when present, rejects refusal/incomplete/inconsistent output, and bounds completed text at 65,536 bytes, SSE events at 1 MiB and the stream at 2 MiB. The retained historical completed 3,719-byte/schema-valid receipt is not evidence of local output truncation or a token-limit failure. Actual historical token usage was not retained/audited.
- The decoder rejects duplicate/unknown/missing keys and wrong schema shape first. Citation checking then requires **allowed ID AND in-range ID AND exact `strings.Contains(source, quote)`**. JSON escapes are decoded; no Unicode NFC/NFD normalization, punctuation repair, whitespace folding, fuzzy quote matching or cross-segment concatenation occurs. Timestamp fields are not supplied by the model: they are attached from the exact selected source segment after validation. Reductions additionally require the exact `(ID, quote)` pair to appear in children.
- Thus strict-schema success never guaranteed factual or quotation correctness. The old schema's citation `segment_id` was any integer and its quote any nonempty string up to 500 runes. Both an unavailable ID and a made-up quotation could comply with that structural schema while correctly failing local grounding.

### Exact private source audit — read-only, no store opening or network

`TestSummaryPrivateSourceContractAudit` read the existing private snapshot with `os.ReadFile` only. It checked the current transcript digest and complete checkpoint, rebuilt the actual plan, round-tripped JSON for every supplied segment and validated **synthetic exact-source citations** for all 1,848 segments. It did not reconstruct or claim to reproduce the discarded response.

| Leaf | Original IDs | Segments | Source runes | Input JSON bytes |
|---|---|---:|---:|---:|
| 0 | 0–252 | 253 | 11,797 | 17,192 |
| 1 | 253–500 | 248 | 11,967 | 17,354 |
| 2 | 501–759 | 259 | 11,955 | 17,598 |
| 3 | 760–1034 | 275 | 11,958 | 17,959 |
| 4 | 1035–1286 | 252 | 11,969 | 17,689 |
| 5 | 1287–1516 | 230 | 11,968 | 17,225 |
| 6 | 1517–1784 | 268 | 11,988 | 18,098 |
| 7 | 1785–1847 | 63 | 4,288 | 5,806 |

Eight leaves, twelve total steps, 87,890 source runes. Every source string was valid UTF-8. Non-ASCII text is present, but none of these source segments contained the tested JSON-sensitive characters (`<>&`, quotation mark, backslash, newline, carriage return, tab). Exact-source synthetic citations all passed. Separate synthetic tests exercise JSON escapes, composed/decomposed Unicode, invented tags and cross-segment quotes. **No source serialization, unavailable-input-ID, normalization or chunk-boundary corruption was proven in this snapshot.** A model could still have altered a quote; the missing response prevents checking that hypothesis.

## Concrete changes justified by that audit

### 1. Bind the wire schema to supplied source IDs

For summary-only generation, the citation definition now contains an integer enum equal to the exact source/child ID set for that request. It is shared through `$defs`/`$ref` across narrative, topics and recommendations. This avoids repeating a 512-ID enum three times and exceeding the documented provider limit of 1,000 enum values. Other learning generation and the local validator's accepted grounded semantics are unchanged. Empty, negative or oversized whitelists fail before dispatch.

This fixes a **proven contract gap**, not a proven historical cause: a schema-conforming response can no longer choose an ID outside the supplied set. Quotes still require local exact-substring and reduction-child checks. No citations are dropped, normalized, widened, substituted or fabricated. A deliberately nonconforming synthetic provider remains rejected locally.

Official contract consulted: OpenAI's Structured Outputs guide (`https://platform.openai.com/docs/guides/structured-outputs`), “Handling mistakes”, “Limitations on enum size”, and “Definitions are supported”. Its guarantee covers supplied schema constraints; it explicitly warns structured outputs can still contain mistakes. The documentation lookup was read-only; no inference endpoint was called.

### 2. Preserve which citation check failed

`learningCitationError` distinguishes `segment_id` from `quote_not_verbatim`, records the numeric segment ID, and unwraps to the existing `learningValidationError("citation")`. Existing public error/retry policy is unchanged. The typed branch is saved only in private response metadata, not raw logs or public JSON. Older `citation` receipts remain unknown; they are not retroactively relabeled.

### 3. Remove raw-response sidecars before deployment

**Decision after independent review of `b937403d2d4314c9a33c37f118d50c3dad23f436`: drop the optional raw-retention feature entirely.** The product needs robust summaries, not a new forensic storage platform. Keep only the bounded non-content typed citation branch in the existing receipt, alongside the existing digest/byte count. No rejected prose, source copy, prompt/schema snapshot or raw SSE is newly persisted. Raw historical responses remain unavailable.

The review found P1 (sidecar cleanup irreversibly fenced global admission) and P2 (an early malformed record prevented other valid expiry). Both affected code paths are **removed, not repaired**: no sidecar writer, capacity/readiness gate, cleanup sweep, lifecycle hook, retention status field or sidecar directory creation remains. `server_runtime.go` returns byte-for-byte to the base. There is no optional forensic storage health state to maintain and no cleanup retry loop to add. Tests of the removed feature are replaced with metadata-only HTTP and unused-path lifecycle regressions; the exact original independent probes were reproduced RED before removal.

#### Backup/retention gate

The existing six-volume backups recursively preserve complete durable data; seven-day expiry in a live directory would not purge archived private payloads. **There is no seven-day total-retention promise.** Rather than add new indefinitely archived private response content or redesign backups for a diagnostic feature, this candidate creates no raw-response sidecars at all. Generic backup preservation, six-volume coverage, archive policy and existing backups are unchanged; there are no new exclusions or metadata-only backup substitutions.

This feature was not deployed: there are no already-deployed sidecars from this candidate requiring a migration. No existing data or backups are deleted, rewritten or restored. Removal is source-code removal only. Synthetic pre-existing files, malformed records and external symlink targets in test directories remain untouched; this is deliberately not a purger for hypothetical out-of-band sidecars. No production inspection was performed as part of this correction. If evidence of a separate deployment appears, stop and review its existing data policy rather than silently deleting it.

The remaining typed metadata preserves `segment_id` versus `quote_not_verbatim` and the numeric ID, with the old broad `citation` category via `Unwrap`. The whitelist, strict schema, exact-quote/child checks, owner/claim boundaries, paid receipts, consumed consent and summary/recovery caps are not relaxed. No new paid call is authorized by this removal.

## Why not replace quotes with IDs and server-generated excerpts now?

That could eliminate transcription mistakes in quote strings, but choosing an ID does not prove that the claimed fact is supported by that segment. Blindly attaching its whole text can change quotation length/meaning, violate the current 500-rune quote bound, or broaden reduction evidence beyond exact child quotations. Returning offsets or selecting from server-provided bounded excerpts is a separate generation contract requiring explicit semantics and tests. No such redesign, invented quote or relaxed grounding is included here. The conservative enum change removes unavailable IDs without changing what existing citations mean.

## Verification / independent review handoff

### Prior candidate evidence (historical, not this correction's test totals)

The original candidate had 1,088 passing test/subtest events and 28 skips in its race suite. Exact-base archive baseline had 1,055 passing events and 27 skips; its initial missing-web-fixture run was corrected without production edits. Its private source audit ran separately, read-only; normal CI intentionally skips that private input. The original review report and probes are at `/Users/tinyserve/.hermes/cache/scratch/postpush-b937-review.md` and `postpush-b937-probe/server/independent_postpush_test.go`.

### Correction verification

- Re-ran the exact independent P1/P2 probes against the preserved candidate archive: both failed for the reported reasons, with zero provider calls. P2's obsolete expiry API cannot run against a candidate with no sidecar storage; this is removal, not a claim that the old sweep now passes.
- New committed metadata-only loopback HTTP regression was RED on the raw-retention receipt, then GREEN after removal. It exercises wrong-ID, non-verbatim-quote and schema rejection through the production request/SSE/validator; checks source whitelist, no sidecar creation, no raw/base64 rejected text in durable fixture files, typed metadata, sanitized public response, preserved attempted markers and byte-identical terminal state after reopen/recovery/claim. All provider responses are synthetic.
- New lifecycle regression was RED for obstruction, malformed-plus-expired records and a directory symlink, then GREEN after removal. Unrelated admission remains open, obstruction removal does not require marker resets, existing data and symlink targets are unchanged, and maintenance makes zero provider calls.
- The synthetic 1,848-segment/12-step recovery HTTP pipeline retains exact typed branch/ID assertions, original source, archived prior work/summary, consumed consent replay and no reclaim. No automatic retries or new paid requests are enabled.
- Full correction suite is recorded in the accompanying `SUMMARY-METADATA-ONLY-REVIEW-HANDOFF.md`; the post-push handoff supplies the exact remote-verified SHA.

### Remaining gates

A fresh independent reviewer must review the pushed correction SHA against `b937403d2d4314c9a33c37f118d50c3dad23f436` and the complete candidate against `56621e10382b8abf5bc94bc7eb0b67396da8c168`. This implementer does not declare independent review PASS. The separate `e75b1c2` UI candidate remains unmerged; integrated review is still required before deployment. No merge/deploy or paid recovery is performed here. The live summary remains absent; the retained schema fix prevents one structural failure family but does not prove a cure for the historical unknown quotation/ID error.
