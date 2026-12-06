"""Synthetic native admission transport against actual Go handler; no simulator."""
import json,os,subprocess,time,urllib.request
from pathlib import Path
root=Path(__file__).resolve().parents[1]
out=root/'.build/canonical-integrated/native-wire';out.mkdir(parents=True,exist_ok=True)
ready=out/'ready.json';ready.unlink(missing_ok=True)
env={**os.environ,'KM_INTEGRATED_WIRE_READY':str(ready)}
with (out/'go.log').open('w') as log:
 fixture=subprocess.Popen(['go','test','-count=1','-run','^TestIntegratedNativeCapabilityFixture$','-v','.'],cwd=root/'server',env=env,stdout=log,stderr=subprocess.STDOUT)
 try:
  deadline=time.monotonic()+60
  while not ready.exists():
   if fixture.poll() is not None:raise RuntimeError('Go fixture failed; see go.log')
   if time.monotonic()>deadline:raise RuntimeError('Go fixture readiness timeout')
   time.sleep(.1)
  subprocess.run(['swift','test','--package-path',str(root/'native/Core'),'--filter','IntegratedCapabilityTests'],env=env,check=True)
 finally:
  if ready.exists() and fixture.poll() is None:
   urllib.request.urlopen(json.loads(ready.read_text())['url']+'/__fixture/stop',timeout=5).read()
  fixture.wait(timeout=10)
 if fixture.returncode:raise RuntimeError('Go fixture assertions failed')
