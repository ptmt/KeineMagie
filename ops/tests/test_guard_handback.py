import os
import plistlib
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

import test_launchd_guard as fixture
import first_host as first
import recurring_host as recurring
from forward_host import compact, sha

life = fixture.life


class Handback(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        system = fixture.LaunchGuard()
        system.setUp()
        self.system = compact(system.check()) + b'\n'
        self.label = 'homebrew.mxcl.tinyserve'
        self.status = system.status
        cellar = self.root/'Cellar'/'tinyserve'/'version'/'bin'
        cellar.mkdir(parents=True)
        (cellar/'tinyserved').write_bytes(b'binary')
        (self.root/'opt').symlink_to(cellar.parent, target_is_directory=True)
        self.binary = self.root/'opt'/'bin'/'tinyserved'
        self.launcher = self.root/'launcher'
        self.launcher.write_text(f'if test -x {self.binary}; then\nexec {self.binary}\nfi\nexec {self.binary}\n')
        self.plist = self.root/'agent.plist'
        self.plist.write_bytes(plistlib.dumps(dict(Label=self.label, ProgramArguments=[str(self.launcher)],
                                                   KeepAlive=True, RunAtLoad=True)))
        self.gui = compact(dict(launchd_label=self.label, binary=str(self.binary), launcher=str(self.launcher),
                                plist=str(self.plist), binary_sha256=life.file_hash(self.binary),
                                launcher_sha256=life.file_hash(self.launcher), plist_sha256=life.file_hash(self.plist)))
        self.args = SimpleNamespace(guard_installation=self.put('system', self.system),
                                    handback_guard_installation=self.put('gui', self.gui),
                                    guard_url=system.args.guard_url)
        self.sub: dict = dict(guard=sha(self.system), handback_guard=sha(self.gui))

    def put(self, name, data):
        path = self.root/name
        path.parent.mkdir(parents=True, exist_ok=True)
        life.private_atomic(path, data if isinstance(data, bytes) else compact(data))
        return path

    def test_review_includes_both_before_first_prompt(self):
        from contextlib import nullcontext
        from test_initial_publication import fixture, acceptance
        data = fixture()
        raw = compact(acceptance(data))
        data['artifact'] = sha(raw)
        pins = first.gate.Publication.parse(compact(data))
        self.args.artifact_evidence = self.put('artifact', raw)
        sub = dict(self.sub, **pins.subject(), uncertain={}, expires=int(first.time.time())+3600)
        current = first.gate.Current('1'*64, '2'*64, '3'*64, '4'*64)
        def stop(prompt):
            slot = self.root/'first-host.window'
            self.assertEqual((slot/'subject.json').read_bytes(), compact(sub))
            request = life.strict_json((slot/'request.txt').read_bytes().splitlines()[-1])['evidence']
            self.assertEqual(request['system_guard'], sha(self.system))
            self.assertEqual(request['handback_guard'], sha(self.gui))
            self.assertEqual(request['subject_sha256'], sha(compact(sub)))
            raise RuntimeError('fixture ended before consent')
        with patch.object(first, 'external_control', return_value=nullcontext(lambda: True)), \
             patch.object(first.gate, 'installed', return_value=(pins, ())), patch.object(life, 'ROOT', self.root), \
             patch.object(first, 'console'), patch.object(first, 'observe', return_value=current), \
             patch.object(first, 'confirm', stop), patch('builtins.print'), \
             self.assertRaisesRegex(RuntimeError, 'fixture ended before consent'):
            first.transition(self.args, sub, None)

    def test_bad_future_guard_before_review_window(self):
        from contextlib import nullcontext
        self.args.artifact_evidence = self.put('artifact', b'fixture')
        with patch.object(first, 'external_control', return_value=nullcontext()), \
             patch.object(first.gate, 'installed') as installed, patch.object(first, 'reserve') as reserve:
            installed.return_value = (installed, ())
            for change in (dict(handback_guard='0'*64), dict(guard=sha(self.gui)), dict(handback_guard=None)):
                with self.subTest(change=change), self.assertRaises(RuntimeError):
                    first.transition(self.args, dict(self.sub, **change), None)
            self.launcher.write_bytes(b'changed')
            with self.assertRaises(RuntimeError):
                first.transition(self.args, self.sub, None)
            reserve.assert_not_called()

    def test_forward_subject_and_receipt(self):
        host = recurring.fh
        sub = dict(self.sub, sha='c'*40, image='image', image_id='sha256:'+'1'*64, owner='owner',
                   old_id='2'*64, old_started='before', generation='generation', old_token_sha256='3'*64,
                   ci_run=1, ci_attempt=1, inventory='4'*64, uncertain={}, validator='5'*64,
                   artifact=sha(b'fixture'), helper_image='python@sha256:'+'6'*64, compose='7'*64,
                   volumes='8'*64, expires=int(host.time.time())+600,
                   markers={'canonical-activation-attempt.json':'9'*64, 'compose.canonical-recovery.yml':'a'*64},
                   runner_sha256={k:life.file_hash(recurring.ci.ROOT/k) for k in host.SOURCES})
        original = compact(sub)
        self.args.sha, self.args.image, self.args.ci_run = sub['sha'], sub['image'], '1'
        self.args.artifact_evidence = self.put('artifact', b'fixture')
        report = self.put('report', b'fixture')
        review = self.put('review', dict(subject_sha256=sha(original), independent_codex_approved=True,
                                         report=str(report), report_sha256=sha(b'fixture')))
        consent = self.put('consent', dict(subject_sha256=sha(original), authorized_maintenance=True))
        envelope = dict(version=2, subject=sub, review=str(review), consent=str(consent))
        self.args.forward_approval = self.put('approval', envelope)
        with patch.object(host, 'activation_writer'):
            accepted, snaps = host.inputs(self.args, self.root)
            self.assertEqual(compact(accepted), original)
            self.assertEqual(snaps[str(self.args.handback_guard_installation)][1], self.gui)
            host.save_first_guard(self.root, accepted, snaps, self.args)
            self.assertEqual((self.root/'guard-installation.json').read_bytes(), self.system)
            with self.assertRaises(FileExistsError):
                host.save_first_guard(self.root, accepted, snaps, self.args)
            self.put('gui', self.gui+b' ')
            sub['handback_guard'] = sha(self.gui+b' ')
            self.put('approval', envelope)
            with self.assertRaisesRegex(RuntimeError, 'different authority subject'):
                host.inputs(self.args, self.root)
            del sub['handback_guard']
            self.put('approval', envelope)
            with self.assertRaisesRegex(RuntimeError, 'incomplete handback'):
                host.inputs(self.args, self.root)

    def prepare(self):
        for name in ('ROOT', 'BASE', 'OVERRIDE'):
            path = self.root if name == 'ROOT' else self.put(name, b'compose')
            mock = patch.object(life, name, path)
            mock.start()
            self.addCleanup(mock.stop)
        self.put('lifecycle.lock', b'')
        self.put('recurring/authority.pem', b'fixture')
        self.put('recurring/guard.json', self.gui)
        self.put('first/guard-installation.json', self.system)
        markers = {name: life.file_hash(self.put(name, b'fixture')) for name in
                   ('canonical-activation-attempt.json', 'compose.canonical-recovery.yml')}
        self.sub.update(sha=recurring.ci.git('rev-parse', 'HEAD').decode().strip(), validator='a'*64,
                        helper_image='python@sha256:'+'1'*64, markers=markers, image='image')
        marker = self.put(recurring.fh.ATTEMPT, dict(subject=sha(compact(self.sub)), receipt=str(self.root/'first'),
                                                     attempt='b'*64))
        verified = self.put('first/verified.json', dict(attempt='b'*64, source_sha=self.sub['sha'], image='image',
                                                        no_rollback=True))
        self.put('first/artifact-evidence.json', dict.fromkeys(('startup_maintenance_refused','lifecycle_ack',
                 'startup_intent_handoff','preservation_fixtures','no_paid_calls','forward_held',
                 'authenticated_activation','controller_death'), True) |
                 dict(server_sha256=self.sub['validator'], source_sha=self.sub['sha'], image='image'))
        self.put('first/compose-hashes.json', {str(k):life.file_hash(k) for k in (life.BASE,life.OVERRIDE)})
        runner = {name:life.file_hash(recurring.ci.ROOT/name) for name in recurring.PINNED}
        self.policy = dict(version=2, attempt=life.file_hash(marker), verified=life.file_hash(verified),
                           subject=self.sub, guard_url=self.args.guard_url, runner_sha256=runner,
                           authority_sha256=sha(b'fixture'))
        self.put('recurring/policy.json', self.policy)
        self.target = f'gui/{os.getuid()}/{self.label}'
        self.live = (f'{self.target} = {{\n\tpath = {self.plist}\n\ttype = LaunchAgent\n\tstate = running\n'
                     f'\tprogram = {self.launcher}\n\tpid = 42\n\tcoalition = {{\n\t\tstate = active\n\t}}\n}}\n')
        self.queries = []
        self.listener = '127.0.0.1:7070'

    def run_command(self, cmd, **kwargs):
        if cmd[1] == 'print':
            self.queries.append(cmd[2])
            return self.live.encode()
        self.assertIn('42', cmd)
        if cmd[0] == '/bin/ps':
            return f'{os.getuid()} {os.getuid()} 1 {self.binary}\n'.encode()
        self.assertEqual(cmd[0], '/usr/sbin/lsof')
        if 'txt' in cmd:
            return f'p42\nftxt\ni{self.binary.stat().st_ino}\nn{self.binary.resolve()}\n'.encode()
        return f'p42\nf4\nn{self.listener}\n'.encode()

    def test_legacy_same_guard_only(self):
        self.sub = dict(guard=sha(self.gui))
        self.prepare()
        (self.root/'first/guard-installation.json').unlink()
        with patch.object(life, 'run', self.run_command), patch('urllib.request.urlopen') as get:
            get.return_value.__enter__.return_value.read.return_value = self.status
            recurring.Installation()
            self.assertEqual(self.queries, [self.target])
            self.put('recurring/guard.json', self.system)
            with self.assertRaisesRegex(RuntimeError, 'installation pin mismatch'):
                recurring.Installation()
            self.assertEqual(self.queries, [self.target])

    def test_receipt_to_live_gui(self):
        self.prepare()
        with patch.object(life, 'run', self.run_command), patch('http.client.HTTPConnection') as conn, \
             patch('urllib.request.urlopen', side_effect=AssertionError('unexpected fallback')):
            response = conn.return_value.getresponse.return_value
            response.status = 200
            response.read.return_value = self.status
            host = recurring.Installation()
            self.assertEqual(self.queries, [self.target, self.target])
            for old,new in [(self.target, 'system/'+self.label), ('running', 'waiting'),
                            (str(self.launcher), str(self.binary))]:
                with patch.object(self, 'live', self.live.replace(old,new)), self.assertRaises(RuntimeError):
                    host.verify()
            with patch.object(self, 'listener', 'wrong'), self.assertRaises(RuntimeError):
                host.verify()
            self.assertEqual(set(self.queries), {self.target})
            for name in ('first/guard-installation.json', 'first/verified.json', 'recurring/guard.json'):
                raw = (self.root/name).read_bytes()
                self.put(name, raw+b' ')
                with self.subTest(name=name), self.assertRaises(RuntimeError):
                    recurring.Installation()
                self.put(name, raw)
            self.sub['handback_guard'] = sha(self.gui+b' ')
            self.put('recurring/guard.json', self.gui+b' ')
            self.put('recurring/policy.json', self.policy)
            with self.assertRaisesRegex(RuntimeError, 'forward transition'):
                recurring.Installation()
