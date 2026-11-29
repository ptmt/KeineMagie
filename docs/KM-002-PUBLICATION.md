# KM-002 publication — 29 November 2026

Release source: `3a115077b8fde7566343bed3b83af265db623b86` (approved feature candidate `11b96af5f0cfb62c1b27d8bf1af768101a52b093` plus independently reviewed two-line separator correction). Normal non-force push to main was read back. No KM-003 or other unfinished feature was included.

## Localization correction and acceptance

Full native CI discovery reproduced RED: 77 tests, one localization failure and one expected built-plist opt-in skip. Both `Text(" ")` separators in `PodcastLibraryView.swift` now use `Text(verbatim: " ")`; the localized label, one U+0020 separator and formatted date are unchanged. No scanner exception, catalog whitespace key or test weakening. Independent read-only Codex review: PASS. Full discovery GREEN: 77 tests, zero failures, one expected built-plist skip; nested actual AppModel suite passed 134 tests. Hosted validation `46271126441`, job `141372049048`, subsequently passed full CI, Swift Core, unsigned simulator build and effective built-plist verification.

`separator-source-proof.json` proves the view differs only in these two initializer labels and every other tracked file equals the approved candidate. Previous full Go race/vet, Node 205 passes, Swift Core and ten native UI passes are retained in the original receipts. No local simulator was acquired or modified during publication; KM-003's slot was left alone.

## Backend/web — published and verified

- Registry run **46271126431** succeeded on the exact release SHA.
- Running arm64 image: `sha256:fcb27fdb67b6c71488a6029f9d0af3aa51009aec362345931f82e3053aa19f7b`; OCI revision equals release source.
- Deployment verified **2026-11-29 14:10:27 UTC**. Existing backend-only Compose lifecycle workaround, not automatic tinyserve deployment. Worker and unrelated container IDs, mounts, configuration, resources, routing and private network preserved.
- Fresh locked backup preserved **77 current non-runtime durable files byte-for-byte**, including budget holds/account data. The first preflight rejected an obsolete historical 91-file baseline before stopping the backend; fresh 77-file state was independently inspected, then exact equality revalidated under locks. Nothing was restored from historical state.
- All **33 public assets** read back over normal validated HTTPS and matched committed bytes. Health 200; session, podcast and Dictation protected routes 401.
- Metadata-only scheduler actually ran after lock release: last success `2026-11-29T14:10:27.403351667Z`, next eligibility `2026-11-29T15:10:27.403351667Z`. Read-only production/upstream comparison confirms the November 24 episode is now stored and no URL from the publisher's first 50 is missing. Fifty episodes retained. This is metadata discovery, not transcription, playback or translation recovery; older archive entries outside the bounded window remain outside it.
- Post-scheduler locked readback: only `podcasts/jobs.json` changed; paid job objects remain exact with one completed job, and every other durable/budget file remains byte-identical. No paid operation or cap/hold adjustment was performed.
- Private backup and pinned forward recovery: `/Users/tinyserve/Library/Application Support/tinyserve/services/keinemagie/deployment/km002-release-20261129T141025Z/`. Never restore old data or use pre-policy writers.

## iOS publication

One explicit `publish=UPLOAD` dispatch: **46271427105**, created **2026-11-29 14:11:14 UTC**, after backend verification, exact source SHA. Validation job **141373800844** and upload job **141375793284** succeeded. Signed archive build **2874.64.96** (source marketing version **1.0**): `ARCHIVE SUCCEEDED` at **14:23:27 UTC**, `EXPORT SUCCEEDED` at **14:23:31 UTC**, and Apple's actual **`UPLOAD SUCCEEDED with no errors, 1 warning` at 14:26:16 UTC**. Final workflow conclusion is success. No duplicate dispatch. Warning **90725** concerns the future April 2027 iOS 27 SDK requirement, not an upload failure. Processing, tester availability and physical-device installation remain unverified.

## Evidence and boundaries

Receipts: `/Users/tinyserve/Projects/KeineMagie-km002-receipts/` — `release-native-ci-red-recheck.log`, `release-native-ci-green.log`, `separator-independent-review.log`, `separator-source-proof.json`, `server-ci.json`, `deployment.json`, `live-assets/verified.json`, `production-postrelease-diagnosis.json`, `postrelease-data-proof.json`, `apple-dispatch.json`.

Original dirty checkout remains unmodified: current manifest contains 655 files and SHA-256 `a5b8d7b1b106f55150c71b27631136484bc99dc21e586dccdea8bf3b4094b7f6`. App Store processing, tester availability and physical-device installation are separate from upload and are not claimed. Historical implementation and runtime acceptance details remain in `KM-002-FEED-REFRESH.md`.
