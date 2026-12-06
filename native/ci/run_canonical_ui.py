"""Sequential Release acceptance on existing idle iPhone 17 / SE simulators.

Uses one fresh actual-Go fixture lifetime per device. Never creates/clones a
simulator, calls a provider, installs credentials, publishes, or uploads.
"""
from pathlib import Path
import argparse
import json
import os
import socket
import subprocess
import time
import urllib.request

ROOT = Path(__file__).resolve().parents[2]
TYPES = {'com.apple.CoreSimulator.SimDeviceType.iPhone-17',
         'com.apple.CoreSimulator.SimDeviceType.iPhone-SE-3rd-generation'}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--device', action='append', required=True, help='Existing idle simulator UUID; processed sequentially')
    parser.add_argument('--evidence', default='.build/native-canonical/ui')
    parser.add_argument('--additional-test', action='append', default=[], help='Additional existing focused XCTest selector')
    args = parser.parse_args()
    root = (ROOT / args.evidence).resolve()
    allowed = [ROOT / '.build', Path.home() / '.hermes/cache/scratch']
    if not any(root.is_relative_to(path) for path in allowed):
        raise SystemExit('Evidence must remain in this worktree ignored .build or approved scratch')
    devices = json.loads(subprocess.check_output(['xcrun', 'simctl', 'list', 'devices', 'available', '-j']))
    by_id = {d['udid']: d for group in devices['devices'].values() for d in group}
    for identifier in args.device:
        device = by_id.get(identifier, {})
        if device.get('deviceTypeIdentifier') not in TYPES or device.get('state') != 'Shutdown':
            raise SystemExit('Requested device must already exist, match iPhone 17/SE, and be shut down; refusing to steal it')
    for process in ('xcodebuild', 'xctest'):
        check = subprocess.run(['pgrep', '-x', process], capture_output=True)
        if check.returncode != 1:
            raise SystemExit('Process check active or failed for '+process+'; refusing concurrent simulator use')
    root.mkdir(parents=True, exist_ok=True)
    (root / 'devices.json').write_text(json.dumps(devices, indent=2))
    subprocess.run(['xcodegen', 'generate', '--spec', 'native/project.yml'], cwd=ROOT, check=True)
    failures = []
    for identifier in args.device:
        folder = root / identifier
        folder.mkdir(exist_ok=True)
        with socket.socket() as probe:
            probe.settimeout(.3)
            if probe.connect_ex(('127.0.0.1', 18881)) == 0:
                raise SystemExit('Fixture port has an active listener; refusing to steal it')
        overlay = folder / 'overlay.json'
        overlay.write_text(json.dumps({'Replace': {str(ROOT / 'server/native_canonical_wire_fixture_test.go'): str(ROOT / 'native/ci/canonical_wire_fixture_test.go')}}))
        env = dict(os.environ, KM_CANONICAL_WIRE_DIR=str(folder), KM_CANONICAL_UI_FIXTURE='1', TMPDIR=str(folder))
        with (folder / 'go.log').open('w+') as log:
            server = subprocess.Popen(['go', 'test', '-overlay', str(overlay), '-run', '^TestNativeCanonicalWireFixture$', '-count=1', '-timeout', '15m', '-v', '.'], cwd=ROOT/'server', env=env, stdout=log, stderr=subprocess.STDOUT)
            try:
                for _ in range(600):
                    log.flush()
                    if 'CANONICAL_UI_READY' in (folder/'go.log').read_text():
                        break
                    if server.poll() is not None:
                        raise RuntimeError((folder/'go.log').read_text())
                    time.sleep(.1)
                else:
                    raise RuntimeError('Fixture readiness timeout')
                result = folder / 'Release.xcresult'
                with (folder / 'xcode.log').open('w') as output:
                    command = ['xcodebuild', '-project', 'native/KeineMagie.xcodeproj', '-scheme', 'KeineMagie', '-configuration', 'Release', '-destination', 'platform=iOS Simulator,id='+identifier, '-derivedDataPath', str(root/'DerivedData'), '-resultBundlePath', str(result), '-parallel-testing-enabled', 'NO', '-only-testing:KeineMagieUITests/CanonicalTranscriptUITests', 'CODE_SIGNING_ALLOWED=NO', 'ONLY_ACTIVE_ARCH=YES']
                    command += ['-only-testing:'+test for test in args.additional_test]
                    command += ['test']
                    status = subprocess.run(command, cwd=ROOT, stdout=output, stderr=subprocess.STDOUT).returncode
                if status:
                    failures.append(identifier)
                subprocess.run(['xcrun', 'xcresulttool', 'export', 'attachments', '--path', str(result), '--output-path', str(folder/'attachments')], check=True)
            finally:
                try:
                    urllib.request.urlopen('http://127.0.0.1:18881/_fixture/stop', timeout=5).read()
                finally:
                    server.wait(timeout=20)
                    current = json.loads(subprocess.check_output(['xcrun', 'simctl', 'list', 'devices', '-j']))
                    state = next(d['state'] for group in current['devices'].values() for d in group if d['udid'] == identifier)
                    if state != 'Shutdown':
                        subprocess.run(['xcrun', 'simctl', 'shutdown', identifier], check=True)
        if server.returncode:
            failures.append(identifier + ':Go')
    (root/'result.json').write_text(json.dumps({'devices': args.device, 'failures': failures}, indent=2))
    if failures:
        raise SystemExit('Acceptance failed: '+', '.join(failures))


if __name__ == '__main__':
    main()
