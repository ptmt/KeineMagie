"""Held-module, identity, full-body deadline, and warm DOM retention checks."""
from episode_fixture import Handler, JOB, PATH, STATE
from http.server import ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright, expect
import json, os
from pathlib import Path
OUT=Path(os.environ['EVIDENCE_DIR']);OUT.mkdir(parents=True,exist_ok=True)
JOB['segments']=JOB['segments'][:1848]
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch();page=browser.new_page(viewport={'width':1024,'height':900});held={};calls=[];errors=[]
   page.on('pageerror',lambda e:errors.append(str(e)))
   page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   def route(r):
    path=r.request.url[len(origin):].split('?')[0];calls.append(path)
    if path in ['/episode-view.mjs','/v1/web/session'] or path.startswith('/v1/learning/') or path.startswith('/v1/podcasts') or path=='/v1/translations':held.setdefault(path,[]).append(r)
    else:r.continue_()
   page.route('**/*',route)
   def wait(path):
    for _ in range(250):
     if held.get(path):return
     page.wait_for_timeout(20)
    raise AssertionError(('not requested',path,calls))
   def flush(path,body,status=200):
    wait(path)
    for r in held.pop(path):r.fulfill(status=status,content_type='application/json',body=json.dumps(body))
   identity={'user':{'id':'A'},'csrf_token':'synthetic-cookie-csrf'}
   page.goto(origin+(PATH+'?section=transcript&segment=1800' if os.environ.get('ENTRY')!='spa' else '/?section=transcript&segment=1800#podcasts/job/'+JOB['id']),wait_until='commit')
   page.locator('.episode-public-shell').wait_for();wait('/v1/web/session');wait('/episode-view.mjs');expect(page.locator('.episode-public-shell')).to_be_visible(timeout=500)
   assert not any(c.startswith('/v1/podcasts') for c in calls),'no private read before identity'
   page.screenshot(path=str(OUT/f'{engine}-public-shell.png'))
   flush('/v1/web/session',identity)
   episode=('/v1/podcasts/episodes/'+PATH.split('/')[-1]) if os.environ.get('ENTRY')!='spa' else '/v1/podcasts/'+JOB['id'];wait(episode)
   assert held.get('/episode-view.mjs'), 'episode request overlaps held module'
   held.pop('/episode-view.mjs')[0].continue_();flush(episode,JOB)
   # None of summary/profile/vocabulary/library/history/provider may gate this source.
   expect(page.locator('#episode-segment-1800')).to_be_visible(timeout=2000)
   assert page.locator('.podcast-segments>li').count()<=200
   page.locator('#episode-find').fill('Satz 1847.');page.locator('#episode-time').fill('92:21')
   page.locator('#episode-tab-vocabulary').click()
   expect(page.locator('#episode-vocabulary')).to_contain_text('Could not load',timeout=11000)
   expect(page.locator('#episode-vocabulary button')).to_have_text('Try again')
   assert 'No saved words' not in page.locator('#episode-vocabulary').inner_text()
   page.locator('#episode-tab-recommendations').click()
   assert 'No recommendations available' not in page.locator('#episode-recommendations').inner_text()
   # Same verified owner: DOM, draft and selection survive held revalidation.
   page.locator('#episode-tab-transcript').click();page.locator('#episode-time').evaluate('(e)=>{window.saved=e;e.focus();e.setSelectionRange(1,3)}')
   page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
   wait('/v1/web/session');assert page.evaluate("saved===document.querySelector('#episode-time')&&saved.value==='92:21'&&saved.selectionStart===1&&saved.selectionEnd===3")
   flush('/v1/web/session',identity);page.wait_for_timeout(100)
   assert page.evaluate("saved===document.querySelector('#episode-time')&&saved.value==='92:21'")
   # Replacement identity synchronously removes old private DOM, even if resolve/module is held.
   page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
   flush('/v1/web/session',{'user':{'id':'B'},'csrf_token':'B'})
   expect(page.locator('#episode-time')).to_have_count(0)
   page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
   flush('/v1/web/session',{},401)
   expect(page.locator('.episode-heading h2')).to_have_count(0)
   # Release every obsolete old-owner response after logout. No resurrection.
   for path,rs in list(held.items()):
    for r in rs:
     try:r.fulfill(status=200,content_type='application/json',body=json.dumps(JOB if path.startswith('/v1/podcasts/episodes/') else {'items':[]}))
     except Exception:pass
   page.wait_for_timeout(150)
   assert page.locator('[role=tabpanel]').count()==0
   assert not errors,errors
   print(json.dumps({'engine':engine,'passed':'public shell, identity fence, parallel reads, selected distant source independent of all held context, deadlines/retry, same-owner DOM/selection, replacement/logout/late completion','calls':calls}),flush=True)
   browser.close()
finally:server.shutdown()
