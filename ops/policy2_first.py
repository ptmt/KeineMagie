"""Local Linux first-migration supervisor. Not a host receiver or approval path.

Trusted installation layout: six numbered disposable stores, independent guard
state and backup. Controller input is never executable selection or policy.
"""
from contextlib import contextmanager
from dataclasses import asdict, dataclass
import fcntl
import json
import os
import shutil
from pathlib import Path
import stat
import subprocess as sp
import sys
import time

import release_admission as gate
import forward_cutover as fw
import keinemagie_lifecycle as life
from keinemagie_lifecycle import require

# Independently provisioned after publication. Never derive this file from
# controller inputs, the local checkout, the archive or an existing floor.
PIN_FILE = Path('/Library/Keinemagie/first-policy2.json')
ADAPTER = ('policy2_admin.py', 'policy2_first.py', 'release_admission.py',
           'release_window.py', 'first_host.py')


@dataclass(frozen=True)
class Installation:
    publication: gate.Publication
    denied: str
    adapter: tuple
    identity: tuple

    @property
    def policy(self):
        p = self.publication
        return dict(protocol='first-policy2-restart-1', predecessor=life.CANONICAL_SOURCE,
                    denied=self.denied, source=p.sha, only=p.validator, image=p.image_id)


def parse(raw, publication, identity):
    data = life.strict_json(raw)
    life.exact_fields(data, 'publication_sha256 predecessor denied adapter')
    require(data['publication_sha256'] == fw.sha(fw.compact(asdict(publication))) and
            publication.image == 'ghcr.io/ptmt/diktat-server@' + publication.image_id and
            data['predecessor'] == life.CANONICAL_SOURCE and life.digest(data['denied']) and
            data['denied'] != publication.validator, 'wrong policy2 publication or prior')
    adapter = data['adapter']
    life.exact_fields(adapter, ' '.join(ADAPTER))
    require(all(life.digest(adapter[name]) and
                life.file_hash(Path(__file__).with_name(name)) == adapter[name]
                for name in ADAPTER), 'wrong policy2 adapter')
    return Installation(publication, data['denied'], tuple(sorted(adapter.items())), identity)


def installed():
    # gate.installed authenticates the common root-owned directory chain.
    publication, source_id = gate.installed()
    require(PIN_FILE.parent == gate.PIN_FILE.parent, 'different policy directory')
    snapshot = life.input_snapshot(PIN_FILE)
    if snapshot is None:
        raise RuntimeError('missing policy2 pins')
    info = PIN_FILE.lstat()
    require(info.st_uid == 0 and info.st_mode == stat.S_IFREG | 0o444 and info.st_nlink == 1,
            'unprotected policy2 pins')
    life.check_snapshot('policy2 pins', PIN_FILE, snapshot)
    return parse(snapshot[1], publication, (source_id, snapshot[0]))


def identity(path):
    info = path.lstat()
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.geteuid() and
            not info.st_mode & 0o077, 'unsafe installation directory')
    return [info.st_dev, info.st_ino]


class Guard:
    def __init__(self, root, hand, image):
        self.installation = installed()
        self.target = self.installation.publication.validator
        self.root, self.hand, self.image = root, hand, image
        self.mounts = {str(i): str(root/str(i)) for i in range(6)}
        self.state = root/'0'
        self.lc = self.state/'lifecycle'
        self.floor = root/'guard'/'policy2-only.json'

    def binding(self):
        require(installed() == self.installation, 'policy2 installation drift')
        paths = [self.root/'guard', self.root/'backup', *map(Path, self.mounts.values())]
        ids = [identity(p) for p in paths]
        require(len(set(map(tuple,ids))) == len(paths), 'aliased installation')
        return fw.compact(dict(self.installation.policy, directories=ids, process=fw._identity(self.lc/'process.lock'),
                               writers=fw.writer_ids(self.mounts,self.state),
                               subject=fw.sha(fw.compact(self.hand))))

    def candidate(self):
        require(installed() == self.installation, 'policy2 installation drift')
        require(self.hand['validator'] == self.target and life.file_hash(self.image) == self.target,
                'rollback or unpinned executable forbidden')
        require(time.time() < self.hand['expires'], 'expired first attempt')

    def check(self):
        self.candidate()
        with fw._open(self.floor) as (stream, _):
            info = os.fstat(stream.fileno())
            require(info.st_mode == stat.S_IFREG | 0o600 and info.st_uid == os.geteuid()
                    and stream.read() == self.binding(), 'invalid policy floor')

    def arm(self):
        self.candidate()
        h = self.hand
        prior = Path('/proc')/str(h['pid'])/'exe'
        before = fw.before_request(self.lc,h['pid'],h['generation'])
        require(life.file_hash(prior) == self.installation.denied, 'unexpected predecessor')
        record = self.binding()
        with sealed_server(self.image, self.target) as (_,fds):
            fw.validate(self.mounts,self.state,f'/proc/{os.getpid()}/fd/{fds[0]}',h)
        require(fw.snapshot_hash(self.mounts,self.state) == h['inventory'] and
                before == fw.before_request(self.lc,h['pid'],h['generation']) and
                life.file_hash(prior) == self.installation.denied and record == self.binding(), 'preflight drift')
        # Never clear this record, including on EOF, failure or successful activation.
        life.private_atomic(self.floor,record,exclusive=True)
        self.check()

    def environment(self, port):
        return dict(HOST='127.0.0.1', PORT=str(port), HISTORY_PATH=str(self.state/'history.json'),
                    AUTH_PATH=str(self.state/'auth.json'), PODCAST_CANONICAL_ADMISSIONS='1',
                    PODCAST_CANONICAL_CONSENTED_OWNERS=self.hand['owner'])

    def launch(self, port):
        """Only a signed, not-yet-consumed v2 intent. Never start a bare writer."""
        self.check()
        require({p.name for p in self.lc.iterdir()} == {'process.json','process.lock'} and
                (self.lc/'process.json').read_bytes() == fw.signed(self.hand,'forward'),
                'no unconsumed forward intent')
        env = self.environment(port)
        with sealed_server(self.image, self.target) as (exe, fds):
            fw.validate(self.mounts,self.state,f'/proc/{os.getpid()}/fd/{fds[0]}',self.hand)
            check_restart(exe, fds, env)
            self.check()
            require(fw.snapshot_hash(self.mounts,self.state) == self.hand['inventory'], 'launch drift')
            life.private_atomic(self.floor.with_name('launch-used'), fw.sha(self.floor.read_bytes()).encode(),
                                exclusive=True)
            env[life.TOKEN_ENV] = self.hand['token']
            return sp.Popen([exe], env=env, pass_fds=fds, stdin=sp.DEVNULL)

    def held(self, record):
        self.check()
        with fw._open(self.floor.with_name('launch-used')) as (stream, _):
            info = os.fstat(stream.fileno())
            require(info.st_mode == stat.S_IFREG | 0o600 and info.st_uid == os.geteuid()
                    and stream.read(65) == fw.sha(self.binding()).encode(), 'invalid launch record')
        require(fw._read(self.lc/'held.json')[1] == record and
                life.file_hash(Path('/proc')/str(record['pid'])/'exe') == self.target,
                'wrong held successor')
        fw.before_request(self.lc,record['pid'],record['generation'])
        require(fw.snapshot_hash(self.mounts,self.state) == self.hand['inventory'], 'held drift')


@contextmanager
def sealed_server(image, target):
    # Hash the actual immutable bytes executed, not a path reopened after checking.
    require(target == installed().publication.validator, 'unapproved executable')
    fd = os.memfd_create('policy2', os.MFD_ALLOW_SEALING | os.MFD_CLOEXEC)
    with os.fdopen(fd,'wb') as out:
        with fw._open(image) as (source, _):
            shutil.copyfileobj(source,out)
        out.flush()
        fcntl.fcntl(fd, fcntl.F_ADD_SEALS, fcntl.F_SEAL_WRITE | fcntl.F_SEAL_GROW |
                    fcntl.F_SEAL_SHRINK | fcntl.F_SEAL_SEAL)
        exe = '/proc/self/fd/'+str(fd)
        require(life.file_hash(exe) == target, 'unapproved executable snapshot')
        yield exe, (fd,)


def check_restart(exe, fds, env):
    result = sp.run([exe,'recurring-check'], env=env, pass_fds=fds, stdin=sp.DEVNULL,
                    capture_output=True, timeout=10)
    require(result.returncode == 0 and result.stdout == b'compatible\n', 'restart-1 preflight failed')


def supervise(root, image):
    """Independent local gate around the unmodified positive-drain helper.

    This is a private pipe, not an authority interface. No controller switch can
    select a rollback branch. Never infer a decision from pipe closure.
    """
    identity(root/'guard')
    lock = os.open(root/'guard', os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        hand = life.strict_json(sys.stdin.readline())
        action = hand.pop('command')
        require(action in ('observe','recover'), 'not a first transition')
        guard = Guard(root,hand,image)
        guard.candidate()
        if action == 'recover':
            guard.check()
        with sealed_server(image, guard.target) as (exe,fds):
            serve(guard,action,exe,fds)
    finally:
        os.close(lock)


def serve(guard, action, exe, fds):
    root, hand = guard.root, guard.hand
    args = [sys.executable,'-B',Path(fw.__file__),guard.state,root/'backup',
            json.dumps(guard.mounts),f'/proc/{os.getpid()}/fd/{fds[0]}']
    with sp.Popen(args,stdin=sp.PIPE,stdout=sp.PIPE,env={'HOME':str(root)}) as helper:
        ready = life.helper_send(helper,dict(hand,command=action),30)
        require(ready == {'ready':True}, 'failed forward preview')
        check_restart(exe,fds,guard.environment(0))
        if action == 'observe':
            guard.arm()
        guard.check()
        fw.emit(ready)
        held = None
        while True:
            request = life.strict_json(sys.stdin.readline())
            command = request['command']
            guard.check()
            if command == 'activate':
                require(held is not None, 'no verified held process')
                guard.held(held)
            # The helper independently enforces exact order, authenticated
            # archives, writer locks, challenges and expiration at commit.
            reply = life.helper_send(helper,request,30)
            if command == 'held':
                held = reply['held']
                guard.held(held)
            if command == 'activate':
                require(helper.wait(timeout=5) == 0, 'ambiguous activation')
                fw.emit(reply)
                return
            fw.emit(reply)


if __name__ == '__main__':
    os.umask(0o077)
    supervise(Path(sys.argv[1]),Path(sys.argv[2]))
