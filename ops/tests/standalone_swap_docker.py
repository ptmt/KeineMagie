"""Opt-in disposable Docker test. Two isolated internal bridges; no live mounts or routes."""
from contextlib import ExitStack
import secrets
import sys
import tempfile
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import standalone_swap as s

SERVER = r"""
import fcntl, http.server, json, os, secrets, signal, sys
from pathlib import Path
root = Path('/app/data/lifecycle')
lock = (root/'process.lock').open('a')
fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
if (root/'process.json').exists():
    for key in ['standalone-clean', 'maintenance', 'complete']:
        (root/(key+'.json')).unlink()
gen = secrets.token_urlsafe(32)
def record(key, state):
    p = root/(key+'.json')
    p.with_suffix('.tmp').write_text(json.dumps(dict(generation=gen, version=1, pid=1, state=state)))
    p.with_suffix('.tmp').replace(p)
def drain(*args):
    record('maintenance', 'fenced')
    record('complete', 'complete')
def stop(*args):
    record('standalone-clean', 'standalone-stop')
    sys.exit(0)
signal.signal(signal.SIGUSR1, drain)
signal.signal(signal.SIGTERM, stop)
record('process','running')
class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(401 if self.path.startswith('/v1/') else 200)
        self.end_headers()
http.server.HTTPServer(('0.0.0.0',8787),Handler).serve_forever()
"""

WORKER = r"""
import http.server
class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200 if self.headers.get('Authorization') == 'Bearer fixture' else 403)
        self.end_headers()
        self.wfile.write(b'{"ready":true,"version":1,"capacity":1}')
http.server.HTTPServer(('0.0.0.0',8091), Handler).serve_forever()
"""


def main():
    prefix = 'km-fixture-' + secrets.token_hex(8) + '-'
    names = {k: prefix + k.lower() for k in ('PRIVATE', 'EDGE', 'BACKEND', 'WORKER',
                                              'DATA', 'CACHE', 'TOKEN', 'LEGACY')}
    image = 'python@' + s.HELPER
    d = s.docker
    with ExitStack() as stack:
        tmp = Path(stack.enter_context(tempfile.TemporaryDirectory()))
        stack.enter_context(patch.multiple(s, **names, WORKER_IMAGE=s.HELPER))
        for net in [s.PRIVATE, s.EDGE]:
            d('network', 'create', '--internal', net)
            stack.callback(d, 'network', 'rm', net)
        for vol in [s.DATA, s.CACHE, s.TOKEN]:
            d('volume', 'create', vol)
            stack.callback(d, 'volume', 'rm', vol)
        mounts = ['-v', s.DATA + ':/app/data:rw', '-v', s.CACHE + ':/app/cache:rw']
        d('run', '--rm', '--pull=never', '--network=none', *mounts, '-v', s.TOKEN + ':/auth',
          image, 'sh', '-ec', 'mkdir /app/data/lifecycle /app/data/podcasts; '
          'echo fixture > /auth/token; echo {} > /app/data/auth.json; '
          'echo \'{"jobs":[],"budgets":{}}\' >/app/data/podcasts/jobs.json; '
          'chown -R 65532:65532 /app/data /app/cache')
        for name, script, net, alias, args in [
            (s.LEGACY, 'pass', 'none', [], []),
            (s.WORKER, WORKER, s.PRIVATE, ['--network-alias=podcast-worker'], []),
            (s.BACKEND, SERVER, s.EDGE, ['--network-alias=' + s.BACKEND, '--network-alias=backend'],
             [*mounts, '-v', s.TOKEN + ':/token:ro', '--stop-timeout=7200', '--memory=256m',
              '-e', 'TEST=synthetic $value']),
        ]:
            d('run', '-d', '--name', name, '--network', net, *alias, *args,
              '--label=traefik.enable=false', '--user', s.USER, '--pull=never', image,
              'python', '-IB', '-c', script)
            def remove(current):
                ids = d('ps', '-aq', '--filter', 'name=^/' + current + '(-retired-.*)?$').decode().split()
                if ids:
                    d('rm', '-f', *ids)
            stack.callback(remove, name)
        d('wait', s.LEGACY)
        d('network', 'connect', '--alias', s.BACKEND, '--alias', 'backend', s.PRIVATE, s.BACKEND)
        target = s.inspect(image, 'image')
        target['Config']['Labels'] = {'traefik.enable': 'false'}

        def fixture(*_):
            old = s.inspect(s.BACKEND)
            worker = s.inspect(s.WORKER)
            s.ready(worker)
            s.check_live(old, worker, True)
            return old, worker, target

        def internal_probe():
            r = s.helper(s.EDGE, b'import http.client,sys; c=http.client.HTTPConnection(sys.argv[1],8787,timeout=4); c.request("GET","/health"); sys.exit(c.getresponse().status!=200)', [s.BACKEND])
            s.require(r.returncode == 0, 'edge probe failed')

        stack.enter_context(patch.multiple(s, preflight=fixture, public=internal_probe))
        for i in range(2):
            with s.transaction(tmp / 'state') as tx:
                s.rotate(tx, image, str(i+1), str(i))
                print('verified disposable swap', i+1)
        last = s.inspect(s.BACKEND)
        s.refence(last)
        s.check_live(last, s.inspect(s.WORKER), False)
        d('kill', last['Id'])
        d('wait', last['Id'])
        try:
            s.observe('backup', '', tmp)
        except s.Refusal:
            print('verified edge detachment and crash refusal')
        else:
            raise AssertionError('accepted killed writer')


if __name__ == '__main__':
    main()
