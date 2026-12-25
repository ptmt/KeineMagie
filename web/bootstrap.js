// Public startup safety and static copy. Independent of the app module graph.
// Runs before body parsing; no network/API work.
(() => {
 const locales=['de','en','ru','es','fr'];let saved;
 try{saved=localStorage.getItem('keinemagie:interface-language:v1');}catch{}
 const locale=locales.includes(saved)?saved:(navigator.languages||[]).map(v=>v.toLowerCase().split('-')[0]).find(v=>locales.includes(v))||'de';
 document.documentElement.lang=locale;
 // App static imports can fail before any session deadline exists. Keep this
 // public watchdog outside that graph; it never reads identity or private data.
 let handedOff=false, recovery=null;
 const recoveryCopy={
  de:['Die Seite konnte nicht geladen werden. Bitte lade sie erneut.','Seite neu laden'],
  en:['The page could not load. Please reload it.','Reload page'],
  ru:['Не удалось загрузить страницу. Загрузите её снова.','Перезагрузить страницу'],
  es:['No se pudo cargar la página. Vuelve a cargarla.','Volver a cargar'],
  fr:['La page n’a pas pu être chargée. Veuillez la recharger.','Recharger la page']
 };
 function handoff(){
  if(handedOff)return;
  handedOff=true;clearTimeout(watchdog);compatibility.disconnect();
  recovery?.remove();recovery=null;
 }
 // New apps acknowledge only after installing session/section timeout owners.
 // Older cached apps expose settled identity (including session failure) in the
 // header; observe that bounded fallback without depending on their imports.
 const compatibility=new MutationObserver(()=>{
  if(document.getElementById('header-account')?.dataset.identityKnown==='true')handoff();
 });
 compatibility.observe(document.documentElement,{subtree:true,attributes:true,attributeFilter:['data-identity-known']});
 const watchdog=setTimeout(()=>{
  if(handedOff)return;
  recovery=document.createElement('aside');recovery.id='bootstrap-recovery';
  recovery.setAttribute('role','alert');
  const message=document.createElement('p'),reload=document.createElement('button');
  [message.textContent,reload.textContent]=recoveryCopy[locale];
  reload.type='button';reload.className='quiet-button';
  reload.addEventListener('click',()=>location.reload());
  recovery.append(message,reload);(document.body||document.documentElement).prepend(recovery);
 },10_000);
 window.keineMagieBootstrap=Object.freeze({handoff});

 // Resolve the section before first paint so a deep link never flashes the translator.
 const routes=['translator','dictation','podcasts','coach','profile'];
 const hash=location.hash.slice(1).split('/')[0];
 const route=!location.hash&&/^\/podcasts\/episodes\//.test(location.pathname)?'podcasts':routes.includes(hash)?hash:'translator';
 document.documentElement.dataset.route=route;
 document.documentElement.dataset.checking='';
 // Prefetch only public local code. No identity hint or private data cache.
 function prefetchEpisode(){
  if(!/^\/podcasts\/episodes\//.test(location.pathname)&&!/^#podcasts\/job\//.test(location.hash))return;
  if(document.head.querySelector('[data-episode-prefetch]'))return;
  const link=document.createElement('link');link.rel='modulepreload';link.href='/episode-view.mjs';link.dataset.episodePrefetch='';document.head.append(link);
 }
 prefetchEpisode();window.addEventListener('hashchange',prefetchEpisode);window.addEventListener('popstate',prefetchEpisode);
 const copy={"Sprache":["Sprache","Language","Язык","Idioma","Langue"],"Zum Inhalt":["Zum Inhalt","Skip to content","К содержимому","Ir al contenido","Aller au contenu"],"Keine Magie Startseite":["Keine Magie Startseite","Keine Magie home","Главная Keine Magie","Inicio de Keine Magie","Accueil Keine Magie"],"Bereiche":["Bereiche","Sections","Разделы","Secciones","Rubriques"],"Übersetzer":["Übersetzer","Translator","Переводчик","Traductor","Traducteur"],"Diktat":["Diktat","Dictation","Диктовка","Dictado","Dictée"],"Podcasts":["Podcasts","Podcasts","Подкасты","Pódcasts","Podcasts"],"Coach":["Coach","Coach","Тренер","Entrenador","Coach"],"Anmelden":["Anmelden","Sign in","Войти","Iniciar sesión","Se connecter"],"Sprachrichtung":["Sprachrichtung","Translation direction","Направление перевода","Dirección de traducción","Sens de traduction"],"Deutsch nach Russisch":["Deutsch nach Russisch","German to Russian","С немецкого на русский","Alemán a ruso","Allemand vers russe"],"Russisch nach Deutsch":["Russisch nach Deutsch","Russian to German","С русского на немецкий","Ruso a alemán","Russe vers allemand"],"Deutsch verbessern":["Deutsch verbessern","Improve German","Улучшить немецкий","Mejorar alemán","Améliorer l’allemand"],"Sprachen tauschen":["Sprachen tauschen","Swap languages","Поменять языки","Intercambiar idiomas","Inverser les langues"],"Dein Text":["Dein Text","Your text","Ваш текст","Tu texto","Votre texte"],"Leeren":["Leeren","Clear","Очистить","Vaciar","Effacer"],"Text eingeben …":["Text eingeben …","Enter text …","Введите текст …","Escribe un texto …","Saisissez un texte …"],"Stil":["Stil","Style","Стиль","Estilo","Style"],"Übersetzungsstil":["Übersetzungsstil","Translation style","Стиль перевода","Estilo de traducción","Style de traduction"],"Eigenen Stil hinzufügen":["Eigenen Stil hinzufügen","Add custom style","Добавить свой стиль","Añadir estilo propio","Ajouter un style personnel"],"Eigener Stil":["Eigener Stil","Custom style","Свой стиль","Estilo propio","Style personnel"],"Bearbeiten":["Bearbeiten","Edit","Изменить","Editar","Modifier"],"Übersetzung":["Übersetzung","Translation","Перевод","Traducción","Traduction"],"Kopieren":["Kopieren","Copy","Копировать","Copiar","Copier"],"Mit Apple anmelden":["Mit Apple anmelden","Sign in with Apple","Войти с Apple","Iniciar sesión con Apple","Se connecter avec Apple"],"Sitzung wird geprüft …":["Sitzung wird geprüft …","Checking session …","Проверка сеанса …","Comprobando sesión …","Vérification de la session …"],"Abbrechen":["Abbrechen","Cancel","Отмена","Cancelar","Annuler"],"Übersetzen":["Übersetzen","Translate","Перевести","Traducir","Traduire"],"Verlauf":["Verlauf","History","История","Historial","Historique"],"Aktualisieren":["Aktualisieren","Refresh","Обновить","Actualizar","Actualiser"],"Melde dich an, um deinen persönlichen Verlauf zu laden.":["Melde dich an, um deinen persönlichen Verlauf zu laden.","Sign in to load your personal history.","Войдите, чтобы загрузить свою историю.","Inicia sesión para cargar tu historial.","Connectez-vous pour charger votre historique."],"Noch nicht verfügbar":["Noch nicht verfügbar","Not available yet","Пока недоступно","Aún no disponible","Pas encore disponible"]},index=locales.indexOf(locale);
 function apply(root){for(const el of root.querySelectorAll('body *')){
  if(!el.children.length&&!['SCRIPT','STYLE','INPUT','TEXTAREA','CODE'].includes(el.tagName)&&!el.closest('[data-interface-language]')&&!el.dataset.bootstrapKey&&copy[el.textContent]){const key=el.textContent;el.dataset.bootstrapKey=key;el.textContent=copy[key][index];}
  for(const attr of ['aria-label','placeholder','title','alt']){const key=el.getAttribute(attr);if(copy[key]){el.setAttribute('data-i18n-'+attr,key);el.setAttribute(attr,copy[key][index]);}}
  if(el.matches('img[src^="/apple-sign-in-"]'))if(el.getAttribute('src')!=='/apple-sign-in-'+locale+'.png')el.src='/apple-sign-in-'+locale+'.png';
  if(el.matches('[data-interface-language]'))el.value=locale;
  if(el.matches('main>section')&&routes.includes(el.id)&&!el.dataset.routed){el.dataset.routed='';el.hidden=el.id!==route;}
  if(el.matches('.section-nav a')&&!el.dataset.routed){el.dataset.routed='';if(el.hash==='#'+route)el.setAttribute('aria-current','page');else el.removeAttribute('aria-current');}
 }}
 Object.assign(copy, {Profil:['Profil','Profile','Профиль','Perfil','Profil'],Standard:['Standard','Default','Обычный','Predeterminado','Par défaut'],Freundlich:['Freundlich','Friendly','Дружелюбный','Amable','Amical'],Formell:['Formell','Formal','Официальный','Formal','Formel']});
 function episodeShell(){
  if(!(!location.hash&&/^\/podcasts\/episodes\//.test(location.pathname))&&!/^#podcasts\/job\/[A-Za-z0-9_-]+$/.test(location.hash))return;
  const content=document.getElementById('podcast-content'),template=document.getElementById('episode-public-shell');
  if(content&&template&&!content.hasAttribute('data-episode-shell')){content.dataset.episodeShell='';content.replaceChildren(template.content.cloneNode(true));}
 }
 const observer=new MutationObserver(()=>{apply(document);episodeShell();});observer.observe(document.documentElement,{childList:true,subtree:true});
 document.addEventListener('DOMContentLoaded',()=>{apply(document);episodeShell();observer.disconnect();},{once:true});
})();
