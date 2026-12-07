"""Selection provenance / refresh boundaries with real DOM UTF16 ranges."""
from episode_fixture import Handler,JOB,PATH
from http.server import ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright
import json
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch();page=browser.new_page()
   page.goto(f'http://127.0.0.1:{server.server_port}'+PATH+'?section=transcript');page.locator('#episode-segment-0').wait_for()
   page.locator('#episode-find').fill('Satz 2011. Guten Morgen.')
   assert '/ 1 ' in page.locator('#episode-find-count').inner_text()
   page.locator('#episode-find').press('Enter')
   assert page.evaluate('document.activeElement.id')=='episode-segment-2011'
   assert page.locator('#episode-segment-2011 mark').inner_text()=='Satz 2011.'
   assert page.locator('#episode-segment-2012 mark').inner_text()=='Guten Morgen.'
   assert page.locator('.episode-original>[id]').count()<=200
   page.locator('#episode-find').fill('')
   result=page.evaluate('''async()=>{
    const {transcriptSelection}=await import('/episode-view.mjs');
    const host=document.createElement('div');host.innerHTML='<span data-transcript-text="text" data-segment="7">😀 Echo <mark>Echo</mark> é</span> <span data-transcript-text="text" data-segment="8">weiter</span>';document.body.append(host);
    const source=host.firstChild,selection=getSelection(),range=document.createRange();range.setStart(source.querySelector('mark').firstChild,0);range.setEnd(source.querySelector('mark').firstChild,4);selection.removeAllRanges();selection.addRange(range);
    const exact=transcriptSelection(host,selection);
    range.setEnd(host.lastChild.firstChild,3);selection.removeAllRanges();selection.addRange(range);const crossing=transcriptSelection(host,selection);
    host.remove();return {exact,crossing};
   }''')
   assert result['exact']=={'index':7,'field':'text','start':8,'end':12,'text':'Echo'},result
   assert result['crossing']=={'unsupported':True},result
   refresh=page.evaluate('''async()=>{
    const {createEpisodeView}=await import('/episode-view.mjs');const host=document.createElement('article');document.body.append(host);let release;
    const calls=[];let changed=false;const view=createEpisodeView({api:{request:(path,options)=>{calls.push([path,options]);return options?.method==='PUT'?new Promise(r=>release=r):changed&&path.endsWith('/analysis')?new Promise(()=>{}):Promise.resolve(path.includes('/vocabulary')?{items:[]}:path.endsWith('/analysis')?{state:'completed',result:{narrative:[{text:'OLD_SOURCE_RESULT'}]}}:{cefr:'B1'});}}});
    const job=text=>({id:'Synthetic_refresh',title:'Synthetic refresh',transcript_units:[{id:'synthetic-unit',kind:'canonical-v1',segment_ids:[0]}],source_language:'de',target_language:'ru',state:'completed',segments:[{start:0,end:3,text,translation:'Перевод.'}],coverage:{favorite_segment_ids:[]}});
    view.identity({user:{id:'fixture'}});view.render(host,job('Alter Text.'));await new Promise(r=>setTimeout(r,40));host.querySelector('#episode-star-0').click();await new Promise(r=>setTimeout(r,20));
    changed=true;view.render(host,job('Neuer Text.'));release({favorite:true});await new Promise(r=>setTimeout(r,40));
    const unlocked=!host.querySelector('#episode-star-0').disabled, readbacks=calls.filter(([path])=>path==='/v1/podcasts/Synthetic_refresh').length;
    const stale=host.textContent.includes('OLD_SOURCE_RESULT');const exact=host.querySelector('[data-transcript-text=text]').textContent;view.dispose();host.remove();return {unlocked,readbacks,exact,stale};
   }''')
   assert refresh=={'unlocked':True,'readbacks':0,'exact':'Neuer Text.','stale':False},refresh
   stability=page.evaluate('''async()=>{
    const {createEpisodeView}=await import('/episode-view.mjs');const host=document.createElement('article');document.body.append(host);
    let writes=0;const view=createEpisodeView({api:{request:(path,options)=>{if(options?.method==='POST')writes++;return Promise.resolve(path.includes('/vocabulary')?{items:[]}:path.endsWith('/analysis')?{state:'completed',result:{}}:{cefr:'B1'});}}});
    const job={id:'Synthetic_stability',title:'Synthetic',source_language:'de',target_language:'ru',state:'completed',segments:[{start:0,end:3,text:'😀 Echo Echo,',translation:'Перевод'},{start:3,end:6,text:'weiter geht es.',translation:'Далее.'}],coverage:{favorite_segment_ids:[]}};
    view.identity({user:{id:'fixture'}});view.render(host,job);await new Promise(r=>setTimeout(r,40));
    host.querySelector('#episode-tab-transcript').click();await new Promise(r=>setTimeout(r,40));
    const find=host.querySelector('#episode-find');find.value='Echo';find.dispatchEvent(new Event('input'));
    const span=host.querySelector('#episode-segment-0'),mark=span.querySelectorAll('mark')[1];
    const range=document.createRange();range.selectNodeContents(mark);getSelection().removeAllRanges();getSelection().addRange(range);
    view.render(host,{...job,coverage:{favorite_segment_ids:[1]}});
    const retained=getSelection().toString()==='Echo'&&span===host.querySelector('#episode-segment-0');
    const details=host.querySelector('#episode-controls-0 details');details.open=true;await new Promise(r=>setTimeout(r,20));
    const form=details.querySelector('form'),selected=form.querySelector('input').value==='Echo'&&form.dataset.selectionStart==='8'&&form.dataset.selectionEnd==='12';
    const editedInput=form.querySelector('input');editedInput.value='Echo,';editedInput.dispatchEvent(new Event('input'));const edited=form.dataset.selectionStart==='8'&&form.dataset.selectionEnd==='12'&&editedInput.readOnly;form.querySelector('[data-clear-selection]').click();
    details.open=false;form.remove();await new Promise(r=>setTimeout(r,20));
    const crossing=document.createRange();crossing.setStart(span.firstChild.firstChild,0);crossing.setEnd(host.querySelector('#episode-segment-1').firstChild.firstChild,3);getSelection().removeAllRanges();getSelection().addRange(crossing);
    details.open=true;await new Promise(r=>setTimeout(r,20));const blocked=details.querySelector('form button').disabled;details.querySelector('input').value='Echo';details.querySelector('form').dispatchEvent(new Event('submit',{cancelable:true}));await new Promise(r=>setTimeout(r,20));const noUnsupportedWrite=writes===0;
    details.open=false;getSelection().removeAllRanges();await new Promise(r=>setTimeout(r,20));details.open=true;await new Promise(r=>setTimeout(r,20));const stillBlocked=details.querySelector('form button').disabled;details.querySelector('[data-clear-selection]').click();const groupedStillBlocked=details.querySelector('form button').disabled;const bounded=document.createRange();bounded.selectNodeContents(mark);getSelection().removeAllRanges();getSelection().addRange(bounded);document.dispatchEvent(new Event('selectionchange'));const retry=stillBlocked&&groupedStillBlocked&&!details.querySelector('form button').disabled;
    view.dispose();host.remove();return {retained,selected,blocked,retry,edited,noUnsupportedWrite};
   }''')
   assert stability=={'retained':True,'selected':True,'blocked':True,'retry':True,'edited':True,'noUnsupportedWrite':True},stability

   pending_reads=page.evaluate('''async()=>{
    const {createEpisodeView}=await import('/episode-view.mjs');const host=document.createElement('article');document.body.append(host);const reads=[];
    const view=createEpisodeView({api:{request:path=>path.endsWith('/analysis')?new Promise(r=>reads.push(r)):Promise.resolve(path.includes('/vocabulary')?{items:[]}:{cefr:'B1'})}});
    const job=text=>({id:'Synthetic_reads',title:'Synthetic',source_language:'de',target_language:'ru',state:'completed',segments:[{start:0,end:3,text,translation:'Перевод.'}]});
    const wait=()=>new Promise(r=>setTimeout(r,30));view.identity({user:{id:'fixture'}});view.render(host,job('Alt.'));await wait();view.render(host,job('Neu.'));await wait();const count=reads.length;
    reads[0]({state:'completed',result:{narrative:[{text:'LATE_OLD_SOURCE'}]}});if(reads[1])reads[1]({state:'completed',result:{}});await wait();const stale=host.textContent.includes('LATE_OLD_SOURCE');view.dispose();host.remove();return {count,stale};
   }''')
   assert pending_reads=={'count':2,'stale':False},pending_reads
   print(json.dumps({'engine':engine,'result':result,'refresh':refresh,'stability':stability,'pending_reads':pending_reads}));browser.close()
finally:server.shutdown()
