# Native canonical transcript candidate

This native counterpart consumes the immutable source units described in [CANONICAL-TRANSCRIPT.md](CANONICAL-TRANSCRIPT.md). Canonical sentences are prepared by the server before translation. Native never regroups them or requests AI work while reading, searching, selecting, marking, or refreshing.

Each server reading unit has one full first-to-last time range, one 44-point star, and one ellipsis. Legacy units retain each original source and its own translation, in order, without flattening those pairs into a guessed alignment. Wide views show original left and translation right. Narrow views stack readable columns. Numeric citation/search/checkpoint anchors still identify original constituents; scrolling resolves those anchors to the enclosing complete reading unit, including at a pagination edge.

Partial legacy membership is exposed with a half-filled star. Its action sends one explicit desired state to the atomic unit route; it never loops over individual PUTs. A complete unit's star removes all members. Only absent `transcript_units` uses old-server singleton rendering and the existing individual passage route. Canonical string IDs are opaque and may contain dots. Raw recognition is read-only until source publication. Readiness follows the server-provided unit kind: a protected historical translation checkpoint explicitly exposed as legacy remains legacy even when its admission policy field says `canonical-v1`. Canonical IDs/provenance without a source version are rejected.

Exact source selections use the original constituent and original UTF-16 range, not a first-occurrence search or translation alignment. Separate selectable source views prevent cross-constituent selection. Translation has no vocabulary action. The submit handler independently validates membership, source side, surrogate boundaries, exact selected bytes, readiness, and source version. Unselected manual entry is only available for singleton units and carries the canonical source version when present. Source search uses canonical-equivalent matching while preserving original offsets. Historical saved quotes acquire no inferred occurrence or new meaning.

Mark receipts are authoritative full snapshots with monotonic revisions. Native persists an acknowledgement before its GET-only readback. A failed readback retains that receipt and exposes a fixed on-screen warning that says the save succeeded but refresh failed. An uncertain/lost ACK is recovered by revalidating readiness and reading authoritative membership. Owner/session generation, cancellation, source content/version and request identity fence late responses. Local readiness loss throws cancellation and never fabricates HTTP 401; actual same-session 401 still revokes credentials.

## Release BLOCK

**Do not activate canonical admissions for installed clients yet.** Older installed native clients cannot safely annotate canonical sources. Parent/backend review must require an explicit supported native capability before server activation, pending rollout of the updated native client. This task does not implement, change, or approve backend capability gating. Shipping this candidate alone does not clear the block.

All older writers must also be fenced as documented in the server contract. Independent post-push review, final integration, upload, activation, and deployment belong to the parent. This candidate does not merge an autodeploy branch, upload, or call production generation.

Detailed commands, TDD failures, final results, screenshots and known limitations are recorded separately in [native canonical evidence](evidence/native-canonical/README.md).
