"""Build the exact single-file adapter that TinyServe hashes and snapshots."""
from pathlib import Path
import sys


BOOT = b'''#!/usr/bin/python3 -I
import os, pwd, subprocess, sys, tempfile
from pathlib import Path
os.umask(0o077)
home = pwd.getpwuid(os.getuid()).pw_dir
if os.getuid() == 0 or len(sys.argv) != 1:
    sys.exit(1)
env = dict(HOME=home, PATH='/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin', GH_PROMPT_DISABLED='1')
with tempfile.TemporaryDirectory(dir=home, prefix='.km-release-') as d:
    resolver = Path(d) / 'standalone_publication.py'
    resolver.write_bytes(%r)
    (Path(d) / 'standalone_swap.py').write_bytes(%r)
    result = subprocess.run(['/usr/bin/python3', '-IB', str(resolver)], cwd='/', env=env)
    sys.exit(0 if result.returncode == 0 else 1)
'''


def bundle(resolver, swap):
    return BOOT % (resolver, swap)


if __name__ == '__main__':
    root = Path(__file__).resolve().parent
    sys.stdout.buffer.write(bundle(*(root.joinpath('standalone_' + name + '.py').read_bytes()
                                    for name in ('publication', 'swap'))))
