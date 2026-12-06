import test from 'node:test';
import assert from 'node:assert/strict';
import {coachSourceLink,coachSourceLabel} from '../coach.mjs';

test('balanced sources use human labels and real destinations, including chunk IDs',()=>{
 assert.equal(coachSourceLink('dictation:reference'), '/?dictation=reference#dictation');
 assert.equal(coachSourceLink('translation:original:chunk:14:0123456789abcdef'), '/?translation=original#translator');
 assert.equal(coachSourceLink('vocabulary:word',{job_id:'episode',segment_id:2}), '/?section=vocabulary&segment=2#podcasts/job/episode');
 assert.equal(coachSourceLabel('dictation:reference','en'), 'Dictation reference');
 assert.equal(coachSourceLabel('vocabulary:word','ru'), 'Контекст из словаря');
 assert.equal(coachSourceLink('dictation:../../bad'),null);
});
