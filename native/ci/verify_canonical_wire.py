"""Actual Go HTTP JSON and native vocabulary writes; zero provider calls."""
from pathlib import Path
import json
import os
import socket
import subprocess
import time
import urllib.request

ROOT = Path(__file__).resolve().parents[2]


def main():
    root = ROOT / '.build/native-canonical/go-wire'
    root.mkdir(parents=True, exist_ok=True)
    with socket.socket() as probe:
        probe.settimeout(.3)
        if probe.connect_ex(('127.0.0.1', 18881)) == 0:
            raise SystemExit('Fixture port has an active listener; refusing to steal it')
    overlay = root / 'overlay.json'
    overlay.write_text(json.dumps({'Replace': {str(ROOT / 'server/native_canonical_wire_fixture_test.go'): str(ROOT / 'native/ci/canonical_wire_fixture_test.go')}}))
    env = dict(os.environ, KM_CANONICAL_WIRE_DIR=str(root), KM_CANONICAL_UI_FIXTURE='1', KM_CANONICAL_LIVE_URL='http://127.0.0.1:18881', TMPDIR=str(root))
    with (root / 'go-live.log').open('w+') as log:
        server = subprocess.Popen(['go', 'test', '-overlay', str(overlay), '-run', '^TestNativeCanonicalWireFixture$', '-count=1', '-timeout', '15m', '-v', '.'], cwd=ROOT / 'server', env=env, stdout=log, stderr=subprocess.STDOUT)
        try:
            for _ in range(600):
                if 'CANONICAL_UI_READY' in (root / 'go-live.log').read_text():
                    break
                if server.poll() is not None:
                    raise RuntimeError((root / 'go-live.log').read_text())
                time.sleep(.1)
            else:
                raise RuntimeError('Fixture readiness timeout')
            subprocess.run(['swift', 'test', '--package-path', str(ROOT / 'native/Core'), '--filter', 'CanonicalTranscriptTests'], env=env, check=True)
        finally:
            try:
                urllib.request.urlopen('http://127.0.0.1:18881/_fixture/stop', timeout=5).read()
            finally:
                server.wait(timeout=20)
                print((root / 'go-live.log').read_text())
        if server.returncode:
            raise SystemExit(server.returncode)


if __name__ == '__main__':
    main()
