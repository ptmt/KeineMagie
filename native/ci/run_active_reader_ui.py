"""Exclusive Release acceptance for the combined synthetic reader/player fixture.

Uses only the supplied persistent simulators, real Go HTTP and actual XCTest.
All writable build/cache/fixture/result paths stay in this checkout's scratch.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import signal
import socket
import subprocess
import time
import urllib.request

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / 'evidence/native-active-player'
DEVICES = {'iphone': '93E1113F-6736-4CCB-827D-0E2F1C3876EA', 'se': '56A70197-59DE-4410-9E76-25272244E9C8'}
p = argparse.ArgumentParser()
p.add_argument('--device', choices=DEVICES, required=True)
p.add_argument('--label', required=True)
p.add_argument('--theme', choices=['light', 'dark'], default='light')
p.add_argument('--test', action='append')
a = p.parse_args()
cell = OUT / a.label
cell.mkdir(parents=True, exist_ok=False)
for folder in ['tmp', 'cache/go', 'cache/clang', 'cache/swift', 'current-fixture']:
    (OUT / folder).mkdir(parents=True, exist_ok=True)
env = dict(os.environ, TMPDIR=str(OUT/'tmp'), GOCACHE=str(OUT/'cache/go'), CLANG_MODULE_CACHE_PATH=str(OUT/'cache/clang'), SWIFTPM_MODULECACHE_OVERRIDE=str(OUT/'cache/swift'))
uid = DEVICES[a.device]

def run(cmd, **kwargs):
    return subprocess.run(cmd, check=True, text=True, env=env, **kwargs)

def output(cmd):
    return subprocess.check_output(cmd, text=True, env=env)

def inventory():
    return json.loads(output(['xcrun', 'simctl', 'list', 'devices', '--json']))

state = inventory()
(cell/'devices-before.json').write_text(json.dumps(state, indent=2))
all_devices = [d for group in state['devices'].values() for d in group]
if any(d['state'] == 'Booted' for d in all_devices):
    raise SystemExit('Exclusive simulator slot occupied; no other device will be stopped')
selected = next(d for d in all_devices if d['udid'] == uid)
if not selected['isAvailable']:
    raise SystemExit('Supplied simulator unavailable')
with (cell/'disk.txt').open('w') as log:
    run(['df', '-h', str(ROOT)], stdout=log)
    run(['du', '-sk', str(OUT), str(Path.home()/'Library/Developer/CoreSimulator'), selected['dataPath']], stdout=log)
if os.statvfs(ROOT).f_bavail * os.statvfs(ROOT).f_frsize < 6*1024**3:
    raise SystemExit('Insufficient disk for a heavy run')
with socket.socket() as probe:
    if probe.connect_ex(('127.0.0.1', 8799)) == 0:
        raise SystemExit('Fixture port occupied; refusing to reuse or stop it')
manifest = {str(f.relative_to(ROOT)): hashlib.sha256(f.read_bytes()).hexdigest()
            for folder in ['native/App', 'native/Core/Sources', 'native/UITests', 'native/ci']
            for f in (ROOT/folder).rglob('*') if f.is_file() and '__pycache__' not in str(f)}
(cell/'source.json').write_text(json.dumps(manifest, indent=2))
(cell/'toolchain.txt').write_text(output(['xcodebuild', '-version']) + output(['xcrun', '--sdk', 'iphonesimulator', '--show-sdk-version']))
config = OUT/'current-fixture'
# Retain the previous batch's synthetic state; never overwrite another run's history.
for name in ['fixture.json', 'done']:
    (config/name).unlink(missing_ok=True)
overlay = cell/'overlay.json'
overlay.write_text(json.dumps({'Replace': {str(ROOT/'server/dictation_native_integration_fixture_test.go'): str(ROOT/'native/ci/active_reader_fixture_test.go')}}))
fixture = None
booted = False
previous = None
try:
    with (cell/'generate.log').open('w') as log:
        run(['xcodegen', 'generate', '--spec', str(ROOT/'native/project.yml')], cwd=ROOT/'native', stdout=log, stderr=subprocess.STDOUT)
    fixture = subprocess.Popen(['go', 'test', '-overlay', str(overlay), '-run', '^TestNativeActiveReaderFixture$', '-count=1', '-timeout', '45m', '-v', '.'], cwd=ROOT/'server', env=dict(env, DICTATION_NATIVE_INTEGRATION=str(config), DICTATION_NATIVE_INTEGRATION_ADDR='127.0.0.1:8799'), stdout=(cell/'fixture.log').open('w'), stderr=subprocess.STDOUT, start_new_session=True)
    for _ in range(2400):
        if (config/'fixture.json').exists():
            break
        if fixture.poll() is not None:
            raise RuntimeError('Fixture startup failed; inspect retained log')
        time.sleep(.1)
    else:
        raise RuntimeError('Fixture startup timeout')
    (cell/'fixture.json').write_bytes((config/'fixture.json').read_bytes())
    info = json.loads((config/'fixture.json').read_text())
    preflight = {}
    for family in ['legacy', 'canonical']:
        control = json.loads(urllib.request.urlopen('http://127.0.0.1:8799/_fixture/'+family, timeout=10).read())
        request = urllib.request.Request('http://127.0.0.1:8799/v1/podcasts', headers={'Authorization': 'Bearer '+info['native']})
        library = json.loads(urllib.request.urlopen(request, timeout=10).read())
        job = library['items'][0]
        # Library summaries can omit segments; inspect the actual detail DTO too.
        request = urllib.request.Request('http://127.0.0.1:8799/v1/podcasts/'+job['id'], headers={'Authorization': 'Bearer '+info['native']})
        job = json.loads(urllib.request.urlopen(request, timeout=10).read())
        assert len(job['segments']) == 120
        assert bool(job.get('source_version')) == (family == 'canonical')
        assert control['owner'] == info['owner']
        preflight[family] = {'owner_matches': True, 'sentences': len(job['segments']), 'source_version': job.get('source_version', '')}
    (cell/'preflight.json').write_text(json.dumps(preflight, indent=2))
    run(['xcrun', 'simctl', 'boot', uid]); booted = True
    run(['xcrun', 'simctl', 'bootstatus', uid, '-b'], stdout=(cell/'boot.log').open('w'))
    previous = output(['xcrun', 'simctl', 'ui', uid, 'appearance']).strip()
    run(['xcrun', 'simctl', 'ui', uid, 'appearance', a.theme])
    cmd = ['xcodebuild', '-quiet', '-project', str(ROOT/'native/KeineMagie.xcodeproj'), '-scheme', 'KeineMagie', '-configuration', 'Release', '-sdk', 'iphonesimulator27.2', '-destination', 'platform=iOS Simulator,id='+uid, '-parallel-testing-enabled', 'NO', '-test-timeouts-enabled', 'YES', '-default-test-execution-time-allowance', '600', '-maximum-test-execution-time-allowance', '600', '-maximum-concurrent-test-simulator-destinations', '1', '-derivedDataPath', str(OUT/'DerivedData'), '-resultBundlePath', str(OUT/(a.label+'.xcresult'))]
    cmd += ['-only-testing:KeineMagieUITests/'+t for t in (a.test or ['ActiveReaderPlayerUITests'])]
    cmd += ['CODE_SIGN_IDENTITY=-', 'CODE_SIGNING_ALLOWED=YES', 'test']
    (cell/'command.json').write_text(json.dumps(cmd, indent=2))
    with (cell/'xcode.log').open('w') as log:
        status = subprocess.run(cmd, cwd=ROOT, env=env, stdout=log, stderr=subprocess.STDOUT).returncode
    (cell/'exit.json').write_text(json.dumps({'xcode': status}))
    result = OUT/(a.label+'.xcresult')
    if result.exists():
        with (cell/'summary.json').open('w') as log:
            run(['xcrun', 'xcresulttool', 'get', 'test-results', 'summary', '--path', str(result), '--format', 'json'], stdout=log)
        run(['xcrun', 'xcresulttool', 'export', 'attachments', '--path', str(result), '--output-path', str(cell/'attachments')], stdout=(cell/'export.log').open('w'))
    final_state = json.loads(urllib.request.urlopen('http://127.0.0.1:8799/_fixture/state', timeout=10).read())
    (cell/'handler-state.json').write_text(json.dumps(final_state, indent=2))
    if final_state['provider_calls'] != 0:
        raise RuntimeError('Provider-call invariant failed')
    if status:
        raise SystemExit(status)
    summary = json.loads((cell/'summary.json').read_text())
    if summary['failedTests'] or summary['skippedTests'] or summary['passedTests'] != (len(a.test) if a.test else 4):
        raise RuntimeError('Nonzero actual test results without failures/skips required')
finally:
    if fixture:
        (config/'done').touch()
        try:
            fixture_status = fixture.wait(timeout=20)
        except subprocess.TimeoutExpired:
            os.killpg(fixture.pid, signal.SIGTERM); fixture_status = fixture.wait(timeout=10)
        (cell/'fixture-exit.json').write_text(json.dumps({'exit': fixture_status}))
    if booted:
        if previous:
            run(['xcrun', 'simctl', 'ui', uid, 'appearance', previous])
        run(['xcrun', 'simctl', 'shutdown', uid])
    (cell/'devices-after.json').write_text(json.dumps(inventory(), indent=2))

if fixture_status != 0 or '--- PASS: TestNativeActiveReaderFixture' not in (cell/'fixture.log').read_text():
    raise SystemExit('Actual Go fixture failed; inspect retained log')
