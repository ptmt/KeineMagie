# Native Apple rendered acceptance

`AppleAcceptanceUITests` renders the production SwiftUI root, login gate, generation boundary and navigation stack. Its simulator-only `apple-acceptance` fixture injects an in-process challenge/exchange transport, an authorization presenter, storage latency, and optional scene phases. It never uses Keychain or contacts the application backend. Device builds exclude the fixture.

The default synthetic tests cover freshly typed Unicode with the final snapshot held before disk save, real generation-driven navigation replacement, root disappearance, rapid starts, challenge and exchange cancellation, retry, stale controller callbacks, injected inactive/background transitions, actual Home/background, and window eligibility after a suspended challenge. Screenshots are retained in xcresult attachments. The detached-window case starts with a visible secondary window in the current scene and hides it before releasing the challenge; attached-window retry must still present through the injected presenter.

Run sequentially on an existing simulator, using a task-specific DerivedData directory and checking disk first:

```sh
xcodegen generate --spec native/project.yml
xcodebuild -project native/KeineMagie.xcodeproj -scheme KeineMagie \
  -configuration Release -destination 'platform=iOS Simulator,id=EXISTING_UUID' \
  -derivedDataPath "$TASK_DERIVED_DATA" -parallel-testing-enabled NO \
  -resultBundlePath "$TASK_RESULTS" \
  -only-testing:KeineMagieUITests/AppleAcceptanceUITests \
  -skip-testing:KeineMagieUITests/AppleAcceptanceUITests/testBoundedRealApplePresentationAttempt \
  ONLY_ACTIVE_ARCH=YES CODE_SIGNING_ALLOWED=NO test
```

The distinct `testBoundedRealApplePresentationAttempt` requires the test-runner environment `KM_RUN_REAL_APPLE_ATTEMPT=1` (forward with `TEST_RUNNER_KM_RUN_REAL_APPLE_ATTEMPT=1` when invoking xcodebuild). It calls real `ASAuthorizationController.performRequests()` from the native branded button after a synthetic challenge, then retains app/full-screen screenshots and accessibility trees without entering credentials or accepting system actions. The synthetic transport holds any exchange; it cannot issue a real application session. This is an observation probe, not an assertion that a system sheet appeared. A passing observation test can include a simulator service error. Read its artifacts before making any sheet claim.

Complementary CLI harnesses execute actual coordinator and AppModel code. Run focused `test_apple_signin_lifecycle.py`, `test_connection_lifecycle.py`, full `native/ci` discovery, and Core tests with scratch caches. Synthetic credential admission does not prove Apple's credential delivery, real consent, provisioning, a physical phone fix, or release readiness.
