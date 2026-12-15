import unittest
import sys
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
import keinemagie_lifecycle as life


class ForwardHost(unittest.TestCase):
    def test_shadow_writer_or_alias_rejected(self):
        from unittest.mock import patch
        protected=[dict(Name='data',Source='/vol/data')]
        alias=dict(Id='other',Name='/other',State={'Running':False},Mounts=[dict(Type='bind',Source='/vol',RW=True)])
        with patch.object(host,'decoded',return_value=[dict(Name='data',Driver='local',Mountpoint='/vol/data',Options=None)]):
            with self.assertRaises(RuntimeError):
                host.exclusive([alias],protected,set())

    def test_only_the_proven_retired_writer_is_exempt(self):
        from unittest.mock import patch
        mount=dict(Type='volume',Name='data',Source='/vol/data',RW=True)
        prior=dict(Id='retired',Name='/'+life.NAME,State={'Running':False,'Status':'exited','ExitCode':0,'OOMKilled':False},
                   HostConfig={'RestartPolicy':{'Name':'no'}},Mounts=[mount])
        helper=dict(prior,Id='helper',Name='/helper',State={'Running':True})
        with patch.object(host,'decoded',return_value=[dict(Name='data',Driver='local',Mountpoint='/vol/data',Options=None)]):
            host.stopped_exclusive([prior,helper],[mount],'helper',prior)
            with self.assertRaises(RuntimeError):
                host.stopped_exclusive([prior,helper,dict(prior,Id='shadow',Name='/shadow')],[mount],'helper',prior)
            prior['State']['Running']=True
            with self.assertRaises(RuntimeError):
                host.stopped_exclusive([prior,helper],[mount],'helper',prior)

    def test_restarted_container_is_not_the_admitted_process(self):
        from unittest.mock import patch
        admitted=dict(Id='current',Name='/'+life.NAME,State={'StartedAt':'first','Running':True})
        restarted=dict(admitted,State={'StartedAt':'second','Running':True},
                       NetworkSettings={'Networks':{life.PRIVATE:{},life.EDGE:{}}})
        with patch.object(host,'run') as command, patch.object(host,'inspect_all',return_value=[restarted]), \
             patch.object(host.l,'edge_probe') as probe:
            with self.assertRaisesRegex(RuntimeError,'identity'):
                host.restore_edge(admitted,'synthetic',time.time()+60)
            probe.assert_not_called()
            self.assertFalse(any('disconnect' in call.args[0] for call in command.call_args_list))

    def test_exact_on(self):
        import forward_host as host
        policy = host.Policy('only-owner')
        expected = {life.CANONICAL_FLAG:'1',life.CANONICAL_OWNERS:'only-owner'}
        policy.check(expected)
        for env in ({}, dict(expected, PODCAST_CANONICAL_ADMISSIONS='0'),
                    dict(expected, PODCAST_CANONICAL_CONSENTED_OWNERS='another')):
            with self.assertRaises(RuntimeError):
                policy.check(env)
        layer=life.layer_bytes('image','token',policy)
        for key,value in expected.items():
            self.assertIn((key+': "'+value+'"').encode(),layer)

    def test_monitored_receipt_failure_is_not_an_outage(self):
        from unittest.mock import patch
        with patch.object(host,'save',side_effect=OSError('synthetic disk full')), patch.object(host,'run') as command:
            with self.assertRaises(host.AdmittedReceiptFailure):
                host.record_monitored(lambda value: None, Path('receipt'), {})
            command.assert_not_called()

    def test_failed_probe_refences_only_admitted_identity(self):
        from unittest.mock import patch
        import forward_host as host
        container={'Id':'current','Name':'/'+life.NAME,'State':{'StartedAt':'first','Running':True},'NetworkSettings':{'Networks':{life.PRIVATE:{}}}}
        def network(command):
            self.assertEqual(command[-1],'current')
            if command[2]=='connect':
                container['NetworkSettings']['Networks'][life.EDGE]={}
            elif command[2]=='disconnect':
                del container['NetworkSettings']['Networks'][life.EDGE]
            else:
                self.fail('unexpected lifecycle command')
        with patch.object(host,'run',side_effect=network), patch.object(host,'inspect_all',return_value=[container]), \
             patch.object(host.l,'edge_probe',side_effect=RuntimeError('health')):
            with self.assertRaisesRegex(RuntimeError,'health'):
                host.restore_edge(container,'synthetic',time.time()+60)
        self.assertNotIn(life.EDGE,container['NetworkSettings']['Networks'])


sys.path.insert(0,str(Path(__file__).resolve().parent))
import test_host as base
import forward_host as host
import time
import json


class ForwardPreflight(unittest.TestCase):
    setUp = base.HostTests.setUp
    write_state = base.HostTests.write_state
    run_cli = base.HostTests.run_cli
    failure = base.HostTests.failure

    def test_exact_cli_stops_at_missing_artifact_extraction(self):
        # The synthetic Docker transport deliberately cannot extract an image.
        # No fallback to a local binary, bootstrap, ACK or maintenance mutation.
        def private(path,data):
            path.write_bytes(data)
            path.chmod(0o600)
            return str(path)
        self.env['PYTHONPATH']=str(base.SCRIPT.parent)
        self.deployment.mkdir(parents=True,mode=0o700)
        private(self.deployment/'lifecycle.lock',b'')
        old=self.state['containers'][0]
        old.update(Id='1'*64,Image=life.CANONICAL_IMAGE_ID)
        old['Config']['WorkingDir']='/app'
        old['State']['StartedAt']='started'
        old['Config']['Labels']['org.opencontainers.image.revision']=life.CANONICAL_SOURCE
        for m in old['Mounts']:
            m['Source']='/volumes/'+m['Name']
        policy=host.Policy('only-owner')
        token='2'*64
        old['Config']['Env']=list(old['Config']['Env'])+ [k+'='+v for k,v in policy.environment().items()]+[
            life.TOKEN_ENV+'='+token,'HISTORY_PATH=/app/data/history.json']
        layer=life.layer_bytes(life.CANONICAL_IMAGE,token,policy)
        private(self.deployment/'compose.lifecycle.yml',layer)
        private(self.deployment/'compose.canonical-recovery.yml',layer)
        marker=dict(runner_sha='3'*40,image_source_sha=life.CANONICAL_SOURCE,image=life.CANONICAL_IMAGE,
                    receipt='/synthetic',forward_only=True,recovery_layer_sha256=host.sha(layer))
        private(self.deployment/'canonical-activation-attempt.json',host.compact(marker))
        before=self.state['compose']
        svc=before['services'][life.SERVICE]
        svc.update(image=life.CANONICAL_IMAGE,networks={'podcast_private':{}})
        svc['environment'].update(policy.environment())
        svc['environment'][life.TOKEN_ENV]=token
        self.state['image']['Id']='sha256:'+'5'*64
        self.write_state()
        generation='A'*43
        private(self.root/'data/lifecycle/process.json',host.compact(dict(state='running',version=1,generation=generation,pid=1)))
        artifact=json.loads(self.artifact.read_bytes())
        artifact.update(forward_held=True,authenticated_activation=True,controller_death=True,server_sha256='6'*64)
        private(self.artifact,host.compact(artifact))
        sub=dict(sha=base.SHA,image=base.DIGEST,image_id=self.state['image']['Id'],owner=policy.owner,
                 old_id=old['Id'],old_started='started',generation=generation,old_token_sha256=host.sha(token.encode()),
                 ci_run=1,ci_attempt=1,expires=int(time.time())+600,compose=host.sha(host.compact(before)),
                 markers={k:life.file_hash(self.deployment/k) for k in ('canonical-activation-attempt.json','compose.canonical-recovery.yml')},
                 inventory='7'*64,uncertain={},validator='6'*64,guard=life.file_hash(self.install),artifact=life.file_hash(self.artifact),
                 helper_image='python@sha256:'+'8'*64,volumes=host.mount_hash(old['Mounts']),
                 runner_sha256={k:life.file_hash(base.SCRIPT.parents[1]/k) for k in host.SOURCES})
        from copy import deepcopy
        host.check_old(old,sub)
        for path in ('/app/cache/authority','../data/auth.json'):
            with self.subTest(path=path),self.assertRaises(RuntimeError):
                alt=deepcopy(old)
                alt['Config']['Env'].append('AUTH_PATH='+path)
                host.check_old(alt,sub)
        ordered=deepcopy(old)
        ordered['Mounts'].reverse()
        host.check_old(ordered,sub)
        ordered['Mounts'][0]['RW']=not ordered['Mounts'][0]['RW']
        with self.assertRaises(RuntimeError):
            host.check_old(ordered,sub)
        subject=host.sha(host.compact(sub))
        report=private(self.root/'review',b'synthetic review only')
        review=private(self.root/'review.json',host.compact(dict(subject_sha256=subject,
                       independent_codex_approved=True,report=report,report_sha256=life.file_hash(report))))
        consent=private(self.root/'consent.json',host.compact(dict(subject_sha256=subject,authorized_maintenance=True)))
        approval=private(self.root/'approval.json',host.compact(dict(version=2,subject=sub,review=review,consent=consent)))
        self.cli_extra=['--forward-approval',approval]
        result=self.run_cli('forward')
        self.assertNotEqual(result.returncode,0)
        self.assertTrue(any(c[:2]==['docker','create'] for c in self.log),self.failure()+result.stderr)
        self.assertFalse(any(c[:2] in (['docker','kill'],['docker','update']) or c[:3]==['docker','network','disconnect'] for c in self.log))
        self.assertTrue(any(c[:2]==['docker','run'] and 'records' in c and sub['helper_image'] in c for c in self.log))
        self.assertFalse((self.deployment/host.ATTEMPT).exists())
        bundle,=(self.root/'receipts').rglob('owner-source.tar')
        self.assertEqual(list(bundle.parent.parent.glob('*.tar')),[])
        self.assertEqual(bundle.parent.name,'source-evidence')
        self.assertEqual((self.deployment/'compose.lifecycle.yml').read_bytes(),layer)
        private(self.deployment/'canonical-activation-attempt.json',host.compact(dict(marker,forward_only=False)))
        self.assertNotEqual(self.run_cli('forward').returncode,0)
        self.assertEqual(self.log,[])
