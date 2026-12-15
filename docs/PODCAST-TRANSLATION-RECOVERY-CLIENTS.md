# Translation recovery in episode readers

See [the server contract](PODCAST-TRANSLATION-RECOVERY.md). The iOS reader offers Translation options; the web reader shows actions below the episode title. The summary and saved transcript remain separate from admission. No recovery request is made by opening a page, selecting a section, dismissing a warning or reloading.

A stopped job needs a valid server projection. Render its zero-based positions as one-based runs, not segment IDs, and never fill gaps. `historical_uncertainty: true` suppresses continuation even if a positive count arrives. All listed groups then have uncertain prior outcomes. Each requires a separate duplicate-personal-quota confirmation. An old pending marker without an offer still has no recovery action. Neither client fabricates missing groups.

Outside historical mode, only `cause: "definite_rejection"` identifies a known rejection. Separate these batches from unknown outcomes, including in mixed offers. Explain that a new attempt uses personal quota, not that the rejected attempt may already have consumed it. Keep the same single-batch confirmation and request shape. For `provider_invalid_output`, explain that the response was unusable and retrying may charge personal quota again. Unrecognized causes and historical batches keep the duplicate-quota warning.

`deletion_prohibited: true` hides Delete even on a completed job. It is not a pending translation, a recovery offer or a reason to hide saved content. The server independently checks retention even for old clients without this field.

Confirmation is bound to the current job and offer. On admission, conflict or lost acknowledgement, invalidate the old controls and re-read. A fresh offer requires fresh consent. Native requests belong to the session store, not to the sheet. Web sends same-origin CSRF-protected requests. Server authentication and the owner-bound token remain authoritative; a client-side owner check is not authorization.

## Offline fixture checks

Use an empty scratch directory, no live integration flags, and a Python environment with Playwright, Chromium and WebKit. From the repository root:

```sh
export KM_RECOVERY_JSON="$TMPDIR/recovery-job.json" EVIDENCE_DIR="$TMPDIR/recovery-previews"
python3 -c 'import json,os; print(json.dumps({"Replace":{os.path.abspath("server/recovery_projection_test.go"):os.path.abspath("native/ci/recovery_projection_test.go")}}))' > "$TMPDIR/recovery-overlay.json"
(cd server && go test -count=1 -overlay="$TMPDIR/recovery-overlay.json" -run ^TestExportRecoveryProjection$ .)
(cd native/Core && swift test --filter PodcastRecoveryTests)
(cd native/ci && python3 -B -c 'import test_connection_lifecycle as t; t.main(test_filter="scopedRecovery|km002")')
node --test web/tests/podcast-translation-recovery.test.mjs
python3 -B web/tests/translation_recovery_browser.py
```

The Go overlay exports authenticated synthetic job detail responses from the HTTP handler. The first is a canonical job after an ambiguous response at position 877. It also writes `.historical` (nine prospective groups), `.definite` (one remaining rejection at 942–1005 in the UI), `.invalid` (completed but unusable response), `.legacy` (eight remaining groups after one approved retry), and `.completed` (retained liability) alongside that file. Swift decodes the original bytes. The browser fixture adds routing metadata and a synthetic analysis for the existing episode shell, and toggles the optional historical flag as a negative control. Both clients must show 878–941, not 877–940. Optional `CHROMIUM_PATH` and `WEBKIT_PATH` select installed executables.

For native interaction coverage generate the Xcode project with XcodeGen and run `KeineMagieUITests/PodcastRecoveryUITests` in Release on an existing idle simulator with parallel testing disabled. The historical, invalid-output and definite-rejection simulator fixtures each use a noncontiguous group (2–3, 5), synthetic transport and a completed saved summary. These checks do not establish eligibility or billing for a real episode.
