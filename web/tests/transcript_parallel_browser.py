"""Actual shipped app, synthetic loopback APIs only; no owner data or generation."""
from episode_fixture import Handler, JOB, PATH, STATE
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright
import json, os
OUT=Path(os.environ['EVIDENCE_DIR']); OUT.mkdir(parents=True,exist_ok=True)
MODE=os.environ.get('MODE','after')
texts=[('Wir sprechen heute über Sprache,','Сегодня мы говорим о языке,'),('weil sie uns im Alltag verbindet.','потому что он связывает нас в повседневной жизни.'),('Danach gehen wir gemeinsam hinaus','Затем мы вместе выходим на улицу'),('und schauen uns die Stadt an.','и осматриваем город.')]
if os.environ.get('LONG'):
 texts=[(s+' Wir betrachten gemeinsam die vielfältigen Möglichkeiten unserer täglichen Verständigung,',t+' Мы внимательно рассматриваем разнообразные возможности повседневного общения,') if i%2==0 else (s,t) for i,(s,t) in enumerate(texts)]
JOB['segments']=[dict(start=30+i*3,end=33+i*3,text=s,translation=t) for i,(s,t) in enumerate(texts)]
JOB['coverage']={'favorite_segment_ids':[1],'favorite_passages':1,'passage_revision':1}
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start();origin=f'http://127.0.0.1:{server.server_port}'
results=[]
try:
 with sync_playwright() as p:
  for engine in os.environ.get('BROWSERS','chromium,webkit').split(','):
   browser=getattr(p,engine).launch()
   for width in [320,375,768,1280]:
    for theme in ['light','dark']:
     for scale in [1,2]:
      context=browser.new_context(viewport={'width':width//scale,'height':900//scale},device_scale_factor=scale,color_scheme=theme)
      page=context.new_page(); errors=[];blocked=[]
      page.on('pageerror',lambda e: errors.append(str(e)))
      def guard(route):
       if route.request.url.startswith(origin+'/') and route.request.method=='GET':route.continue_()
       else:blocked.append(route.request.url);route.abort()
      page.route('**/*',guard);page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
      page.goto(origin+PATH+'?section=transcript');page.locator('#episode-segment-0').wait_for();page.locator('#episode-segment-0').scroll_into_view_if_needed()
      page.wait_for_function("()=>[...document.querySelectorAll('main>section:not([hidden])')].every(e=>Number(getComputedStyle(e).opacity)===1)")
      name=f'{MODE}-{engine}-{width}-{theme}-{scale}x'
      page.screenshot(path=str(OUT/(name+'.png')),full_page=True)
      if MODE!='before':
       groups=page.locator('.episode-paragraph');assert groups.count()==2, 'four clauses must form two sentence groups'
       group=groups.first
       assert group.locator('time').first.inner_text()=='0:30–0:36'
       source=group.locator('.episode-original');target=group.locator('.episode-translated')
       assert source.inner_text()==' '.join(s for s,t in texts[:2])
       assert target.inner_text()==' '.join(t for s,t in texts[:2])
       a=source.bounding_box();b=target.bounding_box()
       if width//scale>=600:assert b['x']>=a['x']+a['width'] and abs(a['y']-b['y'])<2
       else:assert b['y']>=a['y']+a['height']
       assert source.evaluate('e=>getComputedStyle(e).fontSize')=='18px'
       for star in group.locator('button[aria-pressed]').all():
        box=star.bounding_box();assert box['width']>=44 and box['height']>=44
       assert page.locator('#episode-star-0').get_attribute('aria-pressed')=='false'
       assert page.locator('#episode-star-1').get_attribute('aria-pressed')=='true'
       assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),(name,page.evaluate("[...document.querySelectorAll('body *')].filter(e=>e.getBoundingClientRect().right>innerWidth+1&&!e.closest('[hidden]')).map(e=>[e.tagName,e.className,e.getBoundingClientRect().right])"))
      assert not errors and not blocked,(errors,blocked)
      results.append({'name':name,'css_width':width//scale,'density':scale,'zoom':'viewport/density emulation, not browser zoom','result':'PASS'})
      (OUT/'results.json').write_text(json.dumps(results,indent=2));context.close()
   browser.close()
 print(json.dumps({'mode':MODE,'cases':len(results),'result':'PASS'}))
finally:server.shutdown()
