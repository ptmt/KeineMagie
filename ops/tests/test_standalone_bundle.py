import os
import subprocess
import tempfile
import unittest
from pathlib import Path


class BundleTest(unittest.TestCase):
    def test_floor(self):
        import sys
        from unittest.mock import patch
        sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
        try:
            import standalone_publication as pub
        finally:
            sys.path.pop(0)
        with patch.object(pub, 'docker', return_value=b'[{"Config":{"Image":"wrong"}}]'), patch.object(pub,'forward') as check:
            with self.assertRaises(ValueError):
                pub.verify_floor('a'*64, pub.BASELINE)
            pub.verify_floor('a'*64, 'b'*40)
            check.assert_called_once_with(pub.BASELINE, 'b'*40)

    def test_isolated(self):
        import sys
        sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
        try:
            from standalone_bundle import bundle
        finally:
            sys.path.pop(0)
        with tempfile.TemporaryDirectory() as root:
            path = Path(root) / 'adapter-random'
            code = b'''import sys,os,pathlib
assert sys.flags.isolated and os.environ['HOME']==os.path.expanduser('~')
assert pathlib.Path(__file__).with_name('standalone_swap.py').read_bytes()==b'checked'
assert sys.stdin.buffer.read()==b'input'
print('ok')
'''
            path.write_bytes(bundle(code, b'checked'))
            path.chmod(0o500)
            result = subprocess.run([str(path)], input=b'input', cwd='/', env={'PATH':'/usr/bin:/bin'},capture_output=True,check=True)
            self.assertEqual(result.stdout, b'ok\n')
            path.chmod(0o700)
            path.write_bytes(bundle(b'raise SystemExit(75)',b''))
            self.assertNotEqual(subprocess.run([str(path)],cwd='/').returncode,0)
