Summary hotfix integration contract (web ownership only)

- Summary POST errors use summary-specific messages and typed `code` before status fallbacks. Analysis/profile/vocabulary GET handling remains separate. An admitted POST stays admitted if its follow-up refresh fails.
- The live public fixture has `state: failed`, `error_code: provider_outcome_uncertain`, `summary.state: pending`, and 1,848 recognized/translated segments. Private `summary_work` is intentionally absent. This terminal admission rejection offers explicit Continue; the backend validates its private complete-transcript checkpoint before admitting work.
- Pending is running only while the job is queued/fetching/transcribing/translating. Active jobs, generating/completed summaries, and uncertain/invalid summary outcomes cannot be resubmitted. A failed pending summary needs complete saved text to become eligible. Counts alone can inform list status but cannot authorize creation.
- The matching failed pending row displays “Summary creation stopped. Transcript retained.” in the reader and library when public counts/text support it. Incomplete translation or other failures retain their existing status. No error, translation, coverage, or private work metadata is cleared to enable recovery.
- Rendering, navigation, localization, refresh and GET retry never POST. A click submits at most one admission request. Ambiguous POST transport failures block another send in the current reader until a fresh episode load. Successful local admission merges summary fields while retaining other job metadata.
- `summary_existing_episode` maps to actionable guidance to open the other saved episode in Podcasts. All summary error and recovery copy exists in English, German, Russian, Spanish and French.

Follow-up validation (2026-11-30)

- RED: the exact live pending fixture failed in Node, Chromium and WebKit before the fix. The new `summary_existing_episode` mapping also failed in Node.
- GREEN: `node --test web/tests/*.test.mjs`: 251 tests, 250 passed, one existing skip, zero failures. Modified JavaScript modules passed `node --check`; web diff passed whitespace checks.
- GREEN: synthetic browser suite passed Chromium and WebKit with no page errors. Both engines exercised the 1,848-segment terminal pending row, explicit recovery, all four active states, uncertain summary guards, typed POST/GET errors, GET retry, refresh failure, stale account responses, metadata retention and no automatic POST.
- Both browsers also exercised the real app's counts-only library row and reader header in all five locales, with zero POSTs during loading/navigation. Assets and API responses were intercepted locally; no production API, provider, or native work was used.
- Run browser checks with `TMPDIR=/Users/tinyserve/.hermes/cache/scratch /Users/tinyserve/.hermes/cache/scratch/km004-browser-venv/bin/python web/tests/episode_summary_browser.py`.
- RED/GREEN receipts: `/Users/tinyserve/.hermes/cache/scratch/summary-followup-node-red.log`, `summary-followup-browser-red.log`, `summary-followup-webkit-red.log`, `summary-followup-node-green.log`, `summary-followup-browser-green.log` (all in the same scratch directory).
