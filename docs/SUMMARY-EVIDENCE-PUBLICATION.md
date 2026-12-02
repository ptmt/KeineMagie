# Summary evidence contract — code publication

Published December 2, 2026; backend started **22:49:23 UTC**.

- Independently approved post-push candidate: `ee25a107da787bc592a61b64662d7b0a19455058`.
- Normal merge preserved fresh main `f184a8ac95100868e9c76c09834bc1524da92f13`; published source **`2c2158117d00f1a3d5602cff9ce5302fafdec4ae`**. Server/web/ops bytes remain identical to the reviewed candidate.
- **Build server docker image** run **46988126460**, job **143847372559**, success; immutable artifact **`ghcr.io/ptmt/diktat-server@sha256:6325b5865e8b74be59116b638dcda880b9bedb2d4b8a5e7679a4a10bc8d048cc`**.
- Actual registry image passed isolated network-denied drain, startup fence, one-use handoff/replay, ambiguous-hold and fresh terminal-job no-rearm tests before production. Existing normal `ops/keinemagie_lifecycle.py deploy` required positive same-generation ACK; no bootstrap, forced stop, old-writer rollback, migration or paid call.
- Fresh six-volume backup and both startup/before-edge inventories preserved **86 current durable files**, not the previous release's 83. Final read-only inventory remains exact, with no serialization exception. Budgets/holds/caps, all four historical attempts, source/translation 1848/1848, unrelated containers and worker/config remain unchanged. Original 655-file inventory and historical 309 dirty-file subset preserved; current original HEAD/status exact. The older 655 inventory's historical HEAD/status is not the current checkout baseline.
- **37/37 public assets** match source bytes; public TLS health **200**, history/Dictation/session **401**. Browser-Origin and invalid session-shaped native translation requests **401**; disabled legacy no-Origin route remains **503**, separately expected.
- Actual public guest Chromium rendered successfully. Live-byte static assets with synthetic Go APIs/worker passed Chromium/WebKit: cancel zero POST, distinct confirmations, known failure then 12 saved steps, stale-list polling/focus/scroll/transcript preservation, reload, exact resolved citation selection; Chromium clipboard matched. Five-locale local-input-error and GET-only retry controls passed. These are **synthetic provider tests, not actual-owner generation**. A guest harness initially waited for network-idle and timed out; DOM/identity readiness passed without changing application code.
- Exact-source pure audit of the fresh private snapshot under OS network denial: **4 attempts, 0 saved, 1848 exact evidence units, plan 8 leaves + 4 reductions, explicit offer available**. Jobs/budgets remain identical after the audit, with no active jobs or new attempts. Audit never opens a store, prints a consent token/private prose or calls a provider.

## Remaining user action

**The code is published; the actual user's summary is NOT recovered.** No production summary POST or paid acceptance was performed, and previous consumed consent was not reused. Only a new explicit confirmation in the normal UI can authorize the next bounded attempt: refresh once → **Краткое Содержание → Повторить создание → confirm displayed additional usage**. Unknown outcomes stay fenced. Evidence IDs ensure exact selected source membership, not semantic correctness; legacy saved checkpoints keep their old contract. Inner/full-body caps remain 300000 bytes.

No iOS upload was required or performed. No design changes were introduced.

## Evidence handles

Private persistent receipts: `/Users/tinyserve/Projects/KeineMagie-summary-evidence-release-receipts/`.

- `ci/image-receipt.json`, `ci-run.json`, `artifact-evidence.json`
- `deploy-live/20261202T224913-7416eb4c1315/verified.json`, `drain-ack.json`, six archive/inventory receipts
- `publication-verified.json`, `preservation-summary.json`, `terminal-image-result.json`
- `readonly-offer-before.log`, `readonly-offer-after.log`, `live-browser/browser-receipts.json`, `live-assets-local-error.log`, `public-guest.json`

Independent approval and indexed receipts remain in scratch: `summary-evidence-postpush-independent-review.md` and `summary-evidence-postpush-independent-receipts.json`. Owned fixture containers/volumes were archived and removed; current release worktree is retained for parent readback. Original checkout and other worktrees were not modified.
