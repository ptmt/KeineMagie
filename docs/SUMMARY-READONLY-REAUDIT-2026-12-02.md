# Fresh production summary re-audit — 2026-12-02

Read-only observation at 12:23:23 UTC, using network-disabled/read-only data volume access as service UID with capabilities dropped. No application POST, provider call, auth extraction or production write.

- Target job remains completed; summary attention / `summary_invalid_output`, attempted=true, zero saved steps, no result.
- Replacement accepted 2026-12-01 15:34:06.283842003 UTC; one completed leaf response at 15:34:23.296941203 UTC, step 0, 3719 bytes, typed reason `citation`. Bounded plan max_steps=12 was consumed by its terminal rejection; it does not authorize another replacement.
- Entire target job equals the prior recurrence snapshot, including all 1848 source/translation segments, archived original receipt and current response metadata. No newer attempt or running work is present for this job.
- This is server source-grounding rejection, not user verification, failed authentication or missing admission. Retained metadata cannot distinguish an invalid source ID from a non-verbatim quotation. The rejected prose was discarded; no exact subtype can be reconstructed.
- Running container still uses image prefix `7d42a46ad635`. Fresh remote refs: main `56621e10382b8abf5bc94bc7eb0b67396da8c168`; UI candidate `e75b1c212d2d319b555c1f2fc9c8997326d432c3`; backend candidate `f82983aa77d736f7c97f2af7905974787f72aba5`. Existing candidates must not be duplicated or described as deployed.

The proven UI defect already has a pushed correction: show recovery only when authenticated GET provides an offer, otherwise explain automatic rejection and offer GET-only status refresh. Separate backend candidate tightens source IDs and adds non-content reason branches without weakening validation. Neither candidate proves live model success. Integrate and independently review existing candidates before publication; no further paid recovery without new explicit consent. Keep KM-SUMMARY-LIVE open.

Private snapshot and allowlisted aggregate: `/Users/tinyserve/.hermes/cache/scratch/summary-recurrence-reaudit/`. No source code change or new test claim in this documentation-only audit. Accounting/holds were not re-audited or modified.
