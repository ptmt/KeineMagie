# KM-WEB-SESSION-LATENCY — confirmed startup defect, published

**Published and live-verified December 3, 2026, 11:15:22 UTC.** Unchanged approved source `addc0d758b1fc9e1901ec71de1ced85534f8c43e`, server CI `47093223859`, immutable image `sha256:bd9bed76f1d7992eb0ab836f42d68186725dbff250683898d6d010ef360a2227`. Normal generation-matched ACK deployment, 37 exact assets, 86 durable files / six volumes preserved. Live-assets Chromium/WebKit synthetic acceptance passed; the user's actual signed-in trace remains unverified. See [verified publication](WEB-SESSION-LATENCY-PUBLICATION.md). The diagnostic chronology below describes prepublication work, not the current release status.

2026-12-03. Owner: Codex `/root`, active in isolated
`KeineMagie-web-session-latency`, branch `diagnostic/web-session-latency`.
Base `18fa7e3796819c4083f2ec6b5490666a8e50011a`; initially clean.

**Confirmed synthetic RED → GREEN:** static Coach/Dictation dependencies could
prevent `app.mjs` evaluation, so `restore()` and its eight-second timer never
started. Holding either `dictation-cache.mjs` or `coach-spoken.mjs` left the
static checking label visible beyond eight seconds, with zero API requests and
no JavaScript exception. This is separate from session HTTP headers/body latency.

Final candidate also repairs the independent precommit review's P2: initialization
failure must retry identity and route on the retained mounted instance. Fresh
Chromium **and matching cached WebKit** acceptance now pass on that fixed source;
the initial WebKit failure and its diagnosis are preserved below.

The user's live duration, exact transport phase and signed-in recovery remain
unknown. This reproduction does not prove which module or network condition
affected the user. Auth-lock characterization is **not the live cause**.

## Independent public evidence from the supervising agent

Read `/Users/tinyserve/.hermes/cache/scratch/km-session-public-evidence.md` and
its sibling `km-session-public-timing.json`. The independent public anonymous
observations report:

- Three certificate-validating guest session401 responses: **145–216 ms**.
- Public index/app/bootstrap/core bytes identical to this base.
- Actual Chromium public guest DCL **1049 ms**. Nested Coach/Dictation imports
  precede session bootstrap: last Dictation cache resource ends **959 ms**,
  config/session work begins around **1048 ms**.
- An absent completed Resource Timing entry for the401 session is not evidence
  of an absent network request; session handling throws at headers.

These are independent measurements supplied by the supervising agent, not new
live probes by this worker.
They do not measure signed-in auth locks, the user's device, or incident duration.

## Reproduction before product edits

New regression: `web/tests/session_static_module_browser.py`. It serves the
actual shipped files on loopback, holds one actual optional module request, and
observes from navigation **commit**, since baseline DOMContentLoaded also waits
for module evaluation. All API replies are synthetic; external traffic and
mutations are rejected. Each browser context is disposable.

| Chromium cold Podcasts, optional resource held | RED observation time | Session requests | UI |
| --- | ---: | ---: | --- |
| `dictation-cache.mjs` | 8517.9 ms | 0 | Checking session |
| `coach-spoken.mjs` | 8509.6 ms | 0 | Checking session |

Both cases had zero API calls and zero page errors. The test exited1 on the
explicit regression assertions before product changes. Exact receipt:
`evidence/session-latency/static-red.json`.

An earlier combined-browser run also observed the same Chromium RED at
8530.9/8511.9 ms, then failed to launch WebKit because the installed Playwright
expects missing `webkit-2388/pw_run.sh`. That runner failure is not counted as a
regression assertion. The Chromium-only rerun above establishes the clean RED.

## Minimal correction and fences

Product changes are confined to `web/app.mjs` and `web/core.mjs`:

- Replace static Coach/Dictation imports with route-triggered dynamic imports.
  Cold Podcasts does not fetch these optional graphs. Direct Coach/Dictation
  navigation starts their imports asynchronously and never awaits them in the
  session bootstrap chain.
- A coalesced lazy controller retains the **latest** identity arguments. A late
  import mounts once, receives that current identity, and evaluates the current
  route visibility. It does not replay the identity from import admission.
- Once mounted, identity updates forward synchronously into the existing
  components, preserving their epoch/401/private-state clearing and request
  fences. Existing route and localization callbacks still reach mounted views.
- Optional module failure settles locally with an explicit retry using the
  existing translated `Erneut versuchen` key; no locale/catalog edits.

No auth bypass, persistent identity, earlier private reads, deadline shortening,
session transport change, logout behavior change, server product change, new
asset, CSS change or deployment change. The existing session timer remains
**8000 ms** and covers full session headers/body once started.

## Initial candidate GREEN and separately measured transport phases

Static regression passes in Chromium for both modules. After the same 8.5-second
observation window, session has started once at **39.2 ms / 33.7 ms**, the private
synthetic podcast is available after identity, and neither optional graph was
requested by cold Podcasts. Each case then visits its optional section, holds
the actual nested module, replaces owner A→B, receives a real synthetic401,
leaves the route and releases the import. The late mount receives guest identity:
no old-owner Coach/Dictation private read or page error. Receipt:
`evidence/session-latency/static-green.json`.

`session_latency_browser.py` separately uses **native browser HTTP**, not a fetch
mock, to hold either response headers or a flushed partial JSON body. Browser
Resource Timing records responseStart/responseEnd; a MutationObserver records
checking release. Profile is opened through its actual visible control **after**
identity for provider cases. All **12 Chromium cases passed**:

| Held phase | Deliberate measured hold | Session body end | Checking released | Delta after identity body |
| --- | ---: | ---: | ---: | ---: |
| Session headers | 1208.6 ms | 1269.5 ms | 1274.3 ms | 4.8 ms |
| Session body | 1211.0 ms | 1268.6 ms | 1273.4 ms | 4.8 ms |
| Config headers | 1211.4 ms | 51.9 ms | 53.5 ms | 1.6 ms |
| Config body | 1211.1 ms | 50.5 ms | 51.9 ms | 1.4 ms |
| Provider headers | 1211.3 ms | 50.0 ms | 51.4 ms | 1.4 ms |
| Provider body | 1208.9 ms | 51.4 ms | 53.1 ms | 1.7 ms |
| History headers | 1211.2 ms | 51.0 ms | 52.4 ms | 1.4 ms |
| History body | 1211.0 ms | 49.5 ms | 50.8 ms | 1.3 ms |
| Jobs headers | 1207.7 ms | 47.7 ms | 49.1 ms | 1.4 ms |
| Jobs body | 1209.2 ms | 49.3 ms | 50.8 ms | 1.5 ms |
| Subscriptions headers | 1208.8 ms | 52.2 ms | 53.7 ms | 1.5 ms |
| Subscriptions body | 1206.0 ms | 48.0 ms | 49.5 ms | 1.5 ms |

Times are relative to each separate navigation. Session headers and successful
body must complete to establish identity + CSRF. Config/provider/history holds
do not retain checking or library rows. Jobs/subscriptions holds retain the
**library loading** skeleton, with different text, after checking releases.
The synthetic hold is stimulus, not a proposed deadline or live latency.
Receipt: `evidence/session-latency/transport-green.json`.

Fresh existing Chromium `session_hang_browser.py` passed: actual eight-second
timeouts, unavailable optional timeout API, header-level401 despite stalled
body, cold retry, same-owner retention, replacement readers, stale finalizers and
late identity fencing. Fresh `podcast_checking_browser.py` passed at390px,
config-first: one initial session read, retained skeleton/list nodes, owner/401
clearing, focus and `scrollY=320` retention, zero page errors. Receipt:
`evidence/session-latency/checking-green.json`.

Initial candidate full Node suite: **281 tests, 280 pass, 1 existing skip, 0 failures**.
`lazy-section.test.mjs` exercises import coalescing, unvisited sections, late
current guest identity, hidden route, synchronous mounted401 clearing, retained
mount and explicit failure/retry. Existing account and component tests cover
owner/CSRF/private-state behavior. `node-final.log` is retained with the receipts.

Harness-only corrections were needed before the final passes: Playwright
wait predicates now use function syntax compatible with unchanged CSP; the
provider-phase test originally tried clicking the account control before
identity made it visible and therefore timed out. Neither required a product
auth/CSP change. The partial failed phase run is not counted as a12-case pass.

## Current await/readiness/server trace

| Path | Gates and limits |
| --- | --- |
| App startup | Small essential static graph still required; optional Coach/Dictation graphs removed from this gate. Failure of an essential module can still prevent application evaluation. This fix is specifically for the confirmed optional graph defect. |
| `restore` / `boundedRead` | Config starts without awaiting. Only complete valid session identity + CSRF releases cold checking. Timer bounds headers and body. Current401 clears at headers, before JSON. Generation and owning flight fence successor state/finalizers. |
| `readiness(session)` | Provider/catalog readiness is advisory to the connection UI, not the Podcasts identity gate. |
| History/provider | History launches without awaiting; provider loads for Translator/Profile/explicit recheck, independently. Same-owner refresh retains verified content. Current401 remains authoritative; stale generations cannot repopulate it. |
| Library | Subscriptions and jobs are awaited together. A slow initial library response can retain the same non-private skeleton after checking ends. No new library deadline was added. |
| Episode vocabulary/profile/analysis | Independent keyed reads render each result when available. Outer call is not awaited by shell bootstrap; vocabulary cannot gate session. |
| Server session | `browserAuth.handle` → `authStore.lookup` → auth `historyStore.lockedMode`: process mutex, exclusive blocking sidecar flock, local JSON read/chmod/decode/expiry-kind validation, local CSRF hash and response. No provider/history/vocabulary discovery. |
| Auth locks | Mutex/flock waits are not context-cancellable. Local disk I/O or auth writes/fsync under this auth lock can delay identity; browser timeout does not cancel a blocked server lock waiter. Other private requests also briefly authenticate through this auth store, while their owner stores use separate locks. No live contention was inspected. |
| Config server | Local availability/bootstrap setup and short rate-map mutex; no provider discovery or session-store flock on this path. |

Earlier disposable real-handler lock characterization remains valid but is not
incident attribution: auth mutex held **252.084 ms**, total **253.264 ms**;
sidecar flock held **252.096 ms**, total **253.257 ms**, status200 after release.
The deliberate250ms hold is only a stimulus. Five focused Go race tests passed
(2.357s), including blocked/unavailable provider with zero provider calls, browser
lifetime preservation, cookie/CSRF contract and auth-store corruption.

## Prior fixes, TODO and operational boundaries

Read `git show --stat 1eb2ca`, `git show --stat 5f425`,
`docs/WEB-SESSION-HANG-HOTFIX.md` and `docs/WEB-PODCAST-CHECKING-FLASH.md`.
`1eb2ca` fixed the missing optional timeout API, initialization/finalizer bug,
full-read bound, replacement readers, explicit retry and header401 handling.
`5f425` is documentation closeout; product ancestor `cf8b5d9` unified skeleton
nodes, notice geometry, immediate checking copy and busy reconciliation.
Neither removed these static Coach/Dictation imports.

Read canonical `/Users/tinyserve/Projects/TODO.md`, `docs/DEPLOYMENT.md`,
`docs/DEPLOYMENT-LOCAL.md`, `docs/DEPLOYMENT-BOOTSTRAP.md` and `ops/README.md`.
The user updated **the actual shared TODO** with active KM-WEB-SESSION-LATENCY
ownership. This worker's mistaken, own untracked local `TODO.md` was removed;
there is no substitute local queue. KM-TRANSCRIPT-COMPACT remains independently
pending and untouched. No other worktree or shared TODO was edited by this worker.

Initial browser launch failed macOS Mach-port permissions under default sandbox,
not approval review. On the user's subsequent explicit instruction, exact
synthetic browser-test commands were submitted through supported automatic
review and **approved**. Workspace-write remained selected; no fullaccess mode,
alternate executor or sandbox-disabling workaround was used. No review rejection
occurred. The initial Python3.14 environment expected missing WebKit2388. The
supervising agent subsequently identified an existing Python3.9 Playwright environment whose
manifest matches installed WebKit2287; its validation attempt is recorded below.
No browser install/download or executable/version override was used.

No credentials, live cookies, private user data, paid APIs, logout, deployment,
commit or push. Supplied public evidence was read as files; this worker made no
new production network probes. Scratch from this continuation is under TMPDIR;
sanitized reproducible receipts were copied into this repository.

## Tight reproduction commands

Run from this worktree. Browser commands below require the same narrow reviewer
approval in this host environment. RED was run before product edits, with
`km-session-static-red-chromium`; GREEN used `km-session-static-green`.

```sh
BROWSERS=chromium EVIDENCE_DIR="$TMPDIR/km-session-static-green" PYTHONDONTWRITEBYTECODE=1 /Users/tinyserve/.cache/uv/archive-v0/bQYdahcVcNeNkR0v/bin/python web/tests/session_static_module_browser.py
BROWSERS=chromium EVIDENCE_DIR="$TMPDIR/km-session-transport-green" PYTHONDONTWRITEBYTECODE=1 /Users/tinyserve/.cache/uv/archive-v0/bQYdahcVcNeNkR0v/bin/python web/tests/session_latency_browser.py
BROWSERS=chromium PYTHONDONTWRITEBYTECODE=1 /Users/tinyserve/.cache/uv/archive-v0/bQYdahcVcNeNkR0v/bin/python web/tests/session_hang_browser.py
BROWSERS=chromium EVIDENCE_DIR="$TMPDIR/km-session-checking-green" PYTHONDONTWRITEBYTECODE=1 /Users/tinyserve/.cache/uv/archive-v0/bQYdahcVcNeNkR0v/bin/python web/tests/podcast_checking_browser.py
node --test web/tests/lazy-section.test.mjs web/tests/account.test.mjs web/tests/shell.test.mjs
node --test web/tests/*.test.mjs
node --check web/app.mjs
git diff --check
```

Earlier focused Go command was run in `server/`, before the product fix:

```sh
GOCACHE=/private/tmp/km-web-session-go-cache GOPROXY=off GOSUMDB=off go test -race -v -run 'TestWebSessionLocalLockLatency|TestWebSessionDoesNotWaitForProvider|TestBrowserLifetimePreservesExistingSessions|TestBrowserProviderBootstrapUsesCookieOwnerAndCSRF|TestAppleAuthStoreConcurrentProcessesAndCorruption' -count=1 .
```

That historical cache path predates the user's TMPDIR-only correction. No new
Go run/cache write there followed the correction. Server product code is unchanged.
Python AST syntax, JavaScript syntax and diff whitespace checks passed.

## Initial matching cached WebKit validation — stopped on failure

The cached environment's `bin/python` resolves to Xcode Python3.9.6. Importing
its existing Playwright succeeded; its `browsers.json` specifies WebKit revision
**2287**, browser version **26.4**, matching the installed `pw_run.sh`. This
corrects the earlier general availability claim: matching WebKit is available.

The following exact command was approved by automatic review and executed with
the user-requested explicit scratch root. It used the cached environment's
normal browser selection, with no executable override:

```sh
TMPDIR=/Users/tinyserve/.hermes/cache/scratch BROWSERS=webkit EVIDENCE_DIR=/Users/tinyserve/.hermes/cache/scratch/km-session-webkit-static PYTHONDONTWRITEBYTECODE=1 /Users/tinyserve/.cache/uv/archive-v0/QY_ucUdmk76F1Y6h/bin/python web/tests/session_static_module_browser.py
```

**Full static regression: FAIL, exit1.** Both cold Podcasts observations showed
one session request, no optional graph request, cleared checking and no page
error at the observation point. Session began at **102 ms** for the Dictation
case and **35 ms** for Coach; observations were at **8531/8513 ms** respectively.
Dictation's late mount after owner change and401 also passed.

During Coach's subsequent late-mount sequence, the route guard raised
`AssertionError: No external fixture traffic` at
`session_static_module_browser.py:49`; it propagated through `Page.evaluate`
at line116. The rejected request URL was not captured by the fixture. The
observations' empty `errors` arrays predate this failure and do **not** make the
run green. The assertion alone does not identify a destination, establish a
product defect, or justify relaxing the request guard.

Per the user's **stop on failure** instruction, no further probes or retries
followed. WebKit transport, hang and checking tests were **not run**. No fixture
or product code was changed after this failure. This was an executed test
failure, not a sandbox launch denial or automatic-review rejection.

Sanitized receipts: `evidence/session-latency/webkit-static-partial.json` and
`webkit-validation.json`; both are covered by the updated `sha256.json` manifest.
Product hashes before and after the attempt remained:

```text
app.mjs  c530d51586add8e29a844c3bbd511bd5e673e1595ddcbbbecae2dd9e12c712ce
core.mjs 6c4666c0f9328871a293ebb2ad2e4cb48504e29c0360445f1949ca16008a6a3f
```

The independent precommit reviewer was initially reported still running. Its
completed read-only report was subsequently read at
`/Users/tinyserve/.hermes/cache/scratch/km-session-precommit-review.txt`; it found
one P2, addressed below. This is not postpush or final-candidate approval.

## Independent P2 regression and minimal initialization repair

The review reproduced partial initialization: `createLazySection` assigned its
mounted view before `identity()` and `route()` succeeded. If first identity
threw, the retry button took the route-only fast path, skipping identity
initialization. A route-initialization failure had the same retry defect.

Added two RED tests before changing product code: first identity throws / first
route throws, then identity changes to another owner and current401 before
explicit retry. Both failed with **3 identity calls instead of expected4**.
`lazy-init-red.log` retains the exact failure. Minimal correction: retain the
mounted instance, but mark it initialized only after both identity and route
succeed. Explicit retry reuses that instance, reapplies the latest identity and
reruns route. It does not import/mount again or duplicate global listeners.
Pending instances still receive synchronous identity/401 clearing.

All four lazy-section tests now pass (`lazy-init-green.log`): one load/mount,
latest guest identity reapplied on retry, and the route-only fast path enabled
only after successful initialization. Only `web/core.mjs` product code changed
in this follow-up; no locale, transport, auth, deadline or server product edits.

## WebKit guard diagnosis and evidenced fixture correction

On the fixed product source, first improved only the test guard's diagnostics.
It aborted the rejected request **before** reporting only scheme, hostname and
path, with queries/auth absent and data/blob payload paths omitted. The same
WebKit failure reproduced, exit1. All **14** rejected entries were:

```json
{"scheme":"blob","hostname":null,"path":"[browser-local payload omitted]"}
```

No external HTTP destination was implicated by these diagnostics. Receipts:
`webkit-guard-blocks.json`, `webkit-guard-diagnostic-partial.json`, and
`webkit-guard-diagnostic.log`. The earlier unspecific failed run is also retained
in `webkit-validation.json` / `webkit-static-partial.json`; neither is relabeled
as passing.

Fixture-only correction distinguishes browser-local `data:` / `blob:` reads
from network requests. GET-only browser-local reads may continue. Every other
request must match the exact loopback origin; non-loopback HTTP or other schemes
are still aborted, recorded with sanitized diagnostics, and fail the test. This
does not grant internet access or ignore actual external network requests. The
successful WebKit receipt records **14 local blob reads** for Coach and **0** for
Dictation. No product change was made to accommodate this fixture behavior.

## Final acceptance on exact fixed product source

All commands below exited0 through supported narrow automatic-review approvals,
with explicit `TMPDIR=/Users/tinyserve/.hermes/cache/scratch`. No installs,
executable/version overrides, alternate executor or sandbox-disabling workaround.

| Check | Chromium | Matching cached WebKit2287 |
| --- | --- | --- |
| Static module startup + late owner/401 mount | 2 cases pass | 2 cases pass |
| Native HTTP header/body transport phases | 12 cases pass | 12 cases pass |
| Existing session hang/lifecycle acceptance | pass | pass |
| Existing podcast checking/skeleton acceptance,390px config-first | pass | pass |

Cold static-case session-start times with the final guard: Chromium **39.2/34 ms**, WebKit
**50/37 ms**. At the8.5s sample, no optional graph request on cold Podcasts;
both engines later mounted each visited section with the latest identity after
owner replacement and401, with zero page errors. Native HTTP identity-body →
checking-release deltas across all12 phases: Chromium **1.3–6.1 ms**, WebKit
**1–8 ms**. These synthetic timings do not establish the user's live latency.

Full Node rerun on this product source: **283 tests, 282 pass, 1 existing skip,
0 failures** (`node-fixed.log`). Final Python AST/JavaScript syntax and diff
whitespace checks passed. Server product code remains unchanged; prior focused
Go lock characterization is not live incident attribution.

Final source SHA-256:

```text
web/app.mjs  c530d51586add8e29a844c3bbd511bd5e673e1595ddcbbbecae2dd9e12c712ce
web/core.mjs d66a3e30bc005a4839461194c159c66f563886e0a3537003a10660673485895f
```

Fresh sanitized JSON and logs use `chromium-*-fixed` / `webkit-*-fixed` names
under `evidence/session-latency`; `validation-fixed.json` records exact commands,
exit codes and product/test hashes. `sha256.json` covers old failures and fresh
receipts. Chromium static acceptance was repeated after the blob distinction
change: `chromium-static-final-guard.json` passed both cases, with no blob
requests. Both engines therefore have final-guard static acceptance on the
**same fixed product bytes**. No further product edit followed any final run.

To repeat the fresh browser matrix, use the appropriate cached Python, engine
and script with the same explicit scratch root. Example exact WebKit static
command; all eight fixed-source invocations plus the final-guard Chromium rerun
are retained in `validation-fixed.json`:

```sh
TMPDIR=/Users/tinyserve/.hermes/cache/scratch BROWSERS=webkit EVIDENCE_DIR=/Users/tinyserve/.hermes/cache/scratch/km-session-webkit-static-fixed PYTHONDONTWRITEBYTECODE=1 /Users/tinyserve/.cache/uv/archive-v0/QY_ucUdmk76F1Y6h/bin/python web/tests/session_static_module_browser.py
```

## Final precommit review and branch publication scope

Both requested issues are addressed. The supervising agent reported final
independent narrow read-only Codex re-review **NO BLOCKERS**: four lazy tests,
41 core/Coach/Dictation tests, and a no-file latest-owner401 repeated-retry
single-mount/listener probe passed. This is **precommit review only**; parent
**exact-SHA postpush review remains mandatory**. Receipt:
`evidence/session-latency/precommit-review.json`.

Authorized publication is confined to `origin/diagnostic/web-session-latency`
using ordinary non-force `git push origin HEAD:refs/heads/diagnostic/web-session-latency`.
It is **not a main merge and is not deployed**. The publishing handoff records
the full commit SHA, successful remote branch readback and clean status outside
this commit; embedding its own commit SHA here would be self-referential.
The evidence manifest hashes only evidence files and explicitly excludes itself.
Whitespace-only lines in the retained RED log were normalized for Git whitespace
checks; failure assertions and diagnostic content are unchanged.

No deployment, shared TODO edit, other-worktree mutation, live user
data/credentials, logout, or paid call. Essential dependencies can still gate
startup; actual signed-in incident cause/duration remains unknown. Parent
postpush review and separate release authorization/protocol gates remain open.
