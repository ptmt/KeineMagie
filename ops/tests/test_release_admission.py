from contextlib import contextmanager
from dataclasses import replace
from pathlib import Path
import sys
import time
import unittest
from unittest.mock import Mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import release_admission as admission


class ProtectedAdmission(unittest.TestCase):
    def test_requires_continuous_authority_over_frozen_current_state(self):
        now = int(time.time())
        current = admission.Current(*[x * 64 for x in 'abcd'])
        evidence = admission.Binding('1'*64, '2'*64, '3'*64, '4'*64, now+60, current)
        active = []
        @contextmanager
        def hold(binding):
            active.append(binding)
            try:
                yield lambda: active == [binding]
            finally:
                active.clear()
        for field in ('subject', 'report', 'review', 'consent', 'current'):
            changed = replace(evidence, **{field: replace(current, writers='f'*64)
                                         if field == 'current' else 'f'*64})
            runner = Mock()
            with self.assertRaisesRegex(RuntimeError, 'drift'):
                admission.dispatch(Mock(side_effect=[evidence, changed]), hold, runner)
            runner.assert_not_called()
        for decision in (False, None, 1, 'yes'):
            @contextmanager
            def denied(_):
                yield lambda: decision
            with self.assertRaisesRegex(RuntimeError, 'authority'):
                admission.dispatch(lambda: evidence, denied, runner)
            runner.assert_not_called()
        @contextmanager
        def revoked(_):
            yield Mock(side_effect=[True, False])
        with self.assertRaisesRegex(RuntimeError, 'lost authority'):
            admission.dispatch(lambda: evidence, revoked, runner)
        runner.assert_not_called()
        expired = replace(evidence, expires=now)
        with self.assertRaisesRegex(RuntimeError, 'expired'):
            admission.dispatch(lambda: expired, hold, runner)
        runner.assert_not_called()
        self.assertEqual(admission.dispatch(lambda: evidence, hold, lambda: active[0]), evidence)
        self.assertEqual(active, [])
