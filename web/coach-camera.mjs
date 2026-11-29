// Owner-scoped private draft; storage writes settle before explicit Send.
export function createPhotoDraft(prepare,changed,now=()=>Date.now(),storage=null,restored=()=>{}){
 let owner=null,epoch=0,value=null,question=null,pending=Promise.resolve(),storageError=null;
 const submissions=new WeakMap();
 const key=id=>JSON.stringify(['coach-photo',id]);
 const queue=operation=>{pending=pending.catch(()=>{}).then(operation).then(v=>{storageError=null;return v;},e=>{storageError=e;throw e;});pending.catch(()=>{});return pending;};
 const save=()=>{if(!storage||!owner||!value)return Promise.resolve();const id=owner,record={...value,question,expiresAt:value.expires};return queue(()=>storage.save(key(id),record));};
 const draft={
  get value(){if(value&&now()>=value.expires)draft.clear();return value;},
  async identity(next){if(owner===next)return;const old=owner;owner=next;const version=++epoch;value=null;question=null;changed();if(storage&&old)queue(()=>storage.remove(key(old)));if(!storage||!next)return;const record=await storage.load(key(next));if(version!==epoch||owner!==next)return;if(record&&record.expires>now()&&typeof record.data==='string'){value=record;question=record.question??null;restored(record.text||'');changed();}else if(record)queue(()=>storage.remove(key(next)));},
  clear(){epoch++;const id=owner;value=null;question=null;if(storage&&id)queue(()=>storage.remove(key(id)));changed();},
  async select(file,text=''){if(!owner)return;const version=++epoch,id=owner;const data=await prepare(file);if(version!==epoch)return;value={data,text:typeof text==='function'?text():text,expires:now()+86400000,request_id:crypto.randomUUID()};question=null;changed();const record={...value,question:null,expiresAt:value.expires};if(storage)await queue(async()=>{await storage.remove(key(id));await storage.save(key(id),record);});},
  text(text){if(value){value.text=text;void save();}},
  flush(){return pending.then(()=>{if(storageError)throw storageError;});},
  async dispatch(attachment,send){await draft.flush();if(submissions.get(attachment)!==epoch||draft.value?.request_id!==attachment.request_id)return false;return send();},
  submission(text,locale='en'){if(!draft.value)return null;if(question!==null&&question!==text)throw new Error('Remove or retake the photo before changing a question with an uncertain send.');question=text;value.text=text;value.request??={action:'message',text,turn_id:'',image:value.data,request_id:value.request_id,locale,owner_id:owner};void save();const attachment={...value.request};submissions.set(attachment,epoch);return attachment;}
 };return draft;
}

export async function preparePhoto(file){
 if(!file||file.size>4*1024*1024||!['image/jpeg','image/png'].includes(file.type))throw new Error('Choose a JPEG or PNG photo up to 4 MiB.');
 // Normalize browser pixels before private persistence; the server independently validates and re-encodes.
 // MIME and extension never replace decoded dimension checks.
 let bytes=new Uint8Array(await file.arrayBuffer());
 const view=new DataView(bytes.buffer,bytes.byteOffset,bytes.byteLength);let width=0,height=0;
 if(bytes.length>=24&&view.getUint32(0)===0x89504e47){width=view.getUint32(16);height=view.getUint32(20);}
 else if(bytes.length>4&&view.getUint16(0)===0xffd8){for(let i=2;i+4<bytes.length;){if(bytes[i]!==255)break;const marker=bytes[i+1],n=view.getUint16(i+2);if(n<2||i+2+n>bytes.length)break;if([192,193,194].includes(marker)&&n>=7){height=view.getUint16(i+5);width=view.getUint16(i+7);break;}i+=n+2;}}
 if(!width||!height||width>8192||height>8192||width*height>16000000)throw new Error('Choose a JPEG or PNG photo up to 16 megapixels.');
 if(!globalThis.createImageBitmap||!globalThis.document?.createElement)throw new Error('Photo preparation unavailable in this browser.');
 {
  const bitmap=await createImageBitmap(new Blob([bytes],{type:file.type}),{imageOrientation:'from-image'});
  try {const scale=Math.min(1,1024/Math.max(bitmap.width,bitmap.height));const canvas=document.createElement('canvas');canvas.width=Math.max(1,Math.round(bitmap.width*scale));canvas.height=Math.max(1,Math.round(bitmap.height*scale));const context=canvas.getContext('2d');context.fillStyle='white';context.fillRect(0,0,canvas.width,canvas.height);context.drawImage(bitmap,0,0,canvas.width,canvas.height);const jpeg=await new Promise((resolve,reject)=>canvas.toBlob(b=>b?resolve(b):reject(new Error('Photo preparation failed.')),'image/jpeg',.8));if(jpeg.size>512*1024)throw new Error('Choose a smaller photo.');bytes=new Uint8Array(await jpeg.arrayBuffer());}finally{bitmap.close();}
 }
 let binary='';for(const b of bytes)binary+=String.fromCharCode(b);return btoa(binary);
}
export const photoLabel=(key,locale)=>({camera:{en:'Camera',de:'Kamera',ru:'Камера',es:'Cámara',fr:'Appareil photo'},photo:{en:'Photo',de:'Foto',ru:'Фото',es:'Foto',fr:'Photo'},remove:{en:'Remove photo',de:'Foto entfernen',ru:'Удалить фото',es:'Quitar foto',fr:'Retirer la photo'},retake:{en:'Retake',de:'Neu aufnehmen',ru:'Переснять',es:'Repetir',fr:'Reprendre'}}[key]?.[locale]||key);
