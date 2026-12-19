#!/usr/bin/env python3
"""Stateful fake executable. Runs real helper subprocesses with temporary volumes."""
import json
import os
from pathlib import Path
import subprocess
import sys

root = Path(os.environ['KM_FAKE'])
a = sys.argv[1:]
with (root / 'commands.jsonl').open('a') as f:
    f.write(json.dumps([Path(sys.argv[0]).name] + a) + '\n')
s = json.loads((root / 'docker.json').read_text())

def save():
    (root / 'docker.json').write_text(json.dumps(s))

def out(obj):
    print(json.dumps(obj))

name = Path(sys.argv[0]).name
if name == 'docker-compose':
    a = ['compose'] + a
def staged_review_race():
    if s.get('staged_review_race'):
        for p in (root/'receipts').rglob('compose.fenced.yml'):
            s['staged_lookups']=s.get('staged_lookups',0)+1;save()
            if s['staged_lookups'] != s.get('staged_race_lookup',1):return
            text=p.read_text()
            if s['staged_review_race']=='symlink':
                target=p.with_suffix('.target');target.write_text(text);p.unlink();p.symlink_to(target)
            else:
                key=s['staged_review_race']
                import re
                text=re.sub(r'('+key+r': )[^\n]+',r'\1"synthetic-drift"',text)
                p.write_text(text)

if name == 'gh':
    if a[:2] == ['run','view'] and s.get('diagnostic_drift_path'):
        p=Path(s['diagnostic_drift_path']);info=p.stat();os.utime(p,ns=(info.st_atime_ns,info.st_mtime_ns+1000000))
    if a[:1] == ['api']:
        if '/reviews/' in a[1]:staged_review_race()
        out(s['review'] if '/reviews/' in a[1] else s['pull_request']);sys.exit()
    if a[:2] == ['run', 'download']:
        if s.get('missing_publication'): sys.exit(1)
        (Path(a[a.index('--dir')+1])/'image-receipt.json').write_text(json.dumps(s['publication']))
    else:
        out({k:s['ci'][k] for k in a[a.index('--json')+1].split(',') if k in s['ci']})
    sys.exit()
if name == 'git':
    if 'show' in a and a[-1].startswith('2e132740') and a[-1].endswith('server/drain_protocol.go'):
        staged_review_race()
    if 'rev-parse' in a:
        print(s['pull_request']['head']['sha']);sys.exit()
    if 'diff' in a and '--name-only' in a:
        print(s.get('changed_paths','ops/keinemagie_lifecycle.py'));sys.exit()
    if 'show' in a:
        target = a[-1].split(':', 1)[1]
        data=(Path(os.environ['KM_SOURCE']) / target).read_bytes()
        if s.get('bad_runner') and target=='ops/keinemagie_lifecycle.py':data+=b'changed'
        if s.get('bad_protocol') and a[-1].startswith('2e132740') and target=='server/drain_protocol.go':data+=b'changed'
        sys.stdout.buffer.write(data)
    sys.exit(1 if s.get('bad_ancestor') and 'merge-base' in a else 0)
if name == 'curl':
    if s.get('public_timeout'): sys.exit(28)
    private=a[-1].endswith('/v1/history')
    print('200' if private and s.get('public_private_failure') else '401' if private else '503' if s.get('public_health_failure') else '200');sys.exit()
if name == 'launchctl':
    print(a[1] + ' = {\n\tpath = ' + str(root / 'guard.plist') + '\n\ttype = LaunchAgent\n\tstate = running')
    print('\tprogram = ' + s.get('launcher', str(root / 'tinyserved')) + '\n}')
    sys.exit()
if a[:2] == ['compose', '-p']:
    files = [Path(a[i+1]) for i,v in enumerate(a) if v == '-f']
    if 'config' in a and '--hash=keinemagie' in a:
        print(s.get('compose_hash', 'keinemagie ' + 'f'*64));sys.exit()
    if 'config' in a:
        c = s['compose']
        if len(files) == 3:
            text = files[-1].read_text()
            # Fixture layer is deliberately read, not selected by operation alone.
            import re
            svc = c['services']['keinemagie']
            svc['image'] = json.loads(re.search(r'    image: (.+)', text)[1])
            svc['restart'] = 'no'
            svc['networks'] = {'podcast_private': {}}
            for key, value in re.findall(r'^      ([A-Z_]+): (.+)$', text, re.MULTILINE):
                svc.setdefault('environment', {})[key] = json.loads(value)
            if s.get('planned_extra'):svc['environment']['UNREVIEWED']='1'
        if len(files)==3 and s.get('race_path'):
            p=Path(s['race_path']);p.parent.mkdir(parents=True,exist_ok=True);p.write_text('raced input')
        if s.get('mutate_compose'):
            Path(s['mutate_compose']).write_text('changed during preflight')
        out(c); sys.exit()
    if 'up' in a:
        if s.get('fail_up'): sys.exit(1)
        c = s['containers'][0]
        svc = s['compose']['services']['keinemagie']
        c['Mounts'] = [{'Type':'volume','Name':s['compose']['volumes'][m['source']]['name'],
                        'Destination':m['target'],'RW':not m.get('read_only',False)} for m in svc['volumes']]
        c['Config']['Env'] = [k+'='+str(v) for k,v in svc['environment'].items()]
        c['HostConfig']['Dns'] = []
        c['HostConfig']['DnsOptions'] = []
        c['HostConfig']['DnsSearch'] = []
        c['Id'] = 'replacement'
        c['Image'] = s['image']['Id']
        c['Config']['Labels']['org.opencontainers.image.revision'] = s['sha']
        c['Config']['Env'] = [x for x in c['Config']['Env'] if not x.startswith('KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN=')]
        import re
        token = json.loads(re.search(r'      KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN: (.+)',files[-1].read_text())[1])
        c['Config']['Env'].append('KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN='+token)
        for key,value in re.findall(r'^      (PODCAST_CANONICAL_[A-Z_]+): (.+)$',files[-1].read_text(),re.MULTILINE):
            c['Config']['Env']=[v for v in c['Config']['Env'] if not v.startswith(key+'=')]
            c['Config']['Env'].append(key+'='+json.loads(value))
        c['State']['Running'] = True
        c['NetworkSettings']['Networks'] = {'tinyserve_podcast_private': {}}
        p = root / 'data/lifecycle/process.json'
        intent = json.loads(p.read_text())
        if intent['token'] != token: sys.exit(1)
        p.write_text(json.dumps({'version':1, 'state':'running','pid':1,'generation':'replacement-generation'}))
        if s.get('mutate_data'):
            (root / 'data/podcasts/jobs.json').write_text('{"jobs":[],"budgets":{"changed":1}}')
        if 'coach_after' in s:
            p=root/'data/coach.json'
            p.write_text(s['coach_after'])
            if 'coach_mode' in s:p.chmod(s['coach_mode'])
            if s.get('coach_other_path'):p.rename(root/'data/other.json')
        save(); sys.exit()
if a[:2] == ['ps', '-aq']:
    print(' '.join(c['Id'] for c in s['containers'])); sys.exit()
if a[0] == 'inspect':
    ids = a[1:]
    out([c for c in s['containers'] if c['Id'] in ids or c['Name'].lstrip('/') in ids]); sys.exit()
if a[:2] == ['image', 'inspect']:
    out([s['image'] if a[-1].startswith('ghcr.io/') else s['current_image']]); sys.exit()
if a[0] == 'pull': sys.exit()
if a[0] == 'update':
    s['containers'][0]['HostConfig']['RestartPolicy']['Name'] = 'no'; save(); sys.exit()
if a[:2] == ['network', 'inspect']:
    out([{'Internal': a[2] == 'tinyserve_podcast_private', 'Containers': {
        c['Id']: {'Name':c['Name'].lstrip('/')} for c in s['containers']
        if a[2] in c['NetworkSettings']['Networks'] and c['State']['Running']}}]); sys.exit()
if a[:2] == ['network', 'disconnect']:
    if s.get('fail_disconnect'):
        s['containers'][0]['NetworkSettings']['Networks'].pop(a[2],None);save();sys.exit(1)
    if not (s.get('connected') and s.get('ignore_disconnect_after_connect')):s['containers'][0]['NetworkSettings']['Networks'].pop(a[2], None)
    save(); sys.exit()
if a[:2] == ['network', 'connect']:
    s['containers'][0]['NetworkSettings']['Networks'][a[2]] = {};s['connected']=True; save(); sys.exit()
if a[:2] == ['kill', '--signal=USR1']:
    records = root / 'data/lifecycle'
    proc = json.loads((records / 'process.json').read_text())
    for filename,state in [('maintenance.json','fenced'),('complete.json','complete')]:
        v = dict(proc, state=state)
        if s.get('stale_ack') and state=='complete': v['generation']='stale'
        (records / filename).write_text(json.dumps(v))
    sys.exit()
if a[:2] == ['kill', '--signal=TERM']:
    s['containers'][0]['State']['Running']=False; save(); sys.exit()
if a[0] == 'exec':
    out({'version':1,'ready':not s.get('busy_worker'), 'capacity':0 if s.get('busy_worker') else 1}); sys.exit()
if a[0] == 'run':
    if 'traefik.enable=false' in a:
        # Execute the actual bounded probe code with synthetic HTTP responses/time.
        code=a[-1]
        harness="import io,runpy,unittest.mock,urllib.request,time;"+\
            "response=type('Response',(),{'status':200,'__enter__':lambda x:x,'__exit__':lambda *x:None})();"+\
            "unittest.mock.patch('urllib.request.urlopen',side_effect=TimeoutError() if "+repr(bool(s.get('edge_timeout')))+" else lambda *a,**k: response).start();"+\
            "unittest.mock.patch('time.monotonic',side_effect=range(100)).start();unittest.mock.patch('time.sleep').start();exec("+repr(code)+")"
        sys.exit(subprocess.run([sys.executable,'-O','-c',harness]).returncode)
    if '-c' in a and any('read_bytes' in v for v in a):
        if s.get('coach_bad_read'):sys.stdout.buffer.write(b'corrupt');sys.exit()
        # Execute the actual read with only the synthetic /state path translated.
        code=a[-1].replace('/state/',str(root/'data')+'/')
        sys.exit(subprocess.run([sys.executable,'-c',code]).returncode)
    if 'probe' in a:
        if s.get('env_after_probe'):
            s['containers'][0]['Config']['Env'].append('UNAPPROVED=1');save()
        if s.get('mutate_after_probe'):(root/'data/podcasts/jobs.json').write_text('{"jobs":[],"budgets":{"late":1}}')
        out({'health':500 if s.get('bad_health') else 200, 'private':401}); sys.exit()
    mounts={}
    for i,v in enumerate(a):
        if v=='--mount':
            vals=dict(x.split('=',1) for x in a[i+1].split(',') if '=' in x)
            mounts[vals['dst']]=vals['src'] if vals['type']=='bind' else str(root / ('data' if vals['src']=='keinemagie-data' else vals['src']))
    command = a[a.index('/runner.py')+1:]
    for i,v in enumerate(command):
        if v in mounts: command[i]=mounts[v]
    if '--mounts' in command:
        idx=command.index('--mounts')+1
        command[idx]=json.dumps({k:mounts[v] for k,v in json.loads(command[idx]).items()})
    if command[0] == 'helper':
        if s.get('offline_race_path'):Path(s['offline_race_path']).write_text('offline raced input')
        if s.get('fail_backup'):(root/'data/podcasts/jobs.json').write_text('malformed synthetic store')
        helper_name = a[a.index('--name')+1]
        helper = {'Id':'helper-id','Name':'/'+helper_name,'State':{'Running':True},'Mounts':[{'Type':'volume','Name':Path(v).name,'RW':True} for k,v in mounts.items() if k.startswith('/volumes/') or k=='/state'],'NetworkSettings':{'Networks':{}}}
        s['containers'].append(helper);save()
        try:
            result=subprocess.run([sys.executable,mounts['/runner.py']]+command)
        finally:
            s=json.loads((root/'docker.json').read_text());s['containers']=[c for c in s['containers'] if c['Id']!='helper-id'];save()
        sys.exit(result.returncode)
    if command[0]=='inventory' and s.get('coach_bad_tar'):
        for p in (root/'receipts').rglob('keinemagie-data.tar'):p.write_bytes(b'corrupt')
    os.execv(sys.executable, [sys.executable, mounts['/runner.py']] + command)
raise SystemExit('unimplemented fake command')
