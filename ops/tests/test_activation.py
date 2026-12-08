"""Synthetic operator command contract; never uses production data."""
import hashlib
import json
from pathlib import Path
import unittest
import test_host as host
SCRIPT = host.SCRIPT
DIGEST = 'ghcr.io/ptmt/diktat-server@sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1'

BASELINE = '2e132740446101887897eccc36d14d3750afd8cb'
IMAGE_ID = 'sha256:8d7351bfbb9df6ac709c1552a136de423729508a83bbe3fb3d81665286774eb1'

class ActivationTests(unittest.TestCase):
    setUp = host.HostTests.setUp
    write_state = host.HostTests.write_state
    run_cli = host.HostTests.run_cli
    failure = host.HostTests.failure
    assert_no_term = host.HostTests.assert_no_term
    assert_no_service_mutation = host.HostTests.assert_no_service_mutation
    assert_fenced_failure = host.HostTests.assert_fenced_failure

    def activation(self):
        self.cli_timeout = 180
        self.cli_sha = BASELINE
        self.cli_image = DIGEST
        self.consent = self.root/'consent.json'
        self.consent.write_text(json.dumps({'version':1,'owner':'synthetic-owner-only',
            'explicit_consent':True,'old_client_warning_acknowledged':True}))
        self.consent.chmod(0o600)
        blobs = {p:hashlib.sha256((SCRIPT.parents[1]/p).read_bytes()).hexdigest()
                 for p in ('ops/keinemagie_lifecycle.py','server/drain_protocol.go')}
        self.subject = {'version':1,'mode':'canonical-owner-activation',
            'runner_sha':'c'*40,'blobs_sha256':blobs,
            'image_source_sha':BASELINE,'image':DIGEST,'image_id':IMAGE_ID}
        def git_blob(data):return hashlib.sha1(b'blob '+str(len(data)).encode()+b'\0'+data).hexdigest()
        self.subject['blobs_git']={p:git_blob((SCRIPT.parents[1]/p).read_bytes()) for p in blobs}
        self.subject.update(ci_run=47832522224,ci_attempt=1)
        self.cli_ci_run='47832522224'
        self.review_report=self.root/'review-report.txt'
        self.review_report.write_text('SYNTHETIC FIXTURE ONLY. Not genuine review or execution approval.')
        digest=lambda p:hashlib.sha256(p.read_bytes()).hexdigest()
        self.provenance={'tool':'codex','version':'synthetic-fixture','mode':'exec --sandbox read-only',
                         'process':'fixture-reviewer','implementer_process':'fixture-implementer',
                         'parent_process':'fixture-parent','exit_code':0}
        self.review_receipt=self.root/'review-receipt.json'
        self.review_receipt.write_text(json.dumps({'version':1,'verdict':'APPROVED',
            'reviewed_sha':'c'*40,'base_sha':BASELINE,'runner_blob':self.subject['blobs_git']['ops/keinemagie_lifecycle.py'],
            'runner_sha256':blobs['ops/keinemagie_lifecycle.py'],
            'actual_codex':{k:self.provenance[k] for k in ('version','mode','process','exit_code')} |
                {'report_sha256':digest(self.review_report)}}))
        self.user_consent=self.root/'user-consent.json'
        self.user_consent.write_text(json.dumps({'version':1,'explicit_activation_consent':True,
            'owner_consent_sha256':digest(self.consent),'subject':self.subject}))
        self.proof=self.root/'trusted-parent-proof.json'
        self.proof.write_text(json.dumps({'version':1,'subject':self.subject,'provenance':self.provenance,
            'review_report_sha256':digest(self.review_report),'review_receipt_sha256':digest(self.review_receipt),
            'user_consent_sha256':digest(self.user_consent),'owner_consent_sha256':digest(self.consent),
            'review_provenance_verified':True,'reviewer_independent':True,'user_authorized':True}))
        for p in (self.review_report,self.review_receipt,self.user_consent,self.proof):p.chmod(0o600)
        self.approval=self.root/'approval.json'
        self.cli_extra=['--activate-canonical-owner',str(self.consent),'--activation-approval',str(self.approval)]
        self.state.update(sha=BASELINE,pull_request={'head':{'sha':'c'*40},'user':{'login':'implementer'}})
        self.state['image']['RepoDigests']=[DIGEST]
        self.state['publication']['image']=DIGEST
        self.state['ci'].update(headSha=BASELINE,databaseId=47832522224)
        self.state['publication']['run_id']=47832522224
        self.state['publication']['source_sha']=BASELINE
        self.state['image']['Id']=IMAGE_ID
        self.state['image']['Config']['Labels']['org.opencontainers.image.revision']=BASELINE
        self.state['current_image']=json.loads(json.dumps(self.state['image']))
        old=self.state['containers'][0];old['Image']=IMAGE_ID
        old['Config']['Labels']['org.opencontainers.image.revision']=BASELINE
        self.state['compose']['services']['keinemagie']['image']=DIGEST
        artifact=json.loads(self.artifact.read_text());artifact['source_sha']=BASELINE;artifact['image']=DIGEST
        self.artifact.write_text(json.dumps(artifact))
        (self.root/'data/lifecycle/process.json').write_text(
            '{"version":1,"pid":1,"generation":"current","state":"running"}')
        self.write_state()
        self.construct_approval()

    def construct_approval(self):
        import subprocess,sys
        result=subprocess.run([sys.executable,str(SCRIPT.with_name('canonical_parent_approval.py')),
            '--trusted-parent-proof',str(self.proof),'--review-report',str(self.review_report),
            '--review-receipt',str(self.review_receipt),'--user-consent',str(self.user_consent),
            '--owner-consent',str(self.consent),'--source',str(self.source),'--output',str(self.approval)],
            env=self.env,capture_output=True,text=True)
        self.assertEqual(result.returncode,0,result.stderr)

    def test_staged_mutation_after_review_before_compose_full_cli(self):
        for kind in ('PODCAST_CANONICAL_CONSENTED_OWNERS','PODCAST_CANONICAL_ADMISSIONS',
                     'KEINEMAGIE_LIFECYCLE_LAUNCH_TOKEN','symlink'):
            with self.subTest(kind=kind):
                self.setUp();self.activation()
                self.state['staged_review_race']=kind
                self.state['staged_race_lookup']=4
                self.write_state()
                def check():
                    result=self.run_cli('deploy')
                    self.assertNotEqual(result.returncode,0)
                    self.assertFalse(any('up' in x for x in self.log), 'writer startup after staged mutation')
                    self.assertFalse((self.deployment/'compose.lifecycle.yml').exists())
                    recovery=self.deployment/'compose.canonical-recovery.yml'
                    self.assertIn('PODCAST_CANONICAL_CONSENTED_OWNERS: "synthetic-owner-only"',recovery.read_text())
                    self.assertIn('launch-intent',(self.root/'data/lifecycle/process.json').read_text())
                self.with_loopback(check)

    def test_staged_mutation_first_review_rejected_before_service_mutation(self):
        self.activation();self.state['staged_review_race']='PODCAST_CANONICAL_CONSENTED_OWNERS'
        self.write_state();self.with_loopback(self.reject)

    def with_loopback(self, check):
        import http.server
        import threading
        body=json.dumps(self.guard).encode()
        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(handler):
                handler.send_response(200);handler.end_headers();handler.wfile.write(body)
            def log_message(*args):pass
        with http.server.HTTPServer(('127.0.0.1',0),Handler) as server:
            thread=threading.Thread(target=server.serve_forever,daemon=True);thread.start()
            self.url='http://127.0.0.1:'+str(server.server_port)+'/status'
            self.direct_command=True
            try:check()
            finally:server.shutdown();thread.join()

    def test_parent_construction_refuses_symlink_destination_ancestors(self):
        import subprocess,sys
        self.activation()
        target=self.root/'output-dir';target.mkdir()
        alias=self.root/'output-link';alias.symlink_to(target,target_is_directory=True)
        result=subprocess.run([sys.executable,str(SCRIPT.with_name('canonical_parent_approval.py')),
            '--trusted-parent-proof',str(self.proof),'--review-report',str(self.review_report),
            '--review-receipt',str(self.review_receipt),'--user-consent',str(self.user_consent),
            '--owner-consent',str(self.consent),'--source',str(self.source),'--output',str(alias/'approval.json')],
            env=self.env,capture_output=True,text=True)
        self.assertNotEqual(result.returncode,0)
        self.assertFalse((target/'approval.json').exists(), 'must reject before publication')

    def test_input_drift_diagnostic_names_only_changed_fields(self):
        self.activation()
        self.state['diagnostic_drift_path']=str(self.artifact)
        self.write_state()
        result=self.run_cli('deploy')
        self.assertNotEqual(result.returncode,0)
        self.assert_no_service_mutation()
        self.assertIn('artifact-evidence', result.stderr+self.failure())
        self.assertIn('st_mtime_ns', result.stderr+self.failure())
        self.assertNotIn(str(self.artifact), result.stderr)
        self.assertNotIn('synthetic-owner-only', result.stderr+self.failure())

    def test_parent_constructor_requires_trusted_proof_and_actual_evidence(self):
        import subprocess,sys
        for kind in ('missing_proof','false_attestation','unknown_proof','duplicate_proof',
                     'private_proof','self_review','missing_report_digest','tampered_report',
                     'bad_receipt_digest','stale_receipt','symlink_proof','existing_output'):
            with self.subTest(kind=kind):
                self.setUp();self.activation()
                if kind!='existing_output':self.approval.unlink()
                proof=json.loads(self.proof.read_text())
                if kind=='missing_proof':self.proof.unlink()
                elif kind=='false_attestation':proof['review_provenance_verified']=False
                elif kind=='unknown_proof':proof['caller_approved']=True
                elif kind=='duplicate_proof':self.proof.write_text('{"version":1,"version":1}')
                elif kind=='private_proof':self.proof.chmod(0o644)
                elif kind=='self_review':proof['provenance']['process']=proof['provenance']['implementer_process']
                elif kind=='missing_report_digest':proof.pop('review_report_sha256')
                elif kind=='tampered_report':self.review_report.write_text('tampered synthetic report')
                elif kind=='bad_receipt_digest':proof['review_receipt_sha256']='0'*64
                elif kind=='stale_receipt':
                    receipt=json.loads(self.review_receipt.read_text());receipt['reviewed_sha']='d'*40
                    self.review_receipt.write_text(json.dumps(receipt))
                    proof['review_receipt_sha256']=hashlib.sha256(self.review_receipt.read_bytes()).hexdigest()
                elif kind=='symlink_proof':
                    target=self.proof.with_suffix('.target');self.proof.rename(target);self.proof.symlink_to(target)
                if kind in ('false_attestation','unknown_proof','self_review','missing_report_digest','bad_receipt_digest','stale_receipt'):
                    self.proof.write_text(json.dumps(proof))
                result=subprocess.run([sys.executable,str(SCRIPT.with_name('canonical_parent_approval.py')),
                    '--trusted-parent-proof',str(self.proof),'--review-report',str(self.review_report),
                    '--review-receipt',str(self.review_receipt),'--user-consent',str(self.user_consent),
                    '--owner-consent',str(self.consent),'--source',str(self.source),'--output',str(self.approval)],
                    env=self.env,capture_output=True,text=True)
                self.assertNotEqual(result.returncode,0)
                if kind!='existing_output':self.assertFalse(self.approval.exists())
                self.assertNotIn('synthetic-owner-only',result.stdout+result.stderr)

    def test_user_consent_subject_rejects_numeric_type_ambiguity(self):
        import subprocess,sys
        for field,value in (('version',True),('ci_attempt',True),('ci_run',47832522224.0)):
            for boundary in ('constructor','cli'):
                with self.subTest(field=field,boundary=boundary):
                    self.setUp();self.activation()
                    user=json.loads(self.user_consent.read_text());user['subject'][field]=value
                    self.user_consent.write_text(json.dumps(user))
                    user_digest=hashlib.sha256(self.user_consent.read_bytes()).hexdigest()
                    if boundary=='constructor':
                        proof=json.loads(self.proof.read_text());proof['user_consent_sha256']=user_digest
                        self.proof.write_text(json.dumps(proof));self.approval.unlink()
                        result=subprocess.run([sys.executable,str(SCRIPT.with_name('canonical_parent_approval.py')),
                            '--trusted-parent-proof',str(self.proof),'--review-report',str(self.review_report),
                            '--review-receipt',str(self.review_receipt),'--user-consent',str(self.user_consent),
                            '--owner-consent',str(self.consent),'--source',str(self.source),'--output',str(self.approval)],
                            env=self.env,capture_output=True,text=True)
                        self.assertNotEqual(result.returncode,0)
                        self.assertFalse(self.approval.exists())
                        self.assertNotIn('synthetic-owner-only',result.stdout+result.stderr)
                    else:
                        approval=json.loads(self.approval.read_text());approval['user_consent_sha256']=user_digest
                        self.approval.write_text(json.dumps(approval));self.reject()

    def test_operator_activation_same_image_and_exact_policy(self):
        self.activation()
        result=self.run_cli('deploy')
        self.assertEqual(result.returncode,0,result.stderr+self.failure())
        live=json.loads((self.root/'docker.json').read_text())['containers'][0]
        env=dict(v.split('=',1) for v in live['Config']['Env'])
        self.assertEqual(env['PODCAST_CANONICAL_ADMISSIONS'],'1')
        self.assertEqual(env['PODCAST_CANONICAL_CONSENTED_OWNERS'],'synthetic-owner-only')
        self.assertEqual(live['Image'],IMAGE_ID)
        layer=(self.deployment/'compose.lifecycle.yml').read_text()
        self.assertIn('PODCAST_CANONICAL_ADMISSIONS',layer)
        self.assertIn('PODCAST_CANONICAL_CONSENTED_OWNERS',layer)
        self.assertEqual(len([x for x in self.log if 'up' in x]),1)
        self.assertNotIn('synthetic-owner-only',result.stdout+result.stderr)

    def test_interrupted_activation_retains_forward_policy_and_denies_retry(self):
        self.activation();self.state['fail_up']=True;self.write_state()
        self.assert_fenced_failure(self.run_cli('deploy'))
        recovery=self.deployment/'compose.canonical-recovery.yml'
        self.assertTrue(recovery.is_file(), 'durable policy recovery layer required')
        self.assertIn('PODCAST_CANONICAL_ADMISSIONS: "1"',recovery.read_text())
        self.assertIn('PODCAST_CANONICAL_CONSENTED_OWNERS: "synthetic-owner-only"',recovery.read_text())
        self.assertNotEqual(self.run_cli('deploy').returncode,0)
        self.assert_no_service_mutation()
        self.cli_extra=[]
        self.assertNotEqual(self.run_cli('deploy').returncode,0)
        self.assert_no_service_mutation()

    def assert_no_service_mutation(self):
        self.assertFalse(any(x[0]=='docker' and x[1] in ('update','kill') or
                             'up' in x or x[1:3] in (['network','disconnect'],['network','connect']) or
                             (x[0]=='docker' and x[1]=='run' and 'records' not in x)
                             for x in self.log))

    def reject(self):
        result=self.run_cli('deploy')
        self.assertNotEqual(result.returncode,0)
        self.assert_no_service_mutation()
        self.assertNotIn('synthetic-owner-only',result.stdout+result.stderr+self.failure())

    def test_invalid_consent_before_any_service_mutation(self):
        cases=[{}, {'explicit_consent':False}, {'explicit_consent':'true'},
               {'old_client_warning_acknowledged':False}, {'owner':'*'},
               {'owner':'synthetic-owner-only,another'}, {'owner':'same,same'},
               {'owner':''}, {'owner':['one']}, {'owner':' one'},
               {'PODCAST_OTHER':'1'}, {'owners':['one','two']}]
        for change in cases:
            with self.subTest(case=list(change)):
                self.setUp();self.activation()
                consent=json.loads(self.consent.read_text())
                if change:consent.update(change)
                else:consent.pop('explicit_consent')
                self.consent.write_text(json.dumps(consent));self.reject()

    def test_private_regular_no_symlink_consent_and_approval(self):
        for name in ('consent','approval'):
            for kind in ('mode','symlink','parent_symlink','directory','duplicate','hardlink'):
                with self.subTest(name=name,kind=kind):
                    self.setUp();self.activation();p=getattr(self,name)
                    if kind=='mode':p.chmod(0o644)
                    elif kind=='symlink':
                        target=p.with_suffix('.target');p.rename(target);p.symlink_to(target)
                    elif kind=='parent_symlink':
                        directory=self.root/'input-dir';directory.mkdir();p.rename(directory/p.name)
                        alias=self.root/'input-alias';alias.symlink_to(directory,target_is_directory=True)
                        index=self.cli_extra.index(str(p));self.cli_extra[index]=str(alias/p.name)
                    elif kind=='directory':p.unlink();p.mkdir()
                    elif kind=='hardlink':__import__('os').link(p,p.with_suffix('.link'))
                    else:p.write_text('{"version":1,"version":1}')
                    self.reject()

    def test_wrong_approval_runner_blobs_and_review(self):
        for kind in ('runner_sha','blob','git_blob','image','image_id','source','unapproved',
                     'self_review','stale_review','report','receipt','missing_report','consent',
                     'ci_run','ci_attempt','unknown','missing_digest','whitespace_hash','whitespace_identity',
                     'provenance_unknown','receipt_unknown','user_false','checkout_stale','runner_dirty','app_change','protocol'):
            with self.subTest(kind=kind):
                self.setUp();self.activation()
                approval=json.loads(self.approval.read_text())
                if kind=='runner_sha':approval['subject']['runner_sha']='d'*40
                elif kind=='blob':approval['subject']['blobs_sha256']['ops/keinemagie_lifecycle.py']='0'*64
                elif kind=='git_blob':approval['subject']['blobs_git']['ops/keinemagie_lifecycle.py']='0'*40
                elif kind=='image':approval['subject']['image']='ghcr.io/ptmt/diktat-server@sha256:'+'0'*64
                elif kind=='image_id':approval['subject']['image_id']='sha256:'+'0'*64
                elif kind=='source':approval['subject']['image_source_sha']='d'*40
                elif kind=='unapproved':
                    receipt=json.loads(self.review_receipt.read_text());receipt['verdict']='CHANGES_REQUESTED'
                    self.review_receipt.write_text(json.dumps(receipt))
                elif kind=='self_review':approval['provenance']['process']=approval['provenance']['implementer_process']
                elif kind=='stale_review':
                    receipt=json.loads(self.review_receipt.read_text());receipt['reviewed_sha']='d'*40
                    self.review_receipt.write_text(json.dumps(receipt))
                elif kind=='report':self.review_report.write_text('tampered synthetic report')
                elif kind=='receipt':approval['review_receipt_sha256']='0'*64
                elif kind=='missing_report':self.review_report.unlink()
                elif kind=='consent':
                    consent=json.loads(self.consent.read_text());consent['owner']='different-synthetic-owner'
                    self.consent.write_text(json.dumps(consent))
                elif kind=='ci_run':approval['subject']['ci_run']=1
                elif kind=='ci_attempt':approval['subject']['ci_attempt']=2
                elif kind=='unknown':approval['extra']=True
                elif kind=='missing_digest':approval.pop('review_report_sha256')
                elif kind=='provenance_unknown':approval['provenance']['caller_says_approved']=True
                elif kind=='receipt_unknown':
                    receipt=json.loads(self.review_receipt.read_text());receipt['extra']=True
                    self.review_receipt.write_text(json.dumps(receipt))
                elif kind=='user_false':
                    user=json.loads(self.user_consent.read_text());user['explicit_activation_consent']=False
                    self.user_consent.write_text(json.dumps(user))
                    approval['user_consent_sha256']=hashlib.sha256(self.user_consent.read_bytes()).hexdigest()
                elif kind=='whitespace_hash':approval['review_report_sha256']+=' '
                elif kind=='whitespace_identity':approval['provenance']['process']+=' '
                elif kind=='checkout_stale':self.state['pull_request']['head']['sha']='d'*40
                elif kind=='runner_dirty':self.state['bad_runner']=True
                elif kind=='app_change':self.state['changed_paths']='server/main.go'
                elif kind=='protocol':self.state['bad_protocol']=True
                if kind in ('unapproved','stale_review','receipt_unknown'):
                    approval['review_receipt_sha256']=hashlib.sha256(self.review_receipt.read_bytes()).hexdigest()
                self.approval.write_text(json.dumps(approval));self.write_state();self.reject()

    def test_wrong_live_image_oci_defaults_or_environment_before_stop(self):
        for kind in ('id','oci','candidate_id','digest','extra_env','baseline_flag',
                     'baseline_owner','duplicate_env','planned_extra'):
            with self.subTest(kind=kind):
                self.setUp();self.activation();old=self.state['containers'][0]
                if kind=='id':old['Image']='sha256:'+'0'*64
                elif kind=='oci':old['Config']['Labels']['org.opencontainers.image.revision']='d'*40
                elif kind=='candidate_id':self.state['image']['Id']='different'
                elif kind=='digest':self.state['image']['RepoDigests']=[]
                elif kind=='extra_env':self.state['compose']['services']['keinemagie']['environment']['ARBITRARY']='1'
                elif kind=='baseline_flag':old['Config']['Env'].append('PODCAST_CANONICAL_ADMISSIONS=false')
                elif kind=='baseline_owner':old['Config']['Env'].append('PODCAST_CANONICAL_CONSENTED_OWNERS=other')
                elif kind=='duplicate_env':old['Config']['Env'].append('SECRET=DO-NOT-PRINT-KEY')
                else:self.state['planned_extra']=True
                self.write_state();self.reject()

    def test_input_changes_and_absent_layer_appearing_fail_before_stop(self):
        for name in ('consent','approval','artifact','install','layer'):
            with self.subTest(name=name):
                self.setUp();self.activation()
                p=self.deployment/'compose.lifecycle.yml' if name=='layer' else getattr(self,name)
                self.state['race_path']=str(p);self.write_state()
                self.reject()

    def test_fenced_failure_boundaries_retain_barrier_and_recovery(self):
        for flag in ('fail_disconnect','stale_ack','fail_backup','fail_up','bad_health','public_timeout'):
            with self.subTest(flag=flag):
                self.setUp();self.activation();self.state[flag]=True;self.write_state()
                result=self.run_cli('deploy')
                self.assert_fenced_failure(result)
                self.assertTrue((self.deployment/'compose.canonical-recovery.yml').is_file())
                self.assertTrue((self.deployment/'canonical-activation-attempt.json').is_file())
                record=json.loads((self.root/'data/lifecycle/process.json').read_text())
                self.assertIn(record['state'],('running','launch-intent'))
                if flag in ('fail_disconnect','stale_ack'):self.assert_no_term()
                if flag=='fail_backup':self.assertTrue((self.root/'data/lifecycle/maintenance.json').is_file())
                if flag=='fail_up':self.assertEqual(record['state'],'launch-intent')
                self.assertLessEqual(len([x for x in self.log if 'up' in x]),1)

    def test_six_nonempty_stores_unknown_raw_receipts_holds_settings_exact(self):
        import tarfile
        self.activation()
        jobs=b'{"jobs":[{"id":"done","owner":"synthetic-owner-only","state":"completed","raw_segments":[{"text":" raw ","unknown":{"lexeme":1e0}}],"extension":{"keep":true}}],"budgets":{"synthetic-owner-only":{"hold":7,"spent":9}},"future":[null,1.00]}'
        (self.root/'data/podcasts/jobs.json').write_bytes(jobs)
        for name in ('data','cache','key1','key2','key3','key4'):
            (self.root/name/'settings.json').write_bytes(b'{"unknown":{"keep":[1,true,null]},"state":"pending","hold":100,"receipt":"uncertain"}')
            (self.root/name/'settings.json').chmod(0o600)
        from test_runner import m
        metadata={str(p):(p.stat().st_mtime_ns,p.stat().st_mode,p.stat().st_uid,p.stat().st_gid)
                  for v in self.mounts
                  for p in (self.root/('data' if v['Name']=='keinemagie-data' else v['Name'])).rglob('*')
                  if p.is_file() and 'lifecycle' not in p.parts}
        before={v['Name']:m.manifest(self.root/('data' if v['Name']=='keinemagie-data' else v['Name'])) for v in self.mounts}
        result=self.run_cli('deploy');self.assertEqual(result.returncode,0,result.stderr+self.failure())
        after={v['Name']:m.manifest(self.root/('data' if v['Name']=='keinemagie-data' else v['Name'])) for v in self.mounts}
        for path,info in metadata.items():
            p=Path(path);self.assertEqual((p.stat().st_mtime_ns,p.stat().st_mode,p.stat().st_uid,p.stat().st_gid),info)
        for name in before:
            self.assertEqual({k:v for k,v in before[name].items() if not k.startswith('lifecycle/')},
                             {k:v for k,v in after[name].items() if not k.startswith('lifecycle/')})
            archives=list((self.root/'receipts').rglob(name+'.tar'));self.assertEqual(len(archives),1)
            with tarfile.open(archives[0]) as tar:
                member=tar.getmember('./settings.json')
                self.assertEqual(member.mode,0o600)
                self.assertEqual(hashlib.sha256(tar.extractfile(member).read()).hexdigest(),before[name]['settings.json']['sha256'])
        self.assertEqual((self.root/'data/podcasts/jobs.json').read_bytes(),jobs)

    def test_actual_cli_loopback_guard_no_python_harness(self):
        self.activation()
        def check():
            result=self.run_cli('deploy')
            self.assertEqual(result.returncode,0,result.stderr+self.failure())
        self.with_loopback(check)

    def test_offline_input_race_retains_helper_barrier(self):
        for name in ('consent','approval','artifact','install','layer'):
            with self.subTest(name=name):
                self.setUp();self.activation()
                p=self.deployment/'compose.lifecycle.yml' if name=='layer' else getattr(self,name)
                self.state['offline_race_path']=str(p);self.write_state()
                self.assert_fenced_failure(self.run_cli('deploy'))
                self.assertTrue((self.root/'data/lifecycle/maintenance.json').is_file())
                self.assertEqual(len([x for x in self.log if 'up' in x]),0)

    def test_activation_environment_rechecked_before_public_restore(self):
        self.activation();self.state['env_after_probe']=True;self.write_state()
        self.assert_fenced_failure(self.run_cli('deploy'))
        self.assertFalse(any(x[1:3]==['network','connect'] for x in self.log))

    def test_explicit_disabled_baseline_accepts_exact_activation(self):
        self.activation()
        env={'PODCAST_CANONICAL_ADMISSIONS':'0','PODCAST_CANONICAL_CONSENTED_OWNERS':''}
        self.state['compose']['services']['keinemagie']['environment'].update(env)
        old=self.state['containers'][0]
        old['Config']['Env'] = old['Config']['Env'] + [k+'='+v for k,v in env.items()]
        self.write_state()
        result=self.run_cli('deploy');self.assertEqual(result.returncode,0,result.stderr+self.failure())

    def test_absent_publication_never_overwrites_concurrent_layer(self):
        from test_runner import m
        layer=self.root/'layer.yml';layer.write_bytes(b'concurrent configuration')
        with self.assertRaises(FileExistsError):m.atomic(layer,b'activation',exclusive=True)
        self.assertEqual(layer.read_bytes(),b'concurrent configuration')
        self.assertFalse(layer.with_name('layer.yml.new').exists())
