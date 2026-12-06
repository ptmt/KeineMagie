# Canonical transcript acceptance — 6 December 2026

Server/web candidate only. [Requirements, design, storage/release constraints and native contract](../../CANONICAL-TRANSCRIPT.md). No main merge, deployment, native edit, live user data or paid provider call. The parent must arrange a distinct independent review of the exact pushed candidate.

## Final executed checks

| Check | Result | Evidence |
| --- | --- | --- |
| All Go tests, ordinary | PASS, 164.021 s | [Go](go-all-final.log) |
| All Go tests, race, count=1 | PASS, 391.749 s | [Race](go-race-final.log) |
| Go vet | Exit 0, no diagnostics | [Vet](go-vet-final.log) |
| All Node tests | 315 pass / 1 existing opt-in profile-sync wire skip / 0 failures | [Node](node-all-final.log) |
| Production Go + Chromium | PASS | [Go fixture](browser-go-chromium.log), [results](browser-results.json) |
| Production Go + WebKit | PASS | [Go fixture](browser-go-webkit.log), [results](browser-results.json) |
| Runtime source/test hashes | Final backend bytes unchanged during final full suites | [23 changed code/test files](tested-source-sha256.json) |

Original backend commands ran from `server` (the historical cache location is unchanged in the original logs):

```sh
go test -count=1 ./...
go test -race -count=1 -timeout 20m ./...
go vet ./...
```

From the repository root:

```sh
node --test web/tests/*.test.mjs
EVIDENCE_DIR=/Users/tinyserve/.hermes/cache/scratch/canonical-transcript-evidence python web/tests/run_canonical_transcript_browser.py
```

The browser command requires Python Playwright and installed Chromium/WebKit. Local execution used `/Users/tinyserve/.cache/uv/archive-v0/8OW5a5GVfnnsYs9x/bin/python`. The sandbox could not bind loopback listeners, so network-fixture checks ran with authorized local-test permissions. Each engine has a separate disposable HTTPS Go fixture and owner, preserving the production 60-read allowance. Real `newHandler`, public static allowlist, secure cookie/CSRF, learning transactions and podcast persistence are used. Synthetic transport checks two full canonical sentences and string IDs **before** its one translated response; it returns those IDs in reverse order. Two browser fixture lifetimes mean two synthetic translation calls total; the Go unit suite also uses its own fake transports. No real provider is contacted.

## Coverage and actual captures

- **New source:** tiny clauses become two immutable sentences before fake provider dispatch and summary evidence planning. Canonical blocks never regroup. [Desktop Chromium](canonical-chromium.png), [320px WebKit](canonical-webkit-320.png).
- **Completed legacy:** exact old constituents, a single full group start–end time range/star/ellipsis, initial mixed individual marks, one atomic desired-state PUT, persisted star/unstar + reload, original numeric anchors. [Initial mixed star](legacy-initial-chromium.png).
- **Readback failure:** acknowledged all-member mark stays visible; on-screen warning remains inside the viewport at the distant 99/100 group; its retry is GET-only. [Actual failure state](readback-failure-chromium.png).
- **Selection/search:** second constituent, second `Echo` occurrence saves `[5,9)` on segment 1; translation/cross-constituent saves blocked; NFC/NFD search and a cross-page phrase retain exact 99/100 anchors. Version-bound canonical manual quote saves remain supported without pretending to identify an occurrence.
- **Late responses:** real Go mark responses are held by the component probe; a newer real server revision is delivered first, with no transient rollback. Source-version changes reset pending controls and discard old results; owner-generation change purges the probe's private DOM. This is a view-generation probe with actual handler responses, not a claim of changing the server's immutable source or logging out the entire browser account.
- **Unpublished recognition:** raw progress is explicitly labeled, both stars and quote disclosures are disabled; the real old-index route returns 409. Unversioned canonical old-index writes also return 409. [Raw read-only WebKit](raw-readonly-webkit.png).
- **Layout/hits:** both engines at 1280, 375 and 320px; original left / translation right, no page overflow, actual star clicks. Desktop star geometry is exactly 44×44 with a positive center hit test. Both engines have zero page errors. Captures use the app's supported reduced-motion preference so entrance animations cannot fade a screenshot.

Backend regressions additionally cover abbreviation/decimal/closing punctuation, Cyrillic initials, gaps/speakers/duration/size, exact UTF-16 raw spans, no surrogate split, detached timing rejection, character caps including inserted spaces, malformed/missing/duplicate/mistyped IDs and reordered exact mappings, mixed old/new store reopen/cancel and checkpoint-byte stability, legacy evidence identities, atomic write failure/replay, old quote anchors, raw annotation/publication fences, version-bound old routes, unknown nested fields, large JSON numbers, equivalent numeric timestamp encodings and identical-text canonical occurrence metadata. Existing full-suite admission, daily-cap, definite rejection, uncertainty, retry-budget, holds and cancellation tests remain green.

## Executed RED → GREEN records

Untouched intermediate logs remain outside Git at `/Users/tinyserve/.hermes/cache/scratch/canonical-transcript-evidence`. They include explicit observed RED before each corresponding implementation, followed by GREEN:

| Behavior | RED | GREEN |
| --- | --- | --- |
| Pre-provider canonical source / IDs / evidence | `01-red.log` | `01-green.log` |
| Atomic group route | `02-red.log` | `02-green.log` |
| Unknown fields retained | `03-red.log` | `03-green.log` |
| Canonical singleton web units | `05-web-red.log` | `05-web-green.log` |
| Durable exact occurrence | `06-quote-red.log` | `06-quote-green.log` |
| Raw duration admission | `07-duration-red.log` | `07-duration-green.log` |
| Immutable source update | `08-immutable-red.log` | `08-immutable-green.log` |
| Canonical API path allowlist | `09-route-red.log` | `09-route-green.log` |
| GET-only readback recovery | `10-readback-red.log` | `browser-final.log` |
| Exact raw recognition string | `11-raw-red.log` | `11-raw-green.log` |
| Language/source identity | `12-language-red.log` | `12-language-green.log` |
| Narrow paired columns | `13-mobile-red.log` | `browser-final.log` |
| Raw extension preservation | `14-extension-red.log` | `14-extension-green.log` |
| Timing/surrogate provenance validation | `15-validation-red.log` | `15-validation-green.log` |
| Cyrillic abbreviations | `16-abbreviation-red.log` | `16-abbreviation-green.log` |
| Source-version late response | `17-version-red.log` | `browser-final.log` |
| Coverage revision order | `18-revision-red.log` | `18-revision-green.log` |
| Character cap / repeated units | `19-cap-red.log`, `20-repeat-red.log` | `19-20-green.log` |
| Lossless large numbers / equivalent times | `21-numeric-red.log`, `22-timestamp-red.log` | `21-numeric-green.log`, `go-canonical-final.log` |
| On-screen warning | `23-warning-red.log` | `browser-final.log` |
| No raw anchors / stale canonical index writes | `24-raw-annotation-red.log`, `25-write-version-red.log` | `24-25-green.log` |
| Versioned manual web quotes | `26-raw-web-red.log` | `browser-final.log` |
| Mixed control remains a star | `27-mixed-star-red.log` | `browser-final.log` |

Some initial REDs are expected missing-definition/route failures, not assertions about historical production behavior. Earlier broad failures and harness corrections are retained, including sandbox listener denial, missing numeric-ID decoding, an overbroad opt-in guard, the shared fixture's read cap, and a probe that removed DOM owned by the app. No failed run is counted as a pass.

## Limits and handoff

The synthetic reversed result proves a structural positional-zip failure and correct exact-ID recovery. It does **not** establish a historical translation's cause. Legacy semantic translation errors are neither repaired nor retransmitted. Sentence boundaries remain deterministic heuristics. Overlong raw timing intervals and canonical caps fail before paid planning, retaining raw data.

This adds durable fields. All old API/worker/admin writers MUST be stopped/fenced before release; rolling mixed writers and rollback to an older binary against canonical data are unsupported. Atomic pre-rename failure keeps complete old bytes; an inherited post-rename sync/ACK failure can leave the entire desired transaction committed, never a partial member set. New canonical old-index/vocabulary writes require a source version; native clients need the published contract before annotating these new sources. Legacy source requests and anchors retain their meaning.

No Docker image, iOS build, native installation, physical device, real speech/translation quality, non-English browser matrix or independent release approval is claimed. One unrelated opt-in Node wire case stays skipped. The candidate's exact final SHA is supplied in the handoff; [acceptance metadata](acceptance.json) records base, observed main drift, coverage and scope. Main's final observed drift touches five native test/harness files and three separate native-publication documents, with no overlap; that work is preserved.

## Narrow range correction after `3de83f5`

The browser regression compares every rendered canonical and legacy block against the first and last members of its server-provided group, checks exactly one `time` element per block inside its header, and covers the legacy 99/100 pagination boundary. Canonical ranges are also checked at 375px and 320px. Observed RED: canonical `0:00` versus `0:00–0:03`, legacy `0:00` versus `0:00–0:02`. The production fix changes only the header label.

Correction logs: [observed RED](28-range-red.log), [complete browser GREEN](28-range-green.log), [complete Node](node-range-final.log), [backend hash verification and reused race evidence](range-verification.json). Updated screenshots and [runtime results](browser-results.json) come from the GREEN run. [Source hashes](tested-source-sha256.json) and [evidence hashes](range-artifact-sha256.json) identify the final artifacts.

All historical task-owned evidence was copied to `/Users/tinyserve/.hermes/cache/scratch/canonical-transcript-evidence`, preserving originals. Correction runs use `range-red` and `range-green` subdirectories there, with `TMPDIR` set to that evidence directory; the runner defaults its Go cache beneath its output directory. Original full Go, full race and vet logs are retained; they are reused because all 14 recorded backend hashes match and the entire server tree is unchanged from `3de83f5`. The complete Node and real Go Chromium/WebKit harnesses were rerun. No native edits, main integration, deployment or paid calls; the parent’s distinct independent review is pending.
