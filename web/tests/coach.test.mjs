import test from 'node:test';
import assert from 'node:assert/strict';
import {coachSourceLink,coachShowsInstruction} from '../coach.mjs';
test('obvious cloze omits only redundant instructions, not useful context',()=>{
 for(const message of ['Fill in the missing preposition.','Ergänze die fehlende Präposition.','Вставьте пропущенный предлог.','Completa la preposición que falta.','Complète la préposition manquante.'])
  assert.equal(coachShowsInstruction({kind:'cloze',prompt:'Ich war einmal ___ diesem Kurs dabei.',message}),false);
 assert.equal(coachShowsInstruction({kind:'cloze',prompt:'___',message:'Use the formal register.'}),true);
 assert.equal(coachShowsInstruction({kind:'cloze',prompt:'___',message:'Fill this gap.',attempt:{answer:'bei'}}),false);
 assert.equal(coachShowsInstruction({kind:'short_rephrase',prompt:'Rewrite this',message:'Use the formal register.'}),true);
});
test('source links are local, exact, and reject malformed identifiers',()=>{
 assert.equal(coachSourceLink('translation:original'),'/?translation=original#translator');
 assert.equal(coachSourceLink('passage:job_A:12'),'/?section=transcript&segment=12#podcasts/job/job_A');
 assert.equal(coachSourceLink('passage-group:job_A:12:pg_'+'a'.repeat(64)),'/?section=transcript&segment=12#podcasts/job/job_A');
 assert.equal(coachSourceLink('passage-group:job_A:12:bad'),null);
 for(const id of ['translation:../foreign','passage:job:01','passage:job:-1','https://foreign','translation:'])assert.equal(coachSourceLink(id),null);
});
import {createCoachState} from '../coach-state.mjs';
test('recheck requires the displayed attempt and conflict never leaves a phantom pending check',async()=>{
 const calls=[];
 const api={request:async(_,options)=>{calls.push(options.body);throw Object.assign(new Error(),{status:409,code:'coach_conflict'});}};
 const state=createCoachState(api,()=>{},()=>{},()=> 'en');state.identity({user:{id:'a'}});
 const saved={id:'saved',answer:'den',assessment_state:'failed'};
 state.value={turns:[{id:'one',attempt:saved}]};
 await state.act('recheck','','one',{expected_attempt_id:'older'});
 assert.equal(calls.length,0);
 await state.act('recheck','','one',{expected_attempt_id:'saved'});
 assert.equal(calls.length,1);
 assert.equal(calls[0].expected_attempt_id,'saved');
 assert.equal(state.error,'conflict');
 assert.deepEqual(state.value.turns[0].attempt,saved);
});
test('owner reset fences delayed responses and load never posts', async()=>{
 const calls=[];let resolve;const api={request:(path,options)=>{calls.push({path,options});return new Promise(r=>resolve=r)}};
 const state=createCoachState(api,()=>{},()=>{},()=> 'en');state.identity({user:{id:'a'},csrf_token:'synthetic'});const load=state.load();
 assert.equal(calls[0].options?.method,undefined);state.identity({user:{id:'b'}});resolve({turns:[{id:'old'}],observations:[]});await load;assert.equal(state.value,null);
});
test('mutation fences older reads',async()=>{
 let resolve;const api={request:async(path,options)=>options?.method==='POST'?{turns:[{id:'new'}],observations:[]}:await new Promise(r=>resolve=r)};
 const state=createCoachState(api,()=>{},()=>{},()=> 'en');state.identity({user:{id:'a'},csrf_token:'x'});
 const load=state.load();await state.act('message','hello');resolve({turns:[],observations:[]});await load;
 assert.equal(state.value.turns[0]?.id,'new');
});
test('cancel owns mutation slot until durable acknowledgement and fences late send',async()=>{
 const releases=[];const api={request:()=>new Promise(r=>releases.push(r))};
 const state=createCoachState(api,()=>{},()=>{},()=> 'en');state.identity({user:{id:'a'},csrf_token:'x'});
 const send=state.act('message','hello');const cancel=state.act('cancel','',state.pendingID);
 assert.equal(state.busy,true);assert.equal(await state.act('message','duplicate'),false);
 releases[1]({turns:[{id:'one',state:'canceled'}]});await cancel;
 releases[0]({turns:[{id:'one',state:'completed'}]});await send;
 assert.equal(state.value.turns[0].state,'canceled');assert.equal(state.busy,false);
});
test('errors use localizable codes, never provider text',async()=>{
 const state=createCoachState({request:async()=>{throw Object.assign(new Error('private upstream detail'),{code:'coach_model_unavailable',status:503})}},()=>{},()=>{},()=> 'fr');
 state.identity({user:{id:'a'}});await state.load();assert.equal(state.error,'model_unavailable');
});
test('failures distinguish server response, decoding, timeout and transport without provider blame',async()=>{
 for(const [error,expected] of [[Object.assign(new Error(),{status:502}),'server'],[Object.assign(new Error(),{status:200,code:'invalid_response'}),'response'],[Object.assign(new Error(),{name:'TimeoutError'}),'timeout'],[new TypeError('Failed to fetch'),'network'],[new Error('unexpected'),'unknown']]){
  const state=createCoachState({request:async()=>{throw error}},()=>{},()=>{},()=> 'en');state.identity({user:{id:'a'}});await state.load();assert.equal(state.error,expected);
 }
});
test('answer immediately shows verbatim pending attempt and cancels by assessment ID',async()=>{
 let resolve;const api={request:()=>new Promise(r=>resolve=r)};
 const state=createCoachState(api,()=>{},()=>{},()=> 'en');state.identity({user:{id:'a'},csrf_token:'x'});
 state.value={turns:[{id:'exercise',assisted:true}],observations:[]};
 const work=state.act('answer','  beim  ','exercise');
 assert.equal(state.value.turns[0].attempt.answer,'  beim  ');
 assert.equal(state.value.turns[0].attempt.assessment_state,'pending');
 assert.equal(state.value.turns[0].attempt.assisted,true);
 assert.ok(state.pendingID);assert.equal(state.value.turns[0].attempt.id,state.pendingID);
 resolve({turns:[],observations:[]});await work;
});
test('explicit send uses stable id; failures do not silently retry',async()=>{
 let count=0;const api={request:async()=>{count++;throw new Error('offline')}};const state=createCoachState(api,()=>{},()=>{},()=> 'en');state.identity({user:{id:'a'},csrf_token:'x'});await state.act('message','hello');assert.equal(count,1);assert.ok(state.error);assert.equal(state.busy,false);
});
test('entry sends local IANA time zone, ordinary actions stay wire compatible',async()=>{
 const bodies=[];const state=createCoachState({request:async(_,o)=>{bodies.push(o.body);return {turns:[]}}},()=>{},()=>{},()=> 'en');
 assert.equal(await state.act('entry'),false);
 state.identity({user:{id:'a'}});await state.act('entry');await state.act('message','hello');
 assert.equal(bodies[0].time_zone,Intl.DateTimeFormat().resolvedOptions().timeZone);
 assert.equal(Object.hasOwn(bodies[1],'time_zone'),false);
});
