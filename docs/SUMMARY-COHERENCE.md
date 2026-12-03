# Summary coherence: completed Folge 35

Current status: [code published and verified](SUMMARY-COHERENCE-PUBLICATION.md). This is code-only publication; improved real-provider semantic quality is **not proven**, and saved completed summaries were not regenerated.

## Separate issue / TODO

Target: `/podcasts/episodes/folge-35-vertragstratsch-3898b1fe1b90?section=summary`.
This is a completed-output quality issue, not the separate Kribbelgruppe import failure or a request to retry it.

- [x] Fresh read-only production snapshot and exact deployed-code validation.
- [x] Trace saved final root, child checkpoints, response provenance and reader selection.
- [x] Review/test a versioned prompt-contract candidate (future work only).
- [x] Push candidate and verify remote SHA.
- [x] Distinct post-push review by parent before any deployment.
- [ ] Evaluate actual generated coherence only after separately authorized new inference; no automatic regeneration of this completed result.

## Confirmed evidence (2026-12-03 08:04 UTC)

Fresh origin/main: `a622c038c51d8db1865f74752accf87f293fc169`.
Fresh Docker runtime label: `2c2158117d00f1a3d5602cff9ce5302fafdec4ae`, started 2026-12-02 22:49:23 UTC.
The target has 767 source/translated segments, completed summary under `summary-evidence-v1`, six valid saved steps/receipts (four leaves and two reductions), and no pending attempted marker. Completion receipt is 2026-12-03 07:48:37 UTC; model receipts identify `gpt-6-luna`.

A network-denied pure Go audit against the exact runtime code passed actual transcript hash, context, every saved checkpoint, exact selected evidence/citations, child-citation provenance, and equality of the published result to the last checkpoint. The final reduction consumes steps `[4,3]`; step 4 consumes leaves `[0,1,2]`. No alternate learning-analysis record matches this target.

The published root contains four narrative paragraphs and six topics (18 points total). There are no exactly repeated point strings, and no root point is an exact copy of a child point. Its narrative evidence order advances through source IDs 69–130, 461–598, 719–725, then returns to 161–184. The last topic similarly returns to 161–222. This demonstrates stored ordering, not a proof of semantic redundancy: nonmonotonic citations can be legitimate thematic organization.

Source inspection confirms the worker publishes only the final root and the reader renders one selected result. It does not render private checkpoints or concatenate leaf summaries. The current generic synthesis prompt does not clearly distinguish a single overview from complementary topical detail, or explicitly prevent repeated child introductions. This is a plausible quality-contract weakness, **not a proven semantic explanation of every sentence in the saved result**. No deterministic string-deduplication or sorting is justified from this evidence.

## Candidate and verification

Fresh work uses `summary-evidence-v2`: explicit worker-plan-derived `stage`/`scope`, a single whole-episode synopsis at the root, complementary topical detail, logical/source ordering, and no repeated child introductions. Single-leaf roots are explicitly whole-episode; intermediate reductions remain partial. V1 prompt bytes/context/input behavior and all old checkpoints remain compatible. No schema weakening, content filtering, extra inference steps, retry changes or saved-result rewrites.

Historical verification on the original candidate, before integration with newer main:

- `cd server && go test -race -count=1 ./...`: PASS, `ok diktat/server 228.584s`.
- `go vet ./...` and `git diff --check`: PASS; added-line secret/unsafe-execution scan has no matches.
- `go test -count=1 -run 'TestSummaryEvidence(V2FreshAndV1Resume|SingleLeafDispatchScope)$' -v .`: PASS for both contracts, single-leaf and multi-level worker dispatch. Maximum tested v2 complete request is 292,602 bytes, below 300,000; v1 resumed maximum 196,193. Repetitive maximal synthetic output is preserved rather than silently deduplicated.
- Independent RED replay against baseline, substituting only the new version constant with its identical string literal so the test compiles: v1 passed; fresh v2 failed on selecting v1; single-leaf v2 failed on unsupported context. Codex also ran RED before each implementation step.
- Network-denied audit of the actual saved v1 root passed against both exact deployed code and the final candidate. Actual complete request sizes for its six checkpoints: 43,228 / 36,626 / 39,552 / 10,171 / 40,331 / 25,398 bytes. These are local serializer captures, not new provider requests.
- Baseline full `go test -count=1 ./...`: PASS, 129.094s. Baseline server/web trees equal origin/main. An initial baseline run failed only because the local private audit lacked its opt-in skip; that audit harness was corrected and the full baseline rerun. No product test was weakened.
- Fresh-context Codex final pre-push review found no blocking findings and passed targeted tests. This is not the separately required post-push review.
- Fresh readback confirms the entire target job remains exactly unchanged; the pristine snapshot hash remains unchanged. Original 655-file preservation manifest: zero mismatches, HEAD and full dirty status unchanged. Historical 309-file manifest: zero file mismatches and same HEAD (its historical status predates the 655-file state).

Codex CLI was actually used with `codex exec --sandbox workspace-write` for diagnosis, TDD implementation, scope correction and independent reviews. Sandboxed shared-cache/local-socket limitations were not bypassed by broadening permissions: isolated local caches and allowed synthetic transports were used; full fixture tests ran through the ordinary authorized test runner. No private prose was provided to Codex.

Historical push preflight: origin/main had advanced independently to `bcb7e827516f7e8782298327254b52268aa14c33` (Kribbelgruppe translation-boundary fix). At that point the candidate was based on the explicitly tested `a622c03` and still required integration with newer main. The integration below supersedes that pending integration status.

## Current verified integration (2026-12-03)

In the isolated `integration/summary-coherence-v2` clone, merge commit `d267d79ef779122bca3926f7700ad25002ec5b95` combines coherence candidate `fdd8f7aad6a8ea154c8700c43ca3b1bcf3ed646e` with fetched main `8bf25a4a3cb6a3f94d6705f61a0f9ca981a4a7f8`. Main's SHA was verified with `git ls-remote` before fetching. The merge completed without conflicts. The preserved candidate was compared read-only: its Kribbel code and tests were already present in main, whose newer incident documentation was retained.

Fresh verification on the merged source:

- Corrected RED replay against the actual fetched main source: v1 resume and single-leaf v1 passed; fresh v2 failed because main selected v1, and single-leaf v2 failed on unsupported context. The first replay did not compile because two existing fixture tests still referenced v2 constants; the corrected replay also used main's versions of those fixture files and substituted the new version constant with its identical string literal in the v2 test. All temporarily substituted files were restored byte-for-byte before GREEN testing.
- Focused coherence/v1 resume/single-leaf, rejected-summary admission, Kribbel translation continuation and uncertainty-fence tests: PASS, `ok diktat/server 12.577s`. V1 prompt hash, context, checkpoints, completed-work idempotency and single-leaf/multi-level dispatch passed. Maximum complete request sizes remained 292,602 bytes for v2 and 196,193 for resumed v1.
- The first full server race run failed under the sandbox because synthetic localhost TCP listeners were denied (`bind: operation not permitted`), ending with exit 1 at 37.980s. This was not a passing run. The same `go test -race -count=1 ./...` command then ran through a separate one-time tool approval and passed with exit 0: `ok diktat/server 228.466s`.
- `go vet ./...`: PASS. `node --test web/tests/*.test.mjs`: 282 passed, one skipped, zero failures. Git whitespace checks passed.
- Source comparison confirmed the v1 prompt declaration is byte-identical to fetched main. V2 applies only to future fresh work, with explicit stage/scope and whole-episode ordering guidance; saved summaries are not rewritten. Existing v1 and legacy checkpoint resumability, immutable history, idempotency and uncertain-outcome fences remain covered by the focused and full suites.
- The merged web tree and Kribbel docs/boundary code match fetched main, retaining compact transcript presentation and lazy bootstrap. Only the eight coherence files differ from that main. The empty lock generated by tests was moved out of the repository and excluded from the commit. The preserved candidate and original dirty repositories were not modified by this integration session.

Historical pre-publication status, superseded by the [verified publication record](SUMMARY-COHERENCE-PUBLICATION.md): the proposed push was canceled before approval or execution so this documentation could be updated. At that point neither remote SHA verification nor the separate parent post-push review was complete. No deployment, production calls, paid inference, regeneration, saved-summary rewrite, retry/hold/budget behavior change or canonical TODO edit had been performed by that integration session.

## Limits and safety

No claim of repaired cached prose or real-provider quality improvement. No production writes, regeneration, admission changes, budget changes, receipt deletion, or paid podcast calls. Private snapshots remain outside the repository; no raw source/provider prose was sent to Codex or included here. Codex received only sanitized structural counts and source-code tasks. A future prompt improvement cannot retrospectively rewrite this completed result and must preserve old version/context/checkpoint compatibility.
