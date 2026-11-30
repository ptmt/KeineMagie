import test from 'node:test';
import assert from 'node:assert/strict';
import { podcastRecovery } from '../core.mjs';

test('scheduled recovery is quiet; uncertain attempts never offer resubmission',()=>{
 assert.equal(podcastRecovery({state:'queued',recovery_at:'2026-12-01T00:00:00Z'}).recovering,true);
 assert.equal(podcastRecovery({state:'failed',translation_pending:true}).canRetry,false);
 assert.equal(podcastRecovery({state:'failed',attempts:3,error_code:'provider_invalid_output'}).canRetry,false);
 assert.equal(podcastRecovery({state:'failed',attempts:1,error_code:'provider_invalid_output'}).canRetry,true);
 assert.equal(podcastRecovery({state:'failed',attempts:1,error_code:'provider_rejected'}).canRetry,true);
 assert.equal(podcastRecovery({state:'translating',translation_pending:true}).recovering,false);
});
