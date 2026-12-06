import sys, tempfile, subprocess, unittest
from pathlib import Path
from unittest.mock import patch
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
import keinemagie_autodeploy as a

class FollowupTests(unittest.TestCase):
 def test_missing_object_is_retry_not_false(self):
  with tempfile.TemporaryDirectory() as d:
   subprocess.run(['git','init','-q',d],check=True)
   with self.assertRaises(a.Retry): a.Verifier(d,1).ancestor('a'*40,'b'*40)
 def test_busy_rearms_forever_with_bounded_delay(self):
  with tempfile.TemporaryDirectory() as d:
   q=a.Queue(Path(d)/'q','a'*40); self.addCleanup(q.db.close)
   q.enqueue('x','x',{'id':1,'run_attempt':1,'head_sha':'b'*40})
   w=a.Worker(q,None,None)
   for n in range(30):
    w.defer(q.jobs()[0],100)
    job=q.jobs()[0]; self.assertEqual(job['state'],'pending'); self.assertLessEqual(job['due'],400)
 def test_fixed_origin_mirror_required(self):
  with tempfile.TemporaryDirectory() as d:
   subprocess.run(['git','init','-q',d],check=True)
   with self.assertRaises(ValueError): a.SourceMirror(d).refresh(['a'*40])
 def test_compatibility_only_web_static(self):
  with tempfile.TemporaryDirectory() as d:
   p=Path(d); run=lambda *x: subprocess.check_output(['git','-C',d,*x]).decode().strip()
   run('init','-q');run('config','user.email','x@y');run('config','user.name','X')
   (p/'server').mkdir();(p/'web').mkdir();(p/'server/main.go').write_text('server');(p/'web/a').write_text('old')
   run('add','.');run('commit','-qm','base');base=run('rev-parse','HEAD')
   (p/'web/a').write_text('new');run('commit','-qam','web');new=run('rev-parse','HEAD')
   a.compatible(d,base,new)
   (p/'server/main.go').write_text('migration');run('commit','-qam','server')
   with self.assertRaises(ValueError):a.compatible(d,base,run('rev-parse','HEAD'))
 def test_http_adapter_is_loopback_and_bounded(self):
  self.assertEqual(a.HTTPServer.address_family,2)
  self.assertEqual(a.HTTPHandler.timeout,5)
  self.assertLessEqual(a.HTTPServer.request_queue_size,16)

class AcceptanceTests(unittest.TestCase):
 def test_no_evidence_on_failed_fixture(self):
  import keinemagie_acceptance as ac
  with tempfile.TemporaryDirectory() as d:
   receipt={'source_sha':'a'*40,'image':'ghcr.io/ptmt/diktat-server@sha256:'+'b'*64}
   with patch.object(ac,'run_fixture',side_effect=RuntimeError('fixture failure')), patch.object(ac,'docker',side_effect=lambda *args: __import__('json').dumps([{'Architecture':'arm64','RepoDigests':[receipt['image']],'Config':{'Labels':{'org.opencontainers.image.revision':receipt['source_sha'],'org.opencontainers.image.source':'https://github.com/ptmt/KeineMagie'}}}]).encode() if args[:2]==('image','inspect') else b''):
    with self.assertRaises(RuntimeError):ac.accept(receipt,Path(d),'python@sha256:'+'c'*64)
   self.assertEqual(list(Path(d).rglob('evidence.json')),[])
 def test_fixture_reports_must_prove_all_conditions(self):
  import keinemagie_acceptance as ac
  with self.assertRaises(ValueError):ac.validate_reports({}, {})
  drain={'restart_refused':True,'ack_generation_matched':True,'ack_absent_while_http_and_worker_active':True,
    'ack_absent_after_http_while_worker_active':True,'graceful_exit':0,'terminal_synthetic_job_preserved':True,'tts_status':200}
  handoff={k:True for k in ac.HANDOFF_FLAGS}
  ac.validate_reports(drain,handoff)
  handoff['ambiguous_receipts_held_byte_identical']=1
  with self.assertRaises(ValueError):ac.validate_reports(drain,handoff)

class GenerationTests(unittest.TestCase):
 def test_runner_forwards_live_generation_under_lifecycle_lock(self):
  import keinemagie_lifecycle as lifecycle
  args=lifecycle.parser().parse_args(['deploy','--sha','a'*40,'--image','x','--ci-run','1',
   '--source','/tmp/source','--receipts','/tmp/receipts','--guard-installation','/tmp/g',
   '--artifact-evidence','/tmp/e','--guard-url','http://127.0.0.1/status',
   '--allowed-ancestor','b'*40,'--expected-revision','c'*40,'--expected-generation','live'])
  self.assertEqual(args.expected_generation,'live')

class LiveBaselineTests(unittest.TestCase):
 def test_manual_newer_live_release_prevents_queued_downgrade(self):
  import test_autodeploy as fixture
  f=fixture.WorkerTests();f.setUp()
  try:
   f.setup_worker();queued=f.main
   f.deliver(fixture.event(sha=queued));f.advance('OTHER.md')
   runner=a.Runner({});runner.live=lambda:{'sha':f.main,'generation':'manual-new'}
   runner.prepare=__import__('unittest.mock',fromlist=['Mock']).Mock()
   with patch.object(a.SourceMirror,'refresh'):
    a.Worker(f.q,f.verifier,runner).tick(now=1)
   runner.prepare.assert_not_called()
   self.assertEqual(f.q.jobs()[0]['state'],'skipped')
   row=f.q.db.execute('SELECT sha,generation FROM checkpoint').fetchone()
   self.assertEqual(tuple(row),(f.main,'manual-new'))
  finally:f.doCleanups()
 def test_unseen_source_retry_does_not_skip_job(self):
  import test_autodeploy as fixture
  f=fixture.WorkerTests();f.setUp()
  try:
   f.setup_worker();f.deliver(fixture.event(sha='f'*40))
   f.worker.tick(now=1)
   self.assertEqual(f.q.jobs()[0]['state'],'pending')
   self.assertGreater(f.q.jobs()[0]['due'],1)
  finally:f.doCleanups()

class SnapshotTests(unittest.TestCase):
 def test_materializes_exact_commit_without_filters_or_dirty_worktree(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);repo=root/'repo';repo.mkdir()
   run=lambda *x:subprocess.check_output(['git','-C',str(repo),*x]).decode().strip()
   run('init','-q');run('config','user.email','x@y');run('config','user.name','X')
   (repo/'file').write_text('committed');run('add','.');run('commit','-qm','base');sha=run('rev-parse','HEAD')
   (repo/'file').write_text('dirty owner bytes')
   mirror=root/'mirror.git';subprocess.run(['git','clone','-q','--bare',str(repo),str(mirror)],check=True)
   snapshot=a.SourceMirror(mirror).snapshot(sha,root/'snapshots')
   self.assertEqual((snapshot/'file').read_text(),'committed')
   self.assertEqual((repo/'file').read_text(),'dirty owner bytes')
 def test_live_record_read_works_without_container_cat_binary(self):
  import io,json,tarfile
  data=b'{"version":1,"state":"running","generation":"live"}'
  archive=io.BytesIO()
  with tarfile.open(fileobj=archive,mode='w') as t:
   info=tarfile.TarInfo('process.json');info.size=len(data);t.addfile(info,io.BytesIO(data))
  calls=[]
  def command(argv,**kw):
   calls.append(argv)
   if argv[1]=='inspect':return json.dumps([{'Id':'owned','State':{'Running':True},'Config':{'Labels':{'org.opencontainers.image.revision':'a'*40}}}]).encode()
   if argv[1]=='cp':return archive.getvalue()
   raise AssertionError('Do not depend on a shell/cat in distroless image')
  with patch.object(a,'command',side_effect=command):
   self.assertEqual(a.Runner({})._live()['generation'],'live')
  self.assertTrue(any(x[1]=='cp' for x in calls))

class MirrorRefreshTests(unittest.TestCase):
 def test_future_sha_is_fetched_from_only_fixed_origin(self):
  mirror=a.SourceMirror('/private/tmp/owned.git');sha='a'*40;seen=[];missing=[True]
  def git(*args):
   seen.append(args)
   if args==('rev-parse','--is-bare-repository'):return b'true\n'
   if args[:2]==('config','--get'):return a.ORIGIN.encode()
   if args[:2]==('cat-file','-e') and missing[0]:missing[0]=False;raise a.Retry('unseen')
   return b''
  with patch.object(mirror,'git',side_effect=git):mirror.refresh([sha])
  fetches=[args for args in seen if args[0]=='fetch']
  self.assertEqual(len(fetches),2)
  self.assertTrue(all(args[3]==a.ORIGIN for args in fetches))
  self.assertEqual(fetches[-1][-1],sha)

class HTTPTransportTests(unittest.TestCase):
 def test_real_bounded_http_parser_delivers_signed_body_and_rejects_ambiguity(self):
  import threading,http.client,json,hmac,hashlib,uuid
  import test_autodeploy as fixture
  with tempfile.TemporaryDirectory() as d:
   db=Path(d)/'q'
   def application(env,start):
    q=a.Queue(db,'0'*40)
    try:return a.Receiver(q,b'fixture-secret',123)(env,start)
    finally:q.db.close()
   with patch.object(a,'application',side_effect=application):
    server=a.HTTPServer(('127.0.0.1',0),a.HTTPHandler)
    thread=threading.Thread(target=server.serve_forever,daemon=True);thread.start()
    try:
     body=json.dumps(fixture.event()).encode()
     headers={'X-GitHub-Delivery':str(uuid.uuid4()),'X-GitHub-Event':'workflow_run',
       'X-Hub-Signature-256':'sha256='+hmac.new(b'fixture-secret',body,hashlib.sha256).hexdigest()}
     client=http.client.HTTPConnection(*server.server_address,timeout=3)
     client.request('POST',a.HOOK_PATH,body,headers)
     response=client.getresponse();self.assertEqual(response.status,202);response.read();client.close()
     client=http.client.HTTPConnection(*server.server_address,timeout=3)
     client.putrequest('POST',a.HOOK_PATH);client.putheader('Content-Length','1');client.putheader('Content-Length','2');client.endheaders()
     response=client.getresponse();self.assertEqual(response.status,400);response.read();client.close()
     q=a.Queue(db,'0'*40);self.assertEqual(len(q.jobs()),1);q.db.close()
    finally:server.shutdown();server.server_close();thread.join(timeout=3)

class SafeArchiveTests(unittest.TestCase):
 def test_case_alias_git_metadata_is_rejected_before_write(self):
  # A Linux tree can contain .GIT even when the host filesystem aliases .git.
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);mirror=a.SourceMirror(root/'mirror')
   entry=b'100644 blob '+b'a'*40+b'\t.GIT/config\0'
   with patch.object(a,'command',return_value=b''),patch.object(mirror,'git',return_value=entry):
    with self.assertRaises(ValueError):mirror.snapshot('b'*40,root/'snapshots')

class BusyLiveReadTests(unittest.TestCase):
 def test_manual_lifecycle_busy_defers_live_read(self):
  import fcntl,keinemagie_lifecycle as lifecycle
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);lockpath=root/'lifecycle.lock';lockpath.touch()
   with patch.object(lifecycle,'ROOT',root),patch.object(a,'command',side_effect=AssertionError('busy must not inspect transitioning backend')):
    with lockpath.open('r+b') as lock:
     fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
     with self.assertRaises(a.Retry):a.Runner({}).live()
