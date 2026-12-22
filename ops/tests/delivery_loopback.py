"""Opt-in companion to Tinyserve TestProtectedPythonLoopback. Synthetic only."""
import http.client
import re
import time
import json
import io
import os
import zipfile
from contextlib import redirect_stdout
from unittest.mock import patch
from pathlib import Path
import shutil
import subprocess
import sys
from urllib.parse import urlsplit

OPS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(OPS))
import recurring_host as host
from tinyserve_deploy import require, strict_json, IMAGE_RE, SUBMIT


# Legacy protected receiver fixture only; not part of Actions delivery.
def protected_request(receipt, token, request):
    require(re.fullmatch(r'[!-~]{32,}', token), 'missing or malformed deploy token')
    require(re.fullmatch(IMAGE_RE, receipt['image']), 'immutable image')
    payload = dict(receipt, protocol='managedCompose-v2', service='keinemagie')
    headers = {'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json'}
    body = json.dumps(payload).encode()
    deadline = time.monotonic() + 960
    result = {}
    for poll in range(91):
        path = SUBMIT + '/status' if poll else SUBMIT
        status, raw = request('POST', 'api.tinyserve.org', path, headers, body)
        require(status != 403, 'Tinyserve denied protected deployment (check managedCompose guard)')
        require(status in (200, 202), f'unverified webhook HTTP {status}')
        result = strict_json(raw)
        require(isinstance(result, dict), 'invalid response')
        if status == 200:
            break
        state = result.get('state')
        require(state in ('queued', 'running', 'busy') and result == dict(payload, state=state)
                and type(result['run_attempt']) is int and type(result['run_id']) is int,
                'invalid pending receipt')
        require(poll < 90 and time.monotonic() + 10 < deadline, 'still pending; inspect host ledger')
        time.sleep(10)
    generation = result.pop('generation_sha256', '')
    require(re.fullmatch('[a-f0-9]{64}', generation) and result == dict(payload, state='verified')
            and type(result['run_attempt']) is int and type(result['run_id']) is int,
            'missing exact deployment readback')
    for path, expected in (('/health', 200), ('/v1/history', 401)):
        status, raw = request('GET', 'keinemagie.tinyserve.org', path, {}, None)
        require(status == expected and (expected == 401 or strict_json(raw).get('status') == 'ok'),
                'public health/auth readback failed')
    return generation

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
    # Exercise the workflow_run entrypoint, including archive and attempt
    # checks. Substitute only GitHub/Git data and loopback transport.
    ci = host.ci
    sha = expected['source_sha']
    before = 'f'*40
    title = 'Server from ' + before
    repo = dict(full_name=ci.REPO)
    run = dict(id=expected['run_id'], run_attempt=expected['run_attempt'], head_sha=sha,
               workflow_id=230136481, path=ci.WORKFLOW_PATH, event='push', head_branch='main',
               status='completed', conclusion='success', head_repository=repo, repository=repo,
               name=title, display_title=title)
    event = root/'workflow_run.json'
    event.write_bytes(host.compact(dict(action='completed', workflow_run=run)))
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, 'w') as archive:
        archive.writestr('image-receipt.json', host.compact(host.receipt(expected)))
    data = buf.getvalue()
    item = dict(id=7, name='server-image-receipt', size_in_bytes=len(data),
                digest='sha256:'+host.sha(data), expired=False)
    endpoint = '/actions/runs/'+str(run['id'])
    github = {endpoint: host.compact(run), '/actions/artifacts/7/zip': data,
              endpoint+'/artifacts?name=server-image-receipt&per_page=100':
                  host.compact(dict(total_count=1, artifacts=[item])),
              '/'+ci.SERVER_WORKFLOW_API: host.compact(dict(id=230136481, name=ci.WORKFLOW, path=ci.WORKFLOW_PATH)),
              '/git/ref/heads/main': host.compact(dict(object=dict(sha=sha)))}
    def git(*args):
        if args == ('rev-parse', 'HEAD'):
            return sha.encode()
        assert args[0] in ('merge-base', 'diff')
        return b'server/static.go\0' if before in args else b''
    output = io.StringIO()
    generations = []
    with patch.dict(os.environ, GITHUB_EVENT_NAME='workflow_run', GITHUB_EVENT_PATH=str(event),
                    TINYSERVE_DEPLOY_TOKEN=token, KM_FIRST_SOURCE=before), patch.object(sys, 'argv', ['ci', 'deploy']), \
            patch.object(ci, 'promote'), patch.object(ci, 'git', git), patch.object(ci, 'github_bytes', github.__getitem__), \
            patch.object(ci, 'deliver', lambda receipt, secret: generations.append(protected_request(receipt, secret, request))), \
            redirect_stdout(output):
        ci.main()
    assert output.getvalue().split() == ['Verified', sha, expected['image']]
    assert generations == [host.sha(b'loopback')]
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
