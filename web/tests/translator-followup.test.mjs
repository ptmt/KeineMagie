import test from 'node:test';
import assert from 'node:assert/strict';
import {createFollowupState, followupLabels} from '../translator-followup.mjs';
const record={id:'saved',text:'лук',translation:'Zwiebel',source_language:'ru',target_language:'de'};
test('discussion coalesces sends, retains draft and request ID on retry, ignores stale selected output',async()=>{
 let release;const sent=[];const updates=[];let failed=true;
 const state=createFollowupState({api:{request:async(path,options)=>{sent.push([path,options]);await new Promise(r=>release=r);if(failed)throw Object.assign(new Error('offline'),{status:502});return {...record,followups:[{request_id:options.body.request_id,question:options.body.question,answer:'Это оружие.',revised_text:'Bogen'}]};}},changed:()=>{},saved:r=>updates.push(r),locale:()=> 'ru',requestID:()=> 'same-retry-id'});
 state.identity({user:{id:'owner'},csrf_token:'csrf'},true);state.select(record);state.draft('Я имел в виду оружие');
 const first=state.send();const double=state.send();assert.equal(sent.length,1);assert.equal(first,double);release();await first;
 assert.equal(state.current().draft,'Я имел в виду оружие');assert.equal(state.current().error,502);
 failed=false;const retry=state.send();assert.equal(sent[1][1].body.request_id,'same-retry-id');state.select({...record,id:'new'});release();await retry;
 assert.equal(state.current().record.id,'new');assert.equal(state.current().record.followups,undefined);assert.equal(updates.length,1);
 state.select(updates[0]);assert.equal(state.current().record.followups.length,1);assert.equal(state.current().draft,'');
});
test('owner replacement erases drafts and fences late private responses',async()=>{
 let release;let saved=0;const state=createFollowupState({api:{request:()=>new Promise(r=>release=r)},changed:()=>{},saved:()=>saved++,locale:()=> 'en',requestID:()=> 'r'});
 state.identity({user:{id:'A'},csrf_token:'a'},true);state.select(record);state.draft('private');const task=state.send();state.identity({user:{id:'B'},csrf_token:'b'},true);release({...record,followups:[{answer:'private'}]});await task;
 assert.equal(state.current(),null);assert.equal(saved,0);state.select(record);assert.equal(state.current().draft,'');
});
test('reopening a saved original clears the applied selection so its revision can be used again',()=>{
 const state=createFollowupState({api:{},changed:()=>{},saved:()=>{},locale:()=> 'en'});
 state.identity({user:{id:'owner'}},true);state.select(record);state.applied(0);
 state.select(record);
 assert.equal(state.current().applied,null);
});
test('cached retry accepts its committed turn even when another client has appended a later question',async()=>{
 const turns=[{request_id:'retry',question:'context',answer:'answer',revised_text:null},{request_id:'later',question:'later',answer:'later answer',revised_text:null}];
 let saved;
 const state=createFollowupState({api:{request:async()=>({...record,followups:turns})},changed:()=>{},saved:r=>saved=r,locale:()=> 'en',requestID:()=> 'retry'});
 state.identity({user:{id:'owner'}},true);state.select(record);state.draft('context');await state.send();
 assert.equal(saved?.followups.length,2);
 assert.equal(state.current().draft,'');
});
test('retry identity includes current paired draft without replacing immutable original',async()=>{
 let id=0,draft={current_source:'paired source 😀\n',current_translation:'manual output\n'};const sent=[];
 const state=createFollowupState({api:{request:async(path,{body})=>{sent.push(body);throw Object.assign(new Error('offline'),{status:502});}},currentDraft:()=>draft,changed:()=>{},saved:()=>{},locale:()=> 'en',requestID:()=>String(++id)});
 state.identity({user:{id:'owner'}},true);state.select(record);state.draft('context');await state.send();await state.send();
 assert.equal(sent[0].current_source,draft.current_source);assert.equal(sent[0].current_translation,draft.current_translation);assert.equal(sent[0].request_id,sent[1].request_id);
 draft={...draft,current_translation:'changed after failure'};await state.send();assert.notEqual(sent[1].request_id,sent[2].request_id);assert.equal(state.current().record.translation,'Zwiebel');
});

test('oversize current pair stays local with a specific discussion limit',async()=>{
 let calls=0;const state=createFollowupState({api:{request:async()=>{calls++;}},currentDraft:()=>({current_source:'x',current_translation:'😀'.repeat(8001)}),changed:()=>{},saved:()=>{},locale:()=> 'en'});
 state.identity({user:{id:'owner'}},true);state.select(record);state.draft('question');await state.send();assert.equal(calls,0);assert.equal(state.current().error,'draft-limit');assert.equal(state.current().draft,'question');
});
test('selection captures exact UTF-16 occurrence and sends only on explicit confirmation',async()=>{
 const pair={current_source:'  лук 😀 лук\n',current_translation:'  bow 😀 bow\n'};
 const sent=[],updates=[];
 const state=createFollowupState({api:{request:async(path,options)=>{sent.push([path,options]);return {...record,followups:[{...options.body,answer:'Selected occurrence',revised_text:'proposal'}]};}},currentDraft:()=>pair,changed:()=>{},saved:r=>updates.push(r),locale:()=> 'ru',requestID:()=> 'selection-request'});
 state.identity({user:{id:'owner'},csrf_token:'csrf'},true);state.select(record);state.draft('generic question kept');
 assert.equal(typeof state.captureSelection,'function');
 const capture=state.captureSelection({field:'translation',start:9,end:12});
 assert.deepEqual(capture,{owner_id:'owner',history_id:'saved',field:'translation',start:9,end:12,selected_text:'bow',...pair,expected_turns:0});
 assert.equal(Object.isFrozen(capture),true);assert.equal(sent.length,0);
 await state.sendSelection(capture,'Почему это слово?');
 assert.equal(sent.length,1);
 const [path,options]=sent[0],body=options.body;
 assert.equal(path,'/v1/translation-followups');assert.equal(options.method,'POST');assert.equal(options.csrf,'csrf');
 assert.deepEqual(Object.keys(body).sort(),['history_id','request_id','question','locale','expected_turns','current_source','current_translation','selection'].sort());
 assert.equal(body.history_id,'saved');assert.equal(body.request_id,'selection-request');assert.equal(body.locale,'ru');assert.equal(body.expected_turns,0);
 assert.equal(body.current_source,pair.current_source);assert.equal(body.current_translation,pair.current_translation);
 assert.equal(body.question,'Почему это слово?');assert.deepEqual(body.selection,{field:'translation',unit:'UTF-16',start:9,end:12,text:'bow'});
 assert.equal(updates.length,1);assert.equal(state.current().record.text,record.text);assert.equal(state.current().record.translation,record.translation);
 assert.equal(state.current().draft,'generic question kept');assert.equal(state.current().applied,null);
});

test('selection capture validates paired text and UTF-16 boundaries without normalization',()=>{
 let pair={current_source:'лук 😀 лук e\u0301\n',current_translation:'bow'};
 const state=createFollowupState({api:{request:()=>assert.fail('capture must be local')},currentDraft:()=>pair,changed:()=>{},saved:()=>{},locale:()=> 'en'});
 assert.equal(state.captureSelection({field:'source',start:0,end:3}),null);
 state.identity({user:{id:'owner'}},true);state.select(record);
 for(const range of [undefined,{}, {field:'other',start:0,end:1},{field:'source',start:-1,end:1},{field:'source',start:0,end:99},{field:'source',start:1,end:1},{field:'source',start:3,end:1},{field:'source',start:0.5,end:2},{field:'source',start:4,end:5},{field:'source',start:5,end:6}])assert.equal(state.captureSelection(range),null);
 assert.equal(state.captureSelection({field:'source',start:4,end:6}).selected_text,'😀');
 assert.equal(state.captureSelection({field:'source',start:7,end:10}).selected_text,'лук');
 assert.equal(state.captureSelection({field:'source',start:11,end:14}).selected_text,'e\u0301\n');
 for(const invalid of [null,{}, {current_source:'x'},{current_source:42,current_translation:'y'}, {current_source:'x',current_translation:'😀'.repeat(8001)}]){pair=invalid;assert.equal(state.captureSelection({field:'source',start:0,end:1}),null);}
});

test('selection rejects stale draft, record, owner and foreign captures before transport',async t=>{
 const cases={
  source:({pair})=>{pair.current_source+='!';},
  translation:({pair})=>{pair.current_translation+='!';},
  detached:({state})=>state.select(null),
  history:({state})=>state.select({...record,id:'other'}),
  'history round trip':({state})=>{state.select({...record,id:'other'});state.select(record);},
  'same record reopened':({state})=>state.select(record),
  'record mutated':({state})=>{state.current().record.translation+='!';},
  'thread mutated':({state})=>{state.current().record.followups=[{question:'new'}];},
  owner:({state})=>{state.identity({user:{id:'other'}},true);state.select(record);},
  'owner round trip':({state})=>{state.identity(null,false);state.identity({user:{id:'owner'}},true);state.select(record);},
  forged:({capture})=>({...capture}),
 };
 for(const [name,change] of Object.entries(cases))await t.test(name,async()=>{
  const pair={current_source:'лук',current_translation:'bow'},sent=[];
  const state=createFollowupState({api:{request:async(path,{body})=>{sent.push(body);throw new Error('offline');}},currentDraft:()=>pair,changed:()=>{},saved:()=>{},locale:()=> 'en',requestID:()=> 'r'});
  state.identity({user:{id:'owner'}},true);state.select({...record});
  let capture=state.captureSelection({field:'source',start:0,end:3});
  const replacement=change({state,pair,capture});if(name==='forged')capture=replacement;
  await state.sendSelection(capture,'Why?');assert.equal(sent.length,0);
 });
});

test('selection rejects empty questions and counts the complete wire question against the cap',async()=>{
 const sent=[];
 const state=createFollowupState({api:{request:async(path,{body})=>{sent.push(body);throw new Error('offline');}},currentDraft:()=>({current_source:'😀'.repeat(8000),current_translation:'y'}),changed:()=>{},saved:()=>{},locale:()=> 'en',requestID:()=> 'r'});
 state.identity({user:{id:'owner'}},true);state.select(record);
 const capture=state.captureSelection({field:'source',start:0,end:2});
 for(const question of [undefined,null,42,'','  \n','😀'.repeat(2001)])await state.sendSelection(capture,question);
 assert.equal(sent.length,0);
 const question='😀'.repeat(2000);
 await state.sendSelection(capture,question);assert.equal(sent.length,1);assert.equal([...sent[0].question].length,2000);
 await state.sendSelection(capture,question+'😀');assert.equal(sent.length,1);
});

test('selection retries coalesce and fingerprint the occurrence while retaining generic draft',async()=>{
 let release,id=0;const sent=[],pair={current_source:'bow bow',current_translation:'лук лук'};
 const state=createFollowupState({api:{request:(path,options)=>{sent.push(options);return new Promise((resolve,reject)=>{release=()=>reject(Object.assign(new Error('offline'),{status:502}));});}},currentDraft:()=>pair,changed:()=>{},saved:()=>assert.fail('failed request cannot save'),locale:()=> 'en',requestID:()=>String(++id)});
 state.identity({user:{id:'owner'},csrf_token:'csrf'},true);state.select(record);state.draft('generic');
 const first=state.captureSelection({field:'source',start:0,end:3});
 let task=state.sendSelection(first,'Why?');assert.equal(state.sendSelection(first,'Why?'),task);assert.equal(sent.length,1);release();await task;
 task=state.sendSelection(first,'Why?');release();await task;assert.equal(sent[0].body.request_id,sent[1].body.request_id);
 const second=state.captureSelection({field:'source',start:4,end:7});
 task=state.sendSelection(second,'Why?');release();await task;assert.notEqual(sent[1].body.request_id,sent[2].body.request_id);
 assert.equal(sent[2].body.selection.start,4);assert.equal(state.current().draft,'generic');assert.equal(state.current().error,502);
});

test('selection shares readiness, turn cap and owner response fencing with generic clarify',async()=>{
 let release;const sent=[],saved=[];
 const state=createFollowupState({api:{request:(path,options)=>{sent.push(options);return new Promise(r=>release=()=>r({...record,id:options.body.history_id,followups:[{request_id:options.body.request_id,question:options.body.question,answer:'private',revised_text:null}]}));}},currentDraft:()=>({current_source:'лук',current_translation:'bow'}),changed:()=>{},saved:r=>saved.push(r),locale:()=> 'en',requestID:()=> 'r'});
 state.identity({user:{id:'owner'}},false);state.select(record);
 await state.sendSelection(state.captureSelection({field:'source',start:0,end:3}),'Why?');assert.equal(sent.length,0);
 state.identity({user:{id:'owner'}},true);state.select({...record,followups:Array.from({length:6},()=>({question:'q',answer:'a',revised_text:null}))});
 await state.sendSelection(state.captureSelection({field:'source',start:0,end:3}),'Why?');assert.equal(sent.length,0);
 state.select({...record,id:'fresh'});
 const task=state.sendSelection(state.captureSelection({field:'translation',start:0,end:3}),'Why?');assert.equal(sent.length,1);
 state.identity({user:{id:'other'}},true);assert.equal(sent[0].signal.aborted,true);release();await task;assert.equal(saved.length,0);assert.equal(state.current(),null);
});

test('selection invalidation fences an edit followed by undo to identical text',async()=>{
 const pair={current_source:'лук',current_translation:'bow'},sent=[];
 const state=createFollowupState({api:{request:async(path,{body})=>{sent.push(body);throw new Error('offline');}},currentDraft:()=>pair,changed:()=>{},saved:()=>{},locale:()=> 'en',requestID:()=> 'r'});
 state.identity({user:{id:'owner'}},true);state.select(record);
 const capture=state.captureSelection({field:'source',start:0,end:3});
 assert.equal(typeof state.invalidateSelection,'function');
 pair.current_source='edited';state.invalidateSelection();pair.current_source='лук';
 await state.sendSelection(capture,'Why?');assert.equal(sent.length,0);
 await state.sendSelection(state.captureSelection({field:'source',start:0,end:3}),'Why?');assert.equal(sent.length,1);
});

test('selection proposal is disabled after edits and stale replies without losing saved history',async()=>{
 let resolve;const pair={current_source:'лук',current_translation:'bow'},saved=[];
 const state=createFollowupState({api:{request:(_,{body})=>new Promise(r=>resolve=()=>r({...record,followups:[{...body,answer:'answer',revised_text:'arch'}]}))},currentDraft:()=>pair,changed:()=>{},saved:r=>saved.push(r),locale:()=> 'en',requestID:()=> 's'});
 state.identity({user:{id:'A'}},true);state.select(record);
 const task=state.sendSelection(state.captureSelection({field:'translation',start:0,end:3}),'Why?');
 state.invalidateSelection();resolve();await task;
 assert.equal(saved.length,1);assert.equal(state.canApply(0),false);
 state.select(saved[0]);assert.equal(state.canApply(0),true);
 state.invalidateSelection();assert.equal(state.canApply(0),false);
});

test('later generic answer cannot reauthorize an edited selection proposal',async()=>{
 let recordWithTurns={...record,followups:[{request_id:'first',question:'selected',answer:'answer',revised_text:'arch',selection:{field:'translation',unit:'UTF-16',start:0,end:3,text:'bow'},current_source:'лук',current_translation:'bow'}]};
 const state=createFollowupState({api:{request:async(_,{body})=>({...recordWithTurns,followups:[...recordWithTurns.followups.map(t=>({...t})),{request_id:body.request_id,question:body.question,answer:'next',revised_text:null}]})},currentDraft:()=>({current_source:'лук',current_translation:'bow'}),changed:()=>{},saved:()=>{},locale:()=> 'en',requestID:()=> 'next'});
 state.identity({user:{id:'A'}},true);state.select(recordWithTurns);state.invalidateSelection();state.draft('next');await state.send();assert.equal(state.canApply(0),false);
});

test('selection response must acknowledge the exact occurrence and captured pair',async()=>{
 let saved=0;
 const state=createFollowupState({api:{request:async(_,{body})=>({...record,followups:[{request_id:body.request_id,question:body.question,answer:'answer',revised_text:'arch'}]})},currentDraft:()=>({current_source:'лук',current_translation:'bow'}),changed:()=>{},saved:()=>saved++,locale:()=> 'en',requestID:()=> 's'});
 state.identity({user:{id:'A'}},true);state.select(record);await state.sendSelection(state.captureSelection({field:'translation',start:0,end:3}),'Why?');assert.equal(saved,0);assert.equal(state.current().error,0);
});

test('all five dictionaries have identical keys and localized clarification',()=>{
 const keys=Object.keys(followupLabels.en).sort();assert.equal(Object.keys(followupLabels).length,5);
 for(const labels of Object.values(followupLabels))assert.deepEqual(Object.keys(labels).sort(),keys);
 assert.equal(followupLabels.ru.clarify,'Уточнить перевод');
});
