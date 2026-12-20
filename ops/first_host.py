"""One protected host entry, no CLI or event-selected adapters."""
from contextlib import contextmanager, AbstractContextManager, ExitStack
from copy import deepcopy
from dataclasses import asdict
import ctypes
import fcntl
import os
from pathlib import Path
import secrets
import subprocess
import time

import release_admission as gate
from release_admission import life, host, sha, compact, require


def external_control() -> AbstractContextManager:
    # Installed 91ce85ea / managedCompose v1 denies Tinyserve writes. Its
    # process-local mutex has no external acquire operation and cannot fence
    # direct Docker, the VM, publication, ingress or host input mutations.
    # No status response, argv switch or operator assertion can upgrade it.
    raise RuntimeError('no durable external exclusion provider for installed guard')


@contextmanager
def reserve():
    """Serialize this service only. Never recycle a slot, even after SIGKILL."""
    root = life.ROOT
    require(root.resolve() == root and root.is_dir(), 'unsafe deployment root')
    fd = os.open(root, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        name = 'first-host.window'
        os.mkdir(name, 0o700, dir_fd=fd)
        os.fsync(fd)
        slot = root / name
        lock = os.open(name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            def check():
                require(os.path.samestat(os.fstat(fd), root.lstat()) and
                        os.path.samestat(os.fstat(lock), slot.lstat()), 'reservation replaced')
            check()
            yield slot, check
        finally:
            os.close(lock)
    finally:
        os.close(fd)


AUTH = '06bd49db9b1bcc5d3e4b3bd53436180f400d94c2c512c2e111e99759d6cfcb8c'
CODEX = '739cda86e15d30a6e2b40cf8dcbbfb988aaf48b305b27065573bb8e9fd41d002'
EVENTS = ['thread.started', 'turn.started', 'item.completed', 'turn.completed']
RISKS = ('publication', 'predecessor', 'stores_and_uncertainty', 'drain_and_activation')


def console():
    require(os.getuid() == os.geteuid() != 0 and os.stat('/dev/console').st_uid == os.getuid()
            and all(os.isatty(i) for i in range(3)) and len({os.ttyname(i) for i in range(3)}) == 1
            and os.tcgetpgrp(0) == os.getpgrp(), 'foreground console required')
    session = ctypes.CDLL('/System/Library/Frameworks/Security.framework/Security').SessionGetInfo
    session.argtypes = [ctypes.c_uint32, ctypes.POINTER(ctypes.c_uint32), ctypes.POINTER(ctypes.c_uint32)]
    sid, flags = ctypes.c_uint32(), ctypes.c_uint32()
    require(session(0xffffffff, ctypes.byref(sid), ctypes.byref(flags)) == 0 and
            flags.value & 0x10 and not flags.value & 0x1001 and
            subprocess.check_output(['/usr/bin/id', '-un']).strip() == b'tinyserve' and
            b'admin' in subprocess.check_output(['/usr/bin/id', '-Gn']).split(), 'GUI admin required')


def confirm(message):
    console()
    require(input(message + ' [да/Нет] ') == 'да', 'cancelled')


def authenticate(digest):
    console()
    binary = Path('/usr/local/libexec/keinemagie/authenticate')
    require(life.digest(digest) and sha(read(binary)) == AUTH, 'wrong GUI helper')
    subprocess.run([str(binary), digest], check=True, timeout=90, stdin=subprocess.DEVNULL,
                   env={'PATH':'/usr/bin:/bin', 'HOME':str(life.HOME)})
    console()


def inspect_request(request, folder):
    binary = Path('/opt/homebrew/lib/node_modules/@openai/codex/node_modules/@openai/'
                  'codex-darwin-arm64/vendor/aarch64-apple-darwin/bin/codex')
    require(sha(read(binary)) == CODEX, 'wrong reviewer')
    folder.mkdir(mode=0o700)
    command = [str(binary), 'exec', '--ignore-user-config', '--ephemeral', '--sandbox', 'read-only',
               '--skip-git-repo-check', '--disable', 'shell_tool', '--disable', 'apps', '--disable',
               'plugins', '--disable', 'memories', '-c', 'project_doc_max_bytes=0', '--json', '-']
    return subprocess.run(command, cwd=folder, input=request, check=True, capture_output=True,
                          timeout=600, env={'PATH':'/opt/homebrew/bin:/usr/bin:/bin',
                                            'HOME':str(life.HOME)}).stdout


def decision(events, challenge, digest):
    seq = [life.strict_json(line) for line in events.splitlines()]
    require([e['type'] for e in seq] == EVENTS and seq[2]['item']['type'] == 'agent_message',
            'unexpected reviewer activity')
    raw = seq[2]['item']['text'].encode()
    doc = life.strict_json(raw)
    life.exact_fields(doc, 'challenge subject_sha256 decision blockers assessments')
    life.exact_fields(doc['assessments'], ' '.join(RISKS))
    require(doc['challenge'] == challenge and doc['subject_sha256'] == digest and
            doc['decision'] == 'APPROVE' and doc['blockers'] == [] and
            all(type(v) is str and v.strip() for v in doc['assessments'].values()),
            'independent review rejected')
    return raw


def transition(config, subject, validator):
    with external_control() as control, ExitStack() as stack:
        installation = gate.installed()
        pins = installation[0]
        args, sub = deepcopy(config), deepcopy(subject)
        # A reserved window cannot be reused. Reject incomplete evidence first;
        # observe() still rechecks the artifact under the reservation.
        pins.match(sub)
        pins.accept(read(args.artifact_evidence))
        handback = host.handback_inputs(args, sub)
        slot, check = stack.enter_context(reserve())
        digest = sha(compact(sub))
        saved = {}
        start, clock = time.time(), time.monotonic()

        def save(name, raw):
            path = slot/name
            life.private_atomic(path, raw, exclusive=True)
            saved[path] = life.input_snapshot(path, private=True)
            require(saved[path][1] == raw, 'staging drift')
            return str(path)

        def fresh():
            check()
            require(host.handback_inputs(args, sub) == handback, 'handback evidence drift')
            require(gate.installed() == installation, 'publication pins changed')
            require(control() is True, 'external exclusion lost')
            require(type(sub['expires']) is int and 1800 < sub['expires']-time.time() and
                    sub['expires']-start <= 5400 and abs(time.time()-start-(time.monotonic()-clock)) < 5,
                    'invalid review window')
            for path, snap in saved.items():
                require(life.input_snapshot(path, private=True) == snap, 'private evidence drift')

        console()
        fresh()
        current = observe(pins, args, sub, validator)
        save('subject.json', compact(sub))
        summary = dict(publication=asdict(pins), predecessor=life.CANONICAL_SOURCE,
                       subject_sha256=digest, expires=sub['expires'], current=asdict(current),
                       uncertainty_count=len(sub['uncertain']), uncertainty_sha256=sha(compact(sub['uncertain'])),
                       nonce=secrets.token_hex(32))
        if handback:
            summary.update(system_guard=sub['guard'], handback_guard=sub['handback_guard'])
        challenge = sha(compact(summary))
        request = (b'Independent technical review only. No tools, files or actions. Reject missing evidence, '
                   b'conditions or unresolved risks. Local checks, not independently recomputed by you: '
                   b'publication CI and receipt identity, activation chain, running predecessor, six read-only '
                   b'mounts and validator with exact inventory and uncertainty pins. This is not a drain. '
                   b'Plan: recheck current state, require GUI consent, v2 attempt before fence, matching drain '
                   b'ACK before TERM, stopped validation, held start, authenticated activation, no rollback. '
                   b'Return JSON only: challenge and subject_sha256 copied exactly, decision APPROVE or BLOCK, '
                   b'blockers array and assessments object with a reason for each key below.\n' +
                   compact(dict(challenge=challenge, keys=RISKS, evidence=summary)))
        save('request.txt', request)
        print(request.decode('ascii'))
        confirm('Отправить показанные данные в Codex для независимой проверки?')
        fresh()
        events = inspect_request(request, slot/'inspector')
        save('events.jsonl', events)
        report = decision(events, challenge, digest)
        report_path = save('report.json', report)
        print(compact(life.strict_json(report)).decode('ascii'))
        confirm('Проверили отчёт и отсутствие оговорок?')
        fresh()
        require(observe(pins, args, sub, validator) == current, 'drift during review')
        fresh()
        ready = time.monotonic()
        confirm('Разрешить остановку доступа и необратимую активацию без отката? ' + digest)
        authenticate(digest)
        fresh()
        require(observe(pins, args, sub, validator) == current, 'post-authentication drift')
        fresh()
        require(time.monotonic()-ready < 120, 'stale confirmation')
        review_bytes = compact(dict(subject_sha256=digest, independent_codex_approved=True,
                                    report=report_path, report_sha256=sha(report)))
        consent = compact(dict(subject_sha256=digest, authorized_maintenance=True))
        envelope = dict(version=2, subject=sub, review=save('review.json', review_bytes),
                        consent=save('consent.json', consent))
        bound = gate.Binding(digest, sha(review_bytes), sha(report), sha(consent), sub['expires'], current)
        bound.check()
        save('dispatch.json', compact(asdict(bound)))
        checks = 0

        @contextmanager
        def hold(binding):
            require(bound == binding, 'unreviewed binding')
            def authorized():
                nonlocal checks
                fresh()
                publication(pins)
                life.guard(args)
                fresh()
                bound.check()
                checks += 1
                return True
            yield authorized

        approval = slot/'approval.json'
        try:
            args.forward_approval = save(approval.name, compact(envelope))
            return gate.migrate_first(args, hold, validator)
        except host.AdmittedReceiptFailure:
            raise
        except BaseException:
            # Before the second live check the runner cannot have been entered.
            # Never destroy ambiguous or admitted evidence, even without an attempt.
            if checks < 2 and approval in saved:
                check()
                life.check_snapshot('pending approval', approval, saved[approval], private=True)
                approval.unlink()
                fd = os.open(slot, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
                try:
                    os.fsync(fd)
                finally:
                    os.close(fd)
            raise
    raise RuntimeError('suppressed protected transition')


def read(path, private=False):
    snap = life.input_snapshot(path, private=private)
    if snap is None:
        raise RuntimeError('missing input')
    return snap[1]


def publication(pins):
    def api(path):
        return life.decoded(['gh', 'api', 'repos/ptmt/KeineMagie/' + path])
    ref = api('git/ref/heads/main')
    require(ref['ref'] == 'refs/heads/main' and ref['object']['type'] == 'commit' and
            ref['object']['sha'] == pins.sha, 'main changed')
    path = 'actions/workflows/server-docker.yml/runs?per_page=100'
    runs = api(path)
    fields = 'id run_number run_attempt workflow_id head_sha head_branch event status conclusion updated_at path'
    rows = [{k: row[k] for k in fields.split()} for row in runs['workflow_runs']]
    total = runs['total_count']
    require(type(total) is int and 0 < total <= 10000, 'invalid workflow count')
    for offset in range(100, total, 100):
        page = api(path + f'&page={offset//100+1}')
        require(page['total_count'] == total, 'workflow history changed')
        rows.extend({k: row[k] for k in fields.split()} for row in page['workflow_runs'])
    require(len(rows) == total == len({row['id'] for row in rows}) and
            sha(compact(dict(total_count=total, workflow_runs=rows))) == pins.history,
            'workflow history changed')
    # Keep the installed history digest stable; validate the raw latest title separately.
    run = runs['workflow_runs'][0]
    life.server_run_base(run)
    life.verify_server_workflow(api(life.SERVER_WORKFLOW_API))
    require(type(run['id']) is int and type(run['run_attempt']) is int and
            run['id'] == pins.ci_run and run['head_sha'] == pins.sha and
            run['run_attempt'] == pins.ci_attempt and run['event'] == 'push' and
            run['head_branch'] == 'main' and run['status'] == 'completed' and
            run['conclusion'] == 'success', 'wrong publication')
    items = api(f'actions/runs/{pins.ci_run}/artifacts?per_page=100')
    require(items['total_count'] == len(items['artifacts']), 'incomplete artifact list')
    item, = [a for a in items['artifacts'] if a['name'] == 'server-image-receipt']
    require(item['id'] == pins.receipt_id and item['workflow_run']['id'] == run['id'] and
            item['expired'] is False and item['digest'] == pins.receipt_digest, 'receipt drift')


def observe(pins, args, sub, validator):
    pins.match(sub)
    require(args.action == 'forward' and args.recover_held is None and args.activation_approval is None
            and args.activate_canonical_owner is None and Path(args.deployment).resolve() == life.ROOT
            and args.sha == sub['sha'] and args.image == sub['image'] and args.ci_run == str(sub['ci_run']),
            'not first forward')
    host.subject_fields(sub)
    host.handback_inputs(args, sub)
    require(life.input_snapshot(life.ROOT/host.ATTEMPT, absent=True) is None, 'attempt consumed')
    pins.accept(read(args.artifact_evidence))
    pins.verify_source(args.source)
    require(sub['guard'] == sha(read(args.guard_installation)), 'host evidence changed')
    require(sub['runner_sha256'] == {name:sha(read(Path(__file__).resolve().parents[1]/name))
                                    for name in host.SOURCES}, 'runner changed')
    life.guard(args)
    publication(pins)

    def capture(path, expected=None):
        data = read(path, private=True)
        require(expected is None or sha(data) == expected, 'activation evidence drift')
        return data

    host.activation_writer(sub, capture, life.ROOT, {})
    containers = host.inspect_all()
    old = host.backend(containers)
    host.check_old(old, sub)
    require(old['State']['Running'] is True, 'not running')
    host.exclusive(containers, old['Mounts'], {old['Id']})
    layer = life.ROOT/'compose.lifecycle.yml'
    require(capture(layer) == capture(life.ROOT/'compose.canonical-recovery.yml'), 'wrong layer')
    baseline = life.effective(args, layer)
    life.verify_live_config(baseline, old)
    require(sha(compact(baseline)) == sub['compose'], 'configuration drift')
    life.worker_idle()
    return gate.preview_linux(old, sub, validator)
