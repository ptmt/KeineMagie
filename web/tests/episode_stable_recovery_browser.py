"""Real shell recovery for held session/module/body and header-time revocation."""
from episode_fixture import Handler,JOB,PATH
from http.server import ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright,expect
import json,os
from pathlib import Path
OUT=Path(os.environ['EVIDENCE_DIR']);OUT.mkdir(parents=True,exist_ok=True)
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   for scenario in ['session','module','body','401-held-module']:
    browser=getattr(p,engine).launch();page=browser.new_page();held=[];calls=[];errors=[]
    page.on('pageerror',lambda e:errors.append(str(e)))
    page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
    if scenario=='body':
     # Leave the response body pending after real fetch has received 200 headers.
     page.add_init_script('''const fetchOriginal=window.fetch;window.bodyReads=[];window.fetch=async(path,options)=>{
      const response=await fetchOriginal(path,options);
      if(String(path).startsWith('/v1/podcasts/episodes/'))return {status:200,ok:true,headers:response.headers,json:()=>new Promise(resolve=>bodyReads.push(resolve))};
      return response;
     };''')
    def route(r):
     calls.append([r.request.method,r.request.url])
     if (scenario=='session' and r.request.url.endswith('/v1/web/session')) or (scenario in ['module','401-held-module'] and r.request.url.endswith('/episode-view.mjs')):held.append(r)
     elif scenario=='401-held-module' and '/v1/podcasts/episodes/' in r.request.url:r.fulfill(status=401,body='{}',content_type='application/json')
     else:r.continue_()
    page.route('**/*',route);page.goto(origin+PATH,wait_until='commit');page.locator('.episode-public-shell').wait_for()
    if scenario=='401-held-module':
     page.wait_for_function("()=>document.querySelector('#header-account').dataset.identityKnown==='true'&&document.querySelector('#account-label').textContent==='Sign in'")
     for r in held:r.continue_()
     page.wait_for_timeout(150);assert not page.locator('[role=tabpanel]').count()
    else:
     expect(page.locator('.episode-shell-retry')).to_be_visible(timeout=11000)
     assert not page.locator('.episode-heading h2').count()
     if scenario=='session':assert not any('/v1/podcasts/' in c[1] for c in calls)
     if scenario=='module':
      for r in held:r.continue_()
      page.locator('.episode-shell-retry').click();expect(page.locator('.episode-heading h2')).to_be_visible()
     if scenario=='body':
      page.evaluate('(job)=>bodyReads[0](job)',JOB);page.wait_for_timeout(80);assert not page.locator('.episode-heading h2').count(),'late body cannot mount after deadline'
      page.locator('.episode-shell-retry').click();page.wait_for_function('()=>bodyReads.length===2');page.evaluate('(job)=>bodyReads[1](job)',JOB)
      expect(page.locator('.episode-heading h2')).to_be_visible()
    assert not errors,errors
    assert all(c[0]=='GET' for c in calls),'recovery must never discover feeds or generate'
    (OUT/f'{engine}-{scenario}.json').write_text(json.dumps({'scenario':scenario,'calls':calls,'errors':errors},indent=2));print(json.dumps({'engine':engine,'scenario':scenario,'passed':True}),flush=True)
    for r in held:
     try:r.abort()
     except Exception:pass
    browser.close()
finally:server.shutdown()
