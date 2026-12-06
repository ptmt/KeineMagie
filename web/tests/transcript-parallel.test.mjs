import {test} from 'node:test';
import assert from 'node:assert/strict';
import {transcriptParagraphs} from '../episode.mjs';
const segments=(texts)=>texts.map((text,i)=>({text,translation:'Перевод '+i,start:30+i*3,end:33+i*3}));
const ids=s=>transcriptParagraphs(s).map(g=>g.indices);
test('joins tiny clauses into modest sentence groups without changing original records',()=>{
 const s=segments(['Wir sprechen heute,','weil Sprache verbindet.','Dann gehen wir hinaus','und sehen die Stadt.']);const before=JSON.stringify(s);
 assert.deepEqual(ids(s),[[0,1],[2,3]]);assert.equal(JSON.stringify(s),before);
});
test('abbreviations and commas are not sentence ends; closing quotes are',()=>{
 assert.deepEqual(ids(segments(['Das sagt Dr.','Müller z. B.','heute,','„Wir kommen!“','Danach.'])),[[0,1,2,3],[4]]);
 assert.deepEqual(ids(segments(['Es kostet 3,','z.B.','mehr usw.','als gestern.'])),[[0,1,2,3]]);
});
test('bounded unpunctuated text, duration and segment count',()=>{
 for(const g of transcriptParagraphs(segments(Array(200).fill('Ein langer unpunktierter Gedanke '.repeat(3)))))assert.ok(g.indices.length<=6&&g.end-g.start<=24&&g.indices.length*100<700);
 assert.deepEqual(ids(segments(['a'.repeat(700),'weiter','Ende.'])),[[0],[1,2]]);
});
test('gaps, speaker and language changes, missing text/translation are hard fences',()=>{
 for(const patch of [{start:50,end:53},{start:-1,end:3},{start:1,end:4},{speaker:'B'},{speaker_id:'b'},{source_language:'ru'},{target_language:'en'},{language:'ru'},{text:''},{translation:''}]){
  const s=segments(['Anfang','Mitte','Ende.']).map(s=>({...s,speaker:'A',speaker_id:'a',source_language:'de',target_language:'ru',language:'de'}));assert.deepEqual(ids(s),[[0,1,2]]);s[1]={...s[1],...patch};assert.ok(ids(s).every(g=>!g.includes(0)||!g.includes(1)),JSON.stringify(patch));
 }
});
test('Unicode text and exact whitespace remain constituent data',()=>{
 const s=segments([' 😀 Grüße e\u0301,  ','«до свидания.»']);assert.deepEqual(ids(s),[[0,1]]);assert.equal(s[0].text,' 😀 Grüße e\u0301,  ');
});

test('full-data search joins neighbors and returns exact original UTF16 spans',async()=>{
 const {transcriptSearch}=await import('../episode.mjs');
 const s=segments(['😀 Echo Echo','weiter geht es.']);s[1].translation='Повтор Повтор';
 assert.deepEqual(transcriptSearch(s,'Echo weiter')[0],{index:0,field:'text',at:8,spans:[{index:0,start:8,end:12},{index:1,start:0,end:6}]});
 assert.deepEqual(transcriptSearch(s,'Echo').map(m=>m.at),[3,8]);
 assert.equal(transcriptSearch([...segments(Array(2100).fill('a')), ...s],'Echo weiter')[0].index,2100);
 assert.equal(transcriptSearch(s,'Повтор')[1].at,7);
});

test('canonical search maps NFC and NFD matches back to immutable original UTF16 in both columns',async()=>{
 const {transcriptSearch}=await import('../episode.mjs');
 const s=[{text:'😀 Cafe\u0301 Café Cafe\u0301',translation:'Café Cafe\u0301'}];const before=JSON.stringify(s);
 for(const q of ['Café','Cafe\u0301']){
  assert.deepEqual(transcriptSearch(s,q).map(m=>[m.field,m.at,m.spans[0].end]),[['text',3,8],['text',9,13],['text',14,19],['translation',0,4],['translation',5,10]]);
 }
 assert.equal(JSON.stringify(s),before);
});
test('overlapping phrases remain separate occurrences with complete original spans',async()=>{
 const {transcriptSearch}=await import('../episode.mjs');
 assert.deepEqual(transcriptSearch([{text:'Echo Echo Echo'}],'Echo Echo').map(m=>[m.at,m.spans[0].end]),[[0,9],[5,14]]);
 assert.deepEqual(transcriptSearch([{text:'Echo'},{text:'Echo Echo'}],'Echo Echo').map(m=>m.spans),[[{index:0,start:0,end:4},{index:1,start:0,end:4}],[{index:1,start:0,end:9}]]);
});

test('canonical search retains accents and exact original bounds for uncomposed marks',async()=>{
 const {transcriptSearch}=await import('../episode.mjs');
 assert.equal(transcriptSearch([{text:'Café'}],'Cafe').length,0);
 const s=[{text:'a\u0323\u0301'}];
 assert.deepEqual(transcriptSearch(s,'\u0301')[0].spans,[{index:0,start:2,end:3}]);
 assert.deepEqual(transcriptSearch(s,'ạ')[0].spans,[{index:0,start:0,end:2}]);
});

test('canonical units never regroup; authoritative legacy membership is retained whole across pagination',()=>{
 const s=segments(['unfinished','but immutable']);s.forEach((v,i)=>v.canonical_id='cs1_fixture.u'+i);
 assert.deepEqual(ids(s),[[0],[1]]);
 const old=segments(['tiny','sentence.']);const units=[{id:'lv1_fixture',kind:'legacy-view-v1',segment_ids:[0,1]}];
 const g=transcriptParagraphs(old,units);assert.deepEqual(g.map(v=>v.indices),[[0,1]]);assert.equal(g[0].id,'lv1_fixture');
});
