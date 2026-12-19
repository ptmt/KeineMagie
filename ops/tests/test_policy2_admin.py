import sys
import unittest
from pathlib import Path
from dataclasses import replace

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import policy2_first as first
import release_admission as gate


class FirstOnly(unittest.TestCase):
    def test_local_socket_cannot_grant_authority(self):
        import policy2_admin as admin
        import socket
        from tempfile import TemporaryDirectory
        from unittest.mock import patch
        with TemporaryDirectory() as tmp, socket.socket(socket.AF_UNIX) as impostor:
            path = Path(tmp).resolve()/'s'
            path.parent.chmod(0o720)
            impostor.bind(str(path))
            with patch.object(admin, 'SOCKET', path), self.assertRaisesRegex(RuntimeError,'unprotected'):
                admin._exchange('acquire', {})

    def test_service_authority_and_commitment(self):
        import policy2_admin as admin
        from tempfile import TemporaryDirectory
        from unittest.mock import patch
        import time
        current = gate.Current(*[x*64 for x in 'abcd'])
        binding = gate.Binding('1'*64, '2'*64, '3'*64, '4'*64, int(time.time())+600, current)
        with TemporaryDirectory() as tmp:
            floor = Path(tmp).resolve()/'floor'
            with patch.object(admin, 'FLOOR', floor), patch.object(admin, '_exchange') as broker:
                def execute():
                    return admin._dispatch(lambda: binding, lambda: floor.read_bytes(), None)
                broker.return_value = False
                with self.assertRaises(RuntimeError):
                    execute()
                self.assertFalse(floor.exists())
                calls = []
                def check(op, record):
                    calls.append(op)
                    self.assertEqual(record['service'], 'keinemagie')
                    self.assertEqual(record['policy'], first.POLICY)
                    self.assertEqual(record['adapter']['policy2_admin.py'], gate.life.file_hash(admin.__file__))
                    self.assertEqual(record['binding']['current']['writers'], current.writers)
                    return True
                broker.side_effect = check
                saved = execute()
                self.assertEqual(calls, ['acquire','check','commit-target-only','readback'])
                with self.assertRaises(RuntimeError):
                    execute()
                incident = 'e'*64
                with self.assertRaises(RuntimeError):
                    admin._dispatch(lambda: replace(binding, report='9'*64), self.fail, incident)
                admin._dispatch(lambda: binding, lambda: None, incident)
                self.assertEqual(calls[-3:], ['recover-held','check','readback'])
                self.assertEqual(floor.read_bytes(), saved)


    def test_host_handoff_under_custody(self):
        import policy2_admin as admin
        from tempfile import TemporaryDirectory
        from types import SimpleNamespace
        from unittest.mock import patch, Mock
        from contextlib import ExitStack
        import time
        life, host = gate.life, gate.host
        with TemporaryDirectory() as tmp, ExitStack() as stack:
            root = Path(tmp).resolve()
            def mock(module, name, value):
                return stack.enter_context(patch.object(module, name, return_value=value))
            stack.enter_context(patch.object(life, 'ROOT', root))
            stack.enter_context(patch.object(admin, 'FLOOR', root/'floor'))
            def private(name, data):
                path = root/name
                life.private_atomic(path, data, exclusive=True)
                return str(path)
            report = private('report', b'synthetic')
            review = private('review', gate.compact(dict(report=report)))
            consent = private('consent', b'synthetic-consent-digest-input')
            envelope = private('envelope', gate.compact(dict(review=review, consent=consent)))
            evidence = private('artifact', b'synthetic')
            args = SimpleNamespace(action='forward', recover_held=None, activate_canonical_owner=None,
                                   activation_approval=None, deployment=root, forward_approval=envelope,
                                   artifact_evidence=evidence, guard_installation=evidence, source=root)
            sub = dict(expires=int(time.time())+600, inventory='1'*64, validator=first.TARGET)
            current = gate.Current('1'*64,'2'*64,'3'*64,'4'*64)
            mock(gate, 'installed', (Mock(), 'identity'))
            mock(admin, 'verify_archive', None)
            mock(admin, 'accept', None)
            mock(admin.first_host, 'publication', None)
            mock(life, 'guard', None)
            mock(host, 'inputs', (sub, {p:life.input_snapshot(p,private=True) for p in
                                        (report, review, consent, envelope)}))
            preview = mock(admin, '_preview', current)
            broker = mock(admin, '_exchange', True)
            runner = mock(life, 'host_runner', 'entered')
            def change(op, record):
                if op == 'readback':
                    Path(report).write_bytes(b'drift')
                return True
            broker.side_effect = change
            with self.assertRaisesRegex(RuntimeError,'drift|changed'):
                admin.transition(args, root)
            runner.assert_not_called()
            self.assertTrue(admin.FLOOR.exists())
            self.assertGreaterEqual(preview.call_count, 2)
            stack.enter_context(patch.object(admin, 'FLOOR', root/'another-installation'))
            Path(report).write_bytes(b'synthetic')
            host.inputs.return_value[1][report] = life.input_snapshot(report, private=True)
            broker.side_effect = None
            self.assertEqual(admin.transition(args, root), 'entered')
            runner.assert_called_once()
            incident = dict(subject=gate.sha(gate.compact(sub)), attempt='a'*64, report=report,
                            report_sha256=life.file_hash(report), approved_held_only=True)
            args.recover_held = private('incident', gate.compact(incident))
            marker = Path(private(host.ATTEMPT, gate.compact(dict(subject=incident['subject'], attempt='b'*64))))
            broker.reset_mock()
            with self.assertRaisesRegex(RuntimeError,'attempt'):
                admin.transition(args, root)
            broker.assert_not_called()
            marker.write_bytes(gate.compact(dict(subject=incident['subject'], attempt=incident['attempt'])))
            self.assertEqual(admin.transition(args, root), 'entered')
            self.assertEqual(broker.call_args_list[0].args[0], 'recover-held')
            self.assertEqual(broker.call_args_list[0].args[1]['incident'], life.file_hash(args.recover_held))
            self.assertEqual(preview.call_count, 4)

    def test_not_compatible(self):
        import policy2_admin as admin
        import recurring_host as recurring
        p = first.POLICY
        image = 'ghcr.io/ptmt/diktat-server@' + p['image']
        evidence: dict = dict.fromkeys(recurring.CHECKS, True)
        evidence.update(protocol=p['protocol'], source_sha=p['source'], image=image,
                        server_sha256=first.TARGET, predecessor=p['predecessor'],
                        startup_maintenance_refused=True, lifecycle_ack=True,
                        startup_intent_handoff=True, prior_reader_and_writer_compatible=False,
                        unchanged_store_contract=False, predecessor_snapshot_accepted=True,
                        prior_rejects_policy2=True, policy2_liability_preserved=True,
                        target_only_recovery=True)
        raw = gate.compact(evidence)
        pins = gate.Publication(p['source'], 50479153491, 1, image, p['image'], first.TARGET,
                                'python@sha256:'+'1'*64, gate.sha(raw), '2'*64, 17306681675,
                                'sha256:29e75f63505ccd0ed7f88bb792590310b800483dc088e46fc202b576d00f4359',
                                'restart-1')
        with self.assertRaises(RuntimeError):
            pins.accept(raw)
        admin.accept(pins, raw)
        for key, value in [('prior_reader_and_writer_compatible', True), ('protocol','restart-1'),
                           ('unchanged_store_contract', True), ('predecessor_snapshot_accepted',False),
                           ('forward_held',False), ('target_only_recovery',1), ('prior_rejects_policy2',False)]:
            altered = gate.compact(dict(evidence, **{key:value}))
            with self.assertRaises(RuntimeError):
                admin.accept(replace(pins, artifact=gate.sha(altered)), altered)
