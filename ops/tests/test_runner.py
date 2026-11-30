"""Executable local fixtures. Never connect to a Docker daemon."""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / 'keinemagie_lifecycle.py'
sys.path.insert(0, str(SCRIPT.parent))
import keinemagie_lifecycle as m


class HelperTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.state = self.root / 'state'
        (self.state / 'lifecycle').mkdir(parents=True)
        (self.state / 'podcasts').mkdir()
        self.jobs = self.state / 'podcasts/jobs.json'
        self.jobs.write_text(json.dumps({'jobs': [{'id': 'one', 'owner': 'owner', 'state': 'completed'}], 'budgets': {}}))
        self.volumes = {'data': str(self.state)}
        for n in range(5):
            p = self.root / str(n)
            p.mkdir()
            (p / 'private').write_bytes(b'private key bytes')
            self.volumes[str(n)] = str(p)
        self.backup = self.root / 'backup'
        self.backup.mkdir()

    def helper(self):
        p = subprocess.Popen([sys.executable, str(SCRIPT), 'helper', '--state', str(self.state),
                              '--backup', str(self.backup), '--mounts', json.dumps(self.volumes)],
                             stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        def close():
            if p.poll() is None:
                try:
                    p.communicate(timeout=5)
                except subprocess.TimeoutExpired:
                    p.kill();p.communicate()
            for stream in (p.stdin, p.stdout, p.stderr):
                if stream and not stream.closed:
                    stream.close()
        self.addCleanup(close)
        return p

    def send(self, p, obj):
        p.stdin.write(json.dumps(obj) + '\n')
        p.stdin.flush()
        line = p.stdout.readline()
        self.assertTrue(line, p.stderr.read() if p.poll() is not None else 'unexpected helper EOF')
        return json.loads(line)

    def test_real_lock_retained_backup_classification_and_intent_on_eof(self):
        p = self.helper()
        ready = json.loads(p.stdout.readline())
        self.assertTrue(ready['ready'])
        lock = (self.state / 'lifecycle/process.lock').open('a+b')
        self.addCleanup(lock.close)
        with self.assertRaises(BlockingIOError):
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        q = self.helper()
        q.communicate(timeout=5)
        self.assertNotEqual(q.returncode, 0)
        before = self.jobs.read_bytes()
        result = self.send(p, {'command': 'backup'})
        self.assertTrue(result['classification']['safe_to_start'])
        self.assertEqual(len(result['hashes']), 6)
        self.assertEqual(self.jobs.read_bytes(), before)
        for name, digest in result['hashes'].items():
            self.assertEqual(hashlib.sha256((self.backup / name).read_bytes()).hexdigest(), digest)
        self.assertTrue(self.send(p, {'command': 'clear', 'token': 'new-generation-intent'})['cleared'])
        self.assertEqual(json.loads((self.state / 'lifecycle/process.json').read_text())['state'], 'launch-intent')
        p.communicate(timeout=5)
        self.assertEqual(p.returncode, 0)
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        self.assertTrue((self.state / 'lifecycle/process.json').exists())
        self.assertTrue((self.backup / 'lifecycle-archive/classification.json').exists())
        self.assertTrue((self.state / 'lifecycle/process.lock').exists())

    def test_ambiguous_job_never_clears_or_changes_original(self):
        self.jobs.write_text('{"jobs":[{"id":"x","owner":"y","state":"queued"}],"budgets":{}}')
        original = self.jobs.read_bytes()
        p = self.helper()
        self.assertTrue(json.loads(p.stdout.readline())['ready'])
        self.assertFalse(self.send(p, {'command': 'backup'})['classification']['safe_to_start'])
        p.stdin.write('{"command":"clear","token":"abc"}\n'); p.stdin.flush()
        p.communicate(timeout=5)
        self.assertNotEqual(p.returncode, 0)
        self.assertTrue((self.state / 'lifecycle/maintenance.json').exists())
        self.assertEqual(self.jobs.read_bytes(), original)

    def test_abrupt_eof_before_clear_retains_maintenance(self):
        p = self.helper()
        self.assertTrue(json.loads(p.stdout.readline())['ready'])
        p.communicate(timeout=5)
        self.assertTrue((self.state / 'lifecycle/maintenance.json').exists())

    def test_foreground_inventory_and_canceled_podcast_fail_closed(self):
        self.jobs.write_text('{"jobs":[{"id":"x","owner":"y","state":"canceled"}],"budgets":{}}')
        (self.state / 'receipt.json').write_text('{"state":"pending","hold":100}')
        result = m.classify(self.state)
        self.assertFalse(result['safe_to_start'])
        self.assertEqual(result['foreground_uncertain_files'], ['receipt.json'])

    def test_writer_between_backup_and_clear_refuses_clear(self):
        p = self.helper()
        self.assertTrue(json.loads(p.stdout.readline())['ready'])
        self.send(p, {'command':'backup'})
        self.jobs.write_text('{"jobs":[],"budgets":{"new":1}}')
        p.stdin.write('{"command":"clear","token":"abc"}\n');p.stdin.flush()
        p.communicate(timeout=5)
        self.assertNotEqual(p.returncode,0)
        self.assertTrue((self.state/'lifecycle/maintenance.json').exists())

    def test_corrupted_backup_cannot_authorize_clearance(self):
        p = self.helper()
        self.assertTrue(json.loads(p.stdout.readline())['ready'])
        result = self.send(p, {'command':'backup'})
        (self.backup / next(iter(result['hashes']))).write_bytes(b'corrupt')
        p.stdin.write('{"command":"clear","token":"abc"}\n');p.stdin.flush()
        p.communicate(timeout=5)
        self.assertNotEqual(p.returncode,0)
        self.assertTrue((self.state/'lifecycle/maintenance.json').exists())

    def test_foreground_receipts_in_other_volumes_are_inventoried(self):
        provider = Path(self.volumes['2']) / 'translation-receipts/owner'
        provider.mkdir(parents=True)
        receipt = provider / 'request.json'
        receipt.write_bytes(b'{"digest":"preserve-identity"}')
        original = receipt.read_bytes()
        p = self.helper()
        self.assertTrue(json.loads(p.stdout.readline())['ready'])
        result = self.send(p, {'command':'backup'})
        self.assertIn('2/translation-receipts/owner/request.json',
                      result['classification']['foreground_uncertain_files'])
        self.assertEqual(receipt.read_bytes(), original)
        p.communicate(timeout=5)

    def test_backup_detects_mutation_and_symlink(self):
        (self.state / 'escape').symlink_to('/etc/passwd')
        p = self.helper()
        self.assertTrue(json.loads(p.stdout.readline())['ready'])
        p.stdin.write('{"command":"backup"}\n'); p.stdin.flush()
        p.communicate(timeout=5)
        self.assertNotEqual(p.returncode, 0)
        self.assertFalse((self.backup / 'backup-complete.json').exists())


if __name__ == '__main__':
    unittest.main()
