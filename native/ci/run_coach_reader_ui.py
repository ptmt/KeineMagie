"""One exclusive Release simulator cell with real synthetic Go handlers.

Example: python3 native/ci/run_coach_reader_ui.py --device se --theme light --label se-light
Artifacts live in evidence/native-coach-reader; run only from an isolated scratch checkout.
"""
import argparse, hashlib, json, os, signal, socket, subprocess, time, urllib.request
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
OUT=ROOT/'evidence/native-coach-reader'
DEVICES={'iphone':'93E1113F-6736-4CCB-827D-0E2F1C3876EA','se':'56A70197-59DE-4410-9E76-25272244E9C8'}
p=argparse.ArgumentParser();p.add_argument('--device',choices=DEVICES,required=True);p.add_argument('--theme',choices=['light','dark'],default='light');p.add_argument('--label',required=True);p.add_argument('--test',action='append');p.add_argument('--wire',action='store_true');a=p.parse_args()
cell=OUT/a.label;cell.mkdir(parents=True,exist_ok=False)
uid=DEVICES[a.device]
with socket.socket() as probe:
    probe.settimeout(.3)
    if probe.connect_ex(('127.0.0.1',18881)) == 0:
        raise SystemExit('Canonical fixture port is occupied; refusing to use or stop another fixture')
def run(*args,**kw): return subprocess.run(args,check=True,text=True,**kw)
def get(url): return urllib.request.urlopen(url,timeout=10).read()
state=json.loads(subprocess.check_output(['xcrun','simctl','list','devices','--json']))
other=[d for group in state['devices'].values() for d in group if d['state']=='Booted' and d['udid']!=uid]
if other: raise SystemExit('Another device is booted; refusing concurrent use')
device=next(d for group in state['devices'].values() for d in group if d['udid']==uid)
if device['state']=='Shutdown':run('xcrun','simctl','boot',uid)
run('xcrun','simctl','bootstatus',uid,'-b',stdout=subprocess.DEVNULL)
previous=subprocess.check_output(['xcrun','simctl','ui',uid,'appearance'],text=True).strip()
manifest={str(f.relative_to(ROOT)):hashlib.sha256(f.read_bytes()).hexdigest() for folder in ['native/App','native/Core/Sources','native/UITests','native/ci'] for f in (ROOT/folder).rglob('*') if f.is_file() and '__pycache__' not in str(f)}
(cell/'source.json').write_text(json.dumps(manifest,indent=2))
run('df','-h',str(ROOT),stdout=(cell/'disk.txt').open('w'))
env=dict(os.environ,TMPDIR=str(OUT/'tmp'))
servers=[]
try:
    overlay=cell/'overlay.json';overlay.write_text(json.dumps({'Replace':{str(ROOT/'server/native_canonical_wire_fixture_test.go'):str(ROOT/'native/ci/canonical_wire_fixture_test.go')}}))
    canonical=subprocess.Popen(['go','test','-overlay',str(overlay),'-run','^TestNativeCanonicalWireFixture$','-count=1','-timeout','90m','-v','.'],cwd=ROOT/'server',env=dict(env,KM_CANONICAL_WIRE_DIR=str(cell),KM_CANONICAL_UI_FIXTURE='1'),stdout=(cell/'canonical.log').open('w'),stderr=subprocess.STDOUT,start_new_session=True)
    servers.append((canonical,None))
    ready=OUT/'balanced-ready.json';ready.unlink(missing_ok=True)
    balanced=subprocess.Popen(['go','test','-run','^TestCoachBalancedBrowserFixture$','-count=1','-timeout','90m','-v','.'],cwd=ROOT/'server',env=dict(env,KM_BALANCED_BROWSER_FIXTURE=str(ready),KM_BALANCED_NATIVE_FIXTURE='1',KM_BALANCED_LEDGER=str(OUT/'balanced-ledger.json')),stdout=(cell/'balanced.log').open('w'),stderr=subprocess.STDOUT,start_new_session=True)
    servers.append((balanced, None))
    for _ in range(600):
        if ready.exists() and 'CANONICAL_UI_READY' in (cell/'canonical.log').read_text():break
        if canonical.poll() is not None or balanced.poll() is not None:raise RuntimeError('Fixture startup failed; inspect cell logs')
        time.sleep(.1)
    else:raise RuntimeError('Fixture readiness timeout')
    servers[0]=(canonical,'http://127.0.0.1:18881/_fixture/stop')
    base=json.loads(ready.read_text())['url'];servers[-1]=(balanced,base+'/__fixture/stop')
    get('http://127.0.0.1:18881/_fixture/long-canonical')
    published=json.loads(get('http://127.0.0.1:18881/_fixture/state'))
    if not published.get('source_version'):raise RuntimeError('Canonical fixture did not publish its source version')
    (cell/'canonical-preflight.json').write_text(json.dumps({'source_version':published['source_version']},indent=2))
    get('http://127.0.0.1:18881/_fixture/canonical')
    if a.wire:
        with (cell/'canonical-swift-wire.log').open('w') as log:
            run('swift','test','--jobs','2','--package-path',str(ROOT/'native/Core'),'--filter','CanonicalTranscriptTests',
                env=dict(env,KM_CANONICAL_WIRE_DIR=str(cell),KM_CANONICAL_LIVE_URL='http://127.0.0.1:18881'),stdout=log,stderr=subprocess.STDOUT)
    run('xcrun','simctl','ui',uid,'appearance',a.theme)
    tests=a.test or ['CoachReaderParityUITests','CoachBalancedSourceUITests','CanonicalTranscriptUITests',
        'NativeEpisodeReviewUITests/testReadyKeepsSearchSelectionAcrossSectionsBackAndTabs',
        'NativeEpisodeReviewUITests/testFreeScrollSurvivesNativeSwipeBack',
        'NativeEpisodeReviewUITests/testRepeatedCitationOverridesFreeScroll',
        'CoachStableChatUITests/testSubmittedAnswerPendingAndResultStaySeparate',
        'PodcastUITests/testTimelineSearchSummaryCitationAndProfile',
        'CoachUITests/testSourceControlAppearsAfterDisclosure',
        'CoachUITests/testAccessibilityReadingOrderAndLabels',
        'CoachPresentationUITests/testHistoryBottomEarlierAndOwnSend']
    cmd=['xcodebuild','-quiet','-project',str(ROOT/'native/KeineMagie.xcodeproj'),'-scheme','KeineMagie','-configuration','Release','-sdk','iphonesimulator27.2','-destination','platform=iOS Simulator,id='+uid,'-parallel-testing-enabled','NO','-maximum-concurrent-test-simulator-destinations','1','-derivedDataPath',str(OUT/'DerivedData'),'-resultBundlePath',str(OUT/(a.label+'.xcresult'))]
    cmd+=['-only-testing:KeineMagieUITests/'+t for t in tests]
    cmd+=['CODE_SIGN_IDENTITY=-','CODE_SIGNING_ALLOWED=YES','test']
    (cell/'command.json').write_text(json.dumps(cmd,indent=2))
    with (cell/'xcode.log').open('w') as log:status=subprocess.run(cmd,cwd=ROOT,env=env,stdout=log,stderr=subprocess.STDOUT).returncode
    (cell/'exit.json').write_text(json.dumps({'xcode':status}))
    if status:raise SystemExit(status)
finally:
    for proc,url in reversed(servers):
        try:
            if url:get(url)
            elif proc.poll() is None:os.killpg(proc.pid,signal.SIGTERM)
        except Exception as e:print('Fixture stop:',e)
        try:proc.wait(timeout=20)
        except subprocess.TimeoutExpired:os.killpg(proc.pid,signal.SIGTERM);proc.wait(timeout=10)
    if (OUT/'balanced-ledger.json').exists():(cell/'balanced-ledger.json').write_bytes((OUT/'balanced-ledger.json').read_bytes())
    run('xcrun','simctl','ui',uid,'appearance',previous)
    run('xcrun','simctl','shutdown',uid)
