"""Boundary navigation and highlight coverage against synthetic immutable data."""
from episode_fixture import Handler,PATH
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from playwright.sync_api import sync_playwright
import json,os
out=Path(os.environ['EVIDENCE_DIR']);out.mkdir(parents=True,exist_ok=True)
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
results=[]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch();page=browser.new_page(viewport={'width':1280,'height':900})
   page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   page.goto(f'http://127.0.0.1:{server.server_port}'+PATH+'?section=transcript');page.locator('#episode-segment-0').wait_for()
   result=page.evaluate('''async()=>{
    const {createEpisodeView}=await import('/episode-view.mjs');const host=document.createElement('article');document.body.replaceChildren(host);
    const view=createEpisodeView({api:{request:path=>Promise.resolve(path.includes('/vocabulary')?{items:[]}:path.endsWith('/analysis')?{state:'completed',result:{}}:{cefr:'B1'})}});
    const segments=Array.from({length:2113},(_,i)=>({start:i*3,end:i*3+3,text:'clause '+i,translation:'фраза '+i}));
    for(const i of [99,1999]){segments[i].text='boundary';segments[i+1].text='complete end.';segments[i].translation='граница';segments[i+1].translation='полный конец.';}
    segments[0].text='😀 Café Café Echo Echo Echo';segments[0].translation='😀 Café Café Повтор Повтор Повтор';
    const before=JSON.stringify(segments);const job={id:'Synthetic_search',title:'Synthetic',source_language:'de',target_language:'ru',state:'completed',segments};
    const wait=()=>new Promise(r=>setTimeout(r,40));view.identity({user:{id:'fixture'}});view.render(host,job);await wait();host.querySelector('#episode-tab-transcript').click();await wait();
    const search=q=>{const input=host.querySelector('#episode-find');input.value=q;input.dispatchEvent(new Event('input'));};
    const next=d=>host.querySelector(`[data-match-direction="${d}"]`).click();
    const checks=[];
    for(const q of ['boundary complete','граница полный']){search(q);for(const index of [99,1999,99]){next(1);checks.push({index,mounted:[index,index+1].every(i=>!!host.querySelector('#episode-segment-'+i)),marks:[index,index+1].every(i=>!!host.querySelector(`[data-segment="${i}"] mark`)),count:host.querySelectorAll('.episode-original>[id]').length,anchor:host.querySelector('#episode-segment-'+index)?.closest('li').id});}next(-1);checks.push({previous:document.activeElement.id==='episode-segment-1999'});}
    search('complete end.');next(1);next(1);const clipped=host.querySelector('#episode-segment-2000').closest('li');
    const stableAnchor=clipped.id==='episode-paragraph-1997';
    search('boundary complete');next(-1);const stableNode=clipped===host.querySelector('#episode-segment-2000').closest('li');
    search('boundary complete');next(1);next(1);next(1);history.back();await wait();await wait();
    const historyComplete=[1999,2000].every(i=>!!host.querySelector('#episode-segment-'+i));
    search('Echo Echo');next(1);const overlap=host.querySelector('#episode-find-count').textContent.includes('1 / 2')&&host.querySelector('#episode-segment-0 mark').textContent==='Echo Echo Echo';next(1);const second=host.querySelector('#episode-find-count').textContent.includes('2 / 2');
    search('Café');const canonical=host.querySelectorAll('[data-segment="0"] mark').length===4;
    const immutable=JSON.stringify(segments)===before;
    view.render(host,{...job,id:'Synthetic_prefix'});await wait();host.querySelector('#episode-tab-transcript').click();
    const prefix=[];for(const size of [100,200,300]){if(size>100)host.querySelector('[data-transcript-more]').click();const ids=[...host.querySelectorAll('.episode-original>[id]')].map(e=>Number(e.id.split('-').at(-1)));prefix.push(ids.length===size&&ids.every((id,i)=>id===i));}
    return {checks,overlap,second,canonical,immutable,historyComplete,prefix,stableAnchor,stableNode};
   }''')
   page.locator('#episode-segment-0').scroll_into_view_if_needed();page.screenshot(path=str(out/f'search-{engine}.png'),full_page=True)
   results.append({'engine':engine,**result});browser.close()
finally:
 server.shutdown();(out/'results.json').write_text(json.dumps(results,indent=2));print(json.dumps(results))
assert all(r['overlap'] and r['second'] and r['canonical'] and r['immutable'] and r['historyComplete'] and r['stableAnchor'] and r['stableNode'] and all(r['prefix']) and all(c.get('previous', c.get('mounted',False) and c.get('marks',False) and c.get('count',999)<400) for c in r['checks']) for r in results),results
