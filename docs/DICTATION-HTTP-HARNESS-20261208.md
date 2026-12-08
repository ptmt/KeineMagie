# Dictation optional HTTP harness — local repair, 8 December 2026

## Publication integration checkpoint

The sections below preserve the original nightly receipt; their local-only status and next-gate statements describe that earlier checkpoint, not a later publication verdict.

The candidate was cherry-picked without executable changes onto fresh main `57c9eddfccf94d16c7b1dd8cdbac975ca7d48ab0` in isolated branch `candidate/dictation-http-publish-20261208`. The integration adds only this document and the HTTP test delta; the intervening ops activation changes are preserved. Native, server and workflow source trees match the nightly candidate. No production behavior, canonical configuration or deployment is changed.

Fresh integration verification on 8 December 2026:

- Actual opt-in Go HTTP fixture and selected Swift test: one test passed in 9.674 seconds, Swift exit 0 and fixture exit 0. `DICTATION_NATIVE_INTEGRATION` was set to a fresh synthetic fixture directory, so this is not the early-return path.
- Full native CI discovery: 104 Python tests, successful with one expected built-application-metadata skip; included lifecycle harness: 153 Swift Testing tests passed. Optional HTTP early returns in the general harness are not counted as HTTP acceptance.
- Full Swift Core suite was rerun on this integration separately; detailed results retained in the scratch evidence.
- Existing saved two-repeat fixtures and strict lost-ACK identical Stop retry, extra replay, assessment recovery, single check POST and retained draft assertions remain unchanged.
- No simulator, live provider, upload or backend deployment was used. Main push paths trigger native validation only; the Apple job requires explicit manual dispatch. Independent exact-SHA post-push review and subsequent hosted main CI remain publication gates, not outcomes claimed by this checkpoint.

Fresh evidence: `/Users/tinyserve/.hermes/cache/scratch/dictation-publish-evidence-20261208/green/`, `dictation-publish-discovery.log`, and `dictation-publish-core.log`. Bounded fixture orchestrator: `/Users/tinyserve/.hermes/cache/scratch/run-dictation-publish-20261208.py`. The original nightly candidate and RED/GREEN evidence are retained unchanged.

## Scope

Base: `2e132740446101887897eccc36d14d3750afd8cb` (fresh remote main).
Branch: `test/dictation-http-defaults-20261208`.
Worktree: `/Users/tinyserve/.hermes/cache/scratch/keinemagie-dictation-http-20261208`.
Only `native/ci/dictation_integrated_http_harness.swift` changes executable code, and that file is a test. No production defaults, providers, API limits, schemas, UI or stored attempts change. This is locally tested, not published/uploaded/deployed.

## Reproduction and cause

The existing opt-in `nativeManualPlaybackAndHybridUseActualGoHTTP` test was executed unchanged against the actual Go HTTP fixture and production Swift AppModel/transport/playback controller. It failed with **seven issues**, matching the historical report in TESTFLIGHT-20261206-COACH.md. The fixture exited normally with status 0; the Swift test exited 1. This was an assertion failure, not a build or setup failure.

Ranked hypotheses: stale two-repeat harness (predicts third planned playback and premature replay), transport recovery regression (predicts Stop/check recovery failing after correctly completing the plan), timing flake (predicts unstable failures rather than exact counters). The red run shows plays=4, plannedStarted=3, extraRequested=0: the test had completed only two sentence readings and requested extra playback while the third planned reading was still active. The server intentionally defaults new policy-2 records to repeats=3 (`server/dictation.go`, `server/dictation_lifecycle.go`).

Minimal correction: assert the fresh record's repeats=3, complete the third planned sentence reading, expect four plays including the introduction, cursor=4, and assistance counts planned=3/extra=1/completed=4. The explicit extra replay, manual pause, identical lost-Stop retry body, cursor reset, uncertain assessment GET recovery, one check POST, draft retention and expected one transport error assertions remain intact. Existing explicit two-repeat compatibility fixtures remain unchanged.

## Actual verification

- RED: one selected HTTP test, seven issues, Swift exit 1 / fixture exit 0.
- GREEN: one selected HTTP test passed, 9.621 seconds, Swift exit 0 / fixture exit 0.
- GREEN repeat: a second fresh fixture/test run passed, Swift exit 0 / fixture exit 0.
- Full AppModel lifecycle command `python3 native/ci/test_connection_lifecycle.py`: 153 Swift Testing tests, no failures; Python wrapper 1/1 passed. Without opt-in environment, its optional HTTP functions return early; the separate green runs above establish this Dictation HTTP acceptance, not the general count.
- Full `swift test --jobs 2` in `native/Core`: XCTest reports 164 executed, 10 optional skips, 0 failures; Swift Testing 95 passed. Skips are not passes and other optional HTTP bridges were not exercised in this run.
- `git diff --check` passed. Manual scoped diff/security review found no added secrets, dynamic execution, changed network destinations or production code. Independent review not performed in this one-shot cron.
- Existing `DatasetTests.swift:198` unnecessary-await compiler warning appears in RED and GREEN; not introduced by this repair. Output is not warning-free.
- No UI/device/simulator or full backend/web suite run. No claim about physical listening or real provider behavior.

## Reproduce the opt-in test safely

Use `server/dictation_native_integration_fixture_test.go` only with a fresh private scratch directory. Build the Go test executable, run only `^TestDictationNativeIntegrationFixture$`, set `DICTATION_NATIVE_INTEGRATION` to that directory, wait for its private fixture.json, then call `native/ci/test_connection_lifecycle.py`'s `main(scratch_path, 'nativeManualPlaybackAndHybridUseActualGoHTTP')` with the same environment. Finish by creating the fixture's `done` marker and waiting for process exit. Never use live credentials/endpoints or print fixture.json. The Go fixture supplies its own private auth/store and synthetic inference transport; no real providers are called.

Executed bounded orchestrator: `/Users/tinyserve/.hermes/cache/scratch/run-dictation-nightly-20261208.py`.
Private logs: `/Users/tinyserve/.hermes/cache/scratch/dictation-nightly-evidence-20261208/{red,green,green-repeat}/swift.log`, corresponding build/fixture logs, `lifecycle-full.log`, `core-full.log`. Original failures retained. Fixture subprocesses exited; no background child remains.

## Fresh release audit and next gates

Fresh GitHub main and running image OCI revision both equal the base SHA. Container `02327e8b0972`, image `sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1`, started `2026-12-07T13:41:44.240853309Z`; exact server CI47832522224 success. Native upload run47790190802 remains success at `a5d74cb842af1a06c0ae690d61d463611b8b4c1f`; Apple processing/tester availability not checked. No dispatch/push/deploy performed.

Next: review and separately authorize publication of this test-only candidate. Next local pending task remains star PUT-success/coverage GET-failure recovery. Canonical activation, autodeploy installation and paid semantic acceptance retain separate approval gates.

Cleanup: zero files / zero bytes removed. Existing summary-coherence Codex processes 53993/95425 remain in their original checkout. Integration has dirty source and untracked Kribbel files; queue/push checkouts have ignored cache/data. No full preservation proof for deleting those copies was established. Originals, archives, production stores and simulators were not edited.
