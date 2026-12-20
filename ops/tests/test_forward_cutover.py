"""Synthetic only: build the real base and candidate; no Docker or providers."""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import signal
import socket
import subprocess as sp
import sys
import tempfile
import threading
import time
import unittest
import urllib.request
import urllib.error

OPS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(OPS))
import keinemagie_lifecycle as life
BASE = '2e132740446101887897eccc36d14d3750afd8cb'


class Cutover(unittest.TestCase):
    def test_dictation_cache(self):
        import forward_cutover as fw
        import struct
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp)
            mounts = {'data': tmp}
            root = state/'dictations'/fw.sha(b'synthetic')
            asset = root/'lesson'/'0.wav'
            asset.parent.mkdir(parents=True)
            (state/'podcasts').mkdir()
            (state/'podcasts/jobs.json').write_text('{"jobs":[],"budgets":{}}')
            (state/'auth.json').write_text(json.dumps({'users': {'https://appleid.apple.com\x00test':'synthetic'}, 'sessions':{}}))
            item = dict(id='lesson', title='Test', text='Hallo', language='de', created='2026-01-01T00:00:00Z',
                        mode='whole', step=0, replays=0, draft='', revision=0, checked=False, assisted=False,
                        playback=dict(revision=0, whole_starts=0, cursor=0, final_used=False),
                        plan=[dict(kind='whole', asset=0, text='Hallo')], ready=[0])
            (root/'history.json').write_text(json.dumps(dict(items=[item], day='', generations=0)))
            for path in list(state.rglob('*.json')):
                Path(str(path)+'.lock').touch()
            for suffix in ('worker','feed-worker'):
                (state/'podcasts'/('jobs.json.'+suffix)).touch()
            def validate():
                auth = dict(owner='synthetic', validator=life.file_hash(self.new), provider_key=None,
                            uncertain={}, inventory=fw.snapshot_hash(mounts,state))
                return fw.validate(mounts,state,self.new,auth)
            wav = struct.pack('<4sI8sIHHIIHH4sI', b'RIFF',38,b'WAVEfmt ',16,1,1,24000,48000,2,16,b'data',2)+bytes(2)
            asset.write_bytes(wav)
            self.assertEqual(validate(), fw.inventory(mounts,state))
            for bad in (wav[:-1], wav+bytes(2), bytes(len(wav)), wav[:24]+bytes(4)+wav[28:]):
                asset.write_bytes(bad)
                with self.assertRaises(RuntimeError):
                    validate()
            asset.write_bytes(wav)
            for name in ('1.wav','00.wav','121.wav'):
                other = asset.with_name(name)
                other.write_bytes(wav)
                with self.assertRaises(RuntimeError):
                    validate()
                other.unlink()
            asset.unlink()
            with self.assertRaises(RuntimeError):
                validate()

    def test_mixed_markers_require_exact_owner_and_pin(self):
        for fixture in ('fixture.json', 'quota.json', 'ambiguous.json'):
            with self.subTest(fixture=fixture):
                self.check_owner_and_pin(fixture)

    def check_owner_and_pin(self, fixture):
        import forward_cutover as fw
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp)
            mounts = {'data': tmp}
            jobs = state/'podcasts/jobs.json'
            jobs.parent.mkdir()
            jobs.write_bytes((self.tmp/fixture).read_bytes())
            owner = 'synthetic' if fixture == 'fixture.json' else json.loads(jobs.read_bytes())['jobs'][0]['owner']
            users = {'https://appleid.apple.com\x00test':owner, 'https://appleid.apple.com\x00other':'other'}
            (state/'auth.json').write_text(json.dumps({'users':users, 'sessions':{}}))
            for path in ('auth.json.lock','podcasts/jobs.json.lock','podcasts/jobs.json.worker','podcasts/jobs.json.feed-worker'):
                (state/path).touch()
            auth: dict = dict(owner=owner, validator=life.file_hash(self.new), provider_key=None,
                              uncertain={}, inventory=fw.snapshot_hash(mounts,state))
            for pin in (None, '0'*64, life.file_hash(jobs)):
                if pin:
                    auth['uncertain']['data/podcasts/jobs.json'] = pin
                if pin == life.file_hash(jobs):
                    self.assertEqual(fw.validate(mounts,state,self.new,auth),fw.inventory(mounts,state))
                    auth['owner'] = 'other'
                with self.assertRaises(RuntimeError):
                    fw.validate(mounts,state,self.new,auth)

    def test_failed_checkpoint_sets(self):
        import forward_cutover as fw
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp)
            mounts = {'data': tmp}
            jobs = state/'podcasts/jobs.json'
            jobs.parent.mkdir()
            users = {'https://appleid.apple.com\x00test':'synthetic', 'https://appleid.apple.com\x00other':'other'}
            (state/'auth.json').write_text(json.dumps({'users':users, 'sessions':{}}))
            for path in ('auth.json.lock','podcasts/jobs.json.lock','podcasts/jobs.json.worker','podcasts/jobs.json.feed-worker'):
                (state/path).touch()
            data = json.loads((self.tmp/'fixture.json').read_bytes())
            failed = [row for row in data['jobs'] if row['state']=='failed']
            self.assertGreaterEqual(len(failed), 4)
            key = 'data/podcasts/jobs.json'
            def approve(rows):
                jobs.write_text(json.dumps(dict(data, jobs=rows)))
                return dict(owner='synthetic', validator=life.file_hash(self.new), provider_key=None,
                            uncertain={key:life.file_hash(jobs)} if rows else {}, inventory=fw.snapshot_hash(mounts,state))
            for count in range(len(failed)+1):
                with self.subTest(count=count):
                    auth = approve(failed[:count])
                    self.assertEqual(fw.validate(mounts,state,self.new,auth),fw.inventory(mounts,state))
            # Two ordinary prefixes + a translation marker and a lost summary reduction.
            double, = [r for r in failed if r['summary'].get('error_code')=='summary_outcome_unknown']
            prefixes = [r for r in failed if r['summary']['state']=='completed'][:2]
            self.assertEqual(len(prefixes), 2)
            mixed = prefixes + [double] + [r for r in data['jobs'] if r['state']=='completed']
            auth = approve(mixed)
            before = jobs.read_bytes()
            self.assertEqual(fw.validate(mounts,state,self.new,auth),fw.inventory(mounts,state))
            self.assertEqual(jobs.read_bytes(), before)
            work = double['summary_work']
            for change in (dict(attempted=False), dict(responses=work['responses'][:-1]),
                           dict(responses=work['responses']+[work['responses'][0]]),
                           dict(context_hash='0'*64)):
                bad = dict(double, summary_work=dict(work, **change))
                auth = approve(prefixes + [bad] + mixed[3:])
                with self.assertRaisesRegex(RuntimeError,'unsupported or invalid store'):
                    fw.validate(mounts,state,self.new,auth)
            # Even a valid permutation needs a fresh raw-file commitment.
            stale = approve(failed)
            fresh = approve(failed[::-1])
            with self.assertRaises(RuntimeError):
                fw.validate(mounts,state,self.new,dict(fresh, uncertain=stale['uncertain']))
            for change in (dict(id=failed[0]['id']), dict(url=failed[0]['url']), dict(owner='other'),
                           dict(state='queued'), dict(state='unknown'), dict(resume_pending=True),
                           dict(summary_work=dict(failed[-1]['summary_work'], context_hash='0'*64))):
                auth = approve(failed[:-1]+[dict(failed[-1], **change)])
                with self.assertRaises(RuntimeError):
                    fw.validate(mounts,state,self.new,auth)

    def test_explicit_forward_only(self):
        self.assertIn('forward', life.parser().format_help())

    def test_strict_validator_entrypoint(self):
        path = 'providers/translation-receipts/' + 'a'*64 + '/' + 'b'*64 + '.json'
        for raw, expected in [(b'{}', 1), (b'{"digest":"' + b'c'*64 + b'"}', 0)]:
            v = sp.run([self.new, 'forward-validate', path], input=raw, env={}, cwd=self.tmp,
                       capture_output=True, timeout=2)
            self.assertEqual(v.returncode, expected)
            if expected == 0:
                self.assertEqual(v.stdout, b'uncertain\n')

    @classmethod
    def setUpClass(cls):
        temp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(temp.cleanup)
        cls.tmp = Path(temp.name)
        cls.new = cls.tmp / 'new'
        cls.old = cls.tmp / 'old'
        sources = sp.check_output(['git', 'archive', BASE, 'server'], cwd=OPS.parent)
        sp.run(['tar', 'xf', '-'], input=sources, cwd=cls.tmp, check=True)
        for folder, target in [(cls.tmp, cls.old), (OPS.parent, cls.new)]:
            sp.run(['go', 'build', '-o', target, '.'], check=True, cwd=folder/'server',
                   env=dict(os.environ, GOPROXY='off', GOSUMDB='off', GOWORK='off'))

        sp.run(['go','test','-count=1','-run','^TestForward(Inert|Double.*|HistoricalRecoveryStop)$','.'],cwd=OPS.parent/'server', check=True,
               env=dict(os.environ, GOPROXY='off', GOSUMDB='off', GOWORK='off',KM_SYNTHETIC_FORWARD_DIR=str(cls.tmp)))

    def test_failed_disconnect_not_retried(self):
        for mode in ('expire-failed-disconnect','expire-lost-ack'):
            with self.subTest(mode=mode):
                self.exercise(mode)

    def test_expired_edge_stays_private(self):
        self.exercise('expire-edge')

    def test_expiry_at_outage_boundaries(self):
        for mode in ('expire-marker','expire-disconnect','expire-usr1'):
            with self.subTest(mode=mode):
                self.exercise(mode)

    def test_expired_after_confirm_no_term(self):
        self.exercise('expire-confirm')

    def test_archive_changed_at_intent_no_handoff(self):
        self.exercise('intent-drift')

    def test_expired_after_archives_no_intent(self):
        self.exercise('expire-proof')

    def test_insecure_lock_no_outage(self):
        self.exercise('lock-mode')

    def test_wrong_source_no_outage(self):
        self.exercise('wrong-source')

    def test_missing_writer_no_outage(self):
        self.exercise('missing-writer')

    def test_locked_drift_no_handoff(self):
        self.exercise('locked-drift')

    def test_incompatible_no_outage(self):
        self.exercise('blocked')

    def test_controller_death_and_forward_recovery(self):
        self.exercise('death')

    def test_recovery_replaced_writer(self):
        self.exercise('replaced')

    def test_last_moment_archive_change(self):
        self.exercise('late')

    def test_stale_ack_rejected(self):
        self.exercise('stale')

    def test_lost_fence_rejected(self):
        self.exercise('missing')

    def test_bad_archive_retains_barrier(self):
        self.exercise('corrupt')

    def test_no_worker_no_edge(self):
        self.exercise('no-worker')

    def test_lost_replacement_seal_never_stops_writer(self):
        self.exercise('host', lose_seal=True)

    def test_real_host_controller(self):
        self.exercise('host')

    def test_fresh_cutover(self):
        self.exercise('success')

    def test_unapproved_uncertainty(self):
        self.exercise('unapproved')

    def exercise(self, mode, lose_seal=False):
        import forward_cutover as fw
        root = Path(tempfile.mkdtemp(dir=self.tmp))
        mounts = {str(i): str(root/str(i)) for i in range(6)}
        backup = root/'backup'
        for path in [*map(Path, mounts.values()), backup]:
            path.mkdir(mode=0o700)
        state = root/'0'
        lc = state/'lifecycle'
        jobs = state/'podcasts/jobs.json'
        jobs.parent.mkdir()
        jobs.write_bytes(b'{"jobs":[],"budgets":{}}')
        (state/'auth.json').write_text(json.dumps({'users':{'https://appleid.apple.com\x00test':'synthetic'},'sessions':{}}))
        item = state/'providers/translation-receipts'/fw.sha(b'synthetic')/('b'*64+'.json')
        item.parent.mkdir(parents=True)
        item.write_bytes(b'{"digest":"'+b'c'*64+b'"}')
        blocked=mode in ('blocked','wrong-source','missing-writer','lock-mode')
        if blocked or mode in ('host','death'):
            jobs.write_bytes((self.tmp/'fixture.json').read_bytes())
        if mode=='wrong-source':
            bad=json.loads(jobs.read_bytes())
            bad['jobs'][0]['summary_work']['context_hash']='0'*64
            jobs.write_text(json.dumps(bad))
        for path in (jobs,state/'auth.json'):
            path.chmod(0o600)
        initial_jobs=jobs.read_bytes()
        with socket.socket() as sock:
            sock.bind(('127.0.0.1', 0))
            port = str(sock.getsockname()[1])
        env = dict(AUTH_PATH=str(state/'auth.json'), HISTORY_PATH=str(state/'history.json'), PORT=port, HOST='127.0.0.1',
                   PODCAST_CANONICAL_ADMISSIONS='1', PODCAST_CANONICAL_CONSENTED_OWNERS='synthetic')
        def launch(argv, **kwargs):
            p = sp.Popen(argv, cwd=root, **kwargs)
            def close():
                if p.poll() is None:
                    p.kill()
                p.wait(timeout=5)
                for f in (p.stdin,p.stdout,p.stderr):
                    if f:
                        f.close()
            self.addCleanup(close)
            return p
        def health():
            try:
                with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(
                        'http://127.0.0.1:'+port+'/health',timeout=.3) as reply:
                    return reply.status==200
            except OSError:
                return False
        calls=[]
        if mode in ('host','blocked','expire-edge'):
            import http.server
            class Ready(http.server.BaseHTTPRequestHandler):
                def do_GET(handler):
                    calls.append((handler.path,handler.headers.get('X-Podcast-Version'),
                                  handler.headers.get('Authorization')=='Bearer '+'e'*64))
                    handler.send_response(200)
                    handler.end_headers()
                    handler.wfile.write(b'{"version":1,"ready":true,"capacity":1}')
            worker=http.server.HTTPServer(('127.0.0.1',0),Ready)
            self.addCleanup(worker.server_close)
            threading.Thread(target=worker.serve_forever,daemon=True).start()
            self.addCleanup(worker.shutdown)
            stub=root/'stub'
            stub.write_text('e'*64)
            stub.chmod(0o600)
            env.update(PODCAST_WORKER_URL='http://127.0.0.1:'+str(worker.server_port),
                       PODCAST_WORKER_TOKEN_FILE=str(stub))
        old = launch([self.old], env=env)
        life.wait_until(health, 5)
        proc = json.loads((lc/'process.json').read_bytes())
        lock = root/'5/writer.lock'
        lock.touch(mode=0o600)
        for path in (item.parent/'admission.lock', state/'auth.json.lock',
                     state/'podcasts/jobs.json.worker',state/'podcasts/jobs.json.feed-worker'):
            path.touch(mode=0o600,exist_ok=True)
        (root/'3'/'synthetic-key').write_bytes(b'disposable')
        if mode=='lock-mode':
            (lc/'process.lock').chmod(0o644)
        if mode=='missing-writer':
            (item.parent/'admission.lock').unlink()
        args = [sys.executable,'-B',OPS/'forward_cutover.py',str(state),str(backup),
                json.dumps(mounts),str(self.new)]
        hand: dict = dict(owner='synthetic',uid=os.geteuid(),provider_key=None,expires=int(time.time())+600,attempt='f'*64, token='d'*64, generation=proc['generation'],pid=old.pid,
                    inventory=fw.snapshot_hash(mounts,state), validator=life.file_hash(self.new),
                    uncertain={} if mode=='unapproved' else {'0/'+str(item.relative_to(state)):life.file_hash(item)})
        if mode in ('host','death','wrong-source','missing-writer','lock-mode'):
            hand['uncertain']['0/podcasts/jobs.json']=life.file_hash(jobs)
        if blocked or (mode.startswith('expire-') and mode!='expire-proof') or mode in ('host','no-worker'):
            # Substitute only container/namespace transport; neither records nor
            # signals nor the subprocess protocol are mocked.
            from types import SimpleNamespace
            from unittest.mock import patch
            from copy import deepcopy
            import forward_host as host
            import shutil
            destinations=['/app/data','/app/cache','/run/keinemagie-apple','/run/keinemagie-worker',
                          '/run/keinemagie-secrets','/run/keinemagie-dictation']
            volumes=[dict(Type='volume',Name=k,Destination=destinations[int(k)],Source=v,RW=True)
                     for k,v in mounts.items()]
            prior=dict(Id='old',Image=life.CANONICAL_IMAGE_ID,Name='/'+life.NAME,Mounts=volumes,
                       State=dict(StartedAt='initial',Running=True),HostConfig={'RestartPolicy':{'Name':'no'}},
                       Config=dict(WorkingDir='/app',Entrypoint=['/app/server'],Labels={'org.opencontainers.image.revision':life.CANONICAL_SOURCE},
                                   Env=['HISTORY_PATH=/app/data/history.json',life.TOKEN_ENV+'='+'a'*64,
                                        life.CANONICAL_FLAG+'=1',life.CANONICAL_OWNERS+'=synthetic']),
                       NetworkSettings={'Networks':{life.PRIVATE:{},life.EDGE:{}}})
            live: dict=deepcopy(prior)
            lockholder: dict=dict(Id='helper',State=dict(Running=True),Name='/helper',Mounts=[])
            life.save(backup/'containers.before.json',[prior])
            shutil.copyfile(self.new,backup/'validator')
            sub: dict=dict(hand,old_id='old',old_started='initial',old_token_sha256=fw.sha(b'a'*64),
                     volumes=host.mount_hash(volumes),image_id='target',helper_image='pinned',runner_sha256={})
            ctl=SimpleNamespace(deployment=root,sha='revision',image='candidate',wait_seconds=8)
            if mode=='host':
                # Independently build a disposable installation policy, not from the subject.
                import release_admission as gate
                import recurring_host as adapter
                from test_initial_publication import acceptance, fixture
                data=fixture()
                data.update(sha=sp.check_output(['git','rev-parse','HEAD'],cwd=OPS.parent).decode().strip(),
                            validator=life.file_hash(self.new))
                raw=fw.compact(acceptance(data))
                data['artifact']=fw.sha(raw)
                pins=gate.Publication.parse(fw.compact(data))
                pins.accept(raw)
                pins.verify_source(OPS.parent)
                ctl.sha,ctl.image=pins.sha,pins.image
                sub.update(pins.subject())
                sub['validator']=life.file_hash(backup/'validator')
                pins.match(sub)
                self.assertNotEqual(life.file_hash(self.old),pins.validator)
            stages=[]
            replacement=self.new
            children=[old]
            disconnects=[]
            def run_local(cmd):
                if cmd[1]=='run' and cmd[-1]=='recurring-check':
                    self.assertIn('--network=none',cmd)
                    self.assertIn('--read-only',cmd)
                    self.assertTrue(cmd[cmd.index('--mount')+1].endswith(',readonly'))
                    self.assertEqual(cmd[-2],sub['image_id'])
                    return sp.check_output([replacement,'recurring-check'],env=env)
                if cmd[1]=='run':
                    probe=[sys.executable,*cmd[cmd.index('-c'):]]
                    probe[-3]='127.0.0.1:'+port
                    if mode=='host' and len(children)==2 and cmd[cmd.index('-c')+1]==host.READY_CLIENT:
                        wrong=fw.mac(hand,'probe-v2:'+proc['generation']+':'+probe[-2])
                        count=len(calls)
                        self.assertEqual(sp.check_output([*probe[:-1],wrong],env={},timeout=6),b'')
                        self.assertEqual(len(calls),count)
                    reply=sp.run(probe,env={},capture_output=True,timeout=6)
                    if reply.returncode:
                        raise RuntimeError('not ready')
                    return reply.stdout
                if cmd[0]=='curl':
                    self.assertTrue(health())
                    return b'200' if cmd[-1].endswith('/health') else b'401'
                if cmd[1]=='network':
                    if cmd[2]=='disconnect':
                        disconnects.append(cmd)
                        if mode=='expire-failed-disconnect':
                            sub['expires']=0
                            raise RuntimeError('disconnect failed')
                        del live['NetworkSettings']['Networks'][life.EDGE]
                        if mode=='expire-lost-ack':
                            sub['expires']=0
                            raise RuntimeError('lost disconnect acknowledgement')
                    else:
                        live['NetworkSettings']['Networks'][life.EDGE]={}
                    return
                self.assertEqual(cmd[1],'kill')
                self.assertEqual(cmd[-1],live['Id'])
                if cmd[2]=='--signal=USR1':
                    old.send_signal(signal.SIGUSR1)
                else:
                    self.assertEqual(cmd[2],'--signal=TERM')
                    children[-1].terminate()
                    live['State'].update(Status='exited',Running=False,ExitCode=children[-1].wait(timeout=5),OOMKilled=False)
            inspected=[]
            def inspect_local():
                if mode=='expire-disconnect' and (root/host.ATTEMPT).exists():
                    sub['expires']=0
                return [deepcopy(live),lockholder]
            def read_local(cmd):
                if cmd[1]=='volume':
                    inspected.append(cmd)
                    if mode=='expire-marker' and len(inspected)==2:
                        sub['expires']=0
                    return [dict(Name=k,Driver='local',Options=None,Mountpoint=v) for k,v in mounts.items()]
                if cmd[1]=='inspect':
                    return [lockholder]
                if cmd[1]=='network':
                    return [dict(Internal=True,Containers={n:dict(Name=n) for n in (life.NAME,life.WORKER)})]
                self.assertEqual(cmd[-1],'probe')
                lockholder['State']['Running']=False
                return {'health':200 if health() else 0,'private':401}
            def compose(*a,**kw):
                self.assertFalse(health())
                live.update(Id='new'+str(len(children)),Image=sub['image_id'],State=dict(Running=True,StartedAt='replacement'+str(len(children))))
                live['Config']['Image']=ctl.image
                live['Config']['Labels']['org.opencontainers.image.revision']=ctl.sha
                live['Config']['Env'][1]=life.TOKEN_ENV+'='+hand['token']
                children.append(launch([replacement],env=dict(env,**{life.TOKEN_ENV:hand['token']})))
            def stage(label):
                stages.append(label)
                if (mode,label) in [('expire-usr1','forward-drain'),('expire-edge','forward-edge')]:
                    sub['expires']=0
                if label in ('forward-held','forward-activating'):
                    self.assertFalse(health())
            exchange=life.helper_send
            def delayed(helper,request,timeout):
                result=exchange(helper,request,timeout)
                if len(children)>1 and request['command']=='ack' and lose_seal:
                    (lc/'replacement.json').unlink()
                if len(children)>2 and request['command']=='activate':
                    self.assertTrue((lc/'admitted.json').exists())
                    self.assertFalse((lc/'activate.json').exists())
                if mode=='expire-confirm' and request['command']=='confirm':
                    sub['expires']=0
                return result
            with patch.multiple(host, inspect_all=inspect_local,run=run_local,
                                decoded=read_local,prepare_validator=lambda *a:None,helper_command=lambda *a:args,
                                server_uid=lambda c:os.geteuid(),server_pid=lambda c:children[0 if c['Id']=='old' else int(c['Id'][3:])].pid), \
                    patch.multiple(host.l,helper_send=delayed,compose=compose,worker_idle=lambda:None,edge_probe=lambda image:None):
                if mode in ('expire-failed-disconnect','expire-lost-ack'):
                    with self.assertRaises(RuntimeError):
                        host.cutover(ctl,sub,backup,prior,root/'layer',hand['token'],lambda:None,lambda:None,stage)
                    self.assertEqual(stages,[]) # host stays preflight: no failure disconnect
                    self.assertEqual(len(disconnects),1)
                    attached=mode=='expire-failed-disconnect'
                    self.assertEqual(json.loads((backup/'disconnect-failure.json').read_bytes())['observation'],
                                     'connected' if attached else 'private')
                    self.assertEqual(life.EDGE in live['NetworkSettings']['Networks'],attached)
                    self.assertTrue(health())
                    self.assertFalse((lc/'maintenance.json').exists())
                    return
                if mode in ('expire-marker','expire-disconnect','expire-usr1'):
                    with self.assertRaises(RuntimeError):
                        host.cutover(ctl,sub,backup,prior,root/'layer',hand['token'],lambda:None,lambda:None,stage)
                    self.assertEqual((root/host.ATTEMPT).exists(),mode!='expire-marker')
                    self.assertEqual(life.EDGE in live['NetworkSettings']['Networks'],mode!='expire-usr1')
                    self.assertFalse((lc/'maintenance.json').exists())
                    if mode!='expire-usr1':
                        self.assertEqual(stages,[]) # failure cleanup still in preflight
                    self.assertIsNone(old.poll())
                    return
                if mode=='expire-confirm':
                    with self.assertRaises(RuntimeError):
                        host.cutover(ctl,sub,backup,prior,root/'layer',hand['token'],lambda:None,lambda:None,stage)
                    self.assertIsNone(old.poll())
                    self.assertTrue((lc/'complete.json').exists())
                    self.assertEqual(stages[-1],'forward-drain')
                    return
                if mode in ('no-worker','expire-edge'):
                    ctl.wait_seconds=3
                    with self.assertRaises(RuntimeError):
                        host.cutover(ctl,sub,backup,prior,root/'layer',hand['token'],lambda:None,lambda:None,stage)
                    if mode=='expire-edge':
                        self.assertEqual(stages[-1],'forward-edge')
                    self.assertTrue(health())
                    self.assertNotIn(life.EDGE,live['NetworkSettings']['Networks'])
                    self.assertFalse((backup/'verified.json').exists())
                    return
                if blocked:
                    with self.assertRaises(RuntimeError):
                        host.cutover(ctl,sub,backup,prior,root/'layer',hand['token'],lambda:None,lambda:None,stage)
                    reason={'blocked':'unapproved historical source','wrong-source':'unsupported or invalid store',
                            'missing-writer':'missing writer sidecar','lock-mode':'lifecycle permissions'}[mode]
                    self.assertIn(reason,(backup/'forward.stderr').read_text())
                    self.assertEqual(stages,[])
                    self.assertIsNone(old.poll())
                    self.assertTrue(health())
                    self.assertIn(life.EDGE,live['NetworkSettings']['Networks'])
                    self.assertFalse((root/host.ATTEMPT).exists())
                    self.assertEqual(set(p.name for p in lc.iterdir()),{'process.lock','process.json'})
                    self.assertEqual(jobs.read_bytes(),initial_jobs)
                    return
                host.cutover(ctl,sub,backup,prior,root/'layer',hand['token'],lambda:None,lambda:None,stage)
                if mode=='host':
                    # The signing key and all evidence are disposable test fixtures.
                    # Drive two more real process generations from the actual
                    # held/admitted records left by the preceding cutover.
                    seen = set()
                    build=root/'build'
                    build.mkdir()
                    for src in (OPS.parent/'server').iterdir():
                        if src.suffix=='.go' or src.name in ('go.sum','go.mod'):
                            shutil.copyfile(src,build/src.name)
                    key=root/'test.key'
                    openssl='/usr/bin/openssl'
                    sp.run([openssl,'genrsa','-out',key,'2048'],capture_output=True,check=True)
                    (root/'contracts').mkdir()
                    binaries={life.file_hash(self.new)}
                    transition=dict(sub,sha=ctl.sha)
                    def public(method,hostname,path,headers,body):
                        self.assertEqual((method,hostname),('GET','keinemagie.tinyserve.org'))
                        self.assertIn(path,('/health','/v1/history'))
                        try:
                            with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(
                                    'http://127.0.0.1:'+port+path,timeout=2) as reply:
                                return reply.status,reply.read()
                        except urllib.error.HTTPError as error:
                            with error:
                                return error.code,error.read()
                    for i in range(2):
                        result=json.loads((backup/'verified.json').read_bytes())
                        self.assertNotIn(result['generation'],seen)
                        seen.add(result['generation'])
                        prior=deepcopy(live)
                        import recurring_host as adapter
                        controller=adapter.Installation.__new__(adapter.Installation)
                        controller.folder=root
                        controller.args=ctl
                        controller.subject=transition
                        controller.runner={}
                        lockholder['State']['Running']=True
                        sub['image_id']='sha256:'+str(i+3)*64
                        x=dict(service='keinemagie',protocol='managedCompose-v2',run_id=i+1,run_attempt=1,
                               workflow=adapter.ci.WORKFLOW,repository=adapter.ci.REPO,
                               image='ghcr.io/ptmt/diktat-server@sha256:'+str(i+1)*64,source_sha=str(i+1)*40)
                        # Different compiled server each time, real process and volume protocol.
                        replacement=root/('backend-'+str(i))
                        static=(OPS.parent/'server/static.go').read_text()
                        (build/'static.go').write_text(static.replace('web assets unavailable','assets missing '+str(i)))
                        sp.run(['go','build','-o',replacement,'.'],cwd=build,check=True,
                               env=dict(os.environ,GOPROXY='off',GOSUMDB='off',GOWORK='off'))
                        validator=life.file_hash(replacement)
                        self.assertNotIn(validator,binaries)
                        binaries.add(validator)
                        controller.authority=sp.check_output([openssl,'rsa','-in',key,'-pubout'],stderr=sp.DEVNULL)
                        proof=dict(protocol='km-compatible-v1',publication=x,image_id=sub['image_id'],
                                   transition=fw.sha(fw.compact(transition)),pins=fw.sha(fw.compact({})),
                                   previous=dict(source_sha=result['source_sha'],image=result['image'],image_id=prior['Image']),
                                   validator=validator,expires=int(time.time())+600,
                                   checks={k:True for k in adapter.CHECKS})
                        sig=sp.check_output([openssl,'dgst','-sha256','-sign',key],input=fw.compact(proof))
                        # Serve only the already signed synthetic fixture. No signing oracle.
                        endpoint=root/('v'+str(i))
                        listener=socket.socket(socket.AF_UNIX,socket.SOCK_STREAM)
                        self.addCleanup(listener.close)
                        listener.bind(str(endpoint))
                        endpoint.chmod(0o600)
                        listener.listen(1)
                        listener.settimeout(10)
                        requests=[]
                        def relay():
                            with listener, listener.accept()[0] as conn, conn.makefile('rb') as stream:
                                requests.append(stream.read())
                                conn.sendall(fw.compact(dict(proof=proof,signature=sig.hex())))
                        threading.Thread(target=relay,daemon=True).start()
                        layer=root/'compose.lifecycle.yml'
                        if not i:
                            wire=life.layer_bytes(result['image'],hand['token'],host.Policy('synthetic'))
                            life.atomic(layer,wire)
                            life.private_atomic(backup/'compose.fenced.yml',wire)
                            life.save(backup/'effective.fenced.json',{})
                            origin=dict(source_sha=result['source_sha'],image=result['image'])
                            first=adapter.describe(backup,origin,prior['Image'])
                            life.save(root/'state.json',dict(head=first,armed=None,pending=None))
                        def effective(args,src):
                            lines=Path(src).read_text().splitlines()
                            return {'services':{life.SERVICE:{'image':json.loads(lines[2].split(': ',1)[1]),
                                    'restart':'no','networks':{'podcast_private':{}},
                                    'environment':{life.TOKEN_ENV:json.loads(lines[7].split(': ',1)[1])}}}}
                        def extract(folder,subject):
                            nonlocal backup
                            backup=folder
                            args[4]=str(backup)
                            hand['token']=effective(ctl,backup/'compose.fenced.yml')['services'][life.SERVICE]['environment'][life.TOKEN_ENV]
                            self.assertEqual(subject['validator'],validator)
                            shutil.copy2(replacement,backup/'validator')
                            args[-1]=str(backup/'validator')
                        controller.verify=lambda:None
                        controller.live=lambda head:([deepcopy(live)],deepcopy(live))
                        controller.candidate=lambda x,old:sub['image_id']
                        check=controller.check
                        with patch.object(host,'prepare_validator',extract),patch.object(life,'effective',effective), \
                                patch.object(adapter,'VERIFIER',endpoint), \
                                patch.object(adapter,'delta',return_value={'server/static.go'}), \
                                patch.object(adapter,'provenance'),patch.object(adapter,'run',run_local), \
                                patch.object(adapter.ci,'https',public):
                            if not i:
                                def admit_owner(x,head,**options):
                                    check(x,head,**options)
                                    if backup.joinpath('attempt.json').exists():
                                        with self.assertRaises(urllib.error.HTTPError) as error:
                                            urllib.request.build_opener(urllib.request.ProxyHandler({})).open(
                                                'http://127.0.0.1:'+port+'/v1/history',timeout=2)
                                        error.exception.close()
                                        self.assertEqual(error.exception.code,401)
                                controller.check=admit_owner
                                self.assertEqual(adapter.queue(root/'state.json',x,admit_owner,controller.execute),
                                                 {'state':'deferred'})
                                self.assertEqual(len(disconnects),1)
                                self.assertTrue(health())
                                self.assertFalse((lc/'maintenance.json').exists())
                                controller.check=check
                            response=None
                            for retry in range(8):
                                try:
                                    response=adapter.queue(root/'state.json',x,controller.check,controller.execute)
                                except RuntimeError:
                                    if not lose_seal:
                                        raise
                                    self.assertIn('replacement seal lost',(backup/'forward.stderr').read_text())
                                    self.assertIsNone(children[-1].poll())
                                    self.assertIsNotNone(json.loads((root/'state.json').read_bytes())['armed'])
                                    return
                                if response!={'state':'deferred'}:
                                    break
                                time.sleep(.1)
                        self.assertEqual(requests,[fw.compact({k:proof[k] for k in
                            ('protocol','publication','transition','pins','previous')})])
                        self.assertFalse(lose_seal)
                        self.assertEqual(response,dict(x,state='verified',generation_sha256=fw.sha(
                            json.loads((lc/'held.json').read_bytes())['generation'].encode())))
                        self.assertEqual(json.loads((root/'state.json').read_bytes())['head']['validator'],validator)
                        self.assertEqual(len(list(backup.glob('*.tar'))),6)
                        inventory=json.loads((backup/'volume-inventory.json').read_bytes())
                        self.assertIn('lifecycle/admitted.json',inventory['0'])
                        self.assertIn('lifecycle/held.json',inventory['0'])
                        archive=lc/'retired'/result['attempt']
                        self.assertEqual(len(list((lc/'retired').iterdir())),i+1)
                        self.assertEqual({p.name for p in archive.iterdir()},
                            {'held.json','admitted.json','replacement.json','process.json','maintenance.json','complete.json'})
                        for entry in archive.iterdir():
                            self.assertEqual(life.file_hash(entry),inventory['0']['lifecycle/'+entry.name]['sha256'])
                        self.assertTrue(health())
                    self.assertNotIn(json.loads((lc/'held.json').read_bytes())['generation'],seen)
                    self.assertEqual(len(disconnects),3)
            self.assertEqual(jobs.read_bytes(),(self.tmp/'fixture.json').read_bytes())
            self.assertGreaterEqual(len(calls),2) # prior drain plus admitted backend
            self.assertEqual(set(calls),{('/internal/podcast/ready','1',True)})
            self.assertEqual(stages[-1],'forward-monitored')
            self.assertEqual(json.loads((backup/'verified.json').read_bytes())['generation'],
                             json.loads((lc/'held.json').read_bytes())['generation'])
            self.assertEqual(len(list(backup.glob('*.tar'))),6)
            self.assertTrue(health())
            children[-1].terminate()
            self.assertEqual(children[-1].wait(timeout=5),0)
            return
        def send(command, **kw):
            return life.helper_send(helper, dict(command=command,**kw),10)
        # Kill a separate controller, not the helper or server. EOF must never activate.
        bridge = """import subprocess,sys
p=subprocess.Popen(sys.argv[1:],stdin=subprocess.PIPE)
for line in sys.stdin.buffer:
 p.stdin.write(line); p.stdin.flush()
"""
        if mode=='expire-proof':
            clock="""import sys,pathlib,time
sys.path.insert(0,str(pathlib.Path(sys.argv[1]).parent))
import forward_cutover as fw
save=fw.life.save
def delayed(path,*a,**kw):
    save(path,*a,**kw)
    if path.name=='forward-proof.json':
        time.time=lambda:10**10
fw.life.save=delayed
fw.helper(pathlib.Path(sys.argv[2]),pathlib.Path(sys.argv[3]),fw.strict_json(sys.argv[4]),sys.argv[5])
"""
            args[2:2]=['-c',clock]
        helper = launch(([sys.executable,'-c',bridge]+args) if mode in ('death','replaced') else args,
                        stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.PIPE)
        if mode=='unapproved':
            with self.assertRaises(RuntimeError):
                send('observe',**hand)
            self.assertTrue(health())
            return
        if mode=='stale':
            old.send_signal(signal.SIGUSR1)
            life.wait_until(lambda:(lc/'complete.json').exists(),5)
            with self.assertRaises(RuntimeError):
                send('observe',**hand)
            self.assertTrue((lc/'maintenance.json').exists())
            return
        self.assertTrue(send('observe',**hand)['ready'])
        old.send_signal(signal.SIGUSR1)
        life.wait_until(lambda:(lc/'complete.json').exists(),5)
        self.assertTrue(send('ack')['ack'])
        self.assertTrue(send('confirm')['ack'])
        old.terminate()
        self.assertEqual(old.wait(timeout=5),0)
        if mode=='locked-drift':
            jobs.write_bytes(initial_jobs+b' ')
            with self.assertRaises(RuntimeError):
                send('backup')
            self.assertEqual(json.loads((lc/'process.json').read_bytes()),proc)
            self.assertTrue((lc/'maintenance.json').exists())
            self.assertTrue((lc/'complete.json').exists())
            self.assertFalse((backup/'forward-proof.json').exists())
            return
        if mode=='missing':
            (lc/'maintenance.json').unlink()
            with self.assertRaises(RuntimeError):
                send('backup')
            self.assertFalse((lc/'maintenance.json').exists())
            self.assertEqual(json.loads((lc/'process.json').read_bytes()),proc)
            return
        self.assertEqual(len(send('backup')['hashes']),6)
        with lock.open() as file, self.assertRaises(BlockingIOError):
            fcntl.flock(file,fcntl.LOCK_EX|fcntl.LOCK_NB)
        if mode=='expire-proof':
            with self.assertRaises(RuntimeError):
                send('handoff')
            self.assertEqual(json.loads((lc/'process.json').read_bytes()),proc)
            self.assertTrue((lc/'complete.json').exists())
            self.assertTrue((lc/'maintenance.json').exists())
            return
        intent=send('handoff')['intent']
        if mode=='intent-drift':
            (backup/'5.tar').write_bytes(b'changed')
            with self.assertRaises(RuntimeError):
                send('publish-intent',intent=intent)
            self.assertEqual(json.loads((lc/'process.json').read_bytes()),proc)
            self.assertTrue((lc/'complete.json').exists())
            return
        self.assertTrue(send('publish-intent',intent=intent)['cleared'])
        env[life.TOKEN_ENV]=hand['token']
        new = launch([self.new], env=env)
        life.wait_until(lambda:(lc/'held.json').exists(),5)
        self.assertFalse(health())
        self.assertEqual(hand['inventory'],fw.snapshot_hash(mounts,state))
        if mode in ('death','replaced'):
            previous = send('held')['held']
            self.assertTrue(send('prepare',held=previous)['challenge'])
            helper.kill()
            helper.wait(timeout=5)
            self.assertEqual(helper.stdout.read(),b'')
            self.assertTrue((lc/'activation.pending').exists())
            self.assertFalse(health())
            self.assertFalse((lc/'activate.json').exists())
            helper = launch(args,stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.PIPE)
            if mode=='replaced':
                with lock.open('rb') as original:
                    fcntl.flock(original,fcntl.LOCK_EX|fcntl.LOCK_NB)
                    tmp=lock.with_name('temp')
                    tmp.touch(mode=lock.stat().st_mode&0o777)
                    tmp.replace(lock)
                    self.assertEqual(fw.snapshot_hash(mounts,state),hand['inventory'])
                    with self.assertRaises(RuntimeError):
                        send('recover',**hand)
                    self.assertIn(b'recovery writer identity changed',helper.stderr.read())
                    self.assertFalse(health())
                    return
            self.assertTrue(send('recover',**hand)['ready'])
        held = send('held')['held']
        self.assertEqual(held['pid'],new.pid)
        if mode=='corrupt':
            (backup/'5.tar').write_bytes(b'changed')
            with self.assertRaises(RuntimeError):
                send('prepare',held=held)
            self.assertFalse(health())
            self.assertFalse((lc/'activate.json').exists())
            new.terminate()
            new.wait(timeout=5)
            self.assertFalse((lc/'complete.json').exists())
            self.assertNotEqual(sp.run([self.new],env=env,cwd=root,timeout=3).returncode,0)
            return
        challenge = send('prepare',held=held)['challenge']
        if mode=='late':
            (backup/'5.tar').write_bytes(b'changed')
            with self.assertRaises(RuntimeError):
                send('activate',challenge=challenge)
            self.assertFalse(health())
            self.assertFalse((lc/'activate.json').exists())
            return
        self.assertTrue(send('activate',challenge=challenge)['published'])
        self.assertEqual(helper.wait(timeout=5),0)
        life.wait_until(health,5)
        self.assertTrue((lc/'admitted.json').exists())
        self.assertEqual(life.file_hash(item),next(iter(hand['uncertain'].values())))
        new.send_signal(signal.SIGUSR1)
        life.wait_until(lambda:(lc/'complete.json').exists(),5)
        new.terminate()
        self.assertEqual(new.wait(timeout=5),0)
        self.assertEqual(life.positive_ack_generation(state),held['generation'])