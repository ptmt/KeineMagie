"""Each engine gets a disposable Go fixture; production rate/admission caps remain intact."""
import json,os,ssl,subprocess,sys,time,urllib.request
from pathlib import Path
root=Path(__file__).resolve().parents[2]
out=Path(os.environ['EVIDENCE_DIR']).resolve();out.mkdir(parents=True,exist_ok=True)
(out/'browser-results.json').unlink(missing_ok=True)
results=[]
for engine,phase in [(engine,phase) for engine in ['chromium','webkit'] for phase in ['functional','matrix']]:
 ready=out/('browser-ready-'+engine+'.json');ready.unlink(missing_ok=True)
 env={**os.environ,'CANONICAL_BROWSER_READY':str(ready),'CANONICAL_BROWSER_ENGINE':engine,'CANONICAL_BROWSER_MATRIX':'1' if phase=='matrix' else '0','GOCACHE':os.environ.get('GOCACHE',str(out/'go-cache')),'TMPDIR':str(out)}
 result=out/('browser-results-'+engine+('-matrix' if phase=='matrix' else '')+'.json');result.unlink(missing_ok=True)
 with (out/('browser-go-'+engine+'-'+phase+'.log')).open('w') as log:
  fixture=subprocess.Popen(['go','test','-count=1','-run','^TestCanonicalTranscriptBrowserFixture$','-v','.'],cwd=root/'server',env=env,stdout=log,stderr=subprocess.STDOUT)
  try:
   deadline=time.monotonic()+90
   while not ready.exists():
    if fixture.poll() is not None:raise RuntimeError('Go fixture failed; see browser-go-'+engine+'.log')
    if time.monotonic()>deadline:raise RuntimeError('Go fixture readiness timeout')
    time.sleep(.1)
   subprocess.run([sys.executable,str(root/'web/tests/canonical_transcript_browser.py')],cwd=root,env=env,check=True)
  finally:
   if ready.exists() and fixture.poll() is None:
    info=json.loads(ready.read_text())
    try:urllib.request.urlopen(info['url']+'/__fixture/stop',context=ssl._create_unverified_context(),timeout=5).read()
    except OSError:pass
   try:code=fixture.wait(timeout=10)
   except subprocess.TimeoutExpired:fixture.terminate();fixture.wait(timeout=10);raise
   ready.unlink(missing_ok=True)
  if code:raise RuntimeError('Go fixture assertions failed; see browser-go-'+engine+'.log')
 results.extend(json.loads(result.read_text()))
(out/'browser-results.json').write_text(json.dumps(results,indent=2))
