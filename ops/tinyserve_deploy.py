"""Send only completed main publications to the protected Tinyserve adapter."""
from http.client import HTTPSConnection
import json
import os
from pathlib import Path
import re
import subprocess
import sys

from forward_host import SOURCES
from keinemagie_lifecycle import require, strict_json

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
    return runtime(path) or path in SOURCES


REPO = 'ptmt/KeineMagie'
WORKFLOW = 'Build server docker image'
WORKFLOW_PATH = '.github/workflows/server-docker.yml'
SHA_RE = r'[0-9a-f]{40}'
IMAGE_RE = r'ghcr.io/ptmt/diktat-server@sha256:[0-9a-f]{64}'


def https(method, host, path, headers, body):
    # No redirect following, proxy inheritance, implicit retries or response logging.
    conn = HTTPSConnection(host, timeout=600 if method == 'POST' else 15)
    try:
        conn.request(method, path, body=body, headers=headers)
        response = conn.getresponse()
        raw = response.read(8193)
        require(len(raw) <= 8192, 'oversize response')
        return response.status, raw
    finally:
        conn.close()


def deliver(receipt, token, request=https):
    require(token and not any(c.isspace() for c in token), 'missing or malformed deploy token')
    payload = dict(receipt, protocol='managedCompose-v2', service='keinemagie')
    status, raw = request('POST', 'api.tinyserve.org', '/webhook/deploy/keinemagie',
                          {'Authorization': 'Bearer ' + token, 'Content-Type': 'application/json'},
                          json.dumps(payload).encode())
    require(status != 403, 'Tinyserve denied protected deployment (check managedCompose guard)')
    require(status not in (202, 409), 'deferred or blocked; no verified swap')
    require(status == 200, f'unverified webhook HTTP {status}')
    result = strict_json(raw)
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
            'workflow_id': 230136481, 'name': WORKFLOW, 'event': 'push', 'head_branch': 'main',
            'status': 'completed', 'conclusion': 'success'}.items()), 'workflow policy')
        require(run['head_repository']['full_name'] == REPO == run['repository']['full_name'], 'repository')
    require(live['path'] == WORKFLOW_PATH and all(event[k] == live[k] for k in
            ('id', 'run_attempt', 'head_sha')), 'superseded attempt')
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


def api(endpoint):
    return strict_json(subprocess.check_output(['gh', 'api', 'repos/' + REPO + endpoint], timeout=30))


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
    before = re.fullmatch('Server from (' + SHA_RE + ')', run['display_title'])
    if not before:
        raise RuntimeError('missing publication range')
    head = git('rev-parse', 'HEAD').decode().strip()
    eligible = changed(before[1], sha) and not changed(sha, head)
    if sys.argv[1:] == ['eligible']:
        print('runtime=' + str(eligible).lower())
        return
    require(eligible and sys.argv[1:] == ['deploy'], 'not current runtime')
    receipt = strict_json(Path(os.environ['RECEIPT']).read_bytes())
    live = api('/actions/runs/' + str(run['id']))
    verify(run, live, receipt)
    require(live['display_title'] == run['display_title'], 'publication range changed')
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
    except RuntimeError as error:
        sys.exit(str(error))
    except Exception:
        sys.exit('Invalid or unavailable deployment evidence; inspect host before any retry')
