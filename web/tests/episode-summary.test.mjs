import test from 'node:test';
import assert from 'node:assert/strict';
import * as episode from '../episode.mjs';
import { summaryAdmissionStopped } from '../core.mjs';
import { episodeMessages } from '../episode-i18n.mjs';

const complete={state:'failed',error_code:'provider_outcome_uncertain',translation_pending:true,segments:[{text:'Hallo',translation:'Hello',start:0,end:1}]};
test('retry confirmation discloses additional cost and stale offers remain actionable',()=>{
 assert.equal(episodeMessages.ru.summaryRecover,'Повторить создание');
 const cost={en:/cost/,de:/Kosten/,ru:/расход/,es:/cost/,fr:/coût/};
 for(const language of Object.keys(cost)){
  assert.match(episodeMessages[language].summaryRecoveryConsent,cost[language]);
  assert.ok(episodeMessages[language].summaryOfferChanged);
 }
});
test('summary eligibility is independent of failed translation admission, but requires complete saved text',()=>{
 assert.equal(typeof episode.summaryCreationEligible,'function');
 assert.equal(episode.summaryCreationEligible(complete),true);
 for(const change of [{segments:[]},{segments:[{text:'Hallo',translation:' '}]},{segments:[{text:' ',translation:'Hello'}]},{state:'transcribing'},{error_code:'provider_invalid_output'},{summary:{state:'generating'}},{summary:{state:'completed'}},{summary:{state:'attention',error_code:'summary_outcome_unknown'}},{summary:{state:'attention',error_code:'summary_invalid_output'}}])assert.equal(episode.summaryCreationEligible({...complete,...change}),false,JSON.stringify(change));
 assert.equal(episode.summaryCreationEligible({...complete,state:'completed',error_code:''}),true);
 assert.equal(episode.summaryCreationEligible({...complete,summary:{state:'attention',error_code:'summary_budget_unavailable'}}),true);
});
test('POST errors use summary-specific localized keys, preserving typed causes before status fallbacks',()=>{
 assert.equal(typeof episode.summaryCreateFailureKey,'function');
 const cases=[['summary_input_rejected',409,'summaryInputRejected'],['summary_source_changed',409,'summaryAttention'],['summary_existing_episode',409,'summaryExistingEpisode'],['summary_attention',409,'summaryAttention'],['summary_transcript_required',409,'summaryIncomplete'],['summary_transcript_incomplete',409,'summaryIncomplete'],['summary_queue_full',429,'summaryCapacity'],['summary_storage_unavailable',503,'summaryStorage'],['summary_store_unavailable',503,'summaryStorage'],['summary_checkpoint_unavailable',503,'summaryStorage'],['summary_connection_required',503,'summaryConnection'],['summary_model_unavailable',503,'summaryConnection'],['summary_budget_unavailable',429,'summaryBudget'],['summary_outcome_unknown',409,'summaryOutcomeUnknown'],['summary_invalid_output',502,'summaryInvalid'],['summary_recovery_not_permitted',409,'summaryRecoveryUnavailable'],['',401,'summarySession'],['',403,'summarySession'],['',409,'summaryCreateFailed'],['',0,'summaryCreateUnknown']];
 for(const [code,status,key] of cases)assert.equal(episode.summaryCreateFailureKey({code,status}),key);
 for(const language of ['en','de','ru','es','fr'])for(const key of new Set(cases.map(x=>x[2])))assert.ok(episodeMessages[language][key],`${language}.${key}`);
});

// Public live-row shape: private summary_work (attempted:false) is intentionally absent.
export const livePending={
 id:'synthetic-live-pending',state:'failed',error_code:'provider_outcome_uncertain',
 error:'Summary-only admission rejected',translation_pending:true,
 summary:{state:'pending'},coverage:{recognized_segments:1848,translated_segments:1848,favorite_passages:7},
 segments:Array.from({length:1848},(_,i)=>({text:`Quelle ${i}`,translation:`Translation ${i}`,start:i,end:i+1})),
};
test('live terminal pending summary can be explicitly recovered without private work metadata',()=>{
 const before=structuredClone(livePending);
 assert.equal(episode.summaryCreationEligible(livePending),true);
 assert.deepEqual(livePending,before);
 for(const state of ['queued','fetching','transcribing','translating'])assert.equal(episode.summaryCreationEligible({...livePending,state}),false,state);
 for(const summary of [{state:'generating'},{state:'completed'},{state:'attention',error_code:'summary_outcome_unknown'},{state:'attention',error_code:'summary_invalid_output'}])assert.equal(episode.summaryCreationEligible({...livePending,summary}),false);
});

test('summary-only stopped copy requires terminal rejection and complete public evidence',()=>{
 assert.equal(summaryAdmissionStopped(livePending),true);
 assert.equal(summaryAdmissionStopped({...livePending,segments:[]}),true,'coverage supports list rows');
 assert.equal(summaryAdmissionStopped({...livePending,coverage:undefined}),true,'complete saved text supports reader');
 for(const change of [
  {state:'translating'},{error_code:'provider_invalid_output'},{summary:{state:'attention',error_code:'summary_outcome_unknown'}},
  {summary:{state:'pending',error_code:'summary_outcome_unknown'}},
  {coverage:{recognized_segments:1848,translated_segments:1847}},
  {coverage:{recognized_segments:0,translated_segments:0}},
  {segments:[{text:'Quelle',translation:' '}]},{segments:[],coverage:undefined},
 ])assert.equal(summaryAdmissionStopped({...livePending,...change}),false,JSON.stringify(change));
 for(const state of ['queued','fetching','transcribing','translating'])assert.equal(episode.summaryRunning({...livePending,state}),true);
 assert.equal(episode.summaryRunning(livePending),false);
 for(const language of ['en','de','ru','es','fr'])assert.ok(episodeMessages[language].summaryStopped,language);
});
