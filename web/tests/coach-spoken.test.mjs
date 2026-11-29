import test from 'node:test';
import assert from 'node:assert/strict';
import {createSpokenCapture} from '../coach-spoken.mjs';
const deferred=()=>{let resolve;const promise=new Promise(r=>resolve=r);return {promise,resolve};};
function setup({permission}={}) {
 const tracks=[{stops:0,stop(){this.stops++;}}];const records=[];const saved=new Map();let calls=0;
 class Recorder {static isTypeSupported(t){return t==='audio/webm;codecs=opus';} constructor(stream,options){this.stream=stream;this.mimeType=options.mimeType;this.state='inactive';records.push(this);}start(){this.state='recording';}stop(){this.state='inactive';this.ondataavailable?.({data:new Blob(['original recording'],{type:this.mimeType})});this.onstop?.();}}
 const capture=createSpokenCapture({secure:true,getUserMedia:()=>permission?.promise||Promise.resolve({getTracks:()=>tracks}),Recorder,save:async(k,v)=>saved.set(k,v),remove:async k=>saved.delete(k),load:async k=>saved.get(k),upload:async()=>{calls++;return {state:'completed',transcript:'Original',preview:'Original'};},changed(){}});
 capture.identity('owner','exercise');return {capture,tracks,records,saved,get calls(){return calls;}};
}
test('explicit stop retains preview and cancel after stop prevents upload',async()=>{
 const f=setup();await f.capture.record();assert.equal(f.capture.state.phase,'recording');await f.capture.stop();assert.equal(f.tracks[0].stops,1);assert.equal(f.calls,0);assert.equal(f.capture.state.phase,'preview');assert.equal(await f.capture.state.audio.text(),'original recording');
 await f.capture.cancel();assert.equal(f.capture.state.audio,null);assert.equal(f.saved.size,0);await f.capture.transcribe();assert.equal(f.calls,0);
});
test('late permission after owner replacement immediately stops every track',async()=>{
 const permission=deferred(),f=setup({permission});const pending=f.capture.record();f.capture.identity('other','exercise');permission.resolve({getTracks:()=>f.tracks});await pending;assert.equal(f.tracks[0].stops,1);assert.equal(f.records.length,0);assert.equal(f.capture.state.audio,null);
});
test('permission denial retains text fallback and permits explicit retry',async()=>{
 const f=setup({permission:{promise:Promise.reject(Object.assign(new Error(),{name:'NotAllowedError'}))}});await f.capture.record();assert.equal(f.capture.state.error,'permission_denied');assert.equal(f.capture.state.phase,'idle');assert.equal(f.calls,0);
});

test('multipart upload retains same-origin CSRF and browser boundary',async()=>{
 const {createAPI}=await import('../core.mjs');let sent;
 const api=createAPI(async(path,options)=>{sent=options;return new Response('{"state":"completed"}');});const form=new FormData();form.append('audio',new Blob(['audio']),'answer.webm');
 await api.request('/v1/learning/coach/spoken',{method:'POST',form,csrf:'csrf'});
 assert.equal(sent.body,form);assert.equal(sent.headers['Content-Type'],undefined);assert.equal(sent.headers['X-CSRF-Token'],'csrf');assert.equal(sent.credentials,'same-origin');assert.equal(sent.redirect,'error');
 await api.request('/v1/learning/coach/spoken?id=exercise-1');
 await assert.rejects(api.request('/v1/learning/coach/spoken?id=../private'));
});

test('late transcription cannot publish into another owner',async()=>{
 const pending=deferred(),tracks=[{stop(){}}];class Recorder {static isTypeSupported(){return true;}constructor(){this.state='inactive';this.mimeType='audio/webm';}start(){this.state='recording';}stop(){this.state='inactive';this.ondataavailable({data:new Blob(['recording'])});this.onstop();}}
 const capture=createSpokenCapture({secure:true,getUserMedia:async()=>({getTracks:()=>tracks}),Recorder,save:async()=>{},remove:async()=>{},load:async()=>null,upload:()=>pending.promise});capture.identity('one','s');await capture.record();await capture.stop();const sent=capture.transcribe();capture.identity('two','s');pending.resolve({state:'completed',transcript:'Old owner private text'});await sent;assert.equal(capture.state.result,null);assert.equal(capture.state.audio,null);
});

test('answer draft restore never replaces typing that happened during the read',async()=>{
 const {createSpokenAnswerJournal}=await import('../coach-spoken.mjs');const pending=deferred(),saved=[];const journal=createSpokenAnswerJournal({load:()=>pending.promise,save:async(...v)=>saved.push(v),remove:async()=>{}});journal.identity('one');const restore=journal.restore('s');await journal.set('s','New typing');pending.resolve({text:'Older saved text',expiresAt:Date.now()+1000});await restore;assert.equal(journal.get('s'),'New typing');journal.identity('two');assert.equal(journal.get('s'),'');assert.equal(saved[0][1].text,'New typing');
});

test('lost transcription acknowledgment persists intent before send and prevents a duplicate POST',async()=>{
 let calls=0,persisted;class Recorder{static isTypeSupported(){return true;}constructor(){this.state='inactive';}start(){this.state='recording';}stop(){this.state='inactive';this.ondataavailable({data:new Blob(['audio'])});this.onstop();}}
 const capture=createSpokenCapture({secure:true,getUserMedia:async()=>({getTracks:()=>[{stop(){}}]}),Recorder,save:async(_,v)=>{persisted=v;},load:async()=>persisted,remove:async()=>{},upload:async()=>{assert.equal(persisted.result.state,'dispatched');calls++;throw new TypeError('ack lost');}});
 capture.identity('one','s');await capture.record();await capture.stop();await capture.transcribe();await capture.transcribe();assert.equal(calls,1);assert.equal(capture.state.result.state,'dispatched');capture.close();await capture.restore();await capture.transcribe();assert.equal(calls,1);
});

test('edited preview survives reload while the original transcript remains literal',async()=>{
 const f=setup();await f.capture.record();await f.capture.stop();await f.capture.transcribe();await f.capture.editPreview('Learner edit');f.capture.close();await f.capture.restore();assert.equal(f.capture.state.result.transcript,'Original');assert.equal(f.capture.state.result.preview,'Learner edit');
});

test('explicit status recovery reads without another upload',async()=>{
 let uploads=0,reads=0;class Recorder{static isTypeSupported(){return true;}constructor(){this.state='inactive';}start(){this.state='recording';}stop(){this.state='inactive';this.ondataavailable({data:new Blob(['audio'])});this.onstop();}}
 const capture=createSpokenCapture({secure:true,getUserMedia:async()=>({getTracks:()=>[{stop(){}}]}),Recorder,save:async()=>{},load:async()=>null,remove:async()=>{},upload:async()=>{uploads++;throw new TypeError();},recover:async()=>{reads++;return {state:'completed',transcript:'Original',preview:'Original',revision:1};}});capture.identity('one','s');await capture.record();await capture.stop();await capture.transcribe();await capture.recover();assert.equal(reads,1);assert.equal(uploads,1);assert.equal(capture.state.result.transcript,'Original');
});

test('delayed old onstop cannot stop the replacement stream or resolve its stop',async()=>{
 const recordings=[],tracks=[];class Recorder{static isTypeSupported(){return true;}constructor(){this.state='inactive';recordings.push(this);}start(){this.state='recording';}stop(){this.state='inactive';}}
 const capture=createSpokenCapture({secure:true,getUserMedia:async()=>{const t={stops:0,stop(){this.stops++;}};tracks.push(t);return {getTracks:()=>[t]};},Recorder,save:async()=>{},load:async()=>null,remove:async()=>{},upload:async()=>{}});
 capture.identity('old','a');await capture.record();capture.identity('new','b');await capture.record();await recordings[0].onstop();assert.equal(tracks[1].stops,0);assert.equal(capture.state.phase,'recording');capture.close();
});

test('editing and recovering a recording never extend its fixed deadline',async()=>{
 const realNow=Date.now;let clock=1000;Date.now=()=>clock;try{const f=setup();await f.capture.record();await f.capture.stop();const deadline=[...f.saved.values()][0].expiresAt;await f.capture.transcribe();clock+=60000;await f.capture.editPreview('Edit');assert.equal([...f.saved.values()][0].expiresAt,deadline);f.capture.close();clock=deadline+1;await f.capture.restore();assert.equal(f.capture.state.audio,null);assert.equal(f.saved.size,0);}finally{Date.now=realNow;}
});

test('ready recovery releases a local-only send intent for an explicit upload',async()=>{
 let calls=0;const saved={audio:new Blob(['audio']),result:{state:'dispatched'},expiresAt:Date.now()+100000};const capture=createSpokenCapture({save:async()=>{},load:async()=>saved,remove:async()=>{},upload:async()=>{calls++;return {state:'completed',transcript:'Original',preview:'Original'};},recover:async()=>({state:'ready'})});capture.identity('one','s');await capture.restore();await capture.recover();await capture.transcribe();assert.equal(calls,1);
});

test('acknowledged preview revision persists before reopen without losing later edits',async()=>{
 const f=setup();await f.capture.record();await f.capture.stop();await f.capture.transcribe();await f.capture.editPreview('My edit');await f.capture.acknowledge({state:'completed',transcript:'Original',preview:'My edit',revision:2});f.capture.close();await f.capture.restore();assert.equal(f.capture.state.result.revision,2);assert.equal(f.capture.state.result.preview,'My edit');await f.capture.editPreview('Later edit');assert.equal(f.capture.state.result.revision,2);
});

test('an expired in-memory preview is cleared instead of being edited or sent',async()=>{
 const realNow=Date.now;let clock=1000;Date.now=()=>clock;try{const f=setup();await f.capture.record();await f.capture.stop();await f.capture.transcribe();clock=f.capture.state.expiresAt+1;await f.capture.editPreview('Must not retain');assert.equal(f.capture.state.audio,null);assert.equal(f.saved.size,0);assert.equal(f.capture.state.result,null);}finally{Date.now=realNow;}
});

test('the served document policy permits private blob audio playback',async()=>{
 const {readFile}=await import('node:fs/promises');const html=await readFile(new URL('../index.html',import.meta.url),'utf8');const policy=html.match(/http-equiv="Content-Security-Policy" content="([^"]*)"/)[1];assert.match(policy,/media-src 'self' blob:/);
});

test('prefers the supported MP4 audio path and retains a WebM fallback',async()=>{
 let chosen;class Recorder{static isTypeSupported(){return true;}constructor(_,options){chosen=options.mimeType;this.state='inactive';}start(){this.state='recording';}stop(){this.state='inactive';}}
 const capture=createSpokenCapture({secure:true,getUserMedia:async()=>({getTracks:()=>[{stop(){}}]}),Recorder,save:async()=>{},load:async()=>null,remove:async()=>{},upload:async()=>{}});capture.identity('one','s');await capture.record();assert.equal(chosen,'audio/mp4');capture.close();
});

test('constructor failure stops every acquired microphone track exactly once',async()=>{
 const tracks=[{stops:0,stop(){this.stops++;}},{stops:0,stop(){this.stops++;}}];
 class Recorder {static isTypeSupported(){return true;}constructor(){throw new Error('construction failed');}}
 const capture=createSpokenCapture({secure:true,Recorder,getUserMedia:async()=>({getTracks:()=>tracks}),save:async()=>{},load:async()=>null,remove:async()=>{}});
 capture.identity('one','s');await capture.record();assert.equal(capture.state.error,'recording_failed');assert.deepEqual(tracks.map(t=>t.stops),[1,1]);capture.close();assert.deepEqual(tracks.map(t=>t.stops),[1,1]);
});

test('completed preview without local audio persists edits and acknowledged revisions at its fixed deadline',async()=>{
 const saved=new Map(),deadline=Date.now()+60000;
 const capture=createSpokenCapture({save:async(k,v)=>saved.set(k,v),load:async k=>saved.get(k),remove:async k=>saved.delete(k)});
 capture.identity('one','s');await capture.restore();const record={state:'completed',transcript:'Original',preview:'Original',revision:1,expires_at:new Date(deadline).toISOString()};await capture.reconcile(record);
 await capture.editPreview('Edit without audio');assert.equal(capture.state.result.preview,'Edit without audio');assert.equal(saved.size,1);
 capture.close();await capture.restore();assert.equal(capture.state.audio,null);assert.equal(capture.state.result.preview,'Edit without audio');
 await capture.acknowledge({...record,preview:'Edit without audio',revision:2});capture.close();await capture.restore();assert.equal(capture.state.result.revision,2);assert.equal(capture.state.expiresAt,deadline);
 await capture.editPreview('Later typing');await capture.reconcile({...record,revision:3});assert.equal(capture.state.result.preview,'Later typing');capture.close();
});

test('expiry clears its active deadline so the mounted view cannot rearm deleted content',async()=>{
 const f=setup();await f.capture.record();await f.capture.stop();await f.capture.transcribe();const realNow=Date.now;
 try{Date.now=()=>f.capture.state.expiresAt+1;await f.capture.editPreview('Expired');assert.equal(f.capture.state.expiresAt,0);assert.equal(f.capture.state.result,null);assert.equal(f.saved.size,0);}finally{Date.now=realNow;f.capture.close();}
});
