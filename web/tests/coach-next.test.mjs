import test from 'node:test';
import assert from 'node:assert/strict';
import {fixture} from './coach-mount-fixture.mjs';

const exercise = id => ({id,kind:'cloze',state:'completed',prompt:'Ich warte ___ den Bus.'});
const more = {action:'more',turn_id:''};
async function practice({outcome='correct',assessment_state='completed',actions=[more],onAnswer,onMore,onSkip}={}){
 const data={turns:[exercise('first')],actions:[],observations:[]};
 const f=fixture({request:async(_,options)=>{
  const body=options?.body;
  if(body?.action==='answer'){
   const turn=data.turns.at(-1);
   turn.attempt={id:body.request_id,answer:body.text,outcome,assessment_state};
   turn.explanation='Correct. Warten takes auf.';
   data.actions=actions;
   await onAnswer?.(turn);
  }
  if(body?.action==='skip'){
   const turn=data.turns.at(-1);
   turn.attempt={id:body.request_id,answer:'',outcome:'skipped'};
   data.actions=actions;
   await onSkip?.(turn);
  }
  if(body?.action==='more'){
   await onMore?.();
   data.turns.push(exercise(body.request_id));
   data.actions=[];
  }
  return structuredClone(data);
 }});
 f.controller.identity(f.session);
 await f.show();
 return {...f,nextRequests:()=>f.requests.filter(r=>r.body?.action==='more')};
}

for(const outcome of ['correct','wrong','ambiguous'])test('one next exercise per completed '+outcome+' answer, with feedback retained',async()=>{
 const f=await practice({outcome});
 const input=f.host.querySelector('textarea');
 input.focus();
 await f.answer('auf');
 assert.equal(f.nextRequests().length,1);
 assert.equal(f.nextRequests()[0].body.text,'');
 assert.equal(f.messages.querySelectorAll('.coach-prompt').length,2);
 assert.equal(f.messages.querySelector('.coach-answer').textContent,'auf');
 assert.match(f.messages.querySelector('.coach-explanation').textContent,/Warten takes auf/);
 assert.equal(input.placeholder,'Answer or ask…');
 assert.equal(input.value,'');
 assert.equal(f.doc.activeElement,input);
 f.controller.localize();
 f.controller.identity(f.session);
 await f.flush();
 assert.equal(f.nextRequests().length,1);
 await f.answer('zweite');
 assert.equal(f.nextRequests().length,2);
 assert.equal(f.requests.filter(r=>r.body?.action==='answer').at(-1).body.turn_id,f.nextRequests()[0].body.request_id);
 assert.equal(f.messages.querySelectorAll('.coach-answer').length,2);
});

for(const options of [{assessment_state:'pending'},{assessment_state:'failed'},{assessment_state:'canceled'},
 {actions:[]},{onAnswer:t=>{t.attempt.id='another-request';}}]){
 test('no automatic request on '+(options.assessment_state|| (options.actions?'unavailable action':'stale result')),async()=>{
  const f=await practice(options);
  await f.answer('auf');
  assert.equal(f.nextRequests().length,0);
 });
}
test('an assessment that finishes offscreen advances only when Coach reopens',async()=>{
 let release;
 const f=await practice({onAnswer:()=>new Promise(resolve=>release=resolve)});
 await f.answer('auf');
 f.host.hidden=true;
 f.controller.route();
 release();
 await f.flush();
 assert.equal(f.nextRequests().length,0);
 await f.show();
 assert.equal(f.nextRequests().length,1);
 assert.equal(f.requests.filter(r=>r.body?.action==='entry').length,1);
 assert.equal(f.host.querySelector('textarea').placeholder,'Answer or ask…');
});

const yesterday=new Date(Date.now()-86400000).toISOString();
const finished=()=>({...exercise('yesterday'),at:yesterday,attempt:{
 id:'saved',at:yesterday,answer:'auf',outcome:'correct',assessment_state:'completed'
}});
function returning({turns=[finished()],actions=[more],onEntry}={}){
 const data={turns,actions,observations:[]};
 const f=fixture({request:async(_,options)=>{
  const action=options?.body?.action;
  if(action==='entry')await onEntry?.(data);
  if(action==='more'){
   data.turns.push(exercise('next'));
   data.actions=[];
  }
  return structuredClone(data);
 }});
 f.controller.identity(f.session);
 return {...f,data,posts:()=>f.requests.flatMap(r=>r.body?[r.body.action]:[])};
}
for(const attempt of [finished().attempt,{id:'skip',outcome:'skipped'}]){
 test('opening on a saved '+attempt.outcome+' exercise continues once after daily entry',async()=>{
  const f=returning({turns:[{...finished(),attempt}]});
  await f.show();
  assert.deepEqual(f.posts(),['entry','more']);
  assert.equal(f.requests.at(-1).body.text,'');
  assert.equal(f.host.querySelector('.coach-spoken-entry').dataset.spokenTurn,'next');
  f.doc.visibilityState='hidden';f.doc.dispatch('visibilitychange');
  f.doc.visibilityState='visible';f.doc.dispatch('visibilitychange');await f.flush();
  assert.deepEqual(f.posts(),['entry','more']);
 });
}
test('same-day return reads changes made in another client before continuing',async()=>{
 const f=returning({turns:[exercise('yesterday')],actions:[]});
 await f.show();
 f.host.hidden=true;f.controller.route();
 f.data.turns=[finished()];
 f.data.actions=[more];
 await f.show();
 assert.deepEqual(f.posts(),['entry','more']);
});
test('a new exercise from daily entry already continues the session',async()=>{
 const f=returning({onEntry:data=>{data.turns.push(exercise('daily'));data.actions=[];}});
 await f.show();
 assert.deepEqual(f.posts(),['entry']);
 assert.equal(f.host.querySelector('.coach-spoken-entry').dataset.spokenTurn,'daily');
});
test('resume requires a successful entry and an available More action',async()=>{
 for(const options of [{actions:[]},{onEntry:()=>{throw new TypeError('offline');}}]){
  const f=returning(options);
  await f.show();
  assert.deepEqual(f.posts(),['entry']);
 }
});
test('resume distinguishes a question before the answer from a later chat',async()=>{
 for(const offset of [-1000,1000]){
  const at=new Date(Date.parse(yesterday)+offset).toISOString();
  const f=returning({turns:[finished(),{id:'question',kind:'clarification',state:'completed',at}]});
  await f.show();
  assert.deepEqual(f.posts(),offset<0?['entry','more']:['entry']);
 }
});
for(const state of ['pending','failed','canceled']){
 test('a '+state+' next request or assessment never triggers More on open',async()=>{
  for(const turns of [[finished(),{id:'later',state}],
   [{...finished(),attempt:{...finished().attempt,assessment_state:state}}]]){
   const f=returning({turns});
   await f.show();
   assert.deepEqual(f.posts(),['entry']);
  }
 });
}
test('hiding Coach during daily entry defers continuation until visible',async()=>{
 let release;
 const f=returning({onEntry:()=>new Promise(resolve=>release=resolve)});
 await f.show();
 f.doc.visibilityState='hidden';f.doc.dispatch('visibilitychange');
 release();await f.flush();
 assert.deepEqual(f.posts(),['entry']);
 f.doc.visibilityState='visible';f.doc.dispatch('visibilitychange');await f.flush();
 assert.deepEqual(f.posts(),['entry','more']);
});
test('a draft typed during generation stays in the shared input',async()=>{
 let release;
 const f=await practice({onMore:()=>new Promise(resolve=>release=resolve)});
 await f.answer('auf');
 assert.ok(f.host.querySelector('.coach-stop'));
 const input=f.host.querySelector('textarea');
 input.value='Why?';input.oninput();
 release();await f.flush();
 assert.equal(input.value,'Why?');
 assert.equal(input.placeholder,'Answer or ask…');
});
test('Stop cancels only the next exercise and ignores a late prompt',async()=>{
 let release;
 const f=await practice({onMore:()=>new Promise(resolve=>release=resolve)});
 await f.answer('auf');
 const next=f.nextRequests()[0];
 await f.host.querySelector('form').onsubmit({preventDefault(){}});
 assert.equal(f.requests.at(-1).body.action,'cancel');
 assert.equal(f.requests.at(-1).body.turn_id,next.body.request_id);
 assert.ok(next.signal.aborted);
 release();
 await f.flush();
 assert.equal(f.messages.querySelectorAll('.coach-prompt').length,1);
 assert.equal(f.messages.querySelector('.coach-answer').textContent,'auf');
 assert.match(f.messages.querySelector('.coach-explanation').textContent,/Warten takes auf/);
 assert.equal(f.nextRequests().length,1);
});
test('a failed next request keeps the assessment and does not retry',async()=>{
 const f=await practice({onMore:()=>{throw new TypeError('offline');}});
 await f.answer('auf');
 f.controller.localize();
 await f.flush();
 assert.match(f.messages.querySelector('.coach-explanation').textContent,/Warten takes auf/);
 assert.ok(f.host.querySelector('.coach-status').textContent);
 f.host.hidden=true;f.controller.route();await f.show();
 assert.equal(f.nextRequests().length,1);
});
test('a confirmed skip advances once, without submitting a partial answer',async()=>{
 const f=await practice();
 const input=f.host.querySelector('textarea');
 input.value='unfinished';input.oninput();
 const skip=f.messages.querySelector('.coach-skip');
 skip.onclick();skip.onclick();await f.flush();
 assert.deepEqual(f.requests.slice(-2).map(r=>[r.body.action,r.body.turn_id,r.body.text]),[['skip','first',''],['more','','']]);
 assert.equal(f.nextRequests().length,1);
 assert.equal(f.messages.querySelector('.coach-answer'),null);
 assert.match(f.messages.textContent,/Skipped/);
 assert.equal(input.placeholder,'Answer or ask…');
 assert.equal(input.value,'');
 assert.equal(f.messages.querySelectorAll('.coach-skip').length,1);
 assert.equal(f.host.querySelector('.coach-spoken-entry').dataset.spokenTurn,f.nextRequests()[0].body.request_id);
});
test('failed skip retains the draft and never generates a prompt',async()=>{
 const f=await practice({onSkip:()=>{throw new TypeError('offline');}});
 const input=f.host.querySelector('textarea');
 input.value='unfinished';input.oninput();
 f.messages.querySelector('.coach-skip').onclick();await f.flush();
 assert.equal(input.value,'unfinished');
 assert.equal(f.nextRequests().length,0);
});
test('a tentative answer with a question mark is graded when the model recognizes an attempt',async()=>{
 const f=await practice();
 await f.answer('auf?');
 assert.equal(f.messages.querySelector('.coach-answer').textContent,'auf?');
 assert.equal(f.nextRequests().length,1);
});
