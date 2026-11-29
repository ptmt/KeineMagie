import {createSpokenCapture,spokenDraftStore} from './coach-spoken.mjs';
const words={
 en:['Spoken answer','Record','Stop recording','Cancel recording','Transcribe','Original transcription','Edited preview','Apply to answer draft','Close','Transcription needs configuration. You can type your answer.','Recording · up to 30 seconds','Microphone access was denied. You can type your answer.','Your answer draft already contains text. Copy the preview or keep your draft.','Could not complete this step. Your typed answer is available.','Answer meaning and grammar are checked separately. No pronunciation or CEFR score.'],
 de:['Gesprochene Antwort','Aufnehmen','Aufnahme stoppen','Aufnahme verwerfen','Transkribieren','Originaltranskript','Bearbeitete Vorschau','In Antwortentwurf übernehmen','Schließen','Transkription muss eingerichtet werden. Du kannst deine Antwort schreiben.','Aufnahme · bis zu 30 Sekunden','Mikrofonzugriff abgelehnt. Du kannst deine Antwort schreiben.','Dein Antwortentwurf enthält bereits Text. Kopiere die Vorschau oder behalte deinen Entwurf.','Dieser Schritt ist fehlgeschlagen. Du kannst deine Antwort schreiben.','Bedeutung und Grammatik werden separat geprüft. Keine Aussprache- oder CEFR-Bewertung.'],
 ru:['Устный ответ','Записать','Остановить запись','Удалить запись','Расшифровать','Исходная расшифровка','Редактируемый текст','Вставить в черновик ответа','Закрыть','Для расшифровки нужна настройка. Можно написать ответ.','Запись · до 30 секунд','Доступ к микрофону запрещён. Можно написать ответ.','В черновике уже есть текст. Скопируйте расшифровку или оставьте черновик.','Не удалось выполнить шаг. Можно написать ответ.','Смысл и грамматика проверяются отдельно. Оценки произношения и CEFR нет.'],
 es:['Respuesta oral','Grabar','Detener grabación','Eliminar grabación','Transcribir','Transcripción original','Vista editable','Aplicar al borrador','Cerrar','La transcripción necesita configuración. Puedes escribir.','Grabando · hasta 30 segundos','Micrófono denegado. Puedes escribir.','Ya hay texto en el borrador. Copia la vista editable o conserva el borrador.','No se pudo completar. Puedes escribir.','El sentido y la gramática se comprueban por separado. Sin puntuación de pronunciación ni MCER.'],
 fr:['Réponse orale','Enregistrer','Arrêter','Supprimer l’enregistrement','Transcrire','Transcription originale','Aperçu modifiable','Appliquer au brouillon','Fermer','La transcription doit être configurée. Tu peux écrire.','Enregistrement · 30 secondes maximum','Microphone refusé. Tu peux écrire.','Le brouillon contient déjà du texte. Copie l’aperçu ou garde le brouillon.','Cette étape a échoué. Tu peux écrire.','Le sens et la grammaire sont vérifiés séparément. Aucune note de prononciation ou de CECR.']
};
const spokenPrivacy={
 en:['About transcription','Transcribe sends this recording through the server to OpenAI when configured. This is a paid API service, separate from ChatGPT and Dictation allowances. Private app recordings and previews expire after 24 hours; closed clients delete them on next access. OpenAI retention follows the API project policy.'],
 de:['Über Transkription','Transkribieren sendet diese Aufnahme nach der Einrichtung über den Server an OpenAI. Die kostenpflichtige API ist unabhängig von ChatGPT und dem Diktatbudget. Private Aufnahmen und Vorschauen der App laufen nach 24 Stunden ab; geschlossene Clients löschen sie beim nächsten Zugriff. Für OpenAI gilt die Aufbewahrungsrichtlinie des API-Projekts.'],
 ru:['О расшифровке','После настройки «Расшифровать» отправляет запись через сервер в OpenAI. Это платный API, отдельно от ChatGPT и бюджета диктантов. Приватные записи и расшифровки приложения истекают через 24 часа; закрытые клиенты удаляют их при следующем обращении. Хранение в OpenAI определяется политикой API-проекта.'],
 es:['Sobre la transcripción','Transcribir envía esta grabación a OpenAI a través del servidor tras la configuración. Es una API de pago, separada de ChatGPT y del presupuesto de dictado. Las copias privadas y vistas previas caducan a las 24 horas; los clientes cerrados las eliminan al volver a acceder. OpenAI aplica la política del proyecto API.'],
 fr:['À propos de la transcription','Transcrire envoie cet enregistrement à OpenAI via le serveur après configuration. Cette API payante est distincte de ChatGPT et du budget de dictée. Les copies privées et aperçus expirent après 24 heures ; les clients fermés les suppriment au prochain accès. La conservation chez OpenAI dépend de la politique du projet API.']
};
export const spokenLabel=locale=>(words[locale]||words.en)[0];
export function spokenTaskContent(turn,doc=globalThis.document){
 const box=doc.createElement('div'),prompt=doc.createElement('p');prompt.textContent=turn.prompt||'';
 if((turn.original_kind||turn.kind)==='context_translation'&&turn.target_text&&turn.prompt?.split(turn.target_text).length===2){const at=turn.prompt.indexOf(turn.target_text),before=doc.createElement('span'),word=doc.createElement('strong'),after=doc.createElement('span');before.textContent=turn.prompt.slice(0,at);word.textContent=turn.target_text;after.textContent=turn.prompt.slice(at+turn.target_text.length);prompt.replaceChildren(before,word,after);}
 box.append(prompt);for(const value of [turn.message,turn.clue&&!turn.message?.includes(turn.clue)?turn.clue:null])if(value){const text=doc.createElement('p');text.textContent=value;box.append(text);}return box;
}
export function mountSpokenAnswer({host,api,document:doc=globalThis.document,locale,onApply,canApply=()=>true,onCreated,unauthorized}){
 const el=(tag,text)=>{const e=doc.createElement(tag);if(text!==undefined)e.textContent=text;return e;};
 let session=null,epoch=0,record=null,config=null,url=null,capture=null,opened=false,dirty=false,expiresAt=0,expiryTimer=null;
 const l=i=>(words[locale()]||words.en)[i];
 const dialog=el('dialog');dialog.className='coach-spoken-dialog';dialog.setAttribute('aria-label',l(0));
 const title=el('h2',l(0)),prompt=el('div'),status=el('p'),actions=el('div'),audio=el('audio'),originalLabel=el('label'),original=el('p'),previewLabel=el('label'),preview=el('textarea'),apply=el('button'),close=el('button');
 audio.controls=true;audio.preload='metadata';preview.rows=3;preview.maxLength=2000;preview.id='coach-spoken-preview';previewLabel.setAttribute('for',preview.id);status.setAttribute('role','status');
 const privacy=el('details'),privacyTitle=el('summary'),privacyText=el('p');privacy.append(privacyTitle,privacyText);const localizePrivacy=()=>{const text=spokenPrivacy[locale()]||spokenPrivacy.en;privacyTitle.textContent=text[0];privacyText.textContent=text[1];};localizePrivacy();
 dialog.append(title,prompt,actions,audio,originalLabel,original,previewLabel,preview,apply,status,el('small',l(14)),privacy,close);host.append(dialog);
 const request=(body,options={})=>api.request('/v1/learning/coach/spoken',{method:'POST',body:{...body,owner_id:session?.user?.id},csrf:session?.csrf_token,...options});
 const revoke=()=>{audio.pause?.();audio.removeAttribute('src');if(url)URL.revokeObjectURL(url);url=null;};
 const error=e=>{status.textContent=l(13);if(e.status===401&&e.code!=='coach_spoken_provider_auth')unauthorized(e);};
 function ensureCapture(){if(capture)return;const store=spokenDraftStore();capture=createSpokenCapture({...store,changed:render,recover:({exercise,signal})=>api.request('/v1/learning/coach/spoken?id='+encodeURIComponent(exercise),{signal}),upload:async(blob,{signal,owner,exercise})=>{const form=new FormData();form.append('request_id',exercise);form.append('owner_id',owner);form.append('audio',blob,'recording');const csrf=session?.csrf_token;try{return await api.request('/v1/learning/coach/spoken',{method:'POST',form,csrf,signal});}catch(e){if(e.status===401&&e.code!=='coach_spoken_provider_auth'&&session?.user?.id===owner&&session?.csrf_token===csrf)unauthorized(e);throw e;}}});}
 function live(){if(expiresAt&&expiresAt<=Date.now()){epoch++;clearTimeout(expiryTimer);expiryTimer=null;expiresAt=0;record=null;dirty=false;preview.value='';original.textContent='';revoke();void capture?.cancel();render();return false;}return true;}
 function armExpiry(){clearTimeout(expiryTimer);const deadline=Math.min(expiresAt||Infinity,capture?.state.expiresAt||Infinity);if(Number.isFinite(deadline)){expiresAt=deadline;expiryTimer=setTimeout(()=>live(),Math.max(0,deadline-Date.now()));}}
 function render(){if(!opened||!live())return;armExpiry();const s=capture?.state;actions.replaceChildren();localizePrivacy();title.textContent=l(0);close.textContent=l(8);apply.textContent=l(7);originalLabel.textContent=l(5);previewLabel.textContent=l(6);
  const action=(label,fn,disabled=false)=>{const b=el('button',label);b.type='button';b.disabled=disabled;b.onclick=fn;actions.append(b);};
  if(s?.phase==='recording')action(l(2),()=>void capture.stop());else if(!s?.audio)action(l(1),()=>void capture.record(),!config||config.configuration_required||record?.state!=='ready'||s?.phase==='permission');
  if(s?.audio){const pending=s.result?.state&&s.result?.state!=='completed';action(pending?({de:'Aktualisieren',ru:'Обновить',es:'Actualizar',fr:'Actualiser'}[locale()]||'Refresh status'):l(4),()=>void (pending?capture.recover():capture.transcribe()),s.phase==='uploading'||s.result?.state==='completed');}
  if(s?.audio||s?.phase==='recording'||s?.phase==='permission'||s?.phase==='uploading')action(l(3),async()=>{const version=epoch;await capture.cancel();if(version!==epoch)return;try{await request({action:'cancel',request_id:record.id});if(version===epoch){finish();return;}}catch(e){if(version===epoch)error(e);}render();});
  if(s?.audio&&!url){url=URL.createObjectURL(s.audio);audio.src=url;}else if(!s?.audio&&url)revoke();audio.hidden=!s?.audio;
  const result=s?.result?.state==='completed'?s.result:record?.state==='completed'?record:null;
  original.hidden=originalLabel.hidden=!result;preview.hidden=previewLabel.hidden=apply.hidden=!result;
  if(result){original.textContent=result.transcript;if(!dirty)preview.value=result.preview;apply.disabled=s?.phase==='uploading';}else{original.textContent='';preview.value='';dirty=false;}
  status.textContent=config?.configuration_required?l(9):s?.error?l(s.error==='permission_denied'?11:13):s?.phase==='recording'?l(10):'';
 }
 preview.oninput=()=>{if(!live())return;dirty=true;const version=epoch;void capture?.editPreview(preview.value).catch(()=>{if(version===epoch)status.textContent=l(13);});};
 apply.type=close.type='button';apply.onclick=async()=>{if(!live()||!record||!opened)return;const version=epoch,text=preview.value;apply.disabled=true;try{
  if(!canApply(record.turn_id)){status.textContent=l(12);return;}
  const saved=await request({action:'draft',request_id:record.id,preview:text,revision:capture?.state.result?.revision??record.revision});if(version!==epoch)return;record=saved;await capture.acknowledge(saved);if(version!==epoch)return;dirty=false;
  if(await onApply(record.turn_id,text)===false){status.textContent=l(12);return;}finish();
 }catch(e){if(version===epoch)error(e);}finally{if(version===epoch)apply.disabled=false;}};
 function finish(){clearTimeout(expiryTimer);expiryTimer=null;expiresAt=0;record=null;original.textContent='';preview.value='';epoch++;opened=false;capture?.close();revoke();dialog.close?.();}
 close.onclick=finish;dialog.addEventListener('cancel',e=>{e.preventDefault();finish();});
 return {identity(next){const previous=session?.user?.id,csrf=session?.csrf_token;session=next;if(previous!==next?.user?.id||csrf!==next?.csrf_token){finish();capture?.identity(null,null);record=null;}},close:finish,
 async open(turn){if(!session?.user?.id||opened)return;const version=++epoch;opened=true;record=null;dirty=false;config=null;prompt.replaceChildren(spokenTaskContent(turn,doc));status.textContent='';dialog.showModal?.();render();
  try{config=await api.request('/v1/learning/coach/spoken');if(version!==epoch)return;
   record=turn.kind==='spoken_answer'?await api.request('/v1/learning/coach/spoken?id='+encodeURIComponent(turn.id)):await request({action:'start',request_id:crypto.randomUUID(),turn_id:turn.id});if(version!==epoch)return;
   expiresAt=Date.parse(record.expires_at);if(!live())return;armExpiry();
   ensureCapture();capture.identity(session.user.id,record.id);await capture.restore();if(version!==epoch)return;await capture.reconcile(record);if(version!==epoch)return;await onCreated();render();
  }catch(e){if(version===epoch)error(e);}
 }
 };
}
