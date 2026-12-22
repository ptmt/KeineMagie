import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))


TOKEN = 'synthetic-only-not-a-real-token-' * 2


class Runtime(unittest.TestCase):
    def test_only_runtime(self):
        import tinyserve_deploy as deploy
        for path in ('server/main.go', 'server/go.sum', 'web/app.mjs', 'web/index.html',
                     'server/Dockerfile', '.dockerignore'):
            self.assertTrue(deploy.runtime(path), path)
        for path in ('native/App.swift', 'server/podcast-worker/app.go', 'server/main_test.go',
                     'ops/forward_host.py', 'server/README.md', 'web/tests/a.mjs', 'web/not-shipped.js'):
            self.assertFalse(deploy.runtime(path), path)

class Webhook(unittest.TestCase):
    def setUp(self):
        import tinyserve_deploy as deploy
        self.deploy = deploy
        self.workflow = dict(id=230136481, name='Build server docker image', path='.github/workflows/server-docker.yml')
        self.receipt = dict(image='ghcr.io/ptmt/diktat-server@sha256:' + 'a'*64,
                            repository='ptmt/KeineMagie', workflow='Build server docker image',
                            run_id=31, run_attempt=2, source_sha='b'*40)
        self.calls = []
        self.status = 200
        self.reply = dict(service='keinemagie', status='deployed')
        self.health: dict = dict(status='ok', revision=self.receipt['source_sha'])

    def request(self, method, host, path, headers, body):
        import json
        self.calls.append((method, host, path, headers, body))
        if method == 'POST':
            return self.status, json.dumps(self.reply).encode()
        return (200, json.dumps(self.health).encode()) if path == '/health' else (401, b'')

    def test_literal_registry_before_host_work(self):
        import keinemagie_lifecycle as lifecycle
        from types import SimpleNamespace
        args = SimpleNamespace(sha='a'*40, image=str(self.receipt['image']).replace('ghcr.io', 'ghcrXio'), wait_seconds=0)
        with self.assertRaisesRegex(RuntimeError, 'immutable approved'):
            lifecycle.host_runner(args)
        with self.assertRaises(RuntimeError):
            self.deploy.deliver(dict(self.receipt, image=args.image), TOKEN, self.request)
        self.assertFalse(self.calls)

    def test_artifact_must_be_unique_digest_bound_and_data_only(self):
        import hashlib
        import io
        import json
        import zipfile
        from unittest.mock import patch

        def archive(name):
            buf = io.BytesIO()
            with zipfile.ZipFile(buf, 'w') as z:
                z.writestr(name, json.dumps(self.receipt))
            return buf.getvalue()

        raw = archive('image-receipt.json')
        item = dict(id=19, expired=False, name='server-image-receipt', size_in_bytes=len(raw),
                    digest='sha256:' + hashlib.sha256(raw).hexdigest())
        def read(items, data=raw):
            listing = dict(total_count=len(items), artifacts=items)
            with patch.object(self.deploy, 'api', return_value=listing), \
                 patch.object(self.deploy, 'github_bytes', return_value=data):
                return self.deploy.download(31)
        self.assertEqual(read([item]), self.receipt)
        for items in ([], [item, item], [dict(item, expired=True)], [dict(item, digest='sha256:'+'0'*64)]):
            with self.assertRaises(RuntimeError):
                read(items)
        bad = archive('../image-receipt.json')
        with self.assertRaises(RuntimeError):
            read([dict(item, size_in_bytes=len(bad), digest='sha256:'+hashlib.sha256(bad).hexdigest())], bad)

    def test_bad_token_fails_before_network(self):
        for token in ('short', 'x'*32+'\n', 'x'*32+'\x00', 'ü'*32):
            with self.assertRaises(RuntimeError):
                self.deploy.deliver(self.receipt, token, self.request)
        self.assertFalse(self.calls)

    def test_cli_classifies_push_and_never_echoes_bad_evidence(self):
        import json
        import os
        import subprocess
        import tempfile

        with tempfile.TemporaryDirectory() as directory:
            event = pathlib.Path(directory) / 'event.json'
            sha = 'adc996dc359580edbbeb30249a053676ed8f0572'
            env = dict(os.environ, GITHUB_SHA=sha, GITHUB_EVENT_PATH=str(event),
                       GITHUB_EVENT_NAME='push', TINYSERVE_DEPLOY_TOKEN=TOKEN)
            cmd = [sys.executable, '-B', self.deploy.__file__]
            for before, expected in [('72e51df7766b6ced8f3b12a48568126d20a1fcb2', 'false'),
                                     ('db1104cc12e8c148ade12b7709c6bf9beba41a72', 'true')]:
                event.write_text(json.dumps(dict(ref='refs/heads/main', before=before, after=sha)))
                result = subprocess.run(cmd + ['classify'], env=env, capture_output=True, text=True, check=True)
                self.assertEqual(result.stdout, f'validate={expected}\npublish={expected}\n')
            env['GITHUB_EVENT_NAME'] = 'workflow_run'
            event.write_text(TOKEN)
            result = subprocess.run(cmd + ['deploy'], env=env, capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertNotIn(TOKEN, result.stderr + result.stdout)

    def test_exact_readback(self):
        self.deploy.deliver(self.receipt, TOKEN, self.request)
        post, health, private = self.calls
        self.assertEqual(post[:3], ('POST', 'api.tinyserve.org', '/webhook/deploy/keinemagie'))
        self.assertEqual(post[3]['Authorization'], 'Bearer ' + TOKEN)
        self.assertIsNone(post[4])
        for call, path in zip((health, private), ('/health', '/v1/history')):
            self.assertEqual(call[:4], ('GET', 'keinemagie.tinyserve.org', path, {}))

    def test_wrong_or_missing_binary_revision(self):
        for revision in (None, '', 'b'*7, 'a'*40, 'b'*40+'x'):
            self.health['revision'] = revision
            with self.assertRaises(RuntimeError):
                self.deploy.deliver(self.receipt, TOKEN, self.request)

    def test_wait_for_proxy_without_second_post(self):
        from unittest.mock import patch
        def request(*args):
            value = self.request(*args)
            if args[2] == '/health' and len(self.calls) == 2:
                return 502, b''
            return value
        with patch('time.sleep'):
            self.deploy.deliver(self.receipt, TOKEN, request)
        self.assertEqual([x[0] for x in self.calls], ['POST', 'GET', 'GET', 'GET'])

    def test_unknown_outcome_never_resubmits(self):
        from unittest.mock import Mock
        request = Mock(side_effect=TimeoutError)
        with self.assertRaises(TimeoutError):
            self.deploy.deliver(self.receipt, TOKEN, request)
        request.assert_called_once()

    def test_no_retry_or_false_success(self):
        for self.status in (202, 302, 401, 403, 409, 429, 503):
            self.calls.clear()
            with self.assertRaises(RuntimeError):
                self.deploy.deliver(self.receipt, TOKEN, self.request)
            self.assertEqual(len(self.calls), 1)
        self.status = 200
        for key, value in [('status', 'deferred'), ('service', 'other')]:
            old = self.reply[key]
            self.reply[key] = value
            with self.assertRaises(RuntimeError):
                self.deploy.deliver(self.receipt, TOKEN, self.request)
            self.reply[key] = old

    def test_only_exact_completed_attempt(self):
        run = dict(id=31, run_attempt=2, head_sha='b'*40, workflow_id=230136481,
                   display_title='Server from '+'a'*40,
                   name='Build server docker image', path='.github/workflows/server-docker.yml',
                   event='push', head_branch='main', status='completed', conclusion='success',
                   head_repository={'full_name': 'ptmt/KeineMagie'}, repository={'full_name': 'ptmt/KeineMagie'})
        from unittest.mock import patch
        metadata = patch.object(self.deploy, 'api', return_value=self.workflow)
        api = metadata.start()
        self.addCleanup(metadata.stop)
        self.deploy.verify(run, run, self.receipt)
        api.assert_called_once_with('/actions/workflows/230136481')
        for change in (dict(id=1), dict(path='other'), dict(name=run['display_title'])):
            api.return_value = dict(self.workflow, **change)
            with self.assertRaises(RuntimeError):
                self.deploy.verify(run, run, self.receipt)
        api.return_value = self.workflow
        for change in (dict(path='other'), dict(workflow_id=230136481.0), dict(name='other'),
                       dict(display_title='Server from bad'), dict(display_title='Server from '+'c'*40)):
            with self.subTest(change=change), self.assertRaises(RuntimeError):
                self.deploy.verify(dict(run, **change), run, self.receipt)
        with self.assertRaises(RuntimeError):
            self.deploy.verify(run, run, dict(self.receipt, workflow=run['display_title']))
        with self.assertRaises(RuntimeError):
            self.deploy.deliver(self.receipt, '', self.request)
        self.assertFalse(self.calls)
        for key, value in [('event', 'pull_request'), ('head_branch', 'feature'), ('workflow_id', 1),
                           ('conclusion', 'failure'), ('head_repository', {'full_name': 'fork'})]:
            bad = dict(run, **{key: value})
            with self.assertRaises(RuntimeError):
                self.deploy.verify(bad, bad, self.receipt)
        with self.assertRaises(RuntimeError):
            self.deploy.verify(run, dict(run, run_attempt=3), self.receipt)
        for key, value in [('image', str(self.receipt['image']).replace('ghcr.io', 'ghcrXio')),
                           ('image', 'ghcr.io/ptmt/diktat-server:latest'), ('run_attempt', 1),
                           ('source_sha', 'a'*40), ('run_id', 32)]:
            with self.assertRaises(RuntimeError):
                self.deploy.verify(run, run, dict(self.receipt, **{key: value}))

    def test_unhealthy_or_open_private_endpoint(self):
        for bad in ('/health', '/v1/history'):
            def wrong(method, host, path, headers, body):
                if path == bad:
                    return 200, b'{}'
                return self.request(method, host, path, headers, body)
            with self.assertRaises(RuntimeError):
                self.deploy.deliver(self.receipt, TOKEN, wrong)

    def test_build_and_automatic_followup(self):
        workflows = pathlib.Path(__file__).resolve().parents[2] / '.github/workflows'
        build = (workflows / 'server-docker.yml').read_text()
        self.assertNotIn('value=latest', build)
        self.assertIn('GIT_SHA=${{ github.sha }}', build)
        docker = (workflows.parents[1] / 'server/Dockerfile').read_text()
        self.assertIn('ARG GIT_SHA', docker)
        self.assertIn('-X main.buildRevision=${GIT_SHA}', docker)
        self.assertIn('github.event.before', build)
        self.assertNotIn('paths:', build.split('  pull_request:')[0])
        self.assertIn("steps.scope.outputs.validate == 'true'", build)
        self.assertNotIn('TINYSERVE_DEPLOY_TOKEN', build)
        follow = (workflows / 'server-deploy.yml').read_text()
        for gate in ('workflow_run:', 'types: [completed]', "workflow_run.event == 'push'",
                     "workflow_run.conclusion == 'success'", 'secrets.TINYSERVE_KM_DEPLOY_TOKEN',
                     "vars.KM_PROTECTED_DEPLOY == 'true'", 'cancel-in-progress: false'):
            self.assertIn(gate, follow)
        self.assertNotIn('workflow_dispatch', follow)
        scope, release = follow.split('\n  deploy:')
        self.assertNotIn('packages: write', scope)
        self.assertNotIn('TINYSERVE_KM_DEPLOY_TOKEN', scope)
        for gate in ("needs.scope.outputs.runtime == 'true'", 'timeout-minutes: 20',
                     'packages: write', 'group: keinemagie-runtime', 'github.run_attempt == 1',
                     'github.event.workflow_run.run_attempt == 1'):
            self.assertIn(gate, release)

    def test_synthetic_tls_guard_and_verified_swap(self):
        import functools
        import http.client
        import http.server
        import json
        import ssl
        import subprocess
        import tempfile
        import threading
        from unittest.mock import patch

        case = self
        seen = []

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, format, *args):
                pass

            def do_POST(self):
                seen.append((self.path, self.headers.get('Authorization'),
                             self.rfile.read(int(self.headers['Content-Length']))))
                self.send_response(case.status)
                self.end_headers()
                self.wfile.write(json.dumps(case.reply).encode())

            def do_GET(self):
                seen.append((self.path, self.headers.get('Authorization')))
                self.send_response(200 if self.path == '/health' else 401)
                self.end_headers()
                self.wfile.write(json.dumps(case.health).encode())

        with tempfile.TemporaryDirectory() as directory, http.server.HTTPServer(('127.0.0.1', 0), Handler) as server:
            pem = pathlib.Path(directory) / 'fixture.pem'
            subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
                            '-subj', '/CN=localhost', '-addext', 'subjectAltName=IP:127.0.0.1',
                            '-keyout', str(pem), '-out', str(pem)], check=True, stderr=subprocess.PIPE)
            context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            context.load_cert_chain(pem)
            server.socket = context.wrap_socket(server.socket, server_side=True)
            client = functools.partial(http.client.HTTPSConnection, '127.0.0.1', server.server_port,
                                       context=ssl.create_default_context(cafile=str(pem)))
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                with patch.object(self.deploy, 'HTTPSConnection', lambda host, timeout: client(timeout=3)):
                    self.status = 403
                    with self.assertRaisesRegex(RuntimeError, 'denied'):
                        self.deploy.deliver(self.receipt, TOKEN)
                    self.assertEqual(len(seen), 1)
                    self.status = 200
                    self.deploy.deliver(self.receipt, TOKEN)
            finally:
                server.shutdown()
                thread.join()
        self.assertEqual(seen[:2], [('/webhook/deploy/keinemagie', 'Bearer ' + TOKEN,
                                   b'')]*2)
        self.assertEqual(seen[2:], [('/health', None), ('/v1/history', None)])

    def test_real_native_and_runtime_ranges(self):
        previous = 'db1104cc12e8c148ade12b7709c6bf9beba41a72'
        product = 'ebabd42eb60869f6f58e049683a987fa56813b01'
        native = 'adc996dc359580edbbeb30249a053676ed8f0572'
        self.assertTrue(self.deploy.changed(previous, product))
        self.assertFalse(self.deploy.changed('72e51df7766b6ced8f3b12a48568126d20a1fcb2', native))
        self.assertTrue(self.deploy.changed(previous, native))

    def test_preserve_lifecycle_publication_but_never_auto_swap_it(self):
        for path in ('ops/forward_host.py', 'ops/forward_cutover.py', 'ops/keinemagie_lifecycle.py'):
            self.assertTrue(self.deploy.publication(path))
            self.assertFalse(self.deploy.runtime(path))
        self.assertFalse(self.deploy.publication('native/App.swift'))
        for path in ('ops/recurring_host.py','ops/tinyserve_deploy.py','ops/policy2_admin.py'):
            self.assertTrue(self.deploy.publication(path),path)
            self.assertFalse(self.deploy.runtime(path),path)
        self.assertFalse(self.deploy.validation('native/App.swift'))
        base = '1b137c7d2d9c9e55e6cf3c7bc4b42402f4113626'
        lifecycle = 'a00fd42586480e50d6d5b82a5104a14467b79bdd'
        self.assertTrue(self.deploy.changed(base, lifecycle, self.deploy.publication))
        self.assertFalse(self.deploy.changed(base, lifecycle))

    def test_promote_exact_index(self):
        from unittest.mock import patch
        with patch('subprocess.run') as command:
            self.deploy.promote(self.receipt['image'])
            command.assert_called_once_with(['docker', 'buildx', 'imagetools', 'create', '--tag',
                                             'ghcr.io/ptmt/diktat-server:latest', self.receipt['image']],
                                            check=True, timeout=90)

    def test_completion_rechecks_main_without_discarding_native_push(self):
        import contextlib
        import io
        import json
        import os
        import tempfile
        from unittest.mock import patch

        before = 'ade104c86e5be527d1ad395e66b529689807954f'
        sha = 'b116576b6f38b852ea1b38590abf5548fd6b3bbc'
        native = 'adc996dc359580edbbeb30249a053676ed8f0572'
        run = dict(id=31, run_attempt=2, head_sha=sha, workflow_id=230136481,
                   name='Build server docker image', path='.github/workflows/server-docker.yml',
                   event='push', head_branch='main', status='completed', conclusion='success',
                   display_title='Server from ' + before, head_repository={'full_name': 'ptmt/KeineMagie'},
                   repository={'full_name': 'ptmt/KeineMagie'})
        real_git = self.deploy.git

        def git(*args):
            if args[0] == 'rev-parse':
                return checkout.encode()
            if args[0] == '-c':
                self.assertEqual(args[-1], current)
                return b''  # Historical objects already local, never contact GitHub.
            self.assertIn(args[0], ('diff', 'merge-base'))
            return real_git(*args)

        with tempfile.TemporaryDirectory() as directory:
            event = pathlib.Path(directory) / 'event.json'
            receipt = pathlib.Path(directory) / 'receipt.json'
            for checkout, current, expected in [(sha, native, True), (before, sha, False)]:
                run['head_sha'] = checkout
                run['display_title'] = 'Server from ' + (before if expected else 'db1104cc12e8c148ade12b7709c6bf9beba41a72')
                run['name'] = run['display_title']
                event.write_text(json.dumps(dict(action='completed', workflow_run=run)))
                receipt.write_text(json.dumps(dict(self.receipt, source_sha=checkout)))
                env = dict(GITHUB_EVENT_PATH=str(event), RECEIPT=str(receipt),
                           GITHUB_EVENT_NAME='workflow_run', TINYSERVE_DEPLOY_TOKEN=TOKEN,
                           KM_FIRST_SOURCE='db1104cc12e8c148ade12b7709c6bf9beba41a72')
                with patch.dict(os.environ, env), patch.object(sys, 'argv', ['test', 'deploy']), \
                     patch.object(self.deploy, 'download', return_value=json.loads(receipt.read_bytes())), \
                     patch.object(self.deploy, 'git', git), patch.object(self.deploy, 'deliver') as post, \
                     patch.object(self.deploy, 'promote') as promote, \
                     patch.object(self.deploy, 'api', side_effect=[run, self.workflow, {'object': {'sha': current}}]), \
                     contextlib.redirect_stdout(io.StringIO()):
                    if expected:
                        # Even a successful build matching main cannot replay the
                        # installed writer under newly provisioned credentials.
                        with patch.dict(os.environ, KM_FIRST_SOURCE=sha,
                                        TINYSERVE_DEPLOY_TOKEN='f'*64+'.'+'x'*40):
                            with self.assertRaisesRegex(RuntimeError, 'first writer'):
                                self.deploy.main()
                        post.assert_not_called()
                        self.deploy.main()
                        promote.assert_called_once_with(self.receipt['image'])
                        post.assert_called_once_with(dict(self.receipt, source_sha=checkout), TOKEN)
                    else:
                        with self.assertRaisesRegex(RuntimeError, 'newer runtime'):
                            self.deploy.main()
                        post.assert_not_called()
                        promote.assert_not_called()
