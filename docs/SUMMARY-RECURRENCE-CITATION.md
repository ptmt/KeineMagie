# Summary recurrence: verified citation rejection; UI loop correction

## Current outcome and boundary

The summary is **still not created**. This candidate fixes the misleading recovery action and copy, **not the provider's rejected citation output**. Do not describe it as a working summary or a proven prompt/parser repair. No deployment, production mutation or paid application request was performed in this investigation. Parent must request the distinct independent **post-push review** before considering publication.

Base: `56621e10382b8abf5bc94bc7eb0b67396da8c168` (fresh origin/main). Isolated worktree: `/Users/tinyserve/Projects/KeineMagie-summary-validation-root`, branch `fix/summary-validation-root`. Native KM001, web flicker, existing bounded recovery, schema/citation validators, quotas, holds and production writer are unchanged.

## Fresh production evidence — 2026-12-01

The earlier sign-in blocker in `SUMMARY-RECEIPT-RECOVERY.md` is **superseded for this user's attempt**. The private authoritative store now proves admission and a completed response:

| Event | UTC | Evidence |
| --- | --- | --- |
| Supported replacement accepted | 15:34:06.283842003 | One recovery receipt, max_steps=12, full previous summary/work archived |
| First replacement response received | 15:34:23.296941203 | step=0, stage=leaf, output_bytes=3719, reason=citation |
| Terminal state saved | 15:34:23.330524984 | completed job, summary attention / summary_invalid_output; attempted=true, zero saved summary steps, no result |

There is **one new completed model response**, not twelve. This consumed the previously authorized bounded replacement plan; its terminal failure is not permission for another plan. Provider invoice amount was not audited. The initial rejected attempt still has its original attempted marker and zero saved steps, with no typed response metadata.

This is not a POST that never arrived, a login failure, a JSON schema rejection, a reduction-child-citation error, or merely a lost rendered result. The actual decoder passed strict JSON/schema decoding and failed leaf source grounding. At this stage `citation` means either (a) the cited segment ID was outside the supplied leaf's allowed set/range, or (b) the quote was not an exact substring of that segment's source text. The discarded response was not retained: its digest and byte count cannot distinguish those cases or reconstruct the offending quote. No invented provider output, guessed root cause, silent normalization, citation dropping or weakened grounding was introduced.

Read-only/network-disabled volume reads and pure planner/hash checks confirmed the exact transcript digest, complete 1,848/1,848 checkpoint, 12-step plan and zero result. Filtered access-log aggregates show the matching GET and POST, but those logs alone lack sufficient status detail; the durable receipt is the admission proof.

### Preservation

- Raw serialized 1,848-segment source/translation array is byte-identical to the predeployment backup; SHA-256 `5f50270fe598156b0fed37f340d2cf6cd26acc39e05cb3b3915a7c14e7dc7967`.
- Archived previous summary and complete work equal their original values. Translation pending/resume/source fields retained; normal claim/lease and updated_at changes distinguish the executed worker from the predeployment snapshot.
- During this investigation all job rows, including the target and both receipts, stayed exactly equal. The whole jobs.json file did change in its **subscriptions** field; do not claim the entire store was frozen or byte-identical.
- Running revision remains `99f30cbf306f87f3a8080b0bf1e3266dd9f16581`. Environment including limits matches the predeployment environment (excluding generation launch token). No hold/accounting adjustments or reset markers were written. Invoice/hold accounting was not re-audited.
- Original dirty checkout: **309/309 file hashes, HEAD and full status exact**. No other worktree modified.

## Proven UI defect and narrow correction

The reader offered recovery solely from the public `summary_invalid_output` state. That state is identical before and after the single replacement is consumed. The backend correctly returns no further recovery token, but the UI kept presenting “Повторить создание…” and “требует проверки”.

The reader now checks the existing authenticated **GET-only** recovery offer before showing that action; missing, pending or failed reads never authorize it. A read failure offers **Обновить статус**, not another model call. The actual click still fetches a fresh offer and retains exact consent, owner/job/navigation fences and the unchanged POST contract. If a previously offered token disappears, the button is removed without prompting or sending. Consumed/unavailable recovery is explained separately from the automatic model-output validation failure, in all five locales; there is no request for the user to verify their transcript.

This correction prevents the false retry loop. It does **not** make a further recovery eligible, rewrite an old receipt, recover discarded prose, or fix the model output.

## Executed verification

- Browser RED before implementation: completed invalid output with no server offer still rendered recovery (`browser-red.log`). GREEN: Chromium and Playwright WebKit, module and real application assets with synthetic intercepted APIs, five locales. Consumed recovery has no repeat button; status failure/pending/stale-owner reads send zero POSTs. Two further RED→GREEN cases verify first-attempt rejection while the same reader stays open and replacement of a delayed eligibility read by a newer terminal receipt. Status/state/timestamp transitions refresh eligibility; read generations avoid coalescing a new receipt's lookup with an older in-flight response. Existing explicit accept, canceled keyboard focus, six stale-view transitions and deliberately moved focus pass. Full-app tests send zero POSTs and have zero page errors. Russian narrow WebKit runtime screenshot directly inspected.
- Existing full-app keyboard fixture had the already documented initial-navigation focus race. Committed its navigation-restoration settling precondition and explicit dialog-event wait without weakening the same-action-focus or no-POST assertions. The failed intermediate receipt is retained.
- Added real loopback HTTP handler/provider pipeline tests using synthetic 1,848-segment / 12-step fixtures: recovery GET → consent POST → reopen → claim → completed SSE → leaf citation rejection → terminal GET with no offer → idempotent old-token POST with no new work. Both wrong-segment and non-verbatim-quote cases preserve old receipts and all segments, stop after one response and keep zero saved steps. These establish the boundary, not the contents of the discarded live response. Initial test setup incorrectly used claimed-job update for fixture seeding; corrected to the existing fixture's locked store setup, not a production bypass.
- Full `go test -race -count=1 -json ./...`: **1,058 passing test/subtest events, 27 skips, zero failures** (1,059 pass events including package). `go vet ./...`: PASS.
- `node --test web/tests/*.test.mjs`: **271 pass, 1 existing skip, zero failures**; existing localStorage experimental warning.
- `git diff --check`: PASS. Backend production source and ops are unchanged; only a new Go test was added.

Private evidence: `/Users/tinyserve/.hermes/cache/scratch/summary-recurrence/` (`aggregate.json`, `preservation.json`, `go-race.jsonl`, `node-final.log`, `browser-full-final.log`, `consumed-{engine}-{locale}.png`, failed receipts). Private store snapshots are deliberately outside Git. Do not reuse the previous release audit's hard-coded `new_paid_requests_this_release:0` as current evidence.

## Remaining blocker / next gate

The exact rejected citation cannot be diagnosed further from retained evidence. No additional paid experiment is authorized after this consumed plan. Do not ask the user to repeat the button, re-sign-in, reset markers or approve a blind twelve-request retry. A genuine output-generation repair needs specific evidence or an independently justified, synthetically proven citation-generation contract change; another receipt wrapper or speculative prompt tweak is not that repair. The parent should report the confirmed citation rejection and forensic limit plainly, review this exact pushed **UI-only correction** independently, and keep the live summary task open.
