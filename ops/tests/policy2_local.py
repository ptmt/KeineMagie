"""Opt-in isolated ARM64 test; see POLICY2_FIRST.md. No service access."""
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import subprocess as sp
import sys
import tempfile
import time
import unittest
import urllib.error
import urllib.request

OPS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(OPS))
from policy2_archive import PINS, fixture, patch as fixture_patch
import policy2_first as supervisor
import forward_cutover as fw
import keinemagie_lifecycle as life

BIN = OPS.parent
NEW, OLD = BIN/'published', BIN/'prior'


ROOT = Path('/lab/root')


def engine(operation):
    # Fixed verbs over docker exec stdin/stdout, never a mounted Docker socket.
    print(operation, flush=True)
    return json.loads(sys.stdin.readline())


def writer(role):
    import policy2_first as first
    env = json.loads((ROOT/'env').read_bytes())
    if role == 'prior':
        os.execve(OLD, [str(OLD)], env)
    hand = json.loads((ROOT/'hand').read_bytes())
    guard = first.Guard(ROOT, hand, NEW)
    guard.environment = lambda port: env
    child = guard.launch(8787)
    (ROOT/'successor').write_text(str(child.pid))
    sys.exit(child.wait())


class Migration(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = root = Path(temp.name)
        self.docker = self._testMethodName == 'test_host_cutover'
        self.address = '127.0.0.1'
        if self.docker:
            self.root = root = ROOT
            self.address = life.NAME
        self.mounts = {str(i): str(root/str(i)) for i in range(6)}
        self.state = state = root/'0'
        self.lc = state/'lifecycle'
        self.jobs = state/'podcasts/jobs.json'
        for path in [*map(Path, self.mounts.values()), root/'backup', root/'guard']:
            path.mkdir(mode=0o700, exist_ok=self.docker)
        self.jobs.parent.mkdir()
        with socket.socket() as sock:
            sock.bind(('127.0.0.1', 0))
            self.port = str(sock.getsockname()[1])
        if self.docker:
            self.port = '8787'
        self.env = dict(HOST='127.0.0.1', PORT=self.port, HISTORY_PATH=str(state/'history.json'),
                        AUTH_PATH=str(state/'auth.json'), PODCAST_CANONICAL_ADMISSIONS='1',
                        PODCAST_CANONICAL_CONSENTED_OWNERS='synthetic')
        self.auth('synthetic')

    def auth(self, owner):
        (self.state/'auth.json').write_text(json.dumps({'users':{'https://appleid.apple.com\x00test':owner},'sessions':{}}))
        self.env['PODCAST_CANONICAL_CONSENTED_OWNERS'] = owner

    def health(self):
        try:
            with urllib.request.urlopen('http://'+self.address+':'+self.port+'/health', timeout=.3) as reply:
                return reply.status == 200
        except OSError:
            return False

    def watch(self, child):
        def cleanup():
            if child.poll() is None:
                child.kill()
            child.wait(timeout=5)
            for f in (child.stdout, child.stderr, child.stdin):
                if f:
                    f.close()
        self.addCleanup(cleanup)
        return child

    def predecessor(self, paid=False):
        self.jobs.write_bytes((BIN/'fixture.json').read_bytes())
        owner = 'synthetic'
        if paid:
            owner = json.loads((BIN/'jobs.json').read_bytes())['jobs'][0]['owner']
            self.auth(owner)
            self.jobs.write_bytes(b'{"jobs":[],"budgets":{}}')
        self.receipt = self.state/'providers/translation-receipts'/fw.sha(owner.encode())/('b'*64+'.json')
        self.receipt.parent.mkdir(parents=True)
        self.receipt.write_text(json.dumps(dict(digest='c'*64)))
        if self.docker:
            self.env.update(HOST='0.0.0.0', **{life.TOKEN_ENV:secrets.token_hex(32)})
            (ROOT/'env').write_text(json.dumps(self.env))
            self.old_id = engine('prior')
            self.new_id = None
        else:
            self.old = self.watch(sp.Popen([OLD], env=self.env))
        life.wait_until(self.health, 5)
        proc = json.loads((self.lc/'process.json').read_bytes())
        for path in (self.receipt.parent/'admission.lock', self.state/'auth.json.lock',
                     self.jobs.parent/'jobs.json.worker', self.jobs.parent/'jobs.json.feed-worker'):
            path.touch(mode=0o600, exist_ok=True)
        uncertain = (self.receipt,) if paid else (self.jobs,self.receipt)
        self.hand = dict(owner=owner, uid=os.geteuid(), provider_key=None, expires=int(time.time())+600,
                         attempt=secrets.token_hex(32), token=secrets.token_hex(32), generation=proc['generation'],
                         pid=proc['pid'] if self.docker else self.old.pid, inventory=fw.snapshot_hash(self.mounts,self.state), validator=life.file_hash(NEW),
                         uncertain={'0/'+str(p.relative_to(self.state)):life.file_hash(p) for p in uncertain})

    def test_floor(self):
        self.predecessor()
        import policy2_first as first
        guard = first.Guard(self.root, self.hand, NEW)
        with self.assertRaisesRegex(RuntimeError,'uncertainty|historical source'):
            first.Guard(self.root, dict(self.hand,uncertain={}), NEW).arm()
        self.assertTrue(self.health())
        self.assertFalse(guard.floor.exists())
        guard.arm()
        with self.assertRaises(FileExistsError):
            guard.arm()
        for image in (OLD, BIN/'fixtures/next'):
            with self.assertRaisesRegex(RuntimeError, 'forbidden'):
                first.Guard(self.root, self.hand, image).check()
        guard.floor.write_bytes(b'{}')
        with self.assertRaisesRegex(RuntimeError, 'floor'):
            guard.check()

    def test_host_cutover(self):
        # Real admission dispatch, forward_host controller, helper and writers.
        # Only the disposable lab shares a PID namespace across writers and helper.
        from contextlib import ExitStack
        from http.server import BaseHTTPRequestHandler, HTTPServer
        from threading import Thread
        from types import SimpleNamespace
        from unittest.mock import patch
        import shutil
        import policy2_first as first
        import policy2_admin as admin
        host, gate = admin.host, admin.gate
        self.predecessor()
        before = fw.inventory(self.mounts, self.state)
        receipt = self.root/'backup'
        args = SimpleNamespace(deployment=self.root, wait_seconds=15, image=PINS.image,
                               sha=PINS.sha)
        sub = dict(self.hand, runner_sha256={}, helper_image='synthetic', image_id=PINS.image_id)
        old, helper = engine('inspect')
        self.assertEqual(old['Id'], self.old_id)
        self.assertEqual(set(old['NetworkSettings']['Networks']), {life.PRIVATE,life.EDGE})
        life.save(receipt/'containers.before.json', [old,helper])
        stages = []
        floor = self.root/'admin-floor'
        key = secrets.token_hex(32)
        worker_token = self.root/'worker-token'
        worker_token.write_text(key)
        requests = []
        class Ready(BaseHTTPRequestHandler):
            def do_GET(handler):
                allowed = (handler.path == '/internal/podcast/ready' and
                           handler.headers.get('Authorization') == 'Bearer '+key)
                requests.append(allowed)
                handler.send_response(200 if allowed else 403)
                handler.end_headers()
                if allowed:
                    handler.wfile.write(b'{"version":1,"ready":true,"capacity":1}')
        worker = HTTPServer(('0.0.0.0', 0), Ready)
        self.addCleanup(worker.server_close)
        self.addCleanup(worker.shutdown)
        Thread(target=worker.serve_forever, daemon=True).start()

        def inspect():
            return engine('inspect')

        def pid(c):
            if c['Id'] == old['Id']:
                return self.hand['pid']
            life.wait_until((ROOT/'successor').exists, 10)
            return int((ROOT/'successor').read_text())

        def environment(c):
            if c['Id'] == old['Id']:
                return self.env
            data = (Path('/proc')/str(pid(c))/'environ').read_bytes()
            return dict(item.split('=',1) for item in data.decode().split('\0') if item)

        def command(argv):
            if argv[0] == 'curl':
                route = 'health' if argv[-1].endswith('/health') else 'private'
                return str(engine('probe')[route]).encode()
            if argv[1] == 'network':
                self.assertEqual(argv[3:], [life.EDGE,inspect()[0]['Id']])
                self.assertTrue(floor.exists())
                return engine(argv[2]).encode()
            if argv[1] == 'kill':
                self.assertEqual(argv[-1], old['Id'])
                if argv[2] == '--signal=TERM':
                    self.assertTrue((self.lc/'complete.json').exists())
                return engine(argv[2].split('=')[1]).encode()
            self.assertEqual(argv[-4], host.READY_CLIENT)
            return sp.check_output([sys.executable,'-c',*argv[-4:]])

        def decoded(argv):
            if argv[1] == 'inspect':
                return [inspect()[1]]
            if argv[1] in ('network','volume'):
                return engine('private' if argv[1]=='network' else 'volumes')
            life.wait_until(self.health, 5)
            with self.assertRaises(urllib.error.HTTPError) as error:
                urllib.request.urlopen('http://'+self.address+':8787/v1/history', timeout=2)
            return dict(health=200, private=error.exception.code)

        def launch(*args, **kwargs):
            self.assertEqual(len(list(receipt.glob('*.tar'))), 6)
            self.hand['attempt'] = json.loads((ROOT/host.ATTEMPT).read_bytes())['attempt']
            env = dict(first.Guard(ROOT,self.hand,NEW).environment(8787), HOST='0.0.0.0',
                       PODCAST_WORKER_TOKEN_FILE=str(worker_token),
                       PODCAST_WORKER_URL='http://'+life.WORKER+':'+str(worker.server_port))
            (ROOT/'env').write_text(json.dumps(env))
            (ROOT/'hand').write_text(json.dumps(self.hand))
            self.new_id = engine('published')
            self.assertNotEqual(self.new_id,old['Id'])

        def compare(prior,current,image,sha,token,policy):
            self.assertEqual(current['Id'],self.new_id)
            self.assertEqual(current['Image'],prior['Image'])  # cached Python harness
            self.assertEqual(environment(current)[life.TOKEN_ENV],token)
            self.assertEqual(life.file_hash(Path('/proc')/str(pid(current))/'exe'),PINS.validator)
            mounts = lambda c: {m['Destination']:m['Name'] for m in c['Mounts'] if m['Type']=='volume'}
            self.assertEqual(mounts(prior),mounts(current))

        exclusive = host.exclusive
        with ExitStack() as stack:
            def stub(module, name, **options):
                return stack.enter_context(patch.object(module, name, **options))
            stack.enter_context(patch.object(admin, 'FLOOR', floor))
            stub(admin, '_exchange', return_value=True)
            stub(host,'prepare_validator',side_effect=lambda folder, sub: shutil.copy(NEW, folder/'validator'))
            stub(host,'helper_command',return_value=[sys.executable,'-B',OPS/'tests/policy2_archive.py',self.root,NEW])
            stub(host,'inspect_all',side_effect=inspect)
            stub(host,'server_pid',side_effect=pid)
            stub(host,'environment',side_effect=environment)
            # The observer also hosts the synthetic worker and lock holder.
            stub(host,'exclusive',side_effect=lambda cs,ms,ids: exclusive(cs,ms,ids|{helper['Id']}))
            stub(host,'check_old',side_effect=lambda c,*_: self.assertEqual(c['Id'],old['Id']))
            stub(life,'compare_container',side_effect=compare)
            stub(life,'edge_probe',side_effect=lambda _: self.assertEqual(engine('probe'),dict(health=200, private=401)))
            stub(life,'worker_idle')
            stub(life,'compose',side_effect=launch)
            stub(host,'run',side_effect=command)
            stub(host,'decoded',side_effect=decoded)
            def observe():
                pins = {k:sub[k] for k in ('owner','generation','inventory','uncertain','validator','provider_key')}
                actual = fw.before_request
                with patch.object(fw, 'before_request', side_effect=lambda root,pid,g: actual(root,self.hand['pid'],g)):
                    current = gate.inspect_current(self.mounts,self.state,NEW,pins)
                return gate.Binding(fw.sha(fw.compact(sub)), '1'*64, '2'*64, '3'*64, sub['expires'], current)
            def handoff():
                host.cutover(args,sub,receipt,old,None,self.hand['token'],lambda: self.assertTrue(floor.exists()),
                             lambda: None, stages.append)
            admin._dispatch(observe, handoff, None)
            self.assertEqual(stages[-1], 'forward-monitored')
            self.assertTrue(requests and all(requests))
            self.assertEqual(len([m for m in old['Mounts'] if m['Destination'] in self.mounts.values()]), 6)
            self.assertEqual(set(host.backend(host.inspect_all())['NetworkSettings']['Networks']),
                             {life.PRIVATE, life.EDGE})
            verified = json.loads((receipt/'verified.json').read_bytes())
            self.assertTrue(verified['no_rollback'])
            self.assertEqual(verified['container_id'], self.new_id)
            self.assertNotEqual(verified['generation'], self.hand['generation'])
            self.assertEqual(before, fw.inventory(self.mounts, self.state))
            self.assertTrue(self.health())
            with self.assertRaisesRegex(RuntimeError,'forbidden'):
                first.Guard(self.root, self.hand, OLD).launch(self.port)

    def test_controller_loss(self):
        self.migrate(False)

    def test_floor_loss_before_commit(self):
        self.migrate(True)

    def test_dead_admitted(self):
        self.migrate(False, paid='admit')

    def test_dead_refused_challenge(self):
        self.migrate(False, paid='refuse')

    def test_dead_evidence_drift(self):
        self.migrate(False, paid='drift')

    def migrate(self, break_floor, paid=''):
        self.predecessor(bool(paid))
        import policy2_first as first
        before = fw.inventory(self.mounts,self.state)
        guard = first.Guard(self.root,self.hand,NEW)
        # The controller owns the only write end to the actual helper. Its
        # death closes the pipe, not the supervisor's independent policy.
        bridge = """import subprocess,sys
p=subprocess.Popen(sys.argv[1:],stdin=subprocess.PIPE)
for line in sys.stdin.buffer:
    p.stdin.write(line); p.stdin.flush()
"""
        def controller(action):
            c = self.watch(sp.Popen([sys.executable,'-c',bridge,sys.executable,'-B',OPS/'tests/policy2_archive.py',
                                    self.root,NEW],
                                   stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.PIPE))
            def send(command,**fields):
                return life.helper_send(c,dict(command=command,**fields),10)
            self.assertTrue(send(action,**self.hand)['ready'])
            return c,send

        def lose(c):
            c.kill()
            self.assertEqual(c.wait(timeout=5),-signal.SIGKILL)
            import select
            self.assertTrue(select.select([c.stdout],[],[],5)[0])
            self.assertEqual(c.stdout.read(),b'')
            self.assertFalse(self.health())
            self.assertFalse((self.lc/'activate.json').exists())
            with self.assertRaisesRegex(RuntimeError,'forbidden'):
                first.Guard(self.root,self.hand,OLD).launch(self.port)
            self.assertEqual(before,fw.inventory(self.mounts,self.state))

        c,send = controller('observe')
        guard.check()
        self.old.send_signal(signal.SIGUSR1)
        life.wait_until(lambda:(self.lc/'complete.json').exists(),5)
        self.assertTrue(send('ack')['ack'])
        self.assertTrue(send('confirm')['ack'])
        self.old.terminate()
        self.assertEqual(self.old.wait(timeout=5),0)
        self.assertEqual(len(send('backup')['hashes']),6)
        intent = send('handoff')['intent']
        guard.check()
        self.assertTrue(send('publish-intent',intent=intent)['cleared'])
        lose(c)
        c,send = controller('recover')
        guard = first.Guard(self.root,self.hand,NEW)
        child = self.watch(guard.launch(self.port))
        held = send('held')['held']
        self.assertEqual(held['pid'],child.pid)
        used = guard.floor.with_name('launch-used')
        preserved = used.read_bytes()
        used.write_bytes(b'wrong')
        with self.assertRaisesRegex(RuntimeError,'launch record'):
            guard.held(held)
        used.write_bytes(preserved)
        challenge = send('prepare',held=held)['challenge']
        lose(c)
        self.assertTrue((self.lc/'activation.pending').exists())
        c,send = controller('recover')
        self.assertEqual(send('held')['held'],held)
        fresh = send('prepare',held=held)['challenge']
        self.assertNotEqual(challenge,fresh)
        guard.held(held)
        if break_floor:
            guard.floor.unlink()
            assert c.stdin is not None
            c.stdin.write(fw.compact(dict(command='activate',challenge=fresh))+b'\n')
            c.stdin.close()
            self.assertEqual(c.wait(timeout=5),0)
            assert c.stdout is not None
            self.assertEqual(c.stdout.read(),b'')
            assert c.stderr is not None
            self.assertIn(b'policy2-only.json',c.stderr.read())
            self.assertFalse((self.lc/'activate.json').exists())
            self.assertFalse((self.lc/'admitted.json').exists())
            self.assertTrue((self.lc/'activation.pending').exists())
            self.assertFalse(self.health())
            return
        self.assertTrue(send('activate',challenge=fresh)['published'])
        assert c.stdin is not None
        c.stdin.close()
        self.assertEqual(c.wait(timeout=5),0)
        life.wait_until(self.health,5)
        self.assertEqual((self.lc/'admitted.json').read_bytes(),fw.signed(self.hand,'activate',held['generation'],child.pid))
        self.assertEqual(before,fw.inventory(self.mounts,self.state))
        guard.check()
        if paid:
            return self.crash(guard, child, held, paid)
        child.send_signal(signal.SIGUSR1)
        life.wait_until(lambda:(self.lc/'complete.json').exists(),5)
        child.terminate()
        self.assertEqual(child.wait(timeout=5),0)
        self.assertEqual(life.positive_ack_generation(self.state),held['generation'])
        self.assertEqual(before,fw.inventory(self.mounts,self.state))
        with self.assertRaisesRegex(RuntimeError,'forbidden'):
            first.Guard(self.root,self.hand,OLD).launch(self.port)

    def crash(self, guard, child, held, mode):
        import fcntl
        import policy2_recovery as recovery
        # Simulate post-admission use with an actual Go-produced lost-ACK journal.
        quota = self.state/'providers/quotas'/(fw.sha(self.hand['owner'].encode())+'.json')
        quota.parent.mkdir(parents=True)
        for suffix in ('.lock', '.active'):
            Path(str(quota)+suffix).touch(mode=0o600)
        life.atomic(quota, (BIN/'quota.json').read_bytes())
        life.atomic(self.jobs, (BIN/'jobs.json').read_bytes())
        before = fw.inventory(self.mounts,self.state)
        incident = dict(pid=child.pid, generation=held['generation'], owner=self.hand['owner'],
                        expires=int(time.time())+120, token=secrets.token_hex(32),
                        attempt=secrets.token_hex(32), inventory=fw.sha(fw.compact(before)),
                        writers=fw.writer_ids(self.mounts,self.state),
                        uncertain={'0/'+str(p.relative_to(self.state)):life.file_hash(p)
                                   for p in (self.jobs,self.receipt)})
        stale = {p.name:p.read_bytes() for p in self.lc.iterdir()}
        original = recovery.snapshots([guard.floor,guard.floor.with_name('launch-used'),
                                       *fw.files(self.root/'backup')])
        with self.assertRaises(BlockingIOError):
            recovery.recover(guard,incident,self.port,self.fail)
        self.assertTrue(self.health())
        child.kill()
        self.assertEqual(child.wait(timeout=5),-signal.SIGKILL)
        self.assertFalse(self.health())
        archive = self.root/'guard'/incident['attempt']
        def refuse(reason, **changes):
            with self.assertRaisesRegex(RuntimeError,reason):
                recovery.recover(guard,dict(incident,**changes),self.port,self.fail)
            self.assertFalse(archive.exists())
            self.assertEqual(stale,{p.name:p.read_bytes() for p in self.lc.iterdir()})

        admitted = self.lc/'admitted.json'
        admitted.write_bytes(fw.signed(incident,'activate',held['generation'],child.pid))
        with self.assertRaisesRegex(RuntimeError,'invalid prior admission'):
            recovery.recover(guard,incident,self.port,self.fail)
        admitted.write_bytes(stale['admitted.json'])
        self.assertFalse(archive.exists())
        refuse('expired', expires=0)
        refuse('wrong dead generation', generation=secrets.token_urlsafe(32))
        refuse('reused', token=self.hand['token'])
        refuse('incident', owner='other')
        refuse('uncertainty', uncertain=self.hand['uncertain'])
        refuse('identity', writers={})
        with Path(str(quota)+'.active').open('rb') as f:
            fcntl.flock(f,fcntl.LOCK_EX | fcntl.LOCK_NB)
            with self.assertRaises(BlockingIOError):
                recovery.recover(guard,incident,self.port,self.fail)
        raw = self.jobs.read_bytes()
        obj = json.loads(raw)
        obj['jobs'][0]['state'] = 'running'
        self.jobs.write_bytes(fw.compact(obj))
        refuse('quarantine', inventory=fw.snapshot_hash(self.mounts,self.state))
        self.jobs.write_bytes(raw)
        quota_raw = quota.read_bytes()
        quota.unlink()
        refuse('missing account quota', inventory=fw.snapshot_hash(self.mounts,self.state))
        quota.write_bytes(quota_raw)
        self.assertEqual(before,fw.inventory(self.mounts,self.state))
        # No caller gets to silently repin an altered account mapping.
        auth = self.state/'auth.json'
        original_auth = auth.read_bytes()
        self.auth('another-account')
        refuse('preflight', inventory=fw.snapshot_hash(self.mounts,self.state))
        auth.write_bytes(original_auth)
        self.assertEqual(json.loads(quota.read_bytes())['attempts'],15)

        def approve(challenge):
            self.assertFalse(self.health())
            self.assertFalse((self.lc/'admitted.json').exists())
            self.assertTrue((self.lc/'activation.pending').exists())
            if mode == 'drift':
                path = archive/'incident.json'
                life.atomic(path,path.read_bytes())
            return 'stale' if mode == 'refuse' else challenge
        if mode in ('drift','refuse'):
            with self.assertRaisesRegex(RuntimeError,'evidence drift|challenge refused'):
                recovery.recover(guard,incident,self.port,approve)
            self.assertFalse(self.health())
            self.assertFalse((self.lc/'admitted.json').exists())
            self.assertFalse((self.lc/'activate.json').exists())
            self.assertTrue((self.lc/'activation.pending').exists())
            with self.assertRaises(ProcessLookupError):
                os.kill(fw._read(self.lc/'held.json')[1]['pid'],0)
            return
        new = self.watch(recovery.recover(guard,incident,self.port,approve))
        life.wait_until(self.health,5)
        current = fw._read(self.lc/'process.json')[1]
        self.assertEqual(new.pid,current['pid'])
        self.assertNotEqual(current['generation'],held['generation'])
        self.assertEqual((self.lc/'admitted.json').read_bytes(),
                         fw.signed(incident,'activate',current['generation'],new.pid))
        self.assertEqual(before,fw.inventory(self.mounts,self.state))
        self.assertEqual(original,recovery.snapshots(original))
        self.assertEqual(json.loads(quota.read_bytes())['attempts'],15)
        self.assertEqual(self.jobs.read_bytes(),raw)
        self.assertEqual(self.receipt.read_bytes(),json.dumps(dict(digest='c'*64)).encode())
        import tarfile
        with tarfile.open(archive/'0.tar') as tar:
            for name,raw in stale.items():
                member = tar.extractfile('./lifecycle/'+name)
                assert member is not None
                self.assertEqual(member.read(),raw)

    def test_paid_journal(self):
        import policy2_first as first
        self.jobs.write_bytes((BIN/'jobs.json').read_bytes())
        row = json.loads(self.jobs.read_bytes())['jobs'][0]
        self.assertTrue(row['translation_journal'])
        self.assertEqual(row['error_code'],'provider_outcome_uncertain')
        owner = row['owner']
        self.auth(owner)
        quota = self.state/'providers/quotas'/(fw.sha(owner.encode())+'.json')
        quota.parent.mkdir(parents=True)
        quota.write_bytes((BIN/'quota.json').read_bytes())
        self.assertEqual(json.loads(quota.read_bytes())['attempts'],15)
        self.lc.mkdir()
        for path in (self.lc/'process.lock',self.jobs.parent/'jobs.json.lock'):
            path.touch(mode=0o600)
        evidence = {p:p.read_bytes() for p in (self.jobs,quota)}
        # Prior is run ONLY on its own disposable copy, never on a migrated root.
        copy = self.root/'negative'
        (copy/'podcasts').mkdir(parents=True)
        (copy/'podcasts/jobs.json').write_bytes(evidence[self.jobs])
        prior = sp.run([OLD],env=dict(self.env,HISTORY_PATH=str(copy/'history.json'),
                                      AUTH_PATH=str(copy/'auth.json')),capture_output=True,timeout=5)
        self.assertEqual(prior.returncode,1)
        self.assertIn(b'unsupported podcast recovery policy',prior.stderr)
        self.assertEqual((copy/'podcasts/jobs.json').read_bytes(),evidence[self.jobs])
        with first.sealed_server(NEW, PINS.validator) as (exe,fds):
            with self.assertRaisesRegex(RuntimeError,'preflight'):
                first.check_restart(exe,fds,dict(self.env,PODCAST_CANONICAL_CONSENTED_OWNERS='other'))
            first.check_restart(exe,fds,self.env)
            # New independent synthetic v2 fixture; never clear a stale record.
            launch = dict(attempt=secrets.token_hex(32),token=secrets.token_hex(32))
            env = dict(self.env, **{life.TOKEN_ENV:launch['token']})
            life.atomic(self.lc/'process.json',fw.signed(launch,'forward'),exclusive=True)
            writer = self.watch(sp.Popen([exe],env=env,pass_fds=fds))
            life.wait_until(lambda:(self.lc/'held.json').exists(),5)
            held = json.loads((self.lc/'held.json').read_bytes())
            self.assertEqual(writer.pid,held['pid'])
            life.atomic(self.lc/'activate.json',fw.signed(launch,'activate',held['generation'],writer.pid),exclusive=True)
        life.wait_until(self.health,5)
        writer.kill()
        self.assertEqual(writer.wait(timeout=5),-signal.SIGKILL)
        stale = (self.lc/'process.json').read_bytes()
        with first.sealed_server(NEW, PINS.validator) as (exe,fds):
            first.check_restart(exe,fds,self.env)
            refused = sp.run([exe],env=env,pass_fds=fds,capture_output=True,timeout=5)
        self.assertNotEqual(refused.returncode,0)
        self.assertIn(b'server error:',refused.stderr)
        self.assertEqual((self.lc/'process.json').read_bytes(),stale)
        self.assertEqual({p:p.read_bytes() for p in evidence},evidence)


if __name__ == '__main__':
    os.umask(0o077)
    fixture_patch.object(supervisor, 'installed', fixture).start()
    if sys.argv[1:] in (['prior'], ['published']):
        writer(sys.argv[1])
    if 'Migration.test_host_cutover' in sys.argv:
        # Names are supplied by the isolated driver, never production constants.
        scope = os.environ['LAB_SCOPE']
        life.NAME, life.WORKER, life.PRIVATE, life.EDGE = [scope+'-'+n for n in ('server','worker','private','edge')]
    else:
        del Migration.test_host_cutover
    unittest.main()
