import test from 'node:test';
import assert from 'node:assert/strict';
import {fixture,photoDecoder} from './coach-mount-fixture.mjs';
test('context translation highlights only literal target without interpreting markup',async()=>{
 const prompt='Ich muss das Paket abholen.';
 const f=fixture({snapshot:{turns:[{id:'word',state:'completed',kind:'context_translation',prompt,target_text:'abholen',answer_language:'en',message:'Translate abholen into English.'}],observations:[]}});
 f.controller.identity(f.session);await f.show();
 assert.equal(f.messages.querySelector('.coach-prompt').textContent,prompt);
 assert.equal(f.messages.querySelector('.coach-prompt').querySelector('strong')?.textContent,'abholen');
 const composer=f.host.querySelector('textarea');assert.equal(composer.placeholder,'Your answer','the composer answers the open exercise');assert.equal(composer.getAttribute('lang'),null);
 assert.equal(f.messages.querySelector('input'),null,'no second input inside the transcript');
});
test('pending entry exposes cancellation and cancel wins over a late entry response',async()=>{
 let release;const f=fixture({request:async(_,options)=>options?.body?.action==='entry'?await new Promise(r=>release=r):{turns:[{id:'canceled',state:'canceled'}],observations:[]}});
 f.controller.identity(f.session);await f.show();
 const entry=f.requests.find(r=>r.body?.action==='entry');assert.ok(entry);
 assert.equal(f.host.querySelector('.coach-stop'),null,'a fast entry receipt must not flash Stop');
 await new Promise(r=>setTimeout(r,750));await f.flush();
 const cancel=f.host.querySelector('.coach-stop');
 assert.ok(cancel,'slow pending entry must expose composer Stop');
 await f.host.querySelector('form').onsubmit({preventDefault(){}});await f.flush();
 assert.equal(entry.signal.aborted,true);
 assert.equal(f.requests.at(-1).body.action,'cancel');
 assert.equal(f.requests.at(-1).body.turn_id,entry.body.request_id);
 release({turns:[{id:'late',message:'Late entry',state:'completed'}],observations:[]});await f.flush();
 assert.doesNotMatch(f.messages.textContent,/Late entry/);
});
test('Latest in expanded history collapses and requests bottom without a snapshot change',async()=>{
 const f=fixture({snapshot:{turns:[{id:'old',message:'Old message',state:'completed',at:'2000-01-01T12:00:00Z'}],observations:[]}});
 f.controller.identity(f.session);await f.show();
 f.messages.querySelectorAll('button').find(b=>b.textContent==='Earlier').onclick();await f.flush();
 assert.equal(f.messages.scrollTop,0);
 f.controller.localize();await f.flush();assert.equal(f.messages.scrollTop,0,'manual history reading stays put');
 const latest=f.messages.querySelectorAll('button').find(b=>b.textContent==='Latest');assert.ok(latest);
 latest.onclick();await f.flush();
 assert.equal(f.messages.scrollTop,800,'explicit Latest requests bottom');
 assert.equal(f.messages.querySelectorAll('button').find(b=>b.textContent==='Earlier').getAttribute('aria-expanded'),'false');
});
test('composer menu includes every command and a detached old-owner command cannot send',async()=>{
 const actions=['reveal','progress','more','explain','practice'].map(action=>({action,turn_id:'exercise'}));
 const f=fixture({snapshot:{turns:[],observations:[],actions}});f.controller.identity(f.session);await f.show();
 const menu=f.host.querySelector('.coach-command-menu'),trigger=f.host.querySelector('.coach-menu-trigger');
 assert.equal(menu.children.length,7);const before=f.requests.length;trigger.onclick();assert.equal(f.requests.length,before);
 const old=menu.children[0];f.controller.identity({user:{id:'different'},csrf_token:'synthetic'});await f.flush();
 const switched=f.requests.length;await old.onclick();assert.equal(f.requests.length,switched);assert.equal(menu.hidden,true);
 f.controller.identity(null);assert.ok(menu.children.every(b=>b.disabled));
});
test('busy menu stays discoverable with disabled commands and opening sends nothing',async()=>{
 let release;const f=fixture({request:async(_,options)=>options?.body?.action==='entry'?await new Promise(r=>release=r):{turns:[],observations:[]}});f.controller.identity(f.session);await f.show();
 const trigger=f.host.querySelector('.coach-menu-trigger'),menu=f.host.querySelector('.coach-command-menu');
 assert.equal(trigger.disabled,false);assert.ok(menu.children.every(b=>b.disabled));const before=f.requests.length;trigger.onclick();assert.equal(f.requests.length,before);
 release({turns:[],observations:[]});await f.flush();
});
const snapshot={turns:[{id:'exercise',state:'completed',kind:'cloze',prompt:'Ich warte ___ den Bus.'}],observations:[]};
test('only authenticated visible entry posts; hidden preload and background visibility do not',async()=>{
 const f=fixture({snapshot});f.controller.identity(f.session);await f.flush();assert.equal(f.requests.length,0);
 f.doc.visibilityState='hidden';await f.show();assert.equal(f.requests.length,0);
 f.doc.visibilityState='visible';f.doc.dispatch('visibilitychange');await f.flush();
 assert.deepEqual(f.requests.map(r=>r.body?.action??r.path),['/v1/learning/coach','entry'],'history renders before entry admission');
 assert.equal(f.requests[1].body.time_zone,Intl.DateTimeFormat().resolvedOptions().timeZone);
 f.host.hidden=true;f.controller.route();f.doc.dispatch('visibilitychange');await f.flush();
 assert.equal(f.requests.length,2);
 f.controller.identity(null);f.host.hidden=false;f.controller.route();await f.flush();assert.equal(f.requests.length,2);
});
test('initial data anchors once; localization, profile receipts, and older reading do not follow',async()=>{
 const f=fixture({snapshot});f.controller.identity(f.session);await f.show();
 assert.equal(f.messages.scrollTop,800);
 // A render may preserve the same offset; count actual bottom requests by changing
 // synthetic layout height before an unrelated localization render.
 f.messages.scrollHeight=1500;f.controller.localize();await f.flush();assert.equal(f.messages.scrollTop,800);
 f.messages.dispatch('wheel');f.messages.scrollTop=100;f.messages.dispatch('scroll');
 snapshot.turns.push({id:'new',state:'completed',message:'New message'});
 f.doc.dispatch('visibilitychange');await f.flush();assert.equal(f.messages.scrollTop,100);
 f.controller.localize();await f.flush();assert.equal(f.messages.scrollTop,100);
});
test('new messages follow near the bottom and own send follows from older reading',async()=>{
 let current=structuredClone(snapshot);const f=fixture({request:async()=>structuredClone(current)});
 f.controller.identity(f.session);await f.show();
 f.messages.scrollHeight=1600;
 // User is near the bottom before a new response arrives.
 f.messages.scrollTop=1200;f.messages.dispatch('scroll');
 current.turns.push({id:'another',message:'Another answer',state:'completed'});
 f.doc.dispatch('visibilitychange');await f.flush();assert.equal(f.messages.scrollTop,1200);
 f.messages.dispatch('wheel');f.messages.scrollTop=50;f.messages.dispatch('scroll');
 const form=f.host.querySelector('form'),input=f.host.querySelector('textarea');input.value='My question';
 await form.onsubmit({preventDefault(){}});await f.flush();assert.equal(f.messages.scrollTop,1200);
});
test('old greetings stay saved but never render, checking has an accessible label',async()=>{
 const data={turns:[{id:'offer',is_offer:true,message:'Legacy offer'},{id:'nudge',kind:'nudge',message:'Legacy nudge'},{id:'pending',kind:'cloze',prompt:'___',attempt:{answer:'auf',assessment_state:'pending'}}],observations:[]};
 const f=fixture({snapshot:data});f.controller.identity(f.session);await f.show();
 assert.doesNotMatch(f.messages.textContent,/Legacy/);assert.equal(data.turns.length,3);
 assert.equal(f.messages.querySelector('.coach-checking').getAttribute('aria-label'),'Checking…');
});
test('profile and seen receipt changes preserve offset, explicit answer follows from history',async()=>{
 const current=structuredClone(snapshot);const f=fixture({request:async()=>structuredClone(current)});
 f.controller.identity(f.session);await f.show();
 f.messages.scrollHeight=1800;
 current.observations=[{target:'grammar',language:'de',count:1}];current.turns[0].seen_version='seen';
 f.doc.dispatch('visibilitychange');await f.flush();assert.equal(f.messages.scrollTop,800);
 f.messages.dispatch('wheel');f.messages.scrollTop=50;f.messages.dispatch('scroll');
 await f.answer('auf');assert.equal(f.messages.scrollTop,1400);
});

test('Coach offers a separate grounded spoken exercise with text fallback',async()=>{
 const f=fixture({snapshot:{turns:[{id:'original',state:'completed',kind:'short_rephrase',prompt:'Explain your original intention.',message:'Use a full sentence.'}],observations:[]}});
 f.controller.identity(f.session);await f.show();
 const button=f.host.querySelector('.coach-spoken-entry');assert.ok(button,'explicit spoken exercise entry');assert.equal(button.dataset.spokenTurn,'original');
 assert.equal(f.host.querySelector('textarea').placeholder,'Your answer','text fallback is the composer');
});

test('spoken intent offers closed privacy disclosure without requests',async()=>{
 const {mountSpokenAnswer}=await import('../coach-spoken-view.mjs');const f=fixture();let calls=0;
 mountSpokenAnswer({host:f.host,document:f.doc,locale:()=> 'en',api:{request:()=>{calls++;}},onApply:()=>{},onCreated:()=>{},unauthorized:()=>{}});
 const disclosure=f.host.querySelectorAll('dialog').at(-1).querySelector('details');assert.ok(disclosure,'privacy explanation available at spoken intent');
 assert.equal(disclosure.open===true,false);assert.match(disclosure.textContent,/OpenAI/);assert.match(disclosure.textContent,/24 hours/);assert.match(disclosure.textContent,/paid/i);assert.equal(calls,0);
});

test('spoken task keeps contextual target, full instructions and literal clue',async()=>{
 const {spokenTaskContent}=await import('../coach-spoken-view.mjs');const f=fixture();
 const task=spokenTaskContent({kind:'spoken_answer',original_kind:'context_translation',prompt:'Ich warte auf den Bus.',target_text:'warte',message:'Translate only the highlighted word into English.',clue:'<literal clue>'},f.doc);
 assert.equal(task.querySelector('strong').textContent,'warte');assert.match(task.textContent,/Translate only the highlighted word into English\./);assert.match(task.textContent,/<literal clue>/);
});

test('camera and file capture are explicit menu actions with preview removal before Send',async()=>{
 const f=fixture({snapshot:{turns:[],observations:[],actions:[]}});f.controller.identity(f.session);await f.show();
 const menu=f.host.querySelector('.coach-command-menu');
 assert.ok(menu.children.find(b=>b.textContent==='Camera'),'camera action missing');
 assert.ok(menu.children.find(b=>b.textContent==='Photo'),'library fallback missing');
 const capture=f.host.querySelectorAll('input').find(e=>e.hasAttribute('data-camera'));assert.equal(capture.getAttribute('capture'),'environment');assert.equal(capture.getAttribute('accept'),'image/jpeg,image/png');
 const preview=f.host.querySelector('.coach-photo-preview');assert.ok(preview);assert.equal(preview.hidden,true);
});

test('selecting a photo previews it without posting; explicit Send associates literal text and bytes',async()=>{
 const f=fixture({snapshot:{turns:[],observations:[],actions:[]}});f.controller.identity(f.session);await f.show();
 const bytes=Uint8Array.from(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aXjUAAAAASUVORK5CYII=','base64'));
 const picker=f.host.querySelectorAll('input').find(e=>!e.hasAttribute('data-camera'));
 photoDecoder(f.doc,bytes);
 const before=f.requests.length;picker.files=[{type:'image/png',size:bytes.length,arrayBuffer:async()=>bytes.buffer}];await picker.onchange();
 assert.equal(f.requests.length,before);assert.equal(f.host.querySelector('.coach-photo-preview').hidden,false);
 const input=f.host.querySelector('textarea');input.value='  literal photo question  ';await f.host.querySelector('form').onsubmit({preventDefault(){}});
 const request=f.requests.find(r=>r.body?.action==='message');assert.equal(request.body.image,Buffer.from(bytes).toString('base64'));assert.equal(request.body.text,'  literal photo question  ');
 assert.equal(f.host.querySelector('.coach-photo-preview').hidden,true);
});

test('old-owner picker completion cannot attach a photo to a replacement owner',async()=>{
 const f=fixture({snapshot:{turns:[],observations:[],actions:[]}});f.controller.identity(f.session);await f.show();
 const old=f.host.querySelectorAll('input').find(e=>!e.hasAttribute('data-camera'));
 f.controller.identity({user:{id:'replacement'},csrf_token:'synthetic'});await f.flush();
 const bytes=Uint8Array.from(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aXjUAAAAASUVORK5CYII=','base64'));
 old.files=[{type:'image/png',size:bytes.length,arrayBuffer:async()=>bytes.buffer}];await old.onchange();
 assert.equal(f.host.querySelector('.coach-photo-preview').hidden,true);
});

test('owner replacement while draft persistence settles cannot send old literal text',async()=>{
 const f=fixture({snapshot:{turns:[],observations:[],actions:[]}});f.controller.identity(f.session);await f.show();
 f.host.querySelector('textarea').value='old owner private literal';
 const sending=f.host.querySelector('form').onsubmit({preventDefault(){}});
 f.controller.identity({user:{id:'replacement'},csrf_token:'synthetic'});
 assert.doesNotMatch(f.messages.textContent,/old owner private literal/);
 await sending;await f.flush();assert.equal(f.requests.filter(r=>r.body?.action==='message'&&r.body.owner_id==='replacement').length,0);
});

for(const change of ['remove','replace','expire'])test(`mounted send cannot dispatch photo after ${change} while persistence yields`,async()=>{
 const f=fixture();f.controller.identity(f.session);await f.show();photoDecoder(f.doc);
 const bytes=Uint8Array.from(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aXjUAAAAASUVORK5CYII=','base64'));
 const select=async()=>{const picker=f.host.querySelectorAll('input').find(e=>!e.hasAttribute('data-camera'));picker.files=[{type:'image/png',size:bytes.length,arrayBuffer:async()=>bytes.buffer}];await picker.onchange();};
 await select();assert.equal(f.host.querySelector('.coach-photo-preview').hidden,false);
 const input=f.host.querySelector('textarea');input.value='literal';const sending=f.host.querySelector('form').onsubmit({preventDefault(){}});
 const oldNow=Date.now;
 try {
  if(change==='remove')f.host.querySelector('.coach-photo-preview').querySelectorAll('button').find(b=>b.textContent==='Remove photo').onclick();
  if(change==='replace')await select();
  if(change==='expire')Date.now=()=>oldNow()+86400001;
  await sending;assert.equal(f.requests.filter(r=>r.body?.action==='message').length,0);
 }finally{Date.now=oldNow;}
});
test('latest failed turn offers an inline retry that requests another exercise',async()=>{
 const f=fixture({snapshot:{turns:[{id:'failed',state:'failed',at:new Date().toISOString()}],observations:[],actions:[{action:'more',turn_id:''},{action:'progress',turn_id:''}]}});
 f.controller.identity(f.session);await f.show();
 const retry=f.messages.querySelector('.coach-retry');
 assert.ok(retry,'failed latest turn must expose retry');
 assert.match(f.messages.textContent,/Couldn’t prepare this exercise/);
 const before=f.requests.length;await retry.onclick();await f.flush();
 assert.equal(f.requests.slice(before).find(r=>r.body?.action==='more')?.body.action,'more');
});
test('one composer: answers the open exercise, Ask switches to chat and keeps both drafts',async()=>{
 const f=fixture({snapshot:{turns:[{id:'task',state:'completed',kind:'cloze',language:'de',prompt:'Dann ___ ich nach Hause.',message:'Fill in the missing auxiliary verb.',clue:'Before the championship.'}],observations:[]}});
 f.controller.identity(f.session);await f.show();
 const composer=f.host.querySelector('textarea'),chip=label=>f.host.querySelector('.coach-composer-chips').querySelectorAll('button').find(b=>b.textContent===label);
 assert.equal(composer.getAttribute('lang'),'de');assert.equal(composer.className,'coach-target');
 assert.equal(f.messages.querySelector('.coach-prompt').getAttribute('lang'),'de');
 assert.ok(f.messages.querySelector('.coach-clue').className.includes('coach-support'));
 composer.value='bin';composer.oninput();
 chip('Ask a question').onclick();await f.flush();
 assert.equal(composer.placeholder,'Message');assert.equal(composer.value,'');assert.equal(composer.getAttribute('lang'),null);
 composer.value='Why haben?';composer.oninput();
 chip('Back to the exercise').onclick();await f.flush();
 assert.equal(composer.placeholder,'Your answer');assert.equal(composer.value,'bin','answer draft survives');
 chip('Ask a question').onclick();await f.flush();assert.equal(composer.value,'Why haben?','message draft survives');
 void f.host.querySelector('form').onsubmit({preventDefault(){}});await f.flush();
 assert.equal(f.requests.at(-1).body.action,'message');
 chip('Back to the exercise').onclick();await f.flush();
 void f.host.querySelector('form').onsubmit({preventDefault(){}});await f.flush();
 assert.equal(f.requests.at(-1).body.action,'answer');assert.equal(f.requests.at(-1).body.text,'bin');assert.equal(f.requests.at(-1).body.turn_id,'task');
});
test('same-day readiness/localization/background refresh never adds daily admission',async()=>{
 const f=fixture({snapshot});f.controller.identity(f.session);await f.show();
 const count=()=>f.requests.filter(r=>r.body?.action==='entry').length;assert.equal(count(),1);
 f.controller.localize();f.controller.identity(f.session);await f.flush();assert.equal(count(),1);
 f.doc.visibilityState='hidden';f.doc.dispatch('visibilitychange');f.doc.visibilityState='visible';f.doc.dispatch('visibilitychange');await f.flush();
 assert.equal(count(),1,'returning visibility reloads saved history without another entry POST');
});
