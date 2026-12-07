import {test} from 'node:test';
import assert from 'node:assert/strict';
import {createEpisodeClient} from '../episode.mjs';
const session={user:{id:'A'},csrf_token:'cookie-csrf'};
test('episode full read deadline settles even if transport ignores abort; retry is fresh',{timeout:300},async()=>{
 let finish,signal,calls=0;
 const api={request:(_,options)=>{signal=options.signal;calls++;return calls===1?new Promise(r=>finish=r):Promise.resolve({id:'fresh'});}};
 const client=createEpisodeClient({api,readTimeout:20});client.identity(session);
 await assert.rejects(client.request('read','/episode'),{name:'TimeoutError'});
 assert.equal(signal.aborted,true);
 assert.deepEqual(await client.request('read','/episode'),{id:'fresh'});
 finish({id:'late'});assert.equal(calls,2);
});
test('owner replacement settles an uncooperative read and rejects late private body',{timeout:300},async()=>{
 let finish;const client=createEpisodeClient({api:{request:()=>new Promise(r=>finish=r)},readTimeout:100});
 client.identity(session);const task=client.request('read','/episode');await Promise.resolve();
 client.identity({user:{id:'B'},csrf_token:'B'});
 await assert.rejects(task,{name:'AbortError'});finish({id:'private-A'});
});
test('401 headers revoke identity without waiting for an error body',{timeout:300},async()=>{
 let revoked=0;
 const client=createEpisodeClient({api:{request:(_,options)=>{options.onResponse({status:401});return new Promise(()=>{});}},unauthorized:()=>revoked++,readTimeout:20});
 client.identity(session);await assert.rejects(client.request('read','/episode'),{status:401});assert.equal(revoked,1);
});
