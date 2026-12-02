# Keine Magie

Native iOS app for learning German, with a Go backend. Product specification: [docs/PRODUCT.md](docs/PRODUCT.md).

## Current implementation
- `native/`: SwiftUI Apple identity, Keychain session, personal provider connection, translator/history, account-local style shortcuts, four tabs, and authenticated podcast library with static HTML/audio discovery and RSS/Atom subscriptions with manual upstream refresh and bounded hourly discovery (local KM-002 candidate; acceptance limits in [the report](docs/KM-002-FEED-REFRESH.md)).
- Native interface follows German, English, Russian, Spanish or French system/app language.
- `server/`: authenticated translation/history and durable owner-scoped podcast jobs. Recognition runs in an isolated private Linux worker with no provider credentials; translation remains under the owner's backend provider connection.
- `web/`: translator with stable initial layout, named style shortcuts, personal history, direct Apple web sign-in and optional iPhone pairing. Authenticated podcast library supports subscriptions, explicit episode preparation, job actions and timestamped transcripts through the existing owner-scoped API; see [web podcasts and verification limits](docs/WEB-PODCASTS.md). Guest controls fail closed.
- Native and web Coach use saved owner sources and contextual personal `gpt-6.1-terra` assessments, with no fallback. Native translation recovery is durable, compact and GET-only for uncertain receipts. See [coherent Coach publication and limits](docs/COACH-PARITY-PUBLICATION.md).
- KM003 adds a separate grounded spoken-answer exercise on web/iOS with private recording, editable transcription preview and explicit Apply/Check. Its isolated readiness patch includes a real packaged decoder and durable transcription admission/settlement, integrated on shipped KM002. Production remains gated only pending an explicit transcription spending policy; the existing billed OpenAI project's key can be selected without creating a new credential. See [readiness, verification and remaining decision](docs/KM-003-PRODUCTION-READINESS.md). Not yet published.
- Full shadowing remains planned. Share-extension source is opt-in only and **not shipped**: app + extension App Group profiles and signing integration are still required.
- Diktat is implemented on web and iOS: private German texts, whole/guided cached playback, durable drafts/attempts and deterministic checking. Server-only OpenAI Realtime uses `gpt-realtime-2.1-mini` / `marin`, explicit Prepare, no fallback and conservative USD 10/month admission. See [release evidence and limits](docs/DICTATION-RELEASE.md); physical-device listening and Apple processing are separate verification gates.
- Legacy Expo sources remain in Git history.

## Start here
- [Native setup and core tests](native/README.md)
- [Server setup and API](server/README.md)
- [Architecture and privacy boundaries](docs/ARCHITECTURE.md)
- [Xcode and tinyserve deployment](docs/DEPLOYMENT.md)

The native app uses Apple sign-in and a device-Keychain session credential; provider credentials remain on the server. Account identity and connected provider authority are separate. No shared paid fallback is enabled.

## Verification status

**Summary evidence contract published December 2, 2026:** source `2c21581`, independently approved candidate `ee25a10`, exact registry CI **46988126460**, normal positive-ACK deployment, **37/37 assets**, health **200** / protected APIs **401**. Evidence-ID selection replaces quote retyping for fresh consented zero-step work; compact selected-child provenance and unchanged 300000-byte caps prevent aggregate expansion. **86 current durable files / 6 volumes**, all four attempts and 1848 source/translation fragments preserved. The actual user's summary is **NOT recovered**; no paid probe or production summary POST was made. A fresh read-only audit confirms a new explicit offer: refresh once → **Повторить создание** → confirm displayed additional usage. [Publication and verification boundaries](docs/SUMMARY-EVIDENCE-PUBLICATION.md).

**Published November 28, 2026:** web/backend and native source `109231c6b08d06109b38fed247ee618d77e5ab5b` integrates compact full-plan Dictation fragments on both clients and confirmed native library swipe deletion. Native **1.0 (2865.87.33)** was accepted by Apple upload at **14:02:54 UTC**, run **46151625735**; processing, tester availability and physical installation are not verified. Web image CI **46151457714** and locked deployment passed, preserving all **89 current durable files**, prior holds/cap, worker and configuration. All **33 deployed public assets** match source; health 200/private APIs 401. Combined Release UI **16/16 iPhone 17 + 3/3 SE**, Core/native CI/Go/Node and Chromium/WebKit compact, full-plan, natural-media and manual pacing gates passed. No paid inference or generation changes. Native options remain the existing menu; the large options dialog is web-only. Current Coach web uses the week at all widths, with month/details inside Profile. See [exact publication, evidence and limits](docs/FRAGMENTS-SWIPE-RELEASE.md).

Historical baseline: the 2026-11-10 release passed Go race/vet, 22 Node 22 web tests, 39 native CI tests (plus 8 executable lifecycle tests), 46 Swift Testing + 3 XCTest tests, a fresh app-only Release simulator build and codesign verification. The isolated Linux fixture recognized real generated German speech; its provider translation was synthetic. Live backend/worker deployment preserved existing account/provider files, returned public health 200 and protected podcast 401, and passed authenticated readiness after worker restart. See [deployment and rollback](docs/DEPLOYMENT.md) for exact artifacts and the manual Compose lifecycle caveat. Real owner-authorized podcast translation and this version's physical-device installation remain unverified; no paid inference was made.
