"""Host-side test transport. Only fixed operations on a fresh labelled sandbox."""
import json
import os
import secrets
import subprocess as sp
import sys

scope = 'km-p2-' + secrets.token_hex(12)
label = 'local.policy2=' + scope
private, edge, worker, server = [scope + '-' + n for n in ('private','edge','worker','server')]


def docker(*args, **kw):
    return sp.check_output(['docker', *args], timeout=30, **kw).decode().strip()


def owned(kind):
    return docker(kind, 'ls', *(['-a'] if kind == 'container' else []),
                  '--filter', 'label='+label, *(['--no-trunc'] if kind != 'volume' else []),
                  '--format', '{{.Name}}' if kind == 'volume' else '{{.ID}}').splitlines()


def cleanup():
    kinds = ('container','network','volume')
    for kind in kinds:
        for ident in owned(kind):
            docker(kind, 'rm', *(['-f'] if kind == 'container' else []), ident)
    if any(owned(kind) for kind in kinds):
        raise RuntimeError('sandbox cleanup incomplete: '+scope)
    print(scope, 'cleanup verified', file=sys.stderr)


PROBE = """import http.client,json,sys
out = {}
for key,path in [('health','/health'), ('private','/v1/history')]:
    c = http.client.HTTPConnection(sys.argv[1],8787,timeout=3)
    c.request('GET',path)
    out[key] = c.getresponse().status
    c.close()
print(json.dumps(out))"""


def run():
    image = docker('image','inspect','--format','{{.Id}}','python:3.12-alpine')
    base = ['run','--pull=never','--label',label,'--read-only','--cap-drop=ALL',
            '--security-opt=no-new-privileges','--tmpfs','/tmp:mode=1777,size=256m']
    mounts = []
    volumes = []
    for i, path in enumerate(['/lab'] + ['/lab/root/'+str(i) for i in range(6)]):
        name = scope+'-'+str(i)
        docker('volume','create','--label',label,name)
        if name not in owned('volume'):
            raise RuntimeError('foreign volume')
        volumes.append(name)
        mounts.extend(['--mount', 'type=volume,volume-nocopy,src='+name+',dst='+path])
    for net in (private,edge):
        docker('network','create','--internal','--label',label,net)
        info, = json.loads(docker('network','inspect',net))
        if not info['Internal'] or info['Id'] not in owned('network') or info['Containers']:
            raise RuntimeError('not isolated')
    docker(*base,'--rm','--network=none','--cap-add=CHOWN',*mounts,image,'sh','-ec',
           'chmod 700 /lab /lab/root /lab/root/*; chown 65532:65532 /lab/root/* /lab/root /lab')
    base += ['--user=65532:65532']
    service = [*base,'-d','--network',private,*mounts,'-w','/lab']
    controller = docker(*service,'--name',worker,image,'sleep','600')
    docker('exec','-i',controller,'tar','-xf','-',stdin=sys.stdin.buffer)
    current = None

    def dispatch(op):
        nonlocal current
        if op in ('prior','published'):
            if op == 'published':
                docker('rm',current)  # only after the verified clean stop
            current = docker(*service,'--name',server,'--pid=container:'+controller,image,
                             'python','-B','ops/tests/policy2_local.py',op)
            if op == 'prior':
                docker('network','connect',edge,current)
            return current
        if op == 'inspect':
            records = json.loads(docker('inspect',current,controller))
            for c in records:
                if (c['HostConfig']['PortBindings'] or c['HostConfig']['PublishAllPorts'] or
                        {m.get('Name') for m in c['Mounts'] if m['Type'] != 'tmpfs'} != set(volumes)):
                    raise RuntimeError('unexpected runtime')
            return records
        if op == 'volumes':
            return json.loads(docker('volume','inspect',*volumes))
        if op == 'private':
            return json.loads(docker('network','inspect',private))
        if op in ('connect','disconnect'):
            return docker('network',op,edge,current)
        if op in ('USR1','TERM'):
            return docker('kill','--signal='+op,current)
        if op == 'probe':
            return json.loads(docker(*base,'--rm','--network',edge,image,'python','-c',PROBE,server))
        raise RuntimeError('unknown sandbox operation')

    with sp.Popen(['docker','exec','-i','-e','LAB_SCOPE='+scope,controller,'python','-B','ops/tests/policy2_local.py',
                   'Migration.test_host_cutover','-v'], stdin=sp.PIPE, stdout=sp.PIPE, text=True) as test:
        assert test.stdout is not None and test.stdin is not None
        try:
            for line in test.stdout:
                print(json.dumps(dispatch(line.strip())),file=test.stdin,flush=True)
        finally:
            test.stdin.close()
        if test.wait():
            raise RuntimeError('Docker cutover failed')


if __name__ == '__main__':
    if os.environ.get('DOCKER_CONTEXT') or not os.environ.get('DOCKER_HOST','').startswith('unix:///'):
        raise RuntimeError('local Docker only')
    try:
        run()
    finally:
        cleanup()
