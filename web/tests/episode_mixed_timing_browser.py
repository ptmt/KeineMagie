"""Deterministic mixed-asset order matrix with request and DOM boundary evidence."""
from episode_fixture import Handler, PATH, fulfill_fixture_asset
from http.server import ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright,expect
from pathlib import Path
import subprocess,os,json,time,hashlib
ROOT=Path(__file__).resolve().parents[2]; OUT=Path(os.environ['EVIDENCE_DIR']);OUT.mkdir(parents=True,exist_ok=True)
BASE='a5d74cb842af1a06c0ae690d61d463611b8b4c1f'
# Read archived assets once. No process launch inside a paused browser request.
old={f:subprocess.check_output(['git','show',BASE+':web/'+f],cwd=ROOT) for f in ['app.mjs','core.mjs','index.html','episode.mjs','episode-view.mjs']}
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}';failures=[];results=[]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch()
   for reuse in [False,True]:
    context=browser.new_context();page=None
    for stale in ['core.mjs','app.mjs']:
     context.close();context=browser.new_context();page=None
     for order in ['none','core-first','app-first']+(['session-body','static-stall'] if not reuse else []):
      if not reuse or page is None:
       if page:page.close()
       page=context.new_page()
      page.unroute_all(behavior='wait');calls=[];pending=[];errors=[];started=time.monotonic()
      def now():return round((time.monotonic()-started)*1000,1)
      def event(kind,r):calls.append({'kind':kind,'at':now(),'url':r.url[len(origin):]})
      def route(r):
       path=r.request.url[len(origin):].split('?')[0];event('route',r.request)
       delay=9000 if order=='static-stall' and path=='/core.mjs' else 600 if (order=='core-first' and path=='/app.mjs') or (order=='app-first' and path=='/core.mjs') else 0
       def complete():
        if not fulfill_fixture_asset(r,origin,{stale:old[stale]}):r.continue_()
        event('released',r.request)
       if delay:pending.append((time.monotonic()+delay/1000,complete))
       else:complete()
      on_error=lambda e:errors.append(str(e))
      on_finished=lambda r:event('finished',r)
      on_failed=lambda r:calls.append({'kind':'failed','at':now(),'url':r.url[len(origin):],'failure':r.failure})
      page.on('pageerror',on_error)
      page.route('**/*',route)
      page.on('requestfinished',on_finished)
      page.on('requestfailed',on_failed)
      page.add_init_script('''localStorage.setItem('keinemagie:interface-language:v1','en');try{AbortSignal.timeout=undefined;AbortSignal.any=undefined;}catch{};window.boundaries=[];new MutationObserver(()=>{const v=[!!document.querySelector('#header-account'),document.querySelector('#header-account')?.dataset.identityKnown,!!document.querySelector('.episode-heading h2')];if(JSON.stringify(boundaries.at(-1)?.value)!==JSON.stringify(v))boundaries.push({at:performance.now(),value:v});}).observe(document,{childList:true,subtree:true,attributes:true});''')
      if order=='session-body':
       page.add_init_script('''const originalFetch=fetch;window.lateSession=[];window.holdSession=true;window.fetch=async(path,options)=>{const r=await originalFetch(path,options);if(window.holdSession&&String(path)==='/v1/web/session')return {status:200,ok:true,headers:r.headers,json:()=>new Promise(resolve=>lateSession.push(resolve))};return r;};''')
      result={'engine':engine,'reuse':reuse,'stale':stale,'order':order,'old_sha256':hashlib.sha256(old[stale]).hexdigest()}
      try:
       page.goto(origin+PATH,wait_until='commit');deadline=time.monotonic()+20
       if order=='session-body':
        if stale=='app.mjs':
         expect(page.locator('#podcast-reload')).to_be_enabled(timeout=11000)
         expect(page.locator('#podcast-notice')).to_contain_text('Could not check',timeout=11000)
        else:expect(page.locator('.episode-shell-retry')).to_be_visible(timeout=11000)
        assert not any(e['url'].startswith('/v1/podcasts') for e in calls),'no private read before identity'
        page.evaluate("()=>{lateSession.forEach(r=>r({user:{id:'expired'},csrf_token:'expired'}));holdSession=false}")
        page.wait_for_timeout(100)
        assert not page.locator('.episode-heading h2').count(),'late session body cannot admit private content'
        page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
       while time.monotonic()<deadline:
        for due,complete in pending[:]:
         if time.monotonic()>=due:pending.remove((due,complete));complete()
        if order=='static-stall' and now()>8000 and pending:
         assert not any(e['url'].startswith('/v1/') for e in calls),'static graph hold precedes API bootstrap'
         expect(page.locator('.episode-public-shell')).to_be_visible()
         result['pre_bootstrap_shell_verified']=True
        if page.locator('#episode-summary .episode-citation').count():break
        page.wait_for_timeout(10)
       expect(page.locator('#episode-summary .episode-citation').first).to_be_visible(timeout=500)
       assert not errors,errors
       core_exports=page.evaluate("async()=>Object.keys(await import('/core.mjs'))")
       assert ('boundedOperation' not in core_exports)==(stale=='core.mjs'),'actual evaluated core must match the selected version'
       result['evaluated_core_exports']=core_exports
       served=any(e['kind']=='released' and e['url']=='/'+stale for e in calls)
       assert served or (reuse and stale=='core.mjs'),'stale asset must be delivered or proven in the reused module map'
       result['reused_core_module_map']=not served
       if order in ['core-first','app-first']:
        delayed='/app.mjs' if order=='core-first' else '/core.mjs'
        applied=any(e['kind']=='released' and e['url']==delayed and e['at']>=600 for e in calls)
        assert applied or (reuse and delayed=='/core.mjs' and not any(e['kind']=='route' and e['url']==delayed for e in calls)),'controlled delay must occur unless evaluated reused core bypasses network'
        result['delay_applied']=applied
       result['passed']=True
      except Exception as e:
       result['failure']=str(e);failures.append(result.copy());page.screenshot(path=str(OUT/f'{engine}-{reuse}-{stale}-{order}.png'),timeout=2000)
      result.update(calls=calls,errors=errors,boundaries=page.evaluate('boundaries'),resources=page.evaluate("performance.getEntriesByType('resource').map(e=>({name:e.name,start:e.startTime,end:e.responseEnd}))"))
      name=f'{engine}-{reuse}-{stale}-{order}';(OUT/(name+'.json')).write_text(json.dumps(result,indent=2));results.append(result);print(json.dumps({k:v for k,v in result.items() if k not in ['calls','boundaries','resources']}),flush=True)
      page.remove_listener('pageerror',on_error);page.remove_listener('requestfinished',on_finished);page.remove_listener('requestfailed',on_failed)
    context.close()
   browser.close()
finally:server.shutdown()
(OUT/'results.json').write_text(json.dumps({'cases':len(results),'failures':failures},indent=2))
assert not failures,failures
