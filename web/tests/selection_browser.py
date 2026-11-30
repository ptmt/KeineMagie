"""Actual app, loopback HTTP and synthetic API. No provider calls."""
from pathlib import Path
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from threading import Thread
import json
from playwright.sync_api import sync_playwright
root=Path(__file__).resolve().parents[1]
evidence=root.parent/'docs/evidence/km005-selection'
evidence.mkdir(parents=True,exist_ok=True)
class Handler(SimpleHTTPRequestHandler):
 def __init__(self,*a,**kw):super().__init__(*a,directory=str(root),**kw)
 def log_message(self,*a):pass
server=ThreadingHTTPServer(('127.0.0.1',0),Handler)
Thread(target=server.serve_forever,daemon=True).start()
origin='http://localhost:'+str(server.server_port)
checks=[]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch()
   for width,theme in [(1280,'light'),(1280,'dark'),(390,'light'),(390,'dark')]:
    context=browser.new_context(viewport={'width':width,'height':900},color_scheme=theme)
    page=context.new_page();posts=[];errors=[];failure=[True]
    page.on('pageerror',lambda e:errors.append(str(e)))
    original=dict(id='saved',text='лук лук',translation='😀 bow bow e\u0301',source_language='ru',target_language='de',instructions='',idioms=[],patterns=[],vocabulary=[])
    record=dict(original)
    def api(route):
     global record
     path=route.request.url.split(origin)[1]
     if path=='/v1/translation-followups':
      body=route.request.post_data_json;posts.append(body)
      if failure[0]:route.fulfill(status=502,json={'error':'synthetic failure'});return
      record={**record,'followups':[{**body,'answer':'Second occurrence','revised_text':'😀 bow arch e\u0301','revised_source_text':None}]}
      route.fulfill(status=201,json=record);return
     data={'/v1/web/config':dict(apple_available=False,pairing_available=True,csrf_token='fixture'),'/v1/web/session':dict(user=dict(id='A'),csrf_token='fixture',provider=dict(connected=True,status='connected',selected_model='fixture')),'/v1/provider':dict(connected=True,status='connected',selected_model='fixture'),'/v1/translations':dict(items=[record]),'/v1/podcasts':dict(items=[],worker_available=False),'/v1/podcasts/subscriptions':dict(items=[])}
     route.fulfill(json=data.get(path,{}))
    page.route('**/v1/**',api);page.goto(origin)
    page.locator('#history-list button').first.click()
    page.locator('#clarify-translation').click();page.locator('#followup-question').fill('separate draft')
    def select():
     page.locator('#result').evaluate("el=>{const r=document.createRange();r.setStart(el.firstChild,7);r.setEnd(el.firstChild,10);const s=getSelection();s.removeAllRanges();s.addRange(r);document.dispatchEvent(new Event('selectionchange'))}")
    select()
    page.locator('#clarify-selection').wait_for(state='visible',timeout=3000)
    assert not posts
    page.locator('#clarify-selection').click()
    assert page.locator('#translation-discussion').is_hidden(),'only one question composer should be visible'
    page.locator('#selection-question').fill('Why this word?')
    page.locator('#selection-question').evaluate("el=>{el.dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',isComposing:true,bubbles:true}));el.dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',metaKey:true,isComposing:true,bubbles:true}))}")
    assert not posts
    page.screenshot(path=str(evidence/f'{engine}-{width}-{theme}-question.png'))
    page.locator('#selection-question').press('Enter')
    assert not posts,'Enter must not translate or send implicitly'
    page.locator('#selection-cancel').click()
    assert page.evaluate('getSelection().toString()')=='bow'
    select();page.locator('#clarify-selection').click()
    page.locator('#selection-question').fill('Why this word?')
    page.locator('#selection-send').click()
    page.locator('#selection-status').filter(has_text='Could not send').wait_for(timeout=3000)
    assert page.locator('#selection-question').input_value()=='Why this word?'
    failure[0]=False;page.locator('#selection-send').click()
    page.wait_for_function("() => document.querySelectorAll('#followup-thread li').length===1")
    assert len(posts)==2 and posts[0]['question']=='Why this word?' and posts[0]['request_id']==posts[1]['request_id']
    assert posts[0]['selection']==dict(field='translation',unit='UTF-16',start=7,end=10,text='bow')
    assert page.locator('#followup-question').input_value()=='separate draft'
    assert page.locator('#result').text_content()==original['translation']
    assert '{"question"' not in page.locator('#followup-thread').inner_text()
    page.locator('#source-text').fill('newer draft');page.locator('#source-text').fill(original['text'])
    assert page.locator('[data-revision="0"]').is_disabled(),'edit+undo must fence apply'
    page.locator('#history-list button').first.click()
    assert page.locator('[data-revision="0"]').is_enabled()
    page.screenshot(path=str(evidence/f'{engine}-{width}-{theme}-proposal.png'))
    page.locator('[data-revision="0"]').click()
    assert page.locator('#result').text_content()=='😀 bow arch e\u0301'
    assert page.locator('#source-text').input_value()==original['text']
    assert not errors,errors
    assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
    checks.append(dict(engine=engine,width=width,theme=theme,posts=len(posts)))
    context.close()
   browser.close()
 print(json.dumps({'checks':checks,'fixture_only':True}))
 (evidence/'browser-results.json').write_text(json.dumps({'checks':checks,'fixture_only':True},indent=2))
finally:server.shutdown()
