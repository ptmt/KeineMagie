import test from 'node:test';
import assert from 'node:assert/strict';
import {fixture,photoDecoder} from './coach-mount-fixture.mjs';
const snapshot={turns:[{id:'task',kind:'cloze',state:'completed',language:'de',prompt:'Ich warte ___ den Bus.'}],observations:[]};
async function setup(){
 const f=fixture({snapshot});f.controller.identity(f.session);await f.show();photoDecoder(f.doc);
 const input=f.host.querySelector('textarea');input.value='  auf  ';input.oninput();
 const bytes=Uint8Array.from(Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aXjUAAAAASUVORK5CYII=','base64'));
 const picker=f.host.querySelectorAll('input').find(e=>!e.hasAttribute('data-camera'));
 picker.files=[{type:'image/png',size:bytes.length,arrayBuffer:async()=>bytes.buffer}];await picker.onchange();
 return {f,input,files:picker.files};
}
test('selected photo overrides owned exercise with explicit message and literal question',async()=>{
 const {f,input}=await setup();assert.equal(input.placeholder,'Message');
 input.value='  What is in this photo? 🙂  ';input.oninput();
 const before=f.requests.length;await f.host.querySelector('form').onsubmit({preventDefault(){}});
 const posts=f.requests.slice(before).filter(r=>r.body);
 assert.equal(posts.length,1);assert.equal(posts[0].body.action,'message');assert.equal(posts[0].body.turn_id,'');assert.ok(posts[0].body.image);assert.equal(posts[0].body.text,'  What is in this photo? 🙂  ');
 assert.equal(f.host.querySelector('.coach-photo-preview').hidden,true);
 assert.equal(input.value,'  auf  ');assert.equal(input.placeholder,'Answer or ask…');
});
test('removing selected photo restores answer draft and preserves independent discussion',async()=>{
 const {f,input,files}=await setup();input.value='independent photo question';input.oninput();
 f.host.querySelector('.coach-photo-preview').querySelectorAll('button').find(b=>b.textContent==='Remove photo').onclick();
 assert.equal(input.value,'  auf  ');assert.equal(input.placeholder,'Answer or ask…');
 const picker=f.host.querySelectorAll('input').find(e=>!e.hasAttribute('data-camera'));
 picker.files=files;await picker.onchange();
 assert.equal(input.value,'independent photo question');
});
