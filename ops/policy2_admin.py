"""Private first-only host adapter. No CLI, approval issuance or rollback."""
from contextlib import contextmanager
from copy import deepcopy
from dataclasses import asdict
import gzip
import secrets
import socket
import stat
import io
import tarfile
import zipfile
from pathlib import Path

import first_host
import policy2_first as first
import recurring_host
import release_admission as gate
from release_admission import life, host, sha, compact, require

POLICY = first.POLICY
IMAGE = 'ghcr.io/ptmt/diktat-server@' + POLICY['image']
CHANGED = {'prior_reader_and_writer_compatible', 'unchanged_store_contract'}
RECEIPT = 'sha256:29e75f63505ccd0ed7f88bb792590310b800483dc088e46fc202b576d00f4359'
RUN = 50479153491


def verify_archive(folder):
    def read(name, digest, size=None):
        raw = (folder/name).read_bytes()
        require('sha256:' + sha(raw) == digest and (size is None or size == len(raw)),
                'archive digest or size mismatch')
        return raw

    def blob(name, desc):
        return read(name, desc['digest'], desc['size'])

    with zipfile.ZipFile(io.BytesIO(read('receipt.zip', RECEIPT))) as archive:
        require(archive.namelist() == ['image-receipt.json'] and
                compact(life.strict_json(archive.read('image-receipt.json'))) == compact(dict(
                    source_sha=POLICY['source'], image=IMAGE, run_id=RUN, run_attempt=1,
                    repository='ptmt/KeineMagie', workflow=life.SERVER_WORKFLOW)), 'wrong publication receipt')
    index = life.strict_json(read('index.json', POLICY['image']))
    child, = [d for d in index['manifests'] if d['platform'] == dict(os='linux', architecture='arm64')]
    manifest = life.strict_json(blob('manifest.json', child))
    config = life.strict_json(blob('config.json', manifest['config']))
    image, = life.strict_json((folder/'inspect.json').read_bytes())
    recurring_host.image_identity(image, dict(image=IMAGE, source_sha=POLICY['source']))
    diffs = config['rootfs']['diff_ids']
    require(config['architecture'] == 'arm64' and config['os'] == 'linux' and
            config['config']['Labels']['org.opencontainers.image.revision'] == POLICY['source'] and
            image['Id'] == POLICY['image'] and image['RootFS']['Layers'] == diffs and
            len(diffs) == len(manifest['layers']), 'wrong runtime image')
    servers = []
    for i, desc in enumerate(manifest['layers']):
        raw = blob('layer'+str(i), desc)
        if raw.startswith(b'\x1f\x8b'):
            raw = gzip.decompress(raw)
        require('sha256:' + sha(raw) == diffs[i], 'wrong unpacked layer')
        with tarfile.open(fileobj=io.BytesIO(raw)) as layer:
            for entry in layer:
                if entry.name.lstrip('./') == 'app/server':
                    require(entry.isfile(), 'nonregular server')
                    stream = layer.extractfile(entry)
                    if stream is None:
                        raise RuntimeError('missing server')
                    servers.append(sha(stream.read()))
    require(servers == [first.TARGET] and life.file_hash(folder/'published') == first.TARGET,
            'different published binary')


def accept(pins, raw):
    # restart-1 describes the installed successor, NOT the transition policy.
    data = life.strict_json(raw)
    require(pins.protocol == 'restart-1' and pins.sha == POLICY['source'] and
            pins.image == IMAGE and pins.image_id == POLICY['image'] and
            pins.validator == first.TARGET and pins.artifact == sha(raw) and
            (pins.ci_run, pins.ci_attempt, pins.receipt_id, pins.receipt_digest) ==
            (RUN, 1, 17306681675, RECEIPT) and
            POLICY['predecessor'] == life.CANONICAL_SOURCE and
            data.get('protocol') == POLICY['protocol'] and data.get('predecessor') == life.CANONICAL_SOURCE and
            data.get('source_sha') == pins.sha and data.get('image') == pins.image and
            data.get('server_sha256') == pins.validator and all(data.get(k) is False for k in CHANGED) and
            all(data.get(k) is True for k in (*recurring_host.CHECKS, 'startup_maintenance_refused',
                'lifecycle_ack', 'startup_intent_handoff', 'prior_rejects_policy2',
                'policy2_liability_preserved', 'target_only_recovery', 'predecessor_snapshot_accepted')
                if k not in CHANGED),
            'missing first-only policy2 acceptance')


# Independent administrator custody. Neither path is supplied by the request.
SOCKET = Path('/Library/Keinemagie/first-authority.sock')
FLOOR = life.ROOT / 'policy2-only.json'


def _exchange(operation, record):
    # The protected directory authenticates the socket endpoint. The service
    # owner must authenticate this client and independently authorize the tuple.
    for directory in SOCKET.parents:
        info = directory.lstat()
        require(stat.S_ISDIR(info.st_mode) and info.st_uid == 0 and not info.st_mode & 0o022,
                'unprotected authority directory')
    endpoint = SOCKET.lstat()
    require(stat.S_ISSOCK(endpoint.st_mode) and endpoint.st_uid == 0, 'untrusted authority')
    request = compact(dict(operation=operation, record=record, nonce=secrets.token_hex(32)))
    with socket.socket(socket.AF_UNIX) as channel:
        channel.settimeout(10)
        channel.connect(str(SOCKET))
        channel.sendall(request + b'\n')
        with channel.makefile('rb') as reply:
            result = reply.readline(1025)
    return result == compact(dict(authorized=True, request_sha256=sha(request))) + b'\n'


def _dispatch(observe, handoff, incident):
    session = secrets.token_hex(32)
    recovery = incident is not None
    if recovery:
        require(life.digest(incident), 'missing incident identity')

    @contextmanager
    def hold(binding):
        # These host-only modules are outside the published runner blob set.
        paths = [Path(__file__).with_name(name+'.py') for name in
                 ('policy2_admin', 'policy2_first', 'release_admission', 'release_window', 'first_host')]
        adapter = {path.name: life.file_hash(path) for path in paths}
        commitment = dict(service=life.SERVICE, policy=POLICY, binding=asdict(binding), adapter=adapter)
        raw = compact(commitment)
        record = dict(commitment, session=session, incident=incident)
        snapshot = life.input_snapshot(FLOOR, private=True, absent=True)
        require((snapshot is not None and snapshot[1] == raw) if recovery else snapshot is None,
                'wrong or consumed first commitment')
        require(_exchange('recover-held' if recovery else 'acquire', record) is True,
                'authenticated per-service authority required')
        checks = 0

        def authorized():
            nonlocal checks, snapshot
            checks += 1
            binding.check()
            if checks == 1:
                return _exchange('check', record)
            require(checks == 2, 'unexpected admission sequence')
            if not recovery:
                life.private_atomic(FLOOR, raw, exclusive=True)
                snapshot = life.input_snapshot(FLOOR, private=True)
                require(snapshot is not None and snapshot[1] == raw and
                        _exchange('commit-target-only', record) is True, 'uncertain commitment')
            # Never release the durable exclusion on EOF, exception or success.
            require(_exchange('readback', record) is True, 'target-only custody not confirmed')
            life.check_snapshot('first commitment', FLOOR, snapshot, private=True)
            require(all(life.file_hash(path) == adapter[path.name] for path in paths), 'adapter drift')
            return True
        yield authorized

    return gate.dispatch(observe, hold, handoff)


def _preview(args, sub, validator):
    root = life.ROOT
    require(life.input_snapshot(root/host.ATTEMPT, absent=True) is None, 'already attempted')
    containers = host.inspect_all()
    old = host.backend(containers)
    host.check_old(old, sub)
    require(old['State']['Running'] is True, 'not running')
    host.exclusive(containers, old['Mounts'], {old['Id']})
    layer = root/'compose.lifecycle.yml'
    require(first_host.read(layer, True) == first_host.read(root/'compose.canonical-recovery.yml', True),
            'different predecessor layer')
    baseline = life.effective(args, layer)
    life.verify_live_config(baseline, old)
    require(sha(compact(baseline)) == sub['compose'], 'configuration drift')
    life.worker_idle()
    current = gate.preview_linux(old, sub, validator)
    volume, = [m['Name'] for m in old['Mounts'] if m['Destination'] == '/app/data']
    preview = life.run(['docker', 'run', '--rm', '--pull=never', '--network=none', '--read-only',
                        '--user', '65532:65532', '--mount',
                        f'type=volume,src={volume},dst=/app/data,volume-nocopy,readonly',
                        '-e', 'HISTORY_PATH=/app/data/history.json', '-e', 'AUTH_PATH=/app/data/auth.json',
                        '-e', life.CANONICAL_FLAG+'=1', '-e', life.CANONICAL_OWNERS+'='+sub['owner'],
                        IMAGE, 'recurring-check'])
    require(preview == b'compatible\n', 'restart-1 preview refused')
    return current


def transition(config, archive):
    """Trusted private process, umask 077. No authority or policy supplied by caller."""
    args = deepcopy(config)
    root = life.ROOT.resolve()
    require(args.action == 'forward' and args.activate_canonical_owner is None and
            args.activation_approval is None and Path(args.deployment).resolve() == root,
            'only first forward or its held recovery')
    installation = gate.installed()
    pins, _ = installation
    verify_archive(Path(archive))
    incident = None
    retained = {}
    if args.recover_held is not None:
        require(bool(args.recover_held), 'missing held request')
        request = first_host.read(args.recover_held, True)
        incident = sha(request)
        retained = {args.recover_held, life.strict_json(request)['report'], root/host.ATTEMPT, FLOOR}
    snapshots = None

    def observe():
        nonlocal snapshots
        sources = {}
        sub, private = host.inputs(args, root, sources)
        pins.match(sub)
        for path in retained:
            private[str(Path(path).absolute())] = life.input_snapshot(path, private=True)
        for path in (args.guard_installation, args.artifact_evidence):
            sources[Path(path).absolute()] = life.input_snapshot(path)
        accept(pins, sources[Path(args.artifact_evidence).absolute()][1])
        pins.verify_source(args.source)
        first_host.publication(pins)
        life.guard(args)
        require(gate.installed() == installation, 'publication drift')

        def raw(path):
            return private[str(Path(path).absolute())][1]
        envelope = life.strict_json(raw(args.forward_approval))
        review = raw(envelope['review'])
        report = raw(life.strict_json(review)['report'])
        if incident is None:
            current = _preview(args, sub, Path(archive)/'published')
        else:
            # Never reclassify the held writer as a new initial observation.
            # host.recover independently verifies proof, attempt and exact held ID.
            require(sha(raw(args.recover_held)) == incident, 'incident drift')
            auth = life.strict_json(raw(args.recover_held))
            marker = life.strict_json(raw(root/host.ATTEMPT))
            require(auth['approved_held_only'] is True and life.digest(auth['attempt']) and
                    auth['subject'] == marker['subject'] == sha(compact(sub)) and
                    auth['attempt'] == marker['attempt'] and raw(auth['report']).strip() and
                    sha(raw(auth['report'])) == auth['report_sha256'], 'wrong held attempt or review')
            current = gate.Current(**life.strict_json(raw(FLOOR))['binding']['current'])
        require(current.inventory == sub['inventory'], 'different inventory')
        require(snapshots is None or snapshots == (private, sources), 'evidence drift')
        snapshots = private, sources
        return gate.Binding(sha(compact(sub)), sha(review), sha(report), sha(raw(envelope['consent'])),
                            sub['expires'], current)

    def handoff():
        if snapshots is None:
            raise RuntimeError('missing snapshots')
        private, sources = snapshots
        for path, snap in private.items():
            life.check_snapshot('private evidence drift', path, snap, private=True)
        for path, snap in sources.items():
            life.check_snapshot('source drift', path, snap)
        require(gate.installed() == installation, 'publication drift')
        # Unmodified pinned runner owns flock, attempt, helper, activation and edge.
        return life.host_runner(args)

    return _dispatch(observe, handoff, incident)
