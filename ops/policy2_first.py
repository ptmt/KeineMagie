"""Local Linux first-migration supervisor. Not a host receiver or approval path.

Trusted installation layout: six numbered disposable stores, independent guard
state and backup. Controller input is never executable selection or policy.
"""
from contextlib import contextmanager
import fcntl
import json
import os
import shutil
from pathlib import Path
import stat
import subprocess as sp
import sys
import time

import forward_cutover as fw
import keinemagie_lifecycle as life
from keinemagie_lifecycle import require

PRIOR = '2c063ad55c806cdd2eb6ffb0cff0505192e68d0787b46c2b8de6f434db43351d'
TARGET = '9f25a2ba73a8e705a1edbd1223025aa040b1adf13d9a035714fc327cdb39877d'
POLICY = dict(protocol='first-policy2-restart-1',
              predecessor='2e132740446101887897eccc36d14d3750afd8cb', denied=PRIOR,
              source='86bd783171d675496b253168e109ae05dc07d0f6', only=TARGET,
              image='sha256:33ce60d4e61d9368c859593a4f117083410ca89990c9707e651d235dc99c3b77')


def identity(path):
    info = path.lstat()
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.geteuid() and
            not info.st_mode & 0o077, 'unsafe installation directory')
    return [info.st_dev, info.st_ino]


class Guard:
    def __init__(self, root, hand, image):
        self.root, self.hand, self.image = root, hand, image
        self.mounts = {str(i): str(root/str(i)) for i in range(6)}
        self.state = root/'0'
        self.lc = self.state/'lifecycle'
        self.floor = root/'guard'/'policy2-only.json'

    def binding(self):
        paths = [self.root/'guard', self.root/'backup', *map(Path, self.mounts.values())]
        ids = [identity(p) for p in paths]
        require(len(set(map(tuple,ids))) == len(paths), 'aliased installation')
        return fw.compact(dict(POLICY, directories=ids, process=fw._identity(self.lc/'process.lock'),
                               writers=fw.writer_ids(self.mounts,self.state),
                               subject=fw.sha(fw.compact(self.hand))))

    def candidate(self):
        require(self.hand['validator'] == TARGET and life.file_hash(self.image) == TARGET,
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
        require(life.file_hash(prior) == PRIOR, 'unexpected predecessor')
        record = self.binding()
        with sealed_server(self.image) as (_,fds):
            fw.validate(self.mounts,self.state,f'/proc/{os.getpid()}/fd/{fds[0]}',h)
        require(fw.snapshot_hash(self.mounts,self.state) == h['inventory'] and
                before == fw.before_request(self.lc,h['pid'],h['generation']) and
                life.file_hash(prior) == PRIOR and record == self.binding(), 'preflight drift')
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
        with sealed_server(self.image) as (exe, fds):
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
                life.file_hash(Path('/proc')/str(record['pid'])/'exe') == TARGET,
                'wrong held successor')
        fw.before_request(self.lc,record['pid'],record['generation'])
        require(fw.snapshot_hash(self.mounts,self.state) == self.hand['inventory'], 'held drift')


@contextmanager
def sealed_server(image):
    # Hash the actual immutable bytes executed, not a path reopened after checking.
    fd = os.memfd_create('policy2', os.MFD_ALLOW_SEALING | os.MFD_CLOEXEC)
    with os.fdopen(fd,'wb') as out:
        with fw._open(image) as (source, _):
            shutil.copyfileobj(source,out)
        out.flush()
        fcntl.fcntl(fd, fcntl.F_ADD_SEALS, fcntl.F_SEAL_WRITE | fcntl.F_SEAL_GROW |
                    fcntl.F_SEAL_SHRINK | fcntl.F_SEAL_SEAL)
        exe = '/proc/self/fd/'+str(fd)
        require(life.file_hash(exe) == TARGET, 'unapproved executable snapshot')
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
        with sealed_server(image) as (exe,fds):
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
