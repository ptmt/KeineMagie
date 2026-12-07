"""Coach baseline/RED/GREEN with actual module graph and synthetic ledger."""
from episode_fixture import Handler, STATE
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
import json,os
from datetime import datetime,timezone
OUT=Path(os.environ['EVIDENCE_DIR']);OUT.mkdir(parents=True,exist_ok=True)
MODE=os.environ.get('MODE','verify');CALLS=[]
D={'turns':[{'id':'exercise','kind':'cloze','state':'completed','text':'More','prompt':'Der ___ ist spannend.','source_id':'translation:Synthetic_A','source_reveals':1,'quote':'Der Wettbewerb ist spannend.','at':'2026-12-07T10:00:00Z','answer_reveals':1,'attempt':{'id':'attempt','answer':'Wettbewerb','outcome':'correct','assessment_state':'completed'}}],'observations':[],'actions':[]}
class Chat(Handler):
 def do_GET(self):
  CALLS.append(['GET',self.path])
  if self.path=='/v1/learning/coach':return self.reply(D)
  return super().do_GET()
 def do_POST(self):
  b=json.loads(self.rfile.read(int(self.headers.get('Content-Length',0))) or '{}');CALLS.append(['POST',self.path,b])
  return self.reply(D)
server=ThreadingHTTPServer(('127.0.0.1',0),Chat);Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch();page=browser.new_page(viewport={'width':1024,'height':900});held=[];errors=[]
   page.on('pageerror',lambda e:errors.append(str(e)))
   page.add_init_script('''localStorage.setItem('keinemagie:interface-language:v1','ru');window.trace=[];
    new MutationObserver(()=>{const h=document.querySelector('#coach h1'),c=document.querySelector('.coach-composer');if(h){const r=c.getBoundingClientRect();const v={at:performance.now(),title:h.textContent,styled:[...document.styleSheets].some(s=>s.href?.endsWith('/coach.css')),composer:{x:r.x,y:r.y,w:r.width,h:r.height}};if(!trace.length||JSON.stringify({...v,at:0})!==JSON.stringify({...trace.at(-1),at:0}))trace.push(v);}}).observe(document,{subtree:true,childList:true});''')
   def route(r):
    if r.request.url==origin+'/coach.mjs':held.append(r)
    else:r.continue_()
   page.route('**/*',route);page.goto(origin+'/#coach',wait_until='commit')
   page.locator('#coach h1').wait_for();page.wait_for_timeout(200)
   page.screenshot(path=str(OUT/f'{engine}-before-module.png'))
   before=page.locator('.coach-composer').bounding_box();page.evaluate("window.shellHeader=document.querySelector('.coach-header');window.shellThread=document.querySelector('.coach-messages');window.shellComposer=document.querySelector('.coach-composer')")
   if MODE=='module':expect(page.locator('#coach>.small-button')).to_be_visible(timeout=11000)
   assert held;held.pop().continue_();
   if MODE=='module':page.locator('#coach>.small-button').click()
   page.locator('.coach-answer').wait_for();page.wait_for_timeout(150)
   fonts=page.evaluate('''()=>Object.fromEntries(['.coach-answer','.coach-user:not(.coach-answer)','.coach-prompt'].map(s=>{const e=document.querySelector(s),c=getComputedStyle(e);return[s,{family:c.fontFamily,size:c.fontSize}]}))''')
   trace=page.evaluate('trace');page.screenshot(path=str(OUT/f'{engine}-ready.png'))
   result={'engine':engine,'fonts':fonts,'trace':trace,'before':before,'after':page.locator('.coach-composer').bounding_box(),'calls':CALLS,'errors':errors}
   (OUT/f'{engine}.json').write_text(json.dumps(result,ensure_ascii=False,indent=2));print(json.dumps({'engine':engine,'fonts':fonts,'publicComposer':before,'mountedComposer':result['after'],'titles':[v['title'] for v in trace if v.get('styled')],'posts':len([c for c in CALLS if c[0]=='POST']),'errors':errors},ensure_ascii=False),flush=True)
   if MODE in ['font','verify']:
    assert fonts['.coach-answer']==fonts['.coach-user:not(.coach-answer)'],'answer must match ordinary message sans family AND size'
    assert 'serif' in fonts['.coach-prompt']['family'] and fonts['.coach-prompt']['family']!=fonts['.coach-answer']['family'],'exercise retains serif'
   if MODE in ['startup','verify']:
    assert {v['title'] for v in trace if v['styled'] and v['composer']['h']>0}=={'Тренер'},'catalog names Coach Тренер in Russian, including mounted title'
    assert page.evaluate("shellHeader===document.querySelector('.coach-header')&&shellThread===document.querySelector('.coach-messages')&&shellComposer===document.querySelector('.coach-composer')"),'mount must reuse public shell'
    assert abs(before['y']-result['after']['y'])<=2,'stable public composer geometry'
   if MODE in ['menu','verify']:
    source=page.locator('.coach-source');expect(source.locator('summary')).to_be_visible()
    count=len(CALLS);source.locator('summary').focus();page.keyboard.press('Enter');expect(source.locator('[data-coach-source]')).to_be_visible();assert len(CALLS)==count
    page.keyboard.press('Escape');expect(source.locator('summary')).to_be_focused();assert not source.evaluate('(e)=>e.open')
   assert not errors,errors
   browser.close()
finally:server.shutdown()
