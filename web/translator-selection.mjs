// Local selection UI. Selecting and opening never dispatch a request.
const copy={
 en:['Clarify selection','What would you like to change?','Send','Cancel'],
 de:['Auswahl klären','Was möchtest du ändern?','Senden','Abbrechen'],
 ru:['Уточнить выделенное','Что вы хотите изменить?','Отправить','Отмена'],
 es:['Aclarar selección','¿Qué quieres cambiar?','Enviar','Cancelar'],
 fr:['Préciser la sélection','Que souhaitez-vous modifier ?','Envoyer','Annuler']
};
export function mountSelectionClarification({host,state,locale,output,editor,document=globalThis.document,refresh,statusText=()=>''}) {
 const make=(tag,id)=>{const el=document.createElement(tag);el.id=id;return el;};
 const action=make('button','clarify-selection');action.type='button';action.className='quiet-button';action.hidden=true;
 const panel=make('section','selection-clarification');panel.hidden=true;panel.className='selection-clarification';
 const quote=make('blockquote','selection-quote'),label=make('label','selection-label'),input=make('textarea','selection-question');
 input.rows=2;label.htmlFor=input.id;
 const send=make('button','selection-send'),cancel=make('button','selection-cancel');send.type=cancel.type='button';send.className='small-button';cancel.className='quiet-button';
 const controls=make('div','selection-controls');controls.append(send,cancel);panel.append(quote,label,input,controls);host.prepend(action,panel);
 const status=make('p','selection-status');status.className='followup-status';status.setAttribute('role','status');panel.append(status);
 let capture=null,restore=null,opened=false;
 function localize(){status.textContent=statusText();const l=copy[locale()]||copy.en;action.textContent=l[0];label.textContent=l[1];send.textContent=l[2];cancel.textContent=l[3];send.disabled=!input.value.trim()||[...input.value].length>2000||!!state.current()?.pending||!state.available();}
 function clear(){capture=null;restore=null;opened=false;action.hidden=panel.hidden=true;input.value='';quote.textContent='';}
 function selectionChanged(){
  if(opened||state.current()?.pending)return;
  let range,selection;
  if(editor&&!editor.hidden&&document.activeElement===editor){
   const start=editor.selectionStart,end=editor.selectionEnd;
   selection={field:'translation',start,end};restore=()=>{editor.focus();editor.setSelectionRange(start,end);};
  }else{
   const selected=document.getSelection();
   if(!selected?.rangeCount||selected.isCollapsed)return;
   range=selected.getRangeAt(0);
   if(!output?.contains(range.startContainer)||!output.contains(range.endContainer))return;
   const prefix=document.createRange();prefix.selectNodeContents(output);prefix.setEnd(range.startContainer,range.startOffset);
   const start=prefix.toString().length;
   selection={field:'translation',start,end:start+range.toString().length};
   const saved=range.cloneRange();restore=()=>{const s=document.getSelection();s.removeAllRanges();s.addRange(saved);};
  }
  capture=state.captureSelection(selection);action.hidden=!capture;localize();
 }
 document.addEventListener('selectionchange',selectionChanged);editor?.addEventListener('select',selectionChanged);
 // Retain the selection before pointer focus moves to the action.
 action.addEventListener('pointerdown',event=>event.preventDefault());
 action.onclick=()=>{if(!capture)return;opened=true;panel.hidden=false;action.hidden=true;quote.textContent=capture.selected_text;refresh();localize();input.focus();};
 function dismiss(){const back=restore;clear();refresh();back?.();}
 cancel.onclick=dismiss;
 input.addEventListener('input',localize);
 input.addEventListener('keydown',event=>{event.stopPropagation();if(event.key==='Escape'){event.preventDefault();dismiss();}});
 send.onclick=async()=>{
  if(!capture||send.disabled)return;
  const sent=capture;await state.sendSelection(sent,input.value);
  if(capture!==sent)return;
  if(state.current()?.error!=null){localize();return;}
  clear();if(state.current()&&!state.current().open)state.toggle();refresh();
 };
 localize();return {clear,localize,isOpen:()=>opened};
}
