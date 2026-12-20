import test from 'node:test';
import assert from 'node:assert/strict';
import {createPodcasts, translationRecovery, podcastRecovery} from '../core.mjs';

const projection={token:'v1',continue_batches:2,blocked:[
  {batch_id:'a',positions:[1,2,4,6,7],cause:'gateway'},
  {batch_id:'b',positions:[5],cause:'future'}
]};
const job=(patch={})=>({id:'j',state:'failed',translation_pending:true,summary:{state:'completed'},
  segments:Array.from({length:10},(_,i)=>({text:String(i),translation:i?'':'saved'})),
  translation_recovery:{...projection,...patch}});

test('historical groups require one retry for the remainder',()=>{
  const plan=translationRecovery(job({historical_uncertainty:true}));
  assert.equal(plan.continueBatches,0);
  assert.equal(plan.blocked.length,2);
  assert.equal(translationRecovery(job()).continueBatches,2);
  assert.equal(podcastRecovery({...job(),translation_pending:false}).canRetry,false);
});
test('unsupported or conflicting evidence fails closed',()=>{
  for(const patch of [{token:' '},{continue_batches:9},{continue_batches:-1},{historical_uncertainty:1},
    {blocked:null},...[[0],[10],[2,1],[1,1],[],[1.5],[5]].map(positions=>({blocked:[{batch_id:'a',positions,cause:'gateway'},projection.blocked[1]]}))])
    assert.equal(translationRecovery(job(patch)),null);
  for(const patch of [{state:'queued'},{translation_recovery:undefined},{segments:[]}])
    assert.equal(translationRecovery({...job(),...patch}),null);
});
test('a prior unknown survives completion without making completed translations pending',()=>{
  const saved=podcastRecovery({state:'completed',deletion_prohibited:true});
  assert.equal(saved.canDelete,false);
  assert.equal(saved.uncertain,false);
  assert.equal(podcastRecovery({state:'completed'}).canDelete,true);
});
function harness(reply){
  const calls=[],lib=createPodcasts({api:{request:async(path,options)=>{
    calls.push({path,...options});
    return options.method==='POST'?reply():job({token:'v2'});
  }}});
  lib.identity({user:{id:'owner'},csrf_token:'csrf'});
  lib.state.route={kind:'job',id:'j'};
  lib.state.worker=true;
  const snapshot=job();
  lib.state.jobs=[snapshot];
  return {lib,calls,snapshot};
}
for(const status of [409,0,202])test('explicit consent and single POST followed by fresh GET '+status,async()=>{
  let finish;
  const {lib,calls,snapshot}=harness(()=>new Promise((resolve,reject)=>{finish=()=>status===202?resolve({id:'j',state:'queued'}):reject(Object.assign(new Error(),{status}));}));
  if(status===409)snapshot.translation_recovery.blocked=[];
  if(status===202)lib.state.route={kind:'library'};
  await lib.recoverTranslation(snapshot,()=>false);
  assert.equal(calls.length,0);
  const pending=lib.recoverTranslation(snapshot,()=>true);
  await lib.recoverTranslation(snapshot,()=>assert.fail('duplicate consent'));
  assert.equal(calls.length,1);
  assert.equal(calls[0].path,'/v1/podcasts/j/translation-recovery');
  assert.deepEqual(calls[0].body,status!==409?{action:'retry_remaining',token:'v1',confirm_duplicate_quota:true}:{action:'continue',token:'v1'});
  finish();await pending;
  await lib.recoverTranslation(snapshot,()=>assert.fail('stale consent'));
  assert.equal(calls.length,2);
  assert.equal(calls[1].path,'/v1/podcasts/j');
  assert.equal(calls[1].method??'GET','GET');
  assert.equal(lib.state.jobs[0].translation_recovery.token,'v2');
  assert.equal(lib.state.pending.size,0);
  assert.equal(lib.state.error,'','fresh changed projection should supersede stale notice');
});
test('replacement token or route during consent prevents submission',async()=>{
  const {lib,calls,snapshot}=harness(()=>assert.fail('stale POST'));
  await lib.recoverTranslation(snapshot,()=>{lib.state.route={kind:'library'};return true;});
  await lib.recoverTranslation(snapshot,()=>{lib.state.jobs=[job({token:'new'})];return true;});
  assert.deepEqual(calls,[]);
});
test('owner change fences late acknowledgement and readback',async()=>{
  let finish;
  const {lib,calls,snapshot}=harness(()=>new Promise(resolve=>{finish=resolve;}));
  const pending=lib.recoverTranslation(snapshot,()=>true);
  lib.identity({user:{id:'other'},csrf_token:'new'});
  finish({id:'j',state:'queued'});await pending;
  assert.equal(calls.length,1);
  assert.deepEqual(lib.state.jobs,[]);
});

test('same-owner session rotation keeps the reader and retires in-flight consent',async()=>{
  let finish;
  const {lib,calls,snapshot}=harness(()=>new Promise(resolve=>{finish=resolve;}));
  const pending=lib.recoverTranslation(snapshot,()=>true);
  lib.identity({user:{id:'owner'},csrf_token:'rotated'});
  finish({id:'j',state:'queued'});await pending;
  assert.equal(calls.length,1);
  assert.deepEqual(lib.state.jobs[0].segments,snapshot.segments);
  assert.equal(lib.state.jobs[0].summary.state,'completed');
  assert.equal(translationRecovery(lib.state.jobs[0]),null);
  assert.equal(lib.recoveryPending('j'),false);
});
test('failed acknowledgement and failed readback retire consent without losing saved content',async()=>{
  const methods=[],snapshot=job();
  const lib=createPodcasts({api:{request:async(path,{method='GET'})=>{methods.push(method);throw new Error();}}});
  lib.identity({user:{id:'owner'},csrf_token:'csrf'});
  Object.assign(lib.state,{worker:true,route:{kind:'job',id:'j'},jobs:[snapshot]});
  await lib.recoverTranslation(snapshot,()=>true);
  assert.deepEqual(methods,['POST','GET']);
  assert.equal(translationRecovery(lib.state.jobs[0]),null);
  assert.equal(lib.state.jobs[0].segments,snapshot.segments);
  assert.equal(lib.state.jobs[0].summary,snapshot.summary);
});
test('manual status read clears the previous failure, never resends',async()=>{
  const methods=[],snapshot=job();
  const lib=createPodcasts({api:{request:async(path,{method='GET'})=>{
    methods.push(method);
    if(methods.length<3)throw new Error();
    return job({token:'fresh'});
  }}});
  lib.identity({user:{id:'owner'},csrf_token:'csrf'});
  Object.assign(lib.state,{worker:true,route:{kind:'job',id:'j'},jobs:[snapshot]});
  await lib.recoverTranslation(snapshot,()=>true);
  assert.ok(lib.state.error);
  await lib.detail('j');
  assert.deepEqual(methods,['POST','GET','GET']);
  assert.equal(lib.state.error,'');
});
test('new list omitting a grant retires it, older list cannot replace fresh detail',async()=>{
  let release;
  const lib=createPodcasts({api:{request:async path=>{
    if(path.endsWith('/subscriptions'))return {items:[]};
    if(path.endsWith('/j'))return job({token:'fresh'});
    return new Promise(resolve=>{release=resolve;});
  }}});
  lib.identity({user:{id:'owner'},csrf_token:'csrf'});
  const old=lib.load();
  await lib.detail('j');
  const list={items:[{id:'j',state:'failed',translation_pending:true}]};
  release(list);await old;
  assert.equal(translationRecovery(lib.state.jobs[0]).token,'fresh');
  const fresh=lib.load();release(list);await fresh;
  assert.equal(translationRecovery(lib.state.jobs[0]),null);
  assert.equal(lib.state.jobs[0].segments.length,10);
});
