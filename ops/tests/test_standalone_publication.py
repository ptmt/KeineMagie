import base64
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
import zipfile

OPS = Path(__file__).resolve().parents[1]
OLD, BASE, SHA, TIP = (x * 40 for x in 'abcd')
IMAGE = 'ghcr.io/ptmt/diktat-server@sha256:' + 'e' * 64
REPO = 'ptmt/KeineMagie'
WORKFLOW = 'Build server docker image'
PATH = '.github/workflows/server-docker.yml'


class Publication(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.script = self.root / 'standalone_publication.py'
        shutil.copy(OPS / self.script.name, self.script)
        self.swap(0, json.dumps(dict(generation_sha256='f' * 64)))
        for name in ('gh', 'docker'):
            tool = self.root / name
            tool.write_text(f'#!{sys.executable}\n' + r"""
import json,sys,pathlib
args = sys.argv[1:]
if args[0] != 'api':
    assert args[:2] == ['--host', 'unix://' + str(pathlib.Path.home() / '.colima/default/docker.sock')]
    args = args[2:]
with open('calls','a') as log:
    print(json.dumps(args), file=log)
key = args[-1] if args[0]=='api' else ' '.join(args)
if key.endswith('/zip'):
    sys.stdout.buffer.write(pathlib.Path('zip').read_bytes())
else:
    table = json.loads(pathlib.Path('fixtures').read_text())
    if key.endswith('/heads/main') and pathlib.Path('drift').exists() and 'pull' in pathlib.Path('calls').read_text():
        table[key]['object']['sha'] = '9'*40
    if key.startswith('container inspect') and pathlib.Path('successor').exists():
        table[key] = json.loads(pathlib.Path('successor').read_text())
    print(json.dumps(table[key]))
""")
            tool.chmod(0o700)
        self.receipt = dict(repository=REPO, workflow=WORKFLOW, run_id=42, run_attempt=1,
                            image=IMAGE, source_sha=SHA)
        self.body = dict(self.receipt, protocol='managedCompose-v2', service='keinemagie')
        self.run_data = dict(id=42, run_attempt=1, workflow_id=230136481, path=PATH,
                             name=WORKFLOW, display_title='Server from ' + BASE,
                             head_sha=SHA, event='push', head_branch='main', status='completed',
                             conclusion='success', repository=dict(full_name=REPO),
                             head_repository=dict(full_name=REPO))
        self.labels = {'org.opencontainers.image.revision': SHA,
                       'org.opencontainers.image.source': 'https://github.com/' + REPO}
        self.image = dict(Os='linux', Architecture='arm64', RepoDigests=[IMAGE],
                          Config=dict(Labels=self.labels))
        self.tip = dict(object=dict(sha=TIP))
        dockerfile = (OPS.parent / 'server/Dockerfile').read_bytes()
        self.api = {f'contents/server/Dockerfile?ref={SHA}': dict(
                        content=base64.encodebytes(dockerfile).decode(), encoding='base64'),
                    'actions/runs/42': self.run_data,
                    'actions/workflows/230136481': dict(id=230136481, path=PATH, name=WORKFLOW),
                    'git/ref/heads/main': self.tip}
        for a,b,path in [('f5b3c07359766a277295eb70149ffb6103b15147', OLD, 'server/x.go'),
                         (OLD,SHA,'server/x.go'), (BASE,SHA,'web/app.mjs'), (SHA,TIP,'ios/x.swift')]:
            self.api[f'compare/{a}...{b}'] = dict(status='ahead', merge_base_commit=dict(sha=a),
                                                  files=[dict(filename=path, status='modified')])
        self.archive()

    def archive(self):
        buf = io.BytesIO()
        with zipfile.ZipFile(buf, 'w') as z:
            z.writestr('image-receipt.json', json.dumps(self.receipt))
        raw = buf.getvalue()
        (self.root / 'zip').write_bytes(raw)
        self.item = dict(id=8, name='server-image-receipt', expired=False, size_in_bytes=len(raw),
                         digest='sha256:' + hashlib.sha256(raw).hexdigest())
        self.api['actions/runs/42/artifacts?name=server-image-receipt&per_page=100'] = dict(
            total_count=1, artifacts=[self.item])

    def invoke(self, raw=None, auto=False):
        fixtures = {'repos/' + REPO + '/' + k:v for k,v in self.api.items()}
        fixtures['pull --platform linux/arm64 ' + IMAGE] = None
        fixtures['image inspect ' + IMAGE] = [self.image]
        fixtures['container inspect km-standalone-backend-1'] = [dict(
            Id='a'*64, State=dict(Running=True), Config=dict(Labels={'org.opencontainers.image.revision': OLD}))]
        (self.root / 'fixtures').write_text(json.dumps(fixtures))
        args = [] if auto else ['--previous', OLD]
        return subprocess.run([sys.executable, '-I', self.script, *args],
                              cwd=self.root, env=dict(os.environ, HOME=str(self.root), PATH=str(self.root)),
                              input=raw or json.dumps(self.body), text=True, capture_output=True)

    def swap(self, code, message):
        (self.root / 'standalone_swap.py').write_text(
            'import json,sys,pathlib; pathlib.Path("args").write_text(json.dumps(sys.argv[1:])); '
            f'print({message!r}); sys.exit({code})')

    def test_exact_handoff_and_exit(self):
        result = self.invoke()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout), dict(self.body, state='verified', generation_sha256='f'*64))
        self.assertEqual(json.loads((self.root / 'args').read_text()),
                         ['--image', IMAGE, '--revision', SHA, '--previous', OLD])

    def test_only_busy_defers(self):
        self.swap(75, '')
        result = self.invoke()
        self.assertEqual(result.returncode, 0)
        self.assertEqual(json.loads(result.stdout), {'state':'deferred'})
        for code in (1, 0):
            self.swap(code, '{"state":"deferred"}')
            result = self.invoke()
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual(result.stdout, '')

    def test_invalid_input_never_invokes_tools(self):
        for raw in ['{"service":"x",' + json.dumps(self.body)[1:], ' ' * 8193,
                    *[json.dumps(dict(self.body, **change)) for change in
                      [dict(run_attempt=True), dict(run_id=-1), dict(extra=1),
                       dict(image=IMAGE + ';id'), dict(source_sha='--help')]]]:
            self.assertNotEqual(self.invoke(raw).returncode, 0)
        self.assertFalse((self.root / 'calls').exists())

    def denied(self):
        result = self.invoke()
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stdout, '')
        self.assertFalse((self.root / 'args').exists())

    def test_bad_evidence(self):
        newer = self.api[f'compare/{SHA}...{TIP}']['files'][0]
        for obj, key, value in [
            (self.run_data, 'event', 'pull_request'), (self.run_data, 'run_attempt', 2),
            (self.run_data, 'conclusion', 'failure'), (self.run_data, 'workflow_id', 999),
            (self.item, 'digest', 'sha256:' + '0'*64), (self.item, 'expired', True),
            (self.api[f'compare/{OLD}...{SHA}'], 'status', 'diverged'),
            (self.api[f'compare/{BASE}...{SHA}']['files'][0], 'filename', 'ops/tool.py'),
            (newer, 'filename', 'server/main.go'), (self.image, 'Architecture', 'amd64'),
            (self.labels, 'org.opencontainers.image.revision', OLD), (self.image, 'RepoDigests', [])
        ]:
            with self.subTest(key=key):
                original = obj[key]
                obj[key] = value
                self.denied()
                obj[key] = original

    def test_valid_archive_wrong_digest_reference(self):
        self.receipt['image'] = IMAGE.replace('e'*64, '0'*64)
        self.archive()
        self.denied()
        self.assertNotIn('"pull"', (self.root / 'calls').read_text())
    def test_main_advanced_during_pull(self):
        (self.root / 'drift').touch()
        self.denied()
        self.assertIn('"pull"', (self.root / 'calls').read_text())

    def test_rename_and_truncated_diff(self):
        change = self.api[f'compare/{SHA}...{TIP}']
        change['files'][0].update(status='renamed', previous_filename='web/app.mjs')
        self.denied()
        change['files'] = [dict(filename=f'ios/{i}', status='added') for i in range(300)]
        self.denied()

    def test_sender_to_adapter(self):
        sys.path.insert(0, str(OPS))
        try:
            import tinyserve_deploy as sender
        finally:
            sys.path.pop(0)
        self.tip['object']['sha'] = SHA

        def request(method, host, path, headers, body):
            if method == 'POST':
                result = self.invoke(body.decode(), auto=True)
                self.assertEqual(result.returncode, 0, result.stderr)
                return 200, result.stdout.encode()
            if path == '/health':
                return 200, b'{"status":"ok"}'
            return 401, b''

        self.assertEqual(sender.deliver(self.receipt, 'x'*32, request), 'f'*64)
    def test_swap_transaction_generation(self):
        (self.root / 'standalone_swap.py').write_text("""
import json, sys, pathlib
image, sha, previous = sys.argv[2::2]
folder = pathlib.Path.home() / '.km-standalone-swap' / 'tx'
folder.mkdir(parents=True)
(folder / 'intent.json').write_text(json.dumps(dict(old='a'*64, generation='a'*43, previous=previous,
                                                image=image, revision=sha, folder='tx')))
(folder / 'verified.json').write_text(json.dumps(dict(id='b'*64, generation='b'*43,
                                                    image=image, revision=sha)))
pathlib.Path('successor').write_text(json.dumps([dict(Id='b'*64, State=dict(Running=True),
                            Config=dict(Labels={'org.opencontainers.image.revision':sha}))]))
print('verified', sha)
""")
        result = self.invoke()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout)['generation_sha256'], hashlib.sha256(b'b'*43).hexdigest())
