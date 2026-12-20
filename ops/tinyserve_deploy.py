"""Send only completed main publications to the protected Tinyserve adapter."""
from http.client import HTTPSConnection
import hashlib
import io
import zipfile
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time

from forward_host import SOURCES
from keinemagie_lifecycle import (require, strict_json, SERVER_WORKFLOW as WORKFLOW,
                                  SERVER_WORKFLOW_PATH as WORKFLOW_PATH, SERVER_WORKFLOW_API,
                                  server_run_base, verify_server_workflow)

ROOT = Path(__file__).resolve().parents[1]
ASSETS = {word for line in (ROOT / 'server/Dockerfile').read_text().splitlines()
          if line.startswith('COPY web/') for word in line.split() if word.startswith('web/')}


def runtime(path):
    return (path in ASSETS or path in ('.dockerignore', 'server/Dockerfile',
                                       'server/Dockerfile.dockerignore', 'server/go.mod', 'server/go.sum')
            or bool(re.fullmatch(r'server/[^/]+\.(go|s|syso)', path) and not path.endswith('_test.go')))


def validation(path):
    return path.startswith(('server/', 'ops/', 'web/')) or path in (
        '.dockerignore', WORKFLOW_PATH, '.github/workflows/server-deploy.yml')


def publication(path):
    # Keep exact-SHA evidence for reviewed lifecycle-only revisions, not webhook authority.
    return runtime(path) or path in SOURCES or path in {
        'ops/recurring_host.py', 'ops/tinyserve_deploy.py', 'ops/policy2_admin.py',
        'ops/policy2_first.py', 'ops/policy2_recovery.py', 'ops/first_host.py',
        'ops/release_admission.py', 'ops/release_window.py',
    }


SUBMIT = '/webhook/deploy/keinemagie'
REPO = 'ptmt/KeineMagie'
SHA_RE = r'[0-9a-f]{40}'
IMAGE_RE = r'ghcr\.io/ptmt/diktat-server@sha256:[0-9a-f]{64}'


def https(method, host, path, headers, body):
    # No redirect following, proxy inheritance, implicit retries or response logging.
    conn = HTTPSConnection(host, timeout=60 if path == SUBMIT else 15)
    try:
        conn.request(method, path, body=body, headers=headers)
        response = conn.getresponse()
        raw = response.read(8193)
        require(len(raw) <= 8192, 'oversize response')
        return response.status, raw
    finally:
        conn.close()


def deliver(receipt, token, request=https):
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


# Adapted from candidate 9488412's identity and exact-attempt verifier.
def verify(event, live, receipt):
    for run in (event, live):
        require(type(run['id']) is int and run['id'] > 0 and type(run['run_attempt']) is int
                and run['run_attempt'] > 0 and re.fullmatch(SHA_RE, run['head_sha']), 'run identity')
        require(all(run[k] == v for k, v in {
            'event': 'push', 'head_branch': 'main',
            'status': 'completed', 'conclusion': 'success'}.items()), 'workflow policy')
        require(run['head_repository']['full_name'] == REPO == run['repository']['full_name'], 'repository')
    base = server_run_base(live)
    require(server_run_base(event) == base, 'publication range changed')
    require(all(event[k] == live[k] for k in ('id', 'run_attempt', 'head_sha')), 'superseded attempt')
    verify_server_workflow(api('/' + SERVER_WORKFLOW_API))
    verify_receipt(live, receipt)
    return base


def verify_receipt(live, receipt):
    require(re.fullmatch(IMAGE_RE, receipt['image']), 'immutable image')
    require(receipt == {'source_sha': live['head_sha'], 'image': receipt['image'],
                        'run_id': live['id'], 'run_attempt': live['run_attempt'],
                        'repository': REPO, 'workflow': WORKFLOW}
            and type(receipt['run_id']) is int and type(receipt['run_attempt']) is int, 'exact attempt receipt')


def git(*args):
    return subprocess.check_output(['git', *args], cwd=ROOT, timeout=30)


def changed(before, after, relevant=runtime):
    require(re.fullmatch(SHA_RE, before) and re.fullmatch(SHA_RE, after), 'invalid range')
    git('merge-base', '--is-ancestor', before, after)
    files = git('diff', '--name-only', '--no-renames', '-z', before, after, '--').split(b'\0')
    return any(relevant(os.fsdecode(path)) for path in files)


def github_bytes(endpoint):
    return subprocess.check_output(['gh', 'api', 'repos/' + REPO + endpoint], timeout=30,
                                   stderr=subprocess.DEVNULL)


def api(endpoint):
    return strict_json(github_bytes(endpoint))


def download(run_id):
    require(type(run_id) is int and run_id > 0, 'invalid run id')
    listing = api(f'/actions/runs/{run_id}/artifacts?name=server-image-receipt&per_page=100')
    require(listing['total_count'] == len(listing['artifacts']) == 1, 'ambiguous publication')
    item = listing['artifacts'][0]
    require(item['name'] == 'server-image-receipt' and item['expired'] is False
            and type(item['id']) is int and item['id'] > 0 and 0 < item['size_in_bytes'] <= 16384,
            'invalid receipt artifact')
    raw = github_bytes(f"/actions/artifacts/{item['id']}/zip")
    require(len(raw) == item['size_in_bytes'] and item['digest'] == 'sha256:' + hashlib.sha256(raw).hexdigest(),
            'artifact digest mismatch')
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        require(archive.namelist() == ['image-receipt.json'] and archive.infolist()[0].file_size <= 8192,
                'unexpected receipt archive')
        return strict_json(archive.read('image-receipt.json'))


def main():
    token = os.environ.pop('TINYSERVE_DEPLOY_TOKEN', '')
    event = strict_json(Path(os.environ['GITHUB_EVENT_PATH']).read_bytes())
    if sys.argv[1:] == ['classify']:
        require(os.environ['GITHUB_EVENT_NAME'] == 'push' and event['ref'] == 'refs/heads/main'
                and event['after'] == os.environ['GITHUB_SHA'], 'not main push')
        print('validate=' + str(changed(event['before'], event['after'], validation)).lower())
        print('publish=' + str(changed(event['before'], event['after'], publication)).lower())
        return
    require(os.environ['GITHUB_EVENT_NAME'] == 'workflow_run' and event['action'] == 'completed',
            'not publication completion')
    run = event['workflow_run']
    sha = run['head_sha']
    # The push workflow carries the entire push base, not just HEAD^, in its title.
    before = server_run_base(run)
    head = git('rev-parse', 'HEAD').decode().strip()
    # Independent CI floor, not the push base asserted by the triggering run.
    first = os.environ.get('KM_FIRST_SOURCE', '')
    require(re.fullmatch(SHA_RE, first) and re.fullmatch(SHA_RE, sha) and first != sha, 'missing or repeated first writer')
    git('merge-base', '--is-ancestor', first, sha)
    eligible = changed(before, sha) and not changed(sha, head)
    if sys.argv[1:] == ['eligible']:
        print('runtime=' + str(eligible).lower())
        return
    require(eligible and sys.argv[1:] == ['deploy'], 'not current runtime')
    receipt = download(run['id'])
    live = api('/actions/runs/' + str(run['id']))
    verify(run, live, receipt)
    current = api('/git/ref/heads/main')['object']['sha']
    if head != current:
        require(re.fullmatch(SHA_RE, current), 'invalid main ref')
        git('-c', 'credential.helper=!gh auth git-credential', 'fetch', '--no-tags',
            '--no-recurse-submodules', 'https://github.com/ptmt/KeineMagie.git', current)
        require(not changed(head, current), 'newer runtime on main')
    generation = deliver(receipt, token)
    print('Verified', sha, receipt['image'], generation)


if __name__ == '__main__':
    try:
        main()
    except Exception:
        sys.exit('Invalid or unavailable deployment evidence; inspect host before any retry')
