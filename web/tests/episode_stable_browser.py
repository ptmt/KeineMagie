"""Synthetic navigation-commit timing and public-shell regressions, real assets."""
from episode_fixture import Handler, JOB, PATH, STATE, ROOT
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright
import json, os, time
OUT=Path(os.environ['EVIDENCE_DIR']);OUT.mkdir(parents=True,exist_ok=True)
MODE=os.environ.get('MODE','verify');ENTRY=os.environ.get('ENTRY','deep')
class TimingHandler(Handler):
 def do_GET(self):
  if urlsplit(self.path).path=='/v1/podcasts':return self.reply({'items':[{k:v for k,v in JOB.items() if k not in ['segments','transcript_units']}],'worker_available':True})
  return super().do_GET()
 def reply(self,*args,**kwargs):
  try:return super().reply(*args,**kwargs)
  except (BrokenPipeError,ConnectionResetError):pass
server=ThreadingHTTPServer(('127.0.0.1',0),TimingHandler);Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'
JOB['segments']=JOB['segments'][:1848]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch();page=browser.new_page(viewport={'width':1440,'height':1000})
   page.on('pageerror',lambda e: print('PAGE ERROR',str(e),flush=True))
   page.add_init_script('''window.samples=[];window.requests=[];
    new MutationObserver(()=>{const h=document.querySelector('.episode-heading h2'),s=document.querySelector('.episode-public-shell');
    const v={at:performance.now(),shell:!!s,header:!!h,title:h?.textContent,tabs:document.querySelectorAll('.episode-reader [role=tab]').length,segments:document.querySelectorAll('.episode-original>[id^=episode-segment-]').length};
    if(!samples.length||JSON.stringify({...v,at:0})!==JSON.stringify({...samples.at(-1),at:0}))samples.push(v);
    }).observe(document,{subtree:true,childList:true});
    window.frameTimes={};let frames=0;function frame(){for(const [key,selector] of [['shell','.episode-public-shell'],['header','.episode-heading h2'],['content','.episode-original>[id^=episode-segment-]']]){const e=document.querySelector(selector);if(e&&e.getBoundingClientRect().height>0&&!frameTimes[key])frameTimes[key]=performance.now();}if(frames++<300)requestAnimationFrame(frame);}requestAnimationFrame(frame);
    localStorage.setItem('keinemagie:interface-language:v1','en');''')
   pending=[]; calls=[]; started=time.monotonic()
   def route(r):
    path=urlsplit(r.request.url).path;calls.append({'path':path,'at':(time.monotonic()-started)*1000})
    delay=600 if path=='/episode-view.mjs' else 400 if path=='/v1/web/session' else 500 if path.startswith('/v1/podcasts/episodes/') or path=='/v1/podcasts/'+JOB['id'] else 0
    if MODE=='context-error' and path in ['/v1/podcasts','/v1/podcasts/subscriptions']:r.fulfill(status=503,content_type='application/json',body='{}');return
    if delay:pending.append((time.monotonic()+delay/1000,r))
    else:r.continue_()
   page.route('**/*',route)
   page.goto(origin+(PATH+'?section=transcript' if ENTRY=='deep' else '/#podcasts/job/'+JOB['id']),wait_until='commit')
   deadline=time.monotonic()+12
   while time.monotonic()<deadline:
    for due,r in pending[:]:
     if time.monotonic()>=due:pending.remove((due,r));r.continue_()
    if page.locator('.episode-heading h2').count() and page.locator('[role=tab]').count()==4 and page.locator('.episode-original>[id^=episode-segment-]').count()>0:break
    page.wait_for_timeout(10)
   if not page.locator('#episode-tab-transcript').count():print(page.locator('#podcast-content').inner_html(),flush=True)
   page.locator('#episode-tab-transcript').click();page.wait_for_timeout(80)
   metrics=page.evaluate('''()=>({samples,frameTimes,paint:performance.getEntriesByType('paint').map(e=>({name:e.name,at:e.startTime})),
    resources:performance.getEntriesByType('resource').map(e=>({name:new URL(e.name).pathname,start:e.startTime,end:e.responseEnd})),
    navigation:performance.getEntriesByType('navigation')[0].toJSON(),
    geometry:Object.fromEntries(['.episode-breadcrumb','.episode-cover','.episode-heading','.episode-nav','#episode-transcript'].map(s=>{const r=document.querySelector(s).getBoundingClientRect();return [s,{x:r.x,y:r.y,w:r.width,h:r.height}]})),rendered:document.querySelectorAll('.podcast-segments>li').length})''')
   import hashlib
   assets={f.name:hashlib.sha256(f.read_bytes()).hexdigest() for f in ROOT.iterdir() if f.suffix in ['.mjs','.css','.html','.js']}
   metrics.update(assetSHA256=assets,engine=engine,calls=calls,source=os.environ.get('SOURCE','working-tree'),delays={'session':400,'module':600,'episode':500})
   # Same-owner warm revalidation preserves already validated private DOM.
   page.evaluate("window.warmHeader=document.querySelector('.episode-heading h2');window.warmInput=document.querySelector('#episode-time');warmInput.value='12:34';warmInput.focus();warmInput.setSelectionRange(1,3)")
   warmStart=page.evaluate('performance.now()');warmCalls=len(calls)
   page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
   page.wait_for_timeout(100)
   retainedHeld=page.evaluate("warmHeader===document.querySelector('.episode-heading h2')&&warmInput===document.querySelector('#episode-time')&&warmInput.value==='12:34'&&warmInput.selectionStart===1&&warmInput.selectionEnd===3")
   until=time.monotonic()+.65
   while time.monotonic()<until:
    for due,r in pending[:]:
     if time.monotonic()>=due:pending.remove((due,r));r.continue_()
    page.wait_for_timeout(10)
   metrics['warm']={'start':warmStart,'heldRetained':retainedHeld,'finalRetained':page.evaluate("warmHeader===document.querySelector('.episode-heading h2')&&warmInput===document.querySelector('#episode-time')&&warmInput.value==='12:34'"),'calls':calls[warmCalls:]}
   if MODE!='baseline':assert metrics['warm']['heldRetained'] and metrics['warm']['finalRetained']
   (OUT/f'{engine}.json').write_text(json.dumps(metrics,indent=2))
   page.evaluate('scrollTo(0,0)');page.screenshot(path=str(OUT/f'{engine}-desktop.png'),full_page=True)
   page.screenshot(path=str(OUT/f'{engine}-header.png'),clip={'x':0,'y':0,'width':1440,'height':550})
   print(json.dumps({'engine':engine,'firstHeader':next(s['at'] for s in metrics['samples'] if s['header']),'firstContent':next(s['at'] for s in metrics['samples'] if s['segments']),'frames':metrics['frameTimes'],'geometry':metrics['geometry'],'rendered':metrics['rendered']}),flush=True)
   if MODE=='context-error':assert page.locator('.episode-heading h2').count()==1,'context error cannot gate episode'
   if MODE=='shell':assert any(s['shell'] for s in metrics['samples']), 'public episode shell must exist before identity/module'
   if MODE=='speed':
    starts={c['path']:c['at'] for c in calls}
    assert starts['/v1/podcasts/episodes/'+PATH.split('/')[-1]] < starts['/episode-view.mjs']+600, 'episode GET must overlap module load'
    assert next(s['at'] for s in metrics['samples'] if s['header'])<1350, 'parallel critical path'
   if MODE=='layout':
    g=metrics['geometry'];assert g['.episode-breadcrumb']['x']==g['.episode-cover']['x']==g['.episode-nav']['x']==g['#episode-transcript']['x']
    assert g['.episode-nav']['y']-(g['.episode-heading']['y']+g['.episode-heading']['h'])<=6,'compact metadata-to-tabs gap'
    assert g['.episode-nav']['y']+g['.episode-nav']['h']+20>=g['#episode-transcript']['y'],'compact content gutter'
   assert metrics['rendered']<=100
   assert page.locator('.episode-original>[id^=episode-segment-]').count()<=100
   for _,r in pending[:]:
    try:r.continue_()
    except Exception:pass
   page.wait_for_timeout(100);browser.close()
finally:server.shutdown()
