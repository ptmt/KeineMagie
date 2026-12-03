# Summary coherence: completed Folge 35

## Separate issue / TODO

Target: `/podcasts/episodes/folge-35-vertragstratsch-3898b1fe1b90?section=summary`.
This is a completed-output quality issue, not the separate Kribbelgruppe import failure or a request to retry it.

- [x] Fresh read-only production snapshot and exact deployed-code validation.
- [x] Trace saved final root, child checkpoints, response provenance and reader selection.
- [x] Review/test a versioned prompt-contract candidate (future work only).
- [ ] Push candidate and verify remote SHA.
- [ ] Distinct post-push review by parent before any deployment.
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

Executed on the final candidate:

- `cd server && go test -race -count=1 ./...`: PASS, `ok diktat/server 228.584s`.
- `go vet ./...` and `git diff --check`: PASS; added-line secret/unsafe-execution scan has no matches.
- `go test -count=1 -run 'TestSummaryEvidence(V2FreshAndV1Resume|SingleLeafDispatchScope)$' -v .`: PASS for both contracts, single-leaf and multi-level worker dispatch. Maximum tested v2 complete request is 292,602 bytes, below 300,000; v1 resumed maximum 196,193. Repetitive maximal synthetic output is preserved rather than silently deduplicated.
- Independent RED replay against baseline, substituting only the new version constant with its identical string literal so the test compiles: v1 passed; fresh v2 failed on selecting v1; single-leaf v2 failed on unsupported context. Codex also ran RED before each implementation step.
- Network-denied audit of the actual saved v1 root passed against both exact deployed code and the final candidate. Actual complete request sizes for its six checkpoints: 43,228 / 36,626 / 39,552 / 10,171 / 40,331 / 25,398 bytes. These are local serializer captures, not new provider requests.
- Baseline full `go test -count=1 ./...`: PASS, 129.094s. Baseline server/web trees equal origin/main. An initial baseline run failed only because the local private audit lacked its opt-in skip; that audit harness was corrected and the full baseline rerun. No product test was weakened.
- Fresh-context Codex final pre-push review found no blocking findings and passed targeted tests. This is not the separately required post-push review.
- Fresh readback confirms the entire target job remains exactly unchanged; the pristine snapshot hash remains unchanged. Original 655-file preservation manifest: zero mismatches, HEAD and full dirty status unchanged. Historical 309-file manifest: zero file mismatches and same HEAD (its historical status predates the 655-file state).

Codex CLI was actually used with `codex exec --sandbox workspace-write` for diagnosis, TDD implementation, scope correction and independent reviews. Sandboxed shared-cache/local-socket limitations were not bypassed by broadening permissions: isolated local caches and allowed synthetic transports were used; full fixture tests ran through the ordinary authorized test runner. No private prose was provided to Codex.

At push preflight, origin/main had advanced independently to `bcb7e827516f7e8782298327254b52268aa14c33` (Kribbelgruppe translation-boundary fix). This candidate remains based on the explicitly tested `a622c03`; it does not overwrite that worker's changes. Parent must integrate/review against the latest main before deployment, including the shared `summarizeImport` boundary.

## Limits and safety

No claim of repaired cached prose or real-provider quality improvement. No production writes, regeneration, admission changes, budget changes, receipt deletion, or paid podcast calls. Private snapshots remain outside the repository; no raw source/provider prose was sent to Codex or included here. Codex received only sanitized structural counts and source-code tasks. A future prompt improvement cannot retrospectively rewrite this completed result and must preserve old version/context/checkpoint compatibility.
