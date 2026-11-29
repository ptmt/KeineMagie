// Media capture is independent of transcription, draft application and Check.
// Dependencies make OS races reproducible; browser acceptance uses real media.
export function createSpokenCapture({secure=globalThis.isSecureContext,getUserMedia=c=>navigator.mediaDevices.getUserMedia(c),Recorder=globalThis.MediaRecorder,save,load,remove,upload,recover,changed=()=>{}}){
 let epoch=0,owner='',exercise='',recording=null,expiryTimer=null,queue=Promise.resolve(),controller=null;
 const state={phase:'idle',audio:null,error:'',result:null,expiresAt:0};
 const key=()=>JSON.stringify([owner,exercise]);
 const tell=()=>changed(state);
 const cleanup=instance=>{if(!instance)return;clearTimeout(instance.timer);instance.timer=null;instance.stream?.getTracks().forEach(t=>t.stop());instance.stream=null;};
 const persist=(fn)=>{const p=queue.then(fn);queue=p.catch(()=>{});return p;};
 const invalidate=()=>{epoch++;clearTimeout(expiryTimer);expiryTimer=null;controller?.abort();controller=null;const old=recording;recording=null;cleanup(old);if(old?.recorder?.state==='recording')old.recorder.stop();old?.resolve?.();if(old)old.resolve=null;};
 const armExpiry=version=>{clearTimeout(expiryTimer);expiryTimer=setTimeout(()=>{if(version===epoch)void capture.cancel();},Math.max(0,state.expiresAt-Date.now()));expiryTimer.unref?.();};
 const live=()=>{if(state.expiresAt&&state.expiresAt<=Date.now()){void capture.cancel();return false;}return true;};
 const capture={state,
 identity(nextOwner,nextExercise){if(owner===nextOwner&&exercise===nextExercise)return;invalidate();owner=nextOwner||'';exercise=nextExercise||'';Object.assign(state,{phase:'idle',audio:null,error:'',result:null,expiresAt:0});tell();},
 async restore(){const version=epoch,captured=key();try{const draft=await persist(()=>load(captured));if(version!==epoch)return;if((draft?.audio||draft?.result?.state==='completed')&&draft.expiresAt>Date.now()){state.audio=draft.audio||null;state.expiresAt=draft.expiresAt;state.phase='preview';state.result=draft.result||null;armExpiry(version);}else if(draft){await persist(()=>remove(captured));}tell();}catch{if(version===epoch){state.error='storage';tell();}}},
 async record(){
  if(!owner||!exercise||state.phase!=='idle')return;
  if(!secure||!Recorder||!getUserMedia){state.error='unsupported';tell();return;}
  const mime=['audio/mp4','audio/webm;codecs=opus','audio/webm'].find(t=>Recorder.isTypeSupported(t));
  if(!mime){state.error='unsupported';tell();return;}
  const version=++epoch,captured=key();state.error='';state.phase='permission';tell();
  try{
   const acquired=await getUserMedia({audio:true,video:false});
   if(version!==epoch){acquired.getTracks().forEach(t=>t.stop());return;}
   const instance={recorder:null,stream:acquired,timer:null,resolve:null};recording=instance;
   const current=new Recorder(acquired,{mimeType:mime}),chunks=[];instance.recorder=current;let size=0;
   current.ondataavailable=e=>{if(version!==epoch)return;size+=e.data.size;if(size>2*1024*1024){state.error='too_large';void capture.cancel();return;}if(e.data.size)chunks.push(e.data);};
   current.onerror=()=>{if(version===epoch){state.error='recording_failed';void capture.cancel();}};
   current.onstop=async()=>{
    cleanup(instance);if(version!==epoch){instance.resolve?.();instance.resolve=null;return;}
    try{const audio=new Blob(chunks,{type:current.mimeType||mime});if(!audio.size)throw new Error();state.expiresAt=Math.min(state.expiresAt||Infinity,Date.now()+86400000);
     await persist(async()=>{if(version===epoch)await save(captured,{audio,expiresAt:state.expiresAt});});
     if(version!==epoch)return;state.audio=audio;state.phase='preview';armExpiry(version);
    }catch{if(version===epoch){state.error='storage';state.phase='idle';}}
    finally{instance.resolve?.();instance.resolve=null;if(version===epoch)tell();}
   };
   current.start(250);state.phase='recording';instance.timer=setTimeout(()=>{if(version===epoch&&recording===instance)void capture.stop();},30000);tell();
  }catch(error){if(version===epoch){cleanup(recording);state.phase='idle';state.error=error.name==='NotAllowedError'?'permission_denied':'recording_failed';tell();}}
 },
 async stop(){if(state.phase!=='recording'||!recording)return;const instance=recording;state.phase='stopping';tell();const done=new Promise(r=>instance.resolve=r);instance.recorder.stop();cleanup(instance);await done;},
 async cancel(){const captured=key();invalidate();const version=epoch;Object.assign(state,{phase:'idle',audio:null,result:null,expiresAt:0});try{await persist(()=>remove(captured));}catch{if(version===epoch)state.error='storage';}if(version===epoch)tell();},
 async recover(){if(!live())return;if(state.phase!=='preview'||!state.audio||!recover)return;const version=epoch,captured=key(),audio=state.audio;controller=new AbortController();state.phase='uploading';tell();try{const result=await recover({owner,exercise,signal:controller.signal});if(version!==epoch)return;state.result=result.state==='ready'?null:result;state.error='';await persist(async()=>{if(version===epoch)await save(captured,{audio,result:state.result,expiresAt:state.expiresAt});});}catch(error){if(version===epoch)state.error=error.code||'outcome_unknown';}finally{if(version===epoch){state.phase='preview';controller=null;tell();}}},
 async acknowledge(result){if(!live())return;const version=epoch,captured=key();await persist(async()=>{if(version!==epoch)return;const text=state.result?.preview??result.preview;state.result={...result,preview:text,local_edit:text!==result.preview};state.expiresAt=Math.min(state.expiresAt,Date.parse(result.expires_at)||Infinity);await save(captured,{audio:state.audio,result:state.result,expiresAt:state.expiresAt});});},
 async reconcile(result){if(!live())return;const local=state.result;if(local?.state==='completed'&&local.local_edit&&local.revision<result.revision)return;if(local?.state==='completed'&&local.local_edit&&local.revision===result.revision)return;const version=epoch,captured=key();state.result=result.state==='ready'?null:result;state.expiresAt=Math.min(state.expiresAt||Infinity,Date.parse(result.expires_at)||Infinity);armExpiry(version);await persist(async()=>{if(version===epoch)await save(captured,{audio:state.audio,result:state.result,expiresAt:state.expiresAt});});},
 async editPreview(text){if(!live())return;if(state.result?.state!=='completed')return;const version=epoch,captured=key();state.result={...state.result,preview:text,local_edit:true};await persist(async()=>{if(version===epoch)await save(captured,{audio:state.audio,result:state.result,expiresAt:state.expiresAt});});},
 async transcribe(){if(!live())return;if(state.phase!=='preview'||!state.audio||state.result?.state)return;const version=epoch,captured=key(),audio=state.audio;controller=new AbortController();state.phase='uploading';state.error='';tell();
  try{state.result={state:'dispatched'};
   await persist(async()=>{if(version===epoch)await save(captured,{audio,result:state.result,expiresAt:state.expiresAt});});
   if(version!==epoch)return;
   const result=await upload(audio,{signal:controller.signal,owner,exercise});if(version!==epoch)return;state.result=result;state.phase='preview';await persist(async()=>{if(version===epoch)await save(captured,{audio,result,expiresAt:state.expiresAt});});}
  catch(error){if(version===epoch){state.phase='preview';state.error=error.status===401?'session':error.code||'outcome_unknown';}}
  finally{if(version===epoch){controller=null;tell();}}
 },
 close(){invalidate();state.audio=null;state.result=null;state.phase='idle';tell();}
 };return capture;
}

// Every access and each active-page maintenance tick sweeps all owners. The
// first deadline wins, including edits/recovery; closing a tab is not deletion.
export function spokenDraftStore(indexedDB=globalThis.indexedDB){
 function sweepDB(db,now){return new Promise((resolve,reject)=>{const tx=db.transaction('drafts','readwrite'),request=tx.objectStore('drafts').openCursor();let removed=0;request.onsuccess=()=>{const cursor=request.result;if(!cursor)return;if(!Number.isFinite(cursor.value?.expiresAt)||cursor.value.expiresAt<=now){cursor.delete();removed++;}cursor.continue();};tx.oncomplete=()=>resolve(removed);tx.onerror=()=>reject(tx.error);tx.onabort=()=>reject(tx.error);});}
 const database=new Promise((resolve,reject)=>{if(!indexedDB){reject(new Error('storage unavailable'));return;}const request=indexedDB.open('keinemagie-spoken-v1',1);request.onupgradeneeded=()=>request.result.createObjectStore('drafts');request.onsuccess=()=>resolve(request.result);request.onerror=()=>reject(request.error);});
 const ready=database.then(async db=>{await sweepDB(db,Date.now());const timer=setInterval(()=>void sweepDB(db,Date.now()).catch(()=>{}),60000);timer.unref?.();return db;});
 const operation=async(mode,key,value)=>{if(value?.audio instanceof Blob){const {audio,...rest}=value;value={...rest,audioBytes:await audio.arrayBuffer(),audioType:audio.type};}const db=await ready;await sweepDB(db,Date.now());return new Promise((resolve,reject)=>{const tx=db.transaction('drafts',mode),store=tx.objectStore('drafts');let result;
  if(mode==='readwrite'&&value!==undefined){const prior=store.get(key);prior.onsuccess=()=>{try{const old=prior.result,expiresAt=Math.min(old?.expiresAt??Infinity,value.expiresAt);store.put({...value,expiresAt},key);}catch(error){try{tx.abort();}catch{}reject(error);}};}
  else {const request=mode==='readonly'?store.get(key):store.delete(key);request.onsuccess=()=>{result=request.result;if(result?.audioBytes instanceof ArrayBuffer){const {audioBytes,audioType,...rest}=result;result={...rest,audio:new Blob([audioBytes],{type:audioType})};}};}
  tx.oncomplete=()=>resolve(result);tx.onerror=()=>reject(tx.error);tx.onabort=()=>reject(tx.error);
 });};
 return {save:(k,v)=>operation('readwrite',k,v),load:k=>operation('readonly',k),remove:k=>operation('readwrite',k),sweep:async(now=Date.now())=>sweepDB(await ready,now)};
}

export function createSpokenAnswerJournal(store){
 let owner='',epoch=0;const values=new Map(),pending=new Map(),deadlines=new Map();
 const key=(id,scope=owner)=>JSON.stringify(['answer',scope,id]);
 return {identity(next){if(next!==owner){owner=next||'';epoch++;values.clear();pending.clear();deadlines.clear();}},get:id=>values.get(id)||'',has:id=>values.has(id),
  async restore(id){if(!owner||values.has(id)||pending.has(id))return;const version=epoch,scope=owner;pending.set(id,true);try{const saved=await store.load(key(id,scope));if(version!==epoch||values.has(id))return;if(saved?.expiresAt>Date.now()&&typeof saved.text==='string'){values.set(id,saved.text);deadlines.set(id,saved.expiresAt);}}finally{if(version===epoch)pending.delete(id);}},
  async set(id,text){if(!owner)return;values.set(id,text);if(!deadlines.has(id))deadlines.set(id,Date.now()+86400000);await store.save(key(id),{text,expiresAt:deadlines.get(id)});}
 };
}
