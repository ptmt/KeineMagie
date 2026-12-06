"""Exercise the exact registry image, without overriding its executable.
Synthetic-only volume/loopback peers; no production mounts, credentials or writes.
This proves future lifecycle behavior, not safe bootstrap of the existing binary.
"""
import uuid
import subprocess as sp, pathlib, json, datetime, hashlib, os, time, shutil, sys
ROOT=pathlib.Path(__file__).parent
IMAGE=sys.argv[1]; SOURCE=sys.argv[2]
assert '@sha256:' in IMAGE and len(SOURCE)==40
STAMP=datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')
NAME=os.environ['KM_PREFIX']+'-drain'; PEER=NAME+'-peer'
R=pathlib.Path(os.environ['KM_EVIDENCE_ROOT'])/'drain'
R.mkdir(mode=0o755); D=R/'data'; (D/'podcasts/media').mkdir(parents=True)
def run(*a,timeout=60):
    a=list(a)
    if a[:2]==['docker','run'] and '--name' not in a:
        a[2:2]=['--name',os.environ['KM_PREFIX']+'-helper-'+uuid.uuid4().hex]
    try:return sp.check_output(a,stderr=sp.PIPE,timeout=timeout).decode().strip()
    except sp.CalledProcessError as e:
        print(e.stderr.decode(errors='replace'),file=sys.stderr);raise
def wait(predicate,label,seconds=25):
    end=time.monotonic()+seconds
    while time.monotonic()<end:
        if predicate(): return
        time.sleep(.05)
    raise RuntimeError('No positive condition: '+label)
VOLUME=NAME+'-data'
def text(p):
    if p.is_relative_to(D):
        return run('docker','run','--rm','--network=none','--mount',f'type=volume,src={VOLUME},dst=/state,readonly',os.environ['KM_HELPER_IMAGE'],'python','-c','from pathlib import Path; import sys; print(Path(sys.argv[1]).read_text())','/state/'+str(p.relative_to(D)))
    return p.read_text()
def load(p): return json.loads(text(p))
def state(): return json.loads(run('docker','inspect',NAME))[0]['State']
now=datetime.datetime.now(datetime.timezone.utc).isoformat().replace('+00:00','Z')
job={'id':'synthetic-job','owner':'synthetic-owner','url':'https://example.invalid/synthetic.wav','source_language':'de','target_language':'ru','state':'queued','progress':0,'created_at':now,'updated_at':now,'attempts':0,'segments':[]}
(D/'podcasts/jobs.json').write_text(json.dumps({'jobs':[job],'budgets':{}}))
# Valid small WAV bytes are staged privately. No fetch of the deliberately invalid URL occurs.
import wave, io
b=io.BytesIO()
with wave.open(b,'wb') as w: w.setnchannels(1);w.setsampwidth(2);w.setframerate(16000);w.writeframes(b'\0\0'*16000)
media=D/'podcasts/media'/(hashlib.sha256(b'synthetic-owner\0synthetic-job').hexdigest()+'.audio');media.write_bytes(b.getvalue())
(R/'worker-token').write_text('0'*64); (R/'worker-token').chmod(0o600)
shutil.copyfile(ROOT/'drain_peer.py',R/'fixture.py')
# Initialize a disposable Linux volume to retain the image's exact nonroot user.
run('docker','volume','create',VOLUME)
run('docker','run','--rm','--network=none','--mount',f'type=bind,src={R},dst=/fixture,readonly','--mount',f'type=volume,src={VOLUME},dst=/state',os.environ['KM_HELPER_IMAGE'],'python','-c',"import os,shutil; from pathlib import Path; shutil.copytree('/fixture/data','/state',dirs_exist_ok=True); shutil.copyfile('/fixture/worker-token','/state/worker-token'); os.chmod('/state/worker-token',0o600); [os.chown(p,65532,65532) for p in [Path('/state'),*Path('/state').rglob('*')]]")
image=json.loads(run('docker','image','inspect',IMAGE))[0]
assert image['Config']['Labels']['org.opencontainers.image.revision']==SOURCE
result={'image':IMAGE,'image_id':image['Id'],'source':SOURCE,'utc':now,'production_mutations':0,'network':'none; peer shares backend loopback namespace','synthetic_only':True,'runtime_user':'image default nonroot:nonroot','binary_override':False}

def probe(name):
    try:return load(D/('lifecycle/'+name))
    except sp.CalledProcessError:return None

try:
    run('docker','run','-d','--name',NAME,'--network=none','--restart=no','--mount',f'type=volume,src={VOLUME},dst=/data','-e','AUTH_PATH=/data/auth.json','-e','HISTORY_PATH=/data/history.json','-e','TTS_CACHE_DIR=/data/cache','-e','HOST=127.0.0.1','-e','TTS_AUTH_TOKEN=fixture-only','-e','OPENAI_API_KEY=synthetic-not-a-real-key','-e','OPENAI_BASE_URL=http://127.0.0.1:9898','-e','PODCAST_WORKER_URL=http://127.0.0.1:9898','-e','PODCAST_WORKER_TOKEN_FILE=/data/worker-token',IMAGE)

    run('docker','run','-d','--name',PEER,'--network=container:'+NAME,'--restart=no','--mount',f'type=bind,src={R},dst=/fixture',os.environ['KM_HELPER_IMAGE'],'python','/fixture/fixture.py')
    wait(lambda:(R/'fixture-ready').exists(),'fixture listening'); (R/'start-tts').touch()
    wait(lambda:(R/'tts.json').exists() and (R/'podcast.json').exists(),'handler AND background transcribe admitted')
    process=load(D/'lifecycle/process.json')
    run('docker','kill','--signal=USR1',NAME)
    wait(lambda:probe('maintenance.json') is not None,'durable admission fence')
    assert state()['Running'] and probe('complete.json') is None
    result['ack_absent_while_http_and_worker_active']=True
    (R/'release-tts').touch()
    wait(lambda:(R/'tts-client.json').exists(),'admitted HTTP natural completion')
    assert load(R/'tts-client.json')['status']==200
    assert state()['Running'] and probe('complete.json') is None
    result['ack_absent_after_http_while_worker_active']=True
    (R/'release-podcast').touch()
    wait(lambda:(R/'podcast-completed.json').exists(),'synthetic remote operation natural completion')
    wait(lambda:probe('complete.json') is not None,'positive drain acknowledgment',30)
    ack=probe('complete.json'); fence=probe('maintenance.json')
    assert ack['state']=='complete' and ack['generation']==process['generation']==fence['generation']
    assert ack['pid']==process['pid']==fence['pid'] and ack['version']==1
    assert state()['Running']
    jobs=load(D/'podcasts/jobs.json');assert jobs['jobs'][0]['state']=='failed'
    result.update({'ack_generation_matched':True,'remains_running_and_fenced':True,'terminal_synthetic_job_preserved':True,'synthetic_remote_result':'HTTP503; durable failed job, no paid calls','tts_status':200})
    (R/'jobs-after-drain.json').write_text(json.dumps(jobs,indent=2));(R/'complete.json').write_text(json.dumps(ack,indent=2))
    run('docker','kill','--signal=TERM',NAME);wait(lambda:not state()['Running'],'explicit post-ack stop')
    assert state()['ExitCode']==0;result['graceful_exit']=0
    (R/'finish-fixture').touch();wait(lambda:json.loads(run('docker','inspect',PEER))[0]['State']['Running']==False,'peer exit')
    run('docker','rm',PEER)
    run('docker','start',NAME);wait(lambda:not state()['Running'],'restart refused by persistent fence')
    assert state()['ExitCode']==1;result['restart_refused']=True
    (R/'server.log').write_text(run('docker','logs',NAME));run('docker','rm',NAME)
    result['isolated_containers_removed']=True
finally:
    (R/'result.json').write_text(json.dumps(result,indent=2)); print(json.dumps({'evidence':str(R),**result},indent=2))
