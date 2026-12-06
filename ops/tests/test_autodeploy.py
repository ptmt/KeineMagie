"""Offline signed deliveries; no listener, Docker daemon or external requests."""
import hashlib
import hmac
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest
import uuid

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import keinemagie_autodeploy as a

SHA = 'a' * 40
IMAGE = 'ghcr.io/ptmt/diktat-server@sha256:' + 'b' * 64

def event(run=10, sha=SHA, attempt=1):
    return {'action': 'completed', 'repository': {'full_name': a.REPO},
            'workflow_run': {'id': run, 'run_attempt': attempt, 'head_sha': sha,
                'name': a.WORKFLOW, 'path': a.WORKFLOW_PATH, 'workflow_id': 123,
                'event': 'push', 'head_branch': 'main', 'status': 'completed',
                'conclusion': 'success', 'head_repository': {'full_name': a.REPO}}}

class IngressTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(); self.addCleanup(self.tmp.cleanup)
        self.q = a.Queue(Path(self.tmp.name) / 'queue.sqlite', '0' * 40)
        self.addCleanup(self.q.db.close)
        self.app = a.Receiver(self.q, b'fixture-secret', 123)

    def deliver(self, obj=None, delivery=None, signature=None, **changes):
        body = json.dumps(event() if obj is None else obj).encode()
        env = {'REQUEST_METHOD': 'POST', 'PATH_INFO': a.HOOK_PATH,
               'CONTENT_LENGTH': str(len(body)), 'wsgi.input': io.BytesIO(body),
               'HTTP_X_GITHUB_EVENT': 'workflow_run',
               'HTTP_X_GITHUB_DELIVERY': delivery or str(uuid.uuid4()),
               'HTTP_X_HUB_SIGNATURE_256': signature or 'sha256=' + hmac.new(b'fixture-secret', body, hashlib.sha256).hexdigest()}
        env.update(changes); result = []
        response = b''.join(self.app(env, lambda status, headers: result.append(status)))
        return int(result[0].split()[0]), response

    def test_signed_delivery_durable_replay_and_run_dedup(self):
        delivery = str(uuid.uuid4())
        self.assertEqual(self.deliver(delivery=delivery)[0], 202)
        self.assertEqual(self.deliver(delivery=delivery)[0], 200)
        self.assertEqual(self.deliver()[0], 200)
        reopened = a.Queue(self.q.path, '0' * 40)
        self.addCleanup(reopened.db.close)
        self.assertEqual(len(reopened.jobs()), 1)
        self.assertEqual(self.deliver(event(run=11), delivery=delivery)[0], 409)

    def test_hmac_body_bounds_and_delivery_identity(self):
        self.assertEqual(self.deliver(signature='sha256=' + '0' * 64)[0], 403)
        self.assertEqual(self.deliver(CONTENT_LENGTH=str(a.MAX_BODY + 1))[0], 413)
        self.assertEqual(self.deliver(CONTENT_LENGTH='-1')[0], 400)
        self.assertEqual(self.deliver(delivery='../../bad')[0], 400)
        self.assertEqual(self.deliver(HTTP_X_GITHUB_EVENT='push')[0], 400)
        self.assertEqual(self.q.jobs(), [])

    def test_only_exact_successful_main_push_workflow(self):
        for field, value in [('event', 'pull_request'), ('conclusion', 'failure'),
                             ('status', 'in_progress'), ('head_branch', 'feature'),
                             ('head_sha', 'fake'), ('workflow_id', 124), ('id', True),
                             ('path', 'other.yml'), ('name', 'other')]:
            obj = event(); obj['workflow_run'][field] = value
            with self.subTest(field=field): self.assertEqual(self.deliver(obj)[0], 400)
        obj = event(); obj['repository']['full_name'] = 'attacker/repo'
        self.assertEqual(self.deliver(obj)[0], 400)
        obj = event(); obj['workflow_run']['head_repository']['full_name'] = 'fork/repo'
        self.assertEqual(self.deliver(obj)[0], 400)
        self.assertEqual(self.q.jobs(), [])

class VerificationTests(unittest.TestCase):
    def setUp(self):
        import subprocess
        self.tmp = tempfile.TemporaryDirectory(); self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.git = lambda *args: subprocess.check_output(['git', '-C', str(self.root), *args], stderr=subprocess.DEVNULL).decode().strip()
        self.git('init', '-q'); self.git('config', 'user.email', 'fixture@example.invalid'); self.git('config', 'user.name', 'Fixture')
        for path in ('server/drain_protocol.go', 'web/index.html', 'ops/keinemagie_lifecycle.py', a.WORKFLOW_PATH):
            target = self.root / path; target.parent.mkdir(parents=True, exist_ok=True); target.write_text('reviewed bytes')
        self.git('add', '.'); self.git('commit', '-qm', 'release')
        self.sha = self.git('rev-parse', 'HEAD'); self.main = self.sha
        self.run = event(sha=self.sha)['workflow_run']
        self.run['repository'] = {'full_name': a.REPO}
        self.receipt = {'source_sha': self.sha, 'image': IMAGE, 'repository': a.REPO,
                        'workflow': a.WORKFLOW, 'run_id': 10, 'run_attempt': 1}
        self.artifacts = [{'id': 42, 'name': 'server-image-receipt', 'expired': False,
                           'workflow_run': {'id': 10, 'head_sha': self.sha}}]
        self.api_calls = []
        self.verifier = a.Verifier(self.root, 123, self.api)

    def api(self, endpoint, binary=False):
        self.api_calls.append(endpoint)
        if endpoint.endswith('/zip'):
            import zipfile
            stream = io.BytesIO()
            with zipfile.ZipFile(stream, 'w') as archive:
                archive.writestr('image-receipt.json', json.dumps(self.receipt))
            return stream.getvalue()
        if '/artifacts?' in endpoint: return {'artifacts': self.artifacts}
        if endpoint.endswith('/actions/workflows/server-docker.yml'): return {'id': 123, 'path': a.WORKFLOW_PATH, 'state': 'active'}
        if '/actions/runs/' in endpoint: return self.run.copy()
        if endpoint.endswith('/git/ref/heads/main'): return {'object': {'sha': self.main}}
        if '/git/commits/' in endpoint:
            sha = endpoint.rsplit('/', 1)[1]
            return {'sha': sha, 'tree': {'sha': self.git('rev-parse', sha + '^{tree}')}}
        raise AssertionError(endpoint)

    def job(self): return {'run': 10, 'attempt': 1, 'sha': self.sha}

    def advance(self, path):
        (self.root / path).write_text('new bytes'); self.git('add', '.'); self.git('commit', '-qm', 'advance')
        self.main = self.git('rev-parse', 'HEAD')

    def test_exact_attempt_receipt_and_product_trees(self):
        result = self.verifier.verify(self.job())
        self.assertEqual(result['image'], IMAGE)
        self.assertIn('repos/' + a.REPO + '/actions/runs/10/attempts/1', self.api_calls)
        self.advance('README.md')
        self.assertEqual(self.verifier.verify(self.job())['source_sha'], self.sha)
        self.advance('web/index.html')
        with self.assertRaises(a.Skip): self.verifier.verify(self.job())

    def test_api_is_authority_and_receipt_is_not_a_tag(self):
        for field, value in [('event', 'pull_request'), ('conclusion', 'failure'),
                             ('status', 'queued'), ('head_sha', 'f' * 40),
                             ('path', 'other'), ('workflow_id', 456), ('run_attempt', 2),
                             ('repository', {'full_name': 'other/repo'})]:
            saved = self.run[field]; self.run[field] = value
            with self.subTest(field=field), self.assertRaises(ValueError): self.verifier.verify(self.job())
            self.run[field] = saved
        for field, value in [('image', 'ghcr.io/ptmt/diktat-server:latest'), ('source_sha', 'fake'),
                             ('run_attempt', 2), ('run_id', True), ('repository', 'fork/repo')]:
            saved = self.receipt[field]; self.receipt[field] = value
            with self.subTest(receipt=field), self.assertRaises(ValueError): self.verifier.verify(self.job())
            self.receipt[field] = saved
        self.artifacts.append(self.artifacts[0].copy())
        with self.assertRaises(ValueError): self.verifier.verify(self.job())

    def test_nonancestor_main_and_missing_git_object_fail_safe(self):
        self.git('checkout', '--orphan', 'unrelated'); self.git('commit', '--allow-empty', '-qm', 'unrelated')
        self.main = self.git('rev-parse', 'HEAD')
        with self.assertRaises(a.Skip): self.verifier.verify(self.job())
        self.main = 'f' * 40
        with self.assertRaises((ValueError, a.Skip)): self.verifier.verify(self.job())

class DryRunner:
    def __init__(self): self.calls = []; self.busy = False; self.crash = False; self.fail = False
    def prepare(self, receipt):
        if self.busy: raise a.Retry('busy worker')
        return receipt
    def execute(self, receipt):
        self.calls.append(receipt)
        if self.crash: raise SystemExit('simulated process death')
        return not self.fail

class WorkerTests(unittest.TestCase):
    setUp = VerificationTests.setUp
    api = VerificationTests.api
    job = VerificationTests.job
    advance = VerificationTests.advance

    def setup_worker(self):
        self.q = a.Queue(self.root / '.git' / 'queue.sqlite', self.sha)
        self.addCleanup(self.q.db.close)
        # Seed is an independently accepted ancestor, not the release being delivered.
        self.advance('README.md')
        self.run['head_sha'] = self.main; self.receipt['source_sha'] = self.main
        self.artifacts[0]['workflow_run']['head_sha'] = self.main
        self.runner = DryRunner()
        self.worker = a.Worker(self.q, self.verifier, self.runner)
        self.app = a.Receiver(self.q, b'fixture-secret', 123)

    deliver = IngressTests.deliver

    def test_signed_end_to_end_dry_run_and_replay(self):
        self.setup_worker()
        self.assertEqual(self.deliver(event(sha=self.main))[0], 202)
        self.worker.tick(now=1)
        self.assertEqual(len(self.runner.calls), 1)
        self.assertEqual(self.q.jobs()[0]['state'], 'succeeded')
        self.deliver(event(sha=self.main)); self.worker.tick(now=2)
        self.assertEqual(len(self.runner.calls), 1)
        self.assertEqual(self.q.db.execute('SELECT sha FROM checkpoint').fetchone()[0], self.main)

    def test_busy_persists_bounded_backoff_and_does_not_invoke(self):
        self.setup_worker(); self.deliver(event(sha=self.main)); self.runner.busy = True
        self.worker.tick(now=1)
        job = self.q.jobs()[0]; self.assertEqual(job['state'], 'pending'); self.assertGreater(job['due'], 1)
        self.worker.tick(now=2); self.assertEqual(self.q.jobs()[0]['tries'], 1)
        self.runner.busy = False; self.worker.tick(now=job['due'])
        self.assertEqual(len(self.runner.calls), 1)

    def test_pending_ci_and_retry_exhaustion(self):
        self.setup_worker(); self.deliver(event(sha=self.main)); self.run['status'] = 'in_progress'
        self.worker.tick(now=1)
        self.assertEqual(self.runner.calls, [])
        self.assertEqual(self.q.jobs()[0]['state'], 'blocked_gate')
        self.run['status'] = 'completed'; self.run['id'] = 11; self.receipt['run_id'] = 11
        self.artifacts[0]['workflow_run']['id'] = 11
        self.deliver(event(run=11, sha=self.main)); self.runner.busy = True
        for _ in range(a.MAX_TRIES):
            job = self.q.jobs()[-1]; self.worker.tick(now=job['due'] + 1)
        self.assertEqual(self.q.jobs()[-1]['state'], 'blocked_gate')
        self.assertEqual(self.runner.calls, [])

    def test_crash_and_runner_failure_block_all_future_execution(self):
        for crash in (True, False):
            with self.subTest(crash=crash):
                self.setUp(); self.setup_worker(); self.deliver(event(sha=self.main))
                self.runner.crash = crash; self.runner.fail = True
                if crash:
                    with self.assertRaises(SystemExit): self.worker.tick(now=1)
                else: self.worker.tick(now=1)
                reopened = a.Queue(self.q.path, self.sha)
                self.addCleanup(reopened.db.close)
                a.Worker(reopened, self.verifier, self.runner).tick(now=999)
                self.assertEqual(reopened.jobs()[0]['state'], 'blocked_execution')
                self.assertEqual(len(self.runner.calls), 1)

    def test_out_of_order_stale_release_never_reverts(self):
        self.setup_worker()
        self.deliver(event(sha=self.main)); self.worker.tick(now=1)
        self.run['id'] = 9; self.run['head_sha'] = self.sha
        self.deliver(event(run=9, sha=self.sha)); self.worker.tick(now=2)
        self.assertEqual(len(self.runner.calls), 1)
        self.assertEqual(self.q.jobs()[0]['state'], 'skipped')

    def test_lock_contention_and_main_advance_before_claim(self):
        import fcntl
        self.setup_worker(); self.deliver(event(sha=self.main))
        with self.q.path.with_suffix('.lock').open('a+b') as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            self.worker.tick(now=1)
        self.assertEqual(self.runner.calls, [])
        original = self.runner.prepare
        def advance(receipt):
            self.advance('web/index.html')
            return original(receipt)
        self.runner.prepare = advance
        self.worker.tick(now=2)
        self.assertEqual(self.runner.calls, [])
        self.assertEqual(self.q.jobs()[0]['state'], 'skipped')

    def test_newest_eligible_selected_even_when_delivered_first(self):
        self.setup_worker()
        first = self.main
        (self.root/'README.md').write_text('second docs advance')
        self.git('add', '.'); self.git('commit', '-qm', 'second docs advance')
        self.main = self.git('rev-parse', 'HEAD')
        second = self.main
        base_api = self.api
        def api(endpoint, binary=False):
            sha = first if '/runs/10' in endpoint or '/artifacts/42/' in endpoint else second
            run_id = 10 if sha == first else 20
            artifact_id = 42 if sha == first else 43
            self.run.update(id=run_id, head_sha=sha)
            self.receipt.update(run_id=run_id, source_sha=sha)
            self.artifacts = [{'id': artifact_id, 'name': 'server-image-receipt', 'expired': False,
                               'workflow_run': {'id': run_id, 'head_sha': sha}}]
            return base_api(endpoint, binary=binary)
        self.verifier.api = api
        self.deliver(event(run=20, sha=second)); self.deliver(event(run=10, sha=first))
        self.worker.tick(now=1)
        self.assertEqual(len(self.runner.calls), 1)
        self.assertEqual(self.runner.calls[0]['source_sha'], second)
        self.assertEqual([job['state'] for job in self.q.jobs()], ['skipped', 'succeeded'])

class AdapterTests(unittest.TestCase):
    def setUp(self):
        from unittest.mock import patch
        self.tmp = tempfile.TemporaryDirectory(); self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.runner_path = self.root / 'ops/keinemagie_lifecycle.py'; self.runner_path.parent.mkdir()
        self.runner_path.write_text('reviewed runner')
        self.protocol = self.root / 'server/drain_protocol.go'; self.protocol.parent.mkdir(); self.protocol.write_text('reviewed protocol')
        self.receipt = {'source_sha': SHA, 'image': IMAGE, 'run_id': 10, 'run_attempt': 1}
        self.acceptance = self.root / 'acceptance'; self.acceptance.mkdir()
        self.evidence = self.root / 'actual-evidence.json'
        self.evidence.write_text(json.dumps({'source_sha': SHA, 'image': IMAGE,
            **{name: True for name in a.EVIDENCE_FLAGS}}))
        self.log = self.root / 'acceptance.log'; self.log.write_text('synthetic test report, never registry acceptance')
        self.entry = {'source_sha': SHA, 'image': IMAGE, 'migration': 'compatible', 'review': 'fixture only',
                      'evidence': self.pin(self.evidence), 'reports': [self.pin(self.log)]}
        self.entry_path = self.acceptance / (SHA + '-' + 'b' * 64 + '.json')
        self.entry_path.write_text(json.dumps(self.entry))
        self.config = {'source': str(self.root), 'runner_sha256': self.pin(self.runner_path)['sha256'],
                       'protocol_sha256': self.pin(self.protocol)['sha256'], 'allowed_ancestors': ['e' * 40],
                       'acceptance': str(self.acceptance), 'receipts': str(self.root / 'receipts'),
                       'guard_url': 'http://127.0.0.1:9876/status', 'guard_installation': str(self.root / 'guard.json')}
        self.adapter = a.Runner(self.config, self.runner_path)
        self.current_sha = 'c' * 40
        self.image = [{'Architecture': 'arm64', 'RepoDigests': [IMAGE], 'Config': {'Labels': {
            'org.opencontainers.image.revision': SHA, 'org.opencontainers.image.source': 'https://github.com/' + a.REPO}}}]
        def command(argv, **kwargs):
            if argv[0] == 'git':
                if 'show' in argv:
                    return (self.root / argv[-1].split(':', 1)[1]).read_bytes()
                return b''
            if argv[:3] == ['docker', 'image', 'inspect']: return json.dumps(self.image).encode()
            if argv[:2] == ['docker', 'inspect']: return json.dumps([{'State': {'Running': True}, 'Config': {'Labels': {'org.opencontainers.image.revision': self.current_sha}}}]).encode()
            raise AssertionError(argv)
        patcher = patch('keinemagie_autodeploy.command', side_effect=command); patcher.start(); self.addCleanup(patcher.stop)
        patcher = patch.object(self.adapter, 'idle', return_value=None); patcher.start(); self.addCleanup(patcher.stop)

    def pin(self, path): return {'path': str(path), 'sha256': hashlib.sha256(path.read_bytes()).hexdigest()}

    def test_builds_only_deploy_with_actual_pinned_evidence(self):
        prepared = self.adapter.prepare(self.receipt)
        argv = prepared['argv']
        self.assertEqual(argv[:3], [sys.executable, str(self.runner_path.resolve()), 'deploy'])
        self.assertIn('--artifact-evidence', argv); self.assertNotIn('bootstrap', argv)
        self.assertEqual(argv[argv.index('--image') + 1], IMAGE)
        self.assertEqual(argv[argv.index('--ci-run') + 1], '10')

    def test_missing_evidence_changed_reports_migration_or_source_blocks(self):
        self.entry_path.unlink()
        with self.assertRaises((ValueError, OSError)): self.adapter.prepare(self.receipt)
        self.entry_path.write_text(json.dumps({**self.entry, 'migration': 'unknown'}))
        with self.assertRaises(ValueError): self.adapter.prepare(self.receipt)
        self.entry_path.write_text(json.dumps(self.entry)); self.log.write_text('changed')
        with self.assertRaises(ValueError): self.adapter.prepare(self.receipt)
        self.log.write_text('synthetic test report, never registry acceptance')
        self.runner_path.write_text('unreviewed self update')
        with self.assertRaises(ValueError): self.adapter.prepare(self.receipt)

    def test_exact_oci_source_revision_architecture_and_booleans(self):
        for field, value in [('org.opencontainers.image.revision', 'f' * 40),
                             ('org.opencontainers.image.source', 'https://github.com/fork/repo')]:
            labels = self.image[0]['Config']['Labels']; saved = labels[field]; labels[field] = value
            with self.subTest(field=field), self.assertRaises(ValueError): self.adapter.prepare(self.receipt)
            labels[field] = saved
        self.image[0]['Architecture'] = 'amd64'
        with self.assertRaises(ValueError): self.adapter.prepare(self.receipt)
        self.image[0]['Architecture'] = 'arm64'
        evidence = json.loads(self.evidence.read_text()); evidence['lifecycle_ack'] = 1
        self.evidence.write_text(json.dumps(evidence)); self.entry['evidence'] = self.pin(self.evidence)
        self.entry_path.write_text(json.dumps(self.entry))
        with self.assertRaises(ValueError): self.adapter.prepare(self.receipt)

    def test_live_release_cannot_be_redeployed_or_reverted(self):
        self.current_sha = SHA
        with self.assertRaises(ValueError): self.adapter.prepare(self.receipt)
        self.current_sha = 'fake'
        with self.assertRaises(ValueError): self.adapter.prepare(self.receipt)

class ProcessSafetyTests(unittest.TestCase):
    def test_real_process_exit_after_inflight_never_reinvokes(self):
        import subprocess
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            database = root/'queue.sqlite'; calls = root/'invocations'
            queue = a.Queue(database, 'c'*40)
            self.addCleanup(queue.db.close)
            queue.enqueue(str(uuid.uuid4()), 'fixture', event()['workflow_run'])
            code = '''import os,sys
from pathlib import Path
import keinemagie_autodeploy as a
class Verifier:
 def ancestor(self, old, new): return True
 def verify(self, job): return {'source_sha':job['sha']}
class Runner:
 def prepare(self, receipt): return receipt
 def execute(self, receipt):
  with open(sys.argv[2], 'ab') as log:
   log.write(b'invoked\\n'); log.flush(); os.fsync(log.fileno())
  os._exit(23)
q=a.Queue(sys.argv[1], 'c'*40)
a.Worker(q, Verifier(), Runner()).tick()
'''
            result = subprocess.run([sys.executable, '-c', code, str(database), str(calls)],
                                    cwd=Path(a.__file__).parent, timeout=10)
            self.assertEqual(result.returncode, 23)
            self.assertEqual(queue.jobs()[0]['state'], 'inflight')
            class Verifier:
                def ancestor(self, old, new): return True
            runner = DryRunner()
            a.Worker(queue, Verifier(), runner).tick()
            self.assertEqual(queue.jobs()[0]['state'], 'blocked_execution')
            self.assertEqual(calls.read_bytes(), b'invoked\n')
            self.assertEqual(runner.calls, [])

    def test_actual_idle_check_defers_on_flock_or_worker_busy(self):
        import fcntl
        from unittest.mock import patch
        import keinemagie_lifecycle as lifecycle
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory); lock_path = root/'lifecycle.lock'; lock_path.touch()
            runner = a.Runner({})
            with patch.object(lifecycle, 'ROOT', root), patch.object(lifecycle, 'worker_idle') as idle:
                with lock_path.open('r+b') as lock:
                    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
                    with self.assertRaises(a.Retry): runner.idle()
                    idle.assert_not_called()
                idle.side_effect = RuntimeError('busy')
                with self.assertRaises(a.Retry): runner.idle()
                idle.side_effect = None
                runner.idle()
