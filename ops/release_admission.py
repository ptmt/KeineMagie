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


# Trusted adapter configuration, never supplied by a publication event.
FIRST = dict(
    sha='590c1eb3b5eae6245520541e09097f122f1cf623', ci_run=50246413590, ci_attempt=1,
    image_id='sha256:6e03dd016a84b05c4cbafe40b5556c069f5a2d703feef522d867a66ffb23a967',
    image='ghcr.io/ptmt/diktat-server@sha256:6e03dd016a84b05c4cbafe40b5556c069f5a2d703feef522d867a66ffb23a967',
    validator='c29dbad6e889d87dd6fbbb36498c20ba4fb7ade64401f544985bf7514516ddf1',
    helper_image='python@sha256:c5ba3deef00c7758561a0f03c26f44f10589263d40e732b8748e0d1f38f6dd89')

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
    require(life.file_hash(validator) == sub['validator'] == FIRST['validator'] and
            sub['helper_image'] == FIRST['helper_image'], 'untrusted preview code')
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
    snapshots = None

    def observe():
        nonlocal snapshots
        require(life.input_snapshot(root / host.ATTEMPT, absent=True) is None, 'attempt consumed')
        sources = {}
        sub, private = host.inputs(args, root, sources)
        require(compact({k: sub[k] for k in FIRST}) == compact(FIRST), 'wrong first publication')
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
        return life.host_runner(args)

    return dispatch(observe, hold, handoff)
