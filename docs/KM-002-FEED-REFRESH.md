# KM-002 feed refresh — implementation and acceptance history

**Published 29 November 2026:** release source `3a115077b8fde7566343bed3b83af265db623b86`; backend/web verified, Apple upload succeeded for build `2874.64.96` in run `46271427105`. See [publication receipts and boundaries](KM-002-PUBLICATION.md). The missing November 24 episode is confirmed in the persisted feed after metadata-only scheduler execution. The local-only/pending-review statements below describe the earlier implementation stage, not current publication status.

2026-11-29. Worktree: `/Users/tinyserve/Projects/KeineMagie-km002-feed-refresh`.
Branch: `feature/km002-feed-refresh`, based on freshly verified remote main
`f5d0dc228d700c9fc4f04e23bc68d5e9be913b81`. The supervisor independently verified
that same revision in the live backend OCI image and rechecked remote main after implementation.
No push, deployment, live repair or publication is claimed.

**Locally verified candidate; pending user review, not released.** The initial coding
sandbox's runtime restrictions below are historical, not host-wide blockers. The supervisor
used the already-authorized host tools to run actual TCP, browser and simulator tests without
weakening production URL, authentication or budget guards.

## Independent supervisor evidence

All receipts: `/Users/tinyserve/Projects/KeineMagie-km002-receipts/`.

- `production-diagnosis.json` / `independent-diagnosis.md`: public upstream RSS 200, one
  November 24 episode absent from the persisted November 11 refresh; saved latest publication
  October 20. The other absent URLs include older history beyond the 50-episode window and
  are not misreported as new episodes. Private store/feed bytes stayed in process memory.
  Source GET reloads could not discover this genuinely missing upstream item.
- Live image `sha256:ef2ea7cc4cb6916758f12fd1e1b088dd7804248ea204a57d65dbad25b7274c18`
  has OCI revision equal to base; TLS health GET 200. No container was restarted here.
- `go-full.log`: full `go test -race ./...` passed (157.521 seconds); no excluded TCP tests.
  `go-focused-final.log`: 16 top-level refresh tests passed, one subprocess-helper skip,
  including **both real TCP manual and automatic subscribe → upstream-add → refresh**.
  `go-vet-final.log`: `go vet ./...` passed.
- `node-postreview.log`: 206 tests, 205 passed, one existing skip, zero failures.
  Exact-base source-archive baseline: `baseline-node.log` 200 passed / one existing skip;
  `baseline-go.log` full Go race passed. No dirty-checkout stash/reset was used.
- `swift-core-full.log`: full Core run, 116 XCTest tests with six opt-in skips and zero failures;
  89 Swift Testing tests passed, including previously sandbox-blocked socket tests.
  `native-model-final.log`: 13 real AppModel/PodcastStore tests passed; known last-success
  parsing includes actual Go-shaped nine-digit fractional timestamps. `native-source-final.log`:
  seven source/localization gates passed.
- `browser-postreview.log`, `browser/`: real Chromium and WebKit, desktop 1280 and narrow 375,
  light/dark, pending/success/failure and persistent detail failure: 36 screenshots, including
  mixed failure + pending-feed + active-job progression in both browsers.
  Actual app served with synthetic APIs, exact CSRF, POST-before-GET and no paid mutations.
  Independent inspection caught a missing persisted error on feed-detail navigation;
  `browser-detail-red.log` reproduced it, then the small detail-error rendering fix passed
  the whole matrix. One fixture socket reset on page closure was logged; browser assertions
  and page-error checks passed. This is Playwright WebKit, not physical-device Safari.
- Native Release: iPhone 17 dark preview **1/1**, iPhone 17 light **4/4**, SE dark **4/4**,
  SE light **1/1**: **10 executed passes, zero failures/skips across four sequential runs**.
  Preview was inspected before the broader suite. Actual rendered coalesced pending,
  newly added and old episodes, unchanged success time on failure were inspected.
  `native-final-counts.json` and the four `*-summary.json` files were parsed from xcresults.
  Existing UDIDs `93E1113F-6736-4CCB-827D-0E2F1C3876EA` and
  `56A70197-59DE-4410-9E76-25272244E9C8` only; parallel testing disabled, no clones.
  Original dark/light appearances restored; both borrowed simulators shut down.
- The first two native attempts correctly failed a transient pending assertion because XCTest's
  drag waits for the native refresh animation to finish. Increasing synthetic request latency
  from two to eight seconds did not solve that synchronization boundary. The final fixture
  preserves synchronous success/failure and separately models server-coalesced pending;
  the same production GET polling must discover completion and show the new episode while
  retaining the old one. Pending remains asserted and captured; no production guard, callback,
  response deadline or refresh behavior was weakened to pass a test. Failed xcresults retained.
- Original dirty checkout: all 655 tracked/nonignored-untracked SHA-256 entries match before,
  midpoint and final manifests (`a5b8d7b1b106f55150c71b27631136484bc99dc21e586dccdea8bf3b4094b7f6`).
  Fifty-two worker receipts, including the review regression RED/GREEN logs, were copied
  and SHA-256 verified into `worker-receipts/`.
- Independent staged review found one client defect: a partial upstream failure blocked GET
  polling for unrelated pending feeds and active jobs. `independent-review-initial.json` retains
  that failing verdict. A separate fix context reproduced RED, separated refresh feedback from
  read-blocking errors and proved 120 bounded GET-only polling rounds, owner reset and successful
  manual retry. The supervisor reran the full Node and real browser matrix (`*-postreview.log`),
  including actual pending → completed mixed-feed/job UI progression without another POST.
  `independent-review-final.json`: **passed=true**, no security concerns, logic errors or suggestions.
  Added-line static checks found no flagged patterns; all 523 existing localization entries
  remain byte-equivalent as parsed values, with only three new refresh keys.
- `closeout-verification.json` (2026-11-29 14:29 CET): remote/live base still identical,
  health 200, original 655-file manifest identical, production podcast-store SHA-256 unchanged
  (`fc66c0ae5516c49643093c4821fa0d4f1be35738335d65b7a870a10ee71e5b7d`), and no owned workers remain.
  Container start time stayed `2026-11-29T12:19:45.041843434Z` (the user's recovery).
- `cleanup-receipt.json`: removed 3,092,096,631 bytes of this task's regenerable build,
  browser and exact-base source-archive caches after evidence preservation and worker exit.
  The candidate worktree, all source, archived logs, xcresults and actual screenshots remain.
  Shared caches, other worktrees, foreign processes and the current release were not removed.

## Supervisor reproduction commands

From the candidate root (the receipt directory is external to Git):

```sh
R=/Users/tinyserve/Projects/KeineMagie-km002-receipts
TMPDIR=/Users/tinyserve/.hermes/cache/scratch go -C server test -race ./...
go -C server test -race -run '^TestPodcast(LibraryRefreshChanged.*Feed|Refresh.*|Hourly.*)$' -count=1 -v
go -C server vet ./...
node --test web/tests/*.test.mjs
python3 -m unittest discover -s native/ci -p 'test_podcast*.py' -v
python3 native/ci/run_podcast_refresh_model.py
PLAYWRIGHT_BROWSERS_PATH="$R/browser-cache" EVIDENCE_DIR="$R/browser" \
  "$R/browser-venv/bin/python" web/tests/podcast_refresh_browser.py
```

The isolated browser venv used Python 3.14 and Playwright 1.65.2 with its Chromium 1255 and
WebKit 2388 builds. Setup, when regenerable caches have been cleaned:

```sh
/opt/homebrew/bin/python3 -m venv "$R/browser-venv"
"$R/browser-venv/bin/python" -m pip install 'playwright==1.65.2'
PLAYWRIGHT_BROWSERS_PATH="$R/browser-cache" "$R/browser-venv/bin/python" -m playwright install chromium webkit
```

Native runs used `xcodebuild -project KeineMagie.xcodeproj -scheme KeineMagie
-configuration Release -destination 'platform=iOS Simulator,id=<exact existing UDID>'
-derivedDataPath ../.build/km002/ios-supervisor -resultBundlePath <unique receipt .xcresult>
-parallel-testing-enabled NO -maximum-concurrent-test-simulator-destinations 1
CODE_SIGN_IDENTITY=- CODE_SIGNING_ALLOWED=YES test` from `native/`, with these explicit selectors:

- Every run: `-only-testing:KeineMagieUITests/PodcastUITests/testKM002PullRefreshPendingSuccessAndFailure`.
- iPhone17 light and SE dark additionally: `PodcastOverviewUITests/testInlineThreeReaderBackAndFullFeed`,
  `PodcastOverviewUITests/testManualUpstreamRefreshUpdatesStarsAndRetainsRowsOnFailure`, and
  `PodcastOverviewUITests/testSameEpisodeIDInSecondFeedOpensUnpreparedDetail`, each prefixed
  `-only-testing:KeineMagieUITests/`.

Full invocations and raw results are in the matching `iphone17-*.log` / `se-*.log` files.
Screenshots are exported using `xcrun xcresulttool export attachments`; counts use
`xcrun xcresulttool get test-results summary --format json`, not log substring estimates.

## Initial implementation record (sandbox boundary)


## Root cause and RED → GREEN evidence

The three paths were traced before implementation:

- `GET /v1/podcasts/subscriptions` reads the owner’s saved subscriptions. It does no upstream I/O.
- `POST /discover` and initial subscription run hardened public RSS/Atom discovery without AI.
- The existing `POST /subscriptions/{id}/refresh` actually fetched upstream, but the native
  overview pull gesture called `refreshPodcasts()` (two GETs). Web overview Refresh called
  route loading (GETs). Per-feed refresh was separate. There was no scheduler.
- Both parser and store populated enclosure-URL sets but never checked them when deduplicating.

The first regression is written to use an actual HTTP RSS server through the existing injected validated-IP
dial seam: subscribe to one episode, change upstream to include new/backdated/undated entries
and an enclosure alias, prove store GET remains stale, POST library refresh, then inspect saved
rows and confirm zero jobs. Its TCP execution failed at listener creation with `bind: operation
not permitted`, before reaching the application assertion (`server-red.log`). Thus the requested
TCP-backed symptom RED and GREEN are **not verified** in this environment.

Both manual and automatic subscribe → changed-feed paths are also tested on the wire, including
a publisher changing the old episode GUID while keeping its enclosure. The companion HTTP-wire fixture uses `net.Pipe`, `http.ReadRequest` and `http.Response.Write`
through that same dial seam. It exercises the real hardened client/parser and handler, without
opening a socket or adding a production bypass. This regression failed with library-refresh
**404**, then passed with four unique episodes and two upstream requests. Receipts:
`server-wire-red.log`, `server-wire-green.log`.

Subsequent vertical regressions were run before their fixes:

| Regression | Observed RED | GREEN / receipt |
| --- | --- | --- |
| Concurrent services + restart cooldown | 4 upstream hits, expected 2 | Durable atomic claims; `claims-red.log`, `claims-green.log` |
| Hourly scheduling | Missing scheduler entry point (compile RED) | Bounded due-feed execution and restart recovery; `auto-red.log`, final focused log |
| Web overview action | Missing refresh method | POST-before-GET and owner fencing; `web-red.log`, `web-green.log` |
| Native actual AppModel | Missing upstream-refresh API/state (compile RED) | Coalesced POST-before-GET; `native-red.log`, `native-green.log` |
| Unsolicited 304 | Advanced success without any validator | Reject it; `conditional-red.log`, final focused log |
| Browser bearer CSRF bypass | Browser-kind bearer returned 200 | Podcast handler rejects browser-kind bearer outside cookie/Origin/CSRF; final focused log |
| Session readiness / pending polling | Sent request without CSRF; no pending polling | No mutation until CSRF known; bounded GET polling; `web-readiness-red.log`, `web-final.log` |
| Native server-pending projection | Missing field (compile RED) | Backward-compatible strict decoding; `native-pending-red.log`, `native-model-final.log` |
| Initial feed validators | First refresh lost subscribe ETag | Persist validators during subscribe; `subscribe-validator-red.log`, final focused log |
| Queued scheduler lease | Lease aged before network slot opened | Claim using execution time; `queued-lease-red.log`, final focused log |

Additional focused tests cover 304, numeric/date Retry-After, 429, malformed XML, a real context
deadline on the HTTP wire, actual atomic-write failure with a readable store and unwritable
parent directory, bounded backoff, lease fencing, partial-feed merge, unchanged budgets/jobs,
authentication/CSRF/foreign owners, and unsubscribe/re-subscribe during an in-flight response.
The restart test exits one child process with a persisted abandoned claim, then starts another
process running the actual scheduler loop and verifies discovery recovery.

## Architecture and bounds

Manual native overview pull and the obvious web Refresh now POST
`/v1/podcasts/subscriptions/refresh`, then reload saved subscriptions and jobs. Web feed detail
has a visible Refresh next to its secondary menu and uses the same client coordinator for a
single-feed POST. Native’s existing feed-specific refresh remains available. Retry/load,
startup, visibility and job-progress polling remain GET-only.

Bulk refresh returns `{ "failed": <count>, "pending": <count> }` after bounded execution.
Individual refresh returns the saved subscription (202 when another request owns the claim).
Discovery failures retain rows and last-success metadata; clients reload even after a bulk
refresh failure. Client tasks coalesce gestures, retain cached content, and fence old owner or
session replies. Native invalidates older read snapshots before discovery and before its final
read. Web drains older reads and suppresses polling during its mutation. No CSRF-ready browser
session means no upstream-refresh request. Native requires session write readiness, independently
of provider readiness. Real 401 still revokes the current session.

All manual and automatic requests share a **per-subscription durable transaction** in the
existing private JSON store:

- Persist `next_refresh`, claim token, 45-second lease, cooldown, bounded failure count,
  ETag and Last-Modified. Public projections expose last successful `refreshed_at`, generic
  `refresh_error`, and derived `refreshing`; private claim/owner/validator fields stay private.
- Claim under the existing cross-process flock/reread/write transaction, release it before
  network I/O, then commit metadata and due state together only for the same owner, ID and
  unexpired claim token. Claim/write failures return failure and do not acknowledge success.
- Each fetch has a 30-second total deadline. Completion cooldown is one minute. Initial
  subscription permits an immediate explicit refresh. Concurrent requests return pending;
  cooldown requests return cached data without fetching or advancing success.
- Success/valid 304 schedules the next hourly discovery. Failures keep the success watermark
  and validators, increment a counter capped at 10, and back off from one minute to six hours.
  Retry-After delta seconds (nonnegative signed-32-bit range) and HTTP dates defer both manual
  and automatic eligibility when later than backoff. Invalid headers use bounded backoff.
- Initial discovery captures validators. Conditional requests reuse them after restart. A 200
  replaces validators (including clearing omitted ones); 304 preserves omitted validators.
  Validators are bounded to 512 bytes and never contain CR/LF. A 304 without a saved validator
  fails instead of fabricating success.

The runtime entry point supplies an explicit cancelable server lifecycle context. One scheduler loop per service starts independently of recognition/provider configuration when that context is provided. Handler-only tests/embeds do not create background discovery workers; their scheduler tests supply a context explicitly. A lifecycle regression verifies start/cancel without leaking a worker (`lifecycle-red.log`, final focused log).
A store-scoped OS election lock permits one automatic batch across cooperating processes.
It ticks every 15 seconds, selects four oldest-due feeds with a stable ID tie-break, and uses
at most two simultaneous fetches. Manual bulk refresh uses at most three simultaneous fetches
for that owner’s maximum ten feeds (at most four 30-second waves; native request deadline 125s).
There is no global request/store mutex held across network I/O; manual requests do not acquire
the scheduler election lock. Fresh claim leases begin when network slots open. Expired claims
and old subscriptions derive eligibility from persisted state / last success. Backlog work is
bounded per batch and oldest-due ordering prevents repeatedly taking only the newest feeds.
Hourly means next eligibility after success, subject to bounded backlog, timeout and backoff;
it is not a promise of exact wall-clock delivery.

Both paths use **the existing `podcastFetcher.client()` unchanged**, retaining its URL checks,
all-answer DNS validation, exact validated-IP dialing, disabled environment proxies, TLS floor,
redirect/port rules, and document/XML limits. No production HTTP/private-network policy was
weakened for tests. There is no new source URL resolver, media fetch, transcription, recognition,
translation, provider request, paid job or budget reservation in this path.

GUID/Atom ID **and** enclosure URL deduplicate parser output and cross-refresh merge. A changed
GUID for an existing enclosure preserves the old opaque episode ID and preparation association.
No publication-date watermark filters out older/backdated/missing-date episodes. Partial feeds
merge saved entries instead of replacing the array. Existing guardrails remain: ten feeds per
owner, 100 total, 50 retained episodes per feed, first 50 unique usable publisher entries, bounded
2 MiB documents / 128 MiB store. This is bounded publisher-window discovery, not arbitrary
historical backfill; entries beyond the retained window can be evicted. Missing dates remain
missing; no episode metadata or success timestamp is invented. Unsubscribe removes the old ID,
so its late claim cannot recreate it or publish into a new subscription at the same URL.

Both clients show localized compact pending/error feedback and per-feed last success when
known (five locales). Unknown/zero dates are omitted. Pending coalesced server work triggers
only existing GET polling: web at most 120 rounds, native feed-only polling at most 20 rounds
per foreground task. Existing active-job polling behavior remains unchanged.

## Commands and results

All commands below ran from the worktree root unless stated otherwise. Retained artifacts/caches are
under ignored `.build/km002/`, never committed. Earlier Go runs used the standard auto-cleaned
`testing.T.TempDir` location for transient synthetic fixtures; final focused Go tests also set
`TMPDIR="$PWD/.build/km002/tmp"` to keep those fixtures in the worktree. `GOCACHE` and `GOTMPDIR` were directed there;
Swift tests used project-owned cache/config/security/scratch paths. Model tests use synthetic
transports with Keychain access forbidden by their existing harness.

| Command / boundary | Result | Receipt under `.build/km002/` |
| --- | --- | --- |
| `go -C server test -race -run '^TestPodcast(LibraryRefreshChangedHTTPFeed\|Refresh.*\|Hourly(RefreshRestartLeaseAndBacklog\|ChangedHTTPFeed))$' -count=1 -v` | 14 top-level pass; 1 helper skip; subcases pass | `server-focused-final.log` |
| `go -C server test -race ./...` | Blocked by real TCP fixture listen denial; not a full-suite pass | `go-all-blocked.log` |
| `go run .build/km002/select-go-tests.go`, then `go -C server test -race -run "$(cat .build/km002/go-selected.regex)" -count=1 -v` | 365 selected: 355 pass, 10 opt-in/helper skips; 52 transitive TCP tests excluded | `go-selected.log`, `go-selected-count.log`, `go-tcp-excluded.txt`, selector and regex |
| `go -C server vet ./...` | Pass | `go-vet-final.log` |
| `node --test web/tests/*.test.mjs` | 204 total: 203 pass, 1 skip | `web-final.log` |
| `node --check web/app.mjs` | Pass | Recorded command; no output |
| `CLANG_MODULE_CACHE_PATH="$PWD/.build/km002/clang-cache" python3 native/ci/run_podcast_refresh_model.py` (same runner initially invoked by importing `main` with its filter) | 13 real AppModel/PodcastStore tests pass | `native-model-final.log` |
| `python3 -m unittest discover -s native/ci -p 'test_podcast*.py' -v` | 7 source/localization gates pass | `native-source-final.log` |
| `bash native/test-core.sh --disable-sandbox ...` | Existing CLT setup cannot import XCTest; not passing | `native-core.log` |
| `swift test --package-path native/Core --disable-sandbox --cache-path "$PWD/.build/km002/swift-cache" --scratch-path "$PWD/.build/km002/core-xcode-build" --config-path "$PWD/.build/km002/swift-config" --security-path "$PWD/.build/km002/swift-security" --jobs 2` | Full run: 4 socket-dependent Swift tests fail under sandbox | `native-core-xcode.log` |
| Same Swift command with `--skip 'listenerAcceptsOneCallbackAndCloses\|listenerTaskCancellationClosesSocket\|listenerCancellationAndTimeoutCloseSocket\|translationRealTransportHonorsNinetySecondDeadline'` | XCTest: 116 executed, 6 skipped, zero failures; Swift Testing: 85 pass | `native-core-selected.log` |
| `swiftc -frontend -parse` on changed SwiftUI/fixture/UI-test sources | Pass; syntax only, not iOS typecheck/runtime | `native-parse-final.log` |
| `git diff --check` | Pass | Final review command |

For Go commands, cache/build environment: `GOCACHE="$PWD/.build/km002/go-cache" GOTMPDIR="$PWD/.build/km002"`.
For Swift commands, `TMPDIR="$PWD/.build/km002/tmp"` and
`CLANG_MODULE_CACHE_PATH="$PWD/.build/km002/clang-cache"` were set for the final model/core runs.
The broader Go selection ran before the final podcast-only validator/lease/lifecycle refinements; the
final focused race suite and vet cover those refinements. No full-suite passing claim is made.

## Historical initial sandbox blockers — superseded by supervisor runs above

1. **Real TCP RSS acceptance:** `TestPodcastLibraryRefreshChangedTCPFeed` is retained alongside
   the wire test. `httptest.NewServer` cannot bind here. A separate `127.0.0.1` Python listener
   attempt also returned `PermissionError: [Errno 1] Operation not permitted`
   (`tcp-listener-blocked.log`). Do not equate net.Pipe coverage with TCP acceptance.
2. **Chromium AND WebKit screenshots/inspection:** the new
   `web/tests/podcast_refresh_browser.py` reuses the existing podcast fixture handler and
   serves actual app assets. It covers pending/success/error, cached rows, CSRF, no automatic
   paid work, light/dark and 1280/375 widths for both engines. Run with
   `EVIDENCE_DIR="$PWD/.build/km002/browser" python3 web/tests/podcast_refresh_browser.py`.
   This Python lacks Playwright (`browser-blocked.log`), and listener binding is independently
   denied. No browser was launched, no screenshot captured/inspected, and rendered acceptance
   is not claimed. The old design harness was updated for the now-visible feed Refresh.
3. **iOS build and runtime:** `xcrun simctl list devices available` fails to connect to
   CoreSimulator; even `ps -axo pid,comm` is sandbox-denied. Receipts:
   `simulator-discovery-blocked.log`, `process-discovery-blocked.log`. Existing devices and
   foreign test ownership could not be established, so no simulator was booted, shut down,
   cloned, created or commandeered. No UI suite was launched.
   `xcodegen generate` succeeded. Release generic iOS Simulator build attempts with project-owned
   derived/module/package cache paths failed during package resolution: initially denied
   external SwiftPM manifest caches; a cached attempt reported missing `KeineMagieCore`.
   Explicit `-resolvePackageDependencies` confirmed the denied external `core.dia` diagnostic
   path (`ios-package-resolution.log`). Logs: `ios-build.log`, `ios-build-retry.log`,
   `ios-build-final.log`. This remains a blocked iOS build, not a passing compile.
4. **Small native preview, then sequential existing iPhone 17 / SE pool tests:** pending until
   device/process discovery and iOS builds work. The opt-in fixture now serves the bulk route
   and known last-success values. New `PodcastUITests/testKM002PullRefreshPendingSuccessAndFailure`
   captures real pending/result attachments when it can run. Existing overview refresh UI
   coverage was renamed to reflect its new upstream action. First run this small test on an
   already-approved existing iPhone 17 with `-parallel-testing-enabled NO`, inspect captures,
   then repeat on the approved SE and run only the relevant overview tests. Do not create
   clones. Light/dark/narrow rendered inspection remains outstanding on native as well as web.
5. **Requested external receipt destination:** the managed sandbox allows writes only inside
   this worktree and system temporary roots, while the task says to work only here and avoid
   `/tmp`. Therefore `/Users/tinyserve/Projects/KeineMagie-km002-receipts` was read for the task
   but not written. Receipts remain outside Git in ignored `.build/km002/`; an authorized
   supervisor must copy the receipt logs/manifest to the requested external destination.

## Safety and review status

No production data, budget cap/holds/history, active jobs, provider credentials or secrets were
read or mutated. No paid APIs, media preparation, hidden AI review calls, production requests,
server/container restarts, foreign process stops, pushes or deployments were made. The original
`/Users/tinyserve/Projects/KeineMagie` and supervisor `TODO.md` were never edited. KM001/KM003/
KM004/KM005 feature implementations remain untouched; only existing shared test infrastructure
received an optional scoped artifact root/filter and inclusion of the new podcast tests.

The localization generator was found to omit existing manually added catalog entries. Its
unrelated generated changes were discarded; the catalog diff adds exactly the three podcast
keys, preserving every existing key/value and InfoPlist resource. No global signing, simulator,
user configuration or cache relocation was performed.

Initial worker receipts and their limitations are retained in `worker-receipts/`; the independent
supervisor results at the top supersede those environmental blockers. The candidate remains
**pending user review**, not completed/published. Physical-device installation, signed TestFlight
upload, production scheduler operation and a real authenticated production refresh are unverified
and were not authorized this turn. No arbitrary historical feed backfill or new paid pipeline is
claimed. The next queued feature is KM-003; KM-003/004/005 remain untouched.

## Exact changed files

```text
README.md
docs/KM-002-FEED-REFRESH.md
docs/PODCASTS.md
native/App/AppModel.swift
native/App/Localizable.xcstrings
native/App/MainTabsView.swift
native/App/PodcastLibraryView.swift
native/App/PodcastStore.swift
native/App/SimulatorSessionFixture.swift
native/Core/Sources/KeineMagieCore/Podcasts.swift
native/UITests/PodcastOverviewUITests.swift
native/UITests/PodcastUITests.swift
native/ci/localization_data.py
native/ci/podcast_refresh_harness.swift
native/ci/run_podcast_refresh_model.py
native/ci/test_connection_lifecycle.py
native/ci/test_podcast_refresh.py
server/main.go
server/podcast.go
server/podcast_feed.go
server/podcast_refresh.go
server/podcast_refresh_scheduler.go
server/podcast_refresh_test.go
server/podcast_source.go
server/podcast_worker.go
web/app.mjs
web/core.mjs
web/i18n.mjs
web/styles.css
web/tests/podcast_design_browser.py
web/tests/podcast_refresh_browser.py
web/tests/podcasts.test.mjs
```
