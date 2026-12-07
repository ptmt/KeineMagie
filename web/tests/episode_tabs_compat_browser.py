"""Mixed old/new module graph and optional reader failure, synthetic API only."""
from episode_fixture import Handler, PATH, fulfill_fixture_asset
from http.server import ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright
from pathlib import Path
import subprocess,json
root=Path(__file__).resolve().parents[2]
def old(file):return subprocess.check_output(['git','show','a5d74cb842af1a06c0ae690d61d463611b8b4c1f:web/'+file],cwd=root).decode()
server=ThreadingHTTPServer(('127.0.0.1',0),Handler)
Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'
try:
 with sync_playwright() as p:
  browser=getattr(p,__import__('os').environ.get('BROWSER','chromium')).launch();results=[]
  for stale in ['index.html','episode.mjs','episode-view.mjs','app.mjs','core.mjs']:
   page=browser.new_page();errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
   archived=old(stale)
   def route(r):
    if stale=='index.html' and r.request.resource_type=='document':r.fulfill(content_type='text/html',body=archived)
    elif not fulfill_fixture_asset(r,origin,{stale:archived}):r.continue_()
   page.route('**/*',route)
   page.goto(origin+PATH);page.locator('#episode-summary .episode-citation').first.wait_for()
   assert page.locator('#main').is_visible()
   assert page.locator('[role=tabpanel]:visible').count()==1
   assert not errors,(stale,errors)
   results.append(stale);page.close()
  page=browser.new_page();page.route('**/episode-view.mjs',lambda r:r.abort())
  page.goto(origin+PATH);page.wait_for_timeout(300)
  assert page.locator('#main').is_visible()
  page.locator('.section-nav a[href="#translator"]').click()
  assert page.locator('#source-text').is_visible()
  results.append('reader import failure leaves shell and translator usable')
  print(json.dumps({'passed':results}));browser.close()
finally:server.shutdown()
