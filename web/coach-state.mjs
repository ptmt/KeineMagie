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
// No persistent browser cache, inference polling, or hidden retry. Server owns receipts.
const errorKey=e=>['storage','session','invalid','quota','canceled','connection_required','catalog_unavailable','model_unavailable','sources_unavailable','sources_required','conflict'].includes((typeof e.code==='string'?e.code.replace(/^coach_/,''):''))?e.code.replace(/^coach_/,''):({401:'session',403:'session',429:'quota'}[e.status]||(e.code==='invalid_response'||e instanceof SyntaxError?'response':e.status?'server':e.name==='TimeoutError'?'timeout':e instanceof TypeError?'network':'unknown'));
export function createCoachState(api,changed,unauthorized,locale,{readTimeout=8000}={}){
 let owner=null,session=null,epoch=0,read=null,controller=null,readController=null;
 const state={value:null,error:'',busy:false,pendingID:null,action:'',
 identity(next){const id=next?.user?.id||null;if(id!==owner){epoch++;controller?.abort();readController?.abort();readController=null;read=null;controller=null;state.value=null;state.error='';state.busy=false;state.pendingID=null;state.action='';owner=id;}session=next;changed();},
 get signedIn(){return !!owner;},
 async load(){if(!owner||read||state.busy)return false;const version=epoch,id=Symbol(),current=new AbortController();read=id;readController=current;
  try{
   const value=await boundedOperation(()=>api.request('/v1/learning/coach',{signal:current.signal,onResponse:({status})=>{if(status===401)throw Object.assign(new Error('Authentication required'),{status:401});}}),{signal:current.signal,timeout:readTimeout});
   if(version!==epoch)return false;
   state.value=value;state.error='';return true;
  }
  catch(error){if(version===epoch){state.error=errorKey(error);if(error.status===401)unauthorized(error);}return false;}
  finally{current.abort();if(readController===current)readController=null;if(version===epoch&&read===id){read=null;changed();}}
 },
 async seen(turn){
  if(!owner||state.busy||!turn.message_version||turn.seen_version===turn.message_version)return;
  const version=epoch,captured=owner;
  try{await api.request('/v1/learning/coach',{method:'POST',csrf:session.csrf_token,body:{action:'seen',text:turn.message_version,turn_id:turn.id,request_id:crypto.randomUUID(),locale:locale(),owner_id:captured}});
   if(version===epoch&&owner===captured){const current=state.value?.turns.find(t=>t.id===turn.id);if(current?.message_version===turn.message_version){current.seen_version=turn.message_version;changed();}}
  }catch(error){if(version===epoch&&owner===captured&&error.status===401)unauthorized(error);} // Other failed receipts stay unread.
 },
 async act(action,text='',turn_id='',extra=null){
  if(!owner||(state.busy&&action!=='cancel')||(extra?.owner_id&&extra.owner_id!==owner))return false;
  const beforeRecheck=action==='recheck'?state.value:null;
  if(action==='recheck'&&(!extra?.expected_attempt_id||beforeRecheck?.turns.find(t=>t.id===turn_id)?.attempt?.id!==extra.expected_attempt_id))return false;
  readController?.abort();readController=null;
  const version=++epoch,request_id=extra?.request_id||crypto.randomUUID(),cancel=action==='cancel';read=null;state.action=action;
  if(cancel){controller?.abort();state.busy=true;state.pendingID=null;}
  if(!cancel){state.busy=true;controller=new AbortController();if(['entry','message','practice','more','explain','progress','answer','recheck'].includes(action))state.pendingID=request_id;}
  if(['answer','recheck'].includes(action)&&state.value){
   state.value={...state.value,turns:state.value.turns.map(t=>t.id!==turn_id?t:{...t,attempt:{id:request_id,answer:action==='answer'?text:t.attempt.answer,assisted:action==='answer'?!!t.assisted:!!t.attempt.assisted,outcome:'ambiguous',assessment_state:'pending'}})};
  }
  state.error='';changed();
  try{
   const value=await api.request('/v1/learning/coach',{method:'POST',csrf:session.csrf_token,body:{action,text,turn_id,request_id,locale:locale(),owner_id:owner,...(extra||{}),...(action==='answer'?{allow_clarification:true}:{}),...(action==='entry'?{time_zone:Intl.DateTimeFormat().resolvedOptions().timeZone}:{})},signal:cancel?undefined:controller.signal});
   if(version!==epoch)return false;
   // A cancel response dominates a late original request response.
   if(cancel){epoch++;controller?.abort();state.busy=false;state.pendingID=null;read=null;}
   state.value=value;changed();return true;
  }catch(error){
   if(version===epoch){
    if(beforeRecheck&&error.status===409)state.value=beforeRecheck;
    if(error.name!=='AbortError')state.error=errorKey(error);
    if(error.status===401)unauthorized(error);
   }
   return false;
  }
  finally{if(version===epoch){state.busy=false;state.pendingID=null;state.action='';controller=null;changed();}}
 }
 };return state;
}
