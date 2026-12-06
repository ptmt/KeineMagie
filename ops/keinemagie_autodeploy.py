#!/usr/bin/env python3
"""Pinned host adapter, separate from tinyserved's managedCompose endpoints.

Bounded loopback HTTP ingress enqueues authenticated hints. A serialized worker
verifies GitHub, refreshes an owned fixed-origin mirror, accepts the exact image
on synthetic stores and calls the pinned deploy runner. No install, bootstrap,
rollback, original repository update or arbitrary command interface.
"""
import argparse
import fcntl
import hashlib
import hmac
import io
import json
import os
from pathlib import Path
import re
import sqlite3
import subprocess
import sys
import time
import uuid
import zipfile
import http.server
import socket
import tarfile
import tempfile
import threading
import unicodedata

from keinemagie_lifecycle import strict_json

REPO = 'ptmt/KeineMagie'
WORKFLOW = 'Build server docker image'
WORKFLOW_PATH = '.github/workflows/server-docker.yml'
HOOK_PATH = '/hooks/keinemagie/workflow-run'
MAX_BODY = 1024 * 1024
SHA_RE = r'[0-9a-f]{40}'
IMAGE_RE = r'ghcr.io/ptmt/diktat-server@sha256:[0-9a-f]{64}'


def need(ok, reason):
    if not ok:
        raise ValueError(reason)


def identity(run, workflow_id):
    need(type(run.get('id')) is int and run['id'] > 0, 'run identity')
    need(type(run.get('run_attempt')) is int and run['run_attempt'] > 0, 'attempt identity')
    need(isinstance(run.get('head_sha'), str) and re.fullmatch(SHA_RE, run['head_sha']), 'source SHA')
    need(type(run.get('workflow_id')) is int and run['workflow_id'] == workflow_id, 'workflow id')
    need(all(run.get(k) == v for k, v in {
        'name': WORKFLOW, 'path': WORKFLOW_PATH, 'event': 'push',
        'head_branch': 'main', 'status': 'completed', 'conclusion': 'success'}.items()), 'workflow policy')
    need(run.get('head_repository', {}).get('full_name') == REPO, 'head repository')


class Queue:
    def __init__(self, path, baseline):
        need(re.fullmatch(SHA_RE, baseline), 'baseline SHA')
        self.path = Path(path)
        self.db = sqlite3.connect(self.path, timeout=10)
        self.db.row_factory = sqlite3.Row
        self.db.execute('PRAGMA journal_mode=WAL')
        self.db.execute('PRAGMA synchronous=FULL')
        self.db.executescript('''
            CREATE TABLE IF NOT EXISTS deliveries(id TEXT PRIMARY KEY, digest TEXT NOT NULL);
            CREATE TABLE IF NOT EXISTS jobs(
                run INTEGER, attempt INTEGER, sha TEXT NOT NULL, state TEXT NOT NULL DEFAULT 'pending',
                tries INTEGER NOT NULL DEFAULT 0, due REAL NOT NULL DEFAULT 0, reason TEXT,
                PRIMARY KEY(run, attempt));
            CREATE TABLE IF NOT EXISTS checkpoint(id INTEGER PRIMARY KEY CHECK(id=1), sha TEXT NOT NULL);
        ''')
        if 'generation' not in [r[1] for r in self.db.execute('PRAGMA table_info(checkpoint)')]:
            self.db.execute('ALTER TABLE checkpoint ADD COLUMN generation TEXT')
        with self.db:
            self.db.execute('INSERT OR IGNORE INTO checkpoint(id,sha) VALUES(1, ?)', (baseline,))

    def enqueue(self, delivery, digest, run):
        with self.db:
            previous = self.db.execute('SELECT digest FROM deliveries WHERE id=?', (delivery,)).fetchone()
            if previous:
                need(previous['digest'] == digest, 'delivery conflict')
                return False
            self.db.execute('INSERT INTO deliveries VALUES(?, ?)', (delivery, digest))
            cursor = self.db.execute('INSERT OR IGNORE INTO jobs(run,attempt,sha) VALUES(?,?,?)',
                                     (run['id'], run['run_attempt'], run['head_sha']))
            saved = self.db.execute('SELECT sha FROM jobs WHERE run=? AND attempt=?',
                                    (run['id'], run['run_attempt'])).fetchone()
            need(saved['sha'] == run['head_sha'], 'run conflict')
            return cursor.rowcount == 1

    def jobs(self):
        return [dict(row) for row in self.db.execute('SELECT * FROM jobs ORDER BY run,attempt')]


class Receiver:
    def __init__(self, queue, secret, workflow_id):
        need(bool(secret), 'webhook secret required')
        self.queue, self.secret, self.workflow_id = queue, secret, workflow_id

    def __call__(self, env, start_response):
        status = 400
        try:
            need(env.get('REQUEST_METHOD') == 'POST' and env.get('PATH_INFO') == HOOK_PATH, 'route')
            length = int(env.get('CONTENT_LENGTH', ''))
            need(length > 0, 'length')
            if length > MAX_BODY:
                status = 413
            else:
                delivery = env.get('HTTP_X_GITHUB_DELIVERY', '')
                need(str(uuid.UUID(delivery)) == delivery.lower(), 'delivery identity')
                need(env.get('HTTP_X_GITHUB_EVENT') == 'workflow_run', 'event')
                body = env['wsgi.input'].read(length)
                need(len(body) == length, 'truncated body')
                expected = 'sha256=' + hmac.new(self.secret, body, hashlib.sha256).hexdigest()
                supplied = env.get('HTTP_X_HUB_SIGNATURE_256', '')
                if not hmac.compare_digest(expected.encode(), supplied.encode()):
                    status = 403
                else:
                    obj = strict_json(body)
                    need(obj.get('action') == 'completed' and obj.get('repository', {}).get('full_name') == REPO, 'repository/action')
                    run = obj['workflow_run']; identity(run, self.workflow_id)
                    try:
                        created = self.queue.enqueue(delivery.lower(), hashlib.sha256(body).hexdigest(), run)
                        status = 202 if created else 200
                    except ValueError:
                        status = 409
        except (ValueError, KeyError, TypeError, AttributeError, UnicodeError):
            pass
        labels = {200: 'OK', 202: 'Accepted', 400: 'Bad Request', 403: 'Forbidden',
                  409: 'Conflict', 413: 'Payload Too Large'}
        start_response(f'{status} {labels[status]}', [('Content-Type', 'text/plain')])
        return [f'{status}\n'.encode()]


class Skip(ValueError):
    """Authenticated release no longer eligible; no lifecycle operation."""


class Retry(Exception):
    """Read-only preflight unavailable/busy; safe to defer before invocation."""


def command(argv, limit=16 * 1024 * 1024):
    # No shell, no candidate scripts, no credential output. Bound retained bytes.
    import tempfile
    with tempfile.TemporaryFile() as output:
        try:
            result = subprocess.run(argv, stdout=output, stderr=subprocess.DEVNULL, timeout=60)
        except (OSError, subprocess.TimeoutExpired):
            raise Retry('read-only command unavailable') from None
        if result.returncode:
            raise Retry('read-only command failed')
        need(output.tell() <= limit, 'command output limit')
        output.seek(0)
        return output.read()


def gh_api(endpoint, binary=False):
    raw = command(['gh', 'api', '--method', 'GET', endpoint])
    return raw if binary else strict_json(raw)


class Verifier:
    def __init__(self, source, workflow_id, api=gh_api):
        self.source, self.workflow_id, self.api = str(source), workflow_id, api

    def git(self, *args):
        return command(['git', '-C', self.source, *args]).decode().strip()

    def ancestor(self, older, newer):
        need(re.fullmatch(SHA_RE, older) and re.fullmatch(SHA_RE, newer), 'ancestry SHA')
        for sha in (older, newer):
            self.git('cat-file', '-e', sha + '^{commit}')
        result = subprocess.run(['git', '-C', self.source, 'merge-base', '--is-ancestor', older, newer],
                                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=30)
        if result.returncode not in (0, 1):
            raise Retry('ancestry unavailable')
        return result.returncode == 0

    def verify(self, job):
        need(type(job['run']) is int and job['run'] > 0 and type(job['attempt']) is int
             and job['attempt'] > 0 and re.fullmatch(SHA_RE, job['sha']), 'job identity')
        prefix = 'repos/' + REPO
        workflow = self.api(prefix + '/actions/workflows/server-docker.yml')
        need(workflow.get('id') == self.workflow_id and workflow.get('path') == WORKFLOW_PATH
             and workflow.get('state') == 'active', 'live workflow identity')
        base = prefix + '/actions/runs/' + str(job['run'])
        for endpoint in (base, base + '/attempts/' + str(job['attempt'])):
            run = self.api(endpoint)
            identity(run, self.workflow_id)
            need(run.get('repository', {}).get('full_name') == REPO
                 and run['id'] == job['run'] and run['run_attempt'] == job['attempt']
                 and run['head_sha'] == job['sha'], 'live run identity')
        main = self.api(prefix + '/git/ref/heads/main')['object']['sha']
        need(re.fullmatch(SHA_RE, main), 'main SHA')
        if not self.ancestor(job['sha'], main):
            raise Skip('release is not an ancestor of current main')
        for sha in {main, job['sha']}:
            commit = self.api(prefix + '/git/commits/' + sha)
            need(commit.get('sha') == sha and commit['tree']['sha'] == self.git('rev-parse', sha + '^{tree}'),
                 'local source differs from GitHub object')
        for path in ('server', 'web', 'ops', WORKFLOW_PATH):
            if self.git('rev-parse', job['sha'] + ':' + path) != self.git('rev-parse', main + ':' + path):
                raise Skip('current main has newer product/workflow bytes')
        artifacts = []
        for page in range(1, 11):
            batch = self.api(base + '/artifacts?per_page=100&page=' + str(page))['artifacts']
            artifacts.extend(item for item in batch if item.get('name') == 'server-image-receipt')
            if len(batch) < 100:
                break
        else:
            raise ValueError('artifact pagination limit')
        need(len(artifacts) == 1, 'unique publication artifact required')
        artifact = artifacts[0]
        need(artifact.get('expired') is False and type(artifact.get('id')) is int and artifact['id'] > 0
             and artifact.get('workflow_run', {}).get('id') == job['run']
             and artifact['workflow_run'].get('head_sha') == job['sha'], 'artifact provenance')
        raw = self.api(prefix + '/actions/artifacts/' + str(artifact['id']) + '/zip', binary=True)
        need(len(raw) <= 65536, 'publication archive size')
        with zipfile.ZipFile(io.BytesIO(raw)) as archive:
            members = archive.infolist()
            need(len(members) == 1 and members[0].filename == 'image-receipt.json'
                 and members[0].file_size <= 8192, 'publication archive contents')
            receipt = strict_json(archive.read(members[0]))
        need(isinstance(receipt.get('image'), str) and re.fullmatch(IMAGE_RE, receipt['image']), 'immutable image')
        need(receipt == {'source_sha': job['sha'], 'image': receipt['image'],
                         'run_id': job['run'], 'run_attempt': job['attempt'],
                         'repository': REPO, 'workflow': WORKFLOW}
             and type(receipt['run_id']) is int and type(receipt['run_attempt']) is int, 'exact attempt receipt')
        return receipt


MAX_TRIES = 6


class Worker:
    def __init__(self, queue, verifier, runner):
        self.queue, self.verifier, self.runner = queue, verifier, runner

    def update(self, job, state, reason=None, **values):
        values.update(state=state, reason=reason)
        with self.queue.db:
            self.queue.db.execute('UPDATE jobs SET ' + ','.join(key + '=?' for key in values)
                                  + ' WHERE run=? AND attempt=?',
                                  (*values.values(), job['run'], job['attempt']))

    def defer(self, job, now):
        tries = job['tries'] + 1
        self.update(job, 'pending', 'preflight unavailable/busy',
                    tries=tries, due=now + min(300, 5 * 2 ** min(tries - 1, MAX_TRIES)))

    def tick(self, now=None):
        now = time.time() if now is None else now
        with self.queue.path.with_suffix('.lock').open('a+b') as lock:
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                return
            # A dead worker might have invoked the runner. Never automatically resume.
            with self.queue.db:
                self.queue.db.execute("UPDATE jobs SET state='blocked_execution', reason='ambiguous interrupted execution' WHERE state='inflight'")
            jobs = self.queue.jobs()
            if any(job['state'] == 'blocked_execution' for job in jobs):
                return
            if not any(j['state'] == 'pending' for j in jobs):
                return
            if any(j['state'] == 'pending' and j['due'] > now for j in jobs):
                return  # Deferred unknown releases retain priority until the bounded next window.
            last = self.queue.db.execute('SELECT sha FROM checkpoint WHERE id=1').fetchone()['sha']
            if isinstance(self.runner, Runner):
                try:
                    mirror = SourceMirror(self.verifier.source)
                    mirror.refresh([last, *[j['sha'] for j in jobs if j['state'] == 'pending']])
                    live = self.runner.live()
                    mirror.refresh([live['sha']])
                    need(self.verifier.ancestor(last, live['sha']), 'live revision behind/divergent from checkpoint')
                    saved = self.queue.db.execute('SELECT generation FROM checkpoint WHERE id=1').fetchone()[0]
                    need(last != live['sha'] or not saved or saved == live['generation'], 'same revision changed generation requires reconciliation')
                    last = live['sha']
                    with self.queue.db:
                        self.queue.db.execute('UPDATE checkpoint SET sha=?,generation=? WHERE id=1', (last,live['generation']))
                except Retry:
                    for pending in jobs:
                        if pending['state'] == 'pending' and pending['due'] <= now: self.defer(pending,now)
                    return
                except Exception:
                    for pending in jobs:
                        if pending['state'] == 'pending':
                            self.update(pending,'blocked_gate','authoritative live revision/generation requires reconciliation')
                    return
            eligible = []
            for job in jobs:
                if job['state'] != 'pending':
                    continue
                try:
                    if job['sha'] == last or not self.verifier.ancestor(last, job['sha']):
                        self.update(job, 'skipped', 'not strictly newer than accepted checkpoint')
                        continue
                    receipt = self.verifier.verify(job)
                    eligible.append((job, receipt))
                except Skip:
                    self.update(job, 'skipped', 'stale/nonancestor product release')
                except Retry:
                    if job['due'] <= now:
                        self.defer(job, now)
                    # Unknown newer events must not let an older writer through this tick.
                    return
                except Exception:
                    self.update(job, 'blocked_gate', 'verification rejected; review private inputs')
            if not eligible:
                return
            newest = eligible[0]
            for candidate in eligible[1:]:
                old, new = newest[0], candidate[0]
                if old['sha'] == new['sha']:
                    if (new['run'], new['attempt']) > (old['run'], old['attempt']):
                        newest = candidate
                elif self.verifier.ancestor(old['sha'], new['sha']):
                    newest = candidate
                elif not self.verifier.ancestor(new['sha'], old['sha']):
                    return  # Divergent candidates cannot authorize order.
            job, receipt = newest
            for older, _ in eligible:
                if older != job:
                    self.update(older, 'skipped', 'superseded by newer eligible release')
            if job['due'] > now:
                return
            try:
                prepared = self.runner.prepare(receipt)
                # Revalidate main, run attempt and artifact after potentially slow preflight.
                need(self.verifier.verify(job) == receipt, 'release changed during preflight')
            except Skip:
                self.update(job, 'skipped', 'main advanced during preflight')
                return
            except Retry:
                self.defer(job, now)
                return
            except Exception:
                self.update(job, 'blocked_gate', 'acceptance/source/preflight gate rejected')
                return
            self.update(job, 'inflight', 'operator reconciliation required on interruption')
            # Commit inflight BEFORE invocation. Any failure, including preflight inside the
            # runner, is ambiguous to this adapter and must never be blindly retried.
            try:
                success = self.runner.execute(prepared)
            except Exception:
                success = False
            if not success:
                self.update(job, 'blocked_execution', 'runner failed; operator reconciliation required')
                return
            with self.queue.db:
                self.queue.db.execute("UPDATE jobs SET state='succeeded',reason=NULL WHERE run=? AND attempt=?",
                                      (job['run'], job['attempt']))
                self.queue.db.execute('UPDATE checkpoint SET sha=?,generation=? WHERE id=1',
                                      (job['sha'], getattr(self.runner, 'generation', None)))


EVIDENCE_FLAGS = ('startup_maintenance_refused', 'lifecycle_ack', 'startup_intent_handoff',
                  'preservation_fixtures', 'no_paid_calls')


def pinned_file(pin):
    path = Path(pin['path'])
    need(path.is_absolute() and not path.is_symlink() and path.is_file(), 'evidence path')
    raw = path.read_bytes()
    need(re.fullmatch(r'[0-9a-f]{64}', pin['sha256']) and hashlib.sha256(raw).hexdigest() == pin['sha256'],
         'pinned bytes changed')
    return raw


class Runner:
    def __init__(self, config, runner_path=None):
        self.config = config
        self.path = Path(runner_path or Path(__file__).with_name('keinemagie_lifecycle.py')).resolve()

    def idle(self):
        import keinemagie_lifecycle as lifecycle
        # All of this is read-only. Never invoke host_runner to discover busyness:
        # its later preflight can pull and it may already have fenced maintenance.
        with (lifecycle.ROOT / 'lifecycle.lock').open('r+b') as lock:
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                raise Retry('lifecycle busy') from None
            try:
                lifecycle.worker_idle()
            except Exception:
                raise Retry('worker preflight busy/unavailable') from None

    def live(self):
        import keinemagie_lifecycle as lifecycle
        with (lifecycle.ROOT / 'lifecycle.lock').open('r+b') as lock:
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                raise Retry('manual lifecycle busy; defer authoritative live read') from None
            return self._live()

    def _live(self):
        current = strict_json(command(['docker', 'inspect', 'tinyserve-keinemagie-1']))
        need(len(current) == 1 and current[0].get('State', {}).get('Running') is True, 'live running backend required')
        old = current[0]
        sha = old.get('Config', {}).get('Labels', {}).get('org.opencontainers.image.revision', '')
        need(re.fullmatch(SHA_RE, sha), 'live revision unavailable')
        raw = command(['docker', 'cp', old['Id'] + ':/app/data/lifecycle/process.json', '-'], limit=32768)
        with tarfile.open(fileobj=io.BytesIO(raw)) as archive:
            members = archive.getmembers()
            need(len(members) == 1 and members[0].isfile() and members[0].size <= 8192,
                 'bounded live process record required')
            record = strict_json(archive.extractfile(members[0]).read())
        need(record.get('state') == 'running' and type(record.get('version')) is int and record['version'] == 1
             and isinstance(record.get('generation'), str) and record['generation'], 'live generation unavailable')
        return {'sha': sha, 'generation': record['generation'], 'container_id': old['Id']}

    def prepare(self, receipt):
        c = self.config
        need(re.fullmatch(SHA_RE, receipt['source_sha']) and re.fullmatch(IMAGE_RE, receipt['image']), 'release identity')
        sha, image = receipt['source_sha'], receipt['image']
        pinned_file({'path': str(self.path), 'sha256': c['runner_sha256']})
        protocol = self.path.parents[1] / 'server/drain_protocol.go'
        pinned_file({'path': str(protocol), 'sha256': c['protocol_sha256']})
        need(bool(c['allowed_ancestors']), 'reviewed ancestry required')
        for ancestor in c['allowed_ancestors']:
            need(re.fullmatch(SHA_RE, ancestor), 'reviewed ancestor SHA')
            command(['git', '-C', c['source'], 'merge-base', '--is-ancestor', ancestor, sha])
        for relative, local in [('ops/keinemagie_lifecycle.py', self.path), ('server/drain_protocol.go', protocol)]:
            need(command(['git', '-C', c['source'], 'show', sha + ':' + relative]) == local.read_bytes(),
                 'release would self-update reviewed runner/protocol')
        live = self.live()
        need(live['sha'] != sha, 'live release must be strictly older')
        need(Verifier(c['source'], c['workflow_id']).ancestor(live['sha'], sha), 'live revision not ancestor')
        compatible(c['source'], c['compatibility_baseline'], sha)
        compatible(c['source'], live['sha'], sha)
        self.idle()
        from keinemagie_acceptance import accept
        evidence_path = accept(receipt, Path(c['acceptance']), c['helper_image'])
        need(self.live() == live, 'live revision/generation changed during acceptance')
        self.idle()
        receipts = Path(c['receipts']) / (str(receipt['run_id']) + '-' + str(receipt['run_attempt']))
        need(not receipts.exists(), 'previous execution receipts require reconciliation')
        argv = [sys.executable, str(self.path), 'deploy', '--sha', sha, '--image', image,
                '--ci-run', str(receipt['run_id']), '--source', c['source'], '--receipts', str(receipts),
                '--guard-url', c['guard_url'], '--guard-installation', c['guard_installation'],
                '--artifact-evidence', str(evidence_path),
                '--expected-revision', live['sha'], '--expected-generation', live['generation']]
        snapshot = SourceMirror(c['source']).snapshot(sha, Path(c['snapshots']))
        argv[argv.index('--source') + 1] = str(snapshot)
        for ancestor in c['allowed_ancestors']:
            argv += ['--allowed-ancestor', ancestor]
        return {'argv': argv, 'receipts': receipts, 'receipt': receipt}

    def execute(self, prepared):
        prepared['receipts'].mkdir(mode=0o700, parents=True, exist_ok=False)
        # No timeout/kill/retry: runner owns lock, ACK, maintenance and all cleanup.
        result = subprocess.run(prepared['argv'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if result.returncode:
            return False
        verified = list(prepared['receipts'].glob('*/verified.json'))
        if len(verified) != 1:
            return False
        evidence = strict_json(verified[0].read_bytes())
        self.generation = evidence.get('generation')
        return (evidence.get('source_sha') == prepared['receipt']['source_sha']
                and evidence.get('image') == prepared['receipt']['image']
                and bool(evidence.get('generation')) and bool(evidence.get('container_id'))
                and evidence.get('no_rollback') is True)


def configuration(path):
    c = strict_json(Path(path).read_bytes())
    need(type(c['workflow_id']) is int and c['workflow_id'] > 0, 'configured workflow ID')
    pinned_file({'path': str(Path(__file__).resolve()), 'sha256': c['receiver_sha256']})
    for key in ('database', 'secret_file', 'source', 'snapshots', 'acceptance', 'receipts', 'guard_installation'):
        need(Path(c[key]).is_absolute(), 'absolute configured path required')
    for relative in ('keinemagie_acceptance.py', 'fixtures/registry_drain.py',
                     'fixtures/registry_handoff.py', 'fixtures/drain_peer.py'):
        pinned_file({'path':str(Path(__file__).parent / relative), 'sha256':c['code_sha256'][relative]})
    need(re.fullmatch(SHA_RE, c['compatibility_baseline']), 'compatibility baseline')
    need(re.fullmatch(r'python@sha256:[0-9a-f]{64}', c['helper_image']), 'pinned helper image')
    need(re.fullmatch(SHA_RE, c['baseline']), 'accepted baseline required')
    return c


ORIGIN = 'https://github.com/ptmt/KeineMagie.git'

class SourceMirror:
    """Dedicated installer-created bare mirror; never operates on the owner repo."""
    def __init__(self, path):
        self.path = Path(path)
    def git(self, *args):
        return command(['git', '-c', 'core.hooksPath=/dev/null', '-c', 'protocol.file.allow=never',
                        '-c', 'protocol.ext.allow=never', '-C', str(self.path), *args])
    def refresh(self, shas):
        need(self.path.is_absolute() and not self.path.is_symlink(), 'owned mirror path')
        need(self.git('rev-parse', '--is-bare-repository').strip() == b'true', 'dedicated bare mirror required')
        need(self.git('config', '--get', 'remote.origin.url').decode().strip() == ORIGIN, 'fixed mirror origin')
        # Explicit URL/refspec bypass mutable remote refspecs. No checkout, filters or hooks.
        self.git('fetch', '--no-tags', '--no-recurse-submodules', ORIGIN,
                 '+refs/heads/main:refs/heads/main')
        for sha in set(shas):
            need(re.fullmatch(SHA_RE, sha), 'fetch SHA')
            try: self.git('cat-file', '-e', sha + '^{commit}')
            except Retry:
                self.git('fetch', '--no-tags', '--no-recurse-submodules', ORIGIN, sha)
                self.git('cat-file', '-e', sha + '^{commit}')
    def snapshot(self, sha, root):
        # git clone is local object-only, no checkout. Materialize regular blobs via
        # cat-file, never archive export-subst, symlinks, submodules or candidate code.
        root.mkdir(mode=0o700, parents=True, exist_ok=True)
        target = root / (sha + '-' + uuid.uuid4().hex)
        command(['git','-c','core.hooksPath=/dev/null','clone','--no-checkout','--no-hardlinks',str(self.path),str(target)])
        entries = self.git('ls-tree','-rz','--full-tree',sha).split(b'\0')
        aliases = {}
        for entry in entries:
            if not entry: continue
            info, rawpath = entry.split(b'\t',1)
            mode, kind, oid = info.split()
            relative = Path(os.fsdecode(rawpath))
            need(not relative.is_absolute() and '..' not in relative.parts
                 and all(part.casefold() != '.git' for part in relative.parts)
                 and not any(unicodedata.category(char) in ('Cf','Cs') for char in str(relative)),
                 'unsafe source path')
            # Reject filesystem case/normalization aliases before they can merge
            # distinct Git paths or overwrite host repository metadata on macOS.
            for i in range(1,len(relative.parts)+1):
                original = '/'.join(relative.parts[:i])
                key = unicodedata.normalize('NFC', original).casefold()
                need(aliases.get(key, original) == original, 'source path alias')
                aliases[key] = original
            need(kind == b'blob' and mode in (b'100644', b'100755'), 'source symlink/submodule refused')
            file = target / relative
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_bytes(self.git('cat-file','blob',oid.decode()))
            file.chmod(0o700 if mode == b'100755' else 0o600)
        command(['git','-c','core.hooksPath=/dev/null','-C',str(target),'reset','--mixed',sha])
        return target

def compatible(source, baseline, sha):
    need(re.fullmatch(SHA_RE,baseline) and re.fullmatch(SHA_RE,sha), 'compatibility SHAs')
    changed = command(['git','-C',str(source),'diff','--no-ext-diff','--name-only','-z',baseline,sha]).split(b'\0')
    # Reviewed Dockerfile copies only server/ and web/. Host ops and documentation
    # are not product inputs; release runner/protocol bytes are pinned separately.
    # Everything else (including Dockerfile, dependency and workflow) fails closed.
    need(all(not p or p.startswith((b'web/', b'ops/', b'docs/')) or p == b'README.md'
             for p in changed), 'unknown migration-sensitive changes')

class HTTPServer(http.server.HTTPServer):
    request_queue_size = 8
    allow_reuse_address = True
    def server_bind(self):
        need(self.server_address[0] == '127.0.0.1', 'loopback listener only')
        super().server_bind()
    def get_request(self):
        request, address = super().get_request()
        request.settimeout(5)
        return request, address

class HTTPHandler(http.server.BaseHTTPRequestHandler):
    timeout = 5
    protocol_version = 'HTTP/1.0'
    def log_message(self, *args): pass
    def handle(self):
        # Absolute connection lifetime bounds slow headers AND slow body clients.
        def expire():
            try: self.connection.shutdown(socket.SHUT_RDWR)
            except OSError: pass
        timer = threading.Timer(10, expire); timer.daemon = True; timer.start()
        try: super().handle()
        finally: timer.cancel()
    def parse_request(self):
        if not super().parse_request(): return False
        if sum(len(k)+len(v)+4 for k,v in self.headers.items()) > 16384:
            self.send_error(431); return False
        return True
    def do_POST(self):
        try:
            lengths = self.headers.get_all('Content-Length', [])
            need(len(lengths) == 1 and lengths[0].isdigit(), 'one length required')
            need(not self.headers.get_all('Transfer-Encoding'), 'no chunked requests')
            length = int(lengths[0])
            if length > MAX_BODY:
                self.send_error(413); return
            need(self.path == HOOK_PATH and length > 0, 'route/length')
            body = self.rfile.read(length)
            need(len(body) == length, 'body incomplete')
            env = {'REQUEST_METHOD':'POST','PATH_INFO':self.path,
                   'CONTENT_LENGTH':str(length),'wsgi.input':io.BytesIO(body)}
            for key in ('X-GitHub-Delivery','X-GitHub-Event','X-Hub-Signature-256'):
                values = self.headers.get_all(key, [])
                need(len(values) == 1, 'unique signature/event/delivery headers')
                env['HTTP_' + key.upper().replace('-','_')] = values[0]
            response = []
            data = b''.join(application(env, lambda status, headers: response.append((status,headers))))
            status, headers = response[0]
            self.send_response(int(status.split()[0]))
            for key, value in headers: self.send_header(key,value)
            self.send_header('Content-Length',str(len(data))); self.end_headers();self.wfile.write(data)
        except (ValueError, socket.timeout, ConnectionError):
            self.close_connection = True
            self.send_error(400)


def application(env, start_response):
    """WSGI entrypoint; host config selected by installer, never by request data."""
    os.umask(0o077)
    q = None
    try:
        c = configuration(os.environ['KEINEMAGIE_AUTODEPLOY_CONFIG'])
        q = Queue(c['database'], c['baseline'])
        return Receiver(q, Path(c['secret_file']).read_bytes().strip(), c['workflow_id'])(env, start_response)
    except Exception:
        start_response('503 Service Unavailable', [('Content-Type', 'text/plain')])
        return [b'unavailable\n']
    finally:
        if q:
            q.db.close()


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--config', required=True)
    parser.add_argument('action', choices=['tick', 'status', 'serve'])
    args = parser.parse_args()
    q = None
    try:
        c = configuration(args.config)
        if args.action == 'serve':
            os.environ['KEINEMAGIE_AUTODEPLOY_CONFIG'] = str(Path(args.config).resolve())
            HTTPServer(('127.0.0.1', 19876), HTTPHandler).serve_forever()
            return 0
        q = Queue(c['database'], c['baseline'])
        if args.action == 'status':
            print(json.dumps(q.jobs(), indent=2))
        else:
            Worker(q, Verifier(c['source'], c['workflow_id']), Runner(c)).tick()
        return 0
    except Exception:
        print('Adapter unavailable; inspect private configuration/evidence.', file=sys.stderr)
        return 1
    finally:
        if q:
            q.db.close()


if __name__ == '__main__':
    sys.exit(main())
