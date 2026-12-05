"""Current Recommendations pipeline, synthetic in-memory API, no provider."""
from episode_fixture import Handler,PATH
from http.server import ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright
import json
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch();page=browser.new_page()
   page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   page.goto(f'http://127.0.0.1:{server.server_port}'+PATH);page.locator('#episode-summary .episode-citation').first.wait_for()
   result=page.evaluate('''async()=>{
    const {createEpisodeView}=await import('/episode-view.mjs');const host=document.createElement('article');document.body.append(host);const pending=[];let posts=0,savedSteps=0;
    const state=completed=>({state:completed===2?'completed':'pending',completed_steps:completed,estimate:{remaining_requests:2-completed,total_requests:2,completed_requests:completed},...(completed===2?{result:{narrative:[{text:'Synthetic completed analysis.'}]}}:{})});
    const view=createEpisodeView({api:{request:(path,options)=>options?.method==='POST'?(posts++,new Promise(r=>pending.push(r))):Promise.resolve(path.includes('/vocabulary')?{items:[]}:path.endsWith('/analysis')?state(savedSteps):{cefr:'B1'})}});
    const job={id:'Synthetic_progress',title:'Synthetic',source_language:'de',target_language:'ru',state:'completed',segments:[{start:0,end:3,text:'Guten Morgen,','translation':'Доброе утро,'},{start:3,end:6,text:'wir sprechen.','translation':'мы говорим.'}],coverage:{favorite_segment_ids:[]}};
    const wait=()=>new Promise(r=>setTimeout(r,40));view.identity({user:{id:'fixture'}});view.render(host,job);await wait();
    host.querySelector('#episode-tab-recommendations').click();[...host.querySelectorAll('#episode-recommendations button')].find(e=>e.textContent==='Generate analysis').click();await wait();
    host.querySelector('#episode-tab-transcript').click();const panel=host.querySelector('#episode-transcript'),source=host.querySelector('#episode-segment-0');
    const details=host.querySelector('details.episode-quote');details.open=true;await wait();const input=details.querySelector('input');input.value='Morgen';input.focus();input.setSelectionRange(1,4);
    savedSteps=1;pending.shift()(state(1));await wait();
    const progress=posts===2&&host.querySelector('#episode-recommendations').hidden&&host.querySelector('#episode-recommendations').textContent.includes('Generating analysis');
    view.render(host,{...job,coverage:{favorite_segment_ids:[1]}});await wait();
    const mounted=panel===host.querySelector('#episode-transcript')&&source===host.querySelector('#episode-segment-0')&&input===host.querySelector('.episode-quote input')&&input.value==='Morgen'&&input.selectionStart===1&&input.selectionEnd===4&&document.activeElement===input;
    savedSteps=2;pending.shift()(state(2));await wait();const complete=host.querySelector('#episode-summary').textContent.includes('Synthetic completed analysis.');
    for(const key of ['summary','transcript','recommendations'])host.querySelector('#episode-tab-'+key).click();await wait();const noRestart=posts===2;
    view.dispose();host.remove();return {progress,mounted,complete,noRestart,posts};
   }''')
   assert result=={'progress':True,'mounted':True,'complete':True,'noRestart':True,'posts':2},result
   print(json.dumps({'engine':engine,**result}));browser.close()
finally:server.shutdown()
