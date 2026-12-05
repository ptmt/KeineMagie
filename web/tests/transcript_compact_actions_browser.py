"""Synthetic real-app save semantics, delayed/error/owner acceptance."""
from episode_fixture import Handler, JOB, PATH, STATE
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright
import json, os, time

OUT=Path(os.environ.get('EVIDENCE_DIR','docs/evidence/transcript-compact/actions'))
OUT.mkdir(parents=True,exist_ok=True)
if os.environ.get('PARALLEL_FIXTURE'):
 JOB['segments'][0].update(text='Guten Morgen, wir sprechen',translation='Доброе утро, мы говорим')
 JOB['segments'][1].update(text='über Sprache und Alltag.',translation='о языке и повседневности.')
JOB['coverage']={'favorite_segment_ids':[1], 'favorite_passages':1, 'passage_revision':1}
server=ThreadingHTTPServer(('127.0.0.1',0),Handler)
Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'
results=[]
try:
 with sync_playwright() as p:
  for engine in os.environ.get('BROWSERS','chromium,webkit').split(','):
   JOB['coverage']={'favorite_segment_ids':[1], 'favorite_passages':1, 'passage_revision':1}
   STATE['items']=[];STATE['calls']=[]
   browser=getattr(p,engine).launch()
   context=browser.new_context(viewport={'width':390,'height':900})
   page=context.new_page();errors=[];blocked=[];puts=[];pending=[];hold=[True];fail=[False];hold_read=[False];reads=[]
   page.on('pageerror',lambda e:errors.append(str(e)))
   def route_api(route):
    req=route.request;path=urlsplit(req.url).path
    if not req.url.startswith(origin+'/'):
     if urlsplit(req.url).scheme in ['data','blob']:route.continue_();return
     blocked.append(path);route.abort();return
    if req.method=='GET' and path=='/v1/podcasts/'+JOB['id'] and hold_read[0]:reads.append(route);return
    if req.method=='PUT' and '/passages/' in path:
     puts.append({'path':path,'body':req.post_data_json})
     assert req.headers.get('x-csrf-token')=='fixture-csrf'
     if hold[0]:pending.append(route);return
     save(route);return
    if req.method not in ['GET','HEAD'] and path!='/v1/learning/vocabulary' and path!='/v1/web/logout':
     blocked.append(path);route.abort();return
    route.continue_()
   def save(route):
    if fail[0]:route.fulfill(status=503,json={'error':'synthetic save failure'});return
    req=route.request;index=int(urlsplit(req.url).path.rsplit('/',1)[1]);ids=JOB['coverage']['favorite_segment_ids'];body=req.post_data_json
    if body['favorite'] and index not in ids:ids.append(index)
    if not body['favorite'] and index in ids:ids.remove(index)
    JOB['coverage']['favorite_passages']=len(ids)
    JOB['coverage']['passage_revision']+=1
    route.fulfill(json={'job_id':JOB['id'],'segment_id':index,'favorite':body['favorite']})
   page.route('**/*',route_api)
   page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   page.goto(origin+PATH+'?section=transcript');row=page.locator('#episode-controls-0');star=row.locator('button[aria-pressed]')
   star.wait_for(state='visible');page.wait_for_timeout(100)
   assert star.get_attribute('aria-pressed')=='false'
   assert page.locator('#episode-star-1').get_attribute('aria-pressed')=='true'
   assert star.get_attribute('aria-label')=='Star passage'
   tab_key='Alt+Tab' if engine=='webkit' else 'Tab'
   page.locator('#episode-mark-studied').focus();page.keyboard.press(tab_key)
   assert star.evaluate('(e)=>e===document.activeElement'), 'Tab must reach the first star in source order'
   assert star.evaluate("e=>getComputedStyle(e).outlineStyle==='solid'&&parseFloat(getComputedStyle(e).outlineWidth)>=2"), 'visible keyboard focus'
   page.keyboard.press(tab_key);assert row.locator('.episode-quote summary').evaluate('(e)=>e===document.activeElement')
   page.keyboard.press('Shift+'+tab_key);assert star.evaluate('(e)=>e===document.activeElement')
   page.keyboard.press('Enter');page.wait_for_timeout(100);assert len(pending)==1
   assert star.is_disabled() and star.get_attribute('aria-pressed')=='false'
   save(pending.pop());page.wait_for_function("()=>document.querySelector('#episode-star-0').getAttribute('aria-pressed')==='true'")
   page.wait_for_function("()=>!document.querySelector('#episode-star-0').disabled")
   assert star.evaluate('(e)=>e===document.activeElement'),'keyboard save must return focus to the same star after disabling/readback'
   assert star.get_attribute('aria-label')=='Unstar passage' and star.inner_text()=='★'
   assert JOB['coverage']['favorite_passages']==2
   # Space unstars, with the original fragment and existing adjacent mark intact.
   hold[0]=False;star.focus();page.keyboard.press('Space')
   page.wait_for_function("()=>document.querySelector('#episode-star-0').getAttribute('aria-pressed')==='false'&&!document.querySelector('#episode-star-0').disabled")
   assert JOB['coverage']['favorite_segment_ids']==[1]
   # Observe every animation frame through a slow double click and readback.
   page.evaluate("window.samples=[];window.watch=true;window.keptRow=document.querySelector('#episode-segment-0');function sample(){if(!window.watch)return;samples.push({rows:document.querySelectorAll('.episode-original>[id]').length,text:document.querySelector('#episode-segment-0 [data-transcript-text=text]')?.textContent,same:keptRow===document.querySelector('#episode-segment-0'),y:document.querySelector('#episode-segment-0')?.getBoundingClientRect().y,checking:document.documentElement.hasAttribute('data-checking')});requestAnimationFrame(sample)};sample()")
   hold[0]=True;before=len(puts);rect=star.bounding_box()
   page.mouse.click(rect['x']+rect['width']/2,rect['y']+rect['height']/2,click_count=2,delay=30)
   page.wait_for_timeout(350);assert len(puts)==before+1 and len(pending)==1
   assert star.is_disabled() and JOB['coverage']['favorite_passages']==1
   save(pending.pop());page.wait_for_function("()=>document.querySelector('#episode-star-0').getAttribute('aria-pressed')==='true'&&!document.querySelector('#episode-star-0').disabled")
   samples=page.evaluate('window.watch=false;window.samples')
   assert samples and all(x['rows']==100 and x['text']==JOB['segments'][0]['text'] and x['same'] and not x['checking'] for x in samples),samples
   assert max(x['y'] for x in samples)-min(x['y'] for x in samples)<1,samples
   assert JOB['coverage']['favorite_passages']==2
   page.reload();star.wait_for();assert star.get_attribute('aria-pressed')=='true'
   assert page.locator('#episode-star-1').get_attribute('aria-pressed')=='true'
   # Failed unstar leaves saved coverage and full text in place; keyboard retry works.
   hold[0]=False;fail[0]=True;star.focus();page.keyboard.press('Enter')
   page.wait_for_function("()=>!document.querySelector('#episode-star-0').disabled")
   assert star.get_attribute('aria-pressed')=='true' and JOB['coverage']['favorite_passages']==2
   assert page.get_by_text('Could not load. Try again.',exact=True).is_visible()
   fail[0]=False;star.focus();page.keyboard.press('Enter')
   page.wait_for_function("()=>document.querySelector('#episode-star-0').getAttribute('aria-pressed')==='false'&&!document.querySelector('#episode-star-0').disabled")
   assert JOB['coverage']['favorite_passages']==1
   # Hold the readback too: no optimistic pressed/count changes or focus stealing.
   hold_read[0]=True;star.focus();page.keyboard.press('Enter')
   deadline=time.monotonic()+3
   while not reads and time.monotonic()<deadline:page.wait_for_timeout(20)
   assert len(reads)==1 and star.is_disabled() and star.get_attribute('aria-pressed')=='false',(engine,len(reads),star.is_disabled(),star.get_attribute('aria-pressed'),puts,page.evaluate('document.activeElement.outerHTML'))
   assert JOB['coverage']['favorite_passages']==2
   page.locator('#episode-find').focus();hold_read[0]=False;reads.pop().fulfill(json=JOB)
   page.wait_for_function("()=>!document.querySelector('#episode-star-0').disabled")
   assert star.get_attribute('aria-pressed')=='true' and page.locator('#episode-find').evaluate('(e)=>e===document.activeElement')
   # Return to unstarred before testing the separate vocabulary storage function.
   star.click();page.wait_for_function("()=>document.querySelector('#episode-star-0').getAttribute('aria-pressed')==='false'&&!document.querySelector('#episode-star-0').disabled")
   # The existing disclosure is keyboard reachable and makes no requests on opening.
   quote=row.locator('.episode-quote summary');quote.focus();before_calls=len(STATE['calls']);before_puts=len(puts)
   page.keyboard.press('Enter');field=row.locator('.episode-quote input');field.wait_for(state='visible')
   assert len(STATE['calls'])==before_calls and len(puts)==before_puts
   assert quote.get_attribute('aria-label')=='Save quote'
   field.fill('Morgen');field.focus();field.evaluate('(e)=>e.setSelectionRange(1,3)')
   page.locator('[data-interface-language]').first.select_option('ru')
   assert quote.get_attribute('aria-label')=='Сохранить цитату','expanded quote disclosure name must follow interface locale'
   assert field.input_value()=='Morgen' and field.evaluate('(e)=>e.selectionStart===1&&e.selectionEnd===3')
   assert star.get_attribute('aria-label')=='Отметить фрагмент'
   page.screenshot(path=str(OUT/(engine+'-ru-quote.png')),full_page=True)
   page.screenshot(path=str(OUT/(engine+'-ru-quote-viewport.png')))
   page.locator('[data-interface-language]').first.select_option('en')
   assert quote.get_attribute('aria-label')=='Save quote'
   row.locator('.episode-quote select').select_option('idiom')
   row.locator('.episode-quote form button[type=submit]').click()
   page.get_by_text('Quote saved',exact=True).wait_for()
   assert len(STATE['items'])==1
   item=STATE['items'][0]
   assert item['segment_id']==0 and item['quote']==JOB['segments'][0]['text'] and item['term']=='Morgen' and item['kind']=='idiom' and item['favorite'] is True
   assert JOB['coverage']['favorite_segment_ids']==[1], 'vocabulary favorite must not create a passage mark'
   page.locator('#episode-tab-vocabulary').click()
   assert page.locator('#episode-vocabulary').get_by_text('Morgen',exact=False).count()>0
   page.reload();page.locator('#episode-vocabulary').wait_for(state='visible')
   assert 'Morgen' in page.locator('#episode-vocabulary').inner_text()
   page.locator('#episode-tab-transcript').click()
   assert page.locator('#episode-star-1').get_attribute('aria-pressed')=='true'
   # Full data search and citation jumps retain original segment IDs beyond rendered chunk.
   page.locator('#episode-find').fill('Фраза 2012.')
   assert '/ 1 ' in page.locator('#episode-find-count').inner_text()
   page.locator('#episode-find').press('Enter')
   assert page.evaluate('document.activeElement.id')=='episode-segment-2012'
   assert page.locator('[data-segment="2012"][data-transcript-text=translation]').inner_text()==JOB['segments'][2012]['translation']
   page.locator('#episode-find').fill('');page.locator('#episode-tab-summary').click()
   citation=page.locator('#episode-summary .episode-citation').first;citation.click()
   assert page.evaluate('document.activeElement.id')=='episode-segment-2012'
   assert page.locator('#episode-controls-2012 time').inner_text()=='100:36–100:39'
   page.get_by_role('button',name='Back to section',exact=True).click()
   assert citation.evaluate('(e)=>e===document.activeElement')
   # Late passage save/readback cannot revive old-owner private content.
   fenced=page.evaluate("""async()=>{
    const {createEpisodeView}=await import('/episode-view.mjs');const host=document.createElement('article');document.body.append(host);let release;
    const view=createEpisodeView({api:{request:(path,options)=>options?.method==='PUT'?new Promise(r=>release=r):Promise.resolve(path.includes('/vocabulary')?{items:[]}:path.endsWith('/analysis')?{state:'completed',result:{}}:{cefr:'B1'})}});
    const job=id=>({id,title:id,source_language:'de',target_language:'ru',state:'completed',segments:[{start:0,end:3,text:id,translation:id}],coverage:{favorite_segment_ids:[]}});
    view.identity({user:{id:'A'}});view.render(host,job('PRIVATE_A'));await new Promise(r=>setTimeout(r,30));host.querySelector('#episode-star-0').click();await new Promise(r=>setTimeout(r,20));
    const started=!!release;view.identity({user:{id:'B'}});const cleared=host.childNodes.length===0;view.render(host,job('PRIVATE_B'));release({favorite:true});await new Promise(r=>setTimeout(r,40));
    const isolated=!host.textContent.includes('PRIVATE_A')&&host.textContent.includes('PRIVATE_B')&&host.querySelector('#episode-star-0').getAttribute('aria-pressed')==='false';view.identity(null);const logout=host.childNodes.length===0;view.dispose();host.remove();return {started,cleared,isolated,logout};
   }""")
   assert all(fenced.values()),fenced
   assert not errors and not blocked,(errors,blocked)
   assert all(c[1]=='/v1/learning/vocabulary' for c in STATE['calls'] if c[0] not in ['GET','HEAD']),STATE['calls']
   results.append({'engine':engine,'tab_key':tab_key,'focus':'PASS','save_requests':puts,'vocabulary_payload':item,'frame_samples':len(samples),'row_height_drift':max(x['y'] for x in samples)-min(x['y'] for x in samples),'coverage':JOB['coverage'],'owner_fences':fenced,'errors':errors,'blocked':blocked,'result':'PASS'})
   (OUT/'results.json').write_text(json.dumps(results,indent=2))
   context.close();browser.close()
 print(json.dumps(results))
finally:server.shutdown()
