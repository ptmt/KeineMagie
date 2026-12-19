import sys
import unittest
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import first_host as h


def fixture() -> dict:
    return dict(sha='b'*40, image='ghcr.io/ptmt/diktat-server@sha256:'+'1'*64,
                image_id='sha256:'+'2'*64, validator='3'*64, artifact='4'*64,
                helper_image='python@sha256:'+'5'*64, ci_run=12, ci_attempt=2,
                history='6'*64, receipt_id=13, receipt_digest='sha256:'+'7'*64,
                protocol='restart-1')


def acceptance(data):
    import recurring_host as recurring
    return dict(source_sha=data['sha'], image=data['image'], server_sha256=data['validator'],
                protocol='restart-1', startup_maintenance_refused=True, lifecycle_ack=True,
                startup_intent_handoff=True, **dict.fromkeys(recurring.CHECKS, True))


class Publication(unittest.TestCase):
    def test_exact_pins(self):
        data = fixture()
        pins = h.gate.Publication.parse(h.compact(data))
        pins.match(pins.subject())
        for field in pins.subject():
            with self.subTest(field=field), self.assertRaises(RuntimeError):
                pins.match(dict(pins.subject(), **{field:True}))
        for change in (dict(sha='*'), dict(ci_attempt=True), dict(receipt_id=0),
                       dict(protocol='restart-0'), dict(image='latest'), dict(extra=True),
                       dict(sha='590c1eb3b5eae6245520541e09097f122f1cf623')):
            with self.assertRaises(RuntimeError):
                h.gate.Publication.parse(h.compact(dict(data, **change)))

    def test_remote_history_and_receipt(self):
        data = fixture()
        run = dict(id=12, run_number=7, run_attempt=2, workflow_id=88, head_sha=data['sha'],
                   head_branch='main', event='push', status='completed', conclusion='success',
                   updated_at='synthetic', path='.github/workflows/server-docker.yml')
        history = dict(total_count=1, workflow_runs=[run])
        def pinned():
            # Keep the installed history projection, including for pre-run-name rows.
            rows = [{k:v for k,v in row.items() if k not in ('name','display_title')}
                    for row in history['workflow_runs']]
            data['history'] = h.sha(h.compact(dict(history, workflow_runs=rows)))
            return h.gate.Publication.parse(h.compact(data))
        pins = pinned()
        item = dict(id=13, workflow_run=dict(id=12), name='server-image-receipt', expired=False,
                    digest=pins.receipt_digest)
        workflow = dict(id=230136481, name='Build server docker image', path='.github/workflows/server-docker.yml')
        title = 'Server from ' + 'c'*40
        run.update(name=title, display_title=title)
        def check(*pages):
            with patch.object(h.life, 'decoded', side_effect=[
                    dict(ref='refs/heads/main', object=dict(type='commit',sha=pins.sha)),
                    *(pages or (history,)), workflow, dict(total_count=1,artifacts=[item])]) as api:
                h.publication(pins)
                self.assertIn('actions/runs/12/artifacts',api.call_args.args[0][-1])
        with self.assertRaises(RuntimeError):
            check()  # Even a matching history digest cannot authorize a different workflow ID.
        run['workflow_id'] = 230136481
        pins = pinned()
        check()
        for field in ('name', 'display_title'):
            run[field] = 'Server from ' + 'd'*40
            with self.assertRaises(RuntimeError):
                check()
            run[field] = title
        workflow['name'] = title
        with self.assertRaises(RuntimeError):
            check()
        workflow['name'] = 'Build server docker image'
        old = dict(run, name=workflow['name'], display_title='legacy commit title')
        history['workflow_runs'].extend(dict(old,id=i) for i in range(100,200))
        history['total_count'] = 101
        pins = pinned()
        pages = [dict(total_count=101,workflow_runs=history['workflow_runs'][i:i+100]) for i in (0,100)]
        check(*pages)
        item['expired'] = True
        with self.assertRaisesRegex(RuntimeError,'receipt'):
            check(*pages)
        run['run_attempt'] = 3
        with self.assertRaisesRegex(RuntimeError,'history'):
            check(*pages)

    def test_exact_image_restart_acceptance(self):
        data = fixture()
        evidence = acceptance(data)
        def check(evidence):
            raw = h.compact(evidence)
            data['artifact'] = h.sha(raw)
            h.gate.Publication.parse(h.compact(data)).accept(raw)
        check(evidence)
        for name in evidence:
            incomplete = evidence.copy()
            del incomplete[name]
            with self.subTest(field=name, missing=True), self.assertRaisesRegex(RuntimeError, 'missing restart-1'):
                check(incomplete)
            for value in (False, 1, 'true'):
                with self.subTest(field=name, value=value), self.assertRaisesRegex(RuntimeError, 'missing restart-1'):
                    check(dict(incomplete, **{name:value}))

    def test_trust_root_not_request_owned(self):
        import stat
        import tempfile
        from unittest.mock import MagicMock
        with tempfile.TemporaryDirectory() as folder, patch.object(h.gate,'PIN_FILE',MagicMock()) as target:
            # Simulate root metadata only. Exercise the real snapshot and JSON reader.
            path = Path(folder).resolve()/'pins'
            target.__fspath__.return_value = str(path)
            target.parents = [MagicMock()]
            parent = target.parents[0].lstat.return_value
            parent.st_uid, parent.st_mode = 0, stat.S_IFDIR | 0o755
            info = target.lstat.return_value
            info.st_uid, info.st_mode, info.st_nlink = 0, stat.S_IFREG | 0o444, 1
            with self.assertRaises(RuntimeError):
                h.gate.installed()
            path.write_bytes(h.compact(fixture()))
            original = h.gate.installed()
            self.assertEqual(original[0],h.gate.Publication.parse(path.read_bytes()))
            path.rename(path.with_suffix('.old'))
            path.write_bytes(h.compact(fixture()))
            self.assertNotEqual(original,h.gate.installed())
            for obj, key, bad in ((parent,'st_uid',501), (parent,'st_mode',stat.S_IFDIR | 0o775),
                                  (info,'st_uid',501), (info,'st_mode',stat.S_IFREG | 0o644),
                                  (info,'st_nlink',2)):
                with patch.object(obj,key,bad), self.assertRaises(RuntimeError):
                    h.gate.installed()
            path.unlink()
            path.symlink_to(path.with_suffix('.old'))
            with self.assertRaises(RuntimeError):
                h.gate.installed()
