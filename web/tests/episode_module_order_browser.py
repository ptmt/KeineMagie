"""Synthetic SPA ordering, stale routes/owners and failed-module recovery."""
from episode_fixture import Handler, JOB
from http.server import ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright, expect
from pathlib import Path
import os, json
OUT=Path(os.environ['EVIDENCE_DIR']); OUT.mkdir(parents=True,exist_ok=True)
server=ThreadingHTTPServer(('127.0.0.1',0),Handler)
Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'
scenarios=os.environ.get('CASES','module-first,detail-first,route-away,owner-replaced,401,module-failed,body-failed,body-timeout,context-failed').split(',')
failures=[]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   for scenario in scenarios:
    browser=getattr(p,engine).launch(); page=browser.new_page(); held=[]; owner_lists=[]; calls=[]; errors=[]; identity={'owner':'A'}; state={'module_failed':False,'body_failed':False}
    page.on('pageerror',lambda e:errors.append(str(e)))
    page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
    if scenario=='body-timeout':
     page.add_init_script('''const original=fetch;window.lateBodies=[];window.holdBody=true;window.fetch=async(path,options)=>{const r=await original(path,options);if(window.holdBody&&String(path).startsWith('/v1/podcasts/Navigation_'))return {status:200,ok:true,headers:r.headers,json:()=>new Promise(resolve=>lateBodies.push(resolve))};return r;};''')
    def route(r):
     path=r.request.url[len(origin):]; calls.append([r.request.method,path,identity['owner']])
     if path=='/v1/web/session':
      r.fulfill(status=200 if identity['owner'] else 401,content_type='application/json',body=json.dumps({'user':{'id':identity['owner']},'csrf_token':identity['owner']} if identity['owner'] else {}))
     elif scenario=='context-failed' and path in ['/v1/podcasts','/v1/podcasts/subscriptions']:r.fulfill(status=503,content_type='application/json',body='{}')
     elif path=='/v1/podcasts' and scenario=='owner-replaced' and identity['owner']=='B':owner_lists.append(r)
     elif path=='/v1/podcasts':r.fulfill(content_type='application/json',body=json.dumps({'items':[{**{k:v for k,v in JOB.items() if k!='segments'},'title':'Owner '+identity['owner']}],'worker_available':True}))
     elif path.startswith('/episode-view.mjs'):
      if scenario=='module-failed' and not state['module_failed']:
       r.abort()
      elif scenario in ['detail-first','route-away','owner-replaced','401']:held.append(r)
      else:r.continue_()
     elif path=='/v1/podcasts/'+JOB['id'] or path.startswith('/v1/podcasts/episodes/'):
      if scenario in ['module-first','context-failed'] and not state['body_failed']:held.append(r)
      elif scenario=='body-failed' and not state['body_failed']:
       state['body_failed']=True;r.fulfill(status=503,content_type='application/json',body='{}')
      else:r.fulfill(content_type='application/json',body=json.dumps({**JOB,'title':'Owner '+identity['owner']}))
     else:r.continue_()
    page.route('**/*',route)
    try:
     page.goto(origin+'/#podcasts/job/'+JOB['id'],wait_until='commit')
     page.wait_for_function("()=>document.querySelector('#header-account')?.dataset.identityKnown==='true'")
     if scenario in ['module-first','context-failed']:
      page.wait_for_timeout(200);expect(page.locator('.episode-public-shell')).to_be_visible();state['body_failed']=True
      for r in held[:]:held.remove(r);r.continue_()
     elif scenario in ['detail-first','route-away','owner-replaced','401']:
      page.wait_for_function("()=>location.pathname.startsWith('/podcasts/episodes/')")
      expect(page.locator('.episode-public-shell')).to_be_visible()
      if scenario=='route-away':
       page.locator('.section-nav a[href="#translator"]').click();page.wait_for_timeout(50)
      elif scenario in ['owner-replaced','401']:
       identity['owner']='B' if scenario=='owner-replaced' else ''
       page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
       page.wait_for_function("(label)=>document.querySelector('#account-label').textContent===label",arg='Profile' if identity['owner'] else 'Sign in')
       page.wait_for_timeout(100)
      for r in held[:]:held.remove(r);r.continue_()
     elif scenario in ['module-failed','body-failed','body-timeout']:
      expect(page.locator('.episode-shell-retry')).to_be_visible(timeout=11000)
      if scenario=='body-timeout':
       page.evaluate('(job)=>{lateBodies.forEach(r=>r(job));window.holdBody=false}',JOB);page.wait_for_timeout(100)
       expect(page.locator('.episode-heading h2')).to_have_count(0)
      state['module_failed']=True
      page.locator('.episode-shell-retry').evaluate('(e)=>{e.click();e.click()}')
     if scenario in ['route-away','401']:
      page.wait_for_timeout(300);expect(page.locator('.episode-heading h2')).to_have_count(0)
     else:
      expect(page.locator('.episode-heading h2')).to_be_visible(timeout=3000)
      if scenario=='owner-replaced':
       expect(page.locator('.episode-heading h2')).to_have_text('Owner B')
       for _ in range(100):
        if owner_lists:break
        page.wait_for_timeout(20)
       assert owner_lists,'replacement owner list must start'
       # Release metadata after detail, then await the list's render before checking isolation.
       for r in owner_lists:
        r.fulfill(content_type='application/json',body=json.dumps({'items':[{**{k:v for k,v in JOB.items() if k!='segments'},'title':'Owner '+identity['owner']}],'worker_available':True}))
       page.wait_for_function("()=>!document.querySelector('#podcast-reload').disabled")
       expect(page.locator('#podcast-content')).to_have_attribute('aria-busy','false')
       expect(page.locator('.episode-heading h2')).to_have_text('Owner B')
      assert page.locator('.episode-heading h2').count()==1
      expect(page.locator('.episode-public-shell')).to_have_count(0)
     assert not errors,errors
     assert all(c[0]=='GET' for c in calls),calls
     result={'engine':engine,'scenario':scenario,'passed':True,'calls':calls}
    except Exception as e:
     result={'engine':engine,'scenario':scenario,'failure':str(e),'calls':calls,'errors':errors};failures.append(result)
     page.screenshot(path=str(OUT/f'{engine}-{scenario}-failure.png'),timeout=2000)
    finally:
     (OUT/f'{engine}-{scenario}.json').write_text(json.dumps(result,indent=2)); print(json.dumps(result),flush=True);browser.close()
finally:server.shutdown()
assert not failures,failures
