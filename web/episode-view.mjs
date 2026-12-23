import { reconcileDOM as reconcile, summaryAdmissionStopped, artworkSource, artworkImage } from './core.mjs';
import { newerPassageCoverage, transcriptSearch, transcriptParagraphs, transcriptStats, transcriptTimeIndex, createEpisodeClient, createAnalysisRunner, summaryCreationEligible, summaryCreateFailureKey, summaryRunning } from './episode.mjs';
import { episodeText as t, relocalizeEpisodeMessage } from './episode-i18n.mjs';
const node=(tag,text,cls)=>{const el=document.createElement(tag);if(text!==undefined)el.textContent=text;if(cls)el.className=cls;return el;};
// Preinsert transcript siblings before reconciliation so adding an earlier chunk
// cannot replace an already-mounted later group or original constituent.
function alignTranscriptChildren(target,next){
 if(!target||!next)return;
 const key=el=>el?.nodeType===1&&(el.id||el.dataset.key);
 for(const [index,child] of [...next.childNodes].entries()){
  const id=key(child),at=target.childNodes[index];
  if(id){const old=[...target.children].find(el=>key(el)===id);if(old){if(old!==at)target.insertBefore(old,at||null);}else target.insertBefore(child.cloneNode(true),at||null);}
  else if(key(at))target.insertBefore(child.cloneNode(true),at);
 }
}
const timestamp=value=>Number.isFinite(value)&&value>=0?`${Math.floor(value/60)}:${String(Math.floor(value%60)).padStart(2,'0')}`:'—';
// DOM Range offsets are measured in UTF16, including text split by search marks.
// A range crossing segments/columns is deliberately unsupported by the existing
// single-segment vocabulary endpoint. Never recover provenance by text search.
export function transcriptSelection(root,selection=document.getSelection()) {
 if(!selection?.rangeCount||selection.isCollapsed)return null;
 const range=selection.getRangeAt(0);
 const source=n=>(n.nodeType===1?n:n.parentElement)?.closest('[data-transcript-text]');
 const first=source(range.startContainer),last=source(range.endContainer);
 if(!first||!root.contains(first)){
  return [...root.querySelectorAll('[data-transcript-text]')].some(el=>range.intersectsNode(el))?{unsupported:true}:null;
 }
 if(first!==last||!root.contains(last))return {unsupported:true};
 const before=range.cloneRange();before.selectNodeContents(first);before.setEnd(range.startContainer,range.startOffset);
 const start=before.toString().length,text=range.toString();
 return {index:Number(first.dataset.segment),field:first.dataset.transcriptText,start,end:start+text.length,text};
}
export function createEpisodeView({api,unauthorized,refresh,openProfile=()=>{}}) {
 const client=createEpisodeClient({api,unauthorized});let owner=null,jobID=null,run=0,job=null,host=null,feed=null,controls=null,statusRenderer=null,analysis=null,profile=null,items=[],phase='idle',error='',busy=false;
 let sourceVersion=null,selectionIntent=null,markReadFailed=false;
 // A collapsed DOM range (e.g. focusing an editor) does not revoke selection intent.
 // Only the visible clear action resets it; owner/source changes invalidate it.
 function captureSelection(){const selected=host&&transcriptSelection(host);if(selected)selectionIntent=selected;return selectionIntent;}
 function syncQuoteForm(form){
  const intent=selectionIntent,input=form.querySelector('input'),members=JSON.parse(form.dataset.members||'['+form.dataset.segment+']');
  if(intent&&!intent.unsupported&&members.includes(intent.index)&&intent.field==='text')form.dataset.segment=intent.index;
  const index=Number(form.dataset.segment);
  const blocked=(!intent&&members.length>1)||!!intent&&(intent.unsupported||intent.index!==index||intent.field!=='text');
  const context=form.querySelector('[data-quote-context]');if(context)context.textContent=`${t('source')} (${job.source_language}): ${job.segments[index].text}`;
  form.dataset.selectionUnsupported=String(blocked);
  for(const key of ['selectionStart','selectionEnd','selectionField'])delete form.dataset[key];
  if(intent&&!intent.unsupported&&intent.index===index){
   form.dataset.selectionStart=intent.start;form.dataset.selectionEnd=intent.end;form.dataset.selectionField=intent.field;
   input.value=intent.text;
  }
  input.readOnly=!!intent&&!intent.unsupported&&intent.index===index;
  form.querySelector('[type=submit]').disabled=busy||blocked;
  const key=!intent&&members.length>1?'selectionBound':intent?.field==='translation'&&!intent.unsupported&&intent.index===index?'selectionTranslation':blocked?'selectionBound':intent?'selectionContext':'quoteHelp';
  form.querySelector('[data-selection-help]').textContent=t(key);
  form.querySelector('[data-clear-selection]').hidden=!intent;
 }
 function selectionChanged(){if(!host||!captureSelection())return;for(const form of host.querySelectorAll('.episode-quote form'))syncQuoteForm(form);}
 globalThis.document?.addEventListener('selectionchange',selectionChanged);
 const request=(key,...args)=>client.request(run+':'+key,...args);
 let generation=null,analysisError='',summaryCreateError='',summaryCreateBlocked=false,recoveryAvailable=null,recoveryReadFailed=false,recoveryReadVersion=0, segmentLimit=100,extraChunks=new Set(),matchChunks=new Set();
 let currentSection='summary',findText='',matches=[],matchIndex=-1,restorePending=false,returnSection=null,returnTarget=null,citationIndex=0;
 // Private drafts stay in memory, never in history.state or shared URLs.
 const positions=new Map();let entry=null,restoring=false,layoutFrame=0,routePath=null,routeHash='';
 const readerActive=()=>!!host?.isConnected&&!host.closest('[hidden]')&&location.pathname===routePath&&(!location.hash||location.hash===routeHash||location.hash==='#main');
 function remember(){
  if(!entry||restoring||!readerActive())return;
  const active=document.activeElement;
  // A tab click focuses the destination before its click handler runs. Keep the
  // departing entry's source/segment focus instead of recording that new tab.
  const focus=active.getAttribute?.('role')==='tab'&&active.dataset.section!==currentSection?positions.get(entry)?.focus:host.contains(active)?active.id:null;
  positions.set(entry,{y:scrollY,query:findText,match:matchIndex,time:host.querySelector('#episode-time')?.value||'',focus,returnSection,returnTarget});
 }
 function record(url,rememberCurrent=true){if(rememberCurrent)remember();entry=crypto.randomUUID();globalThis.history.pushState({...globalThis.history.state,episode:job.id,episodeEntry:entry},'',url);}
 const sectionKeys=['summary','vocabulary','recommendations','transcript'];
 const resizeObserver=globalThis.ResizeObserver?new ResizeObserver(()=>syncOffsets()):null;let observedNav=null;
 function syncOffsets(){const nav=host?.querySelector('.episode-nav');if(!nav)return;const height=nav.getBoundingClientRect().height;host.style.setProperty('--episode-nav-height',`${height}px`);host.style.setProperty('--episode-offset',`${height+16}px`);if(nav!==observedNav){resizeObserver?.disconnect();resizeObserver?.observe(nav);observedNav=nav;}}
 const sectionURL=(key,segment)=>{const url=new URL(location.href);url.searchParams.delete('topic');url.searchParams.set('section',key);if(segment===undefined)url.searchParams.delete('segment');else url.searchParams.set('segment',String(segment));return url.pathname+url.search+url.hash;};
 function setCurrent(key){
  if(!host?.isConnected)return;
  currentSection=key;
  for(const tab of host.querySelectorAll('[role="tab"]')){
   const selected=tab.dataset.section===key;
   tab.setAttribute('aria-selected',String(selected));tab.tabIndex=selected?0:-1;
   const panel=host.querySelector(`#${tab.getAttribute('aria-controls')}`);
   if(panel){panel.hidden=!selected;panel.inert=!selected;panel.setAttribute('aria-hidden',String(!selected));}
   if(selected){const r=tab.getBoundingClientRect(),nav=tab.parentElement;if(r.left<nav.getBoundingClientRect().left||r.right>nav.getBoundingClientRect().right)nav.scrollLeft+=r.left-nav.getBoundingClientRect().left;}
  }
 }
 function jump(key,{segment,history=true,focus=true,rememberCurrent=true,mount=true}={}){
  if(!host?.isConnected||!sectionKeys.includes(key))return;
  syncOffsets();
  if(segment!==undefined){if(!Number.isInteger(segment)||segment<0||segment>=(job.segments?.length||0))return;if(mount&&segment>=segmentLimit&&!extraChunks.has(Math.floor(segment/100))){extraChunks.add(Math.floor(segment/100));draw();}}
  const target=host.querySelector(segment===undefined?`#episode-${key}`:`#episode-segment-${segment}`);if(!target)return;
  if(history&&!(key===currentSection&&segment===undefined))record(sectionURL(key,segment),rememberCurrent);
  setCurrent(key);if(segment===undefined){remember();return;}if(focus)target.focus({preventScroll:true});
  const offset=(host.querySelector('.episode-nav')?.getBoundingClientRect().height||48)+16+(segment!==undefined&&findText?(host.querySelector('.episode-find')?.getBoundingClientRect().height||0):0);
  window.scrollTo({top:Math.max(0,window.scrollY+target.getBoundingClientRect().top-offset),behavior:'instant'});remember();
 }
 function restorePosition(){
  if(!readerActive()){restoring=false;return;}
  const url=new URL(location.href),key=sectionKeys.includes(url.searchParams.get('section'))?url.searchParams.get('section'):'summary';
  entry=globalThis.history.state?.episodeEntry||crypto.randomUUID();
  globalThis.history.replaceState({...globalThis.history.state,episode:job.id,episodeEntry:entry},'',location.href);
  const saved=positions.get(entry),raw=url.searchParams.get('segment');
  if(saved){host.querySelector('#episode-find').value=saved.query;find();matchIndex=saved.match;host.querySelector('#episode-time').value=saved.time;returnSection=saved.returnSection;returnTarget=saved.returnTarget;matchChunks=new Set((matches[matchIndex]?.spans||[]).map(s=>Math.floor(s.index/100)));draw();paintMatches();}
  const segment=key==='transcript'&&raw!==null&&/^\d+$/.test(raw)&&Number.isSafeInteger(Number(raw))&&Number(raw)<(job.segments?.length||0)?Number(raw):undefined;
  jump(key,{segment,history:false,mount:!saved||matchIndex<0});
  const topic=url.searchParams.get('topic');if(key==='summary'&&/^\d+$/.test(topic||'')){const target=host.querySelector(`#episode-topic-${topic}`);if(target){target.focus({preventScroll:true});target.scrollIntoView({block:'start'});}}
  if(saved)window.scrollTo({top:saved.y,behavior:'instant'});
  // Restore the exact citation/editor, never a hidden descendant or stale tab.
  const focusTarget=saved?.focus?document.getElementById(saved.focus):null;
  if(focusTarget&&host.contains(focusTarget)&&!focusTarget.closest('[hidden],[inert]')&&focusTarget.getAttribute('role')!=='tab')focusTarget.focus({preventScroll:true});
  else if(document.activeElement.closest?.('[role="tabpanel"][hidden],[role="tab"]')||saved?.focus)host.querySelector(`#episode-tab-${key}`)?.focus({preventScroll:true});
  restoring=false;remember();
 }
 globalThis.addEventListener?.('scroll',remember,{passive:true});
 function restoreNavigation(){restoring=true;cancelAnimationFrame(layoutFrame);layoutFrame=requestAnimationFrame(restorePosition);}
 globalThis.addEventListener?.('popstate',restoreNavigation);globalThis.addEventListener?.('hashchange',restoreNavigation);
 globalThis.addEventListener?.('learning-profile-changed',event=>{if(host?.isConnected&&event.detail?.language===job?.source_language)void load();});
 function find(){findText=host.querySelector('#episode-find')?.value||'';matches=transcriptSearch(job.segments,findText);matchIndex=-1;paintMatches();remember();}
 function highlight(source,index,field){
  const text=job.segments[index][field]||'';
  if(source.dataset.highlight===findText&&source.textContent===text)return;
  source.dataset.highlight=findText;source.replaceChildren();let start=0;
  const spans=matches.filter(m=>m.field===field).flatMap(m=>m.spans).filter(s=>s.index===index).sort((a,b)=>a.start-b.start);
  const union=[];for(const span of spans){const previous=union.at(-1);if(previous&&span.start<=previous.end)previous.end=Math.max(previous.end,span.end);else union.push({...span});}
  for(const span of union){source.append(document.createTextNode(text.slice(start,span.start)),node('mark',text.slice(span.start,span.end)));start=span.end;}
  source.append(document.createTextNode(text.slice(start)));
 }
 function paintMatches(){
  if(!host)return;host.querySelector('.episode-find')?.classList.toggle('is-searching',!!findText);
  for(const source of host.querySelectorAll('[data-transcript-text]'))highlight(source,Number(source.dataset.segment),source.dataset.transcriptText);
  const count=host.querySelector('#episode-find-count');if(count)count.textContent=!findText?'':matches.length?`${matchIndex<0?0:matchIndex+1} / ${matches.length} ${t('matches')}`:t('noMatches');
  for(const b of host.querySelectorAll('[data-match-direction]'))b.disabled=!matches.length;
 }
 function moveMatch(direction){if(!matches.length)return;remember();matchIndex=matchIndex<0?(direction<0?matches.length-1:0):(matchIndex+direction+matches.length)%matches.length;matchChunks=new Set(matches[matchIndex].spans.map(s=>Math.floor(s.index/100)));draw();jump('transcript',{segment:matches[matchIndex].index,rememberCurrent:false,mount:false});paintMatches();}
 // Patch existing elements rather than discarding focused editors on status updates.

 function stop(){generation?.cancel();generation=null;}
 let routeVersion=0;
 function routeChanged(){routeVersion++;if(!readerActive())stop();}
 globalThis.addEventListener?.('hashchange',routeChanged);globalThis.addEventListener?.('popstate',routeChanged);
 globalThis.document?.addEventListener?.('visibilitychange',()=>{if(document.hidden)stop();});
 function identity(session){client.identity(session);if(owner!==session?.user?.id){stop();selectionIntent=null;markReadFailed=false;owner=session?.user?.id;run++;busy=false;error='';analysisError='';summaryCreateError='';summaryCreateBlocked=false;recoveryAvailable=null;recoveryReadFailed=false;jobID=null;job=null;analysis=null;profile=null;items=[];positions.clear();entry=null;findText='';matches=[];matchIndex=-1;returnSection=null;returnTarget=null;cancelAnimationFrame(layoutFrame);restoring=false;resizeObserver?.disconnect();host?.replaceChildren();host=null;}}
 function currentView(){
  const epoch=run,live=host,id=job?.id,url=location.href,position=entry,section=currentSection,route=routeVersion;
  return ()=>epoch===run&&live===host&&id===job?.id&&url===location.href&&position===entry&&section===currentSection&&route===routeVersion&&readerActive();
 }
 function button(label,fn,disabled=false,focusID=''){
  const b=node('button',label,'small-button');b.type='button';b.disabled=disabled||busy;if(focusID)b.id=focusID;
  const epoch=run;
  b.onclick=async()=>{
   if(epoch!==run||!owner||busy)return;
   const sameView=currentView(),restoreFocus=focusID&&document.activeElement.id===focusID;
   busy=true;draw();
   try{await fn();}catch(e){if(epoch===run&&e.name!=='AbortError'){error=t('error');draw();}}
   finally{if(epoch===run){
    busy=false;draw();
    // Disabling the invoker drops native dialog return focus. Restore only
    // after reenabling, never across navigation or over another focused control.
    const target=restoreFocus&&sameView()?host.querySelector(`#${focusID}`):null;
    if(target&&!target.disabled&&!target.closest('[hidden],[inert]')&&(document.activeElement===document.body||document.activeElement===target))target.focus({preventScroll:true});
   }}
  };return b;
 }
 const analysisURL=()=>`/v1/learning/episodes/${encodeURIComponent(job.id)}/analysis`;
 const finalCandidate=()=>job?.state==='failed'&&job.error_code==='provider_outcome_uncertain'&&job.translation_pending===true&&job.summary?.state==='attention'&&job.summary.error_code==='summary_outcome_unknown';
 const continuationCandidate=()=>job?.state==='completed'&&job.summary?.state==='attention'&&job.summary.error_code==='summary_outcome_unknown'&&!job.summary.result;
 const recoveryCandidate=()=>finalCandidate()||continuationCandidate()||(job?.state==='completed'&&job.summary?.state==='attention'&&job.summary.error_code==='summary_invalid_output');
 const offerToken=offer=>{
  if(!offer)return null;
  if(!continuationCandidate())return finalCandidate()?offer.final_reduction_token:offer.recovery_token;
  if(offer.job_state!=='completed'||offer.state!=='attention'||offer.error_code!=='summary_outcome_unknown'||offer.result!=null||offer.recovery_token!=null||offer.final_reduction_token!=null)return null;
  return typeof offer.continuation_token==='string'?offer.continuation_token:null;
 };
 const recoveryEligible=()=>recoveryCandidate()&&recoveryAvailable===true;
 async function createSummary(recovery=false){
  if(summaryCreateBlocked||!(recovery?recoveryEligible():summaryCreationEligible(job)))return;
	 const epoch=run,id=job.id,sameView=currentView();summaryCreateError='';
	 try{
	  const path=`/v1/learning/episodes/${encodeURIComponent(id)}/summary`;let body={};
	  if(recovery){
	   const offer=await request('summary-recovery-offer',path);
	   if(!sameView())return;
	   if(!/^[a-f0-9]{64}$/.test(offerToken(offer)||'')){recoveryAvailable=false;draw();return;}
	   const continuation=continuationCandidate(),final=finalCandidate();
	   if(!globalThis.confirm(t(continuation?'summaryContinuationConsent':final?'summaryFinalConsent':'summaryRecoveryConsent')))return;
	   if(!sameView())return;
	   const field=continuation?'continuation_token':final?'final_reduction_token':'recovery_token';
	   body={[field]:offer[field],accept_additional_usage:true};
	   if(continuation||final)body.confirm_duplicate_quota=true;
	  }
	  const saved=await request('summary',path,{method:'POST',body});
   if(epoch!==run||job?.id!==id)return;
   recoveryAvailable=false;job={...job,summary:{...job.summary,...saved},state:saved.job_state||(['pending','generating'].includes(saved.state)?'queued':job.state)};draw();
  }catch(e){
   if(epoch!==run||job?.id!==id||e.name==='AbortError')return;
   if(recovery&&e.status===409&&e.code==='summary_recovery_not_permitted'){
    // Refused admission is not an ambiguous paid send. Refresh eligibility,
    // but require a new click and confirmation before using the fresh offer.
    summaryCreateError='summaryOfferChanged';summaryCreateBlocked=false;await load();return;
   }
   const key=summaryCreateFailureKey(e);summaryCreateError=key;
   summaryCreateBlocked=['summaryAttention','summaryOutcomeUnknown','summaryCreateUnknown','summaryInvalid','summaryRecoveryUnavailable'].includes(key);draw();return;
  }
  // Admission has succeeded. A refresh failure cannot turn it into a POST error.
  try{await refresh();}catch{/* Keep the admitted local state until the next library refresh. */}
 }
 let learning={analysis:'idle',profile:'idle',vocabulary:'idle'};
 async function load(){
  const epoch=run,recoveryRead=++recoveryReadVersion;phase=phase==='loaded'?'loaded':'loading';error='';draw();
  // Profile and vocabulary readiness never gate independent saved analysis.
  const paths={analysis:analysisURL(),profile:`/v1/learning/profiles/${job.source_language}`,vocabulary:`/v1/learning/vocabulary?language=${job.source_language}&job_id=${encodeURIComponent(job.id)}`};
  if(recoveryCandidate()){
   recoveryAvailable=null;recoveryReadFailed=false;
   paths.recovery=`/v1/learning/episodes/${encodeURIComponent(job.id)}/summary`;
  }
  for(const key of ['analysis','profile','vocabulary'])if(learning[key]!=='loaded')learning[key]='loading';
  await Promise.all(Object.entries(paths).map(async([key,path])=>{
   if(key==='recovery'){
    try{const offer=await request('summary-recovery-status:'+recoveryRead,path);if(epoch!==run||recoveryRead!==recoveryReadVersion)return;recoveryAvailable=/^[a-f0-9]{64}$/.test(offerToken(offer)||'');}
    catch(e){if(epoch!==run||recoveryRead!==recoveryReadVersion)return;recoveryReadFailed=true;}
    if(epoch===run)draw();return;
   }
   try{const value=await request(key,path).catch(e=>{if(key==='analysis'&&e.status===409)return null;throw e;});if(epoch!==run)return;learning[key]='loaded';if(key==='analysis'){analysis=value;analysisError='';}else if(key==='profile')profile=value;else items=value.items;}
   catch(e){if(epoch!==run)return;learning[key]='error';if(key==='analysis')analysisError=analysisFailure(e);if(key!=='profile')error=t('error');}
   if(epoch!==run)return;if(key==='analysis')phase='loaded';draw();
  }));
 }
 async function mutate(key,path,method,body){const epoch=run;await request(key,path,{method,body});if(epoch===run)await load();}
 async function generate(){const epoch=run;analysisError='';generation=createAnalysisRunner({request:options=>request('generate',analysisURL(),{method:'POST',body:{},...options}),active:()=>epoch===run&&readerActive()&&!document.hidden,update:value=>{analysis=value;draw();}});draw();try{await generation.start(analysis);if(epoch===run&&host?.isConnected)await load();}catch(e){if(epoch===run&&e.name!=='AbortError'){analysisError=analysisFailure(e);draw();}}finally{if(epoch===run){generation=null;draw();}}}
 function analysisFailure(e){const codes={analysis_invalid_output:'analysisInvalid',analysis_provider_failed:'analysisFailed',analysis_checkpoint_unavailable:'analysisStorage',analysis_checkpoint_save_failed:'analysisStorage',analysis_model_unavailable:'analysisConnection',analysis_connection_required:'analysisConnection',analysis_budget_unavailable:'analysisBudget'};return t(codes[e.code]||({429:'analysisBudget',503:'analysisConnection',502:'analysisFailed',403:'analysisSession'}[e.status])||'analysisNetwork');}
 function section(id,label){const s=node('section',undefined,'episode-section');s.id=`episode-${id}`;s.tabIndex=0;s.setAttribute('role','tabpanel');s.setAttribute('aria-labelledby',`episode-tab-${id}`);s.hidden=id!==currentSection;s.inert=s.hidden;s.setAttribute('aria-hidden',String(s.hidden));return s;}
 function history(entries,cls,value){const list=node('ol',undefined,cls);for(const entry of entries||[]){const row=node('li'),date=entry.assessed_at||entry.at;row.append(node('span',value(entry)+' · '));const time=node('time',date);time.dateTime=date;row.append(time);list.append(row);}return list;}
 function citation(c){const epoch=run,segment=job.segments?.[c.segment_id];if(!segment||!c.quote||!segment.text.includes(c.quote))return null;const b=node('button',`${timestamp(segment.start)} · ${c.quote}`,'episode-citation');b.type='button';b.id=`episode-citation-${citationIndex++}`;b.onclick=()=>{if(epoch!==run||!owner)return;returnSection=b.closest('.episode-section')?.id.slice(8)||currentSection;returnTarget=b.id;draw();jump('transcript',{segment:c.segment_id});};return b;}
 function addCitation(parent,c){const b=citation(c);if(b)parent.append(b);}
 async function refreshMarks(){
  const epoch=run,id=job.id,version=sourceVersion;
  try{
   const saved=await request('passage-readback',`/v1/podcasts/${encodeURIComponent(id)}`);
   if(epoch!==run||job.id!==id||sourceVersion!==version)return;
   if(saved.id!==id||JSON.stringify(saved.segments)!==JSON.stringify(job.segments)||!saved.coverage)throw new Error('Invalid mark readback');
   job.coverage=newerPassageCoverage(job.coverage,saved.coverage);markReadFailed=false;error='';draw();
  }catch(e){if(epoch===run&&job.id===id&&sourceVersion===version){markReadFailed=true;draw();}throw e;}
 }
 function saveQuote(index,quote,term,kind='word',translation='',intent=null){return mutate('save:'+index+':'+term,'/v1/learning/vocabulary','POST',{job_id:job.id,segment_id:index,quote,term,kind,translation,notes:'',favorite:true,status:'saved',source_version:job.source_version||'',...(intent?{from_utf16:intent.start,to_utf16:intent.end,source_text:job.segments[index].text}:{})});}
 function draw(){if(!host||!job||!owner)return;const epoch=run,live=host;citationIndex=0;host=node('article');host.className='episode-reader';
  const breadcrumb=node('nav',undefined,'episode-breadcrumb');breadcrumb.setAttribute('aria-label',t('podcasts'));const back=node('a',t('podcasts'));back.href='#podcasts';breadcrumb.append(back);host.append(breadcrumb);
  // Fixed-size cover slot: the placeholder is always there, so a slow, missing or broken image never moves the layout.
  const header=node('header',undefined,'episode-header'),cover=node('span','♫','episode-cover');cover.setAttribute('aria-hidden','true');if(feed?.id&&feed.artwork_url){const img=node('img');artworkImage(img,artworkSource(feed.id,feed.artwork_url));img.alt='';img.width=72;img.height=72;img.referrerPolicy='no-referrer';img.onerror=()=>img.remove();cover.append(img);}header.append(cover);
  const heading=node('div',undefined,'episode-heading');if(feed){const f=node('a',feed.title,'episode-feed');f.href=`#podcasts/feed/${encodeURIComponent(feed.id)}`;heading.append(f);}else heading.append(node('p',`${job.source_language} → ${job.target_language}`,'episode-feed muted'));heading.append(node('h2',job.title||t('episode')));
  const stopped=summaryAdmissionStopped(job);const status=stopped?node('p',t('summaryStopped'),'podcast-progress'):job.state==='completed'&&job.summary?.state!=='completed'&&job.segments?.length&&job.segments.every(s=>s.translation?.trim())?node('p',t('transcriptReady'),'podcast-progress'):statusRenderer?statusRenderer(job):node('p',t(job.state),'podcast-progress');status.setAttribute('role','status');
  const stats=transcriptStats(job),facts=node('p',`${t('recognized')}: ${stats.recognized} · ${t('translated')}: ${stats.translated}${stats.pending?` · ${t('pending')}: ${stats.pending}`:''}`,'muted episode-facts');
  const meta=node('div',undefined,'episode-meta');meta.append(status);if(!status.classList.contains('translation-paused'))meta.append(facts);heading.append(meta);if(job.error&&!statusRenderer&&!stopped)heading.append(node('p',job.error,'error-text'));header.append(heading);
  const actions=node('div',undefined,'podcast-actions episode-actions');controls?.(job,actions);if(actions.childElementCount)header.append(actions);host.append(header);
  const nav=node('div',undefined,'episode-nav');nav.setAttribute('role','tablist');nav.setAttribute('aria-label',t('episode'));for(const key of sectionKeys){const tab=node('button',t(key==='vocabulary'?'navVocabulary':key));tab.type='button';tab.id=`episode-tab-${key}`;tab.dataset.section=key;tab.setAttribute('role','tab');tab.setAttribute('aria-controls',`episode-${key}`);tab.setAttribute('aria-selected',String(key===currentSection));tab.tabIndex=key===currentSection?0:-1;tab.onclick=()=>{if(epoch===run&&owner)jump(key);};nav.append(tab);}host.append(nav);
  if(markReadFailed){const warning=node('div',undefined,'episode-mark-warning');warning.dataset.markReadbackFailed='';warning.setAttribute('role','status');warning.append(node('p',t('markReadbackFailed')),button(t('retry'),refreshMarks,false,'episode-mark-readback-retry'));host.append(warning);}
  if(error&&!markReadFailed){const alert=node('p',error,'error-text');alert.setAttribute('role','status');host.append(alert);}

  const summary=section('summary',t('summary'));
  const summaryResult=analysis?.result||job.summary?.result;

  if(summaryResult){const topics=summaryResult.topics||[];if(topics.length){const toc=node('nav',undefined,'episode-topics');toc.setAttribute('aria-label',t('summary'));topics.forEach((topic,index)=>{const a=node('a',topic.title);const url=new URL(sectionURL('summary'),location.origin);url.searchParams.set('topic',String(index));a.href=url.pathname+url.search+url.hash;a.onclick=event=>{event.preventDefault();const target=document.getElementById(`episode-topic-${index}`);if(!target)return;record(a.href);target.focus({preventScroll:true});target.scrollIntoView({block:'start'});setCurrent('summary');remember();};toc.append(a);});summary.append(toc);}for(const part of summaryResult.narrative||[]){const p=node('p',part.text);for(const c of part.citations||[])addCitation(p,c);summary.append(p);}for(const [topicIndex,topic] of (summaryResult.topics||[]).entries()){const title=node('h4',topic.title);title.id=`episode-topic-${topicIndex}`;title.tabIndex=-1;summary.append(title);for(const part of topic.key_points||[]){const p=node('p',part.text);for(const c of part.citations||[])addCitation(p,c);summary.append(p);}}}
  else if(phase==='loading')summary.append(node('p',t('loading')));
  else {
   const state=job.summary?.state, pending=summaryRunning(job), stopped=summaryAdmissionStopped(job);
   if(state!=='attention'){const status=node('p',pending?t('summaryRunning'):stopped?t('summaryStopped'):t('notGenerated'));status.setAttribute('role','status');summary.append(status);}
   if(continuationCandidate()){
    if(!summaryCreateError&&!recoveryReadFailed&&recoveryAvailable!==false)summary.append(node('p',t(recoveryEligible()?'summaryContinuationAvailable':'loading')));
   }else if(state==='attention'){
    const key=finalCandidate()&&recoveryEligible()&&!summaryCreateBlocked
     ?'summaryFinalAvailable':summaryCreateFailureKey({code:job.summary.error_code});
    summary.append(node('p',t(key==='summaryCreateUnknown'?'summaryAttention':key),'error-text'));
   }
   if(recoveryCandidate()&&recoveryAvailable===false)summary.append(node('p',t('summaryRecoveryUnavailable'),'muted'));
   if(recoveryCandidate()&&recoveryReadFailed)summary.append(node('p',t('summaryStatusUnavailable'),'error-text'),button(t('summaryRefreshStatus'),load));
   if(summaryCreateError)summary.append(node('p',t(summaryCreateError),'error-text'));
   if(learning.analysis==='error')summary.append(node('p',analysisError||t('error'),'error-text'),button(t('retry'),load));
   const uncertain=['summary_outcome_unknown','summary_invalid_output'].includes(job.summary?.error_code);
   if(recoveryEligible())summary.append(button(t(continuationCandidate()?'summaryContinue':'summaryRecover'),()=>createSummary(true),summaryCreateBlocked,'episode-summary-recover'));
   if(!pending&&!uncertain)summary.append(button(t(state==='attention'||stopped?'summaryContinue':'summaryCreate'),createSummary,summaryCreateBlocked||!summaryCreationEligible(job)));
  }host.append(summary);
  const vocabulary=section('vocabulary',t('vocabulary'));if(learning.vocabulary==='loaded'&&!items.length)vocabulary.append(node('p',t('emptyVocabulary'),'muted'));else if(learning.vocabulary!=='loaded'&&!items.length){vocabulary.append(node('p',t(learning.vocabulary==='error'?'error':'loading'),'muted'));if(learning.vocabulary==='error')vocabulary.append(button(t('retry'),load));}
  for(const item of items){const row=node('article',undefined,'episode-vocabulary');row.append(node('h4',item.term),node('p',item.translation||''));addCitation(row,item);row.append(button(t(item.favorite?'unfavorite':'favorite'),()=>mutate('favorite:'+item.id,`/v1/learning/vocabulary/${encodeURIComponent(item.id)}`,'PATCH',{favorite:!item.favorite})));for(const state of ['saved','learning','known']){const b=button(t(state),()=>mutate('status:'+item.id,`/v1/learning/vocabulary/${encodeURIComponent(item.id)}`,'PATCH',{status:state}),item.status===state);b.setAttribute('aria-pressed',String(item.status===state));row.append(b);}if(item.history?.length)row.append(history(item.history,'episode-vocabulary-history',entry=>t(entry.status)));vocabulary.append(row);}host.append(vocabulary);
  const recommendations=section('recommendations',t('recommendations'));const level=node('button',`${profile?.cefr&&profile.cefr!=='unknown'?profile.cefr:t('unknown')} · ${t('changeProfile')}`,'quiet-button episode-profile-link');level.type='button';level.onclick=()=>openProfile(job.source_language);recommendations.append(level);if(learning.analysis!=='loaded'||learning.profile!=='loaded'){const failed=learning.analysis==='error'||learning.profile==='error';recommendations.append(node('p',t(failed?'error':'loading'),'muted'));if(failed)recommendations.append(button(t('retry'),load));}else if(profile?.cefr==='unknown'||analysis?.profile_required)recommendations.append(node('p',t('chooseLevel'),'muted'));else if(!analysis?.result?.recommendations?.length)recommendations.append(node('p',phase==='error'?t('error'):t('emptyRecommendations'),'muted'));
  if(analysis?.estimate){const progress=node('p',`${t('analysisSteps')}: ${analysis.estimate.completed_requests??analysis.completed_steps??0} / ${analysis.estimate.total_requests??((analysis.estimate.completed_requests??0)+(analysis.estimate.remaining_requests??0))}`);progress.setAttribute('role','status');recommendations.append(progress);}
  if(generation){const status=node('p',t('analysisRunning'));status.setAttribute('role','status');recommendations.append(status);}if(analysisError)recommendations.append(node('p',analysisError,'error-text'));
  if(!analysis?.result){recommendations.append(button(analysis?.completed_steps?t('continue'):t('generate'),generate,learning.analysis!=='loaded'||!['completed','translating'].includes(job.state)));if(generation){const cancel=node('button',t('cancel'),'small-button');cancel.onclick=stop;recommendations.append(cancel);}}
  for(const item of analysis?.result?.recommendations||[]){const row=node('article',undefined,'episode-vocabulary');row.append(node('h4',`${item.term} · ${item.cefr}`),node('p',item.translation),node('p',item.reason));addCitation(row,item.citation);row.append(button(t('favorite'),()=>saveQuote(item.citation.segment_id,item.citation.quote,item.term,item.kind,item.translation)));recommendations.append(row);}host.append(recommendations);
  const transcript=section('transcript',t('transcript')),toolbar=node('div',undefined,'episode-find');const findLabel=node('label',t('find'));findLabel.htmlFor='episode-find';const search=node('input');search.id='episode-find';search.type='search';search.value=findText;search.autocomplete='off';const count=node('output');count.id='episode-find-count';count.setAttribute('aria-live','polite');toolbar.append(findLabel,search,count);for(const [direction,key,label] of [[-1,'previousMatch','↑'],[1,'nextMatch','↓']]){const b=node('button',label,'small-button');b.type='button';b.setAttribute('aria-label',t(key));b.dataset.matchDirection=direction;b.onclick=()=>moveMatch(direction);toolbar.append(b);}const timeForm=node('form',undefined,'episode-time-jump'),timeInput=node('input');timeInput.id='episode-time';timeInput.placeholder='00:00';timeInput.pattern='[0-9]+:[0-5][0-9]';timeInput.setAttribute('aria-label',t('jumpTime'));const go=node('button',t('go'),'small-button');go.type='submit';timeForm.append(timeInput,go);timeForm.onsubmit=e=>{e.preventDefault();if(epoch!==run)return;const index=transcriptTimeIndex(job.segments,host.querySelector('#episode-time').value);if(index>=0)jump('transcript',{segment:index});};toolbar.append(timeForm);transcript.append(toolbar);if(job.state==='completed'&&job.segments?.length){const studied=!!job.coverage?.studied_at;const study=button(t(studied?'studied':'markStudied'),async()=>{const id=job.id;const value=await request('studied',`/v1/learning/episodes/${encodeURIComponent(id)}/studied`,{method:'PUT',body:{}});if(epoch!==run||job.id!==id)return;if(value.job_id!==id||!value.studied_at)throw new Error('Invalid study receipt');job.coverage={...job.coverage,studied_at:value.studied_at,passage_revision:value.revision};const saved=await request('study-readback',`/v1/podcasts/${encodeURIComponent(id)}`);if(epoch!==run||job.id!==id)return;job.coverage=saved.coverage;draw();},studied);study.id=studied?'episode-studied':'episode-mark-studied';transcript.append(study);}if(returnSection){const back=node('button',t('backSection'),'quiet-button');back.type='button';back.onclick=()=>{jump(returnSection);const target=host.querySelector(`#${returnTarget}`);if(target){target.focus({preventScroll:true});target.scrollIntoView({block:'center'});}};transcript.append(back);}const segments=node('ol',undefined,'podcast-segments');
  // Clip rendered membership so pagination stays bounded by original segments.
  const visible=new Set((job.segments||[]).map((_,i)=>i).filter(i=>i<segmentLimit||extraChunks.has(Math.floor(i/100))||matchChunks.has(Math.floor(i/100))));
  const rawView=job.transcript_units?.some(u=>u.kind==='raw-recognition-v1')||(!job.transcript_units&&job.segmentation_version==='canonical-v1'&&!job.source_version);
  if(job.segments?.length)transcript.append(node('p',t(rawView?'rawRecognition':job.source_version?'canonicalSource':'legacyView'),'muted episode-note'));
  const groups=transcriptParagraphs(job.segments||[],job.transcript_units);
  for(const group of groups){
   if(!group.indices.some(i=>visible.has(i)))continue;const indices=group.indices,rawUnit=rawView||group.kind==='raw-recognition-v1';
   const paragraph=node('li',undefined,'episode-paragraph');paragraph.id=`episode-paragraph-${group.indices[0]}`;

   const columns=node('div',undefined,'episode-parallel'),original=node('div',undefined,'episode-original'),translated=node('div',undefined,'episode-translated');
   original.lang=job.source_language;translated.lang=job.target_language;original.setAttribute('role','group');original.setAttribute('aria-label',job.source_language);translated.setAttribute('role','group');translated.setAttribute('aria-label',job.target_language);
   const actions=node('div',undefined,'episode-constituents');
   for(const [position,index] of indices.entries()){
    const segment=job.segments[index];
    const li=node('span');li.id=`episode-segment-${index}`;li.tabIndex=-1;
    const source=node('span',segment.text);source.dataset.transcriptText='text';source.dataset.segment=index;highlight(source,index,'text');li.append(source);
    const translation=node('span',segment.translation||t('awaiting'),segment.translation?'segment-translation':'muted episode-pending');
    if(segment.translation){translation.dataset.transcriptText='translation';translation.dataset.segment=index;translation.dataset.key='translation:'+index;highlight(translation,index,'translation');}
    if(position){original.append(document.createTextNode(' '));translated.append(document.createTextNode(' '));}
    original.append(li);translated.append(translation);
   }
    const index=indices[0],segment=job.segments[index];
    const control=node('div',undefined,'episode-segment-controls');control.id=`episode-controls-${index}`;
    const header=node('div',undefined,'episode-segment-header'),controlTime=node('time',`${timestamp(segment.start)}–${timestamp(job.segments[indices.at(-1)].end)}`);controlTime.id=`episode-control-time-${index}`;header.append(controlTime);control.append(header);
   const details=node('details',undefined,'episode-quote');const quoteToggle=node('summary','…');quoteToggle.setAttribute('aria-label',t('save'));quoteToggle.title=t('save');if(rawUnit){details.inert=true;quoteToggle.tabIndex=-1;quoteToggle.setAttribute('aria-disabled','true');}details.append(quoteToggle);details.ontoggle=event=>{
    const details=event.currentTarget;if(rawUnit){details.open=false;return;}if(!details.open)return;captureSelection();
    const existing=details.querySelector('form');if(existing){syncQuoteForm(existing);return;}
    const form=node('form'),input=node('input');form.dataset.segment=index;form.dataset.members=JSON.stringify(indices);input.required=true;input.maxLength=200;input.setAttribute('aria-label',t('term'));input.placeholder=t('term');
    const kind=node('select');kind.setAttribute('aria-label',t('word'));for(const key of ['word','idiom']){const option=node('option',t(key));option.value=key;kind.append(option);}
    const help=node('p',undefined,'muted');help.dataset.selectionHelp='';
    const context=node('p',`${t('source')} (${job.source_language}): ${segment.text}`,'muted');context.dataset.quoteContext='';
    const clear=node('button',t('clearSelection'),'quiet-button');clear.type='button';clear.dataset.clearSelection='';
    clear.onclick=()=>{selectionIntent=null;document.getSelection()?.removeAllRanges();for(const f of host.querySelectorAll('.episode-quote form')){f.querySelector('input').value='';syncQuoteForm(f);}};
    const submit=node('button',t('favorite'),'small-button');submit.type='submit';
    form.append(help,context,input,kind,submit,clear);syncQuoteForm(form);
    form.onsubmit=async event=>{
     event.preventDefault();if(epoch!==run||busy)return;
     const intent=captureSelection();syncQuoteForm(form);const index=Number(form.dataset.segment),segment=job.segments[index];
     if(!intent&&indices.length>1)return;
     if(intent&&(intent.unsupported||intent.index!==index||intent.field!=='text'||input.value!==intent.text))return;
     if(!input.value.trim()||!segment.text.toLocaleLowerCase().includes(input.value.toLocaleLowerCase()))return;
     const term=input.value;busy=true;draw();try{await saveQuote(index,segment.text,term,kind.value,'',intent);if(epoch===run)error=t('savedQuote');}catch{if(epoch===run)error=t('error');}finally{if(epoch===run){busy=false;draw();}}
    };details.append(form);
   };control.append(details);
   const marked=indices.filter(i=>job.coverage?.favorite_segment_ids?.includes(i)).length,favorite=marked===indices.length,mixed=marked>0&&!favorite;
   const star=button(t(favorite?'unstarPassage':'starPassage'),async()=>{
    const id=job.id,version=sourceVersion;
    const receipt=await request('unit:'+group.id,`/v1/learning/episodes/${encodeURIComponent(id)}/transcript-units/${encodeURIComponent(group.id)}`,{method:'PUT',body:{favorite:!favorite}});
    if(epoch!==run||job.id!==id||sourceVersion!==version)return;
    if(receipt.job_id!==id||receipt.unit_id!==group.id||!Array.isArray(receipt.passage_groups?.favorite_segment_ids))throw new Error('Invalid mark receipt');
    job.coverage=newerPassageCoverage(job.coverage,{...job.coverage,favorite_segment_ids:receipt.passage_groups.favorite_segment_ids,passage_revision:receipt.passage_groups.revision});
    // Keep acknowledged atomic state visible even if subsequent readback fails.
    draw();
    await refreshMarks();
   },!group.id,`episode-star-${index}`);
   star.textContent=favorite||mixed?'★':'☆';star.classList.add('episode-segment-star');star.dataset.markState=mixed?'mixed':favorite?'all':'none';star.setAttribute('aria-label',t(favorite?'unstarPassage':'starPassage'));star.setAttribute('aria-pressed',mixed?'mixed':String(favorite));star.title=t('passageHelp');star.setAttribute('aria-describedby',`episode-control-time-${index}`);header.append(star);actions.append(control);
   columns.append(original,translated);paragraph.append(actions,columns);segments.append(paragraph);
  }transcript.append(segments);if(!job.segments?.length)transcript.append(node('p',t('noTranscript'),'muted'));if(segmentLimit<(job.segments?.length||0)){const more=node('button',t('more'),'small-button');more.type='button';more.dataset.transcriptMore='';more.onclick=()=>{segmentLimit+=100;draw();};transcript.append(more);}host.append(transcript);
  const next=host;host=live;next.id=host.id;for(const [key,value] of Object.entries(host.dataset))next.dataset[key]=value;host.classList.add('episode-reader');
  const mounted=host.querySelector('.podcast-segments'),incoming=next.querySelector('.podcast-segments');alignTranscriptChildren(mounted,incoming);
  for(const group of incoming.children){const previous=mounted?.querySelector('#'+group.id);for(const selector of ['.episode-original','.episode-translated','.episode-constituents'])alignTranscriptChildren(previous?.querySelector(selector),group.querySelector(selector));}
  // Insert transient status siblings before keyed panels; never replace a
  // mounted editor merely because a background error adds a paragraph.
  alignTranscriptChildren(host,next);
  reconcile(host,next);
  syncOffsets();
  host.querySelector('.episode-nav').onkeydown=event=>{
   const tabs=[...host.querySelectorAll('[role="tab"]')],index=tabs.indexOf(event.target);
   if(index<0)return;
   const next=event.key==='Home'?0:event.key==='End'?tabs.length-1:event.key==='ArrowRight'?(index+1)%tabs.length:event.key==='ArrowLeft'?(index+tabs.length-1)%tabs.length:null;
   if(next===null)return;event.preventDefault();tabs[next].focus({preventScroll:true});jump(tabs[next].dataset.section);
  };
  host.querySelector('#episode-time').oninput=remember;
  const liveSearch=host.querySelector('#episode-find');liveSearch.oninput=find;liveSearch.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();moveMatch(e.shiftKey?-1:1);}};paintMatches();
  if(restorePending&&(!new URL(location.href).searchParams.has('topic')||phase==='loaded')){restorePending=false;requestAnimationFrame(restorePosition);}
 }
 function localize(){
  if(!host)return;
  error=relocalizeEpisodeMessage(error);analysisError=relocalizeEpisodeMessage(analysisError);
  const drafts=[...host.querySelectorAll('input,select')].map(el=>({value:el.value,start:el.selectionStart,end:el.selectionEnd,focused:el===document.activeElement}));
  const expanded=[...host.querySelectorAll('details')].map(el=>el.open);
  draw();
  host.querySelectorAll('.episode-quote summary').forEach(summary=>{summary.setAttribute('aria-label',t('save'));summary.title=t('save');});
  host.querySelectorAll('.episode-quote form').forEach(form=>{syncQuoteForm(form);const input=form.querySelector('input');input.placeholder=t('term');input.setAttribute('aria-label',t('term'));form.querySelector('select').setAttribute('aria-label',t('word'));for(const option of form.querySelectorAll('option'))option.textContent=t(option.value);form.querySelector('[type=submit]').textContent=t('favorite');form.querySelector('[data-clear-selection]').textContent=t('clearSelection');});
  host.querySelectorAll('input,select').forEach((el,index)=>{const draft=drafts[index];if(!draft)return;el.value=draft.value;if(draft.start!==null&&draft.start!==undefined)el.setSelectionRange(draft.start,draft.end);if(draft.focused)el.focus({preventScroll:true});});
  host.querySelectorAll('details').forEach((el,index)=>el.open=!!expanded[index]);
 }
 return {identity,client,localize,routeChanged,render(container,value,options={}){
 const nextSource=JSON.stringify([value.source_version||'',value.segmentation_version||'',value.source_language,value.target_language,value.segments||[]]);
 const sourceChanged=value.id===jobID&&sourceVersion!==nextSource;
 if(value.id===jobID&&!sourceChanged)value={...value,coverage:newerPassageCoverage(job?.coverage,value.coverage)};
 if(sourceChanged){
  // Source replacement invalidates pending writes/readbacks and quote closures;
  // ordinary coverage/status refreshes keep mounted panels and drafts intact.
  stop();selectionIntent=null;markReadFailed=false;run++;busy=false;analysis=null;items=[];analysisError='';learning={analysis:'idle',profile:'idle',vocabulary:'idle'};phase='loading';matches=transcriptSearch(value.segments,findText);matchIndex=-1;
  container.querySelectorAll('.episode-quote form').forEach(form=>form.remove());
  const selection=document.getSelection();if(selection?.anchorNode&&container.contains(selection.anchorNode))selection.removeAllRanges();
 }
 sourceVersion=nextSource;
 const refreshRecovery=value.id===jobID&&(job?.summary?.state!==value.summary?.state||job?.summary?.error_code!==value.summary?.error_code||job?.updated_at!==value.updated_at);host=container;routePath=location.pathname;routeHash=location.hash;job=value;feed=options.feed;controls=options.controls;statusRenderer=options.status;if(jobID!==value.id){selectionIntent=null;markReadFailed=false;host.replaceChildren();stop();positions.clear();entry=null;restoring=false;run++;busy=false;error='';analysisError='';summaryCreateError='';summaryCreateBlocked=false;recoveryAvailable=null;recoveryReadFailed=false;jobID=value.id;segmentLimit=100;extraChunks=new Set();matchChunks=new Set();currentSection='summary';findText='';matches=[];matchIndex=-1;returnSection=null;returnTarget=null;restorePending=true;learning={analysis:'idle',profile:'idle',vocabulary:'idle'};analysis=null;profile=null;items=[];phase='idle';void load();}else if(sourceChanged||refreshRecovery&&recoveryCandidate())void load();else draw();},dispose(){stop();document.removeEventListener('selectionchange',selectionChanged);selectionIntent=null;run++;host=null;jobID=null;}};
}
