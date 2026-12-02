# Summary evidence selection contract — review candidate

## Scope and confirmed failure

Base: `cfa4456cd399d23a151ab526d5b97f05c5b97b51`. Isolated branch:
`fix/summary-evidence-contract`. This is a code candidate, not an actual recovered
user summary or authorization for another paid attempt. Deployment belongs to the
parent after a **distinct post-push review of the exact candidate SHA**.

The December 2 read-only diagnosis confirms two completed real leaf-zero
responses rejected as `quote_not_verbatim`, with valid schema and allowed source
IDs (90 and 170). All four historical attempts have zero saved steps. The source
and translation contain 1,848 fragments. The actual discarded quote is unavailable;
joining adjacent fragments, changing whitespace/Unicode, citing a different allowed
fragment and paraphrasing are possible explanations, **not proven historical causes**.
The original missing response receipt remains missing. Nothing here changes billing
certainty, refunds, holds or historical attempt markers.

## Contract change

New summary work uses `summary-evidence-v1`. Instead of asking the model to retype
transcript characters, each leaf supplies an immutable evidence table:

- An ID scoped to the source context (`e<original segment index>.<start rune>`).
- Original segment attribution, exact half-open rune bounds and original text.
- Units at most 500 runes, staying within **one source fragment**. Longer fragments
  split deterministically, preferring whitespace after rune 250; characters are not
  trimmed, normalized or combined. Multi-sentence evidence is allowed only when
  those sentences are within that explicitly supplied contiguous unit. Adjacent
  fragments remain separate citations, never a manufactured joined quotation.
- A context digest covering owner, job, source-language/target-language/source-time
  transcript hash, exact prompt, evidence policy/version and the actual planner.
  Worker lifecycle state is not part of this identity.

The new strict provider/local schemas accept `evidence_id`, not `quote`,
`segment_id`, arbitrary offsets, timestamp fields or the legacy citation object.
A shared schema definition enumerates exactly the IDs supplied to that request.
The model must echo the supplied context digest. The server independently checks
the entire schema, exact context, source-derived table and bounds, then resolves
**only the explicitly selected allowed unit**. It does not repair an unmatched
returned quote or search for substitute text. Legacy free-form responses are
rejected, not silently translated into this contract.

Interesting original-language phrases use `phrase_evidence_ids`, restricted to
that point's selected citations. The server appends their exact source text in
parentheses; the prompt prohibits retyping these quotations in narrative/title
fields. Schema text bounds reserve space for both optional resolved phrases, so a
valid selection cannot overflow the existing 1,200-rune public point bound.
Recommendations remain empty. No CEFR/vocabulary behavior is enabled.

**Honest limitation:** evidence membership and exact transcription are structural
checks, not a proof that a source supports the generated claim, that an interesting
phrase is useful, or that the model resisted every prompt injection. Narrative and
titles remain generated prose. The model still must select semantically appropriate
evidence; the prompt states this explicitly. Tests include an unsupported semantic
claim to ensure documentation does not mistake structural acceptance for semantic
verification. No paid model acceptance was attempted.

## Reduction and persistence

Reduction evidence is reconstructed exclusively from selected citations in its
children, verified against the original source. Both exact quote and evidence
identity must match a child: identical text at a different source span is not
interchangeable. The decoder and checkpoint validator preserve this restriction.

The public result retains narrative/topics and ordinary `segment_id`, `quote`,
`start`, `end` citations. An optional `evidence_id` adds provenance without changing
render/copy/navigation code. Times still identify the source fragment, not invented
word-level timing. Every saved step is revalidated against its plan, source and
contract on continuation, not against an unrelated learning checkpoint.

- Absent contract means legacy. The legacy prompt/schema and exact-substring
  validator remain strict and supported. Existing completed results are unchanged.
- A legacy attempt with saved steps continues under its legacy contract; no saved
  checkpoint is dropped or mixed into the new prompt. This deliberately does not
  claim to remove retyping risk from an already-started legacy checkpoint plan.
- New work and a **fresh explicitly consented recovery with zero saved steps** use
  the new contract. All four actual historical attempts meet the zero-step shape;
  the pure snapshot audit confirms a supported explicit offer.
- New recovery tokens bind the proposed context as well as prior work. An unaccepted
  pre-change offer must be refreshed; every already accepted token remains an
  idempotent historical replay. Owner/source/context/version mismatches are fenced.
- Unsupported future versions must receive an explicit compatibility policy; do
  not alter evidence-v1 in place and reinterpret saved work under another prompt.

Admission, quota/plan caps, cancellation, dispatch uncertainty and the complete
`previous_work` chain are retained. The upgrade performs no automatic POST, resend,
reset, consent acceptance, hold release or production store migration. No rejected
raw prose is retained or logged. The user’s actual summary is still unrecovered.

## Verification

The deterministic RED→GREEN tests first failed on missing span resolution, legacy
worker dispatch for a new consent, equal text at another child span, valid resolved
phrase overflow, missing prompt/planner binding and historical context mismatch.

Executed offline/synthetic checks:

- Actual Go HTTP GET offer → explicit POST → persisted store reopen → scheduler
  claim → production worker/provider transport → saved GET. Synthetic 1,848-fragment
  shape: 8 leaves + 4 reductions, 12 saved steps, all four prior attempts and the
  entire source/translation hash preserved, replay/startup/read paths send nothing.
- Strict arbitrary/out-of-leaf IDs, old quote objects, normalized/mutated table
  text, bounds, duplicated/case-variant keys, trailing JSON, uncited phrases,
  child expansion, same-text/different-span, owner/job/source/time/language,
  version/context and checkpoint-mixing rejection tests. Unicode, whitespace,
  contiguous multi-sentence units and stable serialization/IDs remain exact.
- Existing recovery suite retains explicit repeated consent, concurrent clicks,
  terminal old-token replay, uncertain/twin fences and legacy saved-step reuse.
  Synthetic providers were updated to speak the actual new contract; legacy
  decoder/diagnostic tests still exercise the original strict rejection branches.
- Full Go race suite: **1,134 pass / 31 skip / 0 fail**, plus `go vet ./...`.
  The additional skip is the opt-in private snapshot audit, executed separately
  under network denial. Full Node suite: **278 pass / 1 existing skip / 0 fail**.
- Chromium and WebKit full application against the real synthetic Go worker:
  cancel = zero POST, two distinct consents, first deliberate ID rejection then
  saved result, delayed pre-admission library GET, focus/scroll/transcript
  preservation and persisted reload. Per engine: 13 synthetic summary dispatches,
  zero translations/external requests/page errors, 12 saved steps. Resolved citation
  selection works in both; Chromium's real clipboard equals the selected text.
  Narrow saved screenshots inspected; no production UI source changes were needed.
- Pure audit against the supplied private snapshot, under OS network denial:
  4 attempts, 0 saved, 1,848 source units resolved exactly, plan 12 = 8 + 4, explicit
  offer available. No store-open helper, token/prose output or provider invocation.

Evidence is private scratch data, not committed user content:
`/Users/tinyserve/.hermes/cache/scratch/summary-evidence-*`.
The original checkout's recorded 655 file hashes, historical 309 dirty-file hashes,
HEAD and full dirty status are checked separately; no original files are edited.

## Remaining gate

Normal non-force candidate push, remote SHA verification, then **independent
post-push review** before parent-managed release. No Portal, deployment, production
summary request, paid experiment or recovered actual-user result is part of this
candidate. After release, only a new explicit user action can authorize another
bounded attempt; code correctness tests do not promise model semantic correctness.
