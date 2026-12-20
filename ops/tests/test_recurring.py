import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import shutil
import unittest
from unittest.mock import patch
import zipfile

OPS = Path(__file__).resolve().parents[1]
sys.path.insert(0,str(OPS))
import recurring_host as h


def payload(sha='a'):
    return dict(repository=h.ci.REPO, workflow=h.ci.WORKFLOW, service='keinemagie',
                protocol='managedCompose-v2', source_sha=sha*40, run_id=17, run_attempt=2,
                image='ghcr.io/ptmt/diktat-server@sha256:'+'1'*64)


class Queue(unittest.TestCase):
    def test_epoch_replay_against_deployed_head(self):
        with tempfile.TemporaryDirectory() as td, patch.object(h.ci,'ROOT',Path(td)):
            def git(*args):
                return subprocess.check_output(['git','-c','user.name=fixture','-c','user.email=test@example.invalid',*args],cwd=td)
            git('init','-q')
            (Path(td)/'server').mkdir()
            def commit(label):
                (Path(td)/'server/static.go').write_text(label)
                git('add','server/static.go');git('commit','-qm',label)
                return dict(payload(),source_sha=git('rev-parse','HEAD').decode().strip(),
                            image=str(payload()['image'])[:-64]+h.sha(label.encode()),run_id=len(label))
            base,old,first,current,new=map(commit,['a','bb','ccc','dddd','eeeee'])
            head=dict(current,publication=current,generation='existing')
            path=Path(td).resolve()/'state.json'
            h.l.save(path,dict(head=head,pending=None,armed=None))
            saved=path.read_bytes()
            real_git=h.ci.git
            def local(*args):
                return b'' if 'fetch' in args else real_git(*args)
            with patch.object(h.ci,'git',local),patch.object(h,'publication',return_value=base['source_sha']), \
                    patch.object(h.ci,'api') as api:
                for x in (old, first, current, dict(current,run_attempt=3)):
                    with self.subTest(run=x['run_id'],attempt=x['run_attempt']):
                        # Simulate main matching an old successful publication.
                        api.return_value={'object':{'sha':x['source_sha']}}
                        result=h.queue(path,x,h.provenance,lambda *_:self.fail('executed replay'),descendant=True)
                        self.assertEqual(result,dict(x,state='rejected'))
                        self.assertEqual(path.read_bytes(),saved)
                api.return_value={'object':{'sha':new['source_sha']}}
                h.provenance(new,head)

    def test_ineligible_before_dispatch_does_not_fence_queue(self):
        x = payload()
        with tempfile.TemporaryDirectory() as td:
            path = Path(td).resolve()/'state.json'
            h.l.save(path, dict(head=dict(source_sha='0'*40), pending=None, armed=None))
            prior = path.read_bytes()
            for newer, candidate, state in [({'web/app.mjs'}, set(), 'stale'),
                                             (set(), {'server/main.go'}, 'rejected')]:
                with patch.object(h, 'publication', return_value='1'*40), \
                     patch.object(h.ci, 'api', return_value={'object': {'sha':'2'*40}}), \
                     patch.object(h.ci, 'git'), \
                     patch.object(h, 'delta', side_effect=[{'web/app.mjs'}, newer, candidate]):
                    self.assertEqual(h.queue(path, x, h.provenance, None), dict(x, state=state))
                    self.assertEqual(path.read_bytes(), prior)

    def test_missing_contract_rejects_before_dispatch_without_evicting(self):
        x=payload()
        with tempfile.TemporaryDirectory() as td:
            controller=h.Installation.__new__(h.Installation)
            controller.folder=Path(td).resolve()
            (controller.folder/'contracts').mkdir()
            controller.runner={}
            controller.subject={'sha':'f'*40}
            head=dict(source_sha='f'*40,folder=td,publication=payload('f'),image_id='old',image='prior')
            path=controller.folder/'state.json'
            h.l.save(path,dict(head=head,armed=None,pending=payload('b')))
            before=path.read_bytes()
            with patch.object(h,'describe',return_value=head),patch.object(h,'provenance'), \
                    patch.object(h,'delta',return_value={'server/static.go'}),patch.object(controller,'verify'), \
                    patch.object(h,'VERIFIER',controller.folder/'absent.sock'):
                self.assertEqual(h.queue(path,x,controller.check,lambda *a:self.fail('dispatched')),
                                 dict(x,state='rejected'))
                self.assertEqual(path.read_bytes(),before)

    def test_receive_contract_only_after_provenance(self):
        x=payload()
        with tempfile.TemporaryDirectory() as td:
            host=h.Installation.__new__(h.Installation)
            host.folder=Path(td).resolve()
            (host.folder/'contracts').mkdir()
            host.subject={'sha':'f'*40,'private':'not exported'}
            host.runner={'pins':'fixed'}
            host.authority=b'fixture'
            head=dict(source_sha='f'*40,folder=td,publication=payload('f'),image_id='old',image='prior')
            context=dict(protocol='km-compatible-v1',publication=x,transition=h.sha(h.compact(host.subject)),
                         pins=h.sha(h.compact(host.runner)),previous={k:head[k] for k in ('source_sha','image','image_id')})
            path=host.folder/'contracts'/(h.sha(h.compact(x))+'.json')
            proof=dict(context,validator='c'*64,image_id='sha256:'+'1'*64,
                       expires=int(h.time.time())+600,checks={k:True for k in h.CHECKS})
            envelope=dict(proof=proof,signature='ab'*256)
            with patch.object(h,'describe',return_value=head),patch.object(h,'provenance') as provenance, \
                    patch.object(h,'delta',return_value={'server/static.go'}),patch.object(host,'verify'), \
                    patch.object(h,'request_contract') as fetch:
                provenance.side_effect=h.Ineligible('stale')
                with self.assertRaises(h.Ineligible): host.check(x,head)
                fetch.assert_not_called()
                provenance.side_effect=None
                with self.assertRaises(h.Ineligible): host.check(x,head,acquire=False)
                fetch.assert_not_called()
                for invalid in (proof['checks'],dict(proof=proof),envelope):
                    fetch.reset_mock()
                    fetch.return_value=invalid
                    with self.assertRaises(h.Ineligible): host.check(x,head)
                    fetch.assert_called_once_with(context)
                    self.assertFalse(path.exists())
                expired=h.compact(dict(envelope,proof=dict(proof,expires=0)))
                h.l.private_atomic(path,expired)
                fetch.reset_mock()
                with self.assertRaises(h.Ineligible): host.check(x,head,acquire=False)
                fetch.assert_not_called()
                with self.assertRaises(h.Ineligible): host.check(x,head)
                fetch.assert_called_once_with(context)
                self.assertEqual(h.private(path),expired)

    def test_deferral_supersession_and_crash(self):
        with tempfile.TemporaryDirectory() as td:
            path=Path(td).resolve()/'state.json'
            first=payload('a'); newer=dict(payload('b'),run_id=18)
            head=dict(source_sha='0'*40)
            h.l.save(path,dict(head=head,pending=None,armed=None))
            calls=[]
            def check(x,old):
                self.assertEqual(old,head)
                if x['source_sha']=='c'*40: raise RuntimeError('stale')
            def execute(x,old,arm):
                calls.append(x)
                arm('attempt')
                if x==first: raise h.fh.Busy()
                raise TimeoutError()
            def dispatch(x):
                return h.queue(path,x,check,execute)
            self.assertEqual(dispatch(first),dict(state='deferred'))
            self.assertEqual(dispatch(h.TICK),dict(state='deferred'))
            with self.assertRaises(RuntimeError): dispatch(payload('c'))
            self.assertEqual(json.loads(path.read_bytes())['pending'],first)
            with patch.object(h,'delta',return_value={'web/app.mjs'}):
                with self.assertRaises(TimeoutError): dispatch(newer)
            with self.assertRaises(RuntimeError): dispatch(h.TICK)
            with self.assertRaises(RuntimeError): dispatch(newer)
            self.assertEqual(calls,[first,first,newer])
            self.assertEqual(json.loads(path.read_bytes())['armed']['publication'],newer)

    def test_older_request_cannot_replace_newer_pending(self):
        with tempfile.TemporaryDirectory() as td:
            path=Path(td).resolve()/'state.json'
            h.l.save(path,dict(head={'source_sha':'0'*40},pending=payload('b'),armed=None))
            with patch.object(h,'delta',side_effect=RuntimeError('non-monotonic')):
                with self.assertRaisesRegex(RuntimeError,'non-monotonic'):
                    h.queue(path,payload('a'),lambda *a:None,lambda *a:self.fail('executed stale release'))
            self.assertEqual(json.loads(path.read_bytes())['pending'],payload('b'))

    def test_expired_fence_reply_does_not_authorize_disconnect(self):
        subject=dict(expires=100)
        with patch.object(h.fh.time,'time',side_effect=[99,100]),patch.object(h.fh,'idle') as issue:
            with self.assertRaisesRegex(RuntimeError,'expired after conditional fence'):
                h.fh.conditional_fence(subject,'previous','challenge')
            issue.assert_called_once()

    def test_expiry_before_fence_preserves_retry(self):
        with tempfile.TemporaryDirectory() as td:
            path=Path(td).resolve()/'state.json'
            h.l.save(path,dict(head={'source_sha':'0'*40},pending=None,armed=None))
            def expired(x,head,arm):
                arm('attempt')
                h.fh.conditional_fence(dict(expires=0), 'unused','unused')
            with patch.object(h.fh,'idle') as issue:
                self.assertEqual(h.queue(path,payload(),lambda *a:None,expired),dict(state='deferred'))
                issue.assert_not_called()
            self.assertIsNone(json.loads(path.read_bytes())['armed'])

    def test_success_and_duplicate_require_readback(self):
        with tempfile.TemporaryDirectory() as td:
            path=Path(td).resolve()/'state.json'
            h.l.save(path,dict(head={'source_sha':'0'*40},pending=None,armed=None))
            calls=[]
            def execute(x,head,arm):
                calls.append(head)
                if x['source_sha']!=head['source_sha']:
                    arm('attempt')
                    return dict(source_sha=x['source_sha'],generation='gen',publication=x)
                return head
            for _ in range(2):
                self.assertEqual(h.queue(path,payload(),lambda *a:None,execute),
                                 dict(payload(),state='verified',generation_sha256=h.sha(b'gen')))
            self.assertEqual(len(calls),2)
            self.assertEqual(h.queue(path,h.TICK,None,None),{'state':'idle'})


class Trust(unittest.TestCase):
    def test_artifact_defaults_layers_and_provenance(self):
        x=payload()
        prior=dict(Architecture='arm64',Os='linux',Config={'Labels':{'org.opencontainers.image.revision':x['source_sha']},'Entrypoint':['/app/server']},
                   Id='sha256:'+'1'*64,RepoDigests=[x['image']],RootFS={'Layers':['base','go','a','b','c','d','data','cache']})
        candidate=dict(prior,Id='sha256:'+'2'*64,RootFS={'Layers':['base','go','new','b','c','d','data','cache']})
        self.assertEqual(h.artifact(prior,candidate,x),candidate['Id'])
        backend=dict(candidate,RootFS={'Layers':['base','new-server','a','b','c','d','data','cache']})
        with self.assertRaises(RuntimeError): h.artifact(prior,backend,x)
        controller=h.Installation.__new__(h.Installation)
        with patch.object(h,'run'),patch.object(h.fh,'decoded',return_value=[prior,backend]), \
                patch.object(h,'delta',return_value={'server/static.go'}):
            self.assertEqual(controller.candidate(x,{'Image':prior['Id'],'Config':prior['Config']}),backend['Id'])
            for i in [0,-1,-2]:
                backend['RootFS']['Layers'][i]='changed'
                with self.assertRaises(RuntimeError): controller.candidate(x,{'Image':prior['Id'],'Config':prior['Config']})
                backend['RootFS']['Layers'][i]=prior['RootFS']['Layers'][i]
        for change in (dict(Architecture='amd64'),dict(RepoDigests=[]),dict(Id=prior['Id']),
                       dict(RootFS={'Layers':['base','other','new','b','c','d','data','cache']}),
                       dict(Config=dict(candidate['Config'],Entrypoint=['changed']))):
            with self.assertRaises(RuntimeError): h.artifact(prior,dict(candidate,**change),x)

    def test_extracted_validator_must_be_regular_not_a_link(self):
        with tempfile.TemporaryDirectory() as td:
            root=Path(td).resolve()
            outside=root/'unrelated'
            outside.write_bytes(b'candidate')
            outside.chmod(0o600)
            sub=dict(image_id='sha256:'+'1'*64,validator=h.sha(b'candidate'))
            def docker(cmd):
                self.assertEqual(cmd[0],'docker')
                if cmd[1]=='create':
                    self.assertEqual(cmd[2:],['--network=none',sub['image_id']])
                    return b'2'*64
                if cmd[1]=='cp':
                    self.assertEqual(cmd[2],'2'*64+':/app/server')
                    cmd[3].symlink_to(outside)
                else:
                    self.assertEqual(cmd[1:],['rm','2'*64])
            with patch.object(h.fh,'run',docker),self.assertRaises(RuntimeError):
                h.fh.prepare_validator(root,sub)
            self.assertEqual(outside.stat().st_mode & 0o777,0o600)
            (root/'validator').unlink()
            def regular(cmd):
                if cmd[1]=='cp':
                    cmd[3].write_bytes(b'candidate')
                else:
                    return docker(cmd)
            with patch.object(h.fh,'run',regular):
                with self.assertRaises(RuntimeError): h.fh.prepare_validator(root,dict(sub,validator='0'*64))
                (root/'validator').unlink()
                h.fh.prepare_validator(root,sub)
                self.assertEqual((root/'validator').stat().st_mode & 0o777,0o700)

    def test_cannot_bootstrap(self):
        with tempfile.TemporaryDirectory() as td, patch.object(h.l,'ROOT',Path(td).resolve()):
            with self.assertRaises((RuntimeError,FileNotFoundError)): h.dispatch(payload())
            self.assertEqual(list(Path(td).iterdir()),[])


class Protocol(unittest.TestCase):
    def test_fixed_binary(self):
        with tempfile.TemporaryDirectory() as td:
            folder=Path(td).resolve()/'ops';folder.mkdir()
            exe=folder/'km-recurring'
            subprocess.run(['go','build','-trimpath','-ldflags',f"-X 'main.installDir={folder}'",'-o',exe,'recurring_launcher.go'],cwd=OPS,check=True)
            for name in ('recurring_host','forward_host','forward_cutover','keinemagie_lifecycle','tinyserve_deploy'):
                shutil.copyfile(OPS/(name+'.py'),folder/(name+'.py'))
            (folder.parent/'server').mkdir()
            shutil.copyfile(OPS.parent/'server/Dockerfile',folder.parent/'server/Dockerfile')
            def invoke(raw):
                child=subprocess.run([exe],input=raw,capture_output=True,check=True,cwd=td)
                self.assertEqual(json.loads(child.stdout),{'state':'blocked'})
                self.assertEqual(child.stderr,b'')
            invoke(b'{}')
            (folder/'recurring_host.py').write_text('print("untrusted")')
            invoke(b'{}')

    def test_descendant_wire_binds_installed_origin(self):
        first=payload('b')
        x=dict(payload(),run_id=18,image=str(first['image'])[:-64]+'2'*64)
        wire=dict(protocol='km-descendant-v1',first=first,candidate=x,validator='c'*64)
        with tempfile.TemporaryDirectory() as td, patch.object(h.l,'ROOT',Path(td).resolve()), \
                patch.object(h,'Installation') as install, patch.object(h,'queue') as queue:
            h.l.save(h.l.ROOT/'lifecycle.lock',{})
            host=install.return_value
            host.subject=dict(sha=first['source_sha'],image=first['image'],validator=wire['validator'],
                              ci_run=first['run_id'],ci_attempt=first['run_attempt'])
            h.dispatch(h.parse_wire(h.compact(wire)))
            queue.assert_called_once_with(host.folder/'state.json',x,host.check,host.execute,descendant=True)
            queue.reset_mock()
            for change in (dict(validator='d'*64),dict(first=payload('c')),dict(extra=True),
                           dict(first=dict(first,run_id=19)),dict(first=dict(first,run_attempt=3)),
                           dict(candidate=first),dict(protocol='unknown')):
                with self.assertRaises(RuntimeError):
                    h.dispatch(h.parse_wire(h.compact(dict(wire,**change))))
            queue.assert_not_called()

    def test_strict_stdin(self):
        x=payload()
        self.assertEqual(h.parse(json.dumps(x).encode()),x)
        with self.assertRaises(RuntimeError): h.parse(h.compact(h.TICK))
        for change in (dict(run_id=True),dict(run_attempt=2.0),dict(service='other'),
                       dict(image=str(x['image']).replace('ghcr.io','ghcrXio')),
                       dict(approval='yes'),dict(image='latest'),dict(source_sha='f'*39)):
            with self.assertRaises(RuntimeError):
                h.parse(json.dumps(dict(x,**change)).encode())
        for raw in (b'{}', b'{"service":"a","service":"b"}', b' '*8193):
            child=subprocess.run([OPS/'recurring_host.py'],input=raw,capture_output=True,check=True)
            self.assertEqual(json.loads(child.stdout),{'state':'blocked'})
            self.assertEqual(child.stderr,b'')

    def test_publication_requires_exact_artifact(self):
        x=payload()
        live=dict(id=17,run_attempt=2,head_sha=x['source_sha'],workflow_id=230136481,
                  name='Server from '+'b'*40,event='push',head_branch='main',status='completed',
                  conclusion='success',head_repository=dict(full_name=x['repository']),
                  repository=dict(full_name=x['repository']),path=h.ci.WORKFLOW_PATH,
                  display_title='Server from '+'b'*40)
        def archive(**change):
            out=io.BytesIO()
            with zipfile.ZipFile(out,'w') as z:
                receipt=dict(h.receipt(x),**change)
                z.writestr('image-receipt.json',json.dumps(receipt))
            return out.getvalue()
        workflow = dict(id=230136481, name='Build server docker image', path='.github/workflows/server-docker.yml')
        good=archive()
        item=dict(name='server-image-receipt',expired=False,id=42,size_in_bytes=len(good),digest='sha256:'+h.sha(good))
        for items,raw,ok in [([dict(item,digest='sha256:'+'0'*64)],good,False),
                            ([item],good,True),([item,item],good,False),
                            ([item],archive(image='ghcr.io/ptmt/diktat-server@sha256:'+'2'*64),False),
                            ([item],archive(run_attempt=1),False),([item],archive(run_id=17.0),False)]:
            with patch.object(h.ci,'api',side_effect=[live,workflow,dict(total_count=len(items),artifacts=items)]),patch.object(h,'run',return_value=raw):
                if ok:
                    self.assertEqual(h.publication(x),'b'*40)
                else:
                    with self.assertRaises(RuntimeError): h.publication(x)

    def test_backend_requires_independent_contract(self):
        self.assertTrue(h.compatible({'server/static.go'}))
        for path in ('server/forward_validate.go','server/forward_validate_podcasts.go',
                     'server/recurring.go','server/main.go','server/server_runtime.go',
                     'server/podcast_store.go','server/go.sum','server/foo.s','server/auth_store.go'):
            self.assertFalse(h.compatible({'server/static.go',path}))
        with tempfile.TemporaryDirectory() as td:
            root=Path(td).resolve()
            host=h.Installation.__new__(h.Installation)
            host.folder=root
            host.runner={'pins':'fixed'}
            host.subject={'validator':'a'*64}
            old=dict(source_sha='f'*40,image='old',image_id='prior',generation='old-generation')
            x=payload()
            key=root/'test.key'
            openssl='/usr/bin/openssl'
            subprocess.run([openssl,'genrsa','-out',key,'2048'],capture_output=True,check=True)
            host.authority=subprocess.check_output([openssl,'rsa','-in',key,'-pubout'],stderr=subprocess.DEVNULL)
            proof=dict(protocol='km-compatible-v1',publication=x,image_id='target',
                       transition=h.sha(h.compact(host.subject)),pins=h.sha(h.compact(host.runner)),
                       previous={k:old[k] for k in ('source_sha','image','image_id')},
                       validator='b'*64,expires=2000,
                       checks={k:True for k in h.CHECKS})
            def sign(data):
                signature=subprocess.check_output([openssl,'dgst','-sha256','-sign',key],input=h.compact(data))
                return dict(proof=data,signature=signature.hex())
            signed=sign(proof)
            with patch.object(h.time,'time',return_value=1000):
                self.assertEqual(host.contract(x,old,'target',signed),'b'*64)
                for invalid in [dict(signed,proof=dict(proof,validator='c'*64)),
                                sign(dict(proof,publication=dict(x,run_attempt=1))),
                                sign(dict(proof,expires=1000)),sign(dict(proof,image_id='other')),
                                sign(dict(proof,previous={})),sign(dict(proof,transition='d'*64)),
                                sign(dict(proof,checks=dict(proof['checks'],no_paid_calls=False)))]:
                    with self.assertRaises(RuntimeError): host.contract(x,old,'target',invalid)

    def test_compatible_static_only(self):
        self.assertTrue(h.compatible({'web/app.mjs','native/file.swift'}))
        for path in ('server/main.go','server/new.go','ops/forward_host.py','server/Dockerfile',
                     '.github/workflows/server-docker.yml','server/go.sum'):
            self.assertFalse(h.compatible({'web/app.mjs',path}))
        self.assertFalse(h.compatible({'native/file.swift'}))
