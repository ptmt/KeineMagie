"""Candidate/base Coach asset mixing in both real engines."""
from episode_fixture import Handler
from http.server import ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright,expect
import subprocess,json
class Chat(Handler):
 def reply(self,*args,**kwargs):
  try:return super().reply(*args,**kwargs)
  except (BrokenPipeError,ConnectionResetError):pass
 def do_GET(self):
  if self.path=='/v1/learning/coach':return self.reply({'turns':[],'observations':[],'actions':[]})
  return super().do_GET()
 def do_POST(self):
  if self.path=='/v1/learning/coach':self.rfile.read(int(self.headers.get('Content-Length',0)));return self.reply({'turns':[],'observations':[],'actions':[]})
  return super().do_POST()
def old(name):return subprocess.check_output(['git','show','a5d74cb842af1a06c0ae690d61d463611b8b4c1f:web/'+name]).decode()
server=ThreadingHTTPServer(('127.0.0.1',0),Chat);Thread(target=server.serve_forever,daemon=True).start();origin=f'http://127.0.0.1:{server.server_port}'
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch()
   for stale in ['index.html','app.mjs','core.mjs','coach.mjs','coach-state.mjs','coach-chat.mjs','i18n.mjs','coach.css']:
    page=browser.new_page();errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
    if stale=='index.html':page.route('**/*',lambda r:r.fulfill(content_type='text/html',body=old(stale)) if r.request.resource_type=='document' else r.continue_())
    else:page.route('**/'+stale,lambda r:r.fulfill(content_type='text/css' if stale.endswith('.css') else 'text/javascript',body=old(stale)))
    page.goto(origin+'/#coach')
    try:
     expect(page.locator('#coach-input')).to_be_enabled(timeout=10000);expect(page.locator('.coach-menu-trigger')).to_be_visible();assert not errors,(stale,errors)
    except Exception:
     print(json.dumps({'engine':engine,'stale':stale,'errors':errors,'body':page.locator('body').inner_text()[:1000]}),flush=True);raise
    page.wait_for_timeout(100)
    page.close()
   browser.close();print(json.dumps({'engine':engine,'passed':'eight candidate/base asset combinations, usable controller/composer, no graph errors'}),flush=True)
finally:server.shutdown()
