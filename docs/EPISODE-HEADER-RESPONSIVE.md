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
minimum height. Existing title and action font sizes remain unchanged. No
application logic, server code, or user changes are modified.

## Repeat locally

Use a Python environment with Playwright and installed Chromium/WebKit:

```sh
KM_EPISODE_HEADER_EVIDENCE=/absolute/scratch/evidence \
  python web/tests/episode_header_browser.py
node --test web/tests/*.test.mjs
(cd server && go test ./...)
(cd server && go test -race -run 'TestCoach|TestDailyEntry' -timeout 3m ./...)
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
