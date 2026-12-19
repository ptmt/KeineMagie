"""One-shot offline recovery of the first admitted policy-2 writer (local lab only).

The caller supplies independently approved private incident pins and a fresh
challenge responder under external exclusion. Not a receiver or authority.
Interruptions retain all evidence and require separate reconciliation. Never
mint an ACK/replacement seal or publish a legacy unheld offline intent.
"""
from contextlib import ExitStack
import fcntl
import hmac
import os
from pathlib import Path
import re
import secrets
import subprocess as sp
import time

import forward_cutover as fw
import keinemagie_lifecycle as life
from keinemagie_lifecycle import require
import policy2_first as first


def private(path):
    result = life.input_snapshot(path, private=True)
    assert result is not None
    return result[1]


def history(g, writers):
    # The original migration can have expired. Authenticate its immutable
    # evidence, never refresh its authority or replace its sidecar pins.
    backup = g.root/'backup'
    proof = life.strict_json(private(backup/'forward-proof.json'))
    p = proof['payload']
    require(hmac.compare_digest(proof['mac'], fw.mac(g.hand, fw.compact(p).decode())) and
            p['authority'] == fw.sha(fw.compact(g.hand)) and
            p['inode'] == list(fw._identity(g.lc/'process.lock')) and
            p['writers'].items() <= writers.items(), 'original migration mismatch')
    binding = life.strict_json(g.binding())
    binding['writers'] = p['writers']
    floor = fw.compact(binding)
    require(private(g.floor) == floor and
            private(g.floor.with_name('launch-used')) == fw.sha(floor).encode(), 'invalid floor or launch')
    manifest = life.strict_json(private(backup/'volume-inventory.json'))
    require(fw.sha(fw.compact(manifest)) == p['inventory'] and
            life.strict_json(private(backup/'backup-complete.json')) == {'hashes':p['hashes']},
            'original backup mismatch')
    fw.verify_archives(backup, g.mounts, p['hashes'], manifest)


def offline(g, a, exe, fds, env):
    data = fw.inventory(g.mounts, g.state)
    require(fw.sha(fw.compact(data)) == a['inventory'], 'incident inventory changed')
    fw.require_sidecars(data['0'])
    classification = life.classify(g.state, g.mounts)
    require(classification['safe_to_start'], 'offline quarantine')
    # The migration validator rejects new policy-2 journals. Use the actual
    # restart-1 reader for jobs/auth (including account and scheduler checks),
    # and conservatively require the exact whole jobs file as a liability pin.
    first.check_restart(exe, fds, env)
    jobs = 'podcasts/jobs.json'
    pins = {'0/'+jobs: data['0'][jobs]['sha256']}
    owners = life.strict_json(private(g.state/'auth.json'))['users'].values()
    accounts = {fw.sha(owner.encode()) for owner in owners}
    for job in life.strict_json(private(g.state/jobs))['jobs']:
        if job.get('translation_journal'):
            require(job['owner'] == a['owner'], 'unapproved paid journal owner')
            quota = 'providers/quotas/'+fw.sha(job['owner'].encode())+'.json'
            require(quota in data['0'], 'missing account quota')
    for volume, rows in data.items():
        for path, meta in rows.items():
            if path.endswith(fw.LOCKS):
                continue
            require(volume == '0', 'unclassified auxiliary store')
            if path in ('auth.json', jobs):
                continue
            # Only the disposable account fixture is supported here.
            account = re.fullmatch(r'providers/(?:quotas/([a-f0-9]{64})|translation-receipts/([a-f0-9]{64})/[a-f0-9]{64})\.json', path)
            require(account and (account[1] or account[2]) in accounts, 'unclassified account store')
            raw = private(g.state/path)
            result = sp.run([exe,'forward-validate',path], input=raw, env={}, pass_fds=fds,
                            capture_output=True, timeout=10)
            require(fw.sha(raw) == meta['sha256'] and result.returncode == 0 and
                    result.stdout in (b'valid\n', b'uncertain\n'), 'invalid account store')
            if result.stdout == b'uncertain\n' or path in classification['foreground_uncertain_files']:
                pins['0/'+path] = meta['sha256']
    require(pins == a['uncertain'], 'incident uncertainty mismatch')
    return classification


def stale(g, a):
    require({p.name for p in g.lc.iterdir()} ==
            {'process.lock','process.json','held.json','admitted.json'}, 'unexpected lifecycle')
    for name, state in [('process.json','running'), ('held.json','held')]:
        obj = life.strict_json(private(g.lc/name))
        require(fw.compact(obj) == fw.compact(dict(version=1, state=state, pid=a['pid'],
                                                   generation=a['generation'])), 'wrong dead generation')
    require(private(g.lc/'admitted.json') == fw.signed(g.hand,'activate',a['generation'],a['pid']),
            'invalid prior admission')
    try:
        os.kill(a['pid'], 0)
    except ProcessLookupError:
        return
    raise RuntimeError('prior PID still present')


def snapshots(paths):
    result = {}
    for path in paths:
        snap = life.input_snapshot(path)
        assert snap is not None
        result[path] = (snap[0], fw.sha(snap[1]))
    return result


def recover(guard, incident, port, approve):
    """Return the admitted child. Caller owns health checks and process lifetime."""
    a = life.strict_json(fw.compact(incident))
    g = first.Guard(guard.root, life.strict_json(fw.compact(guard.hand)), guard.image)
    require(g.installation == guard.installation, 'policy2 installation drift')
    life.exact_fields(a, 'pid generation owner expires token attempt inventory writers uncertain')
    require(type(a['pid']) is int and a['pid'] > 0 and type(a['expires']) is int and
            re.fullmatch('[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]', a['generation']) and
            a['owner'] == g.hand['owner'] and g.hand['validator'] == g.target and
            all(life.digest(a[k]) for k in ('token','attempt','inventory')) and
            len({a['token'],a['attempt'],g.hand['token'],g.hand['attempt']}) == 4,
            'invalid incident or reused launch authority')
    env = g.environment(port)
    directory = g.root/'guard'
    archive = directory/a['attempt']
    lock = g.lc/'process.lock'
    first.identity(directory)
    first.identity(g.lc)
    with ExitStack() as stack:
        fd = os.open(directory, os.O_DIRECTORY | os.O_NOFOLLOW)
        stack.callback(os.close, fd)
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        process, inode = stack.enter_context(fw._open(lock))
        fcntl.flock(process, fcntl.LOCK_EX | fcntl.LOCK_NB)
        require(private(lock) == b'', 'invalid process lock')
        stale(g,a)
        writers = fw.lock_writers(stack,g.mounts,g.state)
        exe, fds = stack.enter_context(first.sealed_server(g.image, g.target))

        def verify():
            require(writers() == a['writers'] and fw._identity(lock) == inode, 'writer identity drift')
            history(g,a['writers'])
            require(time.time() < a['expires'], 'expired incident')

        verify()
        classification = offline(g,a,exe,fds,env)
        archive.mkdir(mode=0o700)
        life.sync_dir(directory)
        hashes = life.stable_backup(g.mounts,archive)
        manifest = {n:life.manifest(p) for n,p in g.mounts.items()}
        require(life.strict_json(private(archive/'volume-inventory.json')) == manifest, 'archive inventory')
        fw.verify_archives(archive,g.mounts,hashes,manifest)
        record = dict(incident=fw.sha(fw.compact(a)), classification=classification, hashes=hashes,
                      floor=life.file_hash(g.floor), inventory=fw.sha(fw.compact(manifest)))
        life.private_atomic(archive/'incident.json',fw.compact(record),exclusive=True)

        def evidence():
            return snapshots([*fw.files(directory), *fw.files(g.root/'backup'),
                              *(p for root in g.mounts.values() for p in fw.files(root)
                                if p.parent != g.lc or p == lock)])

        pinned = evidence()
        verify()
        stale(g,a)
        require(manifest == {n:life.manifest(p) for n,p in g.mounts.items()} and
                a['inventory'] == fw.snapshot_hash(g.mounts,g.state), 'offline drift')
        # Publish the signed startup barrier *before* retiring stale records.
        life.atomic(g.lc/'process.json', fw.signed(a,'forward'))
        for name in ('held.json','admitted.json'):
            (g.lc/name).unlink()
        life.sync_dir(g.lc)
        process.close()  # retain every writer lock through signed admission
        child = sp.Popen([exe], env=dict(env, **{life.TOKEN_ENV:a['token']}),
                         stdin=sp.DEVNULL, pass_fds=fds)
        # Reap only our own still-private child. Once publication is possible,
        # an ambiguous outcome must never trigger termination of admitted work.
        cleanup = stack.enter_context(ExitStack())
        cleanup.callback(child.wait, timeout=5)
        cleanup.callback(child.kill)
        life.wait_until(lambda: (g.lc/'held.json').exists() or child.poll() is not None, 10)
        held = fw._read(g.lc/'held.json')[1]
        generation = held['generation']
        require(generation != a['generation'] and fw.compact(held) == fw.compact(
            dict(version=1,state='held',generation=generation,pid=child.pid)), 'invalid successor')
        wire = fw.signed(a,'activate',generation,child.pid)
        pending = g.lc/'activation.pending'
        life.atomic(pending,wire,exclusive=True)
        held_files = snapshots(g.lc.iterdir())
        require(set(held_files) == {lock,g.lc/'process.json',g.lc/'held.json',pending},
                'unexpected held evidence')
        fw.before_request(g.lc,child.pid,generation)
        verify()
        challenge = secrets.token_hex(32)
        deadline = time.monotonic()+60
        require(approve(challenge) == challenge, 'activation challenge refused')
        require(offline(g,a,exe,fds,env) == classification and pinned == evidence(), 'evidence drift')
        verify()
        fw.before_request(g.lc,child.pid,generation)
        require(child.poll() is None and life.file_hash(Path('/proc')/str(child.pid)/'exe') == g.target
                and snapshots(g.lc.iterdir()) == held_files and private(pending) == wire and
                time.monotonic() < deadline and time.time() < a['expires'], 'activation drift')
        cleanup.pop_all()
        os.rename(pending,g.lc/'activate.json')
        life.sync_dir(g.lc)
        admitted = g.lc/'admitted.json'
        life.wait_until(admitted.exists,10)
        require(private(admitted) == wire and fw._identity(admitted) == held_files[pending][0][:2]
                and child.poll() is None, 'ambiguous admission')
        return child
