#!/usr/bin/env python3
"""Local Colima standalone writer rotation. Caller authenticates CI and pulls first.

Run under the deployment account with exclusive deployment authority. Exit 75
means busy before signals with ingress intact or verified restored; any other
failure needs inspection. Never auto-retry
an armed transaction, restore a backup, or clear a stale lifecycle directory.
Backups contain private data: protect ~/.km-standalone-swap and manage retention.
"""
import argparse
from contextlib import contextmanager
import copy
import tempfile
import tarfile
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time


class Refusal(Exception):
    pass


class Busy(Refusal):
    pass


def require(ok, reason):
    if not ok:
        raise Refusal(reason)


# Executed only in the pinned, unprivileged, network-none observer. No secret
# volumes. Report generation or archive only, never job contents or exceptions.
STORE = rb"""
import fcntl, hashlib, json, os, re, sys, tarfile
from pathlib import Path
phase, expected, data, cache = sys.argv[1:]
root = Path(data) / 'lifecycle'

def check(ok):
    if not ok:
        sys.exit(1)

def unique(items):
    obj = dict(items)
    check(len(obj) == len(items))
    return obj

def read(path):
    check(path.is_file() and not path.is_symlink() and path.stat().st_nlink == 1)
    return json.loads(path.read_bytes(), object_pairs_hook=unique)

check(root.is_dir() and not root.is_symlink())
lock = open(os.open(root / 'process.lock', os.O_RDONLY | os.O_NOFOLLOW), 'rb')
try:
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
except BlockingIOError:
    check(phase != 'backup')
else:
    check(phase == 'backup')
record = read(root / 'process.json')
gen = record['generation']
check(re.fullmatch('[a-zA-Z0-9_-]{43}', gen) and (not expected or expected == gen))
check(type(record['version']) is int and type(record['pid']) is int)
check(record == dict(version=1, pid=1, state='running', generation=gen))
files = {p.name for p in root.iterdir()}
needed = {'process.lock', 'process.json'}
if phase in ('drain', 'backup'):
    seals = {'maintenance.json':'fenced', 'complete.json':'complete'}
    if phase == 'backup':
        seals['standalone-clean.json'] = 'standalone-stop'
    needed.update(seals)
    for name, state in seals.items():
        if phase == 'drain' and name not in files:
            sys.exit(76)
        seal = read(root / name)
        check(type(seal['version']) is int and type(seal['pid']) is int)
        check(seal == dict(record, state=state))
check(files == needed)
if phase != 'drain':
    check((Path(data) / 'auth.json').stat().st_size)
    store = read(Path(data) / 'podcasts/jobs.json')
    check(isinstance(store['jobs'], list) and isinstance(store['budgets'], dict))
    for job in store['jobs']:
        check(job['owner'] and job['id'])
        if (job['state'] not in ('failed', 'completed', 'canceled') or
            job.get('resume_pending') or job.get('translation_grant_claimed') or
            (job.get('translation_journal') or {}).get('queued') is not None):
            sys.exit(75)
    for sub in store.get('subscriptions', []):
        if (sub.get('refresh_claim') or sub.get('refreshing') or
            sub.get('refresh_lease', '0001-01-01T00:00:00Z') != '0001-01-01T00:00:00Z'):
            sys.exit(75)
if phase not in ('backup', 'private'):
    print(gen)
    sys.exit(0)

class Stream:
    digest = hashlib.sha256()
    def write(self, block):
        self.digest.update(block)
        return sys.stdout.buffer.write(block)

def regular(member):
    check(member.isfile() or member.isdir())
    return member

with tarfile.open(fileobj=Stream(), mode='w|') as archive:
    for path, name in [(data, 'data'), (cache, 'cache')]:
        archive.add(path, arcname=name, filter=regular)
sys.stdout.buffer.flush()
print(Stream.digest.hexdigest(), file=sys.stderr)
"""


def verify_archive(path, expected):
    digest = hashlib.sha256()
    with path.open('rb') as f:
        for block in iter(lambda: f.read(1024 * 1024), b''):
            digest.update(block)
    require(path.stat().st_size and digest.hexdigest().encode() == expected, 'backup mismatch')
    return digest.hexdigest()


HOME = Path.home()
STATE = HOME / '.km-standalone-swap'
SOCKET = HOME / '.colima/default/docker.sock'
BACKEND = 'km-standalone-backend-1'
WORKER = 'tinyserve-podcast-worker-1'
LEGACY = 'tinyserve-keinemagie-1'
PRIVATE = 'tinyserve_podcast_private'
EDGE = 'tinyserve_edge'
ORIGIN = 'https://keinemagie.tinyserve.org'
DATA = 'km-standalone-data'
CACHE = 'km-standalone-cache'
TOKEN = 'keinemagie-podcast-backend-auth'
HELPER = 'sha256:c5ba3deef00c7758561a0f03c26f44f10589263d40e732b8748e0d1f38f6dd89'
WORKER_IMAGE = 'sha256:a61794a3d7e74b63d9626c453f3b0bac1b9f9f1351b0bb6349ccf564bded9382'
REV = 'org.opencontainers.image.revision'
IMAGE = r'ghcr\.io/ptmt/diktat-server@sha256:[0-9a-f]{64}'
USER = '65532:65532'


def validate(image, revision, previous):
    require(re.fullmatch(IMAGE, image) and revision != previous and
            all(re.fullmatch('[a-f0-9]{40}', s) for s in (revision, previous)),
            'invalid release identity')


def sync_dir(path):
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def save(path, values):
    with path.open('x') as out:
        json.dump(values, out)
        out.flush()
        os.fsync(out.fileno())
    sync_dir(path.parent)


class Transaction:
    def __init__(self, path):
        self.path = path
        self.pending = path / 'pending'
        require(not os.path.lexists(self.pending), 'unresolved prior attempt')

    def arm(self, values):
        self.folder = Path(tempfile.mkdtemp(dir=self.path))
        save(self.pending, dict(values, folder=self.folder.name))

    def finish(self, values):
        save(self.folder / 'verified.json', values)
        self.pending.rename(self.folder / 'intent.json')
        sync_dir(self.folder)
        sync_dir(self.path)


@contextmanager
def transaction(path):
    path.mkdir(mode=0o700, exist_ok=True)
    stat = path.lstat()
    require(path.is_dir() and not path.is_symlink() and stat.st_uid == os.getuid()
            and not stat.st_mode & 0o077, 'unsafe state directory')
    sync_dir(path.parent)
    with open(os.open(path / 'lock', os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW, 0o600), 'r+') as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_NB | fcntl.LOCK_EX)
        except BlockingIOError:
            raise Busy('deployment in progress')
        yield Transaction(path)


MOUNTS = {
    DATA: ('/app/data', True), CACHE: ('/app/cache', True),
    TOKEN: ('/run/keinemagie-worker', False),
    'keinemagie-provider-key': ('/run/keinemagie-secrets', False),
    'keinemagie-apple-key': ('/run/keinemagie-apple', False),
    'keinemagie-dictation-openai-key': ('/run/keinemagie-dictation', False),
}
ROUTES = {'/health': 200, '/': 200, '/v1/podcasts': 401, '/v1/web/session': 401}


def command(args, body=None, timeout=40, output=subprocess.PIPE):
    # Keep engine output, including environment and error diagnostics, private.
    return subprocess.run(args, input=body, stdout=output, stderr=subprocess.PIPE,
                          timeout=timeout, env={'HOME': str(HOME), 'PATH': os.environ['PATH']})


def docker(*args, **kw):
    r = command(['docker', '--host', 'unix://' + str(SOCKET), *args], **kw)
    require(r.returncode == 0, 'docker ' + args[0] + ' failed')
    return r.stdout.strip()


def inspect(name, kind='container'):
    return json.loads(docker(kind, 'inspect', name))[0]


def helper(network, script, args=(), volumes=None, pid=None, **kw):
    cmd = ['docker', '--host', 'unix://' + str(SOCKET), 'run', '--rm', '--pull=never',
           '--network', network, '--read-only', '--cap-drop=ALL', '--user', USER,
           '--security-opt=no-new-privileges', '--label=traefik.enable=false', '-i']
    if pid:
        cmd.extend(['--pid', 'container:' + pid])
    for name, target in (volumes or {}).items():
        cmd.extend(['--mount', f'type=volume,source={name},target={target},readonly,volume-nocopy'])
    return command([*cmd, 'python@' + HELPER, 'python', '-IB', '-', *args], body=script, **kw)


def observe(phase, generation='', folder=None):
    args = [phase, generation, '/data', '/cache']
    volumes = {DATA: '/data'}
    if phase == 'backup':
        path = folder / 'stores.tar'
        with path.open('xb') as f:
            r = helper('none', STORE, args, {**volumes, CACHE: '/cache'}, output=f, timeout=3600)
            require(r.returncode == 0, 'clean seal, offline idle or archive failed')
            os.fsync(f.fileno())
        digest = verify_archive(path, r.stderr.strip())
        save(folder / 'backup.json', {'sha256': digest, 'generation': generation})
        return digest
    deadline = time.monotonic() + 7200
    while True:
        r = helper('none', STORE, args, volumes)
        if phase == 'drain' and r.returncode == 76 and time.monotonic() < deadline:
            time.sleep(2)
            continue
        if phase == 'live' and r.returncode == 75:
            raise Busy('work pending')
        require(r.returncode == 0 and re.fullmatch(rb'[A-Za-z0-9_-]{43}', r.stdout.strip()),
                'lifecycle or idle check failed')
        return r.stdout.strip().decode()


def inventory(stream):
    result = {}
    with tarfile.open(fileobj=stream, mode='r|') as archive:
        for member in archive:
            name = member.name
            require((member.isfile() or member.isdir()) and name not in result,
                    'invalid inventory member')
            if name == 'data/lifecycle' or name.startswith('data/lifecycle/'):
                continue
            if member.isfile() and name.startswith('data/') and name.endswith(
                    ('.lock', '.active', '.worker', '.feed-worker')):
                require(member.size == 0, 'nonempty advisory lock')
                continue
            digest = hashlib.sha256()
            if member.isfile():
                with archive.extractfile(member) as f:
                    for block in iter(lambda: f.read(1024 * 1024), b''):
                        digest.update(block)
            result[name] = (member.type, member.mode, member.uid, member.gid,
                            member.size, digest.digest())
    require({'data/auth.json', 'data/podcasts/jobs.json', 'cache'} <= result.keys(),
            'incomplete inventory')
    return result


def compare_private(folder, digest, generation):
    backup = folder / 'stores.tar'
    verify_archive(backup, digest.encode())
    with backup.open('rb') as f:
        expected = inventory(f)
    with tempfile.TemporaryFile(dir=folder) as f:
        r = helper('none', STORE, ['private', generation, '/data', '/cache'],
                   {DATA: '/data', CACHE: '/cache'}, output=f, timeout=3600)
        require(not r.returncode, 'private inventory failed')
        f.seek(0)
        require(inventory(f) == expected, 'private durable inventory changed')


# Detached, not stdin-owned. A failed private start or controller crash must
# not elect a scheduler. Inspect pending and feed.json before manual recovery.
FEED = """
import fcntl, os, signal, sys
fd = os.open('/data/podcasts/jobs.json.feed-worker', os.O_RDONLY | os.O_NOFOLLOW)
fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))
print('held', flush=True)
while True:
    signal.pause()
"""


def hold_feed(folder):
    cid = docker('create', '--name', BACKEND + '-feed-hold', '--network=none',
                 '--read-only', '--cap-drop=ALL', '--user', USER, '--pull=never',
                 '--security-opt=no-new-privileges', '--label=traefik.enable=false',
                 '--mount', f'type=volume,source={DATA},target=/data,readonly,volume-nocopy',
                 'python@' + HELPER, 'python', '-IB', '-c', FEED).decode()
    save(folder / 'feed.json', {'id': cid})
    docker('start', cid)
    deadline = time.monotonic() + 15
    while docker('logs', cid) != b'held':
        running(inspect(cid))
        require(time.monotonic() < deadline, 'feed election unavailable')
        time.sleep(.2)
    holder = inspect(cid)
    check_feed(holder)
    return holder


def check_feed(holder):
    actual = inspect(holder['Id'])
    running(actual)
    require(identity(actual) == identity(holder) and actual['Image'] == HELPER,
            'feed holder changed')


def release_feed(holder):
    check_feed(holder)
    signal(holder, 'TERM')
    require(docker('wait', holder['Id']) == b'0', 'feed release unconfirmed')
    docker('rm', holder['Id'])


def identity(x):
    return x['Id'], x['Image'], x['State']['StartedAt'], x['RestartCount']


def running(x):
    state = x['State']
    require(state['Status'] == 'running' and state['Running'] and not state['OOMKilled']
            and not state['Error'] and not x['RestartCount'], 'not continuously running')


def ready(worker, *, allow_occupied=False, defer_occupied=False):
    x = inspect(WORKER)
    running(x)
    require(identity(x) == identity(worker) and x['Image'] == WORKER_IMAGE and
            set(x['NetworkSettings']['Networks']) == {PRIVATE}, 'worker changed')
    result = helper(PRIVATE, b"""
import http.client, json, sys
c = http.client.HTTPConnection('podcast-worker', 8091, timeout=5)
c.request('GET', '/internal/podcast/ready', headers={'X-Podcast-Version':'1',
          'Authorization':'Bearer ' + open('/auth/token').read().strip()})
r = c.getresponse()
v = json.load(r)
if r.status == 503 and v == dict(version=1, ready=False, capacity=0) and v['ready'] is False:
    sys.exit(75)
sys.exit(0 if r.status == 200 and v['ready'] is True and v['capacity'] == v['version'] == 1 else 1)
""", volumes={TOKEN: '/auth'})
    if result.returncode == 75:
        if allow_occupied:
            return  # Preflight already verified readiness before admitting work.
        if defer_occupied:
            raise Busy('worker occupied')
    require(result.returncode == 0, 'worker not ready')


def exclusive(ids, holder=None):
    for volume in (DATA, CACHE):
        users = docker('ps', '-aq', '--no-trunc', '--filter', 'volume=' + volume)
        expected = ids | ({holder['Id']} if holder and volume == DATA else set())
        require(set(users.decode().splitlines()) == expected, 'unexpected volume user')
    prior = docker('container', 'inspect', '--format',
                   '{{.State.Status}} {{.HostConfig.RestartPolicy.Name}}', LEGACY)
    require(prior == b'exited no', 'legacy service not fenced')


def networks(ids):
    net = inspect(PRIVATE, 'network')
    require(net['Internal'] and set(net['Containers']) == ids, 'private network drift')


def check_live(x, worker, edge, holder=None):
    actual = inspect(BACKEND)
    running(actual)
    require(identity(actual) == identity(x), 'writer changed')
    exclusive({x['Id']}, holder)
    networks({worker['Id'], x['Id']})
    nets = actual['NetworkSettings']['Networks']
    require(set(nets) == ({PRIVATE, EDGE} if edge else {PRIVATE}) and
            all(set(n['Aliases'] or []) == {BACKEND, 'backend'} for n in nets.values()),
            'backend network drift')
    same_runtime(x, actual)


def same_runtime(expected, actual):
    def normalized(x):
        c, h = copy.deepcopy((x['Config'], x['HostConfig']))
        require(c.pop('Hostname') == x['Id'][:12], 'custom hostname')
        c['Env'] = sorted(c['Env'])
        h['Binds'] = sorted(h['Binds'])
        if h.get('OomKillDisable') is None:
            h['OomKillDisable'] = False
        for k in ('Dns', 'DnsOptions', 'DnsSearch'):
            h[k] = h[k] or []
        return c, h, sorted(x['Mounts'], key=lambda m: m['Destination'])
    require(normalized(expected) == normalized(actual), 'runtime configuration changed')


def image_info(name, revision):
    image = inspect(name, 'image')
    require(re.fullmatch(IMAGE, name) and name in image['RepoDigests'] and
            image['Architecture'] == 'arm64' and image['Os'] == 'linux' and
            image['Config']['Labels'][REV] == revision, 'unexpected local image')
    return image


def preflight(image, revision, previous):
    api = docker('version', '--format', '{{.Server.APIVersion}}')
    require(tuple(map(int, api.split(b'.'))) >= (1, 51), 'unsupported local engine')
    old, worker = inspect(BACKEND), inspect(WORKER)
    c, h = old['Config'], old['HostConfig']
    previous_image = image_info(c['Image'], previous)
    target = image_info(image, revision)
    require(old['Image'] == previous_image['Id'] and c['Labels'][REV] == previous and
            target['Id'] != old['Image'], 'predecessor mismatch')
    env = dict(item.split('=', 1) for item in c['Env'])
    require(len(env) == len(c['Env']) and env['KEINEMAGIE_STANDALONE'] == '1' and
            'KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN' not in env and env['WEB_ORIGIN'] == ORIGIN and
            env.get('PORT', '8787') == '8787' and
            env['PODCAST_WORKER_URL'] == 'http://podcast-worker:8091' and
            c['Labels']['traefik.docker.network'] == EDGE and c['Labels']['traefik.enable'] == 'true'
            and c['Labels']['traefik.http.routers.keinemagie-0.rule'] == 'Host(`keinemagie.tinyserve.org`)',
            'unexpected standalone settings')
    require(c['User'] == USER and c['Entrypoint'] == ['/app/server'] and not c['Cmd'] and
            not c.get('Healthcheck') and not h['AutoRemove'] and not h['Privileged'] and
            not h['PortBindings'] and not h['PublishAllPorts'] and not h['VolumesFrom'] and
            h['RestartPolicy']['Name'] == 'no' and h['NetworkMode'] in (PRIVATE, EDGE),
            'unexpected backend settings')
    require(len(old['Mounts']) == len(MOUNTS) and
            {m['Name']: (m['Destination'], m['RW']) for m in old['Mounts']
             if m['Type'] == 'volume' and m['Driver'] == 'local'} == MOUNTS, 'unexpected mounts')
    for k in ('Entrypoint', 'Cmd', 'User', 'WorkingDir', 'Volumes', 'Healthcheck',
              'StopSignal', 'ExposedPorts', 'Env'):
        require(previous_image['Config'].get(k) == target['Config'].get(k), 'image defaults changed')
    require(all(k.startswith('org.opencontainers.image.') or c['Labels'].get(k) == v
                for k, v in target['Config']['Labels'].items()), 'unexpected image labels')
    check_live(old, worker, True)
    ready(worker, defer_occupied=True)
    return old, worker, target


def signal(x, sig):
    docker('kill', '--signal=' + sig, x['Id'])


def wait_clean(old, holder=None):
    require(docker('wait', old['Id'], timeout=120) == b'0', 'unclean exit')
    x = inspect(BACKEND)
    state = x['State']
    require(identity(x) == identity(old) and state['Status'] == 'exited' and
            not state['Running'] and state['ExitCode'] == 0 and not state['Error'] and
            not state['OOMKilled'], 'stop not confirmed')
    same_runtime(old, x)
    exclusive({old['Id']}, holder)


def create(old, image, target):
    # Use the same local socket as docker. Never serialize Env to argv, disk,
    # logs, shell syntax or Compose interpolation. No automatic pull or start.
    c, h = copy.deepcopy((old['Config'], old['HostConfig']))
    c['Image'] = image
    labels = c['Labels']
    for key in list(labels):
        if key.startswith('org.opencontainers.image.'):
            del labels[key]
    labels.update(target['Config']['Labels'])
    labels['com.docker.compose.image'] = target['Id']
    h['NetworkMode'] = PRIVATE
    body = dict(c, Hostname='', HostConfig=h, NetworkingConfig={
        'EndpointsConfig': {PRIVATE: {'Aliases': [BACKEND, 'backend']}}})
    r = command(['curl', '-q', '--silent', '--fail', '--noproxy', '*', '--unix-socket', str(SOCKET),
                 '-H', 'Content-Type: application/json', '--data-binary', '@-',
                 'http://localhost/v1.51/containers/create?name=' + BACKEND], json.dumps(body).encode())
    require(not r.returncode, 'private creation failed')
    cid = json.loads(r.stdout)['Id']
    x = inspect(BACKEND)
    require(x['Id'] == cid and x['Image'] == target['Id'] and x['State']['Status'] == 'created'
            and set(x['NetworkSettings']['Networks']) == {PRIVATE}, 'unexpected candidate')
    same_runtime(dict(old, Config=c, HostConfig=h), x)
    return x


def replace(old, worker, image, target, holder):
    wait_clean(old, holder)
    networks({worker['Id']})
    docker('rename', old['Id'], BACKEND + '-retired-' + old['Id'][:12])
    candidate = create(old, image, target)
    exclusive({old['Id'], candidate['Id']}, holder)
    docker('rm', old['Id'])  # exited only; never force or delete volumes
    exclusive({candidate['Id']}, holder)
    check_feed(holder)
    docker('start', candidate['Id'])
    x = inspect(BACKEND)
    require(x['Id'] == candidate['Id'] and x['Image'] == target['Id'], 'candidate changed')
    same_runtime(candidate, x)
    check_live(x, worker, False, holder)
    return x


def probe(candidate):
    r = helper('container:' + candidate['Id'], b"""
import http.client, json, sys, time
for path, status in json.loads(sys.argv[1]).items():
    for _ in range(30):
        conn = http.client.HTTPConnection('127.0.0.1', 8787, timeout=4)
        try:
            conn.request('GET', path)
            if conn.getresponse().status != status:
                sys.exit(1)
            break
        except ConnectionRefusedError:
            time.sleep(1)
        finally:
            conn.close()
    else:
        sys.exit(1)
""", [json.dumps(ROUTES)], timeout=65)
    require(not r.returncode, 'private probes failed')


def connect(x):
    docker('network', 'connect', '--alias', BACKEND, '--alias', 'backend', EDGE, x['Id'])
    # Explicit non-routed start event for Traefik Docker-provider rediscovery.
    require(helper(EDGE, b'pass').returncode == 0, 'edge rediscovery failed')


def refence(x):
    cid = x['Id']
    if EDGE in inspect(cid)['NetworkSettings']['Networks']:
        docker('network', 'disconnect', EDGE, cid)
    require(EDGE not in inspect(cid)['NetworkSettings']['Networks'] and
            cid not in (inspect(EDGE, 'network')['Containers'] or {}), 'edge still attached')


def public():
    for path, status in ROUTES.items():
        deadline = time.monotonic() + 45
        while True:
            r = command(['curl', '-q', '--silent', '--noproxy', '*', '--max-time', '8',
                         '--header', 'Cache-Control: no-cache', '--output', '/dev/null',
                         '--write-out', '%{http_code}', ORIGIN + path])
            if not r.returncode and r.stdout == str(status).encode():
                break
            require(path == '/health' and time.monotonic() < deadline, 'public probe failed')
            time.sleep(2)


# f5b3c07 standalone has no forward-idle protocol. Its plain HTTP/1 server
# retains the accepted fd through ServeHTTP, even on peer disconnect. Count
# PID 1's sockets too: a reset socket can disappear from /proc/net/tcp while
# its handler still owns the fd. This is a pre-signal transport check, not
# the join: only generation-matched complete.json acknowledges the latter.
HTTP = rb"""
import os, sys, time
from pathlib import Path
root = Path('/proc/1')
def idle():
    sockets = set()
    for fd in (root/'fd').iterdir():
        try:
            link = os.readlink(fd)
        except FileNotFoundError:
            return False
        if link.startswith('socket:['):
            sockets.add(link[8:-1])
    listener = False
    for table in ('tcp', 'tcp6'):
        for line in (root/'net'/table).read_text().splitlines()[1:]:
            fields = line.split()
            inode = fields[9]
            if int(fields[1].split(':')[1], 16) == 8787:
                if fields[3] == '0A' and inode in sockets:
                    if int(fields[4].split(':')[1], 16):  # accept backlog
                        return False
                    listener = True
                elif fields[3] != '06':  # TIME_WAIT no longer has a handler
                    return False
            sockets.discard(inode)
    return listener and not sockets

deadline = time.monotonic() + 70
# Repeat fd enumeration after checking for queued accepts.
while not (idle() and idle()):
    if time.monotonic() >= deadline:
        sys.exit(75)
    time.sleep(.25)
"""


def wait_http(old):
    r = helper('none', HTTP, pid=old['Id'], timeout=90)
    if r.returncode == 75:
        raise Busy('HTTP still active')
    require(not r.returncode, 'cannot inspect HTTP transport')


def rotate(tx, image, revision, previous):
    old, worker, target = preflight(image, revision, previous)
    gen = observe('live')
    check_live(old, worker, True)
    tx.arm(dict(old=old['Id'], generation=gen, previous=previous, image=image, revision=revision))
    refence(old)
    check_live(old, worker, False)
    try:
        wait_http(old)
        ready(worker, defer_occupied=True)
        check_live(old, worker, False)
        observe('live', gen)  # includes enqueue/claims completed during disconnect
    except Busy:
        check_live(old, worker, False)
        connect(old)
        public()
        ready(worker, allow_occupied=True)
        check_live(old, worker, True)
        tx.pending.rename(tx.folder / 'reattached.json')
        sync_dir(tx.folder)
        sync_dir(tx.path)
        raise
    signal(old, 'USR1')
    observe('drain', gen)
    ready(worker)
    check_live(old, worker, False)
    signal(old, 'TERM')
    wait_clean(old)
    digest = observe('backup', gen, tx.folder)
    ready(worker)
    holder = hold_feed(tx.folder)
    candidate = replace(old, worker, image, target, holder)
    probe(candidate)
    try:
        successor = observe('live')
    except Busy:
        raise Refusal('candidate busy; left private') from None
    require(successor != gen, 'generation did not rotate')
    ready(worker)
    check_live(candidate, worker, False, holder)
    compare_private(tx.folder, digest, successor)
    ready(worker)
    check_live(candidate, worker, False, holder)
    check_feed(holder)
    try:
        connect(candidate)
        check_live(candidate, worker, True, holder)
        public()
        ready(worker, allow_occupied=True)
        check_live(candidate, worker, True, holder)
        release_feed(holder)
        ready(worker, allow_occupied=True)
        check_live(candidate, worker, True)
    except BaseException:
        try:
            refence(candidate)
        except BaseException:
            raise Refusal('ingress fence unconfirmed; inspect immediately') from None
        raise Refusal('cutover failed; edge detached') from None
    tx.finish(dict(id=candidate['Id'], generation=successor, revision=revision, image=image))


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    for key in ('image', 'revision', 'previous'):
        parser.add_argument('--' + key, required=True)
    args = parser.parse_args()
    os.umask(0o077)
    try:
        validate(**vars(args))
        with transaction(STATE) as tx:
            rotate(tx, **vars(args))
    except Busy:
        if not os.path.lexists(STATE / 'pending'):
            print('busy before signals', file=sys.stderr)
            return 75
        print('pending transaction; inspect before retry', file=sys.stderr)
        return 1
    except Refusal as error:
        print(str(error), file=sys.stderr)
        return 1
    except Exception:
        print('adapter error; inspect transaction and ingress', file=sys.stderr)
        return 1
    print('verified', args.revision)
    return 0


if __name__ == '__main__':
    sys.exit(main())
