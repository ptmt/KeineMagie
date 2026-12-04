import test from 'node:test';
import assert from 'node:assert/strict';
import {createAPI,createPodcasts} from '../core.mjs';

test('API preserves Retry-After seconds and HTTP date for read throttles',async()=>{
 for(const header of ['23',new Date(Date.now()+30000).toUTCString()]) {
  const api=createAPI(async()=>new Response('{"error":"limited"}',{status:429,headers:{'Retry-After':header}}));
  await assert.rejects(api.request('/v1/podcasts'),e=>e.status===429 && e.retry_after>=23 && e.retry_after<=30);
 }
});

test('read 429 keeps list, coalesces retries, respects server window and stops on pause',async()=>{
 let now=0,limited=false,reads=0,serial=0;const timers=new Map();
 const lib=createPodcasts({now:()=>now,random:()=>0.5,schedule:(fn,delay)=>{timers.set(++serial,{fn,delay});return serial;},unschedule:id=>timers.delete(id),api:{request:async path=>{
  reads++; if(limited)throw Object.assign(new Error(),{status:429,retry_after:23});
  return {items:path.endsWith('subscriptions')?[{id:'f'}]:[{id:'j',state:'queued'}]};
 }}});
 try {
  lib.identity({user:{id:'a'}});await lib.activate('#podcasts');limited=true;await lib.load();
  assert.equal(lib.state.feeds[0].id,'f');assert.equal(lib.state.phase,'loaded');
  assert.equal(lib.state.readWaiting,true);assert.ok(lib.state.error,'real read failure retained internally');
  assert.equal(timers.size,1,'rate limit must schedule a bounded read retry');
  assert.ok([...timers.values()][0].delay>=23000);
  const count=reads;await Promise.all([lib.load(),lib.load(),lib.activate('#podcasts')]);assert.equal(reads,count,'route/reload cannot bypass cooldown');
  now=24000;limited=false;const [id,tick]=timers.entries().next().value;timers.delete(id);await tick.fn();
  assert.equal(lib.state.error,'');assert.equal(reads,count+2);
  lib.pause();assert.equal(timers.size,0);assert.equal(lib.state.readWaiting,false);
 } finally {lib.dispose();}
});

test('detail GETs share a flight and 401 wins over sibling 429, with no retry under next owner',async()=>{
 let release,reads=0;const timers=new Map();
 const lib=createPodcasts({schedule:(fn,d)=>{timers.set(1,fn);return 1;},unschedule:id=>timers.delete(id),api:{request:path=>{
  reads++;return new Promise(r=>release=r);
 }}});
 lib.identity({user:{id:'a'}});
 const a=lib.detail('j'),b=lib.detail('j');assert.equal(reads,1);
 release({id:'j',state:'completed'});await Promise.all([a,b]);lib.dispose();
 const other=createPodcasts({schedule:(fn,d)=>{timers.set(1,fn);return 1;},unschedule:id=>timers.delete(id),api:{request:async path=>{throw Object.assign(new Error(),{status:path.endsWith('subscriptions')?429:401,retry_after:20});}}});
 other.identity({user:{id:'a'}});await other.activate('#podcasts');await Promise.resolve();
 assert.equal(other.state.phase,'guest');assert.equal(timers.size,0);assert.deepEqual(other.state.jobs,[]);other.dispose();
});

test('a dequeued retry cannot read or rearm after pause, owner change or pending cancellation',async()=>{
 for(const boundary of ['pause','owner','cancel']) {
  let tick,calls=0,releaseCancel;const lib=createPodcasts({random:()=>0,schedule:fn=>{tick=fn;return 1;},unschedule:()=>{},api:{request:async(path,opts={})=>{
   calls++;if(opts.method==='POST')return new Promise(r=>releaseCancel=r);
   throw Object.assign(new Error(),{status:429,retry_after:0});
  }}});
  lib.identity({user:{id:'a'}});await lib.activate('#podcasts');const stale=tick;
  let pending;
  assert.equal(lib.state.readWaiting,true);
  if(boundary==='pause')lib.pause();
  if(boundary==='owner')lib.identity({user:{id:'b'}});
  if(boundary==='cancel')pending=lib.jobAction('j','cancel');
  assert.equal(lib.state.readWaiting,false,`${boundary} must remove retry promise`);
  const before=calls;await stale();assert.equal(calls,before,`${boundary} must fence dequeued timer`);
  if(pending){const prior=tick;releaseCancel({id:'j',state:'canceled'});await pending;assert.equal(tick,prior,'settled cancel must not rearm read retry');assert.equal(lib.state.readWaiting,false);}
  lib.dispose();
 }
});

test('late detail and library cannot restore queued state over a canceled job',async()=>{
 const releases=new Map();const lib=createPodcasts({api:{request:(path,opts={})=>new Promise(r=>releases.set(path+(opts.method||'GET'),r))}});
 lib.identity({user:{id:'a'}});const initial=lib.load(),detail=lib.detail('j');
 const cancel=lib.jobAction('j','cancel');releases.get('/v1/podcasts/j/cancelPOST')({id:'j',state:'canceled'});await cancel;
 releases.get('/v1/podcasts/subscriptionsGET')({items:[]});releases.get('/v1/podcastsGET')({items:[{id:'j',state:'queued'}]});
 releases.get('/v1/podcasts/jGET')({id:'j',state:'queued'});
 await assert.rejects(detail,{name:'AbortError'});await initial;assert.equal(lib.state.jobs[0].state,'canceled');lib.dispose();
});

test('401 headers clear private rows before a stalled error body or sibling throttle finishes',async()=>{
 let finish;const api=createAPI(async path=>path.endsWith('subscriptions')?new Response('{}',{status:429,headers:{'Retry-After':'60'}}):new Response(new ReadableStream({start(c){finish=()=>{c.enqueue(new TextEncoder().encode('{}'));c.close();};}}),{status:401}));
 const lib=createPodcasts({api});lib.identity({user:{id:'a'}});lib.state.jobs=[{id:'private',state:'completed'}];
 const pending=lib.activate('#podcasts');await new Promise(r=>setImmediate(r));
 try {assert.equal(lib.state.phase,'guest');assert.deepEqual(lib.state.jobs,[]);}
 finally {finish();await pending;lib.dispose();}
});

test('read recovery has a finite retry budget and never shortens a long server window',async()=>{
 for(const retryAfter of [undefined,900]) {
  let now=0,tick,delay,scheduled=0,reads=0;const lib=createPodcasts({now:()=>now,random:()=>0,schedule:(fn,d)=>{scheduled++;tick=fn;delay=d;return scheduled;},unschedule:()=>{},api:{request:async()=>{reads++;throw Object.assign(new Error(),{status:429,retry_after:retryAfter});}}});
  lib.identity({user:{id:'a'}});await lib.activate('#podcasts');
  if(retryAfter===900){assert.equal(lib.state.readWaiting,false);assert.equal(lib.state.phase,'error');assert.ok(lib.state.error);assert.equal(scheduled,0);await lib.load();assert.equal(reads,2);}
  else {
   for(let i=0;i<5;i++){assert.ok(delay>=5000&&delay<=60000);now+=delay;await tick();}
   assert.equal(scheduled,5);assert.equal(reads,12);assert.equal(lib.state.readWaiting,false);assert.equal(lib.state.phase,'error');assert.ok(lib.state.error);
  }
  lib.dispose();
 }
});

test('post-cancel detail cannot join the older generation flight and restore queued state',async()=>{
 const reads=[];const lib=createPodcasts({api:{request:(path,opts={})=>opts.method==='POST'?Promise.resolve({id:'j',state:'canceled'}):new Promise(r=>reads.push(r))}});
 lib.identity({user:{id:'a'}});const stale=lib.detail('j');
 await lib.jobAction('j','cancel');const fresh=lib.detail('j');
 try {
  assert.equal(reads.length,2,'post-cancel read needs its own generation');
 } finally {
  reads[0]({id:'j',state:'queued'});reads[1]?.({id:'j',state:'canceled'});
  await assert.rejects(stale,{name:'AbortError'});await fresh;
 }
 assert.equal(lib.state.jobs[0].state,'canceled');lib.dispose();
});

 test('cold retry status requires an actual timer and does not mask a mutation cap',async()=>{
  for(const schedulable of [true,false]) {
   const lib=createPodcasts({random:()=>0,schedule:()=>schedulable?1:null,unschedule:()=>{},api:{request:async(path,opts={})=>{throw Object.assign(new Error(),{status:429,code:opts.method==='POST'?'podcast_daily_limit':'podcast_read_rate_limit'});}}});
   lib.identity({user:{id:'a'}});await lib.activate('#podcasts');
   assert.equal(lib.state.readWaiting,schedulable);assert.equal(lib.state.phase,'error');assert.ok(lib.state.error);
   await assert.rejects(lib.prepare('f','e'));assert.equal(lib.state.readWaiting,false);assert.match(lib.state.error,/00:00 UTC/);
   lib.dispose();
  }
 });

test('provider and hard cap 429 codes remain genuine errors without automatic read waiting',async()=>{
 for(const code of ['provider_rate_limit','podcast_daily_limit','podcast_storage_limit','podcast_global_active_limit','podcast_global_storage_limit']) {
  let scheduled=0;const lib=createPodcasts({schedule:()=>++scheduled,unschedule:()=>{},api:{request:async()=>{throw Object.assign(new Error(),{status:429,code});}}});
  lib.identity({user:{id:'a'}});await lib.activate('#podcasts');
  assert.equal(lib.state.phase,'error');assert.equal(lib.state.readWaiting,false);assert.equal(scheduled,0);assert.ok(lib.state.error);lib.dispose();
 }
});

test('a mutation rejection remains visible when an overlapping read enters recovery',async()=>{
 let rejectPost;const lib=createPodcasts({schedule:()=>1,unschedule:()=>{},api:{request:async(path,opts={})=>{
  if(opts.method==='POST')return new Promise((resolve,reject)=>rejectPost=reject);
  throw Object.assign(new Error(),{status:429,code:'podcast_read_rate_limit'});
 }}});
 lib.identity({user:{id:'a'}});const post=lib.prepare('f','e');await lib.activate('#podcasts');assert.equal(lib.state.readWaiting,true);
 rejectPost(Object.assign(new Error(),{status:429,code:'podcast_daily_limit'}));await assert.rejects(post);
 assert.equal(lib.state.readWaiting,false);assert.match(lib.state.error,/00:00 UTC/);lib.dispose();
});

function reviewClock() {
 let serial=0; const timers=new Map();
 return {timers,schedule:(fn,delay)=>{timers.set(++serial,{fn,delay});return serial;},unschedule:id=>timers.delete(id),pop(){const [id,t]=timers.entries().next().value;timers.delete(id);return t;}};
}
const reviewError=(status,code='')=>Object.assign(new Error('synthetic'),{status,code});

test('review: read429 then503 consumes five recoveries with positive delays',async()=>{
 for(const mixed of [false,true]) {
 const clock=reviewClock();let now=0,status=429,calls=0;
 const lib=createPodcasts({...clock,now:()=>now,random:()=>0,api:{request:async()=>{calls++;throw reviewError(status,status===429?'podcast_read_rate_limit':'');}}});
 try {
  lib.identity({user:{id:'a'}});await lib.activate('#podcasts');
  for(let i=0;i<5;i++) {
   assert.equal(clock.timers.size,1);const tick=clock.pop();
   assert.ok(tick.delay>=5000&&tick.delay<=60000,`bounded positive delay: ${tick.delay}`);
   now+=tick.delay;status=!mixed||i%2===0?503:429;await tick.fn();
  }
  assert.equal(clock.timers.size,0);assert.equal(calls,12);assert.equal(lib.state.readWaiting,false);
 } finally {lib.dispose();}
 }
});

test('review: daily admission rejection survives either GET completion order and later successful reads',async()=>{
 for(const postFirst of [true,false]) {
  const clock=reviewClock(),rejects=[];let rejectPost,healthy=false,now=0;
  const lib=createPodcasts({...clock,now:()=>now,random:()=>0,api:{request:(path,opts={})=>opts.method==='POST'?new Promise((r,j)=>rejectPost=j):healthy?Promise.resolve({items:[]}):new Promise((r,j)=>rejects.push(j))}});
  try {
   lib.identity({user:{id:'a'}});const get=lib.activate('#podcasts');const post=lib.prepare('f','e');
   const rejectAdmission=async()=>{rejectPost(reviewError(429,'podcast_daily_limit'));await assert.rejects(post);};
   const rejectReads=async()=>{rejects.forEach(reject=>reject(reviewError(429,'podcast_read_rate_limit')));await get;};
   if(postFirst){await rejectAdmission();await rejectReads();}else{await rejectReads();await rejectAdmission();}
   assert.match(lib.state.error,/00:00 UTC/);assert.equal(lib.state.readWaiting,false);assert.equal(lib.state.readError,false);
   healthy=true;now=60000; // A successful GET cannot clear a rejected action either.
   lib.pause();await lib.load();assert.match(lib.state.error,/00:00 UTC/);
  } finally {lib.dispose();}
 }
});

test('review: cancel A invalidates held library flight and B retains one bounded poll',async()=>{
 const clock=reviewClock(),releases=[];let hold=false,calls=0;
 const snapshot=path=>({items:path.endsWith('subscriptions')?[]:[{id:'A',state:'queued'},{id:'B',state:'queued'}]});
 const lib=createPodcasts({...clock,api:{request:(path,opts={})=>{
  if(opts.method==='POST')return Promise.resolve({id:'A',state:'canceled'});
  calls++;return hold?new Promise(r=>releases.push({path,signal:opts.signal,resolve:r})):Promise.resolve(snapshot(path));
 }}});
 try {
  lib.identity({user:{id:'a'}});await lib.activate('#podcasts');hold=true;const old=lib.load();
  await lib.jobAction('A','cancel');assert.equal(clock.timers.size,1);
  const tick=clock.pop();assert.equal(tick.delay,5000);const poll=tick.fn();await Promise.resolve();
  try {assert.equal(calls,6,'next poll must read a fresh generation');}
  finally {releases.slice(0,2).forEach(r=>r.resolve(snapshot(r.path)));await old;}
  const joined=lib.load();assert.equal(calls,6,'obsolete finally must not clear current singleflight');
  releases.slice(2).forEach(r=>r.resolve({items:r.path.endsWith('subscriptions')?[]:[{id:'A',state:'canceled'},{id:'B',state:'queued'}]}));
  await Promise.all([poll,joined]);assert.equal(clock.timers.size,1);assert.equal(lib.state.jobs.find(j=>j.id==='A').state,'canceled');
  assert.equal(lib.state.jobs.find(j=>j.id==='B').state,'queued');
 } finally {lib.dispose();}
});

test('review: mixed recovery honors each response Retry-After including slower siblings and 503',async()=>{
 const clock=reviewClock();let now=0,status=429;
 const lib=createPodcasts({...clock,now:()=>now,random:()=>0,api:{request:async path=>{throw Object.assign(reviewError(status,status===429?'podcast_read_rate_limit':''),{retry_after:status===503?90:path.endsWith('subscriptions')?5:23});}}});
 try {
  lib.identity({user:{id:'a'}});await lib.activate('#podcasts');
  const first=clock.pop();assert.equal(first.delay,23000,'longer sibling window must win');
  now+=first.delay;status=503;await first.fn();
  assert.equal(clock.pop().delay,90000,'503 must not shorten its server window during recovery');
 } finally {lib.dispose();}
});

test('review: rejected fifth preparation stays visible while accepted jobs keep polling',async()=>{
 const clock=reviewClock();let reads=0;
 const lib=createPodcasts({...clock,api:{request:async(path,opts={})=>{
  if(opts.method==='POST')throw reviewError(429,'podcast_daily_limit');
  reads++;return {items:path.endsWith('subscriptions')?[]:[{id:'B',state:'queued'}]};
 }}});
 try {
  lib.identity({user:{id:'a'}});await lib.activate('#podcasts');
  await assert.rejects(lib.prepare('f','fifth'));assert.match(lib.state.error,/00:00 UTC/);
  assert.equal(clock.timers.size,1,'an action rejection cannot stall accepted jobs');
  await clock.pop().fn();assert.equal(reads,4);assert.match(lib.state.error,/00:00 UTC/);assert.equal(clock.timers.size,1);
 } finally {lib.dispose();}
});

test('review: cancel stops obsolete recovery but preserves bounded cooldown recovery for another accepted job',async()=>{
 const clock=reviewClock();let now=0,limited=false;
 const lib=createPodcasts({...clock,now:()=>now,random:()=>0,api:{request:async(path,opts={})=>{
  if(opts.method==='POST')return {id:'A',state:'canceled'};
  if(limited)throw Object.assign(reviewError(429,'podcast_read_rate_limit'),{retry_after:23});
  return {items:path.endsWith('subscriptions')?[]:[{id:'A',state:'canceled'},{id:'B',state:'queued'}]};
 }}});
 try {
  lib.identity({user:{id:'a'}});await lib.activate('#podcasts');limited=true;await lib.load();
  await lib.jobAction('A','cancel');assert.equal(clock.timers.size,1,'B still needs read-only recovery');
  const tick=clock.pop();assert.equal(tick.delay,23000);now+=tick.delay;limited=false;await tick.fn();
  assert.equal(clock.timers.size,1);assert.equal(lib.state.jobs.find(j=>j.id==='A').state,'canceled');
 } finally {lib.dispose();}
});
