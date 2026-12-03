"""Actual web app, loopback-only synthetic API; no stores/provider calls."""
from episode_fixture import Handler, JOB, PATH, STATE
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright
import json, os, time

import episode_fixture
if os.environ.get('ASSET_ROOT'):episode_fixture.ROOT=Path(os.environ['ASSET_ROOT'])
OUT=Path(os.environ.get('EVIDENCE_DIR','docs/evidence/transcript-compact'))
OUT.mkdir(parents=True,exist_ok=True)
MODE=os.environ.get('MODE','layout')
if MODE in ['baseline-readable','layout']:JOB['segments']=JOB['segments'][:4]
JOB['coverage']={'favorite_segment_ids':[1], 'favorite_passages':1, 'passage_revision':1}
class Fixture(Handler):
 def mutate(self):
  if '/passages/' not in self.path:return super().mutate()
  body=json.loads(self.rfile.read(int(self.headers.get('Content-Length','0'))))
  STATE['calls'].append((self.command,self.path,body))
  if self.headers.get('X-CSRF-Token')!='fixture-csrf':return self.reply({},403)
  index=int(self.path.rsplit('/',1)[1]);ids=JOB['coverage']['favorite_segment_ids']
  if body['favorite'] and index not in ids:ids.append(index)
  if not body['favorite'] and index in ids:ids.remove(index)
  JOB['coverage']['favorite_passages']=len(ids)
  return self.reply({'job_id':JOB['id'],'segment_id':index,'favorite':body['favorite']})
 do_PUT=mutate
server=ThreadingHTTPServer(('127.0.0.1',0),Fixture)
Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'
results=[]
try:
 with sync_playwright() as p:
  for engine in os.environ.get('BROWSERS','chromium,webkit').split(','):
   browser=getattr(p,engine).launch()
   try:
    for width in [375,768,1280,1920]:
     for theme in ['light','dark']:
      for zoom in [1,2]:
       context=browser.new_context(viewport={'width':width//zoom,'height':900//zoom},device_scale_factor=zoom,color_scheme=theme,reduced_motion='reduce')
       page=context.new_page();errors=[];blocked=[]
       page.on('pageerror',lambda e:errors.append(str(e)))
       def guard(route):
        url=route.request.url
        if url.startswith(origin+'/') or urlsplit(url).scheme in ['blob','data']:route.continue_()
        else:blocked.append(urlsplit(url).netloc);route.abort()
       page.route('**/*',guard)
       page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
       page.goto(origin+PATH+'?section=transcript');page.locator('#episode-segment-0').wait_for(state='visible')
       # Browser-zoom equivalent: halve the CSS viewport and double pixel density.
       # Unlike CSS zoom this also exercises responsive media queries correctly.
       page.locator('#episode-segment-0').scroll_into_view_if_needed()
       row=page.locator('#episode-segment-0')
       geometry=row.evaluate('''e=>{const r=x=>x.getBoundingClientRect().toJSON();const s=e.querySelector('[data-transcript-text="text"]'),t=e.querySelector('.segment-translation'),b=e.querySelector('button[aria-pressed]');return {row:r(e),time:r(e.querySelector('time')),source:r(s),translation:r(t),star:r(b),sourceFont:getComputedStyle(s).fontSize,translationFont:getComputedStyle(t).fontSize,sourceText:s.textContent,translationText:t.textContent}}''')
       name=f'{MODE}-{engine}-{width}-{theme}-{zoom}x'
       page.screenshot(path=str(OUT/(name+'.png')),full_page=True)
       results.append({'name':name,'css_viewport':width//zoom,'pixel_scale':zoom,**geometry})
       (OUT/(MODE+'-geometry.json')).write_text(json.dumps(results,indent=2))
       page.screenshot(path=str(OUT/(name+'-viewport.png')))
       if not MODE.startswith('baseline'):
        assert row.locator('button[aria-pressed]').inner_text()=='☆','whole-passage action must be a star, without repeated Mark fragment text'
        assert geometry['star']['x']>geometry['time']['right']
        assert abs(geometry['star']['y']-geometry['time']['y'])<44
        assert geometry['source']['y']-geometry['time']['bottom']<=5
        assert geometry['translation']['y']-geometry['source']['bottom']<=5
        assert geometry['sourceFont']==geometry['translationFont']=='18px'
        assert geometry['star']['width']>=44 and geometry['star']['height']>=44
        assert row.locator('.episode-quote summary').inner_text()=='…','quote function stays in quiet existing disclosure'
        assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),(name,page.evaluate("({width:innerWidth,scroll:document.documentElement.scrollWidth,overflow:[...document.querySelectorAll('body *')].filter(e=>e.getBoundingClientRect().right>innerWidth+1&&!e.closest('[hidden]')).slice(0,20).map(e=>({tag:e.tagName,id:e.id,cls:e.className,right:e.getBoundingClientRect().right,width:e.getBoundingClientRect().width}))})"))
        assert geometry['sourceText']==JOB['segments'][0]['text'] and geometry['translationText']==JOB['segments'][0]['translation']
       assert not errors and not blocked,(errors,blocked)
       context.close()
   finally:browser.close()
 print(json.dumps({'mode':MODE,'screens':len(results),'result':'PASS'}))
finally:server.shutdown()
