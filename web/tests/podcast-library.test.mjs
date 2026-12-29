import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {createAPI,createPodcasts} from '../core.mjs';

test('library reads ask for the lean view; detail and mutations do not',async()=>{
 const calls=[];const api=createAPI(async(path,{headers})=>{calls.push([path,headers['X-Podcast-View']]);return new Response('{}');});
 for(const path of ['/v1/podcasts','/v1/podcasts/subscriptions','/v1/podcasts?cursor=17.job_A-1','/v1/podcasts/job'])await api.request(path);
 await api.request('/v1/podcasts',{method:'POST',body:{}});
 assert.deepEqual(calls.map(c=>c[1]),['summary','summary','summary',undefined,undefined]);
 for(const path of ['/v1/podcasts?cursor=','/v1/podcasts?cursor=x.a','/v1/podcasts?cursor=1.a&x=1','/v1/podcasts?limit=1'])await assert.rejects(api.request(path));
});
test('all pages arrive before the library renders any of them',async()=>{
 const seen=[];const pages={'/v1/podcasts':{items:[{id:'a'},{id:'b'}],worker_available:true,next_cursor:'2.b'},'/v1/podcasts?cursor=2.b':{items:[{id:'b'},{id:'c'}]}};
 const lib=createPodcasts({changed:s=>seen.push(s.jobs.length),api:{request:async p=>p.endsWith('subscriptions')?{items:[]}:pages[p]}});
 lib.identity({user:{id:'o'}});await lib.activate('#podcasts');
 assert.deepEqual(lib.state.jobs.map(j=>j.id),['a','b','c']);assert.equal(lib.state.worker,true);
 assert.deepEqual([...new Set(seen)],[0,3]);lib.dispose();
});
test('an open episode refetches detail when its lean row changed and keeps its summary text',async()=>{
 let updated='1',details=0;
 const lib=createPodcasts({api:{request:async p=>p.endsWith('subscriptions')?{items:[]}:p==='/v1/podcasts'?{items:[{id:'j',state:'completed',updated_at:updated,summary:{state:'completed'}}]}:(details++,{id:'j',state:'completed',updated_at:updated,segments:[{text:'v'+updated}],summary:{state:'completed',result:{narrative:[]}}})}});
 lib.identity({user:{id:'o'}});await lib.activate('#podcasts/job/j');await lib.load();
 const job=()=>lib.state.jobs.find(j=>j.id==='j');
 assert.equal(details,1);assert.equal(job().segments[0].text,'v1');assert.ok(job().summary.result);
 updated='2';await lib.load();
 assert.equal(details,2);assert.equal(job().segments[0].text,'v2');lib.dispose();
});
test('pending reads show no loading copy or visible placeholders',()=>{
 const read=name=>readFileSync(new URL('../'+name,import.meta.url),'utf8');
 assert.match(read('index.html'),/id="podcast-notice"[^>]*><\/div>/);
 assert.doesNotMatch(read('app.mjs'),/Podcasts werden geladen …|Verlauf wird geladen …|Profil wird geladen …|Folgen werden geladen …/);
 assert.match(read('styles.css'),/\.podcast-skeleton,\.coach-skeleton[^{]*\{visibility:hidden\}/);
});
