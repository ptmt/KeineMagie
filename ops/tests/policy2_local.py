"""Opt-in network-none ARM64 test; see POLICY2_FIRST.md. No service access."""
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
import urllib.request

OPS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(OPS))
import forward_cutover as fw
import keinemagie_lifecycle as life

BIN = OPS.parent
NEW, OLD = BIN/'published', BIN/'prior'


class Migration(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = root = Path(temp.name)
        self.mounts = {str(i): str(root/str(i)) for i in range(6)}
        self.state = state = root/'0'
        self.lc = state/'lifecycle'
        self.jobs = state/'podcasts/jobs.json'
        for path in [*map(Path, self.mounts.values()), root/'backup', root/'guard']:
            path.mkdir(mode=0o700)
        self.jobs.parent.mkdir()
        with socket.socket() as sock:
            sock.bind(('127.0.0.1', 0))
            self.port = str(sock.getsockname()[1])
        self.env = dict(HOST='127.0.0.1', PORT=self.port, HISTORY_PATH=str(state/'history.json'),
                        AUTH_PATH=str(state/'auth.json'), PODCAST_CANONICAL_ADMISSIONS='1',
                        PODCAST_CANONICAL_CONSENTED_OWNERS='synthetic')
        self.auth('synthetic')

    def auth(self, owner):
        (self.state/'auth.json').write_text(json.dumps({'users':{'https://appleid.apple.com\x00test':owner},'sessions':{}}))
        self.env['PODCAST_CANONICAL_CONSENTED_OWNERS'] = owner

    def health(self):
        try:
            with urllib.request.urlopen('http://127.0.0.1:'+self.port+'/health', timeout=.3) as reply:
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

    def predecessor(self):
        self.jobs.write_bytes((BIN/'fixture.json').read_bytes())
        self.receipt = self.state/'providers/translation-receipts'/fw.sha(b'synthetic')/('b'*64+'.json')
        self.receipt.parent.mkdir(parents=True)
        self.receipt.write_text(json.dumps(dict(digest='c'*64)))
        self.old = self.watch(sp.Popen([OLD], env=self.env))
        life.wait_until(self.health, 5)
        proc = json.loads((self.lc/'process.json').read_bytes())
        for path in (self.receipt.parent/'admission.lock', self.state/'auth.json.lock',
                     self.jobs.parent/'jobs.json.worker', self.jobs.parent/'jobs.json.feed-worker'):
            path.touch(mode=0o600, exist_ok=True)
        self.hand = dict(owner='synthetic', uid=os.geteuid(), provider_key=None, expires=int(time.time())+600,
                         attempt=secrets.token_hex(32), token=secrets.token_hex(32), generation=proc['generation'],
                         pid=self.old.pid, inventory=fw.snapshot_hash(self.mounts,self.state), validator=life.file_hash(NEW),
                         uncertain={'0/'+str(p.relative_to(self.state)):life.file_hash(p) for p in (self.jobs,self.receipt)})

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

    def test_controller_loss(self):
        self.migrate(False)

    def test_floor_loss_before_commit(self):
        self.migrate(True)

    def migrate(self, break_floor):
        self.predecessor()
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
            c = self.watch(sp.Popen([sys.executable,'-c',bridge,sys.executable,'-B',OPS/'policy2_first.py',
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
        child.send_signal(signal.SIGUSR1)
        life.wait_until(lambda:(self.lc/'complete.json').exists(),5)
        child.terminate()
        self.assertEqual(child.wait(timeout=5),0)
        self.assertEqual(life.positive_ack_generation(self.state),held['generation'])
        self.assertEqual(before,fw.inventory(self.mounts,self.state))
        with self.assertRaisesRegex(RuntimeError,'forbidden'):
            first.Guard(self.root,self.hand,OLD).launch(self.port)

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
        with first.sealed_server(NEW) as (exe,fds):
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
        with first.sealed_server(NEW) as (exe,fds):
            first.check_restart(exe,fds,self.env)
            refused = sp.run([exe],env=env,pass_fds=fds,capture_output=True,timeout=5)
        self.assertNotEqual(refused.returncode,0)
        self.assertIn(b'server error:',refused.stderr)
        self.assertEqual((self.lc/'process.json').read_bytes(),stale)
        self.assertEqual({p:p.read_bytes() for p in evidence},evidence)


if __name__ == '__main__':
    os.umask(0o077)
    unittest.main()
