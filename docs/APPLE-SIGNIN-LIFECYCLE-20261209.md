# Native Apple sign-in lifecycle candidate — 2026-12-09

## Scope and evidence

Base HEAD and origin/main both verified as `03fe9a10de4be978d9439e0287e13b075be3e66b`. Work is confined to the isolated worktree `/Users/tinyserve/.hermes/cache/scratch/keinemagie-apple-signin-20261209`. The protected original checkout was not modified, reset, or cleaned. Installed user build is **unknown**. The reported signed-out local-draft spinner without an Apple sheet establishes the observed hang, not its device cause.

Investigation before production edits:

- `SessionController.prepareLogin()` increments `generation` before its challenge suspension. RootView keys its navigation subtree with that generation; LoginGate originally owned the coordinator in `@State` inside that subtree. The initiating Task holds it only until `signIn` returns after starting authorization. Apple's controller strongly retains its requests, but its delegate and presentation provider are **weak** (confirmed in installed AuthenticationServices headers). Releasing that view owner loses both callback targets even if the native controller itself survives.
- Original callbacks read the coordinator's current attempt without checking the callback controller. An old callback can therefore fail/clear a newer attempt.
- The original authorizing UI has a spinner and instructions to close Apple's sheet, but no local cancel action. There is no authorization deadline. Challenge/exchange HTTP requests already have 8-second deadlines; those do not bound native authorization.
- Original presentation selects the first key window across connected scenes, without foreground filtering or preserving which window supplied the tap. Missing/invalid presentation is a hypothesis, not a demonstrated cause on the user's device.
- Original root restores signed-in sessions on foreground return. It has no native-login background/disappearance cleanup. Apple presentation may make a scene inactive, so inactivity alone must not cancel authorization.

## Bounded change

RootView owns the coordinator above the generation-keyed subtree and passes it into LoginGate. A 120-second operation deadline deliberately retains the weak delegate target through challenge, authorization, and exchange; every terminal path releases it. Native presentation remains an adapter in `AppleLoginPresentation.swift`, enabling the actual coordinator to compile unchanged on macOS.

The native button supplies its own foreground window, which is retained for presentation. The default fallback selects only foreground-active key windows. A missing anchor fails before `performRequests`. The nonoptional presentation callback retains the previous empty-window fallback only for calls after teardown; the active path is tested with the exact supplied window.

Preparing, authorizing, and exchanging each expose **Abbrechen** through the coordinator. Cancel invalidates the session generation before detaching delegates and cancelling the native controller, including when no sheet appeared. Timeout uses the same safe cancellation path. Background and root disappearance cancel; inactive does not. Session/server generation changes retire stale native work without modifying a replacement identity.

Both delegate entry points require the active controller's exact identity. Credential admission also requires the matching session generation and authorizing phase. Cancellation ownership survives the queued credential-to-exchange handoff and exchange await; an earlier candidate's gap here was found by independent review, reproduced RED, and fixed. Duplicate callbacks cannot exchange twice; old challenge completions and deadline tasks cannot clear replacement work. Core session policy, token/identity persistence, nonce handling, and draft ownership rules are unchanged.

Cancellation before exchange starts prevents the exchange request. Cancellation/timeout during an already-issued exchange rejects its eventual response and prevents credential/owner persistence; a client cannot retract a request the server already received.

## RED → GREEN receipts

All logs below are under `/Users/tinyserve/.hermes/cache/scratch` (`S` below). No credential values are logged. Synthetic test credentials never reach a network transport.

Initial command, before any production change:

```sh
TMPDIR=/Users/tinyserve/.hermes/cache/scratch \
PYTHONPYCACHEPREFIX=/Users/tinyserve/.hermes/cache/scratch/km-apple-pycache \
SWIFTPM_MODULECACHE_OVERRIDE=/Users/tinyserve/.hermes/cache/scratch/km-apple-module-cache \
CLANG_MODULE_CACHE_PATH=/Users/tinyserve/.hermes/cache/scratch/km-apple-clang-cache \
python3 -m unittest discover -s native/ci -p test_apple_signin_lifecycle.py -v \
> /Users/tinyserve/.hermes/cache/scratch/km-apple-red.log 2>&1
```

**RED:** two native behavioral tests failed with five assertions: dropping the view owner left the coordinator, controller.delegate, and controller.presentationContextProvider nil; an old controller cancellation changed a replacement from authorizing to signedOut and advanced its generation. Real `ASAuthorizationController` objects and production allocation/delegate/callback code ran. The baseline-only test adapter replaced SwiftUI/window lookup with AppKit, suppressed `performRequests`, and supplied an initializer shim. It did not replace lifecycle logic. The test runner subsequently evolved to compile the final coordinator verbatim; the final runner is not claimed to compile unchanged origin/main. The first sandboxed invocation failed at `sandbox_apply`; the same command was rerun through supported escalation and produced behavioral RED.

The same environment/command with output `km-apple-handoff-red.log` reproduced the review finding: synchronous credential admission followed by `apple.cancel()` still allowed a queued exchange in the first candidate. That run also exposed four premature positive-test assertions (test synchronization, not additional production defects); bounded condition waits replaced fixed-yield success checks. An interim two-test green had a leaked synthetic clock continuation; cancellation-aware manual-clock cleanup replaced that fixture before final validation.

**Final focused GREEN:** `km-apple-green.log`: 2 Python tests pass, executing 9 Swift behavioral tests. Full discovery also executes these nine tests. Coverage:

- Actual Apple controller ownership and weak delegate/provider lifetime after releasing initiating ownership; coordinator and controller release at timeout.
- Native cancellation, local cancel without any presented sheet, and timeout followed by late synthetic credentials/errors.
- Replacement isolation for late errors, credentials, held challenges, and obsolete deadline work.
- Supplied anchor, unchanged raw nonce/state, empty requested scopes, missing-anchor failure.
- Server switch fences, immediate cancellation before queued exchange, single accepted exchange, local cancel during a held exchange, timeout during a held exchange, and rejected late response without owner/token writes.

The full AppModel harness also checks exact Unicode local draft persistence across prepare/cancel and the root's reset/reload observers, no token/identity writes or auth exchange after cancellation, and no draft appearing in another owner's store. Existing identity-boundary tests remain enabled.

## Final commands and results

Preflight: `df -h .` reported 21 GiB available initially, 20 GiB after builds. Sandboxed `ps` was denied; supported escalation of `ps -axo pid,ppid,user,command` succeeded. Process ownership was inspected; no existing workload needed interruption. No process was killed and no simulator was created, cloned, or booted. Xcode is 27.2 (27B52).

Common environment used for final runs (saved in `$S/km-apple-test-env.sh`):

```sh
S=/Users/tinyserve/.hermes/cache/scratch
export TMPDIR=$S PYTHONPYCACHEPREFIX=$S/km-apple-pycache
export SWIFTPM_MODULECACHE_OVERRIDE=$S/km-apple-module-cache
export CLANG_MODULE_CACHE_PATH=$S/km-apple-clang-cache
export GOCACHE=$S/km-apple-go-cache GOMODCACHE=$S/km-apple-go-mod-cache
export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
export PATH=$S/km-apple-tools:$PATH
```

`$S/km-apple-tools/swift` is a shell wrapper executing the installed Xcode Swift binary. For `test` it prepends `--cache-path $S/km-apple-swift-cache --config-path $S/km-apple-swift-config --security-path $S/km-apple-swift-security`; other arguments pass through unchanged. This keeps default SwiftPM caches/configuration inside scratch for existing harnesses. Native Swift/Xcode runs used supported sandbox escalation after the initial sandbox denial; no denial was bypassed with a new sandbox-disabling option.

```sh
source /Users/tinyserve/.hermes/cache/scratch/km-apple-test-env.sh
python3 -m unittest discover -s native/ci -p test_apple_signin_lifecycle.py -v > "$TMPDIR/km-apple-green.log" 2>&1
swift test --package-path native/Core --scratch-path "$TMPDIR/km-apple-core-build" --jobs 2 > "$TMPDIR/km-apple-core.log" 2>&1
xcodegen generate --spec native/project.yml > "$TMPDIR/km-apple-project.log" 2>&1
xcodebuild -project native/KeineMagie.xcodeproj -scheme KeineMagie -configuration Release \
  -destination 'generic/platform=iOS Simulator' \
  -derivedDataPath "$TMPDIR/km-apple-simulator-build" \
  -clonedSourcePackagesDirPath "$TMPDIR/km-apple-sourcepackages" \
  CLANG_MODULE_CACHE_PATH="$TMPDIR/km-apple-simulator-modules" CODE_SIGNING_ALLOWED=NO build \
  > "$TMPDIR/km-apple-simulator-build.log" 2>&1
```

Swift Core: **164 XCTest cases, 10 existing fixture-dependent skips, zero failures; 95 Swift Testing tests pass**. Unsigned Release simulator compile: **BUILD SUCCEEDED**, including both simulator architectures and the actual UIKit adapter. The identical xcodebuild command was repeated after simplifying the three cancel buttons; `km-apple-simulator-final.log`: **BUILD SUCCEEDED**.

Full discovery's first run (`km-apple-discovery.log`) failed to import the Coach wire fixture because the empty scratch Go cache lacked three dependencies while GOPROXY was off. Only the cached `.info`, `.mod`, `.zip`, `.ziphash` files for `github.com/golang-jwt/jwt/v5@v5.3.0`, `golang.org/x/net@v0.43.0`, and `golang.org/x/text@v0.28.0` were copied from the existing `/Users/tinyserve/go/pkg/mod/cache/download` to the corresponding scratch cache paths. No dependency download was performed. The next run (`km-apple-discovery-green.log`) caught an existing source contract expecting direct `cancelLogin()` in LoginGate. Updated that contract to require coordinator cancellation in all three pending phases and session invalidation in the coordinator.

```sh
KM_BUILT_APP_PLIST="$TMPDIR/km-apple-simulator-build/Build/Products/Release-iphonesimulator/KeineMagie.app/Info.plist" \
python3 -m unittest discover -s native/ci -v > "$TMPDIR/km-apple-discovery-complete.log" 2>&1
KM_BUILT_APP_PLIST="$TMPDIR/km-apple-simulator-build/Build/Products/Release-iphonesimulator/KeineMagie.app/Info.plist" \
python3 -m unittest discover -s native/ci -p test_app_metadata.py -v > "$TMPDIR/km-apple-metadata.log" 2>&1
git diff --check
```

Final discovery (`km-apple-discovery-complete.log`): **108 Python tests pass, zero skips/failures**, including **9 native lifecycle and 154 AppModel Swift behavioral tests**, with no continuation-misuse diagnostics. The preceding `km-apple-discovery-final.log` run exposed a path-constant typo in the updated UI test (`ROOT` instead of `NATIVE`); corrected before this final green run. Effective built metadata: **3 tests pass**. `git diff --check`: clean.

## Independent review and limitations

Independent agent review found and verified resolution of the exchange-handoff cancellation race and an interim extension initializer compile problem (replaced with `.live()`). Final review approved the local candidate conditional on green full discovery and this receipt; both conditions are now satisfied. A native macOS SwiftUI hosting probe did not observe the outer disappearance hook firing merely from an `.id` change. Root wiring is also source-checked; the full iOS SwiftUI view/device flow was not exercised.

Tests use real Apple controllers but suppress presentation; synthetic credentials enter the production admission method, not a fabricated Apple credential object. Tests establish lifecycle behavior, not Apple UI/service behavior. No real Apple login, production/paid call, deployment, account reset, app-data deletion, push, upload, or publication occurred. No new fake-401 behavior was introduced. Existing Core wire fixture skips remain unexecuted by that suite. Actual-device cause and installed-build identity remain unverified. This is a tested local candidate for parent review, not a shipped fix.
