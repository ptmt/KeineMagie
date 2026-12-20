import fcntl
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import standalone_swap as swap


class Store(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        for name in ('lifecycle', 'podcasts', 'cache'):
            (self.root / name).mkdir()
        self.lock = (self.root / 'lifecycle/process.lock').open('wb')
        self.addCleanup(self.lock.close)
        fcntl.flock(self.lock, fcntl.LOCK_EX)
        self.gen = 'a' * 43
        self.record('process', 'running')
        self.data = dict(jobs=[dict(id='one', owner='test', state='failed')], budgets={})
        (self.root / 'auth.json').write_text('{}')

    def record(self, name, state):
        (self.root / 'lifecycle' / (name + '.json')).write_text(json.dumps(
            dict(version=1, pid=1, generation=self.gen, state=state)))

    def check(self, phase, code=0):
        (self.root / 'podcasts/jobs.json').write_text(json.dumps(self.data))
        r = subprocess.run([sys.executable, '-IB', '-', phase, self.gen,
                            str(self.root), str(self.root / 'cache')],
                           input=swap.STORE, capture_output=True)
        self.assertEqual(r.returncode, code, r.stderr)
        return r

    def test_idle(self):
        self.assertEqual(self.check('live').stdout.strip().decode(), self.gen)
        for key, value in [('resume_pending', True), ('state', 'running'),
                           ('translation_grant_claimed', True),
                           ('translation_journal', {'queued': {}})]:
            with patch.dict(self.data['jobs'][0], {key: value}):
                self.check('live', 75)
        self.data['subscriptions'] = [{'refresh_claim': 'busy'}]
        self.check('live', 75)

    def test_private_inventory_matches_only_durable_content(self):
        self.record('maintenance', 'fenced')
        self.record('complete', 'complete')
        self.record('standalone-clean', 'standalone-stop')
        self.lock.close()
        (self.root / 'cache/audio').write_bytes(b'old')
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            result = self.check('backup')
            (folder / 'stores.tar').write_bytes(result.stdout)
            for name in ('maintenance', 'complete', 'standalone-clean'):
                (self.root / 'lifecycle' / (name + '.json')).unlink()
            self.gen = 'b' * 43
            self.record('process', 'running')
            with (self.root / 'lifecycle/process.lock').open() as lock:
                fcntl.flock(lock, fcntl.LOCK_EX)
                def observer(network, script, args, mounts, output, timeout):
                    private = self.check('private')
                    output.write(private.stdout)
                    return private
                with patch.object(swap, 'helper', observer):
                    def compare():
                        swap.compare_private(folder, result.stderr.strip().decode(), self.gen)
                    compare()
                    (self.root / 'cache/audio').write_bytes(b'new')
                    with self.assertRaises(swap.Refusal):
                        compare()
                    (self.root / 'cache/audio').write_bytes(b'old')
                    self.data['budgets']['fixture'] = 1
                    with self.assertRaises(swap.Refusal):
                        compare()

    def test_receipt_and_backup(self):
        self.record('maintenance', 'fenced')
        self.check('drain', 76)
        self.record('complete', 'complete')
        self.check('drain')
        self.lock.close()
        self.check('backup', 1)
        self.record('standalone-clean', 'standalone-stop')
        self.gen = 'b' * 43
        self.check('backup', 1)
        self.gen = 'a' * 43
        result = self.check('backup')
        path = self.root / 'backup.tar'
        path.write_bytes(result.stdout)
        swap.verify_archive(path, result.stderr.strip())
        with tarfile.open(path) as a:
            self.assertIn('data/lifecycle/standalone-clean.json', a.getnames())
            self.assertIn('cache', a.getnames())
        with self.assertRaises(swap.Refusal):
            swap.verify_archive(path, b'0' * 64)


class Admission(unittest.TestCase):
    def test_strict_identity(self):
        image = 'ghcr.io/ptmt/diktat-server@sha256:' + 'd' * 64
        swap.validate(image, 'a' * 40, 'b' * 40)
        for bad in (image.replace('ptmt', 'owner'), image + '0', image[:-1], image + '\n'):
            with self.assertRaises(swap.Refusal):
                swap.validate(bad, 'a' * 40, 'b' * 40)
        for rev in ('a', 'A' * 40, 'b' * 40):
            with self.assertRaises(swap.Refusal):
                swap.validate(image, rev, 'b' * 40)

    def test_lock_and_crash(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'state'
            with swap.transaction(path) as tx:
                with self.assertRaises(swap.Busy):
                    with swap.transaction(path):
                        self.fail()
                tx.arm({'old': 'fixture'})
            with self.assertRaises(swap.Refusal):
                with swap.transaction(path):
                    self.fail()


class Rotation(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name) / 'state'
        self.log = []
        self.failure = ''
        self.generation = 0
        self.busy = False

    def run_swap(self):
        def step(name, result=None):
            def call(*args, **kw):
                self.log.append(name)
                if name == 'ready' and self.failure == 'occupied' and not kw.get('allow_occupied'):
                    if 'connect' in self.log or 'USR1' not in self.log and self.busy:
                        raise swap.Busy('occupied')
                if name == self.failure:
                    raise swap.Refusal('fixture')
                return result
            return call

        def observe(phase, *args):
            if phase == 'live' and args and self.busy:
                raise swap.Busy('late admission')
            step(phase)()
            if phase == 'backup':
                self.generation += 1
            return str(self.generation)

        old = {'Id': str(self.generation)}
        with swap.transaction(self.path) as tx, patch.multiple(
                swap, preflight=step('preflight', (old, {}, {})),
                observe=observe, check_live=step('live-check'),
                wait_http=step('http'), hold_feed=step('hold', 'holder'),
                check_feed=step('held'), release_feed=step('release'),
                compare_private=step('compare'),
                ready=step('ready'), signal= lambda c, sig: step(sig)(),
                wait_clean=step('exit'), replace=step('replace', {'Id': 'new'}),
                probe=step('private'), connect=step('connect'),
                public=step('public'), refence=step('refence')):
            swap.rotate(tx, 'image', 'revision', 'previous')

    def test_occupied_after_detach(self):
        self.failure = 'occupied'
        self.busy = True
        with self.assertRaises(swap.Busy):
            self.run_swap()
        self.assertIn('public', self.log)
        self.assertFalse((self.path / 'pending').exists())

    def test_occupied_after_admission(self):
        self.failure = 'occupied'
        self.run_swap()
        self.assertEqual(self.log.count('refence'), 1)

    def test_two_generations(self):
        for i in range(2):
            self.log.clear()
            self.run_swap()
            self.assertEqual(self.generation, i + 1)
            self.assertEqual([x for x in self.log if x not in ('ready', 'live-check', 'held')],
                             ['preflight', 'live', 'refence', 'http', 'live', 'USR1', 'drain', 'TERM', 'exit',
                              'backup', 'hold', 'replace', 'private', 'live', 'compare',
                              'connect', 'public', 'release'])
        self.assertEqual(len(list(self.path.glob('*/verified.json'))), 2)

    def test_late_job_reattaches_without_signal(self):
        self.busy = True
        with self.assertRaises(swap.Busy):
            self.run_swap()
        self.assertIn('connect', self.log)
        self.assertIn('public', self.log)
        self.assertNotIn('USR1', self.log)
        self.assertFalse((self.path / 'pending').exists())

    def test_stop_failure(self):
        self.failure = 'exit'
        with self.assertRaises(swap.Refusal):
            self.run_swap()
        self.assertNotIn('replace', self.log)
        self.assertTrue((self.path / 'pending').exists())

    def test_private_drift_keeps_election_and_edge_fenced(self):
        self.failure = 'compare'
        with self.assertRaises(swap.Refusal):
            self.run_swap()
        self.assertNotIn('connect', self.log)
        self.assertNotIn('release', self.log)
        self.assertTrue((self.path / 'pending').exists())

    def test_release_failure_refences_exact_candidate(self):
        self.failure = 'release'
        with self.assertRaises(swap.Refusal):
            self.run_swap()
        self.assertEqual(self.log[-1], 'refence')
        self.assertTrue((self.path / 'pending').exists())

    def test_public_failure(self):
        self.failure = 'public'
        with self.assertRaises(swap.Refusal):
            self.run_swap()
        self.assertEqual(self.log[-1], 'refence')
        self.assertTrue((self.path / 'pending').exists())


class Guard(unittest.TestCase):
    def test_image_metadata_and_runtime_drift(self):
        name = 'ghcr.io/ptmt/diktat-server@sha256:' + 'd' * 64
        image = dict(RepoDigests=[name], Architecture='arm64', Os='linux',
                     Config={'Labels': {swap.REV: 'a' * 40}})
        with patch.object(swap, 'inspect', return_value=image):
            self.assertEqual(swap.image_info(name, 'a' * 40), image)
            with self.assertRaises(swap.Refusal):
                swap.image_info(name, 'b' * 40)
        config = dict(Hostname='fixture', Env=['KEY=a', 'B=b'])
        host = dict(Binds=['mount:/test:ro'], Dns=None, DnsOptions=None, DnsSearch=None)
        old = dict(Config=config, HostConfig=host, Mounts=[], Id='fixture')
        swap.same_runtime(old, dict(old, Config=dict(config, Env=['B=b', 'KEY=a'])))
        for changed in [dict(old, Config=dict(config, Env=['KEY=b', 'B=b'])),
                        dict(old, HostConfig=dict(host, Binds=['mount:/test:rw']))]:
            with self.assertRaises(swap.Refusal):
                swap.same_runtime(old, changed)

    def test_public_auth_must_be_closed(self):
        def request(args):
            self.assertNotIn('-k', args)
            self.assertTrue(args[-1].startswith('https://keinemagie.tinyserve.org/'))
            return subprocess.CompletedProcess(args, 0, stdout=b'200')
        with patch.object(swap, 'command', side_effect=request), self.assertRaises(swap.Refusal):
            swap.public()

    def test_drain_timeout_never_escalates(self):
        with patch.object(swap, 'helper', return_value=subprocess.CompletedProcess([], 76)), \
                patch.object(swap.time, 'monotonic', side_effect=[0, 8000]), \
                self.assertRaises(swap.Refusal):
            swap.observe('drain', 'x' * 43)
