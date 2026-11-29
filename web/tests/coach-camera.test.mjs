import test from 'node:test';
import assert from 'node:assert/strict';
import {createPhotoDraft} from '../coach-camera.mjs';
import {createCoachState} from '../coach-state.mjs';

test('photo preparation cannot attach to a replacement owner; removal fences old completion',async()=>{
 let resolve;const draft=createPhotoDraft(()=>new Promise(r=>resolve=r),()=>{});
 draft.identity('a');const pending=draft.select({});draft.identity('b');resolve('old');await pending;assert.equal(draft.value,null);
 const next=draft.select({});draft.clear();resolve('removed');await next;assert.equal(draft.value,null);
});
test('literal question and photo use same stable dispatch identity on unknown retry',async()=>{
 const draft=createPhotoDraft(async()=> 'real-synthetic-encoded-bytes',()=>{});draft.identity('a');await draft.select({});
 const requests=[];const state=createCoachState({request:async(_,options)=>{requests.push(options.body);throw new TypeError('synthetic uncertain transport');}},()=>{},()=>{},()=> 'en');
 state.identity({user:{id:'a'}});
 const photo=draft.submission('  literal  ');
 await state.act('message','  literal  ','',photo);await state.act('message','  literal  ','',draft.submission('  literal  '));
 assert.equal(requests.length,2);assert.equal(requests[0].image,'real-synthetic-encoded-bytes');assert.equal(requests[0].text,'  literal  ');assert.equal(requests[0].request_id,requests[1].request_id);
 assert.throws(()=>draft.submission('changed'),/Remove/);
});
test('photo expires from open preview as well as request',async()=>{
 let now=100;const draft=createPhotoDraft(async()=> 'synthetic',()=>{},()=>now);draft.identity('a');await draft.select({});now+=86400001;assert.equal(draft.value,null);assert.equal(draft.submission('question'),null);
});

test('owner photo draft restores exact text and stable request after reload',async()=>{
 const saved=new Map();const storage={save:async(k,v)=>saved.set(k,structuredClone(v)),load:async k=>saved.get(k),remove:async k=>saved.delete(k)};
 let restored='';const a=createPhotoDraft(async()=> 'normalized-synthetic',()=>{},()=>100,storage);
 await a.identity('a');await a.select({});a.text('  draft  ');const sent=a.submission('  draft  ');await a.flush();
 const b=createPhotoDraft(async()=>'',()=>{},()=>200,storage,text=>restored=text);await b.identity('a');
 assert.equal(restored,'  draft  ');assert.equal(b.value.data,'normalized-synthetic');assert.equal(b.submission('  draft  ').request_id,sent.request_id);
 b.clear();await b.flush();assert.equal(saved.size,0);
});

test('photo draft storage failure is visible before dispatch flush and keeps the literal pair',async()=>{
 const store={load:async()=>null,remove:async()=>{},save:async()=>{throw new Error('synthetic disk full');}};
 const draft=createPhotoDraft(async()=> 'synthetic',()=>{},()=>100,store);await draft.identity('a');
 await assert.rejects(draft.select({}),/disk full/);assert.equal(draft.value.data,'synthetic');draft.text(' literal ');
 await assert.rejects(draft.flush(),/disk full/);
});

test('missing browser decoder fails closed before photo persistence',async()=>{
 const {preparePhoto}=await import('../coach-camera.mjs');
 const old=globalThis.createImageBitmap;delete globalThis.createImageBitmap;
 try {
  const bytes=Uint8Array.from(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aXjUAAAAASUVORK5CYII=','base64'));
  const saved=[];const draft=createPhotoDraft(preparePhoto,()=>{},()=>100,{load:async()=>null,remove:async()=>{},save:async(...args)=>saved.push(args)});
  await draft.identity('owner');
  await assert.rejects(draft.select({type:'image/png',size:bytes.length,arrayBuffer:async()=>bytes.buffer}),/Photo preparation unavailable/);
  assert.equal(draft.value,null);assert.equal(saved.length,0);
 }finally{globalThis.createImageBitmap=old;}
});

for(const change of ['remove','replace','expire'])test(`${change} during awaited persistence prevents photo dispatch`,async()=>{
 let now=100,release,hold=false;const stored=new Map();
 const storage={load:async k=>stored.get(k),remove:async k=>stored.delete(k),save:async(k,v)=>{if(hold)await new Promise(r=>release=r);stored.set(k,structuredClone(v));}};
 const draft=createPhotoDraft(async file=>file,()=>{},()=>now,storage);await draft.identity('a');await draft.select('first');
 hold=true;const attachment=draft.submission('literal');
 let calls=0;const sending=draft.dispatch(attachment,()=>{calls++;return true;});
 while(!release)await new Promise(r=>setImmediate(r));
 if(change==='remove')draft.clear();
 let replacement;if(change==='replace'){hold=false;replacement=draft.select('second');await Promise.resolve();}
 if(change==='expire')now+=86400001;
 hold=false;release();await sending;await replacement;assert.equal(calls,0);
});

test('photo reload replays the complete durable request despite locale change',async()=>{
 const records=new Map();const storage={save:async(k,v)=>records.set(k,JSON.stringify(v)),load:async k=>records.has(k)?JSON.parse(records.get(k)):null,remove:async k=>records.delete(k)};
 let locale='fr-CA';const bodies=[];const api={request:async(_,o)=>{bodies.push(structuredClone(o.body));throw new TypeError('lost acknowledgement');}};
 const first=createPhotoDraft(async()=> 'normalized',()=>{},()=>100,storage);await first.identity('owner');await first.select({});
 const state=createCoachState(api,()=>{},()=>{},()=>locale);state.identity({user:{id:'owner'}});
 const attachment=first.submission('  literal  ',locale);await first.dispatch(attachment,()=>state.act('message','  literal  ','',attachment));
 locale='de';const restored=createPhotoDraft(async()=>'',()=>{},()=>200,storage);await restored.identity('owner');
 const retry=restored.submission('  literal  ',locale);await restored.dispatch(retry,()=>state.act('message','  literal  ','',retry));
 assert.equal(bodies.length,2);assert.equal(bodies[0].locale,'fr-CA');assert.deepEqual(bodies[1],bodies[0]);
 const record=JSON.parse([...records.values()][0]);assert.deepEqual(record.request,bodies[0]);
});
