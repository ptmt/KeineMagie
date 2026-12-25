// Keep session bootstrap independent of the episode reader/module graph.
function episodeLocation(pathname,hash) { return hash ? null : /^\/podcasts\/episodes\/([a-z0-9]+(?:-[a-z0-9]+)*-[a-f0-9]{12})$/.exec(pathname)?.[1] || null; }
async function episodePath(job) { return (await import('./episode.mjs')).episodePath(job); }
import { createProfileSync, readLegacyProfiles } from './profile-sync.mjs';
import { mountTranslatorFollowup } from './translator-followup.mjs';
import { mountCoachActivity } from './coach-activity.mjs';
import { t, interfaceCatalog, getInterfaceLanguage, setInterfaceLanguage, bindInterfaceText, unbindInterfaceText, applyInterfaceLanguage, registerStaticInterface } from './i18n.mjs';
import { artworkSource, artworkImage, createLazySection, summaryAdmissionStopped, translationRecovery, podcastRecovery, copyText, reconcileDOM, latestPodcastEpisodes, createPodcasts, podcastRoute, podcastError, isActive, apiID, createAPI, readiness, inputPayload, swapDraft, validDirection, startProviderConnection, startBrowserPairing, startAppleLogin, promptStore, translationPresets } from './core.mjs';

const $ = id => document.getElementById(id);
const api = createAPI();
registerStaticInterface();
let session = null;
let identityKnown = false;
let config = null;
let record = null;
let history = [];
let busy = false;
let controller = null;
let generation = 0;
let checking = false;
let sessionFlight = null;
let validatedAt = 0;
let sessionError = '';
let providerFlight = null;
let providerError = '';
const sessionFreshness = 60_000;
const sessionTimeout = 8_000;
// Bound the whole read (including response body), even when a transport ignores
// abort. Do not depend on AbortSignal.timeout being available in this browser.
function boundedRead(path, signal, options = {}) {
  const controller = new AbortController();
  return new Promise((resolve, reject) => {
    let timer;
    const cleanup = () => { clearTimeout(timer); signal?.removeEventListener('abort', cancel); };
    const fail = error => { cleanup(); reject(error); controller.abort(); };
    const cancel = () => fail(new DOMException('Read replaced', 'AbortError'));
    signal?.addEventListener('abort', cancel, {once:true});
    if (signal?.aborted) { cancel(); return; }
    timer = setTimeout(() => fail(new DOMException('Read timed out', 'TimeoutError')), sessionTimeout);
    Promise.resolve().then(() => typeof path==='function'?path():api.request(path, {...options,signal:controller.signal, onResponse:({status}) => {
      // Revocation is authoritative at headers; a stalled error body must not
      // downgrade an actual 401 to a recoverable local timeout.
      if (status === 401) { const error = new Error('Authentication required'); error.status = 401; throw error; }
    }})).then(
      value => { cleanup(); resolve(value); }, error => { cleanup(); reject(error); });
  });
}
let sessionController = null;
let bootstrapTimer = null;
let accountRun = 0;
let pairingTimer = null;
let pairingRun = 0;
let appleAttempt = null;
function cancelAppleLogin({leaving = false} = {}) {
  if (!appleAttempt) return;
  clearTimeout(appleAttempt.timer);
  appleAttempt.controller.abort();
  if (appleAttempt.navigating && !leaving) window.stop();
  appleAttempt = null;
}
function clearPairing() { pairingRun++; clearTimeout(pairingTimer); pairingTimer = null; $('browser-pairing').hidden = true; setText('pairing-code', ''); }

let stylesOwner = null;
let profileSync = null, profileTimer = null, selectedProfileID = null, editingProfileRevision = null;
function scheduleProfileSync() {
  clearTimeout(profileTimer);
  const current = profileSync;
  if (!current) return;
  current.sync().catch(() => {}).finally(() => {
    if (current === profileSync) profileTimer = setTimeout(() => { if (!document.hidden) scheduleProfileSync(); }, 30000);
  });
}
function profileChanged() {
  if (!profileSync) return;
  savedPrompts = profileSync.list();
  if (selectedProfileID) { selectedInstructions = savedPrompts.find(v => v.id === selectedProfileID)?.instructions || ''; if (!selectedInstructions) selectedProfileID = null; }
  renderStyles();
}
let savedPrompts = [];
let selectedInstructions = '';
let editingPrompt = null;
let styleSignature = null;
let appliedTranslation = null;
let appliedSource = null;
const editingLabels={en:{edit:'Edit translation',done:'Done',draft:'Current draft only; original kept in history.'},de:{edit:'Übersetzung bearbeiten',done:'Fertig',draft:'Nur aktueller Entwurf; Original bleibt im Verlauf.'},ru:{edit:'Изменить перевод',done:'Готово',draft:'Только текущий черновик; оригинал остаётся в истории.'},es:{edit:'Editar traducción',done:'Listo',draft:'Solo borrador actual; el original sigue en el historial.'},fr:{edit:'Modifier la traduction',done:'Terminé',draft:'Brouillon actuel uniquement ; original conservé dans l’historique.'}};
function currentOutput(){return appliedTranslation ?? record?.translation ?? '';}
function localizeTranslationEditor(){
 const labels=editingLabels[getInterfaceLanguage()]||editingLabels.en;
 $('edit-translation').title=labels.edit;$('edit-translation').setAttribute('aria-label',labels.edit);
 $('finish-translation-edit').textContent=labels.done;
 if(record && appliedTranslation!==null)setText('result-caption',labels.draft);
}
function showTranslationEditor(open){
 $('translation-editor').hidden=!open;$('result').hidden=!!open;
 $('edit-translation').hidden=!!open;$('finish-translation-edit').hidden=!open;
 if(open){$('translation-editor').value=currentOutput();$('translation-editor').lang=record.target_language;$('translation-editor').focus();}
 localizeTranslationEditor();
}
function applyCurrentTranslation(text){
 followup.invalidateSelection();
 appliedTranslation=text;resetCopy();setText('result',text);$('translation-editor').value=text;
 $('copy').disabled=false;localizeTranslationEditor();
}
$('edit-translation').addEventListener('click',()=>{if(record&&canEditDraft())showTranslationEditor(true);});
$('finish-translation-edit').addEventListener('click',()=>showTranslationEditor(false));
$('translation-editor').addEventListener('input',()=>{if(record)applyCurrentTranslation($('translation-editor').value);});
$('translation-editor').addEventListener('keydown',event=>{if((event.metaKey||event.ctrlKey)&&event.key==='Enter'){event.preventDefault();event.stopPropagation();showTranslationEditor(false);}});

const followup = mountTranslatorFollowup({host:$('translation-followup'),api,locale:getInterfaceLanguage,unauthorized:handleUnauthorized,
  currentDraft:()=>record?{current_source:appliedSource ?? record.text,current_translation:currentOutput()}:null,
  composerSource:()=>$('source-text').value,
  saved(item) { history = [item,...history.filter(existing=>existing.id!==item.id)]; renderHistory(); if(record?.id===item.id){record=item;} },
  apply(item,text,source) { if(record?.id!==item.id)return; if(typeof source==='string'){appliedSource=source;$('source-text').value=source;$('source-text').lang=item.source_language;$('language-direction').value=`${item.source_language}-${item.target_language}`;} applyCurrentTranslation(text);showTranslationEditor(false);updateInput(); }
});
function canEditDraft() { return !!session?.user?.id && !busy; }
function legacyStyleStore() {
  // owner ID comes exclusively from the authenticated /v1/web/session response.
  return promptStore(window.localStorage, session.user.id);
}
function styleStore() { if (!profileSync) throw Error('Profile storage unavailable'); return profileSync; }
function closePrompt() {
  $('prompt-dialog').close(); editingPrompt = null;
  $('prompt-name').value = ''; $('prompt-instructions').value = '';
  setText('prompt-error', ''); setText('prompt-count', '0 / 1.000');
}
function renderStyles() {
  const owner = session?.user?.id || null;
  if (owner !== stylesOwner) {
    clearTimeout(profileTimer); profileSync?.stop(); profileSync = null; selectedProfileID = null;
    closePrompt(); selectedInstructions = ''; savedPrompts = []; stylesOwner = owner;
    if (owner) { try {
      const legacy = readLegacyProfiles(window.localStorage, owner);
      profileSync = createProfileSync({storage:window.localStorage, owner, origin:location.origin, legacy:()=>legacy,
        request:(method,body)=>api.request('/v1/translation-profiles',{method,body,csrf:session?.user?.id === owner ? session.csrf_token : '',owner}),
        changed:profileChanged, unauthorized:()=>handleUnauthorized({status:401})});
      savedPrompts = profileSync.list();
      profileSync.ready.then(profileChanged).catch(()=>{}); scheduleProfileSync();
    } catch { savedPrompts = legacyStyleStore().list(); } }
  }
  if ($('profile-sync-status')) $('profile-sync-status').hidden = !profileSync?.issue;
  for (const id of ['profile-conflict-copy','profile-conflict-remote']) if ($(id)) $(id).hidden = profileSync?.issue !== 'conflict';
  const notices = {de:['Stile noch nicht synchronisiert. Erneut versuchen.','Ein Stil wurde auf einem anderen Gerät geändert. Beide behalten oder die Serverversion verwenden.','Beide behalten','Serverversion verwenden'],en:['Styles not synced yet. Retry.','A style changed on another device. Keep both or use the server version.','Keep both','Use server version'],ru:['Стили ещё не синхронизированы. Повторить.','Стиль изменён на другом устройстве. Сохраните оба или используйте версию сервера.','Сохранить оба','Версия сервера'],fr:['Styles non synchronisés. Réessayer.','Un style a changé sur un autre appareil. Garder les deux ou la version du serveur.','Garder les deux','Version du serveur'],es:['Estilos sin sincronizar. Reintentar.','Un estilo cambió en otro dispositivo. Conserva ambos o usa la versión del servidor.','Conservar ambos','Versión del servidor']};
  const notice = notices[getInterfaceLanguage()] || notices.en;
  const privacy = {de:'Stile werden in deinem Konto zwischen App und Web synchronisiert. Offline-Änderungen warten auf eine Verbindung. Keine Geheimnisse eingeben.',en:'Styles sync through your account between app and web. Offline changes wait for a connection. Do not enter secrets.',ru:'Стили синхронизируются через аккаунт между приложением и сайтом. Изменения без сети отправятся после подключения. Не вводите секретные данные.',es:'Los estilos se sincronizan entre la app y la web mediante tu cuenta. Los cambios sin conexión esperan. No introduzcas secretos.',fr:'Les styles se synchronisent entre l’app et le web via votre compte. Les changements hors ligne attendent une connexion. Ne saisissez pas de secrets.'};
  unbindInterfaceText($('prompt-privacy')); $('prompt-privacy').textContent = privacy[getInterfaceLanguage()] || privacy.en;
  const profileLimits = {"en": "50 synced styles maximum. Delete a synced style to make room. Pending styles stay on this device.", "de": "Maximal 50 synchronisierte Stile. Lösche einen, um Platz zu schaffen. Ausstehende Stile bleiben auf diesem Gerät.", "ru": "Можно синхронизировать до 50 стилей. Удалите один, чтобы освободить место. Ожидающие стили остаются на устройстве.", "es": "Máximo 50 estilos sincronizados. Elimina uno para dejar espacio. Los pendientes permanecen en este dispositivo.", "fr": "50 styles synchronisés maximum. Supprimez-en un pour libérer de la place. Les styles en attente restent sur cet appareil."};
  if ($('profile-sync-status')) $('profile-sync-status').textContent = profileSync?.issue === 'limit' ? profileLimits[getInterfaceLanguage()] || profileLimits.en : notice[profileSync?.issue === 'conflict' ? 1 : 0];
  if ($('profile-conflict-copy')) $('profile-conflict-copy').textContent = notice[2];
  if ($('profile-conflict-remote')) $('profile-conflict-remote').textContent = notice[3];
  $('style-controls').hidden = false;
  const choices = [{name:'Standard', instructions:''}, ...translationPresets, ...savedPrompts];
  if (selectedInstructions && !choices.some(item => item.instructions === selectedInstructions)) choices.push({name:'Aus Verlauf', instructions:selectedInstructions});
  const signature=JSON.stringify([owner,savedPrompts,selectedProfileID,selectedInstructions,canEditDraft(),getInterfaceLanguage()]);
  if(signature===styleSignature)return;
  styleSignature=signature;
  $('style-chips').replaceChildren();
  for (const item of choices) {
    const button = document.createElement('button'); button.type = 'button'; button.className = 'style-chip';
    button.textContent = item.id === 'friendly' || item.id === 'formal' || !item.instructions || item.name === 'Aus Verlauf' && !item.id ? t(item.name) : item.name; button.disabled = !canEditDraft();
    button.setAttribute('aria-pressed', String(selectedProfileID ? selectedProfileID === item.id : selectedInstructions === item.instructions && !savedPrompts.includes(item)));
    button.addEventListener('click', () => { if (!canEditDraft() || owner !== session?.user?.id) return; selectedProfileID = savedPrompts.some(v=>v.id===item.id) ? item.id : null; selectedInstructions = item.instructions; renderStyles(); });
    $('style-chips').append(button);
  }
  $('add-prompt').disabled = !canEditDraft();
  $('edit-prompt').hidden = !savedPrompts.some(item => item.id === selectedProfileID);
  $('edit-prompt').disabled = !canEditDraft();
}
function openPrompt(item = null) {
  if (!canEditDraft()) return;
  editingPrompt = item?.id || null;
  editingProfileRevision = profileSync?.revision(editingPrompt) ?? 0;
  $('prompt-name').value = item?.name || '';
  $('prompt-instructions').value = item?.instructions || '';
  $('delete-prompt').hidden = !item;
  setText('prompt-error', ''); updatePromptCount();
  $('prompt-dialog').showModal(); $('prompt-name').focus();
}
function updatePromptCount() {
  const count = [...$('prompt-instructions').value].length;
  setText('prompt-count', `${count.toLocaleString(getInterfaceLanguage())} / ${(1000).toLocaleString(getInterfaceLanguage())}`);
  $('save-prompt').disabled = !canEditDraft() || !count || count > 1000 || !$('prompt-name').value.trim() || [...$('prompt-name').value].length > 60;
}
$('add-prompt').addEventListener('click', () => openPrompt());
$('edit-prompt').addEventListener('click', () => openPrompt(savedPrompts.find(item => item.id === selectedProfileID)));
$('close-prompt').addEventListener('click', closePrompt);
$('prompt-dialog').addEventListener('cancel', closePrompt);
$('prompt-name').addEventListener('input', updatePromptCount);
$('prompt-instructions').addEventListener('input', updatePromptCount);
$('prompt-form').addEventListener('submit', event => {
  event.preventDefault(); if (!canEditDraft() || !$('prompt-dialog').open) return;
  try {
    const item = styleStore().save({id:editingPrompt || crypto.randomUUID().toUpperCase(), name:$('prompt-name').value, instructions:$('prompt-instructions').value},editingProfileRevision);
    selectedProfileID = item.id;
    savedPrompts = styleStore().list(); selectedInstructions = item.instructions;
    closePrompt(); renderStyles(); scheduleProfileSync();
  } catch { setText('prompt-error', 'Speichern nicht möglich. Name (1–60 Zeichen), Anweisungen (1–1.000 Zeichen) und Browser-Speicher prüfen. Maximal 50 eigene Stile.'); }
});
$('delete-prompt').addEventListener('click', () => {
  if (!canEditDraft() || !$('prompt-dialog').open || !editingPrompt) return;
  try { styleStore().remove(editingPrompt,editingProfileRevision); savedPrompts = styleStore().list(); selectedInstructions = ''; selectedProfileID = null; closePrompt(); renderStyles(); scheduleProfileSync(); }
  catch { setText('prompt-error', 'Löschen nicht möglich. Bitte den Browser-Speicher prüfen.'); }
});

// Fetch the month only when the user expands Activity on the profile screen.
const profileActivityHost=$('profile-activity');
const profileActivityDisclosure=$('profile-activity-disclosure');
let profileActivity=null;
function renderProfileActivity(){
 if(profileActivityDisclosure?.open&&activeSection==='profile'&&session?.user?.id){
  profileActivity??=mountCoachActivity({host:profileActivityHost,api,locale:getInterfaceLanguage,document,mode:'month',active:()=>!document.hidden&&activeSection==='profile'&&profileActivityDisclosure.open});
  profileActivity.sync(session.user.id);
 }
}
profileActivityDisclosure?.addEventListener('toggle',()=>{if(profileActivityDisclosure.open)renderProfileActivity();else profileActivity?.dismiss();});
// Learning settings use the existing owner-scoped server profile, never browser storage.
$('profile-sync-status')?.addEventListener('click', scheduleProfileSync);
$('profile-conflict-copy')?.addEventListener('click',()=>profileSync?.resolveConflict(true));
$('profile-conflict-remote')?.addEventListener('click',()=>profileSync?.resolveConflict(false));
let profileEpoch=0, profileOwner=null, profileLanguage='de', profileValue=null, profileLoading=false,profileFailed=false;
function resetLearningProfile(){profileActivity?.clear();if(profileActivityDisclosure)profileActivityDisclosure.open=false;profileEpoch++;profileOwner=null;profileValue=null;profileLoading=false;profileFailed=false;$('learning-profile').hidden=true;$('profile-cefr').value='unknown';$('profile-cefr').disabled=true;$('profile-history').replaceChildren();setText('profile-error','');}
function renderLearningProfile(){
 renderProfileActivity();
 $('learning-profile').hidden=!session?.user?.id;
 $('profile-language').value=profileLanguage;
 $('profile-language').disabled=profileLoading;
 $('profile-cefr').disabled=profileLoading||!profileValue;
 $('profile-cefr').value=profileValue?.cefr ?? 'unknown';
 $('profile-history-empty').hidden=profileLoading||profileFailed||!profileValue||!!profileValue.self_assessments?.length;
 $('profile-retry').hidden=profileLoading||!profileFailed;
 $('profile-history').replaceChildren();
 for(const entry of profileValue?.self_assessments||[]){const li=document.createElement('li'),date=new Date(entry.assessed_at),time=document.createElement('time');time.dateTime=entry.assessed_at;time.textContent=Number.isNaN(date.valueOf())?'':date.toLocaleString(getInterfaceLanguage(),{dateStyle:'medium',timeStyle:'short'});li.append(document.createTextNode((entry.cefr==='unknown'?t('Unbekannt'):entry.cefr)+' · '),time);$('profile-history').append(li);}
}
async function loadLearningProfile({cefr,focus=false}={}){
 if(!session?.user?.id)return;
 const focusOrigin=document.activeElement;
 const epoch=++profileEpoch,owner=session.user.id,language=profileLanguage;profileOwner=owner;profileLoading=true;profileFailed=false;setText('profile-error','Profil wird geladen …');renderLearningProfile();
 const valid=()=>epoch===profileEpoch&&session?.user?.id===owner&&profileLanguage===language;
 try{
  if(cefr!==undefined)await api.request(`/v1/learning/profiles/${language}`,{method:'PUT',csrf:session.csrf_token,body:{cefr}});
  if(!valid())return;
  const value=await api.request(`/v1/learning/profiles/${language}`);
  if(!valid())return;
  if(!['unknown','A1','A2','B1','B2','C1','C2'].includes(value.cefr))throw new Error('Invalid profile');
  profileValue=value;profileOwner=owner;setText('profile-error','');
  if(cefr!==undefined)window.dispatchEvent(new CustomEvent('learning-profile-changed',{detail:{language}}));
 }catch(error){if(valid()){if(error.status===401)handleUnauthorized(error);else {profileFailed=true;setText('profile-error','Profil konnte nicht gespeichert oder geladen werden.');}}}
 finally{if(valid()){profileLoading=false;renderLearningProfile();if(focus&&activeSection==='profile'&&document.activeElement===focusOrigin)$('profile-cefr').focus({preventScroll:true});}}
}
function openLearningProfile(language) {
  if (!session?.user?.id) { $('account-dialog').showModal(); return; }
  if (activeSection === 'profile') return;
  if (language && language !== profileLanguage) {
    profileLanguage = language === 'ru' ? 'ru' : 'de';
    profileValue = null;
  }
  window.history.pushState({profileReturn:true}, '', '#profile');
  renderRoute(true, !!language);
  window.scrollTo({top:0, left:0, behavior:'instant'});
}
function leaveProfile() {
  if (window.history.state?.profileReturn) { window.history.back(); return; }
  // Direct profile links have no known in-app history entry.
  window.history.replaceState(null, '', '#translator');
  routeNavigation();
}
$('profile-back').addEventListener('click', leaveProfile);
$('profile-signin').addEventListener('click', () => $('account-dialog').showModal());
$('profile-language').addEventListener('change',()=>{profileLanguage=$('profile-language').value;profileValue=null;void loadLearningProfile();});
$('profile-cefr').addEventListener('change',()=>void loadLearningProfile({cefr:$('profile-cefr').value}));
$('profile-retry').addEventListener('click',()=>void loadLearningProfile());
const podcasts = mountPodcasts({api, account:openLearningProfile, unauthorized:handleUnauthorized});
function lazySection(id, load) {
  const host = $(id);
  let retry = null;
  const section = createLazySection({load, visible:()=>!host.hidden,
    loading(value) { host.setAttribute('aria-busy', String(value)); if (value) { retry?.remove(); retry = null; } },
    failed() {
      retry = document.createElement('button'); retry.type = 'button'; retry.className = 'small-button';
      bindInterfaceText(retry, 'Erneut versuchen'); retry.onclick = () => section.route(); host.append(retry);
    }
  });
  return section;
}
const coach = lazySection('coach', () => boundedRead(()=>import('./coach.mjs')).then(({mountCoach}) =>
  () => {const view=mountCoach({host:$('coach'),api,locale:getInterfaceLanguage,unauthorized:handleUnauthorized,account:openLearningProfile});bindInterfaceText($('coach').querySelector('h1'),'Coach');return view;}));
const dictation = lazySection('dictation', () => import('./dictation.mjs').then(({mountDictation}) =>
  () => mountDictation({host:$('dictation'),api,locale:getInterfaceLanguage,unauthorized:handleUnauthorized})));
const sectionLinks = [...document.querySelectorAll('.section-nav a')];
let activeSection = 'translator';
function renderRoute(focus = false, focusLevel = false) {
  // Legacy reader fragments belong to the episode, not the application router.
  const legacy=/^#(?:episode-)?(summary|vocabulary|words|recommendations|transcript)$/.exec(location.hash);
  if(legacy&&episodeLocation(location.pathname,'')){
    const url=new URL(location.href);url.searchParams.set('section',legacy[1]==='words'?'vocabulary':legacy[1]);url.hash='';
    window.history.replaceState(window.history.state,'',url.pathname+url.search);
  }
  // Keep the existing DOM and all requests alive when changing sections.
  // #main belongs to the skip link, not the section router.
  if (location.hash === '#main') return;
  const effectiveHash = episodeLocation(location.pathname, location.hash) ? '#podcasts' : location.hash;
  const selected = sectionLinks.find(link => link.hash === effectiveHash || (link.hash === '#podcasts' && effectiveHash.startsWith('#podcasts/'))) || sectionLinks[0];
  const showProfile = effectiveHash === '#profile';
  const next = showProfile ? 'profile' : selected.hash.slice(1);
  const changed = next !== activeSection;
  if (changed && activeSection === 'profile') {
    profileActivity?.clear();
    profileActivityDisclosure.open = false;
    accountRun++;
    clearBootstrap();
    setText('settings-error', '');
  }
  $('profile').hidden = !showProfile;
  if (showProfile) $('account').setAttribute('aria-current', 'page');
  else $('account').removeAttribute('aria-current');
  if (document.documentElement) document.documentElement.dataset.route = next;
  for (const link of sectionLinks) {
    $(link.hash.slice(1)).hidden = showProfile || link !== selected;
    if (!showProfile && link === selected) link.setAttribute('aria-current', 'page');
    else link.removeAttribute('aria-current');
  }
  document.title = `Keine Magie · ${showProfile ? t('Profil') : selected.textContent}`;
  if (focus && $('account-dialog').open) {
    // Native fragment navigation may move focus outside an open modal.
    if (!$('account-dialog').contains(document.activeElement)) $('close-account').focus({ preventScroll: true });
  } else if (focus && changed) $(next).focus({ preventScroll: true });
  activeSection = next;
  coach.route();dictation.route();focusCoachTranslation();
  if (showProfile && session?.user?.id && (changed || profileOwner !== session.user.id)) {
    void loadLearningProfile({focus:focusLevel});
  }
  if (session?.user?.id && !session.provider && (next === 'translator' || (showProfile && changed))) void loadProvider();
  if (!checking || session?.user?.id) podcasts.route(location.hash);
  else podcasts.pause();
}
// Section links are routes, not in-document anchors. pushState preserves
// Back/Forward URLs without the browser scrolling to a newly revealed section.
for (const link of [...sectionLinks, document.querySelector('.wordmark')]) {
  link.addEventListener('click', event => {
    if (event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    if (location.hash !== link.hash) window.history.pushState(null, '', link.hash);
    renderRoute(true);
    window.scrollTo({top:0, left:0, behavior:'instant'});
  });
}
function routeNavigation() {
  renderRoute(true);
  // Reader/skip-link fragments retain their own scrolling semantics.
  if (location.hash === '#profile' || sectionLinks.some(link => link.hash === location.hash)) window.scrollTo({top:0, left:0, behavior:'instant'});
}
window.addEventListener('hashchange', routeNavigation);
window.addEventListener('popstate', routeNavigation);
renderRoute();


function setText(id, text) { if (!['result','pairing-code'].includes(id) && Object.hasOwn(interfaceCatalog.de,text)) bindInterfaceText($(id),text); else {unbindInterfaceText($(id));$(id).textContent = text;} }
function status(message, error = false) {
  setText('translation-status', message);
  $('translation-status').classList.toggle('error-state', error);
}
let copyTimer = null;
function resetCopy() { clearTimeout(copyTimer); copyTimer = null; setText('copy', 'Kopieren'); }
function resetResult() {
  $('translation-recover').hidden = true;
  followup.select(null); appliedTranslation=null;appliedSource=null;showTranslationEditor(false);$('edit-translation').disabled=true;
  resetCopy();
  record = null;
  $('translation-editor').value='';
  $('result').replaceChildren();
  setText('result-caption', '');
  $('copy').disabled = true;
}
function clearPrivateData(purgeProfiles = true, keepSessionRead = false) {
  if (!keepSessionRead) { sessionController?.abort(); sessionController = null; sessionFlight = null; checking = false; }
  if (purgeProfiles) { try { profileSync?.purge(); } catch { profileSync?.stop(); } }
  identityKnown = true; // Explicit logout/revocation, not a speculative guest.
  coach.identity(null);
  dictation.identity(null);
  cancelAppleLogin();
  resetLearningProfile();
  generation++;
  validatedAt = 0; providerFlight = null; providerError = '';
  accountRun++;
  clearPairing();
  controller?.abort();
  controller = null; busy = false;
  clearBootstrap();
  session = null; podcasts.identity(null, {checking,config,error:sessionError}); history = []; renderStyles();
  resetResult();
  $('source-text').value = '';
  $('history-list').replaceChildren();
  setText('history-status', 'Melde dich an, um deinen persönlichen Verlauf zu laden.');
}
function clearBootstrap() {
  clearTimeout(bootstrapTimer);
  bootstrapTimer = null;
  $('bootstrap-code').value = '';
  $('provider-bootstrap').hidden = true;
}
function updateInput() {
  followup.identity(session, !busy && !!session?.user?.id && !!session?.csrf_token);
  renderStyles();
  localizeTranslationEditor();$('edit-translation').disabled=!record||!canEditDraft();
  const count = [...$('source-text').value].length;
  setText('input-count', `${count.toLocaleString(getInterfaceLanguage())} / ${(8000).toLocaleString(getInterfaceLanguage())}`);
  $('input-count').classList.toggle('error-state', count > 8000);
  $('translate').disabled = busy || !session?.user?.id || !session?.csrf_token || !count || count > 8000;
  const locked = !canEditDraft();
  $('clear').disabled = locked || count === 0;
  $('swap').disabled = locked;
  $('language-direction').disabled = locked;
  $('source-text').disabled = locked;
  $('source-text').readOnly = locked;
  $('prompt-name').disabled = locked;
  $('prompt-instructions').disabled = locked;
  $('delete-prompt').disabled = locked;
  updatePromptCount();
  $('cancel').hidden = !busy;
  $('translation-form').setAttribute('aria-busy', String(busy));
  $('translation-form').classList.toggle('translation-pending', busy);
  $('result').setAttribute('aria-busy', String(busy));
  // A still-open pre-feedback shell has neither optional presentation node.
  // Keep identity and unrelated tabs usable across that module update.
  if ($('result-skeleton')) $('result-skeleton').hidden = !busy || !!currentOutput();
  $('copy').disabled = busy || !currentOutput();
  $('translate').dataset.pendingLabel = t('Wird übersetzt …');
  if ($('translate-label')) setText('translate-label', busy ? 'Wird übersetzt …' : 'Übersetzen');
}
function renderConnection() {
  document.documentElement?.toggleAttribute?.('data-checking', !identityKnown && !sessionError);
  coach.identity(session, {checking: !identityKnown && !sessionError});
  dictation.identity(session);
  podcasts.identity(session, {checking,config,error:sessionError});
  const signedIn = !!session?.user?.id;
  $('header-account').dataset.identityKnown = String(identityKnown || !!sessionError);
  const applePending = !!appleAttempt;
  document.querySelectorAll('.header-language, .account-language').forEach(control => { control.hidden = !signedIn; });
  const phase = readiness(session);
  const modelUnavailable = phase === 'model-unavailable';
  const catalogWarning = 'Dein ChatGPT-Konto ist verbunden, aber der Modellkatalog ist gerade nicht verfügbar. Bitte die Verbindung erneut prüfen. Eine neue Verbindung ist dafür nicht erforderlich.';
  $('account-indicator').classList.toggle('connected', signedIn);
  $('account-indicator').hidden = !signedIn;
  const invite = $('editor-sign-in');
  if (invite) invite.hidden = signedIn || !identityKnown || !!sessionError;
  if(profileOwner&&profileOwner!==session?.user?.id)resetLearningProfile();
  $('learning-profile').hidden=!signedIn;
  setText('account-label', signedIn ? 'Profil' : identityKnown ? 'Anmelden' : 'Konto öffnen');
  setText('account-title', 'Anmelden');
  if (signedIn) {
    $('account').removeAttribute('aria-haspopup');
    if ($('account-dialog').open) $('account-dialog').close();
  } else $('account').setAttribute('aria-haspopup', 'dialog');
  $('profile-session').hidden = signedIn || (!checking && !sessionError);
  setText('profile-session', sessionError || 'Sitzung wird geprüft …');
  $('profile-signin').hidden = signedIn || checking;
  const canSignIn = config?.apple_available === true || config?.pairing_available === true;
  $('sign-in-options').hidden = signedIn || !canSignIn;
  $('signed-in-account').hidden = !signedIn;
  $('provider-section').hidden = !signedIn;
  $('retry-session').hidden = !signedIn;
  $('apple-login').hidden = signedIn || config?.apple_available !== true;
  $('apple-login').disabled = applePending || checking || config?.apple_available !== true;
  $('apple-login').setAttribute('aria-busy', String(applePending));
  $('apple-login-progress').hidden = !applePending;
  setText('apple-login-progress-label', 'Apple-Anmeldung wird geöffnet …');
  $('pair-browser').hidden = signedIn || config?.pairing_available !== true;
  $('pair-browser').disabled = applePending || checking || config?.pairing_available !== true;
  $('logout').hidden = !signedIn;
  $('provider-connect').hidden = session?.provider?.connected === true;
  $('provider-status').classList.toggle('connected', phase === 'ready' && !providerError && !providerFlight);
  $('provider-connect').disabled = checking || !!providerFlight || !!providerError || !signedIn || !session?.provider || config?.chatgpt_connect_available !== true || session?.provider?.connected === true;
  $('refresh-history').disabled = checking || !signedIn;
  setText('apple-status', signedIn ? 'Mit Apple angemeldet' : '');
  setText('provider-status', signedIn ? (providerError ? 'Verbindung konnte nicht geprüft werden' : providerFlight || !session.provider ? 'Verbindung wird geprüft …' : modelUnavailable ? 'Verbunden · Modell nicht verfügbar' : session?.provider?.connected === true ? 'Verbunden' : 'Nicht verbunden') : '');
  if (!signedIn || session?.provider?.connected === true) clearBootstrap();
  setText('provider-detail', !signedIn ? '' : providerError ? providerError : !session.provider ? 'Der Status deines persönlichen ChatGPT-Kontos wird geladen.' : modelUnavailable ? catalogWarning : session?.provider?.connected === true ? 'Dein persönliches ChatGPT-Konto ist verbunden.' : config?.chatgpt_connect_available === true ? 'Verbinde dein eigenes ChatGPT-Konto für Übersetzungen.' : 'Die persönliche ChatGPT-Verbindung ist hier noch nicht verfügbar.');
  const showNotice = !signedIn && (!!sessionError || !canSignIn);
  $('connection-notice').hidden = !showNotice;
  $('connection-action').hidden = !showNotice || checking;
  $('translation-form').classList.toggle('sign-in-required', !signedIn);
  setText('connection-detail', modelUnavailable ? catalogWarning : '');
  if (sessionError) setText('connection-title', sessionError);
  else if (checking) setText('connection-title', 'Sitzung wird geprüft …');
  else if (providerError) setText('connection-title', providerError);
  else if (providerFlight || phase === 'provider-loading') setText('connection-title', 'ChatGPT-Verbindung wird geprüft …');
  else if (phase === 'ready') setText('connection-title', 'Bereit zum Übersetzen');
  else if (modelUnavailable) setText('connection-title', 'ChatGPT verbunden · Modell nicht verfügbar.');
  else if (signedIn) setText('connection-title', 'ChatGPT im Konto verbinden.');
  else if (!config) setText('connection-title', 'Anmeldung nicht erreichbar.');
  else if (!canSignIn) setText('connection-title', 'Anmeldung noch nicht verfügbar.');
  else setText('connection-title', 'Melde dich an, um zu übersetzen.');
  updateInput();
}
function errorMessage(error) {
  if (error.status === 401) return 'Deine Sitzung ist abgelaufen. Bitte erneut anmelden.';
  if (error.status === 403) return 'Diese Anfrage wurde nicht autorisiert. Bitte die Sitzung erneut prüfen.';
  if (error.status === 429) return 'Zu viele Anfragen. Warte bitte einen Moment und versuche es erneut.';
  if (error.code === 'provider_not_connected') return 'ChatGPT ist nicht verbunden. Bitte dein Konto prüfen.';
  if (error.status === 502 || error.status === 503) return 'Der Übersetzungsdienst ist gerade nicht verfügbar. Es wurde kein Ergebnis übernommen.';
  return 'Keine Verbindung zum Server oder ungültige Antwort. Bitte erneut versuchen.';
}
function handleUnauthorized(error) {
  if (error.status !== 401) return;
  clearPrivateData();
  renderConnection();
}
async function loadProvider() {
  if (!session?.user?.id) return;
  if (providerFlight) return providerFlight;
  const run = generation, owner = session.user.id;
  providerError = ''; setText('settings-error', '');
  const task = (async () => {
    try {
      const provider = await boundedRead('/v1/provider');
      if (run !== generation || owner !== session?.user?.id) return;
      if (typeof provider?.connected !== 'boolean' || typeof provider?.status !== 'string') throw new Error('Invalid provider status');
      session.provider = provider;
    } catch (error) {
      if (run !== generation || owner !== session?.user?.id) return;
      handleUnauthorized(error);
      if (session) providerError = 'ChatGPT-Verbindung konnte nicht geprüft werden. Bitte erneut prüfen.';
    } finally {
      if (providerFlight === task) providerFlight = null;
      if (run === generation) renderConnection();
    }
  })();
  providerFlight = task;
  renderConnection();
  return task;
}
function restore({force = true, refreshProvider = false, replace = false} = {}) {
  if (sessionFlight && !replace) return sessionFlight;
  if (replace) { sessionController?.abort(); sessionFlight = null; }
  if (!force && validatedAt && Date.now() - validatedAt < sessionFreshness) { renderRoute(); return Promise.resolve(); }
  const priorUser = session?.user?.id;
  checking = true; sessionError = ''; renderConnection();
  setText('account-error', '');
  setText('settings-error', '');
  const run = generation;
  const readController = new AbortController(); sessionController = readController;
  const task = Promise.resolve().then(async () => {
    try {
      // Configuration and identity are independent; config must never gate private
      // library reads, nor may a late config response revive an invalid identity.
      void boundedRead('/v1/web/config', readController.signal).then(value => {
        if (run === generation && sessionController === readController) { config = value; renderConnection(); }
      }).catch(() => {});
      const newSession = await boundedRead('/v1/web/session', readController.signal).catch(error => { if (error.status === 401) return null; throw error; });
      if (run !== generation || sessionFlight !== task) return;
      if (newSession && (!newSession.user?.id || !newSession.csrf_token)) throw new Error('Invalid session');
      if (priorUser && priorUser !== newSession?.user?.id) clearPrivateData(!newSession, true);
      // Lean identity responses must not erase verified same-owner provider state.
      if (newSession && newSession.user.id === priorUser && !newSession.provider && session?.provider) newSession.provider = session.provider;
      if (newSession?.user?.id) cancelAppleLogin();
      session = newSession;
      identityKnown = true;
      validatedAt = Date.now();
      checking = false; renderConnection();
      // Neither history nor external model discovery is identity validation.
      if (session?.user?.id) { void loadHistory(); if (refreshProvider || (!session.provider && (activeSection === 'translator' || activeSection === 'profile'))) void loadProvider(); }
    } catch (error) {
      if (run !== generation || sessionFlight !== task) return;
      sessionError = 'Sitzung konnte nicht geprüft werden. Bitte erneut versuchen.';
      if (session?.user?.id) setText('settings-error', sessionError);
    } finally {
      if (sessionFlight === task) {
        sessionFlight = null; checking = false; renderConnection(); renderRoute();
      }
    }
  });
  sessionFlight = task;
  // The queued read owns bounded session recovery; optional for cached bootstrap.
  window.keineMagieBootstrap?.handoff?.();
  return task;
}
function renderRecord(item) {
  appliedTranslation=null; appliedSource=null; showTranslationEditor(false);$('translation-editor').value='';followup.select(item);
  resetCopy();
  record = item;
  $('language-direction').value = `${item.source_language}-${item.target_language}`;
  $('source-text').value = item.text;
  selectedInstructions = typeof item.instructions === 'string' ? item.instructions : '';
  selectedProfileID = null;
  $('source-text').lang = item.source_language;
  $('result').lang = item.target_language;
  setText('result', item.translation);
  bindInterfaceText($('result-caption'), '{source} → {target} · Gespeichert', {source:item.source_language,target:item.target_language});
  $('copy').disabled = false;
  updateInput();
}
function validRecord(item) {
  const fields = { idioms: ['expression', 'meaning', 'example'], patterns: ['pattern', 'explanation'], vocabulary: ['word', 'meaning'] };
  return item && typeof item.id === 'string' && typeof item.text === 'string' && typeof item.translation === 'string' && item.translation.trim() && validDirection(item.source_language, item.target_language) && Object.entries(fields).every(([key, required]) => Array.isArray(item[key]) && item[key].every(entry => entry && required.every(field => typeof entry[field] === 'string')));
}
function focusCoachTranslation(){
  if(location.hash!=='#translator'||!location.search||!session?.user?.id)return;
  const id=new URL(location.href).searchParams.get('translation');if(!id)return;
  const row=[...$('history-list').children].find(e=>e.dataset.translationID===id);
  if(row){row.querySelector('button')?.focus({preventScroll:true});row.scrollIntoView?.({block:'center'});}
}
function renderHistory() {
  const owner = session?.user?.id;
  const run = generation;
  $('history-list').replaceChildren();
  setText('history-status', history.length ? 'Gespeicherte Übersetzungen öffnen und weiterlernen.' : 'Noch keine Übersetzungen. Dein erstes Ergebnis wird hier gespeichert.');
  for (const item of history) {
    const li = document.createElement('li');li.dataset.translationID=item.id;
    const button = document.createElement('button'); button.type = 'button';
    const content = document.createElement('span');
    content.className = 'history-text';
    const title = document.createElement('span'); title.className = 'history-source'; title.textContent = item.text; title.lang = item.source_language;
    const translation = document.createElement('strong'); translation.className = 'history-translation'; translation.textContent = item.translation; translation.lang = item.target_language;
    const detail = document.createElement('small');
    const date = new Date(item.created_at);
    detail.dataset.historyDate = item.created_at; detail.dataset.direction = `${item.source_language} → ${item.target_language}`;
    detail.textContent = `${detail.dataset.direction}${Number.isNaN(date.valueOf()) ? '' : ` · ${date.toLocaleString(getInterfaceLanguage(), { dateStyle: 'medium', timeStyle: 'short' })}`}`;
    const arrow = document.createElement('span'); arrow.className = 'history-arrow'; arrow.textContent = '↗'; arrow.setAttribute('aria-hidden', 'true');
    content.append(title, translation, detail); button.append(content, arrow); li.append(button); $('history-list').append(li);
    button.addEventListener('click', () => { if (!canEditDraft() || owner !== session?.user?.id || run !== generation) return; renderRecord(item); status('Gespeicherte Übersetzung geöffnet.'); $('source-text').focus({ preventScroll: false }); });
  }
}
let acceptedRevision = 0;
async function loadHistory() {
  if (!session?.user?.id) return;
  const run = generation, revision = acceptedRevision;
  setText('history-status', 'Verlauf wird geladen …');
  try {
    const value = await api.request('/v1/translations');
    if (run !== generation) return;
    if (!Array.isArray(value.items) || !value.items.every(validRecord)) throw new Error('Invalid history');
    if (revision !== acceptedRevision) return; // A newer POST owns the current list, even after draft edits.
    history = value.items; renderHistory();focusCoachTranslation();
  } catch (error) {
    if (run !== generation) return;
    handleUnauthorized(error);
    setText('history-status', error.status === 401 ? 'Bitte erneut anmelden, um deinen Verlauf zu laden.' : 'Verlauf konnte nicht geladen werden. Bitte erneut versuchen.');
  }
}
function displayAcceptedTranslation() {
  renderRecord(record); renderHistory();
  $('translation-recover').hidden = true; status('Übersetzung gespeichert.');
}
function translationDiagnostic(phase, error, metadata) {
  // Fixed categories only: never log exception messages, records or identity.
  const errorClass = ['TypeError','SyntaxError','RangeError','AbortError'].includes(error?.name) ? error.name : 'Error';
  console.warn('translation-failure', {phase,errorClass,status:metadata.status,requestID:metadata.requestID});
}
$('translation-recover').addEventListener('click', () => {
  if (!session?.user?.id || !record) return;
  try { displayAcceptedTranslation(); }
  catch { status('Gespeichert, aber nicht darstellbar. Öffne das Ergebnis im Verlauf.', true); $('history').scrollIntoView?.({block:'start'}); }
});
async function translate(event) {
  event.preventDefault();
  if (busy || !session?.user?.id || !session?.csrf_token) return;
  let payload;
  const [source, target] = $('language-direction').value.split('-');
  try { payload = inputPayload($('source-text').value, source, selectedInstructions, target); }
  catch { status('Bitte 1 bis 8.000 Zeichen eingeben.', true); return; }
  busy = true; controller = new AbortController();
  const attemptController = controller;
  const run = generation;
  // Keep the previous result readable, but never copy/edit it as the new result.
  showTranslationEditor(false); updateInput(); status('Dein Text wird übersetzt und erklärt …');
  let phase = 'request', metadata = {status:0,requestID:crypto.randomUUID()};
  try {
    const item = await api.request('/v1/translations', { method: 'POST', body: payload, csrf: session.csrf_token, signal: attemptController.signal, onResponse:value => {metadata.status=value.status;} });
    if (run !== generation) return;
    phase = 'validation';
    if (!validRecord(item)) { const error = new Error('Invalid result'); error.code = 'invalid_response'; throw error; }
    // Commit the accepted owner-scoped result before any fallible DOM rendering.
    acceptedRevision++; record = item; history = [item, ...history.filter(existing => existing.id !== item.id)];
    phase = 'render';
    displayAcceptedTranslation();
  } catch (error) {
    if (run !== generation) return;
    translationDiagnostic(phase, error, metadata);
    if (phase === 'render') {
      status('Gespeichert, aber nicht darstellbar. Öffne das Ergebnis im Verlauf.', true);
      $('translation-recover').hidden = false;
    } else {
      handleUnauthorized(error);
      if (error.code === 'provider_not_connected' && session) { session.provider = { connected: false }; renderConnection(); }
      status(error.code === 'invalid_response' ? 'Ungültige Serverantwort. Prüfe den Verlauf, bevor du erneut übersetzt.' : error.name === 'AbortError' ? 'Anfrage abgebrochen. Falls sie bereits abgeschlossen war, prüfe den Verlauf.' : errorMessage(error), error.name !== 'AbortError');
    }
  } finally { if (controller === attemptController) { busy = false; controller = null; updateInput(); } }
}
function changeLanguage(source, target) {
  if (!canEditDraft()) return;
  $('language-direction').value = `${source}-${target}`;
  $('source-text').lang = source;
  $('result').lang = target;
  resetResult(); updateInput(); status('Dein Text wird erst beim Übersetzen gesendet.');
}
$('translation-form').addEventListener('submit', translate);
$('source-text').addEventListener('input', ()=>{followup.invalidateSelection();updateInput();});
$('source-text').addEventListener('keydown', event => { if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') { event.preventDefault(); $('translation-form').requestSubmit(); } });
$('language-direction').addEventListener('change', () => changeLanguage(...$('language-direction').value.split('-')));
$('swap').addEventListener('click', () => { if (!canEditDraft()) return; const [source, target] = $('language-direction').value.split('-'); const swapped = swapDraft(source, $('source-text').value, appliedTranslation ?? record?.translation, target); $('source-text').value = swapped.text; changeLanguage(swapped.source, swapped.target); });
$('clear').addEventListener('click', () => { if (!canEditDraft()) return; $('source-text').value = ''; updateInput(); status('Text geleert.'); $('source-text').focus(); });
$('cancel').addEventListener('click', () => controller?.abort());
$('copy').addEventListener('click', async () => {
  if (!record?.translation || $('copy').disabled) return;
  const item = record, run = generation;
  resetCopy();
  try {
    await copyText(appliedTranslation ?? item.translation);
    if (run !== generation || record !== item) return;
    setText('copy', 'Kopiert'); status('Übersetzung kopiert.');
    copyTimer = setTimeout(resetCopy, 1800);
  } catch { if (run === generation && record === item) status('Kopieren fehlgeschlagen. Bitte erneut versuchen.', true); }
});
$('refresh-history').addEventListener('click', loadHistory);
$('account').addEventListener('click', () => openLearningProfile());
$('editor-sign-in')?.addEventListener('click', () => openLearningProfile());
function openAppleSignIn() {
  $('account-dialog').showModal();
  if (!session?.user?.id && config?.apple_available === true) $('apple-login').click();
}
function resetAccountDialog() { cancelAppleLogin(); clearPairing(); setText('account-error', ''); renderConnection(); }
$('close-account').addEventListener('click', () => { resetAccountDialog(); $('account-dialog').close(); });
$('account-dialog').addEventListener('cancel', resetAccountDialog);
$('account-dialog').addEventListener('close', resetAccountDialog);
async function recheckConnection() { await restore({refreshProvider:true}); await providerFlight; }
$('connection-action').addEventListener('click', recheckConnection);
$('retry-session').addEventListener('click', recheckConnection);
$('pair-browser').addEventListener('click', async () => {
 clearPairing(); const run = pairingRun;
 $('pair-browser').disabled = true;
 try {
  // Refresh bootstrap after expiry; it is never an application session.
  const boot = await api.request('/v1/web/config');
  const pair = await startBrowserPairing(api, boot.csrf_token);
  if (run !== pairingRun || !$('account-dialog').open) return;
  setText('pairing-code', pair.user_code); $('browser-pairing').hidden = false;
  setText('pairing-status', 'Warte auf ausdrückliche Bestätigung in der iOS-App …');
  const until = Date.now() + pair.expires_in * 1000;
  const poll = async () => {
   if (run !== pairingRun) return;
   if (Date.now() >= until) { clearPairing(); setText('account-error', 'Code abgelaufen. Bitte neu beginnen.'); return; }
   try {
    const result = await api.request('/v1/web/pairing/poll', {method:'POST',body:{},csrf:boot.csrf_token});
    if (run !== pairingRun) return;
    if (result.status === 'approved') { clearPairing(); await restore(); return; }
   } catch (error) {
    if (run !== pairingRun) return;
    if (error.status !== 429) { clearPairing(); setText('account-error', 'Verbindung abgelehnt oder abgelaufen. Bitte neu beginnen.'); return; }
   }
   pairingTimer = setTimeout(poll, 3000);
  };
  pairingTimer = setTimeout(poll, 3000);
 } catch (error) { if (run === pairingRun) setText('account-error', errorMessage(error)); }
 finally { renderConnection(); }
});
$('apple-login').addEventListener('click', async () => {
  if (appleAttempt || checking || config?.apple_available !== true || session?.user?.id || !$('account-dialog').open) return;
  const run = generation;
  const attempt = {controller:new AbortController(), timer:null};
  appleAttempt = attempt;
  const active = () => appleAttempt === attempt && run === generation && !session?.user?.id && $('account-dialog').open;
  // Bound both requests AND a stalled/canceled redirect; never retry automatically.
  attempt.timer = setTimeout(() => {
    if (!active()) return;
    cancelAppleLogin();
    setText('account-error', 'Apple-Anmeldung konnte nicht geöffnet werden. Bitte erneut versuchen.');
    renderConnection();
  }, 15_000);
  setText('account-error', '');
  renderConnection();
  clearPairing();
  try {
    const boot = await api.request('/v1/web/config', {signal:attempt.controller.signal});
    if (!active()) return;
    const url = await startAppleLogin(api, boot.csrf_token, attempt.controller.signal);
    if (!active()) return;
    attempt.navigating = true;
    location.assign(url);
    // Keep progress until navigation actually leaves, rather than merely starts.
  } catch (error) {
    if (!active()) return;
    cancelAppleLogin();
    setText('account-error', errorMessage(error));
    renderConnection();
  }
});
$('provider-connect').addEventListener('click', async () => {
  if (!session?.user?.id || checking || providerFlight || providerError || !session.provider || session.provider.connected === true || config?.chatgpt_connect_available !== true) return;
  const run = generation;
  const profileRun = accountRun;
  $('provider-connect').disabled = true;
  setText('settings-error', '');
  try {
    const value = await startProviderConnection(api, session.csrf_token);
    if (run !== generation || profileRun !== accountRun || !session?.user?.id || activeSection !== 'profile') return;
    clearBootstrap();
    $('bootstrap-code').value = value.bootstrap_token;
    $('provider-bootstrap').hidden = false;
    $('bootstrap-expiry').dataset.expires = String(Date.now() + value.expires_in * 1000); renderBootstrapExpiry();
    bootstrapTimer = setTimeout(clearBootstrap, value.expires_in * 1000);
  } catch (error) { if (run !== generation || profileRun !== accountRun) return; handleUnauthorized(error); setText('settings-error', errorMessage(error)); }
  finally { renderConnection(); }
});
$('logout').addEventListener('click', async () => {
  if (!session || checking) return;
  const csrf = session.csrf_token;
  clearPrivateData(); busy = false; renderConnection();
  status('Lokale Inhalte entfernt. Abmeldung wird bestätigt …');
  try {
    await api.request('/v1/web/logout', { method: 'POST', csrf });
    try { await api.request('/v1/web/session'); throw new Error('Session still active'); }
    catch (error) { if (error.status !== 401) throw error; }
    status('Abgemeldet.'); if (activeSection === 'profile') leaveProfile();
  } catch { setText('settings-error', 'Lokale Inhalte entfernt, aber der Server-Widerruf ist nicht bestätigt. Bitte Verbindung erneut prüfen und nochmals abmelden.'); }
});
window.addEventListener('pagehide', () => cancelAppleLogin({leaving:true}));
window.addEventListener('pageshow', event => { cancelAppleLogin(); if (event.persisted) { restore({replace:true}); } else renderConnection(); });
window.addEventListener('online', () => { restore({force:false}); scheduleProfileSync(); });
document.addEventListener('visibilitychange', () => { if (document.hidden) podcasts.pause(); else { restore({force:false}); scheduleProfileSync(); } });
updateInput(); restore();

function renderBootstrapExpiry() { const expires=Number($('bootstrap-expiry').dataset.expires); if(expires)bindInterfaceText($('bootstrap-expiry'),'Gültig bis {time}. Danach „Verbindung erneut prüfen“.',{time:new Date(expires).toLocaleTimeString(getInterfaceLanguage(),{hour:'2-digit',minute:'2-digit'})}); }
document.querySelectorAll('[data-interface-language]').forEach(select=>select.addEventListener('change',()=>{
  if(!setInterfaceLanguage(select.value))return;
  applyInterfaceLanguage(); renderStyles(); updateInput(); renderBootstrapExpiry();
  document.querySelectorAll('[data-history-date]').forEach(el=>{const date=new Date(el.dataset.historyDate);el.textContent=el.dataset.direction+(Number.isNaN(date.valueOf())?'':` · ${date.toLocaleString(getInterfaceLanguage(),{dateStyle:'medium',timeStyle:'short'})}`);});
  followup.localize(); podcasts.localize();coach.localize();dictation.localize();renderLearningProfile();
  document.title=`Keine Magie · ${activeSection === 'profile' ? t('Profil') : document.querySelector('.section-nav [aria-current="page"]').textContent}`;
}));


// Explore surface: a compact cover/title list, then episode rows and a reader.
function mountPodcasts({api, account, unauthorized}) {
  const $ = id => document.getElementById(id);
  let session=null, checking=true, config=null, identityError='', identityFailed=false, ownerRun=0, dialogRun=0;
  const library=createPodcasts({api,changed:render,unauthorized,visible:()=>!document.hidden});
  let episodeView=null, episodeFlight=null, episodeError='', episodeWatch=null;
  function ensureEpisode() {
    if (!episodeFlight) {
      const task=boundedRead(()=>import('./episode-view.mjs')).then(({createEpisodeView})=>{
        episodeView=createEpisodeView({api,unauthorized,openProfile:account,refresh:()=>library.reconcile()});episodeView.identity(session);return episodeView;
      }).catch(error=>{if(episodeFlight===task)episodeFlight=null;throw error;});
      episodeFlight=task;
    }
    return episodeFlight;
  }
  function loadEpisode() {
    const epoch=ownerRun,key=routeKey;
    const task=ensureEpisode();
    if(episodeWatch?.task===task&&episodeWatch.epoch===epoch&&episodeWatch.key===key)return;
    episodeWatch={task,epoch,key};
    void task.then(()=>{if(epoch===ownerRun&&key===routeKey)render();}).catch(error=>{
      if(epoch!==ownerRun||key!==routeKey)return;
      episodeError=podcastError(error);render();
    });
  }
  let renderSignature='', reader=null;
  let resolvedPermalink=null, resolving=null, routeFlight=null, routeKey=null;
  async function openRoute(hash) {
    recoveryDialog?.close();
    episodeView?.routeChanged?.();
    // Keep the mounted reader and its drafts for Back, but stop background work.
    if (hash === '#profile') { routeKey = null; library.pause(); return; }
    const permalink=episodeLocation(location.pathname,hash);
    const key=`${session?.user?.id||''}:${location.pathname}:${hash}`;
    if(routeFlight&&routeKey===key)return routeFlight;
    // SPA canonicalization keeps the same resolved job and module operation.
    if(resolvedPermalink&&permalink===resolvedPermalink.permalink&&library.state.route.kind==='job')return;
    if(routeKey===key&&resolvedPermalink&&library.state.route.kind==='job')return;
    if(routeKey!==key)episodeError='';
    routeKey=key;const epoch=ownerRun;
    const task=(async()=>{
      try {
        if(permalink&&session?.user?.id&&!checking){
          resolving=permalink;resolvedPermalink=null;render();
          // The cookie-backed identity is validated before this private read. Code
          // assets and the episode body are independent; neither gates the other.
          const [job]=await Promise.all([
            boundedRead(`/v1/podcasts/episodes/${permalink}`,undefined,{csrf:session.csrf_token,passageOwner:session.user.id}),ensureEpisode()
          ]);
          if(epoch!==ownerRun||routeKey!==key)return;
          resolvedPermalink={permalink,id:job.id};resolving=null;
          library.state.route={kind:'job',id:job.id};
          library.state.jobs=[job,...library.state.jobs.filter(j=>j.id!==job.id)];
          render();
          void library.activate(podcastRoute('job',job.id),{job});
          if(epoch!==ownerRun||routeKey!==key)return;
          library.state.jobs=[job,...library.state.jobs.filter(j=>j.id!==job.id)];render();
        } else {
          resolvedPermalink=null;await library.activate(permalink?'#podcasts':hash);
          if(epoch!==ownerRun||routeKey!==key)return;
          if(library.state.route.kind==='job'&&session?.user?.id&&!checking){
            const job=await library.detail(library.state.route.id);
            const path=await episodePath(job);
            if(epoch!==ownerRun||routeKey!==key)return;
            resolvedPermalink={permalink:path.split('/').pop(),id:job.id};
            window.history.replaceState(null,'',path+location.search);render();
          }
        }
      } catch(error){if(epoch===ownerRun&&error.name!=='AbortError'){if(error.status===401){unauthorized(error);return;}resolving=null;library.state.error=podcastError(error);render();}}
    })().finally(()=>{if(routeFlight===task)routeFlight=null;});
    routeFlight=task;return task;
  }
  const node=(tag,text,cls)=>{const el=document.createElement(tag); if(text!==undefined)el.textContent=text; if(cls)el.className=cls; return el;};
  function action(label,fn,disabled=false) {
    const button=node('button',t(label),'small-button'); button.type='button'; button.disabled=disabled||checking||!session?.user?.id;
    const run=ownerRun;
    button.onclick=async event=>{if(run!==ownerRun||checking||!session?.user?.id)return;const target=event.currentTarget;target.disabled=true;try{await fn();}catch(error){if(run===ownerRun&&error.name!=='AbortError'){library.state.error=podcastError(error);render();}}finally{if(run===ownerRun)target.disabled=false;}}; return button;
  }
  function link(text,hash) { const a=node('a',text==='← Podcasts'?t(text):text); a.href=hash; return a; }
  function refreshStamp(feed) {
    const date = new Date(feed.refreshed_at);
    return Number.isFinite(date.valueOf()) && date.getUTCFullYear() > 1970 ? t('Aktualisiert {time}', {time: date.toLocaleString(getInterfaceLanguage(), {dateStyle:'short', timeStyle:'short'})}) : '';
  }
  function cover(feed,episode) {
    const box=node('span',undefined,'podcast-cover'); box.setAttribute('aria-hidden','true');
    box.dataset.key=JSON.stringify([feed.id,episode?.id,episode?.artwork_url,feed.artwork_url]);
    box.textContent='♫';
    if(!feed.id)return box;
    const base=artworkSource(feed.id,feed.artwork_url);
    const sources=[...(episode?.artwork_url?[artworkSource(feed.id,episode.artwork_url,episode.id)]:[]),...(feed.artwork_url?[base]:[])];
    if(sources.length){const img=node('img');img.alt='';img.width=64;img.height=64;img.referrerPolicy='no-referrer';artworkImage(img,sources.shift());img.addEventListener('error',()=>{if(feed.artwork_url&&img.getAttribute('src')!==base)img.src=base;else img.remove();});box.append(img);}return box;
  }
  function pausedTranslation(job) {
    if(!['failed','canceled'].includes(job.state)||summaryAdmissionStopped(job))return null;
    const total=job.coverage?.recognized_segments??job.segments?.length;
    const saved=job.coverage?.translated_segments??job.segments?.filter(segment=>segment.translation?.trim()).length;
    if(!job.translation_recovery && !(total>0 && saved<total))return null;
    return {total,saved,left:total-saved};
  }
  function status(job) {
    if(summaryAdmissionStopped(job))return node('div',t('Zusammenfassung gestoppt. Transkript bleibt gespeichert.'),'muted podcast-progress');
    const stopped=['failed','canceled'].includes(job.state);
    const total=job.coverage?.recognized_segments??job.segments?.length;
    const saved=job.coverage?.translated_segments??job.segments?.filter(segment=>segment.translation).length;
    const partial=stopped && saved>0 && saved<total;
    if(pausedTranslation(job))return node('div',t('Übersetzung pausiert'),'muted podcast-progress translation-paused');
    const labels={queued:'In Warteschlange',fetching:'Audio wird geladen',transcribing:'Transkription läuft',translating:'Übersetzung läuft',completed:'Bereit',failed:'Fehlgeschlagen',canceled:'Abgebrochen'};
    const recovery=podcastRecovery(job);
    const p=node('div',t(recovery.uncertain?'Übersetzung angehalten.':recovery.recovering?'Wird erneut versucht …':labels[job.state]||'Unbekannter Status'),'muted podcast-progress');
    if(isActive(job)){ const progress=node('progress');progress.max=100;if(Number.isFinite(job.progress))progress.value=Math.max(0,Math.min(100,job.progress));progress.setAttribute('aria-label',t('Verarbeitungsschritt, kein Audio-Fortschritt'));p.append(progress); }
    if(partial&&!job.error)p.append(node('span',t('Übersetzung teilweise gespeichert.'),'muted'));
    if(job.error && !recovery.recovering){
      p.append(node('span',(partial?t('Übersetzung teilweise gespeichert.')+' ':saved>0&&saved===total?t('Übersetzung gespeichert.')+' ':'')+t(recovery.uncertain?'Ergebnis der letzten Anfrage unklar. Kein erneutes Senden.':job.error_code==='provider_rejected'?'Anbieter hat die Anfrage abgelehnt. Konto im Profil prüfen.':'Die Verarbeitung wurde angehalten.'),'muted'));
      const detail=node('details',undefined,'podcast-error-details');detail.append(node('summary',t('Technische Details')),node('span',job.error));p.append(detail);
    }return p;
  }
  function coverage(job) {
    const c=job?.coverage;if(!c)return null;
    const box=node('small',undefined,'muted podcast-coverage');box.dataset.coverage='';
    if(c.recognized_segments>0)box.append(node('span',t('Übersetzte Passagen {translated} / {total}',{translated:c.translated_segments,total:c.recognized_segments})));
    if(Number.isInteger(c.favorite_passages))box.append(node('span',t('Markierte Passagen: {count}',{count:c.favorite_passages})));
    return box;
  }
  function episodeRow(feed,episode,{overview=false}={}) {
    const s=library.state,job=library.preparation(feed,episode);
    const row=node('li',undefined,'podcast-episode');row.dataset.key=`episode:${feed.id}:${episode.id}`;row.dataset.state=job?.state||'unprepared';
    if(overview){const source=link('',podcastRoute('feed',feed.id));source.className='podcast-episode-feed';source.setAttribute('aria-label',`${feed.title||t('Podcasts')} · ${t('Alle Folgen')}`);source.title=source.getAttribute('aria-label');source.append(cover(feed,episode));row.append(source);}
    const title=node('div'),heading=node('strong',undefined,'podcast-episode-title');
    title.className='podcast-episode-body';
    const episodeTitle=episode.title||t('Folge'),prefix=feed.title?`${feed.title} - `:'';
    heading.append(link(overview&&!episodeTitle.startsWith(prefix)?prefix+episodeTitle:episodeTitle,job?podcastRoute('job',job.id):`${podcastRoute('feed',feed.id)}?episode=${encodeURIComponent(episode.id)}`));title.append(heading);
    const metadata=node('div',undefined,'podcast-episode-meta');
    if(episode.published){const date=new Date(episode.published);if(!Number.isNaN(date.valueOf()))metadata.append(node('small',date.toLocaleDateString(getInterfaceLanguage()),'muted'));}
    // Same scan states as iOS: untouched (accent), studied (dimmed, shared receipt), else live status.
    const studied=job?.state==='completed'&&!!job.coverage?.studied_at;if(studied)row.dataset.studied='';
    if(studied)metadata.append(node('small',t('Transkript gelernt'),'muted podcast-studied'));else if(job)metadata.append(status(job));else metadata.append(node('small',t('Nicht vorbereitet'),'podcast-new'));
    const saved=job&&pausedTranslation(job)?null:coverage(job);if(saved)metadata.append(saved);title.append(metadata);row.append(title);
    const actions=node('div',undefined,'podcast-actions');
    if(job)controls(job,actions);
    else if(!overview)actions.append(action('Vorbereiten',async()=>{const job=await library.prepare(feed.id,episode.id,source);await library.detail(job.id);},!s.worker||s.pending.has(`${session.user.id}:prepare:${feed.id}:${episode.id}`)));
    row.append(actions);return row;
  }
  function overflow(label, buttons, key) {
    const details=node('details',undefined,'podcast-overflow');details.dataset.key=key;
    const summary=node('summary','⋯');summary.setAttribute('aria-label',label);summary.title=label;
    summary.onclick=event=>{document.querySelectorAll('.podcast-overflow[open]').forEach(menu=>{if(menu!==event.currentTarget.parentElement)menu.open=false;});};
    const panel=node('div',undefined,'podcast-overflow-panel');panel.append(...buttons);details.append(summary,panel);return details;
  }
  document.addEventListener('keydown',event=>{if(event.key!=='Escape')return;const menu=document.activeElement?.closest('.podcast-overflow[open]')||document.querySelector('.podcast-overflow[open]');if(menu){menu.open=false;menu.querySelector('summary').focus();event.preventDefault();}});
  document.addEventListener('click',event=>{document.querySelectorAll('.podcast-overflow[open]').forEach(menu=>{if(!menu.contains(event.target))menu.open=false;});});
  let recoveryDialog=null;
  function translationControls(job,container,progress) {
    const run=ownerRun, id=job.id;
    const busy=()=>library.recoveryPending(id)||library.state.pending.has(`${session?.user?.id}:retry:${id}`);
    const details=node('button',t('Details'),'small-button');
    details.type='button';details.dataset.translationAction='details';
    details.setAttribute('aria-haspopup','dialog');
    details.disabled=busy()||checking;
    container.setAttribute('aria-busy',String(busy()));
    details.onclick=event=>{
      const target=event.currentTarget, route=library.state.route, url=location.href, csrf=session?.csrf_token;
      const signature=value=>JSON.stringify([value?.state,value?.updated_at,value?.attempts,value?.translation_pending,value?.translation_recovery,value&&pausedTranslation(value)]);
      const snapshot=signature(job);
      const current=()=>run===ownerRun&&csrf===session?.csrf_token&&!checking&&route===library.state.route&&url===location.href&&
        target.isConnected&&!target.closest('[hidden]')&&!target.disabled&&!busy()&&signature(library.state.jobs.find(j=>j.id===id))===snapshot;
      if(recoveryDialog||!current())return;
      const dialog=node('dialog',undefined,'translation-dialog');
      const title=node('h2',t('Übersetzung pausiert'));title.id='translation-title';
      dialog.setAttribute('aria-labelledby',title.id);
      const body=node('div');body.id='translation-description';dialog.setAttribute('aria-describedby',body.id);
      body.append(node('p',t('Nicht alle Passagen konnten übersetzt werden.')));
      if(Number.isInteger(progress.saved)&&progress.saved>=0&&progress.left>0)
        body.append(node('p',t('Übersetzt und gespeichert: {saved} von {total}. Noch offen: {left}.',progress)));
      const plan=translationRecovery(job), available=csrf&&library.state.worker&&(plan||podcastRecovery(job).canRetry);
      body.append(node('p',t(available?'Nur die fehlenden Passagen werden übersetzt.':'Die Übersetzung kann derzeit nicht fortgesetzt werden.')));
      if(available&&plan?.blocked.length)body.append(node('p',t('Ein weiterer Übersetzungsversuch für dieselben Passagen kann erneut Monatskontingent verbrauchen.')));
      const actions=node('div',undefined,'translation-buttons');
      const cancel=node('button',t('Abbrechen'),'small-button');cancel.type='button';cancel.autofocus=true;
      const resume=node('button',t('Übersetzung fortsetzen'),'primary-button');resume.type='button';
      actions.append(cancel);if(available)actions.append(resume);
      dialog.append(title,body,actions);document.body.append(dialog);
      const close=()=>{
        if(recoveryDialog?.dialog!==dialog)return;
        recoveryDialog=null;dialog.close();dialog.remove();
        if(current())target.focus({preventScroll:true});
      };
      recoveryDialog={dialog,current,close};
      cancel.onclick=close;
      dialog.oncancel=e=>{e.preventDefault();close();};
      dialog.onkeydown=e=>{
        if(e.key!=='Tab')return;
        e.preventDefault();(available&&document.activeElement===cancel?resume:cancel).focus();
      };
      resume.onclick=async()=>{
        if(!available||!dialog.open||resume.disabled||!current()||!library.state.worker)return close();
        resume.disabled=true;close();
        if(!current())return;
        try {
          if(plan)await library.recoverTranslation(job,()=>current());
          else if(podcastRecovery(job).canRetry){
            await library.jobAction(id,'retry');
            if(run===ownerRun&&csrf===session?.csrf_token)await library.detail(id);
          }
        }catch(error){if(run===ownerRun&&error.name!=='AbortError'){library.state.error=podcastError(error);render();}}
      };
      dialog.showModal();
    };
    container.append(details);
  }
  function controls(job,container) {
    const progress=pausedTranslation(job);
    if(progress)translationControls(job,container,progress);
    if(library.recoveryPending(job.id))return;
    if(isActive(job))container.append(action('Abbrechen',async()=>{await library.jobAction(job.id,'cancel');await library.detail(job.id);}));
    if(!progress&&podcastRecovery(job).canRetry){const retry=action(job.coverage?.recognized_segments>0||job.segments?.length?'Übersetzung fortsetzen':'Vorbereitung fortsetzen',async()=>{await library.jobAction(job.id,'retry');await library.detail(job.id);},!library.state.worker);retry.classList.add('podcast-retry');container.append(retry);}
    if(podcastRecovery(job).canDelete){
      const remove=action('Löschen',async()=>{if(!confirm(t('Diese vorbereitete Folge und ihre Transkripte wirklich löschen?')))return;await library.jobAction(job.id,'delete');await library.load();if(library.state.route.kind==='job')location.hash='#podcasts';});remove.classList.add('destructive-action');
      container.append(overflow(t('Folgenaktionen'),[remove],`actions:${job.id}`));
    }
  }
  function render(){
    if(recoveryDialog&&!recoveryDialog.current())recoveryDialog.close();
    const content=$('podcast-content');
    if(library.state.route.kind==='job'){renderBody(content);return;}
    const draft=node('div');renderBody(draft);
    if(draft.dataset.skipped)return;
    draft.id=content.id;reconcileDOM(content,draft);
  }
  function publicEpisodeShell(){
    const template=$('episode-public-shell');
    if(template)return template.content.cloneNode(true);
    // Mixed-version HTML may predate the static template.
    const shell=node('article',undefined,'episode-reader episode-public-shell');shell.setAttribute('aria-busy','true');
    const breadcrumb=node('nav',undefined,'episode-breadcrumb');breadcrumb.append(link('← Podcasts','#podcasts'));
    const header=node('header',undefined,'episode-header');header.append(node('span','♫','episode-cover'),node('div',undefined,'episode-heading episode-shell-line'));
    shell.append(breadcrumb,header,node('div',undefined,'episode-nav'));return shell;
  }
  function renderBody(content) {
    const s=library.state;
    const signature=JSON.stringify([session?.user?.id,checking,identityError,config?.apple_available,s.phase,s.error,s.readWaiting,s.refreshError,s.refreshing,s.worker,s.route,s.feeds,s.jobs,[...s.pending],resolvedPermalink,resolving,getInterfaceLanguage(),!!episodeView,episodeError]);
    if(signature===renderSignature){content.dataset.skipped="true";return;}
    renderSignature=signature;
    const selectedJob=s.route.kind==='job'&&s.jobs.find(j=>j.id===s.route.id&&Array.isArray(j.segments));
    const episodePending=(!!episodeLocation(location.pathname,location.hash)||/^#podcasts\/job\/[A-Za-z0-9_-]+$/.test(location.hash)||s.route.kind==='job')&&!(selectedJob&&episodeView)&&(checking||!!session?.user?.id||identityFailed);
    const keepPublic=episodePending&&!!content.querySelector('.episode-public-shell');
    const keepSkeleton=!selectedJob&&(checking||['idle','loading'].includes(s.phase)||s.readWaiting&&s.phase==='error')&&content.children.length===3&&[...content.children].every(child=>child.classList.contains('podcast-skeleton'));
    const keepReader=!!(selectedJob&&reader?.isConnected&&reader.dataset.job===selectedJob.id);
    if(!keepReader&&!keepSkeleton&&!keepPublic){content.replaceChildren();reader=null;}
    unbindInterfaceText($('podcast-notice'));
    const feedTitle=s.route.kind==='feed'&&s.feeds.find(feed=>feed.id===s.route.id)?.title;
    unbindInterfaceText($('podcasts-title'));$('podcasts-title').textContent=feedTitle||t('Podcasts');
    bindInterfaceText($('podcast-reload'),identityFailed?'Erneut prüfen':'Aktualisieren');
    $('podcast-reload').hidden=s.route.kind==='feed'&&!identityFailed;
    $('podcast-add').disabled=checking||!session?.user?.id;
    $('podcast-reload').disabled=checking||(!identityFailed&&((!session?.user?.id&&!identityError)||s.phase==='loading'||s.readWaiting&&s.phase==='error'||s.refreshing));
    $('podcast-signin').hidden=checking||!!session?.user?.id||config?.apple_available!==true;
    $('podcast-notice').classList.toggle('error-text',!!(identityFailed||(s.error&&!s.readWaiting)||s.refreshError));
    $('podcast-notice').textContent=t(checking?'Sitzung wird geprüft …':identityError||!session?.user?.id?(identityError||'Melde dich an, um deine Podcasts zu öffnen.'):(s.readWaiting?(s.refreshError||'Podcasts werden geladen. Automatischer Leseversuch folgt.'):s.error)||s.refreshError||((s.refreshing||s.feeds.some(f=>f.refreshing))?'Feeds werden aktualisiert …':'')||(!selectedJob&&['idle','loading'].includes(s.phase)?'Podcasts werden geladen …':!s.worker?'Vorbereitung derzeit nicht verfügbar. Abos und Folgen bleiben zugänglich.':''));
    content.setAttribute('aria-busy',String(checking||s.phase==='idle'||s.phase==='loading'||s.readWaiting&&s.phase==='error'||s.refreshing));
    // Identity and library reads share one non-private shell. Never briefly
    // empty the surface between independently completing readiness requests.
    if(episodePending){
      if(!keepPublic)content.append(publicEpisodeShell());
      const failed=identityFailed||!!s.error||!!episodeError||(!checking&&!session?.user?.id);
      content.querySelector('.episode-public-shell').setAttribute('aria-busy',String(!failed));
      content.querySelector('.episode-shell-retry')?.remove();
      if(failed){const retry=node('button',t('Erneut versuchen'),'small-button episode-shell-retry');retry.onclick=()=>{
        if(identityError||!session?.user?.id)return restore();
        if(episodeError||(selectedJob&&!episodeView)){episodeError='';loadEpisode();render();return;}
        return openRoute(location.hash);
      };content.querySelector('.episode-public-shell').append(retry);}
      // Full detail is usable only once its reader can mount. Keep the public
      // shell (including explicit recovery) while that independent asset waits.
      if(selectedJob&&!episodeView&&!episodeError&&!identityFailed&&session?.user?.id)loadEpisode();
      return;
    }
    if(checking||(session?.user?.id&&(['idle','loading'].includes(s.phase)||s.readWaiting&&s.phase==='error')&&!selectedJob)){if(!keepSkeleton)for(let i=0;i<3;i++){const skeleton=node('div',undefined,'podcast-skeleton');skeleton.setAttribute('aria-hidden','true');content.append(skeleton);}return;}
    if(!session?.user?.id)return;
    if(s.phase==='error'&&!selectedJob)return;
    const route=s.route;
    if(episodeLocation(location.pathname,location.hash)&&!resolvedPermalink&&!selectedJob){content.replaceChildren();content.append(node('p',resolving?t('Podcasts werden geladen …'):s.error||t('Vorbereitung nicht gefunden.')));return;}
    if(route.kind==='invalid'){content.append(node('p',t('Ungültiger Podcast-Link.')));content.append(link('← Podcasts','#podcasts'));return;}
    if(route.kind==='feed') {
      content.append(link('← Podcasts','#podcasts'));
      const feed=s.feeds.find(f=>f.id===route.id);if(!feed){content.append(node('p',t('Podcast nicht gefunden.')));return;}
      const header=node('div',undefined,'podcast-feed-heading');
      const bar=node('div',undefined,'podcast-actions podcast-feed-controls');
      const direction=node('select');direction.setAttribute('aria-label',t('Podcast-Sprachrichtung'));for(const [value,label] of [['de','de → ru'],['ru','ru → de']]){const option=node('option',label);option.value=value;direction.append(option);}direction.value=source;direction.disabled=checking;direction.onchange=()=>source=direction.value;
      const directionLabel=node('label',t('Sprachrichtung'),'podcast-direction');directionLabel.append(direction);bar.append(directionLabel);
      const refresh=action('Aktualisieren',async()=>{await library.refreshAll(feed.id);},s.refreshing);
      const remove=action('Abo entfernen',async()=>{if(!confirm(t('„{title}“ wirklich nicht mehr abonnieren? Vorbereitete Folgen werden nicht gelöscht.',{title:feed.title})))return;await library.unsubscribe(feed.id);await library.load();location.hash='#podcasts';});remove.classList.add('destructive-action');
      const menu=overflow(t('Podcast-Aktionen'),[remove],`feed-actions:${feed.id}`);menu.dataset.feedActions='';bar.append(refresh,menu);header.append(cover(feed),bar);content.append(header);
      if(refreshStamp(feed))content.append(node('small',refreshStamp(feed),'muted'));
      if(feed.refresh_error)content.append(node('p',t('Feed konnte nicht aktualisiert werden.'),'error-text'));
      content.append(node('p',t('Vorbereiten startet Transkription und Übersetzung über dein Konto.'),'muted podcast-prepare-help'));
      if(!feed.episodes?.length)content.append(node('p',t('Dieser Feed enthält noch keine verfügbaren Folgen.'),'muted'));
      else if(route.episodeID&&!feed.episodes.some(episode=>episode.id===route.episodeID))content.append(node('p',t('Dieser Podcast ist nicht mehr verfügbar.'),'error-text'));
      const list=node('ul',undefined,'podcast-list');
      for(const episode of feed.episodes||[]) {
        if(route.episodeID&&episode.id!==route.episodeID)continue;
        list.append(episodeRow(feed,episode));
      }content.append(list);
      if(route.episodeID)content.append(link(t('Alle Folgen'),podcastRoute('feed',feed.id)));
      return;
    }
    if(route.kind==='job'){
      const job=s.jobs.find(j=>j.id===route.id);
      if(!job){content.append(node('p',t('Vorbereitung nicht gefunden.')));return;}
      if(!episodeView)return;
      if(!reader){reader=node('article');reader.dataset.job=job.id;content.replaceChildren(reader);}
      episodeView.render(reader,job,{feed:s.feeds.find(f=>f.id===job.feed_id),controls,status});return;
    }
    const list=node('ul',undefined,'podcast-list podcast-library-episodes');
    // Keep three latest per feed, then merge by date; no global truncation.
    // Stable ties/unknown dates retain subscription order and source order.
    const time=episode=>{const value=Date.parse(episode.published);return Number.isFinite(value)?value:-Infinity;};
    const previews=s.feeds.flatMap(feed=>latestPodcastEpisodes(feed).map(episode=>({feed,episode})));
    previews.sort((a,b)=>time(b.episode)-time(a.episode)||0);
    for(const {feed,episode} of previews)list.append(episodeRow(feed,episode,{overview:true}));
    content.append(list);
    const imports=library.directJobs();if(imports.length){content.append(node('h2',t('Einzelne Folgen')));const list=node('ul',undefined,'podcast-list podcast-library-episodes podcast-imports');for(const job of imports){const li=node('li',undefined,'podcast-episode');li.dataset.key=job.id;const title=node('div',undefined,'podcast-episode-body');title.append(link(job.title||sourceName(job),podcastRoute('job',job.id)),status(job));li.append(cover({}),title);if(pausedTranslation(job)){const actions=node('div',undefined,'podcast-actions');controls(job,actions);li.append(actions);}list.append(li);}content.append(list);}
    if(s.feeds.length){
      const footer=node('footer',undefined,'podcast-subscriptions'),feeds=node('ul',undefined,'podcast-list');footer.setAttribute('aria-label',t('Podcasts'));
      for(const feed of s.feeds){
        const item=node('li');item.dataset.key=`subscription:${feed.id}`;
        const a=link('',podcastRoute('feed',feed.id));a.className='podcast-feed';
        const text=node('span');text.append(node('strong',feed.title||'Podcast'));
        if(refreshStamp(feed))text.append(node('small',refreshStamp(feed),'muted'));
        if(feed.refresh_error)text.append(node('small',t('Feed konnte nicht aktualisiert werden.'),'error-text'));
        if(!Array.isArray(feed.episodes))text.append(node('small',t('Folgen werden geladen …'),'muted'));
        else if(!feed.episodes.length)text.append(node('small',t('Dieser Feed enthält noch keine verfügbaren Folgen.'),'muted'));
        a.append(cover(feed),text);item.append(a);feeds.append(item);
      }footer.append(feeds);content.append(footer);
    }
    if(!s.feeds.length&&!imports.length)content.append(node('p',t('Noch keine Podcasts. Füge über + einen Podcast oder eine einzelne Folge hinzu.'),'muted'));
  }
  let source='de';
  function close() {dialogRun++;$('podcast-dialog').close();$('podcast-url').value='';unbindInterfaceText($('podcast-add-error'));$('podcast-add-error').textContent='';$('podcast-submit').disabled=false;}
  $('podcast-add').onclick=()=>{if(checking||!session?.user?.id)return;$('podcast-dialog').showModal();$('podcast-url').focus();};
  $('podcast-close').onclick=close;$('podcast-dialog').addEventListener('cancel',close);
  $('podcast-mode').onchange=()=>{const episode=$('podcast-mode').value==='episode';$('podcast-import-language').hidden=!episode;bindInterfaceText($('podcast-submit'),episode?'Vorbereiten':'Abonnieren');bindInterfaceText($('podcast-add-help'),episode?'Öffentliche Folge mit direktem Audio. Startet Transkription und Übersetzung über dein Konto.':'Ein RSS-/Atom-Feed oder eine öffentliche Podcast-Seite. Ein Abo startet keine KI-Verarbeitung.');};
  $('podcast-form').onsubmit=async event=>{event.preventDefault();if(checking||!session?.user?.id||$('podcast-submit').disabled)return;const run=ownerRun,dialog=dialogRun; $('podcast-submit').disabled=true;try{const episode=$('podcast-mode').value==='episode';const value=await (episode?library.importURL($('podcast-url').value,$('podcast-source').value):library.subscribe($('podcast-url').value));if(run!==ownerRun)return;if(episode)await library.detail(value.id);await library.load();if(run!==ownerRun||dialog!==dialogRun)return;close();location.hash=podcastRoute(episode?'job':'feed',value.id);}catch(error){if(run===ownerRun&&dialog===dialogRun)bindInterfaceText($('podcast-add-error'),podcastError(error));}finally{if(run===ownerRun&&dialog===dialogRun)$('podcast-submit').disabled=false;}};
  $('podcast-reload').onclick=async()=>{
    if(identityError)return restore();
    if(episodeLocation(location.pathname,location.hash)&&!resolvedPermalink)return openRoute(location.hash);
    const route=library.state.route, run=ownerRun;
    if(route.kind!=='job')return library.refreshAll();
    try { await library.detail(route.id); }
    catch(error) {
      if(run!==ownerRun||route!==library.state.route||error.name==='AbortError')return;
      library.state.error=podcastError(error);render();
    }
  };
  $('podcast-signin').onclick=openAppleSignIn;
  return {library,
    identity(value,options={}) {if(session?.user?.id!==value?.user?.id){ownerRun++;close();source='de';episodeError='';resolvedPermalink=null;resolving=null;routeFlight=null;routeKey=null;}session=value;episodeView?.identity(value);checking=!!options.checking&&!value?.user?.id;identityFailed=!!options.error;identityError=options.error||(options.checking?'Sitzung wird im Hintergrund geprüft …':'');config=options.config;library.identity(value);if(checking)library.pause();render();},
    route:openRoute,
    localize:()=>{if(library.state.route.kind==='job')episodeView?.localize();else render();$('podcast-mode').onchange();const error=$('podcast-add-error');if(error.dataset.message)error.textContent=t(error.dataset.message);},
    pause:()=>{recoveryDialog?.close();library.pause();}
  };
}
function timestamp(seconds){if(!Number.isFinite(seconds)||seconds<0)return '—';const value=Math.floor(seconds);return `${Math.floor(value/60)}:${String(value%60).padStart(2,'0')}`;}
function sourceName(job){try{return new URL(job.source_url||job.url).hostname+' · '+(job.source_language||'de')+' → '+(job.target_language||'ru');}catch{return t('Importierte Folge');}}