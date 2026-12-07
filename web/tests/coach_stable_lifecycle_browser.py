"""Independent held catalog/module/identity/history, warm retention and revocation."""
from episode_fixture import Handler
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
import json,os
OUT=Path(os.environ['EVIDENCE_DIR']);OUT.mkdir(parents=True,exist_ok=True)
D={'turns':[{'id':'one','text':'More','kind':'cloze','prompt':'Synthetic private owner A.','at':'2026-12-07T10:00:00Z','state':'completed'}],'observations':[],'actions':[]}
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   for revoke in [False,True]:
    browser=getattr(p,engine).launch();page=browser.new_page(viewport={'width':390,'height':844});held={};ledger=[];errors=[]
    page.on('pageerror',lambda e:errors.append(str(e)))
    page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','ru')")
    def route(r):
     path=r.request.url[len(origin):].split('?')[0];body=r.request.post_data_json if r.request.method=='POST' else None;ledger.append([r.request.method,path,body])
     if path in ['/coach.mjs','/i18n.mjs','/v1/web/session','/v1/provider'] or path.startswith('/v1/learning/coach'):
      if body:r.fulfill(content_type='application/json',body=json.dumps(D))
      else:held.setdefault(path,[]).append(r)
     else:r.continue_()
    page.route('**/*',route)
    def wait(path):
     for _ in range(250):
      if held.get(path):return
      page.wait_for_timeout(20)
     raise AssertionError(('not requested',path,ledger))
    def flush(path,body,status=200):
     wait(path)
     for r in held.pop(path):r.fulfill(status=status,content_type='application/json',body=json.dumps(body))
    def posts():return [v for v in ledger if v[0]=='POST']
    identity={'user':{'id':'A'},'csrf_token':'synthetic-cookie-csrf'}
    page.goto(origin+'/#coach',wait_until='commit');page.wait_for_timeout(100)
    expect(page.locator('#coach h1')).to_have_text('Тренер')
    wait('/i18n.mjs');assert not posts();assert not held.get('/v1/web/session')
    held.pop('/i18n.mjs')[0].continue_();wait('/coach.mjs');wait('/v1/web/session');assert not posts()
    initial=page.locator('.coach-composer').bounding_box();flush('/v1/web/session',identity)
    assert not posts(),'held module must not admit entry'
    if revoke:
     page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
     flush('/v1/web/session',{},401);held.pop('/coach.mjs')[0].continue_();page.wait_for_timeout(200)
     assert not posts();assert not any(c[1]=='/v1/learning/coach' for c in ledger)
     assert 'owner A' not in page.locator('#coach').inner_text()
    else:
     held.pop('/coach.mjs')[0].continue_();wait('/v1/learning/coach')
     # Leave the full history read unresolved; it must settle with read-only recovery.
     page.wait_for_function("()=>document.querySelector('.coach-status button')",timeout=11000)
     assert not posts(),'failed history cannot trigger generation'
     page.locator('.coach-status button').click();flush('/v1/learning/coach',D)
     expect(page.locator('.coach-prompt')).to_contain_text('owner A')
     # Explicit history retry is read-only. Daily route entry may already be fenced after timeout.
     assert len(posts())<=1
     assert abs(initial['y']-page.locator('.coach-composer').bounding_box()['y'])<2
     draft=page.locator('#coach-input');draft.fill('Literal learner draft 🙂');draft.focus();draft.evaluate('(e)=>{window.saved=e;e.setSelectionRange(2,7)}')
     page.locator('.coach-messages').evaluate('(e)=>e.scrollTop=0');before=page.locator('.coach-messages').evaluate('(e)=>e.scrollTop')
     warm=page.locator('.coach-composer').bounding_box();count=len(posts());page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
     wait('/v1/web/session');assert page.evaluate("saved===document.querySelector('#coach-input')&&saved.value==='Literal learner draft 🙂'&&saved.selectionStart===2&&saved.selectionEnd===7")
     flush('/v1/web/session',identity);page.wait_for_timeout(100)
     assert draft.input_value()=='Literal learner draft 🙂';assert len(posts())==count
     page.locator('#interface-language-header').select_option('de');expect(page.locator('#coach h1')).to_have_text('Coach')
     assert page.locator('.coach-user').first.inner_text()=='More','historical model/user text is literal'
     assert len(posts())==count
     assert abs(warm['y']-page.locator('.coach-composer').bounding_box()['y'])<2
     assert page.locator('.coach-messages').evaluate('(e)=>e.scrollTop')==before
     page.screenshot(path=str(OUT/f'{engine}-warm.png'))
     page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
     flush('/v1/web/session',{'user':{'id':'B'},'csrf_token':'B'});page.wait_for_timeout(80)
     assert draft.input_value()=='';assert 'owner A' not in page.locator('#coach').inner_text()
     page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
     flush('/v1/web/session',{},401)
     for r in held.pop('/v1/learning/coach',[]):
      try:r.fulfill(content_type='application/json',body=json.dumps(D))
      except Exception:pass
     page.wait_for_timeout(100);assert 'owner A' not in page.locator('#coach').inner_text();assert draft.input_value()==''
    assert not errors,errors
    (OUT/f'{engine}-{revoke}.json').write_text(json.dumps({'ledger':ledger,'errors':errors},ensure_ascii=False,indent=2))
    print(json.dumps({'engine':engine,'revokedWhileModuleHeld':revoke,'posts':posts(),'passed':True}),flush=True)
    browser.close()
finally:server.shutdown()
