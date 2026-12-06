# Native Coach — Apple upload 6 December 2026

## Publication receipt

- **1.0 (2932.86.23)**, exact approved source **`0363e5f6d9b38f3ebe6b2b71f2a11bac60412834`**. Marketing version is the exact source's `native/project.yml` value; the archive log explicitly confirms build 2932.86.23.
- Fresh remote main was approved base `88452deb813f5cb75f72f4af27ea6023c2738c22`; ordinary non-force fast-forward and remote readback preserved the exact candidate. Distinct post-push independent Codex review **APPROVED**, no blocking findings.
- Exactly one explicit `workflow_dispatch`, **47624904001**, `publish=UPLOAD`, attempt **1**, **success**. Validate job **146005789495**, upload job **146007058871**, both success; `gh run watch --exit-status` exited **0** and final run/step metadata was reread.
- Archive **08:06:20 UTC**, export **08:06:24 UTC**; actual Apple marker **2026-12-06T08:08:40.9757280Z `UPLOAD SUCCEEDED with no errors, 1 warning`**. Signing cleanup/keychain restoration step **success**.
- Warning **90725** reports an SDK upgrade requirement beginning April 2027, not rejection. Existing pinned Xcode 26.6/manual target-scoped signing workflow was unchanged.
- Push-only run **47624892195** passed validate; its TestFlight job was **skipped**. This was not an upload. Earlier cancelled **47619164500** also did not upload. No second publication dispatch is needed.
- **Apple processing, tester availability and physical installation remain unverified.** No authorized ASC status read was available in this release; upload success does not establish those states.

## Scope and evidence

The production photo correction `bce1bb2b614a533971286ac186dcb9926a1be83a` was already on main. This candidate updates only five approved fixture/test files; the other **263 native files** are byte-identical to base. Photo selection at an unanswered exercise sends a message with image; answer/discussion drafts, reload/removal, text-answer behavior and late-owner fencing remain covered. No superseded posthoc transcript grouping was included. Existing native one-old-segment rendering remains intentional pending true backend canonical chunks.

- Independent exact-source native discovery: **90 Python tests**, **145 AppModel tests**; actual wire decoder **12 JSON fixtures**.
- Retained, independently inspected full local core receipts: **146 XCTest + 95 Swift Testing**, no failures/skips with actual generated fixtures. Actual two-client Go Coach HTTP integration and **six Vision/camera checks** pass.
- Actual production-scheme **Release** UI: **3 passed / 0 failed / 0 skipped each** on existing iPhone 17 and iPhone SE (3rd generation). Independent reviewer read the xcresults, Release metadata and screenshots; no new local devices or test reruns in publication.
- Fresh hosted publication validate: **90 Python / 145 AppModel**, Swift **146 executed with 6 optional skips / 0 failures**, **95 Swift Testing** passed, unsigned Release simulator build and effective plist checks passed. Hosted optional HTTP skips are not counted as real HTTP acceptance.

### Known unrelated test drift — pending

The optional real Dictation HTTP harness still assumes two planned readings while production intentionally defaults new policy-2 records to three. Independent execution reproduced the same **seven assertion issues** twice on base and twice on candidate. A scratch-only three-repeat diagnostic passed both sources without modifying product or committed test code. Original failures remain failures; full opt-in integration acceptance is **not** claimed. Repair the stale harness separately, retaining the current production contract and replay/recovery/draft assertions.

## Preservation and follow-up

Server/web trees match already-live `7e51acf43518faa77fa7ba2a22bceafdab098ea3`; no server deployment, container restart, autodeploy hook installation, production data mutation, real photos or paid-provider calls were performed. Original dirty checkout and other workers' worktrees were not edited. Canonical chunk work, unrelated star recovery UX and physical/paid acceptance remain separate.

Sanitized receipt: `docs/evidence/native-coach-20261206/publication.json`; hosted test markers alongside it. Local parent readback: `/Users/tinyserve/.hermes/cache/scratch/native-coach-release-20261206/`. Independent approval: `native-coach-independent-review/REVIEW.md` and `native-coach-only-independent-codex.txt` under standard scratch; original UI evidence: `native-coach-only-evidence-20261206/`. Release worktree/evidence retained for parent readback, not disposable cleanup. Subsequent receipt commit is documentation-only `[skip ci]`, not another app source/upload.
