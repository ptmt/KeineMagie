import test from 'node:test';
import assert from 'node:assert/strict';
import {createAPI} from '../core.mjs';
import {fixture,record,tick} from './dictation-mount-fixture.mjs';

const path='/v1/learning/dictations/one/audio/2';
const offer={code:'speech_recovery_needed',reason:'completed_audio_unavailable',retry_token:'ab'.repeat(32)};
test('shared API passes only scoped audio retry offers, not provider details',async()=>{
 for(const [url,status,data,allowed] of [[path,409,offer,true],[path,429,offer,false],['/v1/other',409,offer,false],[path,409,{...offer,retry_token:'A'.repeat(64)},false],[path,409,{...offer,reason:'unknown'},false]]){
  const api=createAPI(async()=>Response.json({...data,detail:'private'},{status}));
  await assert.rejects(api.request(url,{method:'POST'}),err=>{
   assert.equal(err.retry_token,allowed?offer.retry_token:undefined);
   if(allowed)assert.equal(err.reason,offer.reason);
   assert.equal(err.detail,undefined);return true;
  });
 }
});

async function setup(retry,version=1){
 const value={...record(),revision:7,mode:'sentences',draft:'Keep me',playback_policy_version:version,pacing:{repeats:3,gap_seconds:4},
  playback:{cursor:1,listens:[],whole_starts:0},plan:[{kind:'whole',asset:0},...[1,2,3].map(asset=>({kind:'sentence',asset}))],ready:[0]};
 let failed=false;
 const f=fixture({request:async(url,o)=>{
  if(o.method==='POST'){
   if(failed&&url===path)return retry();
   if(url===path){failed=true;throw Object.assign(Error(),{status:409,...offer})}
   return {};
  }
  return url.endsWith('/one')?structuredClone(value):{items:[value]};
 }});
 f.media[0].paused=true;await f.start();await f.click('Test one');
 if(version===2)await f.click('Next');
 await f.click('Prepare audio');
 return {...f,posts:()=>f.requests.filter(r=>r.method==='POST')};
}

test('paid retry requires consent and prepares only the failed asset once',async t=>{
 let resolve;const f=await setup(()=>new Promise(r=>resolve=r));
 t.after(()=>{delete globalThis.confirm;f.controller.identity(null)});
 let consent=false;const prompts=[];
 globalThis.confirm=text=>{prompts.push(text);return consent};
 const button=f.button('Retry audio');
 await button.onclick();assert.equal(f.posts().length,2);
 assert.match(prompts[0],/one paid/i);
 consent=true;const pending=button.onclick();await button.onclick();
 assert.equal(f.posts().length,3);assert.equal(prompts.length,2);
 assert.deepEqual(f.posts().at(-1).body,{revision:7,retry_token:offer.retry_token});
 assert.equal(f.posts().at(-1).path,path);
 resolve({});await pending;await button.onclick();
 assert.equal(f.posts().length,3);assert.equal(f.host.querySelector('textarea').value,'Keep me');
 assert.ok(!JSON.stringify(f.writes).includes(offer.retry_token));
 await f.click('Prepare audio');assert.deepEqual(f.posts().map(r=>r.path.split('/').pop()),['1','2','2','3']);
});

for(const outcome of ['busy','cancel'])test(`ordinary Prepare can re-offer the same token after ${outcome} with fresh consent`,async t=>{
 let reject,attempt=0,prompts=0;
 const f=await setup(()=>{
  if(++attempt===1)return new Promise((_,fail)=>reject=fail);
  if(attempt===2)throw Object.assign(Error(),{status:409,...offer});
  return {};
 });
 t.after(()=>{delete globalThis.confirm;f.controller.identity(null)});
 globalThis.confirm=()=>++prompts!==2;
 const stale=f.button('Retry audio'),pending=stale.onclick();
 if(outcome==='cancel'){
  await f.click('Cancel preparation');
  assert.ok(f.posts().at(-1).signal.aborted);
  reject(new DOMException('Canceled','AbortError'));
 }else reject(Object.assign(Error(),{status:429,code:'speech_engine_busy'}));
 await pending;await stale.onclick();
 assert.equal(f.posts().length,3);
 await f.click('Prepare audio');
 assert.deepEqual(f.posts().at(-1).body,{revision:7});
 assert.equal(f.posts().length,4);
 const fresh=f.button('Retry audio');
 await stale.onclick();await fresh.onclick();
 assert.equal(prompts,2);assert.equal(f.posts().length,4);
 await Promise.all([fresh.onclick(),fresh.onclick()]);
 assert.equal(prompts,3);assert.equal(f.posts().length,5);
 assert.deepEqual(f.posts().at(-1).body,{revision:7,retry_token:offer.retry_token});
});

test('a stale action cannot prepare audio after an owner switch',async t=>{
 const f=await setup(()=>({}));t.after(()=>f.controller.identity(null));
 const stale=f.button('Retry audio');
 f.controller.identity({user:{id:'another'},csrf_token:'another'});await tick();await tick();await f.click('Test one');
 await stale.onclick();assert.equal(f.posts().length,2);
});

test('a repeated token on a failed paid retry cannot be replayed',async t=>{
 const f=await setup(()=>{throw Object.assign(Error(),{status:409,...offer})},2);
 t.after(()=>{delete globalThis.confirm;f.controller.identity(null)});
 globalThis.confirm=()=>true;
 const stale=f.button('Retry audio');await f.click('Retry audio');await stale.onclick();
 assert.equal(f.posts().length,3);assert.ok(!f.host.textContent.includes('Retry audio'));
 assert.match(f.host.textContent,/needs recovery/);
 assert.equal(f.button('Play').disabled,false,'already prepared current asset remains playable');
});

test('late success from an old owner does not continue the original batch as a new owner',async t=>{
 const value={...record(),mode:'sentences',playback_policy_version:1,playback:{cursor:1,listens:[]},plan:[...record().plan,{kind:'sentence',asset:1},{kind:'sentence',asset:2}]};
 let resolve;const f=fixture({request:async(url,o)=>o.method==='POST'?new Promise(r=>resolve=r):url.endsWith('/one')?structuredClone(value):{items:[value]}});
 t.after(()=>f.controller.identity(null));f.media[0].paused=true;await f.start();await f.click('Test one');
 const old=f.button('Prepare audio');const pending=old.onclick();
 f.controller.identity({user:{id:'another'},csrf_token:'another'});await tick();await tick();await f.click('Test one');
 resolve({});await pending;void old.onclick();assert.equal(f.requests.filter(r=>r.method==='POST').length,1);
});
