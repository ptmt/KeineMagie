import test from 'node:test';
import assert from 'node:assert/strict';
import {createPodcasts} from '../core.mjs';
test('summary status polling preserves loaded transcript when list redacts segments to null',async()=>{
 const segments=[{text:'lernen gemeinsam',translation:'Synthetic translation',start:0,end:1}];
 const api={request:async path=>path==='/v1/podcasts/Job_A'?{id:'Job_A',state:'completed',segments}:path==='/v1/podcasts'?{items:[{id:'Job_A',state:'queued',segments:null,summary:{state:'pending'}}]}:{items:[]}};
 const lib=createPodcasts({api});lib.identity({user:{id:'a'}});
 await lib.detail('Job_A');await lib.load();
 assert.deepEqual(lib.state.jobs[0].segments,segments);
 assert.equal(lib.state.jobs[0].summary.state,'pending');
 assert.equal(lib.state.jobs[0].state,'queued');
 lib.identity({user:{id:'b'}});assert.deepEqual(lib.state.jobs,[]);lib.dispose();
});
test('job deep link fetches detail without waiting for unrelated subscriptions',async()=>{
 const calls=[];let release;
 const lib=createPodcasts({api:{request:async path=>{calls.push(path);if(path.endsWith('/subscriptions'))return new Promise(r=>release=r);if(path==='/v1/podcasts/Job_A')return {id:'Job_A',state:'completed'};return {items:[]};}}});
 lib.identity({user:{id:'a'}});
 const flight=lib.activate('#podcasts/job/Job_A');await new Promise(r=>setTimeout(r,0));
 assert.ok(calls.includes('/v1/podcasts/Job_A'));
 assert.equal(lib.state.jobs[0]?.id,'Job_A');
 release?.({items:[]});await flight;lib.dispose();
});
