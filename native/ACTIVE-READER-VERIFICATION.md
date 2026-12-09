# Active player over the podcast reader

The combined synthetic acceptance uses one authenticated owner for a completed
120-sentence podcast and a policy-2 Dictation. A native-owned Go test overlay
reuses real auth, stores, canonicalization, annotations and playback handlers.
Cached PCM runs through the production AVAudioPlayer; no provider request is
needed. Device production code, Core, backend policy/config and existing
Dictation integration harness/docs are unchanged.

Run sequentially from an isolated checkout with Xcode 27.2 and Go installed:

```sh
python3 native/ci/run_active_reader_ui.py --device se --theme dark --label se
python3 native/ci/run_active_reader_ui.py --device iphone --theme light --label iphone
```

The runner uses only the two assigned persistent simulator UUIDs, refuses an
occupied slot/fixture port, disables parallel testing, checks disk space, keeps
build/cache/temp/evidence paths under scratch, restores appearance and shuts down
its device. Each label must be new. No clones, accounts, provider calls, backend
activation, main push or Apple upload are involved.

Four Release XCTest cases cover legacy/canonical source at normal/maximum text,
including maximum-text landscape. They require a full reader viewport, complete
final original/translation above the player, working timestamp/star/quote controls,
advancing decoded-audio time through tab navigation, retained scroll position and
draft, and a lost real Stop acknowledgment retried with the same operation ID
before a second start. Full-frame tap checks measure the actual scroll viewport;
short measured drags avoid scroll-indicator lanes and full-swipe overshoot.

Detailed local receipt, source bindings, xcresult JSON, PNG/AX exports and all
failed attempts are retained in `evidence/native-active-player/`. PNG previews
must match actual `.png` exports and signatures, preserve original bytes and
retain attachment/test provenance. Simulator PCM/AX validation does not claim
spoken VoiceOver, speech quality or physical-device acceptance.

For an independent XCTest session, pass an explicit case, for example
`--test ActiveReaderPlayerUITests/testLegacyLargestActiveReaderAndLandscape`.
The final iPhone evidence uses four such sequential sessions after a retained
batch animation-idle timeout; no animation, source or assertion was changed to
obtain those results. Preserve timeout bundles and distinguish them from passes.

## Recorded local acceptance

Final source: 8 fresh Release UI passes, zero failures/skips (SE4; iPhone four
cold sessions of1), with actual48pt-host AX audits and inspected PNGs. Final
native discovery106 and AppModel153 pass; Core249 pass fresh, with10 gated cases
retained from unchanged source. Prior64 UI passes are retained for unchanged
Coach/reader parity, separately from the fresh combined acceptance. Both assigned
devices are shut down. The local receipt preserves every failed/superseded run,
including the10-minute XCTest batch animation-idle timeout; it is not counted as
a pass. Detailed counts, source hashes and artifact paths are in the receipt and
`matrix-final.json`.
