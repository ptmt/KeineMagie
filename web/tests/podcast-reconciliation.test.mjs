import test from 'node:test';
import assert from 'node:assert/strict';
import {createPodcasts} from '../core.mjs';

function harness() {
  const calls=[], reads=[], snapshots=[], timers=new Map();let serial=0;
  const lib=createPodcasts({
    api:{request:(path,options={})=>{
      calls.push({path,...options});
      if(path.endsWith('/subscriptions'))return Promise.resolve({items:[]});
      return new Promise((resolve,reject)=>reads.push({resolve,reject}));
    }},
    changed:state=>snapshots.push(state.jobs.map(j=>j.summary?.state)),
    schedule:(fn,delay)=>{assert.equal(delay,5000);timers.set(++serial,fn);return serial;},
    unschedule:id=>timers.delete(id)
  });
  lib.identity({user:{id:'a'},csrf_token:'a'});
  return {lib,calls,reads,snapshots,timers};
}

for(const staleFailure of [false,true])test(`post-admission reconciliation fences stale ${staleFailure?'error':'snapshot'} and keeps loaded transcript`,async()=>{
  const {lib,calls,reads,snapshots,timers}=harness();
  const segments=[{text:'synthetic source',translation:'synthetic translation'}];
  try {
    const initial=lib.activate('#podcasts');
    // Admission/detail state belongs to this owner and exact context.
    lib.state.jobs=[{id:'j',source_language:'de',segments,summary:{state:'pending'},state:'queued'}];
    const first=lib.reconcile(),second=lib.reconcile();
    assert.equal(reads.length,1,'wait for the old single flight, without duplicate requests');
    if(staleFailure)reads[0].reject(new Error('old network failure'));
    else reads[0].resolve({items:[{id:'j',segments:null,summary:{state:'attention'},state:'completed'}]});
    await initial;
    assert.equal(reads.length,2,'coalesced fresh read must follow the pre-admission read');
    assert.equal(lib.state.jobs[0].summary.state,'pending');
    assert.equal(lib.state.error,'');
    assert.ok(!snapshots.some(rows=>rows.includes('attention')),'obsolete state must never be published');
    reads[1].resolve({items:[{id:'j',segments:null,summary:{state:'pending'},state:'queued'}]});
    await Promise.all([first,second]);
    assert.equal(lib.state.jobs[0].segments,segments);
    assert.equal(lib.state.jobs[0].source_language,'de');
    assert.equal(timers.size,1);
    assert.equal(calls.length,4);
    assert.ok(calls.every(call=>!call.method||call.method==='GET'));
    lib.pause();assert.equal(timers.size,0);
  } finally {lib.dispose();}
});

for(const owner of ['b',null])test(`late reconciliation cannot read or publish after ${owner?'owner switch':'signout'}`,async()=>{
  const {lib,calls,reads,snapshots,timers}=harness();
  try {
    const initial=lib.activate('#podcasts'),reconciliation=lib.reconcile();
    lib.identity(owner?{user:{id:owner},csrf_token:owner}:null);
    const segments=[{text:'only new owner'}];
    lib.state.jobs=owner?[{id:'j',segments,summary:{state:'completed'}}]:[];
    reads[0].resolve({items:[{id:'j',segments:[{text:'old owner'}],summary:{state:'attention'}}]});
    await Promise.all([initial,reconciliation]);
    assert.equal(calls.length,2,'late completion must not start a hidden read under the next owner');
    assert.equal(timers.size,0);
    assert.ok(!snapshots.some(rows=>rows.includes('attention')));
    if(owner)assert.equal(lib.state.jobs[0].segments,segments);
    else assert.deepEqual(lib.state.jobs,[]);
  } finally {lib.dispose();}
});

test('current authoritative empty segments still replace cached transcript after reconciliation',async()=>{
  const {lib,reads}=harness();
  try {
    lib.state.jobs=[{id:'j',segments:[{text:'old context'}]}];
    const fresh=lib.reconcile();reads[0].resolve({items:[{id:'j',segments:[]}]});await fresh;
    assert.deepEqual(lib.state.jobs[0].segments,[]);
  } finally {lib.dispose();}
});
