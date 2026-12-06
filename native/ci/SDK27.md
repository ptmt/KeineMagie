# SDK 27 CI verification

Scope: `.github/workflows/ios-testflight.yml` and `native/ci` only, based on
`8be4978f7f5df5b6bfc4ae786ac618321ae63240`. Preserve the application's existing
iOS 17.0 runtime deployment minimum, target-only `KM_CI_*` signing overrides,
resource bundle exemptions, entitlements, profile validation and both profile
installation paths, secret masking, and trap/always cleanup.

## Runner and policy evidence (2026-12-06)

The supplied verified actions/runner-images main revision is
`237b61eac51a84fe74d93db2fa0b93a812d3803d`:
[runner README](https://github.com/actions/runner-images/blob/237b61eac51a84fe74d93db2fa0b93a812d3803d/README.md).
Its label is `xcode-27`, not `macos-27`; the supplied inventory identifies arm64,
macOS 27.0.1, image `20261123.0387.2`, stable `/Applications/Xcode_27.2.app`,
Xcode build `27B52`, and iPhoneOS SDK 27.2. The README reference was independently
reachable through the GitHub API (blob `a69cab6b34307d373b1aedeb5a60891dd18f2bdf`).
Hosted validation must establish the actual selected tools, rather than treating
this inventory as proof of the build environment.

[Apple's official upcoming requirements](https://developer.apple.com/support/upcoming-requirements/)
was checked on 2026-12-06 and still lists the April 28, 2026 Xcode/SDK 26 requirement.
The separate official [App Store submission page](https://developer.apple.com/app-store/submitting/)
and [release announcement](https://developer.apple.com/news/?id=k1mtkt1k) were then
checked directly: both confirm iOS/iPadOS SDK 27 or later starting April 2027.
The submission page also requires targeting iOS 15 or later; our unchanged iOS
17.0 runtime minimum already satisfies it. No exact April day is stated there.

Local read-only inspection: `/Applications/Xcode.app/Contents/Developer`,
`Xcode 27.2`, build `27B52`. Local `xcrun altool --help` exits 1 because
`Defaults.properties` is missing. This is not hosted uploader evidence.
The workflow saves the selected hosted tool's complete public help in
`sdk27-validation/altool-help.txt`. Unknown, incomplete, or ambiguous help fails
closed before any signing or Apple operations. No profile contents are saved.

## Behavior

Both jobs pin `xcode-27` and
`DEVELOPER_DIR=/Applications/Xcode_27.2.app/Contents/Developer`.
`sdk27.py toolchain` checks actual `xcodebuild -version` and
`xcrun --sdk iphoneos --show-sdk-version`, requiring both >=27. It captures
`xcrun altool --help` and recognizes only supported complete uploader shapes.
There is no unknown-help fallback to Xcode 26 flags.

Validation keeps the Go prerequisite and all real Go-to-Swift wire tests,
Swift core tests and the application metadata check. The original hosted unsigned
simulator compilation gate remains (`generic/platform=iOS Simulator` does not boot
a simulator). An additional unsigned device build uses `generic/platform=iOS`
with `CODE_SIGNING_ALLOWED=NO`. No local simulator is touched. The actual built
app must report `DTSDKName=iphoneos27...` or
later and `DTXcode>=2700`.

The manual signed job and the shell script both require GitHub Actions main
and `workflow_dispatch`. Exactly one mode is allowed:

- `publish=''`, `signed_verify=true`: archive and export only; no ASC credentials
  are required or decoded, and no Apple validation/upload calls run.
- `publish=UPLOAD`, `signed_verify=false`: archive/export then explicit Apple
  validation/upload using the selected tool's recognized syntax.

All other script combinations fail before checking secrets or changing signing
resources. Unsigned candidate validation uses `publish=''`, `signed_verify=false`;
the main-only signing job is skipped. `signed_verify` defaults to false.

After archive, the actual `Products/Applications/KeineMagie.app/Info.plist` is
checked before export. Only `DTSDKName`, `DTXcode`, `DTXcodeBuild`, bundle ID,
marketing/build version and runtime minimum are emitted to the public JSON
receipt. No entire application/profile plist is printed. The workflow retains
public tool help and JSON receipts, never signing resources or the IPA.

## TDD and local checks

First added only `test_workflow_enforces_sdk27_before_builds` and ran it against
the unchanged base workflow:

```text
python3 -m unittest discover -s native/ci -p test_sdk27.py -v
FAIL: test_workflow_enforces_sdk27_before_builds
AssertionError: 0 != 2
Ran 1 test; FAILED (failures=1)
```

This RED log is `/Users/tinyserve/.hermes/cache/scratch/km-sdk27-red.log`. The implementation then made the SDK
policy regression GREEN. Further tests cover old/malformed selected versions,
actual app metadata and receipt allowlisting, unknown/partial/ambiguous uploader
help, dispatch guards, and the real shell's synthetic archive/export/cleanup
without ASC credentials or Apple calls.

Required checks:

```sh
python3 -m unittest discover -s native/ci -v
bash -n native/ci/testflight.sh native/ci/cleanup.sh
shellcheck native/ci/testflight.sh native/ci/cleanup.sh
# Installed actionlint's label catalog predates xcode-27:
printf 'self-hosted-runner:\n  labels:\n    - xcode-27\n' > /Users/tinyserve/.hermes/cache/scratch/km-sdk27-actionlint.yaml
actionlint -config-file /Users/tinyserve/.hermes/cache/scratch/km-sdk27-actionlint.yaml .github/workflows/ios-testflight.yml
git diff --check
```

Actionlint parses/checks YAML and workflow expressions, with only the supplied
runner label added to its temporary local catalog. No repository-wide linter
configuration changes are needed. Shell syntax, ShellCheck and configured
Actionlint passed. The first sandboxed full suite failed on existing compiler
cache/scratch permissions; rerunning with required cache/scratch access passed
96 tests in 31.978s (one expected built-app check skipped without
`KM_BUILT_APP_PLIST`). The final suite including the synthetic shell regression
and remote run evidence are recorded in the separate scratch receipt
`/Users/tinyserve/.hermes/cache/scratch/km-sdk27-receipt.md`, avoiding a self-referential commit SHA in this file.

Before committing, inspected `.github/workflows/server-docker.yml`: it only
triggers on main pushes or PR paths under server/ops/web and its own workflow.
This candidate branch push touches none of those paths, and no PR is created.
No backend operation, simulator operation, Apple upload, or main push is part
of this verification. A separate independent post-push reviewer follows.

First hosted unsigned run:
[47635477116](https://github.com/ptmt/KeineMagie/actions/runs/47635477116),
commit `23972c44ccd53d69060bcbfb9cd6b53a071fb70e`, confirmed image
`xcode-27-arm64` / `20261123.0387.2` on macOS 27.0.1. The toolchain gate
failed closed on mixed modern/legacy flag mentions; signing was skipped.
Its public `sdk27-validation` artifact contains altool 27.10.4 (2.2) help.
The supported upload and validate commands use positional files with
`--api-key`/`--api-issuer`; camelCase options also occur under `--generate-jwt`.
A new regression using relevant hosted-help excerpts first reproduced the
failure (RED), then passed after matching each upload/validation command's
signature rather than treating unrelated option mentions as supported syntax.
The parser still rejects unknown and genuinely ambiguous command shapes.
Full downloaded help: `/Users/tinyserve/.hermes/cache/scratch/km-sdk27-hosted-first/altool-help.txt`;
regression RED: `/Users/tinyserve/.hermes/cache/scratch/km-sdk27-hosted-regression-red.log`.

Hosted run `47635780008` on `15daea7f01cb8a665c1a3eafbd690c1bd25fb8bf`
passed full discovery (98 tests), Swift core tests, unsigned device build and
actual metadata verification: `iphoneos27.2`, `DTXcode=2720`, `DTXcodeBuild=27B52`,
`MinimumOSVersion=17.0`. Signing was skipped. This is not signed archive proof.

A follow-up preservation test failed because the first candidate replaced the
existing unsigned simulator compile gate. Restoring that gate alongside the new
device build made it pass; final local full discovery passed 99 tests (one
expected built-app skip) and all 145 nested lifecycle tests. Bash syntax,
ShellCheck and Actionlint with the verified runner-label catalog passed again.
The local simulator prohibition applies to device operations, not the existing
hosted generic simulator compilation. No local simulator was booted or modified.

## Final reviewed main verification (2026-12-06)

Independent post-push read-only Codex review explicitly APPROVED
`1968dd56aabe2bcac25cbd53d428587943ada5f6` against the stated main base.
[Candidate validation 47636462710](https://github.com/ptmt/KeineMagie/actions/runs/47636462710)
then passed all gates, including the preserved simulator compilation. The exact
reviewed SHA was fast-forwarded to main after a fresh remote-base check.

[Main signed verification 47637253667](https://github.com/ptmt/KeineMagie/actions/runs/47637253667)
completed successfully on that same SHA, dispatched with `publish=''` and
`signed_verify=true`:

- Validation job `146043353020`: full native discovery, real Go/Swift wire tests,
  Swift core tests, unsigned simulator/device builds and effective app checks passed.
- Signing job `146045982351`: actual app CodeSign, `ARCHIVE SUCCEEDED`,
  `EXPORT SUCCEEDED`, and both cleanup mechanisms succeeded.
- The `sdk27-signed` artifact's actual archive receipt reports bundle
  `de.keinemagie.app`, marketing `1.0`, build `2933.70.32`,
  `DTSDKName=iphoneos27.2`, `DTXcode=2720`, `DTXcodeBuild=27B52`, and
  `MinimumOSVersion=17.0`. Toolchain receipt identifies Xcode 27.2 / build 27B52
  with iPhoneOS SDK 27.2 and recognized modern uploader syntax.
- The final script marker states `Signed archive and export verified; no Apple calls requested.`
  No Apple validation/upload was performed. This build was not published.
- Redundant automatic push validation `47637252698` was deliberately cancelled
  before signing (push cannot sign); the signed-verification run repeated its
  entire validation stage successfully. No other worker's run was cancelled.

The initial parser failure is retained above rather than presented as a pass.
The remaining Node 20 action-runtime deprecation annotation is nonblocking and
unrelated to the SDK warning; action revisions were intentionally left unchanged.
Previously uploaded build `2932.86.23` retains its existing Apple warning: changing
CI cannot retroactively replace it. A future explicitly authorized upload is
still needed to publish a new SDK 27 build. This receipt is documentation-only;
its follow-up commit does not change the verified native/workflow source.
