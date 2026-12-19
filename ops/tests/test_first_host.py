import os
import sys
import tempfile
import unittest
from contextlib import contextmanager
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import first_host as h
from test_initial_publication import acceptance, fixture


class FirstHost(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        data = fixture()
        self.artifact = self.root/'artifact'
        self.artifact.write_bytes(h.compact(acceptance(data)))
        data['artifact'] = h.life.file_hash(self.artifact)
        self.pins = h.gate.Publication.parse(h.compact(data))
        installed = patch.object(h.gate, "installed", return_value=(self.pins, (1,)))
        self.installed = installed.start()
        self.addCleanup(installed.stop)
        root = patch.object(h.life, 'ROOT', self.root)
        root.start()
        self.addCleanup(root.stop)

    def test_installed_policy_cannot_grant_control(self):
        with patch.object(h, 'reserve') as review:
            with self.assertRaisesRegex(RuntimeError, 'external exclusion'):
                h.transition(None, None, None)
            review.assert_not_called()
            self.assertEqual(list(self.root.iterdir()), [self.artifact])

    def test_process_death_fences_second_controller(self):
        pid = os.fork()
        if not pid:
            try:
                with h.reserve():
                    os._exit(7)
            finally:
                os._exit(8)
        self.assertEqual(os.waitpid(pid, 0)[1], 7 << 8)
        with self.assertRaises(FileExistsError):
            with h.reserve():
                self.fail('reopened ambiguous window')
    def run_fixture(self, verdict='APPROVE', auth=None, handoff=None, lost=False, drift=False):
        from argparse import Namespace
        from contextlib import ExitStack
        self.calls = []
        sub: dict = dict(self.pins.subject(), inventory='1'*64, expires=int(h.time.time())+3600,
                   uncertain={'private-path':'3'*64}, owner='private-owner')
        current = h.gate.Current(sub['inventory'], '2'*64, '3'*64, '4'*64)

        @contextmanager
        def control():
            yield lambda: not (lost and "owner" in self.calls)

        def inspect(request, folder):
            self.calls.append('inspect')
            self.assertNotIn(b'private-', request)
            result = dict(challenge=h.life.strict_json(request.splitlines()[-1])["challenge"], subject_sha256=h.sha(h.compact(sub)),
                          decision=verdict, blockers=[], assessments={k:'synthetic only' for k in h.RISKS})
            events: list[dict] = [dict(type=kind) for kind in h.EVENTS]
            events[2]['item'] = dict(type='agent_message', text=h.compact(result).decode())
            return b'\n'.join(map(h.compact, events))

        def owner(digest):
            self.calls.append('owner')
            if auth:
                auth(self.root/'first-host.window')

        def inputs(args, root, sources):
            slot = Path(args.forward_approval).parent
            return sub, {str(path):h.life.input_snapshot(path, private=True)
                         for path in slot.iterdir() if path.is_file()}

        def run(args):
            self.calls.append('runner')
            if handoff:
                raise handoff
            return 0

        with ExitStack() as stack:
            for name, fn in dict(external_control=control, observe=lambda *a:current,
                                 inspect_request=inspect, authenticate=owner,
                                 confirm=lambda *a:None, console=lambda:None, publication=lambda pins:None).items():
                stack.enter_context(patch.object(h, name, fn))
            stack.enter_context(patch.object(h.life, 'guard'))
            stack.enter_context(patch('builtins.print'))
            stack.enter_context(patch.object(h.host, 'inputs', inputs))
            stack.enter_context(patch.object(h.host, 'inspect_all'))
            stack.enter_context(patch.object(h.host, 'backend', return_value={'State':{'Running':True}}))
            stack.enter_context(patch.object(h.host, 'check_old'))
            seen = h.gate.Current('a'*64, 'b'*64, 'c'*64, 'd'*64) if drift else current
            stack.enter_context(patch.object(h.gate.Publication, 'verify_source'))
            stack.enter_context(patch.object(h.gate, 'preview_linux', return_value=seen))
            stack.enter_context(patch.object(h.life, 'host_runner', run))
            args = Namespace(action='forward', recover_held=None, activate_canonical_owner=None,
                             activation_approval=None, deployment=self.root, source=self.root, artifact_evidence=self.artifact)
            return h.transition(args, sub, self.root/'validator')

    def test_incomplete_publication_before_reservation_or_review(self):
        data = fixture()
        evidence = acceptance(data)
        for key in ('startup_maintenance_refused', 'lifecycle_ack', 'startup_intent_handoff'):
            del evidence[key]
        self.artifact.write_bytes(h.compact(evidence))
        data['artifact'] = h.life.file_hash(self.artifact)
        self.pins = h.gate.Publication.parse(h.compact(data))
        self.installed.return_value = (self.pins, (1,))
        with patch.object(h, 'reserve', wraps=h.reserve) as reserve:
            with self.assertRaisesRegex(RuntimeError, 'missing restart-1'):
                self.run_fixture()
            self.assertEqual(self.calls, [])
            reserve.assert_not_called()
        self.assertFalse((self.root/'first-host.window').exists())

    def test_exact_binding(self):
        self.assertEqual(self.run_fixture(), 0)
        self.assertEqual(self.calls, ['inspect','owner','runner'])
        self.assertTrue((self.root/'first-host.window/dispatch.json').exists())

    def test_denial_before_auth(self):
        with self.assertRaises(RuntimeError):
            self.run_fixture(verdict='BLOCK')
        self.assertEqual(self.calls, ['inspect'])

    def test_interrupted_auth(self):
        def cancel(slot):
            raise KeyboardInterrupt
        with self.assertRaises(KeyboardInterrupt):
            self.run_fixture(auth=cancel)
        self.assertFalse((self.root/'first-host.window/approval.json').exists())

    def test_changed_review_after_auth(self):
        with self.assertRaises(RuntimeError):
            self.run_fixture(auth=lambda slot:(slot/'events.jsonl').write_bytes(b'{}'))
        self.assertNotIn('runner', self.calls)

    def test_interrupted_runner(self):
        with self.assertRaises(KeyboardInterrupt):
            self.run_fixture(handoff=KeyboardInterrupt)
        self.assertTrue((self.root/'first-host.window/dispatch.json').exists())

    def test_admitted_incomplete(self):
        with self.assertRaises(h.host.AdmittedReceiptFailure):
            self.run_fixture(handoff=h.host.AdmittedReceiptFailure)
        self.assertTrue((self.root/'first-host.window/approval.json').exists())
    def test_publication_rejects_new_target(self):
        with patch.object(h.life, 'decoded', return_value={'ref':'refs/heads/main',
                          'object':{'type':'commit','sha':'a'*40}}):
            with self.assertRaisesRegex(RuntimeError, 'main'):
                h.publication(self.pins)

    def test_wrong_publication_before_preview(self):
        from argparse import Namespace
        with self.assertRaisesRegex(RuntimeError, 'publication'):
            h.observe(self.pins, Namespace(), dict(self.pins.subject(), ci_attempt=True), self.root/'validator')
    def test_lost_control_after_auth(self):
        with self.assertRaisesRegex(RuntimeError, 'exclusion lost'):
            self.run_fixture(lost=True)
        self.assertFalse((self.root/'first-host.window/approval.json').exists())

    def test_migration_binding_drift(self):
        with self.assertRaisesRegex(RuntimeError, 'unreviewed'):
            self.run_fixture(drift=True)
        self.assertNotIn('runner', self.calls)
        self.assertFalse((self.root/'first-host.window/approval.json').exists())
    def test_replayed_report(self):
        doc = dict(challenge='1'*64, subject_sha256='2'*64, decision='APPROVE',
                   blockers=[], assessments={k:'synthetic only' for k in h.RISKS})
        seq: list[dict] = [dict(type=kind) for kind in h.EVENTS]
        seq[2]['item'] = dict(type='agent_message', text=h.compact(doc).decode())
        events = b'\n'.join(map(h.compact, seq))
        for challenge, digest in [('3'*64, '2'*64), ('1'*64, '3'*64)]:
            with self.assertRaises(RuntimeError):
                h.decision(events, challenge, digest)

    def test_refuse_substituted_gui_before_execution(self):
        with patch.object(h, 'console'), patch.object(h, 'read', return_value=b'untrusted'), \
             patch.object(h.subprocess, 'run') as invoke:
            with self.assertRaisesRegex(RuntimeError, 'wrong GUI'):
                h.authenticate('a'*64)
            invoke.assert_not_called()
    def test_replaced_pin_file_after_auth(self):
        def replace(slot):
            self.installed.return_value = (self.pins, (2,))
        with self.assertRaisesRegex(RuntimeError,'publication'):
            self.run_fixture(auth=replace)
        self.assertNotIn('runner', self.calls)
