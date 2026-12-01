# Summary source contract and private rejection evidence

## Outcome / limits

This is a backend contract-hardening and forensic-retention candidate, **not proof that the historical live summary is repaired**. No production application requests, paid model calls, recovery submissions, deployment, quota changes, marker resets or merge were made. The one authorized replacement remains consumed. The discarded response cannot be recovered from its digest.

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

### 3. Complete future rejected text, private and expiring

All completed local rejection paths (schema/grounding/recommendations/child-citation) attempt to write a private sidecar before terminal summary persistence. It contains exact completed output bytes (base64, never a truncated excerpt), supplied source/children, prompt/schema snapshot, model/step/stage/receipt and transcript digest. It does **not** contain credentials, headers, provider stores or a manufactured usage receipt. It is not a raw SSE or provider billing archive.

- Files live under the existing private podcast storage directory's `summary-rejections`, **not** in Git, web assets, logs or public job JSON. Directory mode 0700, files 0600; names use owner/job/receipt hashes. Directory symlinks are refused.
- Retention checks current owner, job, claim, non-canceled row and exact transcript digest under the same cross-process store lock. Write → file fsync → rename → directory fsync. No checkpoint, previous attempt, consent token, quota or hold is reset.
- Policy for review: seven days from response completion, at most eight files per owner, 128 per store, 1 MiB per file. Complete maximum supported 65,536-byte text is tested, including worst-case control characters. No silent truncation/eviction of another receipt.
- Known storage/capacity obstruction is checked before reserving/dispatching a summary plan. A failure is `summary_storage_unavailable`, with no new attempted marker or provider call. This is a preflight, not a cross-request disk-space reservation: post-dispatch disk failure or concurrent capacity exhaustion remains possible and is explicitly `retention:"failed"` on the completed-invalid receipt, without automatic retry. `retention:"saved"` means the private write/fsync succeeded.
- Expiry/deleted-job cleanup runs on the existing server retention lifecycle at startup and once per minute, even without a recognition worker. Stopped/maintenance-fenced servers cannot purge until the next active retention pass. Cleanup preserves all durable summary response receipts and attempted markers. Deletion is ordinary filesystem deletion, not a promise of secure erasure from external backups/snapshots. Deployment policy must exclude this directory from longer-lived raw backups or independently expire them.
- No public forensic download/recovery API or automatic offline publication was added. A future supported owner-bound revalidation tool could use retained bytes only if its source digest still matches and the full unchanged validator passes. The existing discarded response is unrecoverable. Crash/power loss before evidence persistence, storage failure after dispatch, and unsupported older-writer rollback remain explicit forensic limits; no absolute “never lose evidence” claim is made.

## Why not replace quotes with IDs and server-generated excerpts now?

That could eliminate transcription mistakes in quote strings, but choosing an ID does not prove that the claimed fact is supported by that segment. Blindly attaching its whole text can change quotation length/meaning, violate the current 500-rune quote bound, or broaden reduction evidence beyond exact child quotations. Returning offsets or selecting from server-provided bounded excerpts is a separate generation contract requiring explicit semantics and tests. No such redesign, invented quote or relaxed grounding is included here. The conservative enum change removes unavailable IDs without changing what existing citations mean.

## Executed verification / review handoff

- RED→GREEN: typed citation subtype; real HTTP rejected-output retention; expiry/deleted-owner purge; startup purge without recognition worker; no send with unavailable evidence storage; production request schema binding to supplied IDs.
- Real loopback HTTP uses production prompt/envelope/SSE parser/validator and **synthetic** completed output. Wrong quote conforms to the source-bound schema and is rejected by grounding; wrong ID deliberately violates the new enum and is still rejected locally. Tests retain full output privately, keep zero saved steps/attempted markers, exclude public leakage, reopen/recover/claim without new AI calls, and verify exact terminal store bytes.
- The independent candidate's existing synthetic 1,848-segment/12-step recovery HTTP pipeline was copied under a distinct test name and strengthened with retention/branch assertions. Original source, archived prior work/summary, consumed consent and no-reclaim behavior are verified; the preserved candidate was not modified.
- Boundary tests cover global (not chunk-relative) IDs, 512-ID leaves, child-ID union/deduplication, unchanged schema constraints, owner/claim/source fences, symlink refusal, owner capacity, maximum output, post-dispatch storage fault and no automatic send.
- Final `go test -race -count=1 -json ./...`: **1,088 passing test/subtest events, 28 skips, zero failures**; `go vet ./...` and `git diff --check`: PASS. Private snapshot audit ran separately and passed (it is deliberately skipped in normal CI). No web/UI code changed.
- Exact-base archive baseline: **1,055 passing test/subtest events, 27 skips, zero failures**. The first archive included only `server`, so three served-web-assets tests failed from missing `web` fixtures; the failed log was retained, the exact-base `web` tree was added, and the complete baseline passed. No production code was changed to accommodate that setup error.
- Original checkout preservation: **309/309 file hashes, full status and HEAD identical**. Preserved `e75b1c212d2d319b555c1f2fc9c8997326d432c3` candidate remains clean at that SHA.
- Test receipts and read-only source audit output are in private scratch `summary-contract-forensics`. No raw private source/output is committed.

### Required decisions / remaining gate

Independent review must assess the enum/$defs provider contract and the proposed private retention policy (including backup exclusion and storage-failure limits) at the pushed SHA. No merge/deploy in this task. No new paid run is authorized. The live summary remains absent; this candidate prevents one structural failure family and makes future completed local rejections diagnosable, but it does not establish a cure for the historical unknown quotation/ID error.
