"""Protected host policy. No CLI, credential issuance, historical reconciliation or retries."""
from dataclasses import dataclass
from pathlib import Path
import time
import re
import subprocess
from copy import deepcopy
import keinemagie_lifecycle as life

import forward_cutover as fw
import forward_host as host
import release_window
from forward_cutover import compact, sha, require


@dataclass(frozen=True)
class Current:
    inventory: str
    writers: str
    constraints: str
    process: str


def inspect_current(mounts, state, validator, pins):
    """Trusted Linux observer only. No inference of review pins or drain from idle stores."""
    require(len(mounts) == 6 and str(state) in mounts.values() and
            len({(p.stat().st_dev, p.stat().st_ino) for p in map(Path, mounts.values())}) == 6,
            'six different volumes required')
    root = state / 'lifecycle'
    def running():
        require({p.name for p in root.iterdir()} == {'process.lock', 'process.json'},
                'not an initial running writer')
        return fw.before_request(root, 1, pins['generation'])
    request = running()
    observed = release_window.observe(mounts, state, validator, pins)
    require(request == running(), 'process changed during validation')
    return Current(sha(observed.inventory), sha(observed.writers), sha(observed.constraints),
                   sha(compact([request.inode, sha(request.running)])))


@dataclass(frozen=True)
class Binding:
    subject: str
    review: str
    report: str
    consent: str
    expires: int
    current: Current

    def check(self):
        require(type(self.expires) is int and time.time() < self.expires, 'expired subject')
        require(type(self.current) is Current and all(map(fw.digest, (
            self.subject, self.review, self.report, self.consent, self.current.inventory,
            self.current.writers, self.current.constraints, self.current.process))), 'invalid binding')


def dispatch(observe, hold, handoff):
    """Internal trusted adapters only. hold authenticates evidence and owns exclusion.

    Never accept adapters, credentials or command arguments from a webhook. The
    durable lifecycle, not this in-memory gate, consumes attempts and owns drain.
    """
    frozen = observe()
    frozen.check()
    with hold(frozen) as authorized:
        require(authorized() is True, 'missing authority')
        latest = observe()
        latest.check()
        require(frozen == latest, 'current evidence drift')
        require(authorized() is True, 'lost authority')
        frozen.check()
        return handoff()
    raise RuntimeError('authority context suppressed a failure')


# Root provisions this independently after exact-image acceptance. No event,
# subject, environment variable or parser namespace can select the trust root.
PIN_FILE = Path('/Library/Keinemagie/first-publication.json')


@dataclass(frozen=True)
class Publication:
    sha: str
    ci_run: int
    ci_attempt: int
    image: str
    image_id: str
    validator: str
    helper_image: str
    artifact: str
    history: str
    receipt_id: int
    receipt_digest: str
    protocol: str

    @classmethod
    def parse(cls, raw):
        data = life.strict_json(raw)
        life.exact_fields(data, ' '.join(cls.__annotations__))
        pins = cls(**data)
        require(pins.protocol == 'restart-1' and life.digest(pins.sha, 40) and
                pins.sha not in (life.CANONICAL_SOURCE, '590c1eb3b5eae6245520541e09097f122f1cf623') and
                all(type(n) is int and n > 0 for n in (pins.ci_run, pins.ci_attempt, pins.receipt_id)) and
                all(life.digest(v) for v in (pins.validator, pins.artifact, pins.history)) and
                all(type(v) is str and re.fullmatch(re.escape(prefix)+'sha256:[0-9a-f]{64}', v)
                    for prefix,v in (('ghcr.io/ptmt/diktat-server@', pins.image), ('', pins.image_id),
                                     ('python@', pins.helper_image), ('', pins.receipt_digest))),
                'invalid first publication')
        return pins

    def verify_source(self, checkout):
        # The recurring installation must be constructible from this very commit.
        import recurring_host
        base = Path(__file__).resolve().parents[1]
        for name in sorted(recurring_host.PINNED):
            committed = life.run(['git', '--no-replace-objects', '-C', str(checkout),
                                  'show', self.sha + ':' + name])
            require(committed == (base/name).read_bytes(), 'wrong restart-1 source')

    def accept(self, raw):
        require(sha(raw) == self.artifact, 'wrong acceptance evidence')
        evidence = life.strict_json(raw)
        require(evidence.get('protocol') == self.protocol and evidence.get('source_sha') == self.sha and
                evidence.get('image') == self.image and evidence.get('server_sha256') == self.validator and
                all(evidence.get(k) is True for k in (
                    'arm64_oci_and_server', 'exact_source_build', 'preservation_fixtures', 'no_paid_calls',
                    'signed_idle_and_conditional_fence', 'generation_drain_ack', 'forward_held',
                    'authenticated_activation', 'controller_death', 'repeated_upgrade')),
                'missing restart-1 acceptance')

    def subject(self):
        return {k: getattr(self,k) for k in
                'sha ci_run ci_attempt image image_id validator helper_image artifact'.split()}

    def match(self, sub):
        expected = self.subject()
        require(compact({k:sub.get(k) for k in expected}) == compact(expected), 'wrong first publication')


def installed():
    import stat
    for directory in PIN_FILE.parents:
        info = directory.lstat()
        require(stat.S_ISDIR(info.st_mode) and info.st_uid == 0 and not info.st_mode & 0o022,
                'unprotected publication directory')
    snapshot = life.input_snapshot(PIN_FILE)
    if snapshot is None:
        raise RuntimeError('missing publication')
    identity, raw = snapshot
    info = PIN_FILE.lstat()
    require(info.st_uid == 0 and stat.S_IMODE(info.st_mode) == 0o444 and info.st_nlink == 1,
            'unprotected publication file')
    life.check_snapshot('publication', PIN_FILE, (identity,raw))
    return Publication.parse(raw), identity


_OBSERVER = """
import os, sys
sys.path.insert(0, '/ops')
from release_admission import life, inspect_current, Path, compact, require
mounts, pins = life.strict_json(sys.stdin.buffer.read())
require(all(os.statvfs(p).f_flag & os.ST_RDONLY for p in mounts.values()), 'writable mount')
result = inspect_current(mounts, Path('/state'), Path('/validator'), pins)
sys.stdout.buffer.write(compact(vars(result)))
"""


def preview_linux(old, sub, validator):
    publication, _ = installed()
    publication.match(sub)
    require(life.file_hash(validator) == publication.validator, 'untrusted preview code')
    command = ['docker', 'run', '--rm', '--pull=never', '-i', '--network=none', '--read-only',
               '--cap-drop=ALL', '--cap-add=DAC_READ_SEARCH', '--security-opt=no-new-privileges']
    for src, dst in ((Path(__file__).parent, '/ops'), (Path(validator), '/validator')):
        require(',' not in str(src.resolve()), 'invalid preview path')
        command.extend(['--mount', f'type=bind,src={src.resolve()},dst={dst},readonly'])
    pins = {k: sub[k] for k in ('owner', 'generation', 'inventory', 'uncertain', 'validator')}
    key = host.environment(old).get('PROVIDER_KEY_FILE')
    pins['provider_key'] = None
    roots = {}
    for volume in old['Mounts']:
        name, dest = volume['Name'], volume['Destination']
        require(volume['Type'] == 'volume' and re.fullmatch('[a-zA-Z0-9_-]+', name), 'bad volume')
        if key and dest.startswith('/run/') and str(Path(key).parent) == dest:
            pins['provider_key'] = name + '/' + Path(key).name
        root = '/state' if dest == '/app/data' else '/volumes/' + name
        roots[name] = root
        command.extend(['--mount', f'type=volume,src={name},dst={root},readonly,volume-nocopy'])
    require(not key or pins['provider_key'], 'unknown provider key volume')
    command.extend([sub['helper_image'], 'python', '-IB', '-c', _OBSERVER])
    result = subprocess.run(command, input=compact([roots, pins]), capture_output=True, timeout=180)
    require(result.returncode == 0 and not result.stderr, 'preview failed')
    observed = Current(**life.strict_json(result.stdout))
    require(observed.inventory == pins['inventory'] and observed.constraints == sha(compact(pins)),
            'different snapshot')
    return observed


def migrate_first(config, hold, validator):
    """Called in a private, umask 077 service process with trusted host configuration."""
    args = deepcopy(config)
    root = life.ROOT.resolve()
    require(args.action == 'forward' and args.recover_held is None and
            args.activate_canonical_owner is None and args.activation_approval is None and
            Path(args.deployment).resolve() == root, 'initial forward only')
    installation = installed()
    snapshots = None

    def observe():
        nonlocal snapshots
        require(life.input_snapshot(root / host.ATTEMPT, absent=True) is None, 'attempt consumed')
        sources = {}
        sub, private = host.inputs(args, root, sources)
        require(installed() == installation, 'publication pins changed')
        installation[0].match(sub)
        artifact = life.input_snapshot(args.artifact_evidence)
        if artifact is None:
            raise RuntimeError('missing acceptance evidence')
        sources[Path(args.artifact_evidence).absolute()] = artifact
        installation[0].accept(artifact[1])
        installation[0].verify_source(args.source)
        def raw(path):
            return private[str(Path(path).absolute())][1]
        envelope = life.strict_json(raw(args.forward_approval))
        review = raw(envelope['review'])
        report = raw(life.strict_json(review)['report'])
        consent = raw(envelope['consent'])
        old = host.backend(host.inspect_all())
        host.check_old(old, sub)
        require(old['State']['Running'] is True, 'not running')
        current = preview_linux(old, sub, validator)
        require(not snapshots or snapshots == (private, sources), 'evidence identity drift')
        snapshots = private, sources
        return Binding(sha(compact(sub)), sha(review), sha(report), sha(consent), sub['expires'], current)

    def handoff():
        # External exclusion spans the runner's own capture and every lifecycle stage.
        if snapshots is None:
            raise RuntimeError('no reviewed snapshot')
        private, sources = snapshots
        for path, snap in private.items():
            life.check_snapshot('private evidence', path, snap, private=True)
        for path, snap in sources.items():
            life.check_snapshot('source evidence', path, snap)
        require(installed() == installation, 'publication pins changed')
        return life.host_runner(args)

    return dispatch(observe, hold, handoff)
