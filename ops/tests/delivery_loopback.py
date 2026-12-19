"""Opt-in companion to Tinyserve TestProtectedPythonLoopback. Synthetic only."""
import http.client
import json
from pathlib import Path
import shutil
import subprocess
import sys
from urllib.parse import urlsplit

OPS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(OPS))
import recurring_host as host

# Replace only the system-facing dispatch in the disposable embedded build.
# Neither an environment override nor a test mode exists in the installed code.
DISPATCH = """
def dispatch(x):
    path = Path(__file__).parent / 'ledger.json'
    def execute(request, head, arm):
        arm('synthetic')
        if not (path.parent / 'busy').exists():
            (path.parent / 'busy').touch()
            raise fh.Busy()
        return dict(publication=request, source_sha=request['source_sha'], generation='loopback')
    return queue(path, x, lambda *_: None, execute)
"""


def prepare(root):
    ops = root / 'ops'
    ops.mkdir()
    (root / 'server').mkdir()
    shutil.copyfile(OPS.parent/'server/Dockerfile', root/'server/Dockerfile')
    for name in ('recurring_launcher.go', 'forward_host.py', 'forward_cutover.py',
                 'tinyserve_deploy.py', 'keinemagie_lifecycle.py'):
        shutil.copyfile(OPS/name, ops/name)
    source = (OPS/'recurring_host.py').read_text()
    start = source.index('def dispatch(x):')
    end = source.index("if __name__=='__main__':", start)
    (ops/'recurring_host.py').write_text(source[:start] + DISPATCH + source[end:])
    host.l.save(ops/'ledger.json', dict(head=dict(source_sha='0'*40), armed=None, pending=None))
    subprocess.run(['go', 'build', '-trimpath', '-ldflags', f"-X 'main.installDir={ops}'",
                    '-o', root/'launcher', 'recurring_launcher.go'], cwd=ops, check=True)


def exercise(root, url, token, raw):
    target = urlsplit(url)
    assert target.hostname == '127.0.0.1'
    expected = json.loads(raw)
    seen = []
    def request(method, domain, path, headers, body):
        if method == 'POST':
            assert domain == 'api.tinyserve.org' and json.loads(body) == expected
            assert headers['Authorization'] == 'Bearer ' + token
        else:
            assert method == 'GET' and domain == 'keinemagie.tinyserve.org' and not headers
        conn = http.client.HTTPConnection('127.0.0.1', target.port, timeout=60)
        try:
            conn.request(method, path, body=body, headers=headers)
            response = conn.getresponse()
            seen.append((path, response.status))
            return response.status, response.read()
        finally:
            conn.close()
    generation = host.ci.deliver(host.receipt(expected), token, request)
    assert generation == host.sha(b'loopback')
    route = host.ci.SUBMIT
    assert seen[0] == (route, 202) and seen[1] == (route+'/status', 202), seen
    assert all(p == route+'/status' for p, _ in seen[1:-2]), seen
    assert seen[-3:] == [(route+'/status', 200), ('/health', 200), ('/v1/history', 401)], seen
    ledger = json.loads((root/'ops/ledger.json').read_bytes())
    assert ledger['head']['publication'] == expected and ledger['armed'] is ledger['pending'] is None


if __name__ == '__main__':
    root = Path(sys.argv[1]).resolve()
    if len(sys.argv) == 2:
        prepare(root)
    else:
        exercise(root, *sys.argv[2:])
