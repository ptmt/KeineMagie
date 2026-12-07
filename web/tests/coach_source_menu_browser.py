"""Source disclosure bounds, keyboard, exact URL/request and typography matrix."""
from episode_fixture import Handler
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
import json,os
OUT=Path(os.environ['EVIDENCE_DIR']);OUT.mkdir(parents=True,exist_ok=True)
D={};LEDGER=[]
class Chat(Handler):
 def do_GET(self):
  LEDGER.append(['GET',self.path])
  if self.path=='/v1/learning/coach':return self.reply(D)
  return super().do_GET()
 def do_POST(self):
  body=json.loads(self.rfile.read(int(self.headers.get('Content-Length',0))) or '{}');LEDGER.append(['POST',self.path,body]);return self.reply(D)
server=ThreadingHTTPServer(('127.0.0.1',0),Chat);Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}';results=[]
FAMILIES=[('translation:Exact_A',None,'/?translation=Exact_A#translator'),('dictation:Exact_B',None,'/?dictation=Exact_B#dictation'),('vocabulary:Exact_C',{'job_id':'Exact_Job','segment_id':8},'/?section=vocabulary&segment=8#podcasts/job/Exact_Job'),('passage:Exact_Job:7',None,'/?section=transcript&segment=7#podcasts/job/Exact_Job')]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch();page=browser.new_page(viewport={'width':390,'height':844});errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
   page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   for source,context,href in FAMILIES:
    D.update(turns=[{'id':'one','text':'More','kind':'cloze','state':'completed','source_id':source,'source':context,'source_reveals':1,'prompt':'Ein etwas längeres synthetisches Zitat über den Wettbewerb und das gemeinsame Lernen.','quote':'Exact source quote','language':'de','at':'2026-12-07T10:00:00Z','answer_reveals':1,'attempt':{'id':'attempt','answer':'Wettbewerb','outcome':'correct','assessment_state':'completed'}}],observations=[],actions=[])
    page.goto(origin+'/#coach');page.locator('.coach-answer').wait_for();page.wait_for_timeout(100)
    for lang in ['en','de','ru','es','fr']:
     page.locator('#interface-language-header').select_option(lang)
     for width in [320,1280]:
      page.set_viewport_size({'width':width,'height':844})
      for theme in ['light','dark']:
       page.emulate_media(color_scheme=theme);page.wait_for_timeout(30)
       menu=page.locator('.coach-source');toggle=menu.locator('summary');link=menu.locator('[data-coach-source]')
       if menu.evaluate('(e)=>e.open'):toggle.click()
       expect(link).to_be_hidden();before=len(LEDGER)
       toggle.focus();page.keyboard.press('Enter');expect(link).to_be_visible()
       assert link.get_attribute('href')==href
       assert len(LEDGER)==before,'opening source menu cannot retrieve source or POST'
       for item in [toggle,link]:
        assert item.evaluate('''e=>{const r=e.getBoundingClientRect(),at=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);return r.width>=44&&r.height>=44&&r.x>=0&&r.right<=innerWidth&&r.y>=0&&r.bottom<=innerHeight&&(at===e||e.contains(at));}'''),'44px visible clickable source action'
       assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),(engine,lang,width,theme,page.evaluate('document.documentElement.scrollWidth'))
       font=page.evaluate("()=>{const f=s=>{const c=getComputedStyle(document.querySelector(s));return[c.fontFamily,c.fontSize]};return {answer:f('.coach-answer'),user:f('.coach-user:not(.coach-answer)'),exercise:f('.coach-prompt'),border:getComputedStyle(document.querySelector('.coach-prompt')).borderInlineStartWidth}}")
       assert font['answer']==font['user'] and font['exercise'][0]!=font['answer'][0] and font['border']=='2px',font
       assert page.locator('.coach-user:not(.coach-answer)').inner_text()=='More'
       case={'engine':engine,'source':source,'locale':lang,'width':width,'theme':theme,'fonts':font};results.append(case)
       if lang in ['en','ru'] and source.startswith('translation:'):page.screenshot(path=str(OUT/f'{engine}-{lang}-{width}-{theme}.png'),full_page=True)
       page.keyboard.press('Escape');expect(toggle).to_be_focused();expect(link).to_be_hidden()
       toggle.click();page.locator('#coach h1').click();expect(link).to_be_hidden()
    # Browser navigation action sends the exact document GET once. Server-side
    # source provenance/navigation is separately checked by coach_balanced_browser.
    page.set_viewport_size({'width':1280,'height':844});menu.locator('summary').click();seen=[]
    def destination(r):
     seen.append(r.request.url);r.fulfill(content_type='text/html',body='<p id="destination">Synthetic original</p>')
    target=origin+href.split('#')[0];page.route(target,destination)
    menu.locator('[data-coach-source]').click();page.locator('#destination').wait_for();assert len(seen)==1 and seen[0].split('#')[0]==target,seen
    page.unroute(target,destination)
   assert not errors,errors
   browser.close()
 (OUT/'results.json').write_text(json.dumps({'cases':results,'ledger':LEDGER},ensure_ascii=False,indent=2));print(json.dumps({'passed':len(results),'engines':['chromium','webkit'],'sourceFamilies':4,'explicitSourceGETs':8,'errors':[]}))
finally:server.shutdown()
