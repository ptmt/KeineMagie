# Responsive episode header regression

Base: `74b3d9d2a5b4e8763f55568e06f6d0aeab942004` (header unchanged from
`c6214c0a4f297f3cca64192e95a0ad3c8607a10a`).

The actual application reproduced the held failure before CSS edits: Chromium,
320 CSS px, English, failed synthetic job, “Continue translation” plus overflow.
The heading measured 0px wide and the tabs started at y=3454.4375. The test fails
on usable title width, with JSON geometry and a full-page PNG in its evidence
directory. Extending the target check to header links also reproduced a feed
link smaller than 44px before its minimum height was corrected.

At widths up to 700px the cover and title now occupy two columns, and the
existing actions occupy a wrapping row below them. The feed link has a 44px
minimum height. Existing title and action font sizes remain unchanged. The initial
header correction changed CSS only; the review follow-up below also changes
Coach admission and validation.

## Repeat locally

Use a Python environment with Playwright and installed Chromium/WebKit:

```sh
KM_EPISODE_HEADER_EVIDENCE=/absolute/scratch/evidence \
  python web/tests/episode_header_browser.py
node --test web/tests/*.test.mjs
(cd server && go test ./...)
(cd server && go test -race ./...)
```

The browser test serves shipped web assets through `episode_fixture.py`. All
identity, episode, provider status and artwork responses are synthetic; external
requests and non-GET requests are rejected. There are no provider calls or real
accounts. Evidence stays outside the commit.

The matrix includes both engines, 320/375/1440 CSS px, long English/German/Russian
titles, failed/queued/translating/completed states, localized retry/cancel actions,
and light/dark. The original short-title repro is also checked in both engines.
An additional 640 CSS px viewport represents **200% reflow emulation from a
1280px viewport**. This is not native browser zoom, text-only zoom, or a
device-scale-factor change.

Assertions cover a title column at least 180px wide, tabs starting within the
first 900px, no document overflow, title font at least 22px, header link/action
and tab targets at least 44px with fonts at least 13px, keyboard reachability of
all four tabs within the scrollable tab bar, identical cover/heading/nav geometry
before and after delayed artwork fails, and preservation of both the search
input node and its value across tab switches. Screenshots include the original
repro and narrow long-title failed states in both themes.

## Validation and newer server changes

Final browser matrix: **194/194 passed** on the final CSS. The matching initial-tab
corrected repro screenshots were also captured in both engines (2/2 passed).
The existing `episode_navigation_browser.py` regression passed with no page
errors, including sticky tabs, search, lazy segment navigation and profile
readback. Final minimum title width was 216px.

Node baseline and final: **300 passed, 1 skipped**, rather than the anticipated
299 passed. Full Go suite: **passed** (141.214s). Focused coach/daily-entry tests
with the race detector: **passed** (24.484s).

The newer user server diff was inspected and preserved. It changes coach answer
normalization, whitespace-only source quote repair, clue validation, and permits
one bounded in-request provider repair after a rejected result. That extra
provider attempt is material behavior for parent review; the existing synthetic
tests cover the two-call bound and rejection behavior. No unrelated server fix
is included here.


## Independent-review blocker follow-up (2026-12-04)

Status: **candidate in review** on
`candidate/episode-header-responsive-20261204`. The parent must perform a new,
distinct review of the pushed follow-up before any main integration or deployment.
This work does not publish web/backend or native releases.

Each physical Coach dispatch now consumes one durable shared quota attempt.
The one optional quality repair has a separate one-attempt reservation and
charge; a daily limit of one permits the first call only, while two available
slots permit the existing maximum of two calls. The daily claim remains one
logical exercise. Repair admission atomically rechecks the owner session and
pending turn under the existing authorization/store fences. Those fences and
the quota/credential locks are released before inference. A concurrent request
can consume the remaining quota, in which case repair stops. Counts remain
charged for rejected, interrupted and uncertain sends, with no automatic retry
on reopen or replay. This retains attempt liability; it does not infer a dollar
cost from provider responses. The existing quota schema is unchanged, and its
writer now preserves unknown historical fields and holds using the existing
additive-field merge.

Quote/whitespace repair runs before final validation of the whole result. An
exact target lost by normalization is rejected, as are overlong normalized
prompts/quotes and partial-word targets. A genuinely mismatched prompt cannot
be silently replaced. Legitimate bounded whitespace repair remains supported.

Only an open episode-header action row rises above the reader's sticky tabs.
At narrow widths its disclosure panel anchors within that row, retaining a full
44px action even when overflow is the sole action. The existing 194-case browser
matrix now also checks keyboard-open menu items for full viewport bounds and
center/corner hit tests before and after scroll, then Escape and focus return.
The synthetic APIs reject non-GET traffic, so Delete is never activated.

RED/GREEN logs and generated screenshots are retained outside Git under
`/Users/tinyserve/.hermes/cache/scratch/header-blockers-fix-20261204/`.
The regression tests use production handlers/decoder and synthetic providers.
Deterministic response-close barriers cover cancel/revocation after a rejected
response and before repair admission, another request taking the last quota
slot, late cancellation fencing, and uncertain first/second calls across
handler reopen and daily/idempotent replay. No real paid provider calls occur.

Final follow-up validation: Node **300 passed, 1 skipped**. Full Go and full Go
race each passed **580 top-level tests** (**1,207 pass events including subtests**),
with **32 opt-in/helper skips**, zero failures. Elapsed times were 160.251s and
259.536s respectively. Coach durability tests are included in both full runs.
Browser **194/194 passed**, including **98 keyboard-open menu cases** and **196
menu exposure/hit checks** at scrollY 0 and 24. Both engines' English repro
records report `center_hit: Delete`, width 170px and height 44px. Generated
Chromium/WebKit light/dark and localized menu screenshots were directly
inspected. The earlier completed-state offscreen menu was also reproduced and
fixed by the scoped row anchoring. `git diff --check` passed. No native runtime,
physical Safari or real zoom acceptance is claimed by this follow-up.
