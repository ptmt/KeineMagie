"""Exact-byte IndexedDB recording roundtrip in both engines, including WebKit."""
import json, os
from pathlib import Path
from playwright.sync_api import sync_playwright
S=Path('/Users/tinyserve/.hermes/cache/scratch/km003');base=json.loads((S/'runtime/ready.json').read_text())['url']
results=[]
with sync_playwright() as p:
 for engine,path in [('chromium','/Users/tinyserve/Library/Caches/ms-playwright/chromium-1255/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing'),('webkit',str(S/'browsers/webkit-2388/pw_run.sh'))]:
  browser=getattr(p,engine).launch(executable_path=path)
  try:
   page=browser.new_page()
   if os.environ.get('KM_NEGATIVE_BLOB')=='1':
    def old_blob(route):
     response=route.fetch();source=response.text();source=source.replace('if(value?.audio instanceof Blob){const {audio,...rest}=value;value={...rest,audioBytes:await audio.arrayBuffer(),audioType:audio.type};}','');route.fulfill(response=response,body=source)
    page.route('**/coach-spoken.mjs',old_blob)
   page.goto(base)
   result=page.evaluate('''async()=>{try{
    const {spokenDraftStore}=await import('/coach-spoken.mjs');const s=spokenDraftStore(),bytes=new Uint8Array([0,255,128,1,7,11]);const expiresAt=Date.now()+60000;
    await s.save('recording',{audio:new Blob([bytes],{type:'audio/mp4'}),result:{transcript:'original',preview:'edited',revision:2},expiresAt});
    const d=await s.load('recording');const restored=Array.from(new Uint8Array(await d.audio.arrayBuffer()));
    await s.save('recording',{...d,expiresAt:expiresAt+60000});const fixed=(await s.load('recording')).expiresAt===expiresAt;
    await s.remove('recording');return {bytes:restored,mime:d.audio.type,transcript:d.result.transcript,preview:d.result.preview,fixed,deleted:!(await s.load('recording'))};
   }catch(e){return {error:String(e)};}}''')
   assert result=={'bytes':[0,255,128,1,7,11],'mime':'audio/mp4','transcript':'original','preview':'edited','fixed':True,'deleted':True},(engine,result)
   results.append({'engine':engine,**result})
  finally:browser.close()
print(json.dumps(results))
