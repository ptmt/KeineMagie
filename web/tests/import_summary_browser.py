"""Real episode module, synthetic API only; no provider access."""
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from pathlib import Path
from threading import Thread
import json, os
from playwright.sync_api import sync_playwright
ROOT=Path(__file__).resolve().parents[1]
OUT=Path(os.environ.get('SUMMARY_EVIDENCE','/Users/tinyserve/.hermes/cache/scratch/import-summary-evidence'));OUT.mkdir(parents=True,exist_ok=True)
class Handler(SimpleHTTPRequestHandler):
 def __init__(self,*a,**kw):super().__init__(*a,directory=str(ROOT),**kw)
 def log_message(self,*a):pass
 def do_GET(self):
  if self.path=='/harness':
   self.send_response(200);self.send_header('Content-Type','text/html');self.end_headers();self.wfile.write(b'<!doctype html><html lang="ru"><meta name="viewport" content="width=device-width"><link rel="stylesheet" href="/styles.css"><link rel="stylesheet" href="/podcasts.css"><link rel="stylesheet" href="/episode.css"><main style="max-width:1100px;margin:auto;padding:20px"><div id="host"></div></main></html>');return
  super().do_GET()
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
receipts=[]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch()
   for width,height in [(1280,900),(390,844)]:
    for theme in ['light','dark']:
     page=browser.new_page(viewport={'width':width,'height':height},color_scheme=theme);errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
     page.goto(f'http://127.0.0.1:{server.server_port}/harness')
     page.evaluate('''async()=>{
      const {setInterfaceLanguage}=await import('/i18n.mjs');setInterfaceLanguage('ru');
      const {createEpisodeView}=await import('/episode-view.mjs');window.posts=[];
      const api={request:async(path,options={})=>{if(options.method==='POST'){posts.push(path);return {state:'pending'}};if(path.endsWith('/analysis'))return {state:'pending',completed_steps:0,estimate:{total_requests:44,remaining_requests:44,completed_requests:0}};if(path.includes('/profiles/'))return {cefr:'unknown'};return {items:[]}}};
      window.job={id:'synthetic-job-000000001',title:'Montag ist frei',state:'completed',source_language:'de',target_language:'ru',segments:[{text:'Wir lernen gemeinsam.',translation:'Учимся вместе.',start:2,end:9}]};
      window.reader=createEpisodeView({api,refresh:async()=>{}});reader.identity({user:{id:'synthetic'},csrf_token:'synthetic'});window.mount=()=>reader.render(document.getElementById('host'),job);mount();
     }''')
     page.locator('#episode-summary button:enabled').first.wait_for()
     assert page.get_by_role('tab',name='Краткое Содержание',exact=True).count()==1
     text=page.locator('#episode-summary').inner_text()
     assert 'Осталось запросов' not in text and 'Сохранено этапов' not in text and 'личный аккаунт' not in text
     assert page.get_by_role('button',name='Копировать ссылку',exact=True).count()==0
     assert page.evaluate('posts.length')==0
     page.screenshot(path=str(OUT/f'{engine}-{width}-{theme}-absent.png'),full_page=True)
     page.get_by_role('button',name='Создать краткое содержание',exact=True).click()
     assert page.evaluate('posts')==['/v1/learning/episodes/synthetic-job-000000001/summary']
     page.evaluate("job.summary={state:'completed',result:{narrative:[{text:'Учимся вместе (lernen gemeinsam).',citations:[{segment_id:0,quote:'lernen gemeinsam'}]}],topics:[],recommendations:[]}};mount()")
     page.get_by_text('Учимся вместе (lernen gemeinsam).',exact=False).first.wait_for()
     page.screenshot(path=str(OUT/f'{engine}-{width}-{theme}-ready.png'),full_page=True)
     page.locator('.episode-citation').first.click()
     assert page.locator('#episode-tab-transcript').get_attribute('aria-selected')=='true'
     assert page.evaluate('posts.length')==1
     assert page.evaluate('document.documentElement.scrollWidth <= innerWidth'), 'horizontal overflow'
     assert not errors,errors
     receipts.append({'engine':engine,'width':width,'theme':theme,'posts':1,'screenshots':2});page.close()
   browser.close()
 print(json.dumps({'matrix':receipts,'evidence':str(OUT)}))
finally:server.shutdown()
