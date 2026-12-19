import sys
import unittest
from pathlib import Path
from dataclasses import replace

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import policy2_first as first
import release_admission as gate
from policy2_archive import fixture, document, PINS, ADAPTER
from unittest.mock import patch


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
            installation = patch.object(first, 'installed', fixture)
            installation.start()
            self.addCleanup(installation.stop)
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
                    self.assertEqual(record['policy'], fixture().policy)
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
        from unittest.mock import patch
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
            sub = dict(expires=int(time.time())+600, inventory='1'*64, **PINS.subject())
            current = gate.Current('1'*64,'2'*64,'3'*64,'4'*64)
            mock(first, 'installed', fixture())
            mock(gate.Publication, 'verify_source', None)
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

    def test_new_publication(self):
        import policy2_admin as admin
        import recurring_host as recurring
        image = 'sha256:' + '3'*64
        pins = gate.Publication('4'*40, 77, 2, 'ghcr.io/ptmt/diktat-server@'+image, image,
                                '5'*64, 'python@sha256:'+'1'*64, '2'*64, '6'*64, 88,
                                'sha256:'+'7'*64, 'restart-1')
        evidence: dict = dict.fromkeys(recurring.CHECKS, True)
        evidence.update(protocol='first-policy2-restart-1', source_sha=pins.sha, image=pins.image,
                        server_sha256=pins.validator, predecessor=gate.life.CANONICAL_SOURCE,
                        startup_maintenance_refused=True, lifecycle_ack=True,
                        startup_intent_handoff=True, prior_reader_and_writer_compatible=False,
                        unchanged_store_contract=False, predecessor_snapshot_accepted=True,
                        prior_rejects_policy2=True, policy2_liability_preserved=True,
                        target_only_recovery=True)
        raw = gate.compact(evidence)
        pins = replace(pins, artifact=gate.sha(raw))
        with patch.object(first, 'installed', return_value=fixture(pins)):
            admin.accept(pins, raw)
            for field in ('ci_run', 'ci_attempt', 'receipt_id', 'receipt_digest', 'sha', 'validator', 'image_id'):
                with self.subTest(field=field), self.assertRaises(RuntimeError):
                    admin.accept(replace(pins, **{field:getattr(PINS, field)}), raw)

    def test_independent_policy(self):
        from unittest.mock import patch
        from tempfile import TemporaryDirectory
        import policy2_admin as admin
        with TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            with patch.object(first, 'PIN_FILE', root/'missing'), \
                    patch.object(gate, 'PIN_FILE', root/'publication'), \
                    patch.object(gate, 'installed', return_value=(PINS, ())), \
                    patch.object(admin, 'FLOOR', root/'floor'), patch.object(admin, '_exchange') as broker:
                current = gate.Current(*[x*64 for x in 'abcd'])
                binding = gate.Binding('1'*64, '2'*64, '3'*64, '4'*64, 4000000000, current)
                with self.assertRaises((RuntimeError, FileNotFoundError)):
                    admin._dispatch(lambda: binding, self.fail, None)
                broker.assert_not_called()
                first.PIN_FILE.write_bytes(gate.compact(document()))
                first.PIN_FILE.chmod(0o644)
                with self.assertRaisesRegex(RuntimeError, 'unprotected'):
                    first.installed()

    def test_not_compatible(self):
        import policy2_admin as admin
        import recurring_host as recurring
        p = fixture().policy
        image = 'ghcr.io/ptmt/diktat-server@' + p['image']
        evidence: dict = dict.fromkeys(recurring.CHECKS, True)
        evidence.update(protocol=p['protocol'], source_sha=p['source'], image=image,
                        server_sha256=PINS.validator, predecessor=p['predecessor'],
                        startup_maintenance_refused=True, lifecycle_ack=True,
                        startup_intent_handoff=True, prior_reader_and_writer_compatible=False,
                        unchanged_store_contract=False, predecessor_snapshot_accepted=True,
                        prior_rejects_policy2=True, policy2_liability_preserved=True,
                        target_only_recovery=True)
        raw = gate.compact(evidence)
        pins = replace(PINS, artifact=gate.sha(raw))
        with self.assertRaises(RuntimeError):
            pins.accept(raw)
        with patch.object(first, 'installed', return_value=fixture(pins)):
            admin.accept(pins, raw)
        for key, value in [('prior_reader_and_writer_compatible', True), ('protocol','restart-1'),
                           ('unchanged_store_contract', True), ('predecessor_snapshot_accepted',False),
                           ('forward_held',False), ('target_only_recovery',1), ('prior_rejects_policy2',False)]:
            altered = gate.compact(dict(evidence, **{key:value}))
            changed = replace(pins, artifact=gate.sha(altered))
            with patch.object(first, 'installed', return_value=fixture(changed)), self.assertRaises(RuntimeError):
                admin.accept(changed, altered)

    def test_sealing_cannot_select_another_target(self):
        with patch.object(first, 'installed', return_value=fixture()):
            with self.assertRaisesRegex(RuntimeError, 'unapproved executable'):
                with first.sealed_server(Path('missing'), 'f'*64):
                    self.fail()

    def test_exact_pins(self):
        for change in (dict(denied='*'), dict(denied=PINS.validator), dict(predecessor='a'*40),
                       dict(adapter={}), dict(adapter=dict(ADAPTER, extra='f'*64)),
                       dict(publication_sha256='0'*64), dict(extra=True)):
            with self.subTest(change=change), self.assertRaises(RuntimeError):
                first.parse(gate.compact(dict(document(), **change)), PINS, ())
        for name in ADAPTER:
            with self.subTest(name=name), self.assertRaises(RuntimeError):
                first.parse(gate.compact(dict(document(), adapter={**ADAPTER, name:'a'*64})), PINS, ())
