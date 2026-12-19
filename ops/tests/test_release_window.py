"""Disposable synthetic stores only. No supervisor, Docker, credentials or network."""
import fcntl
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile
import unittest

OPS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(OPS))
import forward_cutover as fw
import release_window as window


class ReleaseWindow(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(tmp.cleanup)
        cls.root = Path(tmp.name).resolve()
        cls.validator = cls.root / 'validator'
        env = dict(os.environ, GOPROXY='off', GOSUMDB='off', GOWORK='off', GOTOOLCHAIN='local',
                   KM_SYNTHETIC_FORWARD_DIR=str(cls.root))
        server = OPS.parent / 'server'
        sp.run(['go', 'build', '-o', cls.validator, '.'], cwd=server, env=env, check=True)
        sp.run(['go', 'test', '-count=1', '-run', '^TestForward(Inert|Double.*)$', '.'],
               cwd=server, env=env, check=True)
        cls.probe = cls.root / 'restart.test'
        sp.run(['go', 'test', '-c', '-o', cls.probe, '.'], cwd=server, env=env, check=True)
        data = json.loads((cls.root / 'fixture.json').read_bytes())
        failed = [j for j in data['jobs'] if j['state'] == 'failed']
        double, = [j for j in failed if j['summary'].get('error_code') == 'summary_outcome_unknown']
        cls.rows = [j for j in failed if j['summary']['state'] == 'completed'][:2] + [double]
        cls.current = fw.compact(dict(data, jobs=cls.rows))

    def setUp(self):
        self.assertEqual(len(self.rows), 3)
        tmp = tempfile.TemporaryDirectory(dir=self.root, prefix='window-')
        self.addCleanup(tmp.cleanup)
        self.state = Path(tmp.name)
        self.mounts = {'data': tmp.name}
        self.jobs = self.state / 'podcasts/jobs.json'
        self.coach = self.state / 'coach' / (fw.sha(b'synthetic') + '.json')
        for path in (self.jobs, self.coach, self.state / 'auth.json'):
            path.parent.mkdir(exist_ok=True)
            Path(str(path) + '.lock').touch()
        for suffix in ('.worker', '.feed-worker'):
            Path(str(self.jobs) + suffix).touch()
        (self.state / 'auth.json').write_bytes(fw.compact(dict(
            users={'https://appleid.apple.com\x00test': 'synthetic'}, sessions={})))
        self.jobs.write_bytes(b'{"jobs":[],"budgets":{}}')
        self.coach.write_bytes(b'{"turns":[],"receipts":[]}')
        quota = self.state / 'providers/quotas' / self.coach.name
        quota.parent.mkdir(parents=True)
        quota.write_bytes(fw.compact(dict(day='2026-01-02', attempts=3)))
        for suffix in ('.active', '.lock'):
            Path(str(quota) + suffix).touch()
        for path in fw.files(self.state):
            path.chmod(0o600)
        self.history = fw.inventory(self.mounts, self.state)
        self.jobs.write_bytes(self.current)
        self.coach.write_bytes(fw.compact(dict(turns=[], receipts=[], last_visit='2026-01-02T00:00:00Z')))
        self.pins = dict(owner='synthetic', validator=fw.life.file_hash(self.validator), provider_key=None,
                         uncertain={'data/podcasts/jobs.json': fw.sha(self.current)},
                         inventory=fw.snapshot_hash(self.mounts, self.state))

    def observe(self):
        return window.observe(self.mounts, self.state, self.validator, self.pins)

    def test_prior_activity_is_not_window_drift(self):
        before = self.observe()
        for _ in range(2):
            restart = sp.run([self.probe, '-test.run=^TestSyntheticWindowRestart$', '-test.v'],
                             cwd=self.state, env={'KM_WINDOW_FIXTURE': 'synthetic'},
                             capture_output=True, timeout=30)
            self.assertIn(b'--- PASS: TestSyntheticWindowRestart', restart.stdout, restart.stderr)
            self.assertEqual(restart.returncode, 0)
            current = fw.inventory(self.mounts, self.state)['data']
            for path, meta in json.loads(before.inventory)['data'].items():
                self.assertEqual(meta, current[path], path)
            window.compare(self.history, before, self.observe())
        result = window.compare(self.history, before, self.observe())
        self.assertEqual(result.prior_changes, 2)
        self.assertEqual(result.window_changes, 0)
        self.assertEqual(result.attribution, 'unknown')

    def test_no_rebaseline_during_window(self):
        before = self.observe()
        for path in (self.coach, self.jobs):
            with self.subTest(store=path.parent.name):
                original = path.read_bytes()
                path.write_bytes(original + b' ')
                with self.assertRaisesRegex(RuntimeError, 'unapproved durable snapshot'):
                    self.observe()
                pins = self.pins
                self.pins = dict(pins, inventory=fw.snapshot_hash(self.mounts, self.state),
                                 uncertain={'data/podcasts/jobs.json': fw.life.file_hash(self.jobs)})
                after = self.observe()
                with self.assertRaisesRegex(RuntimeError, 'maintenance drift'):
                    window.compare(self.history, before, after)
                self.pins = pins
                path.write_bytes(original)

    def test_identical_sidecar_substitution(self):
        before = self.observe()
        replacement = self.state / 'replacement'
        replacement.touch(mode=0o600)
        replacement.replace(self.state / 'auth.json.lock')
        with self.assertRaisesRegex(RuntimeError, 'maintenance drift'):
            window.compare(self.history, before, self.observe())

    def test_new_baseline_still_requires_exact_evidence(self):
        self.pins['uncertain'] = {}
        with self.assertRaisesRegex(RuntimeError, 'unapproved historical source'):
            self.observe()
        data = json.loads(self.current)
        data['jobs'][0]['state'] = 'queued'
        self.jobs.write_bytes(fw.compact(data))
        self.pins.update(inventory=fw.snapshot_hash(self.mounts, self.state),
                         uncertain={'data/podcasts/jobs.json': fw.life.file_hash(self.jobs)})
        with self.assertRaises(RuntimeError):
            self.observe()

    def test_absent_history_is_not_zero_changes(self):
        result = window.compare(None, self.observe(), self.observe())
        self.assertIsNone(result.prior_changes)
        self.assertEqual(result.attribution, 'unknown')
    def test_six_volume_preview_is_not_authority(self):
        import release_admission as admission
        for i in range(5):
            path = self.state.parent / ('aux%d' % i)
            path.mkdir()
            self.mounts[path.name] = str(path)
        root = self.state / 'lifecycle'
        root.mkdir()
        generation = 'A' * 43
        (root / 'process.json').write_bytes(fw.compact(dict(
            version=1, pid=1, generation=generation, state='running')))
        lock = (root / 'process.lock').open('wb')
        self.addCleanup(lock.close)
        fcntl.flock(lock, fcntl.LOCK_EX)
        self.pins['inventory'] = fw.snapshot_hash(self.mounts, self.state)
        def preview(**changes):
            return admission.inspect_current(self.mounts, self.state, self.validator,
                                             dict(self.pins, generation=generation, **changes))
        current = preview()
        self.assertEqual(current.inventory, self.pins['inventory'])
        self.assertEqual(current, preview())
        with self.assertRaises(RuntimeError):
            preview(uncertain={})
        with self.assertRaises(RuntimeError):
            preview(inventory='0'*64)
        sidecar = Path(str(self.jobs) + '.lock')
        replacement = sidecar.with_suffix('.new')
        replacement.touch(mode=0o600)
        replacement.replace(sidecar)
        self.assertNotEqual(current, preview())
        lock.close()
        with self.assertRaisesRegex(RuntimeError, 'lock holder'):
            preview()
