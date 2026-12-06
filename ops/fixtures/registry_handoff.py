"""Exact-image synthetic Linux handoff acceptance. No production data or keys."""
import uuid
import subprocess as sp, pathlib, json, datetime, time, sys, hashlib, os
os.umask(0o077)
IMAGE,SHA=sys.argv[1:]
BASE=pathlib.Path(__file__).parent
SCRIPT=pathlib.Path(os.environ['KM_RUNNER'])
STAMP=datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')
R=pathlib.Path(os.environ['KM_EVIDENCE_ROOT'])/'handoff';R.mkdir()
PREFIX=os.environ['KM_PREFIX']+'-handoff'
def run(*a,timeout=60):
    a=list(a)
    if a[:2]==['docker','run'] and '--name' not in a:
        a[2:2]=['--name',os.environ['KM_PREFIX']+'-helper-'+uuid.uuid4().hex]
    try:return sp.check_output(a,stderr=sp.PIPE,timeout=timeout).decode().strip()
    except sp.CalledProcessError as e:
        print(e.stderr.decode(errors='replace'),file=sys.stderr);raise
def wait(fn,label,timeout=30):
    end=time.monotonic()+timeout
    while time.monotonic()<end:
        if fn():return
        time.sleep(.1)
    raise RuntimeError('positive condition missing: '+label)
def exists(name):
    return sp.run(['docker','inspect',name],stdout=sp.DEVNULL,stderr=sp.DEVNULL).returncode==0

def state(name):return json.loads(run('docker','inspect',name))[0]['State']
def py(volume,code):return run('docker','run','--rm','--network=none','--mount',f'type=volume,src={volume},dst=/state',os.environ['KM_HELPER_IMAGE'],'python','-c',code)
def read(volume,name):return py(volume,'from pathlib import Path;print(Path('+repr('/state/'+name)+').read_text())')
def initialise(volume,ambiguous=False):
    run('docker','volume','create',volume)
    py(volume,"import pathlib,json,os; p=pathlib.Path('/state'); (p/'podcasts').mkdir(); (p/'lifecycle').mkdir(); (p/'podcasts/jobs.json').write_text(json.dumps({'jobs':"+repr([{'owner':'synthetic-owner','id':'synthetic-job','state':'translating'}] if ambiguous else [])+",'budgets':{}})); (p/'hold.json').write_text('{\"state\":\"dispatched\",\"amount\":7000}'); (p/'lifecycle/maintenance.json').write_text('{\"operator\":\"synthetic\"}'); [os.chown(x,65532,65532) for x in [p,*p.rglob('*')]]")
def helper(volume,folder,name):
    folder.mkdir()
    roots={'data':'/state',**{'aux'+str(i):'/volumes/aux'+str(i) for i in range(5)}}
    args=['docker','run','--rm','-i','--name',name,'--network=none']
    for target in list(roots.values())[1:]: args+=['--tmpfs',target]
    args+=['--mount',f'type=volume,src={volume},dst=/state','--mount',f'type=bind,src={folder},dst=/backup','--mount',f'type=bind,src={SCRIPT},dst=/runner.py,readonly',os.environ['KM_HELPER_IMAGE'],'python','-u','/runner.py','helper','--state','/state','--backup','/backup','--mounts',json.dumps(roots)]
    p=sp.Popen(args,stdin=sp.PIPE,stdout=sp.PIPE,stderr=(folder/'stderr').open('wb'))
    assert json.loads(p.stdout.readline())['ready'] is True
    return p
def send(p,obj):
    p.stdin.write((json.dumps(obj)+'\n').encode());p.stdin.flush();return json.loads(p.stdout.readline())
def parent_death(p,name):
    p.kill();p.wait(timeout=10);p.stdin.close();p.stdout.close()
    wait(lambda:not exists(name),'helper exits after attachment parent death')
def launch(volume,name,token=None,network='none'):
    args=['docker','run','-d','--name',name,'--network='+network,'--restart=no','--mount',f'type=volume,src={volume},dst=/data','-e','AUTH_PATH=/data/auth.json','-e','HISTORY_PATH=/data/history.json','-e','TTS_CACHE_DIR=/data/cache']
    if token:args+=['-e','KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN='+token]
    run(*args,IMAGE)
def refused(volume,name,token=None):
    launch(volume,name,token);wait(lambda:not state(name)['Running'],'startup refusal');assert state(name)['ExitCode']==1;run('docker','rm',name)
result={'source_sha':SHA,'image':IMAGE,'utc':STAMP,'no_paid_calls':True,'production_mutations':0}
assert json.loads(run('docker','image','inspect',IMAGE))[0]['Config']['Labels']['org.opencontainers.image.revision']==SHA
# Actual Docker attachment-parent SIGKILL before clearance retains maintenance.
v=PREFIX+'-before';initialise(v);h=PREFIX+'-helper-before';p=helper(v,R/'before',h)
a=send(p,{'command':'backup'});assert a['classification']['safe_to_start'] is True
parent_death(p,h);assert read(v,'lifecycle/maintenance.json');refused(v,PREFIX+'-refused-before')
result['parent_death_before_clearance_retains_barrier']=True
# Uncertain automatic job cannot clear; original job/hold bytes remain exact.
u=PREFIX+'-ambiguous';initialise(u,True);uh=PREFIX+'-helper-ambiguous';p=helper(u,R/'ambiguous',uh)
original={f:read(u,f) for f in ('podcasts/jobs.json','hold.json')}
a=send(p,{'command':'backup'});assert a['classification']['safe_to_start'] is False
p.stdin.write(b'{"command":"clear","token":"synthetic-only"}\n');p.stdin.flush()
p.wait(timeout=15);p.stdin.close();p.stdout.close();assert read(u,'lifecycle/maintenance.json')
assert original=={f:read(u,f) for f in original};refused(u,PREFIX+'-refused-ambiguous')
result['ambiguous_receipts_held_byte_identical']=True
# Root helper creates one-use intent; kill only its attached client after clear.
v=PREFIX+'-after';initialise(v);h=PREFIX+'-helper-after';p=helper(v,R/'after',h)
a=send(p,{'command':'backup'});assert a['classification']['safe_to_start'] is True
assert len(a['classification']['foreground_uncertain_files'])==1
assert send(p,{'command':'clear','token':'synthetic-one-use'})['cleared'] is True
parent_death(p,h);intent=json.loads(read(v,'lifecycle/process.json'));assert intent['state']=='launch-intent'
refused(v,PREFIX+'-unowned');refused(v,PREFIX+'-wrong','wrong')
network='none'
name=PREFIX+'-owned';launch(v,name,'synthetic-one-use',network)
wait(lambda:json.loads(read(v,'lifecycle/process.json')).get('state')=='running','nonroot consumes intent')
process=json.loads(read(v,'lifecycle/process.json'))
assert json.loads(run('docker','inspect',name))[0]['Config']['User'] in ('nonroot:nonroot','65532:65532','65532')
refused(v,PREFIX+'-concurrent-unowned');refused(v,PREFIX+'-concurrent-owned','synthetic-one-use')
probe="import urllib.request,urllib.error,json; r={};\nfor k,path in [('health','/health'),('private','/v1/history')]:\n try:r[k]=urllib.request.urlopen('http://127.0.0.1:8787'+path,timeout=5).status\n except urllib.error.HTTPError as e:r[k]=e.code\nprint(json.dumps(r))"
assert json.loads(run('docker','run','--rm','--network','container:'+name,os.environ['KM_HELPER_IMAGE'],'python','-c',probe))=={'health':200,'private':401}
assert read(v,'hold.json').strip()=='{"state":"dispatched","amount":7000}'
run('docker','kill','--signal=USR1',name)
def ack_ready():
    try:return json.loads(read(v,'lifecycle/complete.json')).get('generation')==process['generation']
    except sp.CalledProcessError:return False
wait(ack_ready,'matching artifact ACK')
run('docker','kill','--signal=TERM',name);wait(lambda:not state(name)['Running'],'explicit post-ACK exit');assert state(name)['ExitCode']==0
run('docker','rm',name)
# Remove only synthetic maintenance under helper lock, retaining stale running record.
py(v,"import pathlib,fcntl; p=pathlib.Path('/state/lifecycle'); f=(p/'process.lock').open('a+b'); fcntl.flock(f,fcntl.LOCK_EX|fcntl.LOCK_NB); (p/'maintenance.json').unlink();")
refused(v,PREFIX+'-stale-owned','synthetic-one-use')
# All peers share a network=none namespace; no network created.
result.update(startup_intent_handoff=True,parent_death_after_clearance_retains_intent=True,root_to_nonroot_handoff=True,concurrent_owned_unowned_refused=True,stale_running_replay_refused=True,private_network_health_200_private_401=True,preservation_fixtures=True)
# Retain synthetic volume snapshots before deleting task-owned volumes.
for volume in (PREFIX+'-before',PREFIX+'-ambiguous',PREFIX+'-after'):
    run('docker','run','--rm','--network=none','--mount',f'type=volume,src={volume},dst=/state,readonly','--mount',f'type=bind,src={R},dst=/evidence',os.environ['KM_HELPER_IMAGE'],'python','-c',"import tarfile; t=tarfile.open('/evidence/"+volume+".tar','w'); t.add('/state',arcname='state'); t.close()")
    run('docker','volume','rm',volume)
result['synthetic_volumes_archived_and_removed']=True
(R/'result.json').write_text(json.dumps(result,indent=2)+'\n');print(json.dumps({'receipt':str(R/'result.json'),**result},indent=2))
