"""SDK policy regressions; no signing credentials or simulator operations."""
from pathlib import Path
import unittest

CI = Path(__file__).resolve().parent


class SDK27WorkflowTests(unittest.TestCase):
    def test_workflow_enforces_sdk27_before_builds(self):
        workflow = (CI.parents[1] / '.github/workflows/ios-testflight.yml').read_text()
        self.assertEqual(workflow.count('runs-on: xcode-27'), 2)
        self.assertEqual(workflow.count('DEVELOPER_DIR: /Applications/Xcode_27.2.app/Contents/Developer'), 2)
        self.assertIn('python3 native/ci/sdk27.py toolchain', workflow)

    def test_existing_hosted_simulator_compile_gate_is_preserved(self):
        workflow = (CI.parents[1] / '.github/workflows/ios-testflight.yml').read_text()
        self.assertIn("-destination 'generic/platform=iOS Simulator'", workflow)
        self.assertIn('- name: Unsigned simulator build', workflow)


class SDKPolicyTests(unittest.TestCase):
    def test_selected_tools_reject_old_missing_and_malformed_versions(self):
        import sdk27
        self.assertEqual(sdk27.tool_versions('Xcode 27.2\nBuild version 27B52\n', '27.2\n'),
                         {'xcode': '27.2', 'xcode_build': '27B52', 'iphoneos_sdk': '27.2'})
        for xcode, sdk in [('26.6', '27.2'), ('27.2', '26.4'), ('27.2', ''),
                           ('27.2', '27beta'), ('bogus', '27.2')]:
            with self.subTest(xcode=xcode, sdk=sdk), self.assertRaises(ValueError):
                sdk27.tool_versions(f'Xcode {xcode}\nBuild version 27B52\n', sdk)

    def test_actual_application_receipt_is_allowlisted_and_keeps_runtime_minimum(self):
        import sdk27
        metadata = {'DTSDKName': 'iphoneos27.2', 'DTXcode': '2720',
                    'MinimumOSVersion': '18.0', 'CFBundleVersion': '1.2.3',
                    'PrivateSentinel': 'NEVER_PRINT'}
        self.assertEqual(sdk27.application_metadata(metadata),
                         {k: v for k, v in metadata.items() if k != 'PrivateSentinel'})
        for key, value in [('DTSDKName', 'iphoneos26.6'), ('DTSDKName', 'iphonesimulator27.2'),
                           ('DTSDKName', None), ('DTXcode', '2660'), ('DTXcode', None),
                           ('DTXcode', '27.2'), ('CFBundleVersion', 'bad\nvalue')]:
            with self.subTest(key=key, value=value), self.assertRaises(ValueError):
                sdk27.application_metadata(dict(metadata, **{key: value}))

    def test_unknown_partial_and_ambiguous_altool_help_fail_closed(self):
        import sdk27
        legacy = ('altool --validate-app -f <file> -t <platform> --apiKey <key> --apiIssuer <id>\n'
                  'altool --upload-app -f <file> -t <platform> --apiKey <key> --apiIssuer <id>')
        modern = '--validate-app <file>\n--upload-package <file>\n--api-key --api-issuer'
        self.assertEqual(sdk27.uploader(legacy), 'legacy')
        self.assertEqual(sdk27.uploader(modern), 'modern')
        for help_text in ('', 'Error: missing Defaults.properties', '--api-key',
                          modern.replace('<file>', ''), legacy.replace('--apiIssuer', ''),
                          modern + '\n' + legacy):
            with self.subTest(help_text=help_text), self.assertRaises(ValueError):
                sdk27.uploader(help_text)

    def test_dispatch_rejects_ambiguous_unconfirmed_and_nonmain_before_secrets(self):
        import os
        import subprocess
        base = dict(os.environ, GITHUB_ACTIONS='true', GITHUB_REF='refs/heads/main',
                    GITHUB_EVENT_NAME='workflow_dispatch')
        for publish, verify in [('', 'false'), ('UPLOAD', 'true'), ('upload', 'false'),
                                ('', '1'), ('NO', 'true')]:
            result = subprocess.run(['bash', str(CI / 'testflight.sh')],
                                    env=dict(base, KM_PUBLISH_CONFIRMATION=publish, KM_SIGNED_VERIFY=verify),
                                    capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('exclusively', result.stderr)
        for ref, event in [('refs/heads/candidate', 'workflow_dispatch'), ('refs/heads/main', 'push')]:
            result = subprocess.run(['bash', str(CI / 'testflight.sh')],
                                    env=dict(base, GITHUB_REF=ref, GITHUB_EVENT_NAME=event,
                                             KM_PUBLISH_CONFIRMATION='', KM_SIGNED_VERIFY='true'),
                                    capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertNotIn('parameter', result.stderr)

    def test_verify_mode_does_not_require_asc_and_returns_before_apple_commands(self):
        script = (CI / 'testflight.sh').read_text()
        guard = script.index('if [[ "$mode" == upload ]]; then')
        self.assertGreater(script.index(': "${ASC_PRIVATE_KEY_BASE64:?}"'), guard)
        key_decode = script.index('mkdir "$root/private_keys"')
        self.assertIn('if [[ "$mode" == upload ]]; then', script[:key_decode].split('base64 --decode > "$root/profile.mobileprovision"')[1])
        archive = script.index('xcodebuild "${archive_args[@]}" archive')
        receipt = script.index('sdk27.py" application', archive)
        export = script.index('xcodebuild -exportArchive', receipt)
        verify_exit = script.index('if [[ "$mode" == verify ]]; then', export)
        apple = script.index('xcrun altool --validate-app', verify_exit)
        self.assertIn('exit 0', script[verify_exit:apple])
        workflow = (CI.parents[1] / '.github/workflows/ios-testflight.yml').read_text()
        for key in ('ASC_KEY_ID', 'ASC_ISSUER_ID', 'ASC_PRIVATE_KEY_BASE64'):
            self.assertIn("inputs.publish == 'UPLOAD' && secrets." + key + " || ''", workflow)

    def test_signed_verify_runs_archive_export_receipt_cleanup_without_asc_or_apple(self):
        """Exercise the real shell with synthetic tools; never touch a real keychain."""
        import os
        import plistlib
        import subprocess
        import sys
        import tempfile
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            tools = root / 'bin'
            tools.mkdir()
            shim = tools / 'shim'
            shim.write_text('#!' + sys.executable + '\n' + r'''
import json, os, pathlib, plistlib, sys
name = pathlib.Path(sys.argv[0]).name
args = sys.argv[1:]
with open(os.environ['CALL_LOG'], 'a') as log:
    log.write(json.dumps([name] + args) + '\n')
if name == 'python3':
    if args and args[0].endswith('/signing_config.py'):
        if args[1] == '--build-number':
            print('1.2.3')
        elif not args[1].startswith('--'):
            root = pathlib.Path(args[1])
            for key, value in {'profile-uuid': 'SYNTHETIC', 'profile-name': 'Fixture',
                               'certificate-sha1': 'A' * 40, 'ExportOptions.plist': ''}.items():
                (root / key).write_text(value)
        sys.exit(0)
    os.execv(sys.executable, [sys.executable] + args)
elif name == 'xcrun':
    if args == ['--sdk', 'iphoneos', '--show-sdk-version']:
        print('27.2')
    elif args == ['altool', '--help']:
        print('--validate-app <file>\n--upload-package <file>\n--api-key --api-issuer')
    else:
        sys.exit('Unexpected xcrun / Apple call')
elif name == 'xcodebuild':
    if args == ['-version']:
        print('Xcode 27.2\nBuild version 27B52')
    elif args[-1] == 'archive':
        app = pathlib.Path(args[args.index('-archivePath') + 1]) / 'Products/Applications/KeineMagie.app'
        app.mkdir(parents=True)
        (app / 'Info.plist').write_bytes(plistlib.dumps({'DTSDKName': 'iphoneos27.2',
              'DTXcode': '2720', 'CFBundleVersion': '1.2.3', 'MinimumOSVersion': '18.0'}))
    elif '-exportArchive' in args:
        export = pathlib.Path(args[args.index('-exportPath') + 1])
        export.mkdir()
        (export / 'Fixture.ipa').touch()
    elif '-showBuildSettings' in args:
        print('[]')
    else:
        sys.exit('Unexpected build command')
elif name == 'security':
    if args[:1] == ['find-identity']:
        print('A' * 40)
    elif args[:1] == ['list-keychains'] and '-s' not in args:
        print('"/synthetic/login.keychain-db"')
elif name == 'openssl':
    if '-out' in args:
        pathlib.Path(args[args.index('-out') + 1]).write_text('-----BEGIN CERTIFICATE-----\nfixture')
    elif '-subject' in args:
        print('subject=CN=Synthetic')
    elif args[:1] == ['rand']:
        print('ephemeral-test-password')
''')
            shim.chmod(0o700)
            for name in ('python3', 'xcodebuild', 'xcrun', 'security', 'openssl'):
                (tools / name).symlink_to(shim)
            env = {k: v for k, v in os.environ.items() if not k.startswith('ASC_')}
            env.update(PATH=str(tools) + ':' + os.environ['PATH'], CALL_LOG=str(root / 'calls'),
                       HOME=str(root / 'home'), RUNNER_TEMP=str(root), GITHUB_ENV=str(root / 'env'),
                       GITHUB_ACTIONS='true', GITHUB_REF='refs/heads/main',
                       GITHUB_EVENT_NAME='workflow_dispatch', KM_PUBLISH_CONFIRMATION='',
                       KM_SIGNED_VERIFY='true', BUILD_CERTIFICATE_BASE64='Zml4dHVyZQ==',
                       P12_PASSWORD='synthetic', BUILD_PROVISION_PROFILE_BASE64='Zml4dHVyZQ==')
            result = subprocess.run(['bash', str(CI / 'testflight.sh')], env=env,
                                    capture_output=True, text=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn('Signed archive and export verified', result.stdout)
            import json
            calls = [json.loads(line) for line in (root / 'calls').read_text().splitlines()]
            self.assertEqual([call for call in calls if call[:2] == ['xcrun', 'altool']],
                             [['xcrun', 'altool', '--help']])
            self.assertFalse(any('private_keys' in ' '.join(call) for call in calls))
            receipt = json.loads((root / 'sdk27/archive-application.json').read_text())
            self.assertEqual(receipt['DTSDKName'], 'iphoneos27.2')
            self.assertEqual(receipt['MinimumOSVersion'], '18.0')
            self.assertFalse(list(root.glob('km-testflight.*')), 'EXIT trap cleans synthetic signing resources')

    def test_hosted_help_legacy_aliases_do_not_imply_legacy_upload_syntax(self):
        import sdk27
        help_text = (CI / 'fixtures/altool-27-help.txt').read_text()
        self.assertEqual(sdk27.uploader(help_text), 'modern')
