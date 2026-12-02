# Summary evidence aggregate-input correction

Base: `5a8927e60206239239fa398e62be1fbc451ee524`.
This is implementation/test evidence, **not an independent review verdict**.
No deployment, production-store access, or paid provider requests were performed.
The actual owner's summary remains unrecovered; no new spending consent exists.

## Correction and invariant

The worker sends a transport-only view of validated evidence-v1 child checkpoints:
all narrative/topic points and titles remain in order, citations retain selected
IDs, and text is a lossless sequence of literal strings and exact selected-evidence
references. Short spans remain literal when JSON reference overhead would increase
size. The existing deduplicated evidence table contains exactly the union of child
selected citations, not arbitrary source spans. The local decoder and child-citation
checks are unchanged. Tests reconstruct every child text/phrase and citation from
the actual provider input and compare it with the original saved checkpoint.

The 300000-byte inner-content ceiling is unchanged. The complete JSON provider body
is additionally bounded at 300000 bytes, including string escaping, instructions
and schema. Nothing is truncated or silently omitted. Truly excessive input stops
locally with `summary_input_rejected`; five web locales explain that the **next**
request was not sent, saved work remains, and support should be contacted.

That classification is based on a typed error produced strictly before calling the
write-ahead admission callback, not on `Attempted == false`. Once that callback
starts, persistence, quota and transport errors remain conservative unknown
outcomes. Existing holds, attempted markers, history, receipts and retry rules are
not reset or relaxed.

Durable/public result structures, evidence-v1 version/instructions/context digest,
source-owner binding, planner and legacy checkpoint decoder remain unchanged.
The new input representation is reversible and does not migrate stored work.
No private snapshot or original 655/309-object receipt was rewritten or re-audited.

## RED → GREEN receipts

The independent overlay was run on the exact base and reproduced:
72 segments × 500 characters, three valid saved leaves, wire outputs of
9185/9465/9465 bytes, 9 selected evidence units, 470847-byte expanded next input;
worker `attention / summary_outcome_unknown`, `attempted=false`, zero dispatches.

The committed `TestSummaryEvidenceReductionExpansionWorker` also fails when the
base `server/podcast_summary.go` is supplied through a Go overlay (other current
files remain in place): the same 470847-byte input and unknown/zero-send outcome.
This lets reviewers reproduce the regression without editing another worktree.
The unmodified committed test passes with the corrected worker: 42742-byte compact
content, 52095-byte provider body, completed durable reduction, exactly one send,
and byte-equivalent saved children.

Additional committed cases prove:
- Genuine excessive escaped input: zero sends, typed local failure persisted,
  identical work/history digest, and no automatic rerun.
- Inner content below 300000 but aggregate body above it: no admission callback
  or provider send.
- Admission callback failure stays non-local even with zero actual sends;
  unknown transport keeps its attempted fence.
- Short selected spans do not amplify text through reference overhead.
- 1848 segments, 8 leaves and 4 reductions through the real worker: 12 synthetic
  sends, maximum provider body 292662 bytes. Every child point/citation/phrase is
  checked after serialization. Output uses maximum cardinalities/titles and the
  largest repeated claim fitting the unchanged 65536-byte response-text limit.

Commands executed successfully on this correction:

```sh
# in server/
go test -race -count=1 ./...
go vet ./...
go test -race . -run '^TestSummary(EvidenceReductionExpansionWorker|EvidenceExcessiveLocalWorker|ProviderAggregateBodyBound|ProviderAdmissionCallbackFailureIsNotLocal|ProviderAdmissionFailureRemainsUnknown|EvidenceMaximumMultilevel1848|CompactShortEvidenceDoesNotAmplify)$' -count=1 -v
# repository root
node --test web/tests/*.test.mjs
python web/tests/episode_summary_browser.py
SUMMARY_REPEATABLE_EVIDENCE=<scratch-output> SUMMARY_DELAY_LIBRARY=1 python web/tests/summary_repeatable_browser.py
```

Node: 279 tests, 278 passed, one skipped, zero failures. Browser tests passed in
Chromium and WebKit; local-error copy was checked in all five locales with no
render-triggered POST. The full-app synthetic Go fixture passed both engines:
1848 translations preserved, delayed-list/focus/scroll checks, two distinct
explicit synthetic confirmations, one known rejection followed by 12 saved steps,
zero translation sends or external requests. Resolved source quote rendering and
selection were checked in both engines; actual clipboard text was checked in
Chromium. These are synthetic acceptance tests, not actual-owner recovery.

Local receipts are under the Hermes scratch directory with prefix
`summary-evidence-aggregate-`: `committed-red.log`, `focused-green.log`,
`go-race-final.log`, `node.log`, `browser.log`, `fullapp-final.log`.
The default system Python lacked Playwright; browser runs used the existing
`km-session-venv/bin/python`, not a new package installation.

## Remaining limits / review gate

Schema-valid output is not necessarily semantically supported; selected IDs only
prove source membership and exact transcription. Very large legal combinations
can still exceed the aggregate cap and receive the explicit local rejection.
The existing 65536-byte response-text and 12000 output-token bounds remain; this
change does not increase them or authorize retry of a known invalid/unknown send.
The full maximum-schema text length can exceed the response-text bound even when
cardinalities are legal; the multilevel test explicitly respects both limits.

Push normally, verify the remote branch SHA, then request a separate reviewer
against that exact revision. Deployment and any actual paid recovery remain held.
