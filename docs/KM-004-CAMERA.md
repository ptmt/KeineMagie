# KM004 — Coach camera/photo candidate

Base: `8563838e300b0593cfc37e007c8814504b58d1a4`. Isolated branch `feature/km004-camera`. **Unpublished; native runtime acceptance and shared-fixture integration review remain pending.** No paid inference or physical-camera test was performed.

## Implemented

- Native Camera/Photo actions, explicit camera authorization, unavailable/denied/cancel fallback, preview/remove/retake, literal question and image on explicit Send. PHPicker does not request whole-library access. Owner/session/presentation/picker generations fence late callbacks.
- Web JPEG/PNG selection and progressive `capture="environment"`; browsers may show a file chooser instead of a camera. Actual normalized image bytes travel through the existing authenticated Coach message route, not a decorative attachment.
- Owner-private drafts survive navigation/relaunch/reload. The complete submitted request, including locale, is frozen before dispatch. Removal/replacement/expiry is rechecked after awaited persistence. Old acknowledgements cannot clear a replacement draft. Failed browser persistence cannot leave a different preview from the sendable image.
- History binds image to its original question and supports image deletion without deleting text. Camera opening/selection does not submit or initiate inference.

## Provider and privacy boundaries

The existing `gpt-6.1-terra`, owner catalog/entitlement, plan route, concurrency fence and attempt quota remain. No new key, cost cap or fallback. See [official-provider audit](KM-004-PROVIDER-AUDIT.md). Responses receives `input_text` and a base64 data-URL `input_image` together, with `store:false`, `stream:true`, array input and no unsupported `max_output_tokens` in photo requests. The photo-specific structured-output schema permits required empty provenance and clarification output. Synthetic fixtures validate actual emitted requests, not model vision quality or live entitlement.

Server admission: one JPEG/PNG, 4 MiB compressed, 16 million decoded pixels, 8192 pixels per input axis; dimensions checked before decoding. All eight EXIF orientations are handled. Re-encoding strips EXIF/GPS/ancillary metadata and emits JPEG ≤1024 pixels per axis and ≤512 KiB. Native ImageIO accepts bounded library images (20 MiB/32 million pixels) and normalizes before upload. Web requires safe decoded canvas normalization; unsupported decoders fail closed rather than persisting original metadata-bearing bytes. No remote-image fetching or image-content logging.

Private server stores use hashed owners, 0700 directories and 0600 atomic files. Images have a 24-hour logical lifetime and eight-payload owner bound. Requesting-owner cleanup is synchronous; foreign cleanup is bounded and nonblocking with eventual directory progress. Filesystem corruption can require operator repair. Cleanup depends on access/scheduling; no instantaneous physical/backup/provider erasure claim.

Native private draft cache excludes backups and uses file protection; logout includes the new dataset. Its bounded expiry reader covers the worst-case escaped frozen record (2,800,538 bytes tested). History cache encoding excludes image pixels. Browser IndexedDB retains only normalized owner-scoped drafts with expiry/deletion. In-memory expiry is independent of mounted Coach views.

Existing receipts and a pending turn persist before inference. A non-reversible question/image association survives image deletion/expiry, so fresh client IDs cannot rebill an uncertain or completed identical association. Changing the literal question creates a new explicit operation. Cancellation cannot undo already dispatched upstream work. The 8 MiB store ceiling retains legacy readability and reserves 64 KiB terminal headroom; unknown durable fields survive rewrites. Synthetic process-kill/replay tests verify no second provider dispatch.

## Verified local evidence — November 29, 2026

Receipts: `/Users/tinyserve/Projects/KeineMagie-km004-receipts/`. Earlier worker sandbox-limited receipts are historical, not the final unrestricted results below.

| Check | Result / receipt |
|---|---|
| Full unrestricted Go race | 464 top-level passes; 948 passes including subtests; 26 skips; zero failures. `final-go-race.jsonl` |
| Go vet | Exit 0. `final-go-vet.log` |
| Full Node | 244 passed, 1 skipped, zero failed. `closeout-node.log` |
| Full Swift Core | 140 XCTest executed, 6 skipped, zero failures; 89 Swift Testing passed. `closeout-swift-core.log` |
| Actual Coach AppModel | 28 passed. `final-native-model.log` |
| Native CI + built plist | 84 Python checks passed; embedded lifecycle suite 141 passed. `closeout-native-ci.log` |
| Release build-for-testing | Real Xcode build exit 0; generic simulator destination, no device boot/run. `closeout-native-build.log` |
| Actual Go + browser | Chromium/WebKit × light/dark, 390×844: four passed. Preview decoded under production CSP; draft reload; failed A→B persistence with displayed/POST image equality; history deletion; lost acknowledgement + reload + changed locale retries without another inference. `closeout-browser-confirm/results.json` |
| Independent review | Source approval, no findings. `independent-review-approval.json` |

RED evidence includes schema/CSP, late-owner callbacks, durable identity, post-storage dispatch fences, locked foreign cleanup, maximum native draft expiry and mounted failed-save preview association. One earlier browser run reported a WebKit ResizeObserver notification; the unchanged full matrix rerun passed. No failing native runtime run is hidden: **zero native runtime tests have been executed**.

Browser screenshots: `closeout-browser-confirm/{chromium,webkit}-{light,dark}-{preview,sent}.png`. These are real running UI with explicitly generated synthetic images and synthetic provider output. They are not physical camera or real vision evidence.

## Remaining gates / publication

Parent assigned iPhone17/SE pool to NativeEpisode. KM004 has occupied neither and must not start simulator runs until explicit handoff. `native/UITests/CoachCameraUITests.swift` contains two compiled opt-in tests with screenshot attachments. Simulator fixture mode `coach-camera` and `KM_SIMULATOR_COACH_PHOTO_FIXTURE=1` route a runtime-generated, orientation-checked image through the real normalizer/composer/AppModel and synthetic transport. Shared `SimulatorSessionFixture.swift` hook needs integration review against NativeEpisode before merge.

Still required: native small/normal-device light/dark runtime layout, navigation, selection/cancel/fallback, history removal and accessibility acceptance. Physical camera and real provider interpretation remain unverified; no unsolicited paid test is authorized. No deployment or Apple upload has occurred. Keep KM004 in progress and KM005 pending.
