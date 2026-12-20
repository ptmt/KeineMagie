#!/usr/bin/env python3
"""KeineMagie managedCompose lifecycle owner. Private receipts, never auto rollback.

Not a substitute for tinyserved's independently installed service exclusion.
The host CLI refuses operation unless that exclusion is read back live.
"""
import argparse
from dataclasses import dataclass
import datetime
import fcntl
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import secrets
import select
import re
import stat
import tarfile
import time
import urllib.request

SERVICE = 'keinemagie'
NAME = 'tinyserve-keinemagie-1'
OLD = 'cb114fce341425b741f54c9478dd70c3e1a14806'
HOME = Path.home()
ROOT = HOME / 'Library/Application Support/tinyserve/services/keinemagie/deployment'
BASE = HOME / 'Library/Application Support/tinyserve/generated/.staging-20261108-144857/docker-compose.yml'
OVERRIDE = ROOT / 'compose.translator.yml'
EDGE = 'tinyserve_edge'
PRIVATE = 'tinyserve_podcast_private'


def atomic(path, data, owner=None, exclusive=False):
    path = Path(path)
    tmp = path.with_name(path.name + '.new')
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, 'wb') as f:
        if owner is not None:
            os.fchown(f.fileno(), *owner)
        f.write(data)
        f.flush()
        os.fsync(f.fileno())
    if exclusive:
        try:
            os.link(tmp, path)  # Atomic no-clobber publication for pinned absence.
        finally:
            tmp.unlink()
    else:
        os.replace(tmp, path)
    fd = os.open(path.parent, os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def private_atomic(path, data, exclusive=False):
    """Publish immutable bytes through an opened, symlink-free directory chain."""
    path = Path(path).absolute()
    directory = os.open(path.anchor, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    tmp = path.name + '.' + secrets.token_hex(8) + '.new'
    created = False
    try:
        for component in path.parts[1:-1]:
            child = os.open(component, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=directory)
            os.close(directory)
            directory = child
        try:
            info = os.stat(path.name, dir_fd=directory, follow_symlinks=False)
            require(stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid()
                    and info.st_nlink == 1, 'unsafe publication target')
        except FileNotFoundError:
            pass
        fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=directory)
        created = True
        with os.fdopen(fd, 'wb') as stream:
            stream.write(data)
            stream.flush()
            os.fsync(stream.fileno())
        if exclusive:
            os.link(tmp, path.name, src_dir_fd=directory, dst_dir_fd=directory, follow_symlinks=False)
            os.unlink(tmp, dir_fd=directory)
        else:
            os.replace(tmp, path.name, src_dir_fd=directory, dst_dir_fd=directory)
        created = False
        os.fsync(directory)
    finally:
        if created:
            os.unlink(tmp, dir_fd=directory)
        os.close(directory)


def save(path, data, owner=None, exclusive=False):
    atomic(path, (json.dumps(data, indent=2) + '\n').encode(), owner=owner, exclusive=exclusive)


def strict_json(data):
    def unique(pairs):
        obj = {}
        for key, value in pairs:
            if key in obj:
                raise ValueError('duplicate JSON key')
            obj[key] = value
        return obj
    def reject_constant(_):
        raise ValueError('nonfinite JSON')
    return json.loads(data, object_pairs_hook=unique, parse_constant=reject_constant)


def terminal_summary_rejection(job):
    """Inert failed summary-only row; never clears intent or authorizes a retry.

    recoverInterrupted and claim only select active/queued states. The released
    summary bug leaves ResumePending on this terminal row, but no worker can
    run it until a fresh explicit summary POST. All durable bytes stay exact.
    """
    work, summary, resume = job.get('summary_work'), job.get('summary'), job.get('resume')
    segments = job.get('segments')
    return (job.get('state') == 'failed' and job.get('claim') == ''
            and job.get('error_code') == 'provider_outcome_uncertain'
            and job.get('translation_pending') is True
            and isinstance(work, dict) and work.get('only') is True
            and work.get('attempted') is False and work.get('steps') == []
            and isinstance(summary, dict) and summary.get('state') == 'pending'
            and not summary.get('result') and not summary.get('error_code')
            and isinstance(resume, dict) and resume.get('complete') is True
            and isinstance(segments, list) and bool(segments)
            and all(isinstance(s, dict) and isinstance(s.get('text'), str)
                    and bool(s['text'].strip()) and isinstance(s.get('translation'), str)
                    and bool(s['translation'].strip()) for s in segments))


def positive_ack_generation(root):
    try:
        records = [strict_json((Path(root)/'lifecycle'/name).read_bytes())
                   for name in ('process.json','maintenance.json','complete.json')]
        return records[0]['generation'] if valid_ack(*records) else None
    except (OSError, ValueError, TypeError, KeyError):
        return None


def classify(root, mounts=None):
    """No status is a drain ACK. This runs ONLY after stop and writer exclusion.

    Unknown/active/resume-pending podcasts retain the WHOLE startup barrier;
    originals and all holds stay byte-identical, never change them to failed.
    Foreground pending receipts are inventoried conservatively, not refunded.
    """
    root = Path(root)
    ack_generation = positive_ack_generation(root)
    result = {'safe_to_start': True, 'podcast_preserved': 0,
              'podcast_quarantined': 0, 'foreground_uncertain_files': [],
              'malformed_files': [], 'quarantine': []}
    locations = [('', root)] + [(name, Path(location)) for name, location in (mounts or {}).items()
                                if Path(location) != root]
    files = [(path, (name + '/' if name else '') + str(path.relative_to(location)))
             for name, location in locations for path in location.rglob('*.json')]
    for path, relative in sorted(files, key=lambda item: item[1]):
        if relative.startswith('lifecycle/'):
            continue
        try:
            obj = strict_json(path.read_bytes())
            if relative == 'podcasts/jobs.json':
                if not isinstance(obj, dict) or not isinstance(obj.get('jobs'), list) or not isinstance(obj.get('budgets'), dict):
                    raise ValueError('invalid podcast store')
                seen = set()
                for job in obj['jobs']:
                    if not isinstance(job, dict):
                        raise ValueError('invalid job')
                    if 'resume_pending' in job and not isinstance(job['resume_pending'], bool):
                        raise ValueError('invalid resume flag')
                    identity = (job.get('owner'), job.get('id'))
                    if not all(isinstance(v, str) and v for v in identity) or identity in seen:
                        raise ValueError('invalid or duplicate identity')
                    seen.add(identity)
                    result['podcast_preserved'] += 1
                    exception = job.get('resume_pending', False) and terminal_summary_rejection(job) and ack_generation
                    if exception:
                        result['terminal_summary_ack_generation'] = ack_generation
                    if job.get('state') not in ('completed', 'failed') or (job.get('resume_pending', False) and not exception):
                        result['safe_to_start'] = False
                        result['podcast_quarantined'] += 1
                        result['quarantine'].append(hashlib.sha256(('\0'.join(identity)).encode()).hexdigest())
            else:
                def uncertain(value):
                    if isinstance(value, dict):
                        if value.get('state') in ('pending', 'prepared', 'dispatched', 'intent') or value.get('assessment_state') == 'pending':
                            return True
                        return any(uncertain(v) for v in value.values())
                    if isinstance(value, list):
                        return any(uncertain(v) for v in value)
                    return False
                pending_translation = ('translation-receipts' in Path(relative).parts
                                       and isinstance(obj, dict) and obj.get('completed') is not True)
                if uncertain(obj) or pending_translation:
                    result['foreground_uncertain_files'].append(relative)
        except (ValueError, OSError, TypeError):
            result['safe_to_start'] = False
            result['malformed_files'].append(relative)
    if not (root / 'podcasts/jobs.json').is_file():
        result['safe_to_start'] = False
        result['malformed_files'].append('podcasts/jobs.json missing')
    return result


def valid_ack(process, fence, complete):
    records = [process, fence, complete]
    if not all(isinstance(r, dict) for r in records):
        return False
    if [r.get('state') for r in records] != ['running', 'fenced', 'complete']:
        return False
    identity = (process.get('version'), process.get('pid'), process.get('generation'))
    return (all(type(r.get('version')) is int and type(r.get('pid')) is int for r in records)
            and identity[0] == 1 and identity[1] > 0
            and isinstance(identity[2], str) and bool(identity[2])
            and all((r.get('version'), r.get('pid'), r.get('generation')) == identity for r in records))


def sync_dir(path):
    fd = os.open(path, os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def offline_release(root, archive, classification, token=None):
    """Caller MUST own process.lock. Leave an intent the backend consumes under lock.

    A process.json intent blocks every old/unowned startup even after helper EOF.
    The intended artifact replaces it atomically with its own running generation.
    """
    require(classification.get('safe_to_start'), 'quarantine retains full startup barrier')
    require(isinstance(token, str) and bool(token), 'launch owner token required')
    root, archive = Path(root), Path(archive)
    lifecycle = root / 'lifecycle'
    if 'terminal_summary_ack_generation' in classification:
        require(positive_ack_generation(root) == classification['terminal_summary_ack_generation'],
                'terminal summary preservation requires the same positive generation ACK')
    archive.mkdir(mode=0o700)
    for name in ('maintenance.json', 'process.json', 'complete.json'):
        path = lifecycle / name
        if path.exists():
            atomic(archive / name, path.read_bytes())
    save(archive / 'classification.json', classification)
    sync_dir(archive)
    sync_dir(archive.parent)
    # Publish negative restart proof BEFORE clearing any existing fence.
    save(lifecycle / 'process.json', {'version': 1, 'state': 'launch-intent',
                                    'generation': 'offline', 'token': token},
         owner=(lifecycle.stat().st_uid, lifecycle.stat().st_gid))
    for name in ('maintenance.json', 'complete.json'):
        (lifecycle / name).unlink(missing_ok=True)
    sync_dir(lifecycle)


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


SERVER_WORKFLOW = 'Build server docker image'
SERVER_WORKFLOW_ID = 230136481
SERVER_WORKFLOW_PATH = '.github/workflows/server-docker.yml'
SERVER_WORKFLOW_API = f'actions/workflows/{SERVER_WORKFLOW_ID}'


def verify_server_workflow(workflow):
    require(type(workflow.get('id')) is int and workflow['id'] == SERVER_WORKFLOW_ID
            and workflow.get('path') == SERVER_WORKFLOW_PATH and workflow.get('name') == SERVER_WORKFLOW,
            'wrong server workflow')


def server_run_base(run):
    # REST run.name may be run-name, not the workflow definition's name.
    title = run.get('display_title')
    require(type(run.get('workflow_id')) is int and run['workflow_id'] == SERVER_WORKFLOW_ID
            and run.get('path') == SERVER_WORKFLOW_PATH and run.get('name') in (SERVER_WORKFLOW, title),
            'wrong server run')
    return server_base(title)


def server_base(title):
    match = re.fullmatch(r'Server from ([0-9a-f]{40})', title) if isinstance(title, str) else None
    if not match:
        raise RuntimeError('missing publication range')
    return match[1]


def manifest(root):
    result = {}
    for p in sorted(Path(root).rglob('*')):
        info = p.lstat()
        require(not stat.S_ISLNK(info.st_mode), 'symlink in authoritative volume')
        if stat.S_ISDIR(info.st_mode):
            continue
        require(stat.S_ISREG(info.st_mode), 'nonregular authoritative file')
        result[str(p.relative_to(root))] = {
            'sha256': hashlib.sha256(p.read_bytes()).hexdigest(),
            'size': info.st_size, 'mode': stat.S_IMODE(info.st_mode),
            'uid': info.st_uid, 'gid': info.st_gid}
    return result


def stable_backup(mounts, backup):
    require(all(Path(root).is_dir() and not Path(root).is_symlink() for root in mounts.values()), 'volume root unavailable')
    before = {name: manifest(root) for name, root in mounts.items()}
    hashes = {}
    for name, root in mounts.items():
        require(re.fullmatch(r'[A-Za-z0-9_-]+', name), 'unsafe volume identity')
        path = backup / (name + '.tar')
        with path.open('xb') as f:
            with tarfile.open(fileobj=f, mode='w') as tar:
                tar.add(root, arcname='.', recursive=True)
            f.flush()
            os.fsync(f.fileno())
        hashes[path.name] = hashlib.sha256(path.read_bytes()).hexdigest()
        with tarfile.open(path) as tar:
            archived = {}
            for member in tar:
                if member.isfile():
                    relative = str(Path(member.name))
                    archived[relative] = {'sha256': hashlib.sha256(tar.extractfile(member).read()).hexdigest(),
                                          'size': member.size, 'mode': member.mode,
                                          'uid': member.uid, 'gid': member.gid}
            require(archived == before[name], 'archive differs from source inventory')
    after = {name: manifest(root) for name, root in mounts.items()}
    require(before == after, 'volume changed during stable backup')
    require(all(hashlib.sha256((backup / n).read_bytes()).hexdigest() == h
                for n, h in hashes.items()), 'second archive digest mismatch')
    save(backup / 'volume-inventory.json', before)
    save(backup / 'backup-complete.json', {'hashes': hashes})
    sync_dir(backup)
    return hashes


def emit(obj):
    print(json.dumps(obj), flush=True)


def operator_fence(state):
    lifecycle = Path(state) / 'lifecycle'
    if not lifecycle.exists():
        lifecycle.mkdir(mode=0o700)
        parent = Path(state).stat()
        os.chown(lifecycle, parent.st_uid, parent.st_gid)
        sync_dir(state)
    owner = (lifecycle.stat().st_uid, lifecycle.stat().st_gid)
    path = lifecycle / 'maintenance.json'
    if not path.exists():
        save(path, {'version': 1, 'state': 'operator-bootstrap-hold'}, owner=owner)


def helper(args):
    """Linux side: lifetime lock, six full volumes, no owner data rewrites."""
    state, backup = Path(args.state), Path(args.backup)
    mounts = strict_json(args.mounts)
    require(isinstance(mounts, dict) and len(mounts) == 6, 'exactly six mounts required')
    require(str(state) in mounts.values(), 'state volume missing')
    operator_fence(state)
    held = []
    try:
        lockpath = state / 'lifecycle/process.lock'
        try:
            fd = os.open(lockpath, os.O_RDWR | os.O_CREAT | os.O_EXCL, 0o600)
            info = lockpath.parent.stat()
            os.fchown(fd, info.st_uid, info.st_gid)
        except FileExistsError:
            fd = os.open(lockpath, os.O_RDWR)
        lock = os.fdopen(fd, 'r+b')
        held.append(lock)
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        # Existing advisory writer locks remain locked through classification/clear.
        for p in sorted(state.rglob('*')):
            if p != lockpath and p.is_file() and p.name.endswith(('.lock', '.active', '.worker', '.feed-worker')):
                f = p.open('r+b')
                held.append(f)
                fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
        emit({'ready': True})
        classification = None
        snapshot = None
        for line in sys.stdin:
            command = strict_json(line)
            if command.get('command') == 'backup':
                require(classification is None, 'backup already performed')
                hashes = stable_backup(mounts, backup)
                classification = classify(state, mounts)
                save(backup / 'classification.json', classification)
                snapshot = {n: manifest(r) for n, r in mounts.items()}
                emit({'hashes': hashes, 'classification': classification})
            elif command.get('command') == 'clear':
                require(classification is not None, 'stable backup required')
                require(snapshot == {n: manifest(r) for n, r in mounts.items()}, 'writer appeared after backup')
                require(all(file_hash(backup / name) == digest for name, digest in hashes.items()),
                        'backup changed before clearance')
                offline_release(state, backup / 'lifecycle-archive', classification, command.get('token'))
                emit({'cleared': True})
            else:
                raise RuntimeError('unknown helper command')
        # EOF (including abrupt parent death) releases locks, NEVER removes a fence.
    finally:
        for f in reversed(held):
            f.close()


POLICY = 'keinemagie-managed-compose-v1'
ACCEPTED = 'e4a9332711be8239dd9dfc9df26eb60e5ab73734'
TOKEN_ENV = 'KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN'
WORKER = 'tinyserve-podcast-worker-1'


# Deliberately one reviewed activation baseline, never an arbitrary source escape.
CANONICAL_SOURCE = '2e132740446101887897eccc36d14d3750afd8cb'
CANONICAL_IMAGE_ID = 'sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1'
CANONICAL_IMAGE = 'ghcr.io/ptmt/diktat-server@sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1'
CANONICAL_FLAG = 'PODCAST_CANONICAL_ADMISSIONS'
CANONICAL_OWNERS = 'PODCAST_CANONICAL_CONSENTED_OWNERS'
SOURCE_PATHS = ('ops/keinemagie_lifecycle.py', 'server/drain_protocol.go')


def input_snapshot(path, private=False, absent=False):
    """Identity + bytes, including absence. No final or parent symlinks."""
    path = Path(path).absolute()
    require(all(not p.is_symlink() for p in (path, *path.parents)), 'symlink input refused')
    directory = os.open(path.anchor, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        for component in path.parts[1:-1]:
            child = os.open(component, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW,
                            dir_fd=directory)
            os.close(directory)
            directory = child
        try:
            fd = os.open(path.name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK,
                         dir_fd=directory)
        except FileNotFoundError:
            require(absent, 'required input unavailable')
            return None
    finally:
        os.close(directory)
    with os.fdopen(fd, 'rb') as f:
        before = os.fstat(f.fileno())
        require(stat.S_ISREG(before.st_mode), 'regular input required')
        if private:
            require(stat.S_IMODE(before.st_mode) == 0o600 and before.st_uid == os.getuid()
                    and before.st_nlink == 1, 'private owned 0600 input required')
        data = f.read()
        after = os.fstat(f.fileno())
    identity = lambda v: (v.st_dev, v.st_ino, v.st_mode, v.st_uid, v.st_gid,
                           v.st_nlink, v.st_size, v.st_mtime_ns, v.st_ctime_ns)
    require(identity(before) == identity(after) == identity(path.lstat())
            and all(not p.is_symlink() for p in (path, *path.parents)), 'input changed during read')
    return identity(after), data


class InputDrift(RuntimeError):
    """Only fixed logical labels, hashes and changed stat fields; never contents."""


def check_snapshot(label, path, expected, private=False, absent=False):
    try:
        actual = input_snapshot(path, private=private, absent=absent)
    except (OSError, RuntimeError):
        raise InputDrift(json.dumps({'input': label, 'changed': {'readable_identity': False}})) from None
    if actual == expected:
        return
    changed = {}
    if actual is None or expected is None:
        changed['exists'] = {'before': expected is not None, 'after': actual is not None}
    else:
        names = ('st_dev', 'st_ino', 'st_mode', 'st_uid', 'st_gid', 'st_nlink', 'st_size', 'st_mtime_ns', 'st_ctime_ns')
        changed.update({name: {'before': old, 'after': new}
                        for name, old, new in zip(names, expected[0], actual[0]) if old != new})
        if actual[1] != expected[1]:
            changed['sha256'] = {'before': hashlib.sha256(expected[1]).hexdigest(),
                                 'after': hashlib.sha256(actual[1]).hexdigest()}
    raise InputDrift(json.dumps({'input': label, 'changed': changed}, sort_keys=True))


def git_blob(data):
    return hashlib.sha1(b'blob ' + str(len(data)).encode() + b'\0' + data).hexdigest()


def exact_fields(value, fields):
    require(isinstance(value, dict) and set(value) == set(fields.split()), 'unexpected document fields')


def digest(value, length=64):
    return isinstance(value, str) and re.fullmatch('[0-9a-f]{' + str(length) + '}', value) is not None


def validate_parent_approval(approval, owner_snapshot):
    """The owned private document is issued ONLY by the trusted supervising parent.

    This is an out-of-band authority boundary, not authentication of the issuing
    process. The constructor cannot establish genuine Codex provenance: the parent
    must verify it in the trusted session before supplying its private proof.
    """
    exact_fields(approval, 'version subject provenance review_report_sha256 review_receipt_sha256 '
                 'user_consent_sha256 owner_consent_sha256 review_provenance_verified '
                 'reviewer_independent user_authorized evidence')
    require(type(approval['version']) is int and approval['version'] == 1
            and all(approval[k] is True for k in ('review_provenance_verified',
                    'reviewer_independent', 'user_authorized')), 'parent verification required')
    for key in ('review_report_sha256', 'review_receipt_sha256', 'user_consent_sha256', 'owner_consent_sha256'):
        require(digest(approval[key]), 'exact evidence digest required')
    require(hashlib.sha256(owner_snapshot[1]).hexdigest() == approval['owner_consent_sha256'],
            'owner consent digest mismatch')
    subject = approval['subject']
    exact_fields(subject, 'version mode runner_sha blobs_sha256 blobs_git image_source_sha image image_id ci_run ci_attempt')
    require(type(subject['version']) is int and subject['version'] == 1
            and subject['mode'] == 'canonical-owner-activation'
            and digest(subject['runner_sha'], 40) and subject['runner_sha'] != CANONICAL_SOURCE
            and subject['image_source_sha'] == CANONICAL_SOURCE
            and subject['image'] == CANONICAL_IMAGE and subject['image_id'] == CANONICAL_IMAGE_ID
            and type(subject['ci_run']) is int and subject['ci_run'] == 47832522224
            and type(subject['ci_attempt']) is int and subject['ci_attempt'] == 1,
            'exact activation approval subject required')
    for key, length in (('blobs_sha256', 64), ('blobs_git', 40)):
        require(isinstance(subject[key], dict) and set(subject[key]) == set(SOURCE_PATHS)
                and all(digest(v, length) for v in subject[key].values()), 'exact blob identities required')
    provenance = approval['provenance']
    exact_fields(provenance, 'tool version mode process implementer_process parent_process exit_code')
    require(provenance['tool'] == 'codex' and provenance['mode'] == 'exec --sandbox read-only'
            and type(provenance['exit_code']) is int and provenance['exit_code'] == 0
            and all(isinstance(provenance[k], str) and re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_.:/-]{0,127}', provenance[k])
                    for k in ('version', 'process', 'implementer_process', 'parent_process'))
            and len({provenance[k] for k in ('process', 'implementer_process', 'parent_process')}) == 3,
            'independent review provenance required')
    evidence = approval['evidence']
    exact_fields(evidence, 'review_report review_receipt user_consent')
    snapshots = {}
    captured = {}
    for label, path in evidence.items():
        require(isinstance(path, str) and Path(path).is_absolute(), 'absolute private evidence path required')
        snap = input_snapshot(path, private=True)
        snapshots[str(Path(path).absolute())] = snap
        require(hashlib.sha256(snap[1]).hexdigest() == approval[label + '_sha256'],
                'parent evidence digest mismatch')
        captured[label] = snap[1]
    require(captured['review_report'].strip(), 'nonempty actual review report required')
    receipt = strict_json(captured['review_receipt'])
    exact_fields(receipt, 'version verdict reviewed_sha base_sha runner_blob runner_sha256 actual_codex')
    actual = receipt['actual_codex']
    exact_fields(actual, 'version mode process exit_code report_sha256')
    require(type(receipt['version']) is int and receipt['version'] == 1
            and receipt['verdict'] == 'APPROVED' and receipt['reviewed_sha'] == subject['runner_sha']
            and receipt['base_sha'] == CANONICAL_SOURCE
            and receipt['runner_blob'] == subject['blobs_git'][SOURCE_PATHS[0]]
            and receipt['runner_sha256'] == subject['blobs_sha256'][SOURCE_PATHS[0]]
            and actual['report_sha256'] == approval['review_report_sha256']
            and type(actual['exit_code']) is int
            and all(actual[k] == provenance[k] for k in ('version', 'mode', 'process', 'exit_code')),
            'actual exact-source independent review required')
    user = strict_json(captured['user_consent'])
    exact_fields(user, 'version explicit_activation_consent owner_consent_sha256 subject')
    require(type(user['version']) is int and user['version'] == 1
            and user['explicit_activation_consent'] is True
            and user['owner_consent_sha256'] == approval['owner_consent_sha256']
            and json.dumps(user['subject'], sort_keys=True, separators=(',', ':')) ==
                json.dumps(subject, sort_keys=True, separators=(',', ':')),
            'exact explicit user authorization required')
    return snapshots


@dataclass(frozen=True)
class CanonicalActivation:
    owner: str
    approval_bytes: bytes

    @property
    def approval(self):
        # Each caller receives a fresh view; captured authority remains immutable.
        return strict_json(self.approval_bytes)

    def environment(self):
        return {CANONICAL_FLAG: '1', CANONICAL_OWNERS: self.owner}

    def baseline(self, environment):
        require(environment.get(CANONICAL_FLAG, '') in ('', '0')
                and environment.get(CANONICAL_OWNERS, '') == '', 'unexpected activation baseline')


def activation_inputs(args):
    consent_path = getattr(args, 'activate_canonical_owner', None)
    approval_path = getattr(args, 'activation_approval', None)
    require(bool(consent_path) == bool(approval_path), 'both activation inputs required')
    if not consent_path:
        return None, {}
    require(args.action == 'deploy' and args.sha == CANONICAL_SOURCE
            and args.image == CANONICAL_IMAGE, 'activation requires exact reviewed image source')
    snapshots = {str(Path(p).absolute()): input_snapshot(p, private=True)
                 for p in (consent_path, approval_path)}
    consent = strict_json(snapshots[str(Path(consent_path).absolute())][1])
    require(isinstance(consent, dict) and set(consent) == {
        'version', 'owner', 'explicit_consent', 'old_client_warning_acknowledged'}
        and type(consent['version']) is int and consent['version'] == 1
        and consent['explicit_consent'] is True
        and consent['old_client_warning_acknowledged'] is True,
        'explicit single-owner consent required')
    owner = consent['owner']
    require(isinstance(owner, str) and re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_-]{0,127}', owner),
            'invalid single-owner consent')
    approval = strict_json(snapshots[str(Path(approval_path).absolute())][1])
    snapshots.update(validate_parent_approval(approval, snapshots[str(Path(consent_path).absolute())]))
    require(args.ci_run == str(approval['subject']['ci_run']), 'activation CI run mismatch')
    return CanonicalActivation(owner, snapshots[str(Path(approval_path).absolute())][1]), snapshots



def verify_activation_source(args, activation):
    approval = activation.approval
    subject = approval['subject']
    sha = subject['runner_sha']
    require(run(['git', '-C', args.source, 'rev-parse', 'HEAD']).decode().strip() == sha,
            'runner checkout differs from approved SHA')
    run(['git', '-C', args.source, 'merge-base', '--is-ancestor', CANONICAL_SOURCE, sha])
    changed = run(['git', '-C', args.source, 'diff', '--name-only', CANONICAL_SOURCE, sha]).decode().splitlines()
    require(changed and all(p.startswith(('ops/', 'docs/')) for p in changed),
            'activation source changes outside ops/docs')
    for relative in SOURCE_PATHS:
        committed = run(['git', '-C', args.source, 'show', sha + ':' + relative])
        require(git_blob(committed) == subject['blobs_git'][relative]
                and hashlib.sha256(committed).hexdigest() == subject['blobs_sha256'][relative]
                and committed == (Path(__file__).resolve().parents[1] / relative).read_bytes(),
                'approved runner/protocol blob mismatch')
    protocol = SOURCE_PATHS[1]
    require(run(['git', '-C', args.source, 'show', CANONICAL_SOURCE + ':' + protocol]) ==
            (Path(__file__).resolve().parents[1] / protocol).read_bytes(), 'image protocol changed')
    return {'review_report_sha256': approval['review_report_sha256'],
            'review_receipt_sha256': approval['review_receipt_sha256'],
            'provenance': approval['provenance']}



def run(argv, timeout=180):
    result = subprocess.run([str(x) for x in argv], capture_output=True, timeout=timeout)
    require(result.returncode == 0, 'external command failed (output withheld)')
    return result.stdout


def decoded(argv):
    return strict_json(run(argv))


def file_hash(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


FIRST_LABEL = 'dev.tinyserve.daemon'
FIRST_BINARY = '/Library/Keinemagie/tinyserved'
FIRST_PLIST = '/Library/LaunchDaemons/dev.tinyserve.daemon.plist'
FIRST_SOCKET = '/Library/Keinemagie/first-authority.sock'


def first_nodes():
    """Check custody before reading the system job, independently of its hashes."""
    nodes = {}
    for path, kind, mode in [('/', stat.S_IFDIR, None), ('/Library', stat.S_IFDIR, None),
                             ('/Library/LaunchDaemons', stat.S_IFDIR, None),
                             ('/Library/Keinemagie', stat.S_IFDIR, 0o750),
                             (FIRST_BINARY, stat.S_IFREG, 0o550), (FIRST_PLIST, stat.S_IFREG, 0o644),
                             (FIRST_SOCKET, stat.S_IFSOCK, 0o666)]:
        info = Path(path).lstat()
        require(info.st_uid == 0 and stat.S_IFMT(info.st_mode) == kind
                and (not info.st_mode & 0o6022 if mode is None else stat.S_IMODE(info.st_mode) == mode)
                and (kind == stat.S_IFDIR or info.st_nlink == 1)
                and len(run(['/bin/ls', '-lde', path], timeout=5).splitlines()) == 1,
                'unprotected first-authority installation')
        nodes[path] = info
    require(nodes[FIRST_PLIST].st_gid == 0 and nodes[FIRST_BINARY].st_gid == nodes['/Library/Keinemagie'].st_gid,
            'first-authority group mismatch')
    return nodes[FIRST_BINARY].st_ino


def first_job(plist):
    import pwd
    uid = os.getuid()
    user = pwd.getpwuid(uid)
    env = plist.get('EnvironmentVariables', {})
    require(uid == os.geteuid() != 0 and plist.get('UserName') == user.pw_name
            and env.get('HOME') == user.pw_dir and env.get('TINYSERVE_KM_FIRST_AUTHORITY') == '1'
            and re.fullmatch(r'[1-9][0-9]*:[1-9][0-9]*:[0-9a-f]{64}', env.get('TINYSERVE_FIRST_IDENTITY', ''))
            and env.get('PATH') == '/Library/Keinemagie/bin:/usr/bin:/bin:/usr/sbin:/sbin'
            and (env.get('DOCKER_CONTEXT') or env.get('DOCKER_HOST')), 'wrong first-authority account or environment')
    expected = dict(Label=FIRST_LABEL, UserName=user.pw_name, EnvironmentVariables=env,
                    ProgramArguments=[FIRST_BINARY, 'first-launchd'], RunAtLoad=True,
                    KeepAlive={'SuccessfulExit': False}, ThrottleInterval=10, ProcessType='Background',
                    Sockets={'FirstAuthority': dict(SockType='stream', SockPassive=True,
                                                    SockPathName=FIRST_SOCKET, SockPathMode=0o666)})
    require(json.dumps(plist, sort_keys=True) == json.dumps(expected, sort_keys=True),
            'wrong first-authority launch job')


def launch_job(command, target, job_type, path, launcher):
    # Match exact indentation: launchctl also prints nested paths and states.
    live = run([command, 'print', target], timeout=5).decode().splitlines()
    require(live and live[0] == target+' = {' and live[-1] == '}', 'wrong launchd target')
    for key, value in {'path': path, 'type': job_type, 'state': 'running', 'program': launcher}.items():
        require(launch_field(live, key) == value, 'wrong loaded launchd job')
    return live


def launch_field(lines, key, depth=1, separator=' = '):
    prefix = '\t'*depth + key + separator
    values = [line[len(prefix):] for line in lines if line.startswith(prefix)]
    require(len(values) == 1, 'missing or ambiguous launchd field')
    return values[0]


def first_live(plist, inode):
    live = launch_job('/bin/launchctl', 'system/'+FIRST_LABEL, 'LaunchDaemon', FIRST_PLIST, FIRST_BINARY)
    require(launch_field(live, 'domain') == 'system' and launch_field(live, 'username') == plist['UserName'],
            'wrong loaded first-authority account')

    def block(key):
        require(launch_field(live, key) == '{', 'invalid launchd block')
        start = live.index('\t'+key+' = {') + 1
        require('\t}' in live[start:], 'incomplete launchd block')
        return live[start:live.index('\t}', start)]

    require(block('arguments') == ['\t\t'+arg for arg in plist['ProgramArguments']], 'wrong loaded arguments')
    env = block('environment')
    for line in env:
        if line.startswith(('\t\tTINYSERVE_', '\t\tDOCKER_')):
            require(line[2:].partition(' => ')[0] in plist['EnvironmentVariables'], 'unreviewed launch setting')
    for key, value in plist['EnvironmentVariables'].items():
        require(launch_field(env, key, 2, ' => ') == value, 'wrong loaded environment')
    sockets = block('sockets')
    require([line for line in sockets if line.startswith('\t\t"')] == ['\t\t"FirstAuthority" = {']
            and all(launch_field(sockets, key, 3) == value for key, value in
                    {'type':'stream', 'path':FIRST_SOCKET, 'mode':'666', 'active':'1', 'passive':'1'}.items()),
            'wrong launchd authority socket')
    return daemon_pid(live, FIRST_BINARY, inode, [(['-U'], FIRST_SOCKET),
                      (['-iTCP:7070', '-sTCP:LISTEN'], '127.0.0.1:7070')])


def daemon_pid(live, binary, inode, listeners, *, text_path=None):
    pid = launch_field(live, 'pid')
    require(re.fullmatch('[1-9][0-9]*', pid) and int(pid) > 1, 'invalid daemon pid')
    uid = str(os.getuid())
    process = run(['/bin/ps', '-ww', '-p', pid, '-o', 'uid=,ruid=,ppid=,comm='], timeout=5)
    require(process.decode().strip().split(maxsplit=3) == [uid, uid, '1', binary],
            'wrong live daemon owner or executable')
    lsof = ['/usr/sbin/lsof', '-nP', '-a', '-p', pid]
    text = run(lsof + ['-d', 'txt', '-Ffin'], timeout=5).decode().splitlines()
    require(text[:4] == ['p'+pid, 'ftxt', 'i'+str(inode), 'n'+(text_path or binary)], 'stale daemon executable')
    for flags, name in listeners:
        files = run(lsof + flags + ['-Fn'], timeout=5).decode().splitlines()
        require(files[:1] == ['p'+pid] and 'n'+name in files, 'daemon listener ownership absent')
    return pid


def daemon_status(live, port):
    # No proxy, redirects or alternate listeners. Bracket readback with the same live job.
    from http.client import HTTPConnection
    pid = live()
    client = HTTPConnection('127.0.0.1', port, timeout=5)
    try:
        client.request('GET', '/status')
        response = client.getresponse()
        require(response.status == 200, 'daemon status unavailable')
        status = strict_json(response.read())
    finally:
        client.close()
    require(live() == pid, 'daemon restarted during status readback')
    return status


def guard_files(installed):
    import plistlib
    require(file_hash(installed['binary']) == installed['binary_sha256'], 'installed daemon binary changed')
    launcher = installed['launcher']
    require(file_hash(launcher) == installed['launcher_sha256'], 'installed launcher changed')
    if launcher != installed['binary']:
        text = Path(launcher).read_text()
        execs = re.findall(r'^\s*exec\s+(.+?)\s*$', text, re.MULTILINE)
        import shlex
        require([shlex.split(line) for line in execs] == [[installed['binary']]] * 2,
                'launcher daemon exec paths differ from pinned binary')
    raw = Path(installed['plist']).read_bytes()
    require(hashlib.sha256(raw).hexdigest() == installed['plist_sha256'], 'installed launchd configuration changed')
    plist = plistlib.loads(raw)
    require(plist.get('Label') == installed['launchd_label']
            and plist.get('ProgramArguments', [None])[0] == launcher
            and plist.get('RunAtLoad') is True and bool(plist.get('KeepAlive')), 'durable launchd ownership absent')
    return plist


def guard(args, *, handback=False):
    """Pinned durable launchd installation AND fresh daemon policy readback."""
    from urllib.parse import urlparse
    u = urlparse(args.guard_url)
    require(u.scheme == 'http' and u.hostname in ('127.0.0.1', 'localhost')
            and u.path == '/status' and not u.username and not u.query, 'local status endpoint required')
    installed = strict_json(Path(args.guard_installation).read_bytes())
    inode = None
    domain = installed.get('launchd_domain', 'gui')
    require(domain in ('gui', 'system') and (not handback or domain == 'gui'), 'unsupported launchd domain')
    if domain == 'system':
        require(installed['binary'] == installed['launcher'] == FIRST_BINARY
                and installed['plist'] == FIRST_PLIST and installed['launchd_label'] == FIRST_LABEL
                and args.guard_url == 'http://127.0.0.1:7070/status', 'wrong system installation')
        inode = first_nodes()
    else:
        require(installed['plist'] != FIRST_PLIST and FIRST_BINARY not in (installed['binary'], installed['launcher']),
                'system installation requires explicit domain')
    plist = guard_files(installed)
    if domain == 'system':
        first_job(plist)
        status = daemon_status(lambda: first_live(plist, inode), 7070)
    elif handback:
        require(u.port and args.guard_url == f'http://127.0.0.1:{u.port}/status', 'direct GUI status required')
        target = f"gui/{os.getuid()}/{installed['launchd_label']}"
        binary = installed['binary']
        # Homebrew launches via opt; lsof reports the resolved Cellar path.
        text_path = Path(binary).resolve(strict=True)
        inode = text_path.stat().st_ino
        def gui_live():
            job = launch_job('/bin/launchctl', target, 'LaunchAgent', installed['plist'], installed['launcher'])
            return daemon_pid(job, binary, inode, [([f'-iTCP:{u.port}', '-sTCP:LISTEN'], f'127.0.0.1:{u.port}')],
                              text_path=str(text_path))
        status = daemon_status(gui_live, u.port)
    else:
        target = 'gui/' + str(os.getuid()) + '/' + installed['launchd_label']
        launch_job('launchctl', target, 'LaunchAgent', installed['plist'], installed['launcher'])
        with urllib.request.urlopen(args.guard_url, timeout=5) as response:
            status = strict_json(response.read())
    policy = status.get('lifecycle_exception')
    require(isinstance(policy, dict) and policy.get('automatic_up_excluded') is True and policy == {
        'service': SERVICE, 'mode': 'managedCompose', 'policy_version': POLICY,
        'automatic_up_excluded': True}, 'live daemon guard absent')
    return installed


def inspect_all():
    ids = run(['docker', 'ps', '-aq']).decode().split()
    require(ids, 'no containers discovered')
    return decoded(['docker', 'inspect', *ids])


def backend(containers):
    matches = [c for c in containers if c['Name'].lstrip('/') == NAME]
    require(len(matches) == 1, 'backend identity ambiguous')
    return matches[0]


def no_writers(containers, mounts, allowed=None):
    allowed = {allowed} if isinstance(allowed, str) else set(allowed or ())
    names = {v['Name'] for v in mounts}
    sources = [Path(v['Source']) for v in mounts if v.get('Source')]
    for c in containers:
        if c['Id'] in allowed or c['Name'].lstrip('/') in allowed or not c['State']['Running']:
            continue
        for mount in c.get('Mounts', []):
            source = Path(mount['Source']) if mount.get('Source') else None
            overlaps = source is not None and any(source.is_relative_to(p) or p.is_relative_to(source) for p in sources)
            require(not (mount.get('Name') in names or overlaps) or not mount.get('RW', True),
                    'another container can write protected volumes')


def compose(args, *command, layer=None):
    a = [args.compose_executable, '-p', 'tinyserve', '-f', args.base, '-f', args.override]
    if layer is not None:
        a += ['-f', str(layer)]
    return run(a + list(command))


def effective(args, layer=None):
    config = strict_json(compose(args, 'config', '--format', 'json', layer=layer))
    # Compose represents empty per-service network options as null on this host.
    for service in config.get('services', {}).values():
        if isinstance(service.get('networks'), dict):
            service['networks'] = {k: v or {} for k, v in service['networks'].items()}
    return config


def layer_bytes(image, token, activation=None):
    data = ('services:\n  keinemagie:\n    image: ' + json.dumps(image) +
            '\n    restart: "no"\n    networks: !override\n      podcast_private: {}\n'
            '    environment:\n      ' + TOKEN_ENV + ': ' + json.dumps(token) + '\n').encode()
    if activation:
        data += ''.join('      ' + k + ': ' + json.dumps(v) + '\n'
                        for k, v in activation.environment().items()).encode()
    return data


def verify_live_config(config, container):
    service = config['services'][SERVICE]
    declared = []
    for mount in service.get('volumes', []):
        require(mount.get('type') == 'volume', 'non-volume Compose mount')
        definition = config.get('volumes', {}).get(mount.get('source'), {})
        require(definition.get('name'), 'unresolved Compose volume identity')
        declared.append((definition['name'], mount['target'], not mount.get('read_only', False)))
    live = [(m['Name'], m['Destination'], m['RW']) for m in container['Mounts']]
    require(sorted(declared) == sorted(live), 'Compose volumes differ from live backend before stop')
    environment = dict(item.split('=', 1) for item in container['Config']['Env'])
    require(all(environment.get(k) == (str(v) if v is not None else '')
                for k, v in service.get('environment', {}).items()),
            'Compose environment differs from live backend before stop')


def helper_command(args, mounts, action, backup=None, extra=()):
    command = ['docker', 'run', '--rm', '-i', '--network=none', '--mount',
               'type=bind,src=' + str(Path(__file__).resolve()) + ',dst=/runner.py,readonly']
    if action == 'helper':
        command += ['--name', 'keinemagie-lifecycle-helper-' + backup.name]
    roots = {}
    for mount in mounts:
        name = mount['Name']
        target = '/state' if mount['Destination'] == '/app/data' else '/volumes/' + name
        require(re.fullmatch(r'[A-Za-z0-9_-]+', name), 'unsafe Docker volume name')
        roots[name] = target
        readonly = ',readonly' if action in ('records', 'inventory') else ''
        command += ['--mount', 'type=volume,src=' + name + ',dst=' + target + readonly]
    if backup is not None:
        command += ['--mount', 'type=bind,src=' + str(backup.resolve()) + ',dst=/backup']
    command += [getattr(args, 'forward_helper_image', 'python:3.12-alpine'), 'python', '-u', '/runner.py', action, '--state', '/state']
    if action == 'helper':
        command += ['--backup', '/backup']
    if action in ('helper', 'inventory'):
        command += ['--mounts', json.dumps(roots)]
    return command + list(extra)


def records(args, mounts):
    return decoded(helper_command(args, mounts, 'records'))


def worker_idle():
    # Token is read inside the worker, never copied into argv, host memory or stdout.
    code = """import json,pathlib,urllib.request
r=urllib.request.Request('http://127.0.0.1:8091/internal/podcast/ready',headers={'Authorization':'Bearer '+pathlib.Path('/run/secrets/podcast_token').read_text().strip(),'X-Podcast-Version':'1'})
with urllib.request.urlopen(r,timeout=4) as f: print(f.read().decode())
"""
    result = decoded(['docker', 'exec', WORKER, 'python', '-c', code])
    require(result == {'version': 1, 'ready': True, 'capacity': 1}, 'private worker not ready and idle')


def wait_until(check, seconds):
    deadline = time.monotonic() + seconds
    while True:
        if check():
            return
        require(time.monotonic() < deadline, 'condition not established; no forced stop')
        time.sleep(min(0.2, max(0, deadline - time.monotonic())))


def helper_reply(process, seconds):
    require(select.select([process.stdout], [], [], seconds)[0], 'helper reply timed out')
    line = process.stdout.readline()
    require(bool(line), 'helper exited; fence retained')
    return strict_json(line)


def helper_send(process, obj, seconds):
    process.stdin.write((json.dumps(obj) + '\n').encode())
    process.stdin.flush()
    return helper_reply(process, seconds)


def durable_inventory(inventory):
    """Only lifecycle records and advisory runtime lock files may differ."""
    return {name: {path: value for path, value in files.items()
                   if not ('lifecycle' in Path(path).parts or path.endswith(('.lock', '.active', '.worker', '.feed-worker')))}
            for name, files in inventory.items()}


# The sole reviewed Coach path, represented without exposing owner identifiers.
COACH_PATH_SHA256 = '77bb58113ae335fe71c478754abab9f38f5eba2a2caeb529cdd95cf636812a83'


def lossless_json(raw):
    strict_json(raw)  # Reject duplicate keys and nonfinite constants at every depth.
    return json.loads(raw, parse_int=lambda x: ('integer', x),
                      parse_float=lambda x: ('float', x))


def compare_preservation(before, after, receipt):
    """Exact inventories except one path's proven lossless JSON serialization."""
    before, after = durable_inventory(before), durable_inventory(after)
    require(before.keys() == after.keys(), 'durable volume set changed')
    exceptions = []
    for volume, files in before.items():
        require(files.keys() == after[volume].keys(), 'durable file set changed')
        for path, old in files.items():
            new = after[volume][path]
            if old == new:
                continue
            path_hash = hashlib.sha256(path.encode()).hexdigest()
            require(volume == 'keinemagie-data' and path_hash == COACH_PATH_SHA256,
                    'authoritative file changed outside reviewed Coach path')
            require(set(old) == set(new) == {'sha256', 'size', 'mode', 'uid', 'gid'}
                    and {k: v for k, v in old.items() if k != 'sha256'} ==
                        {k: v for k, v in new.items() if k != 'sha256'},
                    'Coach file metadata changed')
            # Verify the fresh backup digest again, then the exact member's bytes
            # and metadata. Never extract an archive into the host filesystem.
            archive = receipt / (volume + '.tar')
            hashes = strict_json((receipt / 'backup-complete.json').read_bytes())['hashes']
            require(file_hash(archive) == hashes[archive.name], 'fresh archive digest changed')
            with tarfile.open(archive) as tar:
                members = [member for member in tar if str(Path(member.name)) == path]
                require(len(members) == 1 and members[0].isfile(), 'Coach archive member ambiguous')
                member = members[0]
                original = tar.extractfile(member).read()
                require({'sha256': hashlib.sha256(original).hexdigest(), 'size': member.size,
                         'mode': member.mode, 'uid': member.uid, 'gid': member.gid} == old,
                        'Coach backup differs from inventory')
            code = 'from pathlib import Path;import sys;sys.stdout.buffer.write(Path(' + repr('/state/' + path) + ').read_bytes())'
            actual = run(['docker', 'run', '--rm', '--network=none', '--mount',
                          'type=volume,src=' + volume + ',dst=/state,readonly',
                          'python:3.12-alpine', 'python', '-c', code])
            require(hashlib.sha256(actual).hexdigest() == new['sha256'] and len(actual) == new['size'],
                    'Coach live bytes differ from inventory')
            require(lossless_json(original) == lossless_json(actual), 'Coach lossless JSON comparison failed')
            exceptions.append({'path_hash': path_hash, 'old_sha256': old['sha256'],
                               'new_sha256': new['sha256'],
                               'reason': 'lossless JSON serialization; exact size/mode/uid/gid'})
    return exceptions


def edge_probe(helper_image='python:3.12-alpine'):
    # The container-start event triggers Traefik route rediscovery after connect.
    # Explicitly disable routing for this short-lived, read-only HTTP client.
    code = """import time,urllib.request
end=time.monotonic()+15
ok=False
while time.monotonic()<end:
 try:
  with urllib.request.urlopen(urllib.request.Request('http://tinyserve-traefik-1/health',headers={'Host':'keinemagie.tinyserve.org'}),timeout=2) as response:
   ok=response.status==200
 except Exception:
  pass
 if ok:break
 time.sleep(.2)
if not ok:raise RuntimeError('edge route health timed out')
"""
    run(['docker', 'run', '--rm', '--network', EDGE, '--label', 'traefik.enable=false',
         helper_image, 'python', '-c', code], timeout=30)


def compare_container(prior, current, image_id, sha, token, activation=None):
    require(current['State']['Running'] and current['Image'] == image_id, 'replacement not running intended image')
    require(current['Config']['Labels'].get('org.opencontainers.image.revision') == sha, 'replacement revision mismatch')
    for key in ('Cmd', 'Entrypoint', 'User', 'WorkingDir', 'ExposedPorts'):
        require(current['Config'].get(key) == prior['Config'].get(key), 'backend runtime configuration changed')
    def environment(c):
        return dict(v.split('=', 1) for v in c['Config']['Env'])
    expected = environment(prior)
    expected[TOKEN_ENV] = token
    if activation:
        expected.update(activation.environment())
    require(environment(current) == expected, 'backend environment changed')
    def host(c):
        h = dict(c['HostConfig'])
        h.pop('NetworkMode', None)  # Fenced Compose starts on private only.
        h['RestartPolicy'] = {'Name': 'no', **{k: v for k, v in h.get('RestartPolicy', {}).items() if k != 'Name'}}
        for key in ('Dns', 'DnsOptions', 'DnsSearch'):
            h[key] = h.get(key) or []
        for key in ('Binds', 'Mounts'):
            if key in h:
                h[key] = sorted(h[key] or [], key=lambda x: json.dumps(x, sort_keys=True))
        return h
    require(host(current) == host(prior), 'backend security/resources changed')
    require(current['HostConfig']['RestartPolicy']['Name'] == 'no', 'replacement restart enabled')
    ignore = {'com.docker.compose.config-hash', 'com.docker.compose.image', 'com.docker.compose.project.config_files'}
    def labels(c):
        return {k: v for k, v in c['Config'].get('Labels', {}).items()
                if k not in ignore and not k.startswith('org.opencontainers.image.')}
    require(labels(current) == labels(prior), 'backend routing/config labels changed')
    require(sorted(current['Mounts'], key=lambda m: m['Destination']) == sorted(prior['Mounts'], key=lambda m: m['Destination']), 'mounts changed')
    require(set(current['NetworkSettings']['Networks']) == {PRIVATE}, 'replacement ingress fence missing')


def host_runner(args):
    require(re.fullmatch('[0-9a-f]{40}', args.sha), 'full source SHA required')
    require(re.fullmatch(r'ghcr\.io/ptmt/diktat-server@sha256:[0-9a-f]{64}', args.image), 'immutable approved registry digest required')
    require(args.wait_seconds > 0, 'positive wait interval required')
    require(not Path(args.receipts).resolve().is_relative_to(Path(args.source).resolve()),
            'private receipts must live outside source tree')
    require(Path(args.deployment).resolve() == ROOT.resolve(), 'noncanonical deployment directory refused')
    activation, private_inputs = activation_inputs(args)
    forward_sources = {}
    forward = None
    if args.action == 'forward':
        import forward_host as fh
        require(not activation, 'no combined operation')
        forward, private_inputs = fh.inputs(args, ROOT.resolve(), forward_sources)
        args.forward_helper_image = forward['helper_image']
    early_paths = dict(zip(('guard-installation', 'artifact-evidence', 'runner-source', 'protocol-source'),
                           (args.guard_installation, args.artifact_evidence, Path(__file__).resolve(),
                            Path(__file__).resolve().parents[1] / SOURCE_PATHS[1])))
    early_inputs = {label: input_snapshot(path) for label, path in early_paths.items()}
    def check_inputs():
        for path, snapshot in forward_sources.items():
            check_snapshot('recovery-source', path, snapshot)
        for p, snapshot in private_inputs.items():
            label = 'activation-private-input'
            if activation:
                for name, value in activation.approval['evidence'].items():
                    if str(Path(value).absolute()) == p:
                        label = name
            check_snapshot(label, p, snapshot, private=True)
        for label, snapshot in early_inputs.items():
            check_snapshot(label, early_paths[label], snapshot)
    check_inputs()
    deployment = ROOT.resolve()
    deployment.mkdir(mode=0o700, parents=True, exist_ok=True)
    if forward:
        private_inputs[str(deployment/'lifecycle.lock')] = input_snapshot(deployment / 'lifecycle.lock', private=True)
    with (deployment / 'lifecycle.lock').open('a+b') as hostlock:
        fcntl.flock(hostlock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        # Everything including failure cleanup and receipt publication is under flock.
        check_inputs()
        if forward:
            require(os.path.samestat(os.fstat(hostlock.fileno()), (deployment/'lifecycle.lock').lstat()), 'host lock changed')
            if args.recover_held:
                return fh.recover(args, forward, check_inputs)
            require(input_snapshot(deployment / fh.ATTEMPT, absent=True) is None, 'forward operation already consumed')
        else:
            require(input_snapshot(deployment / 'canonical-activation-attempt.json', absent=True) is None
                    and input_snapshot(deployment / 'compose.canonical-recovery.yml', absent=True) is None
                    and input_snapshot(deployment / 'canonical-forward-attempt.json', absent=True) is None,
                    'activation attempt retained; independently reviewed forward recovery required')
        installation = guard(args)
        receipt = Path(args.receipts).resolve() / (datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%S') + '-' + secrets.token_hex(6))
        receipt.mkdir(mode=0o700, parents=True)
        if forward and 'handback_guard' in forward:
            fh.save_first_guard(receipt, forward, private_inputs, args)
        else:
            save(receipt / 'guard-installation.json', installation)
        atomic(receipt / 'runner.py', Path(__file__).read_bytes())
        stage = 'preflight'
        helper_process = None
        helper_stderr = None
        try:
            def record_stage(value):
                nonlocal stage
                stage = value
                save(receipt / 'progress.json', {'stage': stage, 'source_sha': args.sha, 'image': args.image})
            record_stage('preflight')
            ci = decoded(['gh', 'run', 'view', str(args.ci_run), '-R', 'ptmt/KeineMagie', '--json', 'headSha,conclusion,name,displayTitle,workflowName,workflowDatabaseId,jobs,databaseId,attempt'])
            require(ci.get('headSha') == args.sha and ci.get('conclusion') == 'success'
                    and ci.get('workflowName') == SERVER_WORKFLOW
                    and type(ci.get('workflowDatabaseId')) is int and ci['workflowDatabaseId'] == SERVER_WORKFLOW_ID
                    and ci.get('jobs')
                    and all(j.get('conclusion') in ('success', 'skipped') for j in ci['jobs']), 'exact server CI success missing')
            # Before run-name, gh returned the workflow name and a commit subject.
            if ci.get('name') != SERVER_WORKFLOW:
                require(ci.get('name') == ci.get('displayTitle'), 'CI title mismatch')
                server_base(ci.get('displayTitle'))
            require(type(ci.get('databaseId')) is int and str(ci['databaseId']) == args.ci_run
                    and type(ci.get('attempt')) is int and ci['attempt'] > 0, 'live CI identity missing')
            if activation:
                require(ci['attempt'] == activation.approval['subject']['ci_attempt'], 'activation CI attempt mismatch')
            save(receipt / 'ci.json', ci)
            publication_dir = receipt / 'publication'
            publication_dir.mkdir(mode=0o700)
            run(['gh', 'run', 'download', str(args.ci_run), '-R', 'ptmt/KeineMagie',
                 '--name', 'server-image-receipt', '--dir', str(publication_dir)])
            publication = strict_json((publication_dir / 'image-receipt.json').read_bytes())
            require(publication == {'source_sha': args.sha, 'image': args.image,
                    'run_id': ci['databaseId'], 'run_attempt': ci['attempt'],
                    'repository': 'ptmt/KeineMagie', 'workflow': ci['workflowName']}
                    and type(publication.get('run_id')) is int
                    and type(publication.get('run_attempt')) is int, 'exact CI publication receipt mismatch')
            for ancestor in [ACCEPTED, *args.allowed_ancestor]:
                require(re.fullmatch('[0-9a-f]{40}', ancestor), 'full ancestor SHA required')
                run(['git', '-C', args.source, 'merge-base', '--is-ancestor', ancestor, args.sha])
            if activation:
                save(receipt / 'independent-review.json', verify_activation_source(args, activation))
            if forward:
                require(ci['attempt']==forward['ci_attempt'], 'CI attempt changed')
                run(['git','-C',args.source,'merge-base','--is-ancestor',CANONICAL_SOURCE,args.sha])
            for relative in (() if activation else (fh.SOURCES if forward else SOURCE_PATHS)):
                require(run(['git', '-C', args.source, 'show', args.sha + ':' + relative]) ==
                        (Path(__file__).resolve().parents[1] / relative).read_bytes(), 'runner/protocol differs from reviewed source SHA')
            artifact = strict_json(Path(args.artifact_evidence).read_bytes())
            require(artifact.get('source_sha') == args.sha and artifact.get('image') == args.image
                    and all(artifact.get(k) is True for k in ('startup_maintenance_refused', 'lifecycle_ack',
                        'startup_intent_handoff', 'preservation_fixtures', 'no_paid_calls')), 'actual artifact evidence missing')
            if forward:
                require(all(artifact.get(k) is True for k in ('forward_held','authenticated_activation','controller_death'))
                        and artifact.get('server_sha256')==forward['validator'], 'forward artifact not accepted')
            save(receipt / 'artifact-evidence.json', artifact)
            original = inspect_all()
            old = backend(original)
            require(old['State']['Running'], 'backend must be live for a new lifecycle operation')
            if activation:
                require(old['Image'] == CANONICAL_IMAGE_ID
                        and old['Config']['Labels'].get('org.opencontainers.image.revision') == CANONICAL_SOURCE,
                        'activation live image/source mismatch')
                entries = old['Config']['Env']
                require(len({v.split('=', 1)[0] for v in entries}) == len(entries),
                        'duplicate baseline environment')
                activation.baseline(dict(v.split('=', 1) for v in entries))
                require(not (deployment / 'canonical-activation-attempt.json').exists(),
                        'activation already attempted; reviewed forward recovery required')
            if forward:
                fh.check_old(old,forward)
            mounts = old['Mounts']
            require(len(mounts) == 6 and all(m['Type'] == 'volume' for m in mounts)
                    and len({m['Name'] for m in mounts}) == 6
                    and sum(m['Destination'] == '/app/data' for m in mounts) == 1, 'six existing volumes required')
            require(not old['HostConfig'].get('PortBindings') and not any(old['NetworkSettings'].get('Ports', {}).values()), 'published backend ingress')
            require(set(old['NetworkSettings']['Networks']) == {EDGE, PRIVATE}, 'alternate/missing ingress network')
            private = decoded(['docker', 'network', 'inspect', PRIVATE])[0]
            require(private.get('Internal') is True and {v['Name'] for v in private['Containers'].values()} == {NAME, WORKER}, 'private network has alternate callers')
            no_writers(original, mounts, old['Id'])
            worker_idle()
            if args.action == 'bootstrap':
                require(not (deployment / 'bootstrap-used.json').exists(), 'bootstrap interruption already consumed')
                require(old['Config']['Labels'].get('org.opencontainers.image.revision') == OLD
                        and old['Image'] == 'sha256:78a8ff8598aa96d67b1e2b83d07b8ca24f90f2ae7208f011eabb386eb971bc6b', 'first-stop authorization applies only to reviewed old image')
            else:
                process = records(args, mounts).get('process.json')
                require(isinstance(process, dict) and process.get('state') == 'running' and process.get('generation'), 'current process generation unavailable')
            layer = deployment / 'compose.lifecycle.yml'
            layer_snapshot = input_snapshot(layer, private=bool(forward), absent=not forward)
            if forward:
                require(layer_snapshot[1] == private_inputs[str(deployment/'compose.canonical-recovery.yml')][1] and
                        fh.compact(process) == fh.compact(dict(version=1, state='running', pid=1,
                                                               generation=forward['generation'])),
                        'canonical layer or process mismatch')
            inputs = [Path(args.base), Path(args.override)] + ([layer] if layer.exists() else [])
            config_snapshots = {str(p): input_snapshot(p) for p in inputs}
            config_hashes = {str(p): hashlib.sha256(config_snapshots[str(p)][1]).hexdigest() for p in inputs}
            evidence_hashes = {str(p): file_hash(p) for p in
                (Path(args.guard_installation), Path(args.artifact_evidence),
                 publication_dir / 'image-receipt.json', Path(__file__).resolve())}
            for n, p in enumerate(inputs):
                atomic(receipt / ('compose-input-' + str(n) + '.yml'), p.read_bytes())
            baseline = effective(args, layer if layer.exists() else None)
            baseline_hash = compose(args, 'config', '--hash=' + SERVICE,
                                    layer=layer if layer.exists() else None).decode().strip().split()
            require(len(baseline_hash) == 2 and baseline_hash[0] == SERVICE
                    and re.fullmatch(r'[0-9a-f]{64}', baseline_hash[1])
                    and baseline_hash[1] == old['Config']['Labels'].get('com.docker.compose.config-hash'),
                    'resolved Compose hash differs from live backend before stop')
            verify_live_config(baseline, old)
            if activation:
                activation.baseline(baseline['services'][SERVICE].get('environment', {}))
            if forward:
                service=baseline['services'][SERVICE]
                fh.Policy(forward['owner']).check(service['environment'])
                fh.check_auth(service['environment'],service.get('working_dir',old['Config'].get('WorkingDir')))
                require(fh.sha(fh.compact(baseline))==forward['compose'] and
                        process['generation']==forward['generation'] and process['pid']==1, 'baseline mismatch')
            run(['docker', 'pull', args.image])
            image = decoded(['docker', 'image', 'inspect', args.image])[0]
            require(image.get('Architecture') == 'arm64' and image['Config']['Labels'].get('org.opencontainers.image.revision') == args.sha
                    and args.image in image.get('RepoDigests', []), 'immutable image/revision mismatch')
            if activation:
                require(image['Id'] == old['Image'] == CANONICAL_IMAGE_ID, 'activation changes live image')
            if forward:
                require(image['Id']==forward['image_id']!=old['Image'], 'forward image mismatch')
            current_image = decoded(['docker', 'image', 'inspect', old['Image']])[0]
            def defaults(value):
                return {k: v for k, v in value['Config'].items()
                        if k != 'Labels'} | {'Labels': {k: v for k, v in value['Config'].get('Labels', {}).items()
                                                       if not k.startswith('org.opencontainers.image.')}}
            require(defaults(image) == defaults(current_image), 'candidate image runtime defaults changed')
            save(receipt / 'effective.before.json', baseline)
            save(receipt / 'containers.before.json', original)
            save(receipt / 'compose-hashes.json', config_hashes)
            # Owner/source dirt remains untouched; bundle actual bytes and status.
            atomic(receipt / 'owner-status.porcelain', run(['git', '-C', args.source, 'status', '--porcelain=v1', '-z', '--untracked-files=all']))
            atomic(receipt / 'owner-diff.patch', run(['git', '-C', args.source, 'diff', '--binary', 'HEAD']))
            # Forward proof admits exactly the six volume archives at receipt root.
            source_dir=receipt
            if forward:
                source_dir=receipt/'source-evidence'
                source_dir.mkdir(mode=0o700)
            with tarfile.open(source_dir / 'owner-source.tar', 'w') as tar:
                tar.add(args.source, arcname='source', filter=lambda info: None if '.git' in Path(info.name).parts else info)
            with (source_dir / 'owner-source.tar').open('rb') as bundle:
                os.fsync(bundle.fileno())
            if forward:
                sync_dir(source_dir)
            sync_dir(receipt)
            token = secrets.token_hex(32)
            staged = receipt / 'compose.fenced.yml'
            validated_layer = layer_bytes(args.image, token, fh.Policy(forward['owner']) if forward else activation)
            private_atomic(staged, validated_layer, exclusive=True)
            staged_snapshot = input_snapshot(staged, private=True)
            planned = effective(args, staged)
            expected = strict_json(json.dumps(baseline))
            service = expected['services'][SERVICE]
            service.update(image=args.image, restart='no', networks={'podcast_private': {}})
            service.setdefault('environment', {})[TOKEN_ENV] = token
            if activation:
                service['environment'].update(activation.environment())
            check_snapshot('staged-layer', staged, staged_snapshot, private=True)
            require(planned == expected, 'effective Compose changes beyond reviewed backend image/fence')
            save(receipt / 'effective.fenced.json', planned)
            def recheck():
                check_snapshot('staged-layer', staged, staged_snapshot, private=True)
                check_inputs()
                require(input_snapshot(layer, absent=True) == layer_snapshot, 'lifecycle layer changed since preflight')
                require(all(file_hash(p) == h for p, h in evidence_hashes.items()), 'evidence/runner changed since preflight')
                guard(args)
                require(all(input_snapshot(p) == snapshot for p, snapshot in config_snapshots.items()),
                        'Compose input changed since preflight')
                require(effective(args, staged) == planned, 'staged effective configuration changed')
                if activation:
                    verify_activation_source(args, activation)
                # Config resolution/review readback must not race any prewrite input.
                check_snapshot('staged-layer', staged, staged_snapshot, private=True)
                check_inputs()
                require(input_snapshot(layer, absent=True) == layer_snapshot
                        and all(input_snapshot(p) == snapshot for p, snapshot in config_snapshots.items()),
                        'Compose input changed during recheck')
            recheck()
            if forward:
                def publish_layer():
                    nonlocal layer_snapshot
                    private_atomic(layer, validated_layer, exclusive=layer_snapshot is None)
                    layer_snapshot = input_snapshot(layer, private=True)
                    require(layer_snapshot[1]==validated_layer, 'forward layer drift')
                    config_snapshots[str(layer)] = layer_snapshot
                return fh.cutover(args, forward, receipt, old, layer, token, recheck, publish_layer, record_stage)
            if activation:
                # Separate durable recovery config: never replace the live baseline early.
                recovery = deployment / 'compose.canonical-recovery.yml'
                require(input_snapshot(recovery, absent=True) is None, 'recovery config already exists')
                private_atomic(recovery, validated_layer, exclusive=True)
                # Consume once before any lifecycle mutation. No automatic retry/resume.
                save(deployment / 'canonical-activation-attempt.json', {
                    'runner_sha': activation.approval['subject']['runner_sha'],
                    'image_source_sha': args.sha, 'image': args.image, 'receipt': str(receipt),
                    'forward_only': True, 'recovery_layer_sha256': file_hash(recovery)}, exclusive=True)
                evidence_hashes[str(recovery)] = file_hash(recovery)
            record_stage('ingress-fence')
            run(['docker', 'update', '--restart=no', old['Id']])
            require(backend(inspect_all())['HostConfig']['RestartPolicy']['Name'] == 'no', 'restart disabling not confirmed')
            run(['docker', 'network', 'disconnect', EDGE, old['Id']])
            require(set(backend(inspect_all())['NetworkSettings']['Networks']) == {PRIVATE}, 'old ingress fence not confirmed')
            if args.action == 'bootstrap':
                run(helper_command(args, mounts, 'fence'))
            else:
                run(['docker', 'kill', '--signal=USR1', old['Id']])
                ack = {}
                def acknowledged():
                    nonlocal ack
                    ack = records(args, mounts)
                    return valid_ack(*(ack.get(n) for n in ('process.json', 'maintenance.json', 'complete.json'))) and ack['process.json'] == process
                wait_until(acknowledged, args.wait_seconds)
                save(receipt / 'drain-ack.json', ack)
                worker_idle()
            recheck()
            require(backend(inspect_all())['Id'] == old['Id'], 'backend identity changed before TERM')
            if args.action == 'deploy':
                latest_ack = records(args, mounts)
                require(valid_ack(*(latest_ack.get(n) for n in ('process.json', 'maintenance.json', 'complete.json')))
                        and latest_ack['process.json'] == process, 'generation ACK changed before TERM')
            if args.action == 'bootstrap':
                # Durable consumption BEFORE interruption; failed retries need review.
                save(deployment / 'bootstrap-used.json', {'old_id': old['Id'], 'receipt': str(receipt)})
            record_stage('explicit-term')
            run(['docker', 'kill', '--signal=TERM', old['Id']])
            wait_until(lambda: not backend(inspect_all())['State']['Running'], args.wait_seconds)
            stopped = inspect_all()
            require(backend(stopped)['Id'] == old['Id'], 'stopped container identity changed')
            no_writers(stopped, mounts)
            worker_idle()
            record_stage('offline-backup')
            helper_stderr = (receipt / 'helper.stderr').open('xb')
            helper_process = subprocess.Popen(helper_command(args, mounts, 'helper', receipt),
                stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=helper_stderr)
            require(helper_reply(helper_process, args.wait_seconds).get('ready') is True, 'offline lock unavailable')
            result = helper_send(helper_process, {'command': 'backup'}, max(180, args.wait_seconds))
            require(result['classification']['safe_to_start'] is True, 'uncertain identities retain full barrier')
            recheck()
            no_writers(inspect_all(), mounts, {'keinemagie-lifecycle-helper-' + receipt.name})
            require(not backend(inspect_all())['State']['Running'], 'backend restarted during offline work')
            require(helper_send(helper_process, {'command': 'clear', 'token': token}, args.wait_seconds).get('cleared') is True, 'offline clearance failed')
            record_stage('launch-intent-persisted')
            # Durable intent remains even after helper release or parent crash.
            helper_process.stdin.close()
            require(helper_process.wait(timeout=args.wait_seconds) == 0, 'helper failed after clearance')
            helper_process.stdout.close()
            helper_process = None
            recheck()
            private_atomic(layer, validated_layer, exclusive=layer_snapshot is None)
            config_hashes[str(layer)] = file_hash(layer)
            layer_snapshot = input_snapshot(layer)
            config_snapshots[str(layer)] = layer_snapshot
            record_stage('fenced-start')
            check_inputs()
            check_snapshot('staged-layer', staged, staged_snapshot, private=True)
            for n, (path, snapshot) in enumerate(config_snapshots.items()):
                check_snapshot('compose-input-' + str(n), path, snapshot)
            require(input_snapshot(layer, private=True) == layer_snapshot
                    and layer_snapshot[1] == validated_layer, 'published layer differs before startup')
            compose(args, 'up', '-d', '--no-deps', '--pull', 'never', SERVICE, layer=layer)
            current_all = inspect_all()
            current = backend(current_all)
            compare_container(old, current, image['Id'], args.sha, token, activation)
            prior_ids = {c['Name']: c['Id'] for c in original if c['Id'] != old['Id']}
            require({c['Name']: c['Id'] for c in current_all if c['Name'] in prior_ids} == prior_ids, 'unrelated container changed')
            no_writers(current_all, mounts, current['Id'])
            launched = records(args, mounts).get('process.json')
            require(isinstance(launched, dict) and launched.get('state') == 'running' and launched.get('generation')
                    and launched.get('generation') != (process.get('generation') if args.action == 'deploy' else None), 'new lifecycle generation unavailable')
            before_inventory = strict_json((receipt / 'volume-inventory.json').read_bytes())
            def preservation(boundary):
                after_inventory = decoded(helper_command(args, mounts, 'inventory'))
                exceptions = compare_preservation(before_inventory, after_inventory, receipt)
                save(receipt / ('serialization-exceptions.' + boundary + '.json'), exceptions)
                save(receipt / 'volume-inventory.after.json', after_inventory)
                return exceptions
            preservation('startup')
            worker_idle()
            probe = decoded(['docker', 'run', '--rm', '--network', PRIVATE, '--mount',
                'type=bind,src=' + str(Path(__file__).resolve()) + ',dst=/runner.py,readonly',
                'python:3.12-alpine', 'python', '/runner.py', 'probe'])
            require(probe == {'health': 200, 'private': 401}, 'internal health/security probes failed')
            recheck()
            compare_container(old, backend(inspect_all()), image['Id'], args.sha, token, activation)
            worker_idle()
            exceptions = preservation('before-edge')
            record_stage('restore-edge')
            run(['docker', 'network', 'connect', EDGE, current['Id']])
            require(set(backend(inspect_all())['NetworkSettings']['Networks']) == {EDGE, PRIVATE}, 'edge restore not confirmed')
            edge_probe()
            for path, status in (('/health', b'200'), ('/v1/history', b'401')):
                require(run(['curl', '--silent', '--show-error', '--max-time', '20', '-o', '/dev/null', '-w', '%{http_code}',
                             'https://keinemagie.tinyserve.org' + path]).strip() == status, 'public TLS health/auth failed')
            save(receipt / 'verified.json', {'source_sha': args.sha, 'image': args.image,
                'runner_source_sha': activation.approval['subject']['runner_sha'] if activation else args.sha,
                'runner_sha256': file_hash(Path(__file__)),
                'container_id': current['Id'], 'generation': launched['generation'], 'no_rollback': True,
                'serialization_only_exceptions': exceptions})
            print('Lifecycle completed. Private receipt: ' + str(receipt))
        except BaseException as exc:
            if forward and isinstance(exc, fh.AdmittedReceiptFailure):
                raise
            import traceback
            if stage not in ('preflight', 'forward-edge', 'forward-monitored'):
                try:
                    failed = backend(inspect_all())
                    if forward:
                        require(failed['Id']==forward['old_id'] or failed['Image']==forward['image_id'], 'unrelated container')
                    if EDGE in failed['NetworkSettings']['Networks']:
                        # Never turn reconciliation into a second outage attempt
                        # against the original forward writer. Preserve evidence.
                        if forward:
                            require(failed['Id']!=forward['old_id'], 'original writer still connected; manual readback required')
                        run(['docker', 'network', 'disconnect', EDGE, failed['Id']])
                    fenced = backend(inspect_all())
                    require(fenced['Id'] == failed['Id'] and EDGE not in fenced['NetworkSettings']['Networks'],
                            'failure ingress fence not confirmed')
                except Exception:
                    atomic(receipt / 'FENCE-READBACK-REQUIRED.txt', b'Automatic ingress fence could not be confirmed. Read live state privately.')
            atomic(receipt / 'failure.txt', traceback.format_exc().encode())
            save(receipt / 'INCOMPLETE.json', {'stage': stage, 'no_rollback': True,
                  'recovery': 'Keep evidence indefinitely. Use reviewed forward recovery; never retry bootstrap or clear uncertainty.'})
            print('Lifecycle incomplete. Private receipt: ' + str(receipt), file=sys.stderr)
            raise
        finally:
            if helper_process is not None:
                if not helper_process.stdin.closed:
                    helper_process.stdin.close()
                # EOF releases helper locks without changing any persisted fence.
                try:
                    helper_process.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    pass  # Never kill a lock/backup helper or prune incomplete output.
                helper_process.stdout.close()
            if helper_stderr is not None:
                helper_stderr.close()


def parser():
    p = argparse.ArgumentParser(description=__doc__)
    sub = p.add_subparsers(dest='action', required=True)
    for action in ('helper', 'fence', 'records', 'inventory'):
        h = sub.add_parser(action, help='internal Linux volume protocol')
        h.add_argument('--state', default='/state')
        if action == 'helper':
            h.add_argument('--backup', default='/backup')
        if action in ('helper', 'inventory'):
            h.add_argument('--mounts', required=True)
    sub.add_parser('probe', help='internal read-only private-network HTTP checks')
    for action in ('bootstrap', 'deploy', 'forward'):
        h = sub.add_parser(action, help='host lifecycle owner; never force stops or rolls back')
        for option in ('sha', 'image', 'ci-run', 'source', 'receipts', 'guard-installation', 'artifact-evidence'):
            h.add_argument('--' + option, required=True)
        h.add_argument('--allowed-ancestor', action='append', required=True)
        h.add_argument('--compose-executable', default='docker-compose')
        h.add_argument('--base', default=str(BASE))
        h.add_argument('--override', default=str(OVERRIDE))
        h.add_argument('--deployment', default=str(ROOT))
        h.add_argument('--guard-url', required=True)
        h.add_argument('--wait-seconds', type=float, default=600)
        if action == 'forward':
            h.add_argument('--forward-approval', required=True)
            h.add_argument('--handback-guard-installation')
            h.add_argument('--recover-held', metavar='PRIVATE_RECOVERY_APPROVAL')
        h.add_argument('--activate-canonical-owner', metavar='PRIVATE_CONSENT_JSON')
        h.add_argument('--activation-approval', metavar='PRIVATE_APPROVAL_JSON')
    return p


def main():
    os.umask(0o077)
    args = parser().parse_args()
    try:
        if args.action == 'helper':
            helper(args)
        elif args.action == 'inventory':
            emit({name: manifest(root) for name, root in strict_json(args.mounts).items()})
        elif args.action == 'fence':
            operator_fence(args.state)
        elif args.action == 'records':
            result = {}
            for name in ('process.json', 'maintenance.json', 'complete.json'):
                path = Path(args.state) / 'lifecycle' / name
                try:
                    result[name] = strict_json(path.read_bytes())
                except (OSError, ValueError):
                    result[name] = None
            emit(result)
        elif args.action == 'probe':
            import urllib.error
            result = {}
            for key, path in (('health', '/health'), ('private', '/v1/learning/dictations')):
                try:
                    with urllib.request.urlopen('http://' + NAME + ':8787' + path, timeout=5) as response:
                        result[key] = response.status
                except urllib.error.HTTPError as e:
                    result[key] = e.code
            emit(result)
        else:
            host_runner(args)
    except Exception as error:
        if args.action=='forward':
            import forward_host
            if isinstance(error, forward_host.AdmittedReceiptFailure):
                print('ADMITTED: public checks passed; receipt incomplete. Do not retry or stop.', file=sys.stderr)
                return 2
        if isinstance(error, InputDrift):
            print('Input drift: ' + str(error), file=sys.stderr)
        # Exception strings from subprocess/JSON may contain credentials.
        print('Lifecycle operation failed; fences and private evidence retained.', file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
