import {test} from 'node:test';
import assert from 'node:assert/strict';
import {createCoachState} from '../coach-state.mjs';
test('Coach full history read expires and an explicit GET retry cannot revive old owner', {timeout:300},async()=>{
 let finish,signal;let calls=0;
 const api={request:(_,options)=>{calls++;signal=options?.signal;return calls===1?new Promise(r=>finish=r):Promise.resolve({turns:[],observations:[]});}};
 const state=createCoachState(api,()=>{},()=>{},()=> 'en',{readTimeout:20});state.identity({user:{id:'A'},csrf_token:'cookie'});
 await state.load();assert.equal(state.error,'timeout');assert.equal(signal.aborted,true);
 await state.load();assert.deepEqual(state.value,{turns:[],observations:[]});state.identity({user:{id:'B'},csrf_token:'B'});
 finish({turns:[{message:'OLD_PRIVATE_A'}]});await Promise.resolve();assert.equal(state.value,null);assert.equal(calls,2);
});
