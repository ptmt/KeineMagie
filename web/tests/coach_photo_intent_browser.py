"""Adapted from the pinned audit photo/browser fixtures; actual local app assets only."""
import sys,json,io,copy,base64,os
from pathlib import Path
from datetime import datetime,timezone
from threading import Thread,Event
from http.server import ThreadingHTTPServer
from urllib.parse import urlsplit
from PIL import Image
from playwright.sync_api import sync_playwright,expect
ROOT=Path(__file__).resolve().parents[2]
sys.path.insert(0,str(ROOT/'web/tests'))
from episode_fixture import Handler,STATE
out=Path(os.environ['PHOTO_EVIDENCE']);out.mkdir(parents=True,exist_ok=True)
calls=[];D={};mode='complete';gate=Event();escaped=[]
def fresh():return {'turns':[{'id':'task','kind':'cloze','state':'completed','language':'de','prompt':'Ich warte ___ den Bus.','at':datetime.now(timezone.utc).isoformat()}],'observations':[],'actions':[]}
class Chat(Handler):
 def do_GET(self):
  if self.path=='/v1/learning/coach':return self.reply(copy.deepcopy(D))
  return super().do_GET()
 def do_POST(self):
  if self.path!='/v1/learning/coach':return self.mutate()
  b=json.loads(self.rfile.read(int(self.headers['Content-Length'])));calls.append(b)
  if b['action']=='message':
   if mode=='failure':return self.reply({'error':'synthetic unavailable'},503)
   if mode=='pending':gate.wait(15)
  if b['action']=='cancel':gate.set()
  try:return self.reply(copy.deepcopy(D))
  except (BrokenPipeError,ConnectionResetError):pass
server=ThreadingHTTPServer(('127.0.0.1',0),Chat);Thread(target=server.serve_forever,daemon=True).start()
buf=io.BytesIO();Image.new('RGB',(100,100),'green').save(buf,'PNG');results=[]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch()
   for scenario in ['success','failure-retry','remove','owner','cancel','reload']:
    D=fresh();calls.clear();STATE['signed']=True;STATE['owner']='fixture-owner';mode='complete';gate.clear()
    context=browser.new_context(viewport={'width':390,'height':844});page=context.new_page();errors=[]
    page.on('pageerror',lambda e:errors.append(str(e)))
    def route(r):
     if urlsplit(r.request.url).hostname=='127.0.0.1' or r.request.url.startswith(f'blob:http://127.0.0.1:{server.server_port}/'):r.continue_()
     else:escaped.append(r.request.url);r.abort()
    page.route('**/*',route);page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
    page.goto(f'http://127.0.0.1:{server.server_port}/#coach');field=page.locator('#coach-input');expect(field).to_have_attribute('placeholder','Your answer');page.wait_for_timeout(800)
    field.fill('  auf  ')
    page.get_by_role('button',name='Ask a question',exact=True).click();field.fill('  Photo question 🙂 e\u0301  ')
    page.get_by_role('button',name='Back to the exercise',exact=True).click();expect(field).to_have_value('  auf  ')
    before=len(calls)
    page.locator('#coach input[type=file]').last.set_input_files({'name':'synthetic.png','mimeType':'image/png','buffer':buf.getvalue()})
    preview=page.locator('.coach-photo-preview img');expect(preview).to_be_visible();expect(field).to_have_attribute('placeholder','Message');expect(field).to_have_value('  Photo question 🙂 e\u0301  ')
    assert len(calls)==before,'selection must not upload'
    assert preview.evaluate('(i)=>i.complete && i.naturalWidth===100')
    page.screenshot(path=str(out/f'{engine}-{scenario}-before.png'),full_page=True)
    if scenario=='reload':
     page.wait_for_timeout(300);page.reload();expect(preview).to_be_visible();expect(field).to_have_value('  Photo question 🙂 e\u0301  ')
    if scenario=='remove':
     page.get_by_role('button',name='Remove photo',exact=True).click();expect(preview).to_have_count(0);expect(field).to_have_value('  auf  ')
     page.get_by_role('button',name='Check',exact=True).click();page.wait_for_timeout(300)
     posted=[c for c in calls if c['action'] not in ['entry','seen']];assert len(posted)==1 and posted[0]['action']=='answer' and posted[0]['text']=='  auf  ' and not posted[0].get('image')
    elif scenario=='owner':
     # Exercise the app's public foreground session validation and identity change.
     STATE['owner']='replacement-owner'
     page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow', {persisted:true}))")
     expect(preview).to_have_count(0);expect(field).to_have_value('');page.wait_for_timeout(300)
     assert not [c for c in calls if c['action'] not in ['entry','seen']]
    else:
     mode='failure' if scenario=='failure-retry' else 'pending' if scenario=='cancel' else 'complete'
     page.get_by_role('button',name='Send',exact=True).click();page.wait_for_timeout(300)
     posted=[c for c in calls if c['action']=='message'];assert len(posted)==1 and posted[0]['turn_id']=='' and posted[0]['text']=='  Photo question 🙂 e\u0301  '
     image=Image.open(io.BytesIO(base64.b64decode(posted[0]['image'])));image.load();assert image.size==(100,100)
     if scenario=='failure-retry':
      expect(preview).to_be_visible();expect(field).to_have_value(posted[0]['text']);mode='complete'
      page.get_by_role('button',name='Send',exact=True).click();expect(preview).to_have_count(0)
      retry=[c for c in calls if c['action']=='message'];assert len(retry)==2 and retry[0]==retry[1]
     elif scenario=='cancel':
      page.get_by_role('button',name='Stop',exact=True).click();page.wait_for_timeout(300)
      cancels=[c for c in calls if c['action']=='cancel'];assert len(cancels)==1 and cancels[0]['turn_id']==posted[0]['request_id']
     else:expect(preview).to_have_count(0)
     if scenario!='cancel':
      expect(field).to_have_value('  auf  ');expect(field).to_have_attribute('placeholder','Your answer')
    assert not errors,errors
    assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
    page.screenshot(path=str(out/f'{engine}-{scenario}-after.png'),full_page=True)
    results.append({'engine':engine,'scenario':scenario,'actions':[c['action'] for c in calls],'passed':True})
    (out/'results.json').write_text(json.dumps({'cases':results,'escaped_network':escaped,'paid_calls':0},indent=2));context.close();gate.set()
   browser.close()
 assert not escaped,escaped
 print('PASS',len(results),'cases; zero paid calls')
finally:gate.set();server.shutdown()
