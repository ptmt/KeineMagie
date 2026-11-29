"""Serial Chromium/WebKit acceptance; real recorder/media/TCP, synthetic speech/provider."""
from pathlib import Path
import json,os,urllib.request
from playwright.sync_api import sync_playwright,expect
ROOT=Path(__file__).resolve().parents[2]
OUT=Path('/Users/tinyserve/Projects/KeineMagie-km003-receipts')
SCRATCH=Path('/Users/tinyserve/.hermes/cache/scratch/km003/runtime')
BASE=json.loads((SCRATCH/'ready.json').read_text())['url']
def call(path):
 with urllib.request.urlopen(BASE+path) as r:return json.load(r)
def start(page):
 page.goto(BASE+'/#coach');page.evaluate(SYNTHETIC);expect(page.locator('.coach-spoken-entry').first).to_be_visible(timeout=15000)
 page.locator('.coach-answer-editor input').first.fill('Existing original draft')
 page.locator('.coach-spoken-entry').first.click();d=page.get_by_role('dialog')
 expect(d.get_by_role('button',name='Record',exact=True)).to_be_enabled(timeout=10000)
 return d
SYNTHETIC="""(() => {
 const devices=window.__syntheticDevices=navigator.mediaDevices;
 const original=devices.getUserMedia.bind(devices);
 Object.defineProperty(devices,'getUserMedia',{configurable:true,value:async constraints=>{
  let stream;
  if (window.__webkitSynthetic) {
   const context=new AudioContext();window.__speechContext=context;void context.resume();const response=await fetch('/__fixture/speech.wav');const data=await response.arrayBuffer();const buffer=await context.decodeAudioData(data);
   const player=context.createBufferSource();player.buffer=buffer;player.loop=true;const destination=context.createMediaStreamDestination();player.connect(destination);player.start();stream=destination.stream;window.__speechContext=context;
  } else stream=await original(constraints);
  window.__captureTracks=stream.getTracks();return stream;
 }});
})();"""
results=[]
with sync_playwright() as p:
 for engine in ['chromium','webkit']:
  kwargs={'executable_path':'/Users/tinyserve/Library/Caches/ms-playwright/chromium-1255/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing','args':['--use-fake-device-for-media-stream','--use-file-for-fake-audio-capture='+str(SCRATCH/'generated-speech.wav')]} if engine=='chromium' else {'executable_path':'/Users/tinyserve/.hermes/cache/scratch/km003/browsers/webkit-2388/pw_run.sh'}
  browser=getattr(p,engine).launch(**kwargs)
  try:
   for width,theme in [(390,'light'),(1280,'dark')]:
    call('/__fixture/reset');ctx=browser.new_context(viewport={'width':width,'height':844},color_scheme=theme,**({'permissions':['microphone']} if engine=='chromium' else {}));page=ctx.new_page();errors=[];console_errors=[];page.on('pageerror',lambda e:errors.append(str(e)));page.on('console',lambda m:(console_errors.append(m.text),print('CONSOLE',m.type,m.text,flush=True)) if m.type=='error' else None)
    page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en');"+("window.__webkitSynthetic=true;" if engine=='webkit' else ''))
    d=start(page);label=f'{engine}-{width}-{theme}';page.screenshot(path=str(OUT/(label+'-initial.png')))
    assert page.evaluate('isSecureContext')
    d.get_by_role('button',name='Record',exact=True).click();expect(d.get_by_role('button',name='Stop recording',exact=True)).to_be_visible(timeout=10000);page.wait_for_timeout(1400);d.get_by_role('button',name='Stop recording',exact=True).click();expect(d.locator('audio')).to_be_visible(timeout=10000)
    assert page.evaluate('window.__captureTracks.every(t=>t.readyState==="ended")')
    assert d.locator('audio').evaluate('(a)=>a.paused'),'no autoplay'
    print('Playing',label, d.locator('audio').evaluate('(a)=>({src:a.currentSrc,attr:a.getAttribute("src"),outer:a.outerHTML,error:a.error?.code,message:a.error?.message,ready:a.readyState,webm:a.canPlayType("audio/webm;codecs=opus"),mp4:a.canPlayType("audio/mp4")})'),flush=True);d.locator('audio').evaluate('(a)=>a.play()');d.locator('audio').evaluate('(a)=>new Promise((resolve,reject)=>{if(a.ended){resolve();return;}a.addEventListener("ended",resolve,{once:true});setTimeout(()=>reject(new Error("natural playback did not end")),15000);})')
    d.get_by_role('button',name='Transcribe',exact=True).click();expect(d.locator('textarea')).to_have_value('Ich warte auf den Bus.',timeout=15000)
    assert 'Ich warte auf den Bus.' in d.locator('p').all_text_contents()
    d.locator('textarea').fill('Ich warte hier auf den Bus.');page.wait_for_timeout(100);page.screenshot(path=str(OUT/(label+'-preview.png')))
    d.get_by_role('button',name='Close',exact=True).click();page.reload();expect(page.locator('.coach-spoken-entry').last).to_be_visible(timeout=10000)
    expect(page.locator('.coach-answer-editor input').first).to_have_value('Existing original draft')
    page.locator('.coach-answer-editor input').last.fill('Existing new draft')
    page.locator('.coach-spoken-entry').last.click();d=page.get_by_role('dialog');expect(d.locator('textarea')).to_have_value('Ich warte hier auf den Bus.',timeout=10000)
    d.get_by_role('button',name='Apply to answer draft',exact=True).click();expect(d.get_by_text('Your answer draft already contains text. Copy the preview or keep your draft.',exact=True)).to_be_visible(timeout=10000)
    d.get_by_role('button',name='Close',exact=True).click();expect(page.locator('.coach-answer-editor input').last).to_have_value('Existing new draft');page.locator('.coach-answer-editor input').last.fill('');page.locator('.coach-spoken-entry').last.click();d=page.get_by_role('dialog');expect(d.locator('textarea')).to_have_value('Ich warte hier auf den Bus.',timeout=10000)
    d.get_by_role('button',name='Apply to answer draft',exact=True).click();expect(d).not_to_be_visible(timeout=10000)
    expect(page.locator('.coach-answer-editor input').last).to_have_value('Ich warte hier auf den Bus.')
    assert not page.locator('.coach-assessment').count(),'apply never auto-checks'
    page.reload();expect(page.locator('.coach-answer-editor input').last).to_have_value('Ich warte hier auf den Bus.',timeout=10000)
    # A successful acknowledgment must survive reopening and a second explicit Apply.
    page.locator('.coach-answer-editor input').last.fill('');page.locator('.coach-spoken-entry').last.click();d=page.get_by_role('dialog');expect(d.locator('textarea')).to_have_value('Ich warte hier auf den Bus.',timeout=10000)
    assert 'Ich warte auf den Bus.' in d.locator('p').all_text_contents()
    d.get_by_role('button',name='Apply to answer draft',exact=True).click();expect(d).not_to_be_visible(timeout=10000);expect(page.locator('.coach-answer-editor input').last).to_have_value('Ich warte hier auf den Bus.')
    page.locator('.coach-answer-editor').last.get_by_role('button',name='Check',exact=True).click();expect(page.locator('.coach-assessment strong')).to_have_text('Correct',timeout=15000);expect(page.locator('.coach-assessment')).to_contain_text('Equivalent full sentence.');page.screenshot(path=str(OUT/(label+'-checked.png')))
    assert not errors,errors
    assert all(engine=='webkit' and 'Refused to apply a stylesheet' in message for message in console_errors),console_errors
    results.append({'engine':engine,'width':width,'theme':theme,'capture':'native getUserMedia fake device with generated speech' if engine=='chromium' else 'AudioContext generated speech stream into real MediaRecorder','flow':'capture-stop-natural-playback-upload-edit-reload-protect-existing-apply-reload-clear-reopen-apply-again-completed-explicit-check','page_errors':errors,'console_errors':console_errors});ctx.close()
   # Cancellation after explicit Stop must never reach upstream.
   call('/__fixture/reset');before=call('/__fixture/status')['transcription_calls'];ctx=browser.new_context(viewport={'width':390,'height':844},**({'permissions':['microphone']} if engine=='chromium' else {}));page=ctx.new_page();page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en');"+("window.__webkitSynthetic=true;" if engine=='webkit' else ''));d=start(page);d.get_by_role('button',name='Record',exact=True).click();expect(d.get_by_role('button',name='Stop recording',exact=True)).to_be_visible(timeout=10000);page.wait_for_timeout(400);d.get_by_role('button',name='Stop recording',exact=True).click();expect(d.locator('audio')).to_be_visible();d.get_by_role('button',name='Cancel recording',exact=True).click();expect(d).not_to_be_visible(timeout=10000);assert call('/__fixture/status')['transcription_calls']==before;assert page.evaluate('window.__captureTracks.every(t=>t.readyState==="ended")');ctx.close()
   # Deterministic denied permission boundary. Chromium uses its actual permission controller.
   call('/__fixture/reset');ctx=browser.new_context(viewport={'width':390,'height':844});page=ctx.new_page();page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   if engine=='chromium':ctx.new_cdp_session(page).send('Browser.setPermission',{'permission':{'name':'microphone'},'setting':'denied','origin':BASE})
   else:pass
   d=start(page)
   if engine=='webkit':page.evaluate("Object.defineProperty(navigator.mediaDevices,'getUserMedia',{configurable:true,value:async()=>{throw new DOMException('Synthetic permission denial','NotAllowedError')}})")
   d.get_by_role('button',name='Record',exact=True).click();expect(d.get_by_text('Microphone access was denied. You can type your answer.',exact=True)).to_be_visible(timeout=10000);page.screenshot(path=str(OUT/(engine+'-denied.png')));d.get_by_role('button',name='Close',exact=True).click();expect(page.locator('.coach-answer-editor input').first).to_have_value('Existing original draft');ctx.close()
  finally:browser.close()
(OUT/'browser-acceptance.json').write_text(json.dumps({'synthetic_provider':True,'physical_microphone':False,'matrix':results,'cancel_after_stop':2,'permission_denial':{'chromium':'actual permission controller','webkit':'explicit synthetic denial'}},indent=2))
print('PASS Chromium + WebKit: four full capture/reload/check flows, two cancel-after-stop, two permission-denial flows')
