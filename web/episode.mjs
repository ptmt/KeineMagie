// Retain bounded reads with a cached pre-deadline core module during updates.
import * as deadlineCore from './core.mjs';
const boundedOperation=deadlineCore.boundedOperation||(function(operation, {signal, timeout = 8000} = {}) {
  return new Promise((resolve, reject) => {
    let timer, settled = false;
    const finish = (fn, value) => {
      if (settled) return;
      settled = true; clearTimeout(timer); signal?.removeEventListener('abort', cancel); fn(value);
    };
    const cancel = () => finish(reject, new DOMException('Read replaced', 'AbortError'));
    if (signal?.aborted) { cancel(); return; }
    signal?.addEventListener('abort', cancel, {once:true});
    timer = setTimeout(() => finish(reject, new DOMException('Read timed out', 'TimeoutError')), timeout);
    try { Promise.resolve(operation()).then(value => finish(resolve, value), error => finish(reject, error)); }
    catch (error) { finish(reject, error); }
  });
});
import { isActive, summaryAdmissionStopped } from './core.mjs';
export async function episodePath(job) {
  const bytes = new TextEncoder().encode(job.id);
  const hash = [...new Uint8Array(await crypto.subtle.digest('SHA-256', bytes))].map(n => n.toString(16).padStart(2,'0')).join('').slice(0,12);
  const slug = (job.title || 'episode').normalize('NFKD').replace(/[\u0300-\u036f]/g,'').toLowerCase().replace(/[^a-z0-9]+/g,'-').replace(/^-|-$/g,'').slice(0,80).replace(/-$/,'') || 'episode';
  return `/podcasts/episodes/${slug}-${hash}`;
}
export function episodeLocation(pathname, hash) {
  if (hash && !/^#(?:episode-)?(summary|vocabulary|words|recommendations|transcript)$/.test(hash)) return null;
  return /^\/podcasts\/episodes\/([a-z0-9]+(?:-[a-z0-9]+)*-[a-f0-9]{12})$/.exec(pathname)?.[1] || null;
}
export function transcriptTimeIndex(segments, value) {
  if(!/^\d+:[0-5]\d$/.test(value))return -1;
  const [minutes,seconds]=value.split(':').map(Number),at=minutes*60+seconds;
  if(!Number.isSafeInteger(at))return -1;
  let nearest=-1,distance=Infinity;
  for(const [index,segment] of (segments||[]).entries()){
    const {start,end}=segment;
    if(!Number.isFinite(start)||!Number.isFinite(end)||start<0||end<start)continue;
    if(at>=start&&at<end)return index;
    const gap=Math.min(Math.abs(at-start),Math.abs(at-end));
    if(gap<distance){distance=gap;nearest=index;}
  }
  return nearest;
}
export function transcriptStats(job) {
  const segments=job.segments || [], translated=segments.filter(s => typeof s.translation==='string' && s.translation.trim()).length;
  return {recognized:segments.length,translated,pending:segments.length-translated};
}
export function summaryRunning(job) {
  return isActive(job)&&['pending','generating'].includes(job.summary?.state);
}
export function summaryCreationEligible(job) {
  const summary=job.summary;
  if(summary?.state==='pending'&&!summaryAdmissionStopped(job)||['generating','completed'].includes(summary?.state)||['summary_outcome_unknown','summary_invalid_output'].includes(summary?.error_code))return false;
  // A terminal admission rejection can retain a pending summary. The server validates
  // its private complete-transcript checkpoint before admitting any summary work.
  const ready=job.state==='completed'||job.state==='failed'&&job.error_code==='provider_outcome_uncertain';
  return ready&&!!job.segments?.length&&job.segments.every(s=>typeof s.text==='string'&&!!s.text.trim()&&typeof s.translation==='string'&&!!s.translation.trim());
}
export function summaryCreateFailureKey(error) {
  if(error.code==='summary_input_rejected')return 'summaryInputRejected';
  if(error.code==='summary_recovery_not_permitted')return 'summaryRecoveryUnavailable';
  if(error.code==='summary_invalid_output')return 'summaryInvalid';
  const codes={summary_source_changed:'summaryAttention',summary_existing_episode:'summaryExistingEpisode',summary_attention:'summaryAttention',summary_outcome_unknown:'summaryOutcomeUnknown',summary_transcript_required:'summaryIncomplete',summary_transcript_incomplete:'summaryIncomplete',summary_queue_full:'summaryCapacity',summary_storage_unavailable:'summaryStorage',summary_store_unavailable:'summaryStorage',summary_checkpoint_unavailable:'summaryStorage',summary_checkpoint_save_failed:'summaryStorage',summary_connection_required:'summaryConnection',summary_model_unavailable:'summaryConnection',summary_budget_unavailable:'summaryBudget'};
  return codes[error.code]||({401:'summarySession',403:'summarySession',429:'summaryCapacity',503:'summaryStorage'}[error.status])||(!error.status||error.code==='invalid_response'?'summaryCreateUnknown':'summaryCreateFailed');
}
// A click authorizes only the displayed remaining plan, never background work.
export function createAnalysisRunner({request,active,update}) {
  let controller=null;
  return {
    cancel(){controller?.abort();},
    async start(view){
      if(controller)return;
      const budget=view?.estimate?.remaining_requests;
      if(!Number.isInteger(budget)||budget<1||budget>10000)throw new Error('Invalid analysis estimate');
      const current=new AbortController();controller=current;
      try {
        for(let i=0;i<budget&&!current.signal.aborted&&active();i++){
          const next=await request({signal:current.signal});
          if(current.signal.aborted)throw new DOMException('Canceled','AbortError');
          if(!active())break;
          update(next);
          if(next.state==='completed')break;
          if(next.state!=='pending')throw new Error('Invalid analysis state');
        }
      } finally {if(controller===current)controller=null;}
    }
  };
}
export function createEpisodeClient({api, unauthorized=()=>{}, readTimeout=8000}) {
  let session=null,epoch=0;const flights=new Map(),controllers=new Set();
  function identity(value) {
    if(session?.user?.id!==value?.user?.id){epoch++;controllers.forEach(c=>c.abort());controllers.clear();flights.clear();}
    session=value;
  }
  function request(key,path,options={}) {
    if(!session?.user?.id)return Promise.reject(new Error('Sign in required'));
    key=path+':'+key;
    if(flights.has(key))return flights.get(key);
    const run=epoch,controller=new AbortController();controllers.add(controller);
    const abort=()=>controller.abort();
    if(options.signal?.aborted)abort();else options.signal?.addEventListener('abort',abort,{once:true});
    const owner=session.user.id,csrf=session.csrf_token;
    const perform=()=>api.request(path,{method:'GET',...options,passageOwner:owner,csrf,signal:controller.signal,onResponse:response=>{
      if(run===epoch&&response.status===401)throw Object.assign(new Error('Authentication required'),{status:401});
      options.onResponse?.(response);
    }});
    const operation=(!options.method||options.method==='GET')?boundedOperation(perform,{signal:controller.signal,timeout:readTimeout}):Promise.resolve(perform());
    const task=operation.then(value=>{
      if(run!==epoch)throw new DOMException('Stale account','AbortError');return value;
    }).catch(error=>{if(run===epoch&&error.status===401)unauthorized(error);throw error;}).finally(()=>{options.signal?.removeEventListener('abort',abort);controllers.delete(controller);controller.abort();if(flights.get(key)===task)flights.delete(key);});
    flights.set(key,task);return task;
  }
  return {identity,request,resolve(permalink){
    if(!/^[a-z0-9]+(?:-[a-z0-9]+)*-[a-f0-9]{12}$/.test(permalink))return Promise.reject(new Error('Invalid permalink'));
    return request('resolve:'+permalink,`/v1/podcasts/episodes/${permalink}`);
  }};
}

// Presentation only: original indices and strings remain the source of truth.
// A recognizer segment is indivisible, even when it exceeds a reading bound.
export function transcriptParagraphs(segments = [], units) {
  if(Array.isArray(units))return units.map(u=>({id:u.id,kind:u.kind,indices:[...u.segment_ids],start:segments[u.segment_ids[0]]?.start,end:segments[u.segment_ids.at(-1)]?.end}));
  const groups=[];
  const complete=s=>typeof s.text==='string'&&!!s.text.trim()&&typeof s.translation==='string'&&!!s.translation.trim();
  const timed=s=>Number.isFinite(s.start)&&Number.isFinite(s.end)&&s.start>=0&&s.end>=s.start;
  const sentenceEnd=text=>{
    const tail=text.trimEnd().replace(/[”“’"'»›)\]}]+$/u,'');
    if(!/[.!?…。！？]$/u.test(tail))return false;
    if(/(?:\b(?:Dr|Prof|Hr|Fr|bzw|usw|ca|Nr|vgl|etc)|\bz\s*\.\s*B|\bd\s*\.\s*h|\bu\s*\.\s*a|\b[A-ZÄÖÜ])\.$/iu.test(tail))return false;
    return true;
  };
  for(const [index,s] of segments.entries()){
    const g=groups.at(-1),previous=segments[index-1];
    const size=(s.text?.length||0)+(s.translation?.length||0);
    const join=g&&!s.canonical_id&&!previous?.canonical_id&&complete(s)&&complete(previous)&&timed(s)&&timed(previous)&&
      !sentenceEnd(previous.text)&&s.start>=previous.start&&s.start-previous.end<=1.5&&s.start>=previous.end-0.25&&
      ['speaker','speaker_id','source_language','target_language','language'].every(key=>s[key]===previous[key])&&
      g.indices.length<6&&s.end-g.start<=24&&g.size+size+2<=680;
    if(join){g.indices.push(index);g.end=s.end;g.size+=size+2;}
    else groups.push({indices:[index],start:s.start,end:s.end,size});
  }
  return groups;
}

// Search the full immutable transcript, including phrases across segment edges.
// Canonical search uses a grapheme map back to immutable original UTF16 bounds.
export function transcriptSearch(segments=[],query='') {
  if(!query)return [];
  const matches=[];
  for(const field of ['text','translation']){
    const ranges=[];let text='';
    segments.forEach((s,index)=>{if(index)text+=' ';const start=text.length;text+=s[field]||'';ranges.push({index,start,end:text.length});});
    const starts=[],ends=[];let normalized='';
    for(const {segment,index} of new Intl.Segmenter(undefined,{granularity:'grapheme'}).segment(text)){
      // Match canonical code points to their original decomposed constituents.
      // This also preserves offsets for marks that NFC cannot compose and emoji.
      const tokens=new Map();let offset=index;
      for(const point of segment){
        for(const part of point.normalize('NFD')){
          if(!tokens.has(part))tokens.set(part,[]);
          tokens.get(part).push({start:offset,end:offset+point.length});
        }
        offset+=point.length;
      }
      const value=segment.normalize('NFC');normalized+=value;
      for(const point of value){
        const parts=[...point.normalize('NFD')].map(part=>tokens.get(part).shift());
        const start=Math.min(...parts.map(p=>p.start)),end=Math.max(...parts.map(p=>p.end));
        for(let i=0;i<point.length;i++){starts.push(start);ends.push(end);}
      }
    }
    const escaped=query.normalize('NFC').replace(/[.*+?^${}()|[\]\\]/g,'\\$&');
    const pattern=new RegExp(`(?=(${escaped}))`,'giu');
    const seen=new Set();
    for(const match of normalized.matchAll(pattern)){
      let start=Infinity,end=0;
      for(let i=match.index;i<match.index+match[1].length;i++){start=Math.min(start,starts[i]);end=Math.max(end,ends[i]);}
      const identity=start+':'+end;if(seen.has(identity))continue;seen.add(identity);
      const spans=ranges.filter(r=>r.start<end&&r.end>start).map(r=>({index:r.index,start:Math.max(start,r.start)-r.start,end:Math.min(end,r.end)-r.start}));
      if(spans.length)matches.push({index:spans[0].index,field,at:spans[0].start,spans});
    }
  }
  return matches.sort((a,b)=>a.index-b.index||(a.field===b.field?a.at-b.at:a.field==='text'?-1:1));
}

// Passage revisions are owner-wide and monotonic; stale readbacks must not undo
// a newer acknowledged snapshot already supplied by a library refresh.
export function newerPassageCoverage(current,incoming) {
  if(!incoming)return current;
  if(Number.isSafeInteger(current?.passage_revision)&&(!Number.isSafeInteger(incoming.passage_revision)||incoming.passage_revision<current.passage_revision))return current;
  return incoming;
}
