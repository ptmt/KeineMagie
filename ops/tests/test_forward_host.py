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


class HistoricalRecovery(unittest.TestCase):
    def test_only_exact_recovery_chain_and_writer(self):
        from unittest.mock import patch
        home = Path('/synthetic')
        deployment = home/'deployment'
        activation = home/'Projects/KeineMagie-canonical-owner-activation-20261208-receipts'
        original = activation/'deploy-live/20261208T075825-0d00e4a5bb53'
        offline = home/'Projects/KeineMagie-offline-20261213-receipts'
        restore = offline/'restore-ux4eya6i'
        policy = host.Policy('fixture')
        old, new = [life.layer_bytes(life.CANONICAL_IMAGE, key*64, policy) for key in 'ab']
        runner = host.sha(b'runner')
        script = host.sha(b'recover')
        marker = dict(runner_sha='a'*40, image_source_sha=life.CANONICAL_SOURCE,
                      image=life.CANONICAL_IMAGE, receipt=str(original), forward_only=True,
                      recovery_layer_sha256=host.sha(old))
        prior = dict(runner_source_sha=marker['runner_sha'], source_sha=life.CANONICAL_SOURCE,
                     image=life.CANONICAL_IMAGE, container_id='1'*64, generation='A'*43,
                     no_rollback=True, runner_sha256=runner)
        verified = dict(script=script, container_id='2'*64, generation='B'*43,
                        canonical=True, revision=life.CANONICAL_SOURCE, image=life.CANONICAL_IMAGE)
        attempt = 'canonical-activation-attempt.json'
        recovery = 'compose.canonical-recovery.yml'
        files = {
            deployment/attempt: host.compact(marker), deployment/recovery: new,
            original/'verified.json': host.compact(prior), original/'compose.fenced.yml': old,
            original/'runner.py': b'runner', offline/'review/runner.py': b'runner',
            offline/'review/recover.py': b'recover', restore/'compose.fenced.yml': new,
            activation/'activation-approval.json': host.compact(dict(version=1, subject=dict(
                runner_sha=marker['runner_sha'], blobs_sha256={life.SOURCE_PATHS[0]: runner}))),
            activation/'owner-consent.json': host.compact(dict(owner=policy.owner)),
            activation/'final-verification.json': host.compact(dict(status='ON_VERIFIED',
                runner_sha=marker['runner_sha'], container_id=prior['container_id'])),
            restore/'lifecycle-archive/process.json': host.compact(dict(version=1, state='running',
                generation=prior['generation'], pid=1)),
            restore/'release-feed.json': host.compact(dict(reason='verified-cutover', generation=prior['generation'])),
            restore/'cutover-authorized.json': host.compact(dict(script=script, container=verified['container_id'])),
            restore/'verified.json': host.compact(verified),
        }
        def inventory(generation):
            record = host.compact(dict(version=1, state='running', generation=generation, pid=1))
            return host.compact({'keinemagie-data': {'lifecycle/process.json': {'sha256':host.sha(record)}}})

        files[restore/'volume-inventory.json'] = inventory(prior['generation'])
        files[restore/'startup-inventory.json'] = files[restore/'before-edge-inventory.json'] = inventory(verified['generation'])
        sub: dict = dict(owner=policy.owner, old_id=verified['container_id'], generation=verified['generation'],
                   old_token_sha256=host.sha(b'b'*64), markers={k:host.sha(files[deployment/k]) for k in (attempt,recovery)})
        pins = (sub['markers'][attempt], host.sha(files[original/'verified.json']))
        seen = []

        def capture(path, expected=None):
            seen.append(path)
            raw = files.setdefault(path, b'{}')
            life.require(expected is None or host.sha(raw) == expected, 'subject mismatch')
            return raw

        def check(subject=sub):
            host.activation_writer(subject, capture, deployment, {})

        with patch.object(life, 'HOME', home), patch.object(host, 'ACTIVATION_PINS', pins), \
             patch.object(host, 'RECOVERY_SCRIPT', script), \
             patch.object(host, 'input_snapshot', side_effect=lambda path: (None,capture(path))):
            with self.assertRaisesRegex(RuntimeError, 'historical recovery evidence changed'):
                check()
            chain = seen[3:]
            self.assertIn(restore/'postcheck.json', chain)
            self.assertIn(offline/('approval-'+script), chain)
            self.assertIn(activation/'independent-review-receipt.json', chain)
            def fixture_root():
                return patch.object(host, 'RECOVERY_CHAIN', host.sha(host.compact([host.sha(files[p]) for p in chain])))

            # Even internally authenticated receipts must agree across the transition.
            with patch.dict(files, {restore/'startup-inventory.json': inventory('C'*43)}), fixture_root(), \
                 self.assertRaisesRegex(RuntimeError, 'inventory'):
                check()
            with fixture_root():
                check()
                for path in chain:
                    with self.subTest(path=path), patch.dict(files, {path: files[path]+b' '}), self.assertRaises(RuntimeError):
                        check()
                for key, value in [('generation',prior['generation']), ('old_id',prior['container_id']),
                                   ('owner','other'), ('old_token_sha256',host.sha(b'a'*64))]:
                    with self.subTest(key=key), self.assertRaises(RuntimeError):
                        check(dict(sub, **{key:value}))
                repin = host.compact(dict(marker, recovery_layer_sha256=host.sha(new)))
                with patch.dict(files, {deployment/attempt:repin}), self.assertRaisesRegex(RuntimeError, 'marker changed'):
                    check(dict(sub, markers={**sub['markers'], attempt:host.sha(repin)}))
                other = life.layer_bytes(life.CANONICAL_IMAGE, 'c'*64, policy)
                with patch.dict(files, {deployment/recovery:other}), self.assertRaisesRegex(RuntimeError, 'rotation'):
                    check(dict(sub, markers={**sub['markers'], recovery:host.sha(other)}, old_token_sha256=host.sha(b'c'*64)))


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
        original=self.root/'Projects/KeineMagie-canonical-owner-activation-20261208-receipts/deploy-live/20261208T075825-0d00e4a5bb53'
        original.mkdir(parents=True)
        marker=dict(runner_sha='3'*40,image_source_sha=life.CANONICAL_SOURCE,image=life.CANONICAL_IMAGE,
                    receipt=str(original),forward_only=True,recovery_layer_sha256=host.sha(layer))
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
        import recurring_host as recurring
        artifact.update(dict.fromkeys(recurring.CHECKS, True),protocol='restart-1',server_sha256='6'*64)
        private(self.artifact,host.compact(artifact))
        sub: dict=dict(sha=base.SHA,image=base.DIGEST,image_id=self.state['image']['Id'],owner=policy.owner,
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
        verified=dict(runner_source_sha=marker['runner_sha'],source_sha=life.CANONICAL_SOURCE,
                      image=life.CANONICAL_IMAGE,container_id=old['Id'],generation=generation,
                      no_rollback=True,serialization_only_exceptions=[])
        private(original/'verified.json',host.compact(verified))
        pins=(sub['markers']['canonical-activation-attempt.json'],life.file_hash(original/'verified.json'))
        self.fixture_pins=pins
        subject=host.sha(host.compact(sub))
        report=private(self.root/'review',b'synthetic review only')
        review=private(self.root/'review.json',host.compact(dict(subject_sha256=subject,
                       independent_codex_approved=True,report=report,report_sha256=life.file_hash(report))))
        consent=private(self.root/'consent.json',host.compact(dict(subject_sha256=subject,authorized_maintenance=True)))
        approval=private(self.root/'approval.json',host.compact(dict(version=2,subject=sub,review=review,consent=consent)))
        # Same private fixtures through the protected service entry point, not the CLI.
        from argparse import Namespace
        from contextlib import contextmanager
        from unittest.mock import patch
        import release_admission as gate
        from test_initial_publication import fixture
        args = Namespace(action='forward', recover_held=None, activate_canonical_owner=None,
                         activation_approval=None, deployment=self.deployment, sha=sub['sha'],
                         image=sub['image'], ci_run='1', artifact_evidence=self.artifact, source=self.root,
                         guard_installation=self.install, forward_approval=approval)
        seen = []
        @contextmanager
        def hold(binding):
            seen.append(binding)
            yield lambda: binding.subject == subject and binding.report == life.file_hash(report)
        current = gate.Current(sub['inventory'], 'a'*64, 'b'*64, 'c'*64)
        with patch.object(host, 'ACTIVATION_PINS', pins), patch.object(life, 'ROOT', self.deployment), \
             patch.object(life, 'HOME', self.root), patch.object(host, 'inspect_all', return_value=[old]), \
             patch.object(gate, 'installed', return_value=(gate.Publication(**fixture()), (1,))) as installed, \
             patch.object(gate.Publication, 'verify_source') as integrated, \
             patch.object(gate, 'preview_linux', return_value=current) as preview, \
             patch.object(life, 'host_runner', side_effect=host.AdmittedReceiptFailure) as runner:
            with self.assertRaisesRegex(RuntimeError, 'publication'):
                gate.migrate_first(args, hold, self.root/'validator')
            preview.assert_not_called()
            data = fixture()
            data.update({k:sub[k] for k in gate.Publication(**data).subject()})
            with patch.object(installed, 'return_value', (gate.Publication.parse(host.compact(data)), (2,))):
                with self.assertRaises(host.AdmittedReceiptFailure):
                    gate.migrate_first(args, hold, self.root/'validator')
                self.assertEqual(preview.call_count, 2)
                integrated.assert_called_with(self.root)
                self.assertEqual(seen[0].consent, life.file_hash(consent))
                self.assertEqual(seen[0].review, life.file_hash(review))
                runner.assert_called_once()
                @contextmanager
                def raced(binding):
                    checks = []
                    def authorized():
                        if checks:
                            private(Path(report), b'changed during final authorization')
                        checks.append(True)
                        return True
                    yield authorized
                with self.assertRaises(life.InputDrift):
                    gate.migrate_first(args, raced, self.root/'validator')
                private(Path(report), b'synthetic review only')
                runner.assert_called_once()
                for key in ('recover_held', 'activation_approval', 'activate_canonical_owner'):
                    with self.assertRaises(RuntimeError):
                        gate.migrate_first(Namespace(**{**vars(args), key:'unexpected'}), hold, self.root/'validator')
                for path in (report, consent, review):
                    original_bytes = Path(path).read_bytes()
                    private(Path(path), b'{}')
                    with self.assertRaises(RuntimeError):
                        gate.migrate_first(args, hold, self.root/'validator')
                    private(Path(path), original_bytes)
                runner.assert_called_once()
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
        for change in (dict(version=True),dict(version=2),dict(pid=True)):
            private(self.root/'data/lifecycle/process.json',host.compact(
                dict(dict(state='running',version=1,generation=generation,pid=1),**change)))
            self.assertNotEqual(self.run_cli('forward').returncode,0)
            self.assertFalse(any(c[:2]==['docker','create'] for c in self.log),change)
        private(self.deployment/'canonical-activation-attempt.json',host.compact(dict(marker,forward_only=False)))
        self.assertNotEqual(self.run_cli('forward').returncode,0)
        self.assertEqual(self.log,[])
