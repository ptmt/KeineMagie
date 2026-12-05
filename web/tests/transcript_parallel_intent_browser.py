"""Both-language exact selection and sticky intent; all API writes are synthetic."""
from episode_fixture import Handler,PATH
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from playwright.sync_api import sync_playwright
import json,os
out=Path(os.environ['EVIDENCE_DIR']);out.mkdir(parents=True,exist_ok=True)
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start();results=[]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch();page=browser.new_page(viewport={'width':1280,'height':900});page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   page.goto(f'http://127.0.0.1:{server.server_port}'+PATH);page.locator('#episode-summary .episode-citation').first.wait_for()
   r=page.evaluate('''async()=>{
    const {createEpisodeView,transcriptSelection}=await import('/episode-view.mjs');const host=document.createElement('article');document.body.replaceChildren(host);const writes=[];
    const view=createEpisodeView({api:{request:(path,options)=>{if(options?.method==='POST')writes.push(options.body);return Promise.resolve(path.includes('/vocabulary')?{items:[]}:path.endsWith('/analysis')?{state:'completed',result:{}}:{cefr:'B1'});}}});
    const job={id:'Synthetic_intent',title:'Synthetic',source_language:'de',target_language:'ru',state:'completed',segments:[{start:0,end:3,text:'😀 Café Echo Echo,',translation:'😀 Кафе́ Повтор Повтор,'},{start:3,end:6,text:'weiter',translation:'дальше'},{start:6,end:9,text:'bis morgen.',translation:'до завтра.'}]};const before=JSON.stringify(job);
    const wait=()=>new Promise(r=>setTimeout(r,50));view.identity({user:{id:'fixture'}});view.render(host,job);await wait();host.querySelector('#episode-tab-transcript').click();await wait();
    const select=async(field,start,end,last=0)=>{const a=host.querySelector(`[data-transcript-text="${field}"][data-segment="0"]`),b=host.querySelector(`[data-transcript-text="${field}"][data-segment="${last}"]`);const range=document.createRange();range.setStart(a.firstChild,start);range.setEnd(b.firstChild,end);getSelection().removeAllRanges();getSelection().addRange(range);await wait();return transcriptSelection(host);};
    const emoji=[];const probe=document.createElement('div');document.body.append(probe);
    for(const [field,word] of [['text','Echo'],['translation','Повтор']]){probe.innerHTML=`<span data-transcript-text="${field}" data-segment="4">👩‍💻 ${word} <mark>👩‍💻</mark> ${word}</span>`;const range=document.createRange();range.selectNodeContents(probe.querySelector('mark'));getSelection().removeAllRanges();getSelection().addRange(range);emoji.push(transcriptSelection(probe));}probe.remove();
    const highlighted=[];
    for(const [field,term] of [['text','Echo'],['translation','Повтор']]){
     const input=host.querySelector('#episode-find');input.value=term;input.dispatchEvent(new Event('input'));
     const mark=host.querySelector(`[data-transcript-text="${field}"]`).querySelectorAll('mark')[1];const range=document.createRange();range.selectNodeContents(mark);getSelection().removeAllRanges();getSelection().addRange(range);await wait();highlighted.push(transcriptSelection(host));
    }
    host.querySelector('#episode-find').value='';host.querySelector('#episode-find').dispatchEvent(new Event('input'));
    const exact=[];for(const [field,start,end] of [['text',14,18],['translation',16,22],['text',3,8],['translation',3,8]])exact.push(await select(field,start,end));
    const details=host.querySelector('#episode-controls-0 details');details.open=true;await wait();const form=details.querySelector('form');
    const translationContext=form.textContent.includes(job.segments[0].text)&&form.querySelector('button[type=submit]').disabled;
    // Existing open form must react to a later multi-member selection.
    const crossing=await select('translation',3,3,2);const disabled=form.querySelector('button[type=submit]').disabled;
    form.querySelector('input').value='Echo';form.querySelector('input').dispatchEvent(new Event('input'));getSelection().removeAllRanges();await wait();
    form.dispatchEvent(new Event('submit',{cancelable:true}));await wait();const sticky=writes.length===0&&form.querySelector('button[type=submit]').disabled;
    details.open=false;await wait();details.open=true;await wait();const reopened=details.querySelector('form button[type=submit]').disabled;
    const clear=details.querySelector('[data-clear-selection]');const explicit=!!clear;if(clear){clear.click();await wait();}
    const activeForm=details.querySelector('form');activeForm.querySelector('input').value='Echo';activeForm.dispatchEvent(new Event('submit',{cancelable:true}));await wait();
    const sourceWrite=explicit&&writes.length===1&&writes[0].term==='Echo'&&writes[0].quote===job.segments[0].text&&writes[0].segment_id===0;
    return {highlighted,emoji,exact,translationContext,crossing,disabled,sticky,reopened,explicit,sourceWrite,immutable:JSON.stringify(job)===before,writes};
   }''')
   page.evaluate('''async()=>{const el=document.querySelector('[data-transcript-text="translation"]');const range=document.createRange();range.setStart(el.firstChild,16);range.setEnd(el.firstChild,22);getSelection().removeAllRanges();getSelection().addRange(range);document.querySelector('.episode-quote').open=true;await new Promise(r=>setTimeout(r,80));}''')
   page.screenshot(path=str(out/f'intent-{engine}.png'),full_page=True);results.append({'engine':engine,**r});browser.close()
finally:
 server.shutdown();(out/'results.json').write_text(json.dumps(results,indent=2,ensure_ascii=False));print(json.dumps(results,ensure_ascii=False))
for r in results:
 assert r['highlighted']==[{'index':0,'field':'text','start':14,'end':18,'text':'Echo'},{'index':0,'field':'translation','start':16,'end':22,'text':'Повтор'}],r
 assert r['emoji']==[{'index':4,'field':'text','start':11,'end':16,'text':'👩‍💻'},{'index':4,'field':'translation','start':13,'end':18,'text':'👩‍💻'}],r
 assert r['exact']==[{'index':0,'field':'text','start':14,'end':18,'text':'Echo'},{'index':0,'field':'translation','start':16,'end':22,'text':'Повтор'},{'index':0,'field':'text','start':3,'end':8,'text':'Café'},{'index':0,'field':'translation','start':3,'end':8,'text':'Кафе́'}],r
 assert all(r[k] for k in ['translationContext','disabled','sticky','reopened','explicit','sourceWrite','immutable']),r
 assert r['crossing']=={'unsupported':True},r
