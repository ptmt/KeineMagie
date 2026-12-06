import {test} from 'node:test';
import assert from 'node:assert/strict';
import {createAPI} from '../core.mjs';

test('canonical atomic mark ID reaches same-origin dispatch with exact ID and owner',async()=>{
 let dispatched;
 const api=createAPI(async(path,options)=>{dispatched={path,options};return {ok:true,status:200,json:async()=>({}),headers:{get:()=>null}}});
 const unit='cs1_'+'a'.repeat(64)+'.u12';const path='/v1/learning/episodes/synthetic/transcript-units/'+unit;
 await api.request(path,{method:'PUT',body:{favorite:true},csrf:'synthetic',passageOwner:'owner'});
 assert.equal(dispatched.path,path);assert.equal(dispatched.options.headers['X-Passage-Owner'],'owner');assert.equal(dispatched.options.headers['X-CSRF-Token'],'synthetic');
 for(const bad of ['../else','cs1_short.u1',unit+'/../else','https://evil.invalid'])await assert.rejects(api.request('/v1/learning/episodes/synthetic/transcript-units/'+bad));
});

test('newer acknowledged passage coverage survives older receipt/readback snapshots',async()=>{
 const {newerPassageCoverage}=await import('../episode.mjs');
 const current={passage_revision:8,favorite_segment_ids:[1]};
 for(const incoming of [{passage_revision:7,favorite_segment_ids:[]},{favorite_segment_ids:[]},null])assert.equal(newerPassageCoverage(current,incoming),current);
 const fresh={passage_revision:9,favorite_segment_ids:[]};assert.equal(newerPassageCoverage(current,fresh),fresh);
 assert.equal(newerPassageCoverage({},fresh),fresh);
});

test('podcast transport advertises exact canonical capability without changing admission body', async () => {
 const {createAPI}=await import('../core.mjs');let captured;
 const api=createAPI(async (path,options)=>{captured=options;return new Response('{}');});
 await api.request('/v1/podcasts',{method:'POST',body:{url:'https://example.invalid/a.mp3',source_language:'de'}});
 assert.equal(captured.headers['X-Transcript-Capability'],'canonical-v1');
 assert.deepEqual(JSON.parse(captured.body),{url:'https://example.invalid/a.mp3',source_language:'de'});
});
