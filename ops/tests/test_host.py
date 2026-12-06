import hashlib
import json
import os
from pathlib import Path
import plistlib
import subprocess
import sys
import tempfile
import unittest

SCRIPT=Path(__file__).resolve().parents[1]/'keinemagie_lifecycle.py'
SHA='a'*40
DIGEST='ghcr.io/ptmt/diktat-server@sha256:'+'b'*64
OLD='cb114fce341425b741f54c9478dd70c3e1a14806'

class HostTests(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory();self.addCleanup(self.tmp.cleanup)
        self.root=Path(self.tmp.name)
        self.deployment=self.root/'Library/Application Support/tinyserve/services/keinemagie/deployment'
        self.bin=self.root/'bin';self.bin.mkdir()
        fake=Path(__file__).with_name('fake_docker.py')
        for name in ('docker','docker-compose','gh','git','launchctl','curl'):
            p=self.bin/name;p.write_bytes(fake.read_bytes());p.chmod(0o700)
        self.env=dict(os.environ,PATH=str(self.bin)+os.pathsep+os.environ['PATH'],KM_FAKE=str(self.root),KM_SOURCE=str(SCRIPT.parents[1]),HOME=str(self.root))
        self.mounts=[]
        for name,dest in [('data','/app/data'),('cache','/app/cache'),('key1','/run/keinemagie-dictation'),('key2','/run/keinemagie-worker'),('key3','/run/keinemagie-secrets'),('key4','/run/keinemagie-apple')]:
            p=self.root/name;p.mkdir()
            if name!='data':(p/'secret').write_text('DO-NOT-PRINT-KEY')
            self.mounts.append({'Type':'volume','Name':('keinemagie-data' if name=='data' else name),'Destination':dest,'RW':True})
        (self.root/'data/podcasts').mkdir();(self.root/'data/podcasts/jobs.json').write_text('{"jobs":[],"budgets":{}}')
        (self.root/'data/lifecycle').mkdir()
        backend={'Id':'old','Name':'/tinyserve-keinemagie-1','Image':'sha256:78a8ff8598aa96d67b1e2b83d07b8ca24f90f2ae7208f011eabb386eb971bc6b','State':{'Running':True},'Config':{'Env':['SECRET=DO-NOT-PRINT-KEY'],'Labels':{'org.opencontainers.image.revision':OLD,'com.docker.compose.config-hash':'f'*64},'Entrypoint':['/app/server'],'User':'65532','WorkingDir':'/app'},'HostConfig':{'RestartPolicy':{'Name':'no'},'PortBindings':{},'NetworkMode':'tinyserve_edge','Dns':None,'DnsOptions':None,'DnsSearch':None},'Mounts':self.mounts,'NetworkSettings':{'Ports':{},'Networks':{'tinyserve_edge':{},'tinyserve_podcast_private':{}}}}
        worker={'Id':'worker','Name':'/tinyserve-podcast-worker-1','State':{'Running':True},'Mounts':[],'NetworkSettings':{'Networks':{'tinyserve_podcast_private':{}}}}
        self.state={'sha':SHA,'containers':[backend,worker], 'image':{'Id':'newimage','Architecture':'arm64','Config':{'Labels':{'org.opencontainers.image.revision':SHA}},'RepoDigests':[DIGEST]},'ci':{'databaseId':1,'attempt':1,'headSha':SHA,'conclusion':'success','name':'Build server docker image','jobs':[{'conclusion':'success'}]},'compose':{'services':{'keinemagie':{'image':'oldimage','restart':'no','environment':{'SECRET':'DO-NOT-PRINT-KEY'},'networks':{'edge':{},'podcast_private':{}}},'podcast-worker':{'image':'worker'}},'networks':{'edge':{'name':'tinyserve_edge'},'podcast_private':{'name':'tinyserve_podcast_private','internal':True}}}}
        self.state['compose']['volumes']={m['Name']:{'name':m['Name']} for m in self.mounts}
        self.state['compose']['services']['keinemagie']['volumes']=[{'type':'volume','source':m['Name'],'target':m['Destination'],'read_only':not m['RW']} for m in self.mounts]
        self.state['image']['Config'].update({k:v for k,v in backend['Config'].items() if k != 'Labels'})
        self.state['current_image']=json.loads(json.dumps(self.state['image']))
        self.state['current_image']['Config']['Labels']={'org.opencontainers.image.revision':OLD}
        self.state['publication']={'source_sha':SHA,'image':DIGEST,'run_id':1,'run_attempt':1,'repository':'ptmt/KeineMagie','workflow':'Build server docker image'}
        self.write_state()
        self.source=self.root/'source';self.source.mkdir();(self.source/'owner-dirty').write_bytes(b'preserve owner work')
        self.base=self.root/'base.yml';self.base.write_text('private base')
        self.override=self.root/'override.yml';self.override.write_text('private full override')
        binary=self.root/'tinyserved';binary.write_text('installed guarded binary')
        plist=self.root/'guard.plist';plist.write_bytes(plistlib.dumps({'Label':'org.test.guard','ProgramArguments':[str(binary)],'RunAtLoad':True,'KeepAlive':True}))
        install={'binary':str(binary),'binary_sha256':hashlib.sha256(binary.read_bytes()).hexdigest(),'launcher':str(binary),'launcher_sha256':hashlib.sha256(binary.read_bytes()).hexdigest(),'plist':str(plist),'plist_sha256':hashlib.sha256(plist.read_bytes()).hexdigest(),'launchd_label':'org.test.guard'}
        self.install=self.root/'guard-installation.json';self.install.write_text(json.dumps(install))
        artifact={'source_sha':SHA,'image':DIGEST,'startup_maintenance_refused':True,'lifecycle_ack':True,'startup_intent_handoff':True,'preservation_fixtures':True,'no_paid_calls':True}
        self.artifact=self.root/'artifact.json';self.artifact.write_text(json.dumps(artifact))
        self.guard={'lifecycle_exception':{'service':'keinemagie','mode':'managedCompose','policy_version':'keinemagie-managed-compose-v1','automatic_up_excluded':True}}
        self.url='http://127.0.0.1:18765/status'

    def write_state(self):
        (self.root/'docker.json').write_text(json.dumps(self.state))

    def run_cli(self,mode='bootstrap',deployment=None,extra=()):
        (self.root/'commands.jsonl').unlink(missing_ok=True)
        (self.root/'guard-live.json').write_text(json.dumps(self.guard))
        harness = "import io,os,runpy,unittest.mock;from pathlib import Path;from contextlib import ExitStack;" + \
            "p=unittest.mock.patch('urllib.request.urlopen',side_effect=lambda *a,**k: io.BytesIO((Path(os.environ['KM_FAKE'])/'guard-live.json').read_bytes()));p.start();ns=runpy.run_path(__import__('sys').argv.pop(1));ns['host_runner'].__globals__['COACH_PATH_SHA256']=__import__('hashlib').sha256(b'coach.json').hexdigest();__import__('sys').exit(ns['main']())"
        result=subprocess.run([sys.executable,'-c',harness,str(SCRIPT),mode,'--sha',SHA,'--image',DIGEST,'--ci-run','1','--allowed-ancestor','e'*40,'--source',str(self.source),'--base',str(self.base),'--override',str(self.override),'--deployment',str(deployment or self.deployment),'--receipts',str(self.root/'receipts'),'--guard-url',self.url,'--guard-installation',str(self.install),'--artifact-evidence',str(self.artifact),'--wait-seconds','3',*extra],env=self.env,capture_output=True,text=True,timeout=45)
        self.assertNotIn('DO-NOT-PRINT-KEY',result.stdout+result.stderr)
        self.log=[json.loads(x) for x in (self.root/'commands.jsonl').read_text().splitlines()] if (self.root/'commands.jsonl').exists() else []
        return result

    def failure(self):
        return ''.join(p.read_text() for p in (self.root/'receipts').rglob('failure.txt'))

    def assert_no_term(self):
        self.assertFalse(any('--signal=TERM' in x for x in self.log))

    def coach(self, before='{"a":1,"b":2}', after='{"b":2,"a":1}', **flags):
        (self.root/'data/coach.json').write_text(before)
        self.state.update(coach_after=after, **flags);self.write_state()

    def assert_fenced_failure(self, result):
        self.assertNotEqual(result.returncode,0)
        live=json.loads((self.root/'docker.json').read_text())['containers'][0]
        self.assertNotIn('tinyserve_edge',live['NetworkSettings']['Networks'])
        self.assertFalse(list((self.root/'receipts').rglob('verified.json')))

    def test_coach_object_order_only_and_sanitized_receipts(self):
        self.coach()
        result=self.run_cli();self.assertEqual(result.returncode,0,result.stderr+self.failure())
        receipts=list((self.root/'receipts').rglob('serialization-exceptions.*.json'))
        self.assertEqual(len(receipts),2)
        for p in receipts:
            data=json.loads(p.read_text());self.assertEqual(len(data),1)
            self.assertEqual(data[0]['path_hash'],hashlib.sha256(b'coach.json').hexdigest())
            self.assertNotIn('coach.json',p.read_text())
            self.assertNotEqual(data[0]['old_sha256'],data[0]['new_sha256'])
        reads=[x for x in self.log if 'run' in x and '-c' in x and any('read_bytes' in v for v in x)]
        self.assertEqual(len(reads),2)
        self.assertTrue(all('--network=none' in x and any('dst=/state,readonly' in v for v in x) for x in reads))

    def test_serialization_rejections(self):
        cases=[('{"a":1,"b":2}','{"a":2,"b":1}',{}),
               ('{"a":1,"b":2}','{"a":1,"a":2}',{}),
               ('{"a":1,"b":2}','{"a":1,"b":2}',{'coach_mode':384}),
               ('{"a":1.0}','{"a":1e0}',{}),
               ('{"a":true }','{"a":1    }',{}),
               ('{"a":[1,2]}','{"a":[2,1]}',{}),
               ('{"a":1,"b":2}','{"b":2,"a":1}',{'coach_other_path':True}),
               ('{"a":1,"b":2}','{"b":2,"a":1}',{'coach_bad_read':True}),
               ('{"a":1,"b":2}','{"b":2,"a":1}',{'coach_bad_tar':True})]
        for before,after,flags in cases:
            with self.subTest(before=before,flags=flags):
                # Each run needs its own canonical one-use ledger and receipts.
                self.setUp()
                self.coach(before,after,**flags)
                self.assert_fenced_failure(self.run_cli())
                self.assertFalse(any(x[1:3]==['network','connect'] for x in self.log))

    def test_preservation_repeated_after_internal_probe(self):
        self.state['mutate_after_probe']=True;self.write_state()
        self.assert_fenced_failure(self.run_cli())
        self.assertFalse(any(x[1:3]==['network','connect'] for x in self.log))

    def test_edge_probe_precedes_public_health_and_private_auth(self):
        result=self.run_cli();self.assertEqual(result.returncode,0,result.stderr+self.failure())
        edge=next(i for i,x in enumerate(self.log) if 'traefik.enable=false' in x)
        command=self.log[edge]
        self.assertIn('--rm',command);self.assertIn('tinyserve_edge',command)
        code=command[-1]
        self.assertIn('Host',code);self.assertIn('keinemagie.tinyserve.org',code)
        self.assertIn('tinyserve-traefik-1/health',code)
        public=[(i,x[-1]) for i,x in enumerate(self.log) if x[0]=='curl']
        self.assertEqual([url for _,url in public],['https://keinemagie.tinyserve.org/health','https://keinemagie.tinyserve.org/v1/history'])
        self.assertTrue(all(i>edge for i,_ in public))

    def test_route_and_public_failures_refence_with_readback(self):
        for flag in ('edge_timeout','public_timeout','public_health_failure','public_private_failure'):
            with self.subTest(flag=flag):
                self.setUp();self.state[flag]=True;self.write_state()
                self.assert_fenced_failure(self.run_cli())
                disconnect=max(i for i,x in enumerate(self.log) if x[1:3]==['network','disconnect'])
                self.assertTrue(any(x[1]=='inspect' for x in self.log[disconnect+1:]))

    def test_failed_disconnect_readback_requires_operator(self):
        self.state.update(public_timeout=True,ignore_disconnect_after_connect=True);self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0)
        self.assertTrue(list((self.root/'receipts').rglob('FENCE-READBACK-REQUIRED.txt')))

    def test_bootstrap_full_fake_docker_integration(self):
        result=self.run_cli();self.assertEqual(result.returncode,0,result.stderr + self.failure())
        state=json.loads((self.root/'docker.json').read_text())
        self.assertEqual(set(state['containers'][0]['NetworkSettings']['Networks']),{'tinyserve_edge','tinyserve_podcast_private'})
        self.assertEqual(state['containers'][1]['Id'],'worker')
        ups=[x for x in self.log if 'up' in x]
        self.assertEqual(len(ups),1);self.assertIn('--no-deps',ups[0]);self.assertEqual(ups[0][-1],'keinemagie')
        self.assertFalse(any('stop' in x or '--signal=KILL' in x for x in self.log))
        self.assertTrue((self.deployment/'bootstrap-used.json').exists())
        self.assertEqual(self.override.read_text(),'private full override')
        self.assertEqual(len([p for p in (self.root/'receipts').rglob('*.tar') if p.name != 'owner-source.tar']),6)

    def test_future_deploy_requires_ack_same_generation(self):
        self.state['containers'][0]['Config']['Labels']['org.opencontainers.image.revision']='c'*40
        self.write_state()
        (self.root/'data/lifecycle/process.json').write_text('{"version":1,"pid":1,"generation":"current","state":"running"}')
        result=self.run_cli('deploy');self.assertEqual(result.returncode,0,result.stderr + self.failure())
        usr=next(i for i,x in enumerate(self.log) if '--signal=USR1' in x)
        term=next(i for i,x in enumerate(self.log) if '--signal=TERM' in x)
        self.assertLess(usr,term)

    def test_signed_adapter_queue_invokes_actual_deploy_runner_once(self):
        # Real WSGI handler -> SQLite -> worker -> subprocess lifecycle runner.
        # Only external GitHub authority and host commands are fixture transports.
        import hashlib, hmac, io, uuid
        from unittest.mock import patch
        sys.path.insert(0, str(SCRIPT.parent))
        import keinemagie_autodeploy as adapter
        self.state['containers'][0]['Config']['Labels']['org.opencontainers.image.revision'] = 'c'*40
        self.write_state()
        (self.root/'data/lifecycle/process.json').write_text('{"version":1,"pid":1,"generation":"current","state":"running"}')
        (self.root/'guard-live.json').write_text(json.dumps(self.guard))
        harness = "import io,os,runpy,unittest.mock;from pathlib import Path;" + \
            "unittest.mock.patch('urllib.request.urlopen',side_effect=lambda *a,**k: io.BytesIO((Path(os.environ['KM_FAKE'])/'guard-live.json').read_bytes())).start();ns=runpy.run_path(__import__('sys').argv.pop(1));__import__('sys').exit(ns['main']())"
        receipts = self.root/'adapter-receipts'
        argv = [sys.executable,'-c',harness,str(SCRIPT),'deploy','--sha',SHA,'--image',DIGEST,
                '--ci-run','1','--allowed-ancestor','e'*40,'--source',str(self.source),
                '--base',str(self.base),'--override',str(self.override),'--deployment',str(self.deployment),
                '--receipts',str(receipts),'--guard-url',self.url,'--guard-installation',str(self.install),
                '--artifact-evidence',str(self.artifact),'--wait-seconds','3']
        publication = self.state['publication']
        class Authority:
            source=str(self.source)
            def ancestor(self, old, new): return True
            def verify(self, job): return publication
        class FixtureRunner(adapter.Runner):
            def prepare(self, receipt):
                return {'argv':argv,'receipts':receipts,'receipt':receipt}
        queue = adapter.Queue(self.root/'queue.sqlite','c'*40)
        self.addCleanup(queue.db.close)
        app = adapter.Receiver(queue,b'fixture-secret',123)
        payload = {'action':'completed','repository':{'full_name':adapter.REPO},'workflow_run':{
            'id':1,'run_attempt':1,'head_sha':SHA,'workflow_id':123,'name':adapter.WORKFLOW,
            'path':adapter.WORKFLOW_PATH,'event':'push','head_branch':'main','status':'completed',
            'conclusion':'success','head_repository':{'full_name':adapter.REPO}}}
        body = json.dumps(payload).encode()
        env = {'REQUEST_METHOD':'POST','PATH_INFO':adapter.HOOK_PATH,'CONTENT_LENGTH':str(len(body)),
               'HTTP_X_GITHUB_EVENT':'workflow_run','HTTP_X_GITHUB_DELIVERY':str(uuid.uuid4()),
               'HTTP_X_HUB_SIGNATURE_256':'sha256='+hmac.new(b'fixture-secret',body,hashlib.sha256).hexdigest(),
               'wsgi.input':io.BytesIO(body)}
        statuses=[]; list(app(env,lambda status,headers:statuses.append(status)))
        self.assertEqual(statuses,['202 Accepted'])
        with patch.dict(os.environ,self.env), patch.object(adapter.SourceMirror,'refresh'), \
             patch.object(FixtureRunner,'live',return_value={'sha':'c'*40,'generation':'current'}):
            worker=adapter.Worker(queue,Authority(),FixtureRunner({}))
            worker.tick(); worker.tick()
        self.assertEqual(queue.jobs()[0]['state'],'succeeded',self.failure())
        commands=[json.loads(line) for line in (self.root/'commands.jsonl').read_text().splitlines()]
        self.assertEqual(sum('--signal=TERM' in command for command in commands),1)
        self.assertEqual(len(list(receipts.glob('*/verified.json'))),1)
        self.assertFalse((self.deployment/'bootstrap-used.json').exists())

    def test_expected_live_revision_and_generation_checked_under_host_lock(self):
        for revision,generation in [('c'*40,'current'),(OLD,'unexpected')]:
            with self.subTest(revision=revision,generation=generation):
                self.setUp()
                (self.root/'data/lifecycle/process.json').write_text('{"version":1,"pid":1,"generation":"current","state":"running"}')
                result=self.run_cli('deploy',extra=('--expected-revision',revision,'--expected-generation',generation))
                self.assertNotEqual(result.returncode,0)
                self.assert_no_term()
                self.assertFalse(any(x[1] == 'update' or x[1:3] in (['network','disconnect'],['network','connect']) or 'up' in x for x in self.log))

    def test_stale_ack_no_term(self):
        self.state['stale_ack']=True;self.write_state()
        (self.root/'data/lifecycle/process.json').write_text('{"version":1,"pid":1,"generation":"current","state":"running"}')
        result=self.run_cli('deploy');self.assertNotEqual(result.returncode,0);self.assert_no_term()

    def test_wrong_bootstrap_image_no_term(self):
        self.state['containers'][0]['Config']['Labels']['org.opencontainers.image.revision']='d'*40;self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()

    def test_guard_missing_no_mutations(self):
        self.guard={};self.assertNotEqual(self.run_cli().returncode,0)
        self.assertFalse(any(x[1] in ('update','kill','run','compose','pull') for x in self.log))

    def test_ci_failure_no_term(self):
        self.state['ci']['conclusion']='failure';self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()

    def test_health_failure_retains_ingress_fence(self):
        self.state['bad_health']=True;self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0)
        self.assertFalse(any(x[1:3]==['network','connect'] for x in self.log))
        self.assertEqual(len([x for x in self.log if 'up' in x]),1)

    def test_up_failure_keeps_durable_launch_intent(self):
        self.state['fail_up']=True;self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0)
        record=json.loads((self.root/'data/lifecycle/process.json').read_text())
        self.assertEqual(record['state'],'launch-intent')
        self.assertFalse((self.root/'data/lifecycle/complete.json').exists())

    def test_other_writer_or_alternate_ingress_rejected(self):
        self.state['containers'].append({'Id':'writer','Name':'/writer','State':{'Running':True},'Mounts':[self.mounts[0]],'NetworkSettings':{'Networks':{}}})
        self.write_state();self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()

    def test_data_mutation_after_start_keeps_edge_fenced(self):
        self.state['mutate_data']=True;self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0)
        self.assertFalse(any(x[1:3]==['network','connect'] for x in self.log))

    def test_busy_worker_no_term(self):
        self.state['busy_worker']=True;self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()

    def test_bootstrap_is_consumed_even_when_start_fails(self):
        self.state['fail_up']=True;self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0)
        self.assertTrue((self.deployment/'bootstrap-used.json').exists())
        self.state['containers'][0]['State']['Running']=True
        self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()

    def test_digest_revision_and_ancestry_fail_closed(self):
        self.state['image']['Config']['Labels']['org.opencontainers.image.revision']='d'*40
        self.write_state();self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()
        self.state['image']['Config']['Labels']['org.opencontainers.image.revision']=SHA
        self.state['bad_ancestor']=True;self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()

    def test_compose_changed_after_preflight_no_term(self):
        self.state['mutate_compose']=str(self.override);self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()

    def test_durable_guard_installation_mismatch_no_docker(self):
        (self.root/'tinyserved').write_bytes(b'unguarded replacement')
        self.assertNotEqual(self.run_cli().returncode,0)
        self.assertFalse(any(x[0]=='docker' for x in self.log))

    def test_stale_compose_volume_identity_is_rejected_before_stop(self):
        self.state['compose']['volumes']['keinemagie-data']['name']='replacement-data'
        self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()

    def test_host_lock_is_lifetime_exclusion(self):
        import fcntl
        deployment=self.deployment;deployment.mkdir(parents=True)
        with (deployment/'lifecycle.lock').open('a+b') as lock:
            fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
            self.assertNotEqual(self.run_cli().returncode,0);self.assert_no_term()

    def assert_no_service_mutation(self):
        self.assertFalse(any(x[0]=='docker' and x[1] in ('update','kill','run') or
                             'up' in x or x[1:3] in (['network','disconnect'],['network','connect'])
                             for x in self.log))

    def test_noncanonical_deployment_cannot_bypass_held_service_lock(self):
        import fcntl
        self.deployment.mkdir(parents=True)
        with (self.deployment/'lifecycle.lock').open('a+b') as lock:
            fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
            for deployment in (self.deployment,self.root/'other-deployment'):
                self.assertNotEqual(self.run_cli(deployment=deployment).returncode,0)
                self.assertEqual(self.log,[])
        self.assertFalse((self.root/'other-deployment').exists())

    def test_malformed_or_wrong_compose_hash_before_mutations(self):
        for value in ('', 'keinemagie', 'keinemagie '+'0'*64, 'keinemagie '+'f'*64+' extra'):
            self.state['compose_hash']=value;self.write_state()
            self.assertNotEqual(self.run_cli().returncode,0)
            self.assert_no_service_mutation()

    def test_incomplete_config_rejected_before_mutations(self):
        for key in ('volumes','environment'):
            original=self.state['compose']['services']['keinemagie'][key]
            self.state['compose']['services']['keinemagie'][key]=([{'type':'volume'}] if key=='volumes' else {'SECRET':'wrong'})
            self.write_state()
            self.assertNotEqual(self.run_cli().returncode,0)
            self.assert_no_service_mutation()
            self.state['compose']['services']['keinemagie'][key]=original

    def test_changed_image_defaults_rejected_before_mutations(self):
        for key,value in [('Cmd',['other']),('User','0'),('Entrypoint',['other']),('Env',['OTHER=changed'])]:
            original=self.state['image']['Config'].get(key)
            self.state['image']['Config'][key]=value;self.write_state()
            self.assertNotEqual(self.run_cli().returncode,0)
            self.assert_no_service_mutation()
            if original is None:self.state['image']['Config'].pop(key)
            else:self.state['image']['Config'][key]=original

    def test_publication_must_match_exact_run_attempt_and_digest(self):
        for key,value in [('run_id',2),('run_attempt',2),('image',DIGEST[:-1]+'c'),
                          ('source_sha','c'*40),('repository','other/repo'),('workflow','other')]:
            original=self.state['publication'][key]
            self.state['publication'][key]=value;self.write_state()
            self.assertNotEqual(self.run_cli().returncode,0)
            self.assert_no_service_mutation()
            self.state['publication'][key]=original
        self.state['missing_publication']=True;self.write_state()
        self.assertNotEqual(self.run_cli().returncode,0)
        self.assert_no_service_mutation()

    def test_artifact_receipts_require_actual_booleans(self):
        evidence=json.loads(self.artifact.read_text());evidence['startup_intent_handoff']=1
        self.artifact.write_text(json.dumps(evidence))
        self.assertNotEqual(self.run_cli().returncode,0)
        self.assert_no_service_mutation()

    def pin_wrapper(self):
        launcher=self.root/'tinyserved-autostart'
        launcher.write_text('#!/bin/zsh\n# preserve Colima startup\nexec '+str(self.root/'tinyserved')+'\nexec '+str(self.root/'tinyserved')+'\n')
        installed=json.loads(self.install.read_text())
        installed.update(launcher=str(launcher),launcher_sha256=hashlib.sha256(launcher.read_bytes()).hexdigest())
        plist=Path(installed['plist'])
        value=plistlib.loads(plist.read_bytes());value['ProgramArguments']=[str(launcher)]
        plist.write_bytes(plistlib.dumps(value));installed['plist_sha256']=hashlib.sha256(plist.read_bytes()).hexdigest()
        self.install.write_text(json.dumps(installed))
        self.state['launcher']=str(launcher);self.write_state()
        return launcher

    def test_colima_wrapper_supported(self):
        self.pin_wrapper()
        result=self.run_cli();self.assertEqual(result.returncode,0,result.stderr+self.failure())

    def test_quoted_space_path_wrapper_supported(self):
        launcher=self.pin_wrapper()
        installed=json.loads(self.install.read_text())
        binary=self.root/'Application Support'/'tinyserved'
        binary.parent.mkdir();binary.write_bytes(Path(installed['binary']).read_bytes())
        installed['binary']=str(binary)
        launcher.write_text('#!/bin/zsh\nexec "'+str(binary)+'"\nexec "'+str(binary)+'"\n')
        installed['launcher_sha256']=hashlib.sha256(launcher.read_bytes()).hexdigest()
        self.install.write_text(json.dumps(installed))
        result=self.run_cli();self.assertEqual(result.returncode,0,result.stderr+self.failure())

    def test_changed_wrapper_refused(self):
        launcher=self.pin_wrapper();launcher.write_text(launcher.read_text()+'# changed\n')
        self.assertNotEqual(self.run_cli().returncode,0)
        self.assertEqual(self.log,[])

if __name__=='__main__':unittest.main()
