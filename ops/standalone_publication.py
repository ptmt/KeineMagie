"""Trusted host entrypoint: python3 -I standalone_publication.py [--previous SHA] < submission.json

Caller authenticates and serializes requests, supplies trusted PATH, gh and Docker credentials. Swap must check
the observed revision under its writer lock. No checkout or submitted code is executed.
"""
import argparse
import base64
import hashlib
import io
import json
from pathlib import Path
import re
import subprocess
import sys
import zipfile

REPO = 'ptmt/KeineMagie'
WORKFLOW = 'Build server docker image'
WORKFLOW_ID = 230136481
WORKFLOW_PATH = '.github/workflows/server-docker.yml'
SHA = r'[0-9a-f]{40}'
IMAGE = r'ghcr\.io/ptmt/diktat-server@sha256:[0-9a-f]{64}'


def require(ok):
    if not ok:
        raise ValueError('invalid publication')


def decode(raw):
    def unique(pairs):
        obj = dict(pairs)
        require(len(obj) == len(pairs))
        return obj
    return json.loads(raw.decode('utf-8'), object_pairs_hook=unique)


def positive(n):
    return type(n) is int and 0 < n < 2**63


def submission(raw):
    require(len(raw) <= 8192)
    body = decode(raw)
    require(body.pop('protocol') == 'managedCompose-v2' and body.pop('service') == 'keinemagie')
    require(set(body) == {'repository', 'workflow', 'source_sha', 'run_id', 'run_attempt', 'image'})
    require(body['repository'] == REPO and body['workflow'] == WORKFLOW)
    require(positive(body['run_id']) and positive(body['run_attempt']))
    require(re.fullmatch(SHA, body['source_sha']) and re.fullmatch(IMAGE, body['image']))
    return body


def output(*argv, timeout=30):
    return subprocess.check_output(argv, timeout=timeout, stdin=subprocess.DEVNULL,
                                   stderr=subprocess.DEVNULL)


def docker(*args, timeout=30):
    socket = Path.home() / '.colima/default/docker.sock'
    return output('docker', '--host', 'unix://' + str(socket), *args, timeout=timeout)


def github(endpoint):
    return output('gh', 'api', '--hostname', 'github.com', f'repos/{REPO}/{endpoint}')


def api(endpoint):
    return decode(github(endpoint))


def push_base(receipt):
    # The unqualified run endpoint must still report this attempt as the latest.
    run = api(f"actions/runs/{receipt['run_id']}")
    expected = dict(id=receipt['run_id'], run_attempt=receipt['run_attempt'],
                    head_sha=receipt['source_sha'], event='push', head_branch='main',
                    status='completed', conclusion='success', workflow_id=WORKFLOW_ID,
                    path=WORKFLOW_PATH)
    require(all(type(run[k]) is type(v) and run[k] == v for k, v in expected.items()))
    require(run['repository']['full_name'] == REPO == run['head_repository']['full_name'])
    require(run['name'] in (WORKFLOW, run['display_title']))
    match = re.fullmatch(f'Server from ({SHA})', run['display_title'])
    if match is None:
        raise ValueError('missing push base')
    return match[1]


def verify_artifact(receipt):
    listing = api(f"actions/runs/{receipt['run_id']}/artifacts?name=server-image-receipt&per_page=100")
    require(positive(listing['total_count']) and listing['total_count'] == 1)
    item, = listing['artifacts']
    require(item['name'] == 'server-image-receipt' and item['expired'] is False)
    require(positive(item['id']) and positive(item['size_in_bytes']) and item['size_in_bytes'] <= 16384)
    raw = github(f"actions/artifacts/{item['id']}/zip")
    require(len(raw) == item['size_in_bytes'] and item['digest'] == 'sha256:' + hashlib.sha256(raw).hexdigest())
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        member, = archive.infolist()
        require(member.orig_filename == 'image-receipt.json' and member.file_size <= 8192)
        evidence = decode(archive.read(member))
    require(evidence == receipt and positive(evidence['run_id']) and positive(evidence['run_attempt']))


def forward(before, after):
    require(before != after)
    diff = api(f'compare/{before}...{after}')
    require(diff['status'] == 'ahead' and diff['merge_base_commit']['sha'] == before)
    return diff


def runtime_changed(diff, assets):
    # GitHub caps compare at 300 files. Never infer freshness from a partial list.
    files = diff['files']
    require(type(files) is list and len(files) < 300)
    paths = set()
    for item in files:
        if not isinstance(item, dict):
            raise ValueError('invalid changed file')
        paths.add(item['filename'])
        if item['status'] == 'renamed':
            paths.add(item['previous_filename'])
    # Mirror tinyserve_deploy.runtime without importing a checkout on the host.
    return any(path in assets or path in ('.dockerignore', 'server/Dockerfile',
               'server/Dockerfile.dockerignore', 'server/go.mod', 'server/go.sum')
               or (re.fullmatch(r'server/[^/]+\.(go|s|syso)', path) and not path.endswith('_test.go'))
               for path in paths)


def resolve(receipt, previous):
    sha, image = receipt['source_sha'], receipt['image']
    require(re.fullmatch(SHA, previous) and previous != sha)
    workflow = api(f'actions/workflows/{WORKFLOW_ID}')
    require(type(workflow['id']) is int and workflow['id'] == WORKFLOW_ID
            and workflow['name'] == WORKFLOW and workflow['path'] == WORKFLOW_PATH)
    base = push_base(receipt)
    verify_artifact(receipt)
    forward(previous, sha)
    source = api(f'contents/server/Dockerfile?ref={sha}')
    require(source['encoding'] == 'base64')
    dockerfile = base64.b64decode(''.join(source['content'].split()), validate=True).decode()
    assets = {word for line in dockerfile.splitlines() if line.startswith('COPY web/')
              for word in line.split() if word.startswith('web/')}
    require(assets and runtime_changed(forward(base, sha), assets))
    tip = api('git/ref/heads/main')['object']['sha']
    require(re.fullmatch(SHA, tip))
    if tip != sha:
        require(not runtime_changed(forward(sha, tip), assets))

    docker('pull', '--platform', 'linux/arm64', image, timeout=600)
    info, = decode(docker('image', 'inspect', image))
    require(info['Os'] == 'linux' and info['Architecture'] == 'arm64')
    require(type(info['RepoDigests']) is list and image in info['RepoDigests'])
    labels = info['Config']['Labels']
    require(labels['org.opencontainers.image.revision'] == sha
            and labels['org.opencontainers.image.source'] == 'https://github.com/' + REPO)
    # Do not hand off stale evidence after a slow pull.
    require(push_base(receipt) == base and api('git/ref/heads/main')['object']['sha'] == tip)
    return image, sha


BASELINE = 'f5b3c07359766a277295eb70149ffb6103b15147'
BASE_IMAGE = 'ghcr.io/ptmt/diktat-server@sha256:ecec70ba9b27f8652cd61c6d10dd6403fdab926c6bf37b7dc2fc1fb6c49e8574'


def verify_floor(container, current):
    if current == BASELINE:
        live, = decode(docker('container', 'inspect', container))
        require(live['Config']['Image'] == BASE_IMAGE)
    else:
        forward(BASELINE, current)


def backend():
    live, = decode(docker('container', 'inspect', 'km-standalone-backend-1'))
    require(live['State']['Running'] is True and re.fullmatch('[a-f0-9]{64}', live['Id']))
    return live['Id'], live['Config']['Labels']['org.opencontainers.image.revision']


def transaction_generation(state, prior, old, image, sha, previous):
    # The swap CLI prints the revision, not the successor generation. Only a new,
    # completed transaction for this exact container pair can supply that value.
    folder, = {path for path in state.iterdir() if path.is_dir()} - prior
    require(not folder.is_symlink() and not (state / 'pending').exists())
    intent = decode((folder / 'intent.json').read_bytes())
    verified = decode((folder / 'verified.json').read_bytes())
    require(intent['folder'] == folder.name and intent['old'] == old and intent['previous'] == previous)
    for record in (intent, verified):
        require(record['image'] == image and record['revision'] == sha)
    require(verified['id'] != old and backend() == (verified['id'], sha))
    generation = verified['generation']
    require(re.fullmatch('[a-zA-Z0-9_-]{43}', generation) and generation != intent['generation'])
    return hashlib.sha256(generation.encode()).hexdigest()


def sibling(image, sha, previous):
    swap = Path(__file__).resolve().with_name('standalone_swap.py')
    return subprocess.run([sys.executable, '-I', str(swap), '--image', image,
                           '--revision', sha, '--previous', previous],
                          stdin=subprocess.DEVNULL, stdout=subprocess.PIPE)


def dispatch(raw, previous=None, swap=sibling):
    """Return the protected adapter object; exceptions mean unknown, never retry."""
    receipt = submission(raw)
    old, current = backend()
    verify_floor(old, current)
    require(previous is None or previous == current)
    previous = current
    image, sha = resolve(receipt, previous)
    state = Path.home() / '.km-standalone-swap'
    prior = {path for path in state.iterdir() if path.is_dir()} if state.exists() else set()
    result = swap(image, sha, previous)
    if result.returncode == 75:  # reserved for positively unarmed busy
        return {'state': 'deferred'}
    require(result.returncode == 0 and len(result.stdout) <= 8192)
    if result.stdout == f'verified {sha}\n'.encode():
        generation = transaction_generation(state, prior, old, image, sha, previous)
    else:
        report = decode(result.stdout)
        require(set(report) == {'generation_sha256'})
        generation = report['generation_sha256']
    require(re.fullmatch(r'[0-9a-f]{64}', generation))
    return dict(receipt, service='keinemagie', protocol='managedCompose-v2',
                state='verified', generation_sha256=generation)


def main():
    parser = argparse.ArgumentParser(allow_abbrev=False)
    parser.add_argument('--previous')
    previous = parser.parse_args().previous
    try:
        response = dispatch(sys.stdin.buffer.read(8193), previous)
    except Exception:
        sys.exit('Publication or swap unverified; inspect host before any retry')
    print(json.dumps(response, separators=(',', ':')))


if __name__ == '__main__':
    main()