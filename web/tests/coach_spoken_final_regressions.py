"""Mounted production dialogs, real media/IndexedDB and loopback handler in both engines."""
import json,sys,urllib.request,os
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
S=Path('/Users/tinyserve/.hermes/cache/scratch/km003');BASE=json.loads((S/'runtime/ready.json').read_text())['url']
case=sys.argv[1]
with sync_playwright() as p:
 for engine,path in [('chromium','/Users/tinyserve/Library/Caches/ms-playwright/chromium-1255/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing'),('webkit',str(S/'browsers/webkit-2388/pw_run.sh'))]:
  urllib.request.urlopen(BASE+'/__fixture/reset').close()
  b=getattr(p,engine).launch(executable_path=path,**({'args':['--use-fake-device-for-media-stream','--use-file-for-fake-audio-capture='+str(S/'runtime/generated-speech.wav')]} if engine=='chromium' else {}))
  try:
   ctx=b.new_context(**({'permissions':['microphone']} if engine=='chromium' else {}));page=ctx.new_page();page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   if os.environ.get('KM_NEGATIVE_ACTIVE_EXPIRY')=='1':
    def disable_expiry(route):
     response=route.fetch();source=response.text().replace('function live(){','function live(){return true;');route.fulfill(response=response,body=source)
    page.route('**/coach-spoken-view.mjs',disable_expiry)
   page.clock.install();page.goto(BASE+'/#coach');expect(page.locator('.coach-spoken-entry').first).to_be_visible(timeout=15000)
   import ast
   module=ast.parse((Path(__file__).parent/'coach_spoken_acceptance.py').read_text())
   synthetic=next(ast.literal_eval(n.value) for n in module.body if isinstance(n,ast.Assign) and any(isinstance(t,ast.Name) and t.id=='SYNTHETIC' for t in n.targets))
   page.evaluate("window.__webkitSynthetic="+str(engine=='webkit').lower());page.evaluate(synthetic)
   if case=='constructor':page.evaluate("()=>{window.MediaRecorder=class {static isTypeSupported(){return true;}constructor(){throw new Error('fixture constructor failure')}}}")
   page.locator('.coach-spoken-entry').first.click();d=page.get_by_role('dialog');expect(d.get_by_role('button',name='Record',exact=True)).to_be_enabled(timeout=10000)
   d.get_by_role('button',name='Record',exact=True).click()
   if case=='constructor':
    expect(d.get_by_role('status')).to_contain_text('Could not complete',timeout=5000)
    assert page.evaluate('__captureTracks.every(t=>t.readyState==="ended")');print(engine,case,'PASS',flush=True);continue
   expect(d.get_by_role('button',name='Stop recording',exact=True)).to_be_visible(timeout=10000);page.wait_for_timeout(600);d.get_by_role('button',name='Stop recording',exact=True).click();expect(d.locator('audio')).to_be_visible(timeout=10000)
   d.get_by_role('button',name='Transcribe',exact=True).click();expect(d.locator('textarea')).to_have_value('Ich warte auf den Bus.',timeout=15000)
   d.get_by_role('button',name='Close',exact=True).click()
   # Remove just the recording envelope, preserving the server's completed record.
   if case!='expiry-audio':page.evaluate('''async()=>{const {spokenDraftStore}=await import('/coach-spoken.mjs');const db=await new Promise(r=>{const q=indexedDB.open('keinemagie-spoken-v1',1);q.onsuccess=()=>r(q.result)});const keys=await new Promise(r=>{const q=db.transaction('drafts').objectStore('drafts').getAllKeys();q.onsuccess=()=>r(q.result)});const store=spokenDraftStore();for(const k of keys)if(JSON.parse(k).length===2)await store.remove(k);db.close();}''')
   if case.startswith('expiry'):
    turn_id=page.locator('.coach-spoken-entry').last.get_attribute('data-spoken-turn')
    page.evaluate('''async id=>{const {mountSpokenAnswer}=await import('/coach-spoken-view.mjs');const {createAPI}=await import('/core.mjs');const api=createAPI();const session=await api.request('/v1/web/session');const host=document.createElement('div');host.id='expiry-mount';document.body.append(host);window.expiryMount=mountSpokenAnswer({host,api,locale:()=> 'en',onApply:()=>true,onCreated:async()=>{},unauthorized:()=>{}});expiryMount.identity(session);await expiryMount.open({id,kind:'spoken_answer'});}''',turn_id)
    d=page.locator('#expiry-mount dialog')
   else:page.locator('.coach-spoken-entry').last.click()
   expect(d.locator('textarea')).to_have_value('Ich warte auf den Bus.',timeout=10000);expect(d.locator('audio')).not_to_be_visible() if case!='expiry-audio' else expect(d.locator('audio')).to_be_visible()
   if case.startswith('expiry'):
    if case=='expiry-audio':
     d.locator('audio').evaluate('(a)=>a.play()');assert not d.locator('audio').evaluate('(a)=>a.paused')
    page.clock.fast_forward(86401000)
    expect(d.locator('textarea')).not_to_be_visible(timeout=5000)
    assert d.locator('textarea').input_value()==''
    assert 'Ich warte auf den Bus.' not in d.text_content()
    assert d.locator('audio').evaluate('(a)=>a.paused && !a.getAttribute("src")')
    page.clock.fast_forward(60000);assert d.locator('textarea').input_value()==''
   else:
    d.locator('textarea').fill('Edit without audio');page.wait_for_timeout(200);d.get_by_role('button',name='Close',exact=True).click();page.reload();expect(page.locator('.coach-spoken-entry').last).to_be_visible(timeout=10000);page.locator('.coach-spoken-entry').last.click();expect(d.locator('textarea')).to_have_value('Edit without audio',timeout=10000)
    d.get_by_role('button',name='Apply to answer draft',exact=True).click();expect(d).not_to_be_visible(timeout=10000)
    page.locator('.coach-answer-editor input').last.fill('');page.locator('.coach-spoken-entry').last.click();expect(d.locator('textarea')).to_have_value('Edit without audio',timeout=10000);d.get_by_role('button',name='Apply to answer draft',exact=True).click();expect(d).not_to_be_visible(timeout=10000)
   print(engine,case,'PASS',flush=True)
  finally:b.close()
