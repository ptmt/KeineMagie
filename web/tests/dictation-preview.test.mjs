import test from 'node:test';
import assert from 'node:assert/strict';
import {fixture,record,tick} from './dictation-mount-fixture.mjs';

const fresh=()=>({...record(),language:'de',ready:[],playback_policy_version:2,pacing:{repeats:3,gap_seconds:3},playback:{cursor:0}});
const original='Guten Morgen.', translation='Доброе утро.';
async function openPreview(getPreview, value=fresh()){
 const f=fixture({request:async(path,options)=>{
  if(path.endsWith('/preview'))return getPreview(options);
  if(path.includes('/audio/'))return {ready:true};
  return path.endsWith('/one')?structuredClone(value):{items:[{id:value.id,title:value.title}]};
 }});
 f.media[0].paused=true;
 await f.start();
 await f.click('Test one');
 return f;
}

test('saved translation is shown once without revealing, preparing, or saving either text in the draft cache',async()=>{
 const f=await openPreview(()=>({text:original,translation}));
 f.controller.localize();
 const preview=f.host.all().find(e=>e.className==='dictation-preview');
 assert.equal(preview.all().find(e=>e.lang==='de').textContent,original);
 assert.equal(preview.all().find(e=>e.lang==='ru').textContent,translation);
 assert.equal(f.requests.filter(r=>r.path.endsWith('/preview')).length,1);
 assert.ok(f.requests.every(r=>!r.method));
 assert.doesNotMatch(JSON.stringify(f.writes),/Guten Morgen|Доброе утро/);
 assert.ok(!f.host.all().some(e=>e.getAttribute('aria-label')==='What you heard'));
 await f.click('More options');
 await f.click('Write without audio');
 assert.ok(f.requests.every(r=>!r.method));
 const draft=f.host.all().find(e=>e.getAttribute('aria-label')==='What you heard');
 draft.value='Gut';draft.oninput();
 assert.doesNotMatch(f.host.textContent,/Guten Morgen|Доброе утро/);
 f.controller.identity(null);
});

for(const leave of ['Prepare audio','History','logout']){
 test('late translation is discarded on '+leave,async()=>{
  let resolve,signal;
  const f=await openPreview(options=>{
   if(!options.method)return {text:original,can_translate:true};
   signal=options.signal;
   return new Promise(done=>{resolve=done});
  });
  assert.match(f.host.textContent,/Guten Morgen/);
  if(leave==='logout')f.controller.identity(null);
  else await f.click(leave);
  assert.equal(signal.aborted,true);
  resolve({translation});await tick();f.controller.localize();
  assert.doesNotMatch(f.host.textContent,/Guten Morgen|Доброе утро/);
  if(leave==='Prepare audio')assert.ok(f.button('Play'));
  f.controller.identity(null);
 });
}

test('a translation failure leaves the original and audio available, retry is explicit',async()=>{
 let posts=0;
 const f=await openPreview(({method})=>{
  if(!method)return {text:original,can_translate:true};
  if(++posts===1)throw Error('offline');
  return {translation};
 });
 f.controller.localize();
 assert.equal(posts,1);
 assert.match(f.host.textContent,/Guten Morgen/);
 assert.match(f.host.textContent,/Translation unavailable/);
 assert.equal(f.button('Prepare audio').disabled,false);
 await f.click('Try again');
 assert.equal(posts,2);
 assert.match(f.host.textContent,/Доброе утро/);
 f.controller.identity(null);
});

test('resumed, prepared, assisted and checked attempts never fetch a preview',async()=>{
 for(const data of [{draft:'Gut'},{ready:[0]},{assisted:true},{checked:true},{playback:{whole_starts:1,cursor:0}}]){
  const f=await openPreview(()=>({text:original,translation}),{...fresh(),...data});
  assert.equal(f.requests.some(r=>r.path.endsWith('/preview')),false);
  f.controller.identity(null);
 }
});
