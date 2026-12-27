import {createPhotoDraft,preparePhoto,photoLabel} from './coach-camera.mjs';
import {spokenDraftStore,createSpokenAnswerJournal} from './coach-spoken.mjs';
import {mountSpokenAnswer,spokenLabel} from './coach-spoken-view.mjs';
import {mountCoachActivity} from './coach-activity.mjs';
import {createCoachState} from './coach-state.mjs';
import {coachVisibleTurns,coachRecentTurns,coachHistoryWindow,coachExerciseStatus,coachPresentationLabel as pl} from './coach-presentation.mjs';
import {reconcileDOM} from './core.mjs';
import {interfaceCatalog} from './i18n.mjs';
import {coachMasksAnswer,coachUnread,coachChatLabel,coachQuickActions,coachQuickLabel} from './coach-chat.mjs';
const words={
 en:['Your daily practice and questions.','Message','Send','Practice · ~30 sec','Skip','Show source / hint','Check','Cancel','Skills','No observations yet. Your self-assessed CEFR stays separate.','Answer','Refresh','Reset observations','Correct','Needs practice','I can’t check this confidently','Skipped','Excluded','Pending · reload never retries. Cancel to continue.','Couldn’t prepare this exercise.','Canceled','With help','Examples','Answers','Limited evidence','Self-assessment','Sign in to use Coach.','Saved translations and saved podcast passages only. One personal gpt-6.1-terra call per message; shared daily limit 100.','Exclude','Count as correct','Count as needs practice','Reset observations? Your chat and self-assessed CEFR stay unchanged.'],
 de:['Dein tägliches Training und deine Fragen.','Nachricht','Senden','Üben · ~30 Sek.','Überspringen','Quelle / Hinweis','Prüfen','Abbrechen','Fähigkeiten','Noch keine Beobachtungen. Deine CEFR-Selbsteinschätzung bleibt getrennt.','Antwort','Aktualisieren','Beobachtungen zurücksetzen','Richtig','Weiter üben','Das kann ich nicht sicher beurteilen','Übersprungen','Ausgeschlossen','Ausstehend · Neuladen wiederholt nichts. Zum Fortfahren abbrechen.','Diese Übung konnte nicht erstellt werden.','Abgebrochen','Mit Hilfe','Beispiele','Antworten','Begrenzte Evidenz','Selbsteinschätzung','Melde dich für Coach an.','Nur gespeicherte Übersetzungen und Podcaststellen. Ein persönlicher gpt-6.1-terra-Aufruf pro Nachricht; gemeinsames Tageslimit 100.','Ausschließen','Als richtig werten','Zum Üben markieren','Beobachtungen zurücksetzen? Chat und CEFR-Selbsteinschätzung bleiben erhalten.'],
 ru:['Ежедневная практика и ваши вопросы.','Сообщение','Отправить','Практика · ~30 сек','Пропустить','Источник / подсказка','Проверить','Отменить','Навыки','Наблюдений пока нет. Самооценка CEFR остаётся отдельно.','Ответ','Обновить','Сбросить наблюдения','Верно','Стоит повторить','Не могу уверенно проверить','Пропущено','Исключено','Ожидание · перезагрузка не повторит запрос. Отмените, чтобы продолжить.','Не удалось подготовить упражнение.','Отменено','С подсказкой','Примеры','Ответы','Мало данных','Самооценка','Войдите, чтобы использовать тренера.','Только сохранённые переводы и отмеченные фрагменты подкастов. Один личный запрос gpt-6.1-terra на сообщение; общий лимит — 100 в день.','Исключить','Засчитать как верный','Оставить для повторения','Сбросить наблюдения? Чат и самооценка CEFR останутся.'],
 es:['Tu práctica diaria y tus preguntas.','Mensaje','Enviar','Practicar · ~30 s','Omitir','Fuente / pista','Comprobar','Cancelar','Habilidades','Sin observaciones. Tu autoevaluación MCER sigue separada.','Respuesta','Actualizar','Restablecer observaciones','Correcto','Para practicar','No puedo evaluarlo con seguridad','Omitido','Excluido','Pendiente · recargar no repite la solicitud. Cancela para continuar.','No se pudo preparar el ejercicio.','Cancelado','Con ayuda','Ejemplos','Respuestas','Pocos datos','Autoevaluación','Inicia sesión para usar el entrenador.','Solo traducciones y pasajes guardados. Una llamada personal a gpt-6.1-terra por mensaje; límite diario compartido de 100.','Excluir','Marcar correcto','Marcar para practicar','¿Restablecer observaciones? Se conservan el chat y tu autoevaluación MCER.'],
 fr:['Ta pratique quotidienne et tes questions.','Message','Envoyer','Pratiquer · ~30 s','Passer','Source / indice','Vérifier','Annuler','Compétences','Pas encore d’observations. Ton autoévaluation CECR reste séparée.','Réponse','Actualiser','Réinitialiser les observations','Correct','À pratiquer','Je ne peux pas vérifier avec certitude','Passé','Exclu','En attente · actualiser ne relance rien. Annule pour continuer.','Impossible de préparer l’exercice.','Annulé','Avec aide','Exemples','Réponses','Peu de données','Autoévaluation','Connecte-toi pour utiliser Coach.','Uniquement les traductions et passages enregistrés. Un appel personnel gpt-6.1-terra par message ; limite commune de 100 par jour.','Exclure','Marquer correct','Marquer à pratiquer','Réinitialiser les observations ? Le chat et ton autoévaluation CECR sont conservés.']
};
const coachStrings={"coach.openSource": {"de": "Original öffnen", "en": "Open original", "ru": "Открыть оригинал", "es": "Abrir original", "fr": "Ouvrir l’original"}, "coach.sourceMissing": {"de": "Quelle nicht verfügbar. Verlauf aktualisieren.", "en": "Source unavailable. Refresh saved history.", "ru": "Источник недоступен. Обновите историю.", "es": "Fuente no disponible. Actualiza el historial.", "fr": "Source indisponible. Actualise l’historique."}, "coach.error.network": {"de": "Keine Verbindung zum Keine-Magie-Server. Verbindung prüfen und Chat aktualisieren.", "en": "Can’t reach the Keine Magie server. Check your connection and refresh the chat.", "ru": "Нет связи с сервером Keine Magie. Проверьте соединение и обновите чат.", "es": "No se puede conectar con el servidor de Keine Magie. Revisa la conexión y actualiza el chat.", "fr": "Connexion au serveur Keine Magie impossible. Vérifie la connexion et actualise le chat."}, "coach.error.session": {"de": "Erneut anmelden und aktualisieren.", "en": "Sign in again, then refresh.", "ru": "Войдите снова и обновите.", "es": "Vuelve a iniciar sesión y actualiza.", "fr": "Reconnecte-toi puis actualise."}, "coach.error.storage": {"de": "Speichern nicht möglich. Aktualisieren, bevor du fortfährst.", "en": "Could not save. Refresh before continuing.", "ru": "Не удалось сохранить. Обновите перед продолжением.", "es": "No se pudo guardar. Actualiza antes de continuar.", "fr": "Enregistrement impossible. Actualise avant de continuer."}, "coach.error.invalid": {"de": "Eingabe prüfen und erneut senden.", "en": "Check your input and send again.", "ru": "Проверьте ввод и отправьте снова.", "es": "Revisa el texto y envíalo de nuevo.", "fr": "Vérifie le texte et renvoie-le."}, "coach.error.quota": {"de": "Tageslimit oder aktive Anfrage. Später erneut versuchen.", "en": "Daily limit or active request. Try again later.", "ru": "Дневной лимит или активный запрос. Попробуйте позже.", "es": "Límite diario o solicitud activa. Inténtalo más tarde.", "fr": "Limite quotidienne ou requête active. Réessaie plus tard."}, "coach.error.canceled": {"de": "Anfrage abgebrochen. Gespeicherten Chat aktualisieren.", "en": "Request canceled. Refresh the saved chat.", "ru": "Запрос отменён. Обновите сохранённый чат.", "es": "Solicitud cancelada. Actualiza el chat guardado.", "fr": "Requête annulée. Actualise le chat enregistré."}, "coach.error.conflict": {"de": "Chat hat sich geändert. Vor dem Fortfahren aktualisieren.", "en": "Chat changed. Refresh before continuing.", "ru": "Чат изменился. Обновите перед продолжением.", "es": "El chat cambió. Actualiza antes de continuar.", "fr": "Le chat a changé. Actualise avant de continuer."}, "coach.error.connection_required": {"de": "Persönliches ChatGPT-Konto im Profil verbinden.", "en": "Connect your personal ChatGPT account in Profile.", "ru": "Подключите личный аккаунт ChatGPT в профиле.", "es": "Conecta tu cuenta personal de ChatGPT en Perfil.", "fr": "Connecte ton compte ChatGPT personnel dans Profil."}, "coach.error.catalog_unavailable": {"de": "Modellliste nicht verfügbar. Später erneut versuchen; keine KI-Anfrage gesendet.", "en": "Model catalog unavailable. Try later; no inference sent.", "ru": "Список моделей недоступен. Попробуйте позже; запрос к ИИ не отправлен.", "es": "Catálogo no disponible. Inténtalo luego; no se envió inferencia.", "fr": "Catalogue indisponible. Réessaie plus tard ; aucune inférence envoyée."}, "coach.error.model_unavailable": {"de": "gpt-6.1-terra ist für dieses Konto nicht verfügbar. Kein Ersatzmodell verwendet.", "en": "gpt-6.1-terra is unavailable for this account. No fallback used.", "ru": "gpt-6.1-terra недоступна для этого аккаунта. Замена не использована.", "es": "gpt-6.1-terra no está disponible para esta cuenta. No se usó otro modelo.", "fr": "gpt-6.1-terra est indisponible pour ce compte. Aucun autre modèle utilisé."}, "coach.error.sources_required": {"de": "Zuerst eine Übersetzung oder Podcaststelle speichern.", "en": "Save a translation or podcast passage first.", "ru": "Сначала сохраните перевод или фрагмент подкаста.", "es": "Guarda primero una traducción o un pasaje de podcast.", "fr": "Enregistre d’abord une traduction ou un passage de podcast."}, "coach.error.sources_unavailable": {"de": "Gespeicherte Quellen nicht verfügbar. Verlauf aktualisieren.", "en": "Saved sources unavailable. Refresh history.", "ru": "Сохранённые источники недоступны. Обновите историю.", "es": "Fuentes guardadas no disponibles. Actualiza el historial.", "fr": "Sources enregistrées indisponibles. Actualise l’historique."}, "coach.target.grammar.case": {"de": "Kasus", "en": "Case", "ru": "Падежи", "es": "Casos", "fr": "Cas"}, "coach.target.grammar.gender_article": {"de": "Genus und Artikel", "en": "Gender and articles", "ru": "Род и артикли", "es": "Género y artículos", "fr": "Genre et articles"}, "coach.target.grammar.adjective_agreement": {"de": "Adjektivendungen", "en": "Adjective agreement", "ru": "Согласование прилагательных", "es": "Concordancia adjetival", "fr": "Accord des adjectifs"}, "coach.target.grammar.tense_aspect": {"de": "Zeitform und Aspekt", "en": "Tense and aspect", "ru": "Время и вид", "es": "Tiempo y aspecto", "fr": "Temps et aspect"}, "coach.target.verb_government.preposition_case": {"de": "Verb + Präposition und Kasus", "en": "Verb + preposition and case", "ru": "Глагол + предлог и падеж", "es": "Verbo + preposición y caso", "fr": "Verbe + préposition et cas"}, "coach.target.verb_government.object_case": {"de": "Verb + Objektkasus", "en": "Verb + object case", "ru": "Глагол + падеж дополнения", "es": "Verbo + caso del objeto", "fr": "Verbe + cas du complément"}, "coach.target.vocabulary.collocation": {"de": "Wortverbindungen", "en": "Collocations", "ru": "Сочетаемость слов", "es": "Colocaciones", "fr": "Collocations"}, "coach.target.vocabulary.word_choice": {"de": "Wortwahl", "en": "Word choice", "ru": "Выбор слова", "es": "Elección de palabras", "fr": "Choix des mots"}, "coach.target.vocabulary.word_formation": {"de": "Wortbildung", "en": "Word formation", "ru": "Словообразование", "es": "Formación de palabras", "fr": "Formation des mots"}, "coach.target.word_order.main_clause": {"de": "Wortstellung im Hauptsatz", "en": "Main-clause word order", "ru": "Порядок слов в главном предложении", "es": "Orden en oración principal", "fr": "Ordre dans la proposition principale"}, "coach.target.word_order.subordinate_clause": {"de": "Wortstellung im Nebensatz", "en": "Subordinate-clause word order", "ru": "Порядок слов в придаточном", "es": "Orden en subordinadas", "fr": "Ordre dans la subordonnée"}, "coach.target.register.formality": {"de": "Formell oder informell", "en": "Formal and informal language", "ru": "Формальная и неформальная речь", "es": "Lenguaje formal e informal", "fr": "Langage formel et informel"}, "coach.hint": {"de": "Hinweis", "en": "Hint", "ru": "Подсказка", "es": "Pista", "fr": "Indice"}, "coach.source": {"de": "Quelle", "en": "Source", "ru": "Источник", "es": "Fuente", "fr": "Source"}, "coach.savedTranslation": {"de": "Gespeicherte Übersetzung", "en": "Saved translation", "ru": "Сохранённый перевод", "es": "Traducción guardada", "fr": "Traduction enregistrée"}, "coach.savedPassage": {"de": "Gespeicherte Podcaststelle", "en": "Saved podcast passage", "ru": "Сохранённый фрагмент подкаста", "es": "Pasaje de podcast guardado", "fr": "Passage de podcast enregistré"}, "coach.ambiguous": {"de": "Das kann ich nicht sicher beurteilen", "en": "I can’t check this confidently", "ru": "Не могу уверенно проверить", "es": "No puedo evaluarlo con seguridad", "fr": "Je ne peux pas vérifier avec certitude"}, "coach.error.server": {"de": "Der Keine-Magie-Server hat einen Fehler gemeldet. Chat vor dem erneuten Senden aktualisieren.", "en": "The Keine Magie server returned an error. Refresh the chat before sending again.", "ru": "Сервер Keine Magie вернул ошибку. Обновите чат перед повторной отправкой.", "es": "El servidor de Keine Magie devolvió un error. Actualiza el chat antes de volver a enviar.", "fr": "Le serveur Keine Magie a renvoyé une erreur. Actualise le chat avant de renvoyer."}, "coach.error.response": {"de": "Die Serverantwort konnte nicht gelesen werden. Chat aktualisieren.", "en": "Couldn’t read the server response. Refresh the chat.", "ru": "Не удалось прочитать ответ сервера. Обновите чат.", "es": "No se pudo leer la respuesta del servidor. Actualiza el chat.", "fr": "Impossible de lire la réponse du serveur. Actualise le chat."}, "coach.error.timeout": {"de": "Keine rechtzeitige Serverantwort. Chat vor dem erneuten Senden aktualisieren.", "en": "The server didn’t respond in time. Refresh the chat before sending again.", "ru": "Сервер не ответил вовремя. Обновите чат перед повторной отправкой.", "es": "El servidor no respondió a tiempo. Actualiza el chat antes de volver a enviar.", "fr": "Le serveur n’a pas répondu à temps. Actualise le chat avant de renvoyer."}, "coach.error.unknown": {"de": "Coach konnte die Anfrage nicht abschließen. Chat vor dem erneuten Senden aktualisieren.", "en": "Coach couldn’t complete the request. Refresh the chat before sending again.", "ru": "Тренер не смог завершить запрос. Обновите чат перед повторной отправкой.", "es": "El entrenador no pudo completar la solicitud. Actualiza el chat antes de volver a enviar.", "fr": "Coach n’a pas pu terminer la demande. Actualise le chat avant de renvoyer."}};
Object.assign(coachStrings,{"coach.assessment.pending": {"en": "AI check pending…", "de": "KI-Prüfung ausstehend…", "ru": "AI проверяет…", "es": "Evaluación de IA pendiente…", "fr": "Vérification IA en cours…"}, "coach.assessment.failed": {"en": "Your answer was saved, but we couldn’t check it.", "de": "Deine Antwort ist gespeichert. Die Prüfung ist fehlgeschlagen.", "ru": "Ответ сохранён. Проверить его не удалось.", "es": "Guardamos tu respuesta, pero no pudimos comprobarla.", "fr": "Réponse enregistrée. La vérification a échoué."}, "coach.assessment.canceled": {"en": "Assessment canceled. Your answer is saved.", "de": "Prüfung abgebrochen. Antwort gespeichert.", "ru": "Проверка отменена. Ответ сохранён.", "es": "Evaluación cancelada. Respuesta guardada.", "fr": "Évaluation annulée. Réponse enregistrée."}, "coach.assessment.recheck": {"en": "Check again with AI", "de": "Erneut mit KI prüfen", "ru": "Проверить заново с AI", "es": "Volver a evaluar con IA", "fr": "Vérifier à nouveau avec l’IA"}, "coach.assessment.confirm": {"en": "Make a new personal gpt-6.1-terra call? An earlier call may already have used quota. The saved answer stays unchanged.", "de": "Neuen persönlichen gpt-6.1-terra-Aufruf senden? Ein früherer Aufruf kann bereits Kontingent verbraucht haben. Die gespeicherte Antwort bleibt unverändert.", "ru": "Отправить новый личный запрос gpt-6.1-terra? Предыдущий запрос уже мог потратить лимит. Сохранённый ответ не изменится.", "es": "¿Hacer otra llamada personal a gpt-6.1-terra? La anterior puede haber consumido cuota. La respuesta guardada no cambia.", "fr": "Faire un nouvel appel personnel à gpt-6.1-terra ? Le précédent peut avoir utilisé du quota. La réponse enregistrée ne change pas."}, "coach.partially_correct": {"en": "Partially correct", "de": "Teilweise richtig", "ru": "Частично верно", "es": "Parcialmente correcto", "fr": "Partiellement correct"}, "coach.incorrect": {"en": "Incorrect", "de": "Nicht richtig", "ru": "Неверно", "es": "Incorrecto", "fr": "Incorrect"}, "coach.uncertain": {"en": "I can’t check this confidently", "de": "Das kann ich nicht sicher beurteilen", "ru": "Не могу уверенно проверить", "es": "No puedo evaluarlo con seguridad", "fr": "Je ne peux pas vérifier avec certitude"}, "coach.scope": {"en": "Saved translations, starred podcast passages, dictation reference texts and vocabulary with real source sentences. Coach requests count toward the shared daily limit of 100.", "de": "Gespeicherte Übersetzungen, markierte Podcaststellen, Diktatvorlagen und Wortschatz mit echten Quellsätzen. Coach-Anfragen zählen zum gemeinsamen Tageslimit von 100.", "ru": "Сохранённые переводы, избранные фрагменты подкастов, исходные тексты диктантов и словарь с реальными предложениями. Запросы к тренеру входят в общий лимит 100 запросов в день.", "es": "Traducciones guardadas, pasajes favoritos, textos de dictado y vocabulario con frases originales reales. Las solicitudes al entrenador cuentan para el límite diario compartido de 100.", "fr": "Traductions enregistrées, passages favoris, textes de dictée et vocabulaire avec des phrases sources réelles. Les demandes au coach comptent dans la limite commune de 100 par jour."}});
coachStrings['coach.yourAnswer']={en:'Your answer',de:'Deine Antwort',ru:'Ваш ответ',fr:'Votre réponse',es:'Tu respuesta'};
coachStrings['coach.next']={
 en:'Preparing the next exercise…',de:'Die nächste Übung wird vorbereitet…',ru:'Готовлю следующее упражнение…',
 es:'Preparando el siguiente ejercicio…',fr:'Préparation du prochain exercice…'
};
const ct=(key,locale)=>coachStrings[key]?.[locale]||coachStrings[key]?.en||key;
const targets={en:['Grammar','Verb government','Vocabulary','Word order','Register'],de:['Grammatik','Verbanschlüsse','Wortschatz','Wortstellung','Register'],ru:['Грамматика','Управление глаголов','Словарь','Порядок слов','Регистр'],es:['Gramática','Régimen verbal','Vocabulario','Orden de palabras','Registro'],fr:['Grammaire','Régime verbal','Vocabulaire','Ordre des mots','Registre']};
export function coachInstruction(turn){const suffix="\n"+turn.clue;return turn.clue&&turn.message?.endsWith(suffix)?turn.message.slice(0,-suffix.length):turn.message;}
export function coachShowsInstruction(turn){
 if(!turn.message)return false;
 if(!['cloze','preposition_case'].includes(turn.kind)||!turn.prompt?.includes('___'))return true;
 const generic=/^(fill this gap|fill in (the )?missing (preposition|word)|ergänze (die fehlende präposition|den satz)|вставьте пропущенн(ый предлог|ое слово)|completa la preposición que falta|complète la préposition manquante)[.!]?$/iu;
 return !generic.test(coachInstruction(turn).trim());
}
const sourceLabels={
 translation:{en:'Saved translation',de:'Gespeicherte Übersetzung',ru:'Сохранённый перевод',es:'Traducción guardada',fr:'Traduction enregistrée'},
 podcast:{en:'Starred podcast passage',de:'Markierte Podcaststelle',ru:'Избранный фрагмент подкаста',es:'Pasaje de podcast favorito',fr:'Passage de podcast favori'},
 dictation:{en:'Dictation reference',de:'Diktatvorlage',ru:'Исходный текст диктанта',es:'Texto de referencia del dictado',fr:'Texte de référence de dictée'},
 vocabulary:{en:'Saved vocabulary context',de:'Gespeicherter Wortschatzkontext',ru:'Контекст из словаря',es:'Contexto del vocabulario guardado',fr:'Contexte du vocabulaire enregistré'}
};
export function coachSourceLabel(id,locale='en'){
 const family=id?.startsWith('passage')?'podcast':id?.split(':')[0];return sourceLabels[family]?.[locale]||sourceLabels[family]?.en||'';
}
export function coachSourceLink(id,source){
 id=(id||'').replace(/:chunk:[0-9]+:[a-f0-9]{16}$/,'');
 const translation=/^translation:([A-Za-z0-9_-]{1,128})$/.exec(id);
 if(translation)return '/?translation='+encodeURIComponent(translation[1])+'#translator';
 const dictation=/^dictation:([A-Za-z0-9_-]{1,80})$/.exec(id);
 if(dictation)return '/?dictation='+encodeURIComponent(dictation[1])+'#dictation';
 if(/^vocabulary:[A-Za-z0-9_-]{1,128}$/.test(id)&&/^[A-Za-z0-9_-]{1,128}$/.test(source?.job_id)&&Number.isSafeInteger(source.segment_id)&&source.segment_id>=0)
  return '/?section=vocabulary&segment='+source.segment_id+'#podcasts/job/'+encodeURIComponent(source.job_id);
 const passage=/^passage:([A-Za-z0-9_-]{1,128}):(0|[1-9][0-9]{0,3})$/.exec(id) || /^passage-group:([A-Za-z0-9_-]{1,128}):(0|[1-9][0-9]{0,3}):pg_[a-f0-9]{64}$/.exec(id);
 return passage?'/?section=transcript&segment='+passage[2]+'#podcasts/job/'+encodeURIComponent(passage[1]):null;
}
export function mountCoach({host,api,locale,unauthorized,account,document:doc=globalThis.document}){
 const el=(tag,text,cls)=>{const e=doc.createElement(tag);if(text!==undefined)e.textContent=text;if(cls)e.className=cls;return e;};
 const l=i=>(words[locale()]||words.en)[i],target=t=>coachStrings['coach.target.'+t]?ct('coach.target.'+t,locale()):(targets[locale()]||targets.en)[['grammar','verb_government','vocabulary','word_order','register'].indexOf(t)]||t;
 let composerGeneration=0;
 let checkingSession=false,optimistic=null,owner=null,signature='',answerDrafts=new Map(),turnCount=0,returnSource=null,showEarlier=0,follow=true,ownSend=false,latestScroll=false,wasVisible=false,historyNow=Date.now();
 const resize=()=>{if(host.hidden)return;const viewport=globalThis.visualViewport;host.style.height=Math.max(240,(viewport?.height||globalThis.innerHeight)-Math.max(0,host.getBoundingClientRect().top+(globalThis.scrollY||0))+ (viewport?.offsetTop||0)-12)+'px';};
 globalThis.visualViewport?.addEventListener('resize',resize);
 globalThis.addEventListener?.('resize',resize);
 host.className='coach-page';
 const header=host.querySelector('.coach-header')||el('div',undefined,'coach-header'),title=header.querySelector('h1')||el('h1'),actions=el('div',undefined,'coach-actions');header.append(title,actions);
 const button=(text,action)=>{const b=el('button',text);b.type='button';b.onclick=action;return b;};
 const profile=el('details',undefined,'coach-profile'),summary=el('summary'),profileContent=el('div');profile.append(summary,profileContent);
 const messages=host.querySelector('.coach-messages')||el('div',undefined,'coach-messages');messages.removeAttribute('aria-hidden');messages.setAttribute('role','log');messages.setAttribute('aria-live','polite');
 const status=host.querySelector('.coach-status')||el('p',undefined,'coach-status');status.setAttribute('role','status');
 const priorComposer=host.querySelector('.coach-composer');
 const form=priorComposer?.tagName==='FORM'?priorComposer:el('form',undefined,'coach-composer'),input=form.querySelector('textarea')||el('textarea');
 if(priorComposer&&priorComposer!==form)priorComposer.replaceWith(form);form.removeAttribute('aria-hidden');input.removeAttribute('tabindex');input.rows=1;input.value='';input.maxLength=2000;input.id='coach-input';
 const send=el('button');send.type='submit';form.append(input,send);host.append(header,messages,status,form);
 const checking=()=>{const e=el('span','•••','coach-checking');e.setAttribute('role','status');e.setAttribute('aria-label',pl('working',locale()));return e;};
 const answerJournal=globalThis.indexedDB?createSpokenAnswerJournal(spokenDraftStore()):null;
 const draftRestores=new Set();
 const state=createCoachState(api,render,unauthorized,locale);
 const spoken=mountSpokenAnswer({host,api,document:doc,locale,unauthorized,canApply:id=>!answerDrafts.get(id)?.trim(),onCreated:()=>state.load(),onApply:async(id,text)=>{const captured=owner;if(answerDrafts.get(id)?.trim())return false;await answerJournal?.set(id,text);if(owner!==captured||answerDrafts.get(id)?.trim())return false;answerDrafts.set(id,text);signature='';render();return true;}});
 const activityHost=header.querySelector('.coach-activity-host')||el('div',undefined,'coach-activity-host');activityHost.removeAttribute('aria-hidden');header.insertBefore(activityHost,actions);
 const activity=mountCoachActivity({host:activityHost,api,locale,document:doc});
 // Keep feedback expanded and request at most one continuation per saved attempt.
 const sessionAnswers=new Set();
 function continuePractice(attempt){
  if(!attempt?.id||sessionAnswers.has(attempt.id)||state.busy||host.hidden||doc.visibilityState!=='visible')return;
  const next=coachQuickActions(state.value).find(a=>a.action==='more');
  if(!next)return;
  sessionAnswers.add(attempt.id);
  // An empty message requests practice without inventing a learner chat bubble.
  void state.act('more','',next.turn_id);
 }
 function resumePractice(){
  const turns=coachVisibleTurns(state.value.turns);
  // An answer is saved on its exercise, even if the learner asked questions first.
  const latest=turns.at(-1);
  const turn=turns.reverse().find(t=>t.kind!=='clarification');
  const attempt=turn?.attempt;
  if(turn?.state!=='completed'||!turn.prompt||!attempt)return;
  const skipped=attempt.outcome==='skipped'&&!attempt.assessment_state;
  if(!skipped&&attempt.assessment_state!=='completed')return;
  if(turn===latest||Date.parse(attempt.at)>=Date.parse(latest.at))continuePractice(attempt);
 }
 async function sendAssessment(action,text='',turnID='',expectedAttemptID){
  if(state.busy||!state.signedIn)return;
  ownSend=true;follow=true;
  const pending=state.act(action,text,turnID,action==='recheck'?{expected_attempt_id:expectedAttemptID}:null);
  const receipt=state.pendingID;
  if(action==='recheck')return pending;
  const saved=await pending;
  if(!saved||host.hidden||doc.visibilityState!=='visible')return;
  const attempt=state.value?.turns.find(t=>t.id===turnID)?.attempt;
  if(!attempt?.id)return;
  if(action==='skip'){
   if(attempt.outcome!=='skipped')return;
  }else if(attempt.id!==receipt||attempt.assessment_state!=='completed')return;
  continuePractice(attempt);
 }
 doc.getElementById('learning-profile')?.append(profile);
 const refresh=button('',()=>state.load()),quick=el('div',undefined,'coach-command-menu');
 quick.id='coach-command-menu';quick.hidden=true;quick.setAttribute('role','menu');
 const menuTrigger=button('+',()=>toggleMenu());menuTrigger.className='coach-menu-trigger';menuTrigger.setAttribute('aria-haspopup','menu');menuTrigger.setAttribute('aria-controls',quick.id);menuTrigger.setAttribute('aria-expanded','false');
 const mic=button('',()=>{
  const turn=answerTurn();
  if(turn&&composerMode===turn.id&&!state.busy)void spoken.open(turn);
 });
 mic.className='coach-spoken-entry';
 const composer=form.querySelector('.coach-composer-shell')||el('div',undefined,'coach-composer-shell');composer.classList.remove('coach-composer-placeholder');composer.replaceChildren(menuTrigger,input,mic,send,quick);form.append(composer);
 const presets=el('div',undefined,'coach-presets');presets.setAttribute('role','group');
 presets.addEventListener('focusin',event=>{
  const item=event.target.getBoundingClientRect(),row=presets.getBoundingClientRect();
  if(item.left<row.left||item.right>row.right)event.target.scrollIntoView({block:'nearest',inline:'nearest'});
 });
 form.insertBefore(presets,composer);
 const photoPreview=el('div',undefined,'coach-photo-preview');photoPreview.hidden=true;form.prepend(photoPreview);
 const photoStorage=globalThis.indexedDB?spokenDraftStore():null;
 const photo=createPhotoDraft(preparePhoto,()=>{render();},()=>Date.now(),photoStorage,text=>{messageDraft=text;if(!composerMode){input.value=text;grow();}});
 let pickerEpoch=0,cameraPicker,libraryPicker;
 const picker=(camera,ticket)=>{const captured=owner,generation=composerGeneration;const e=el('input');e.type='file';e.hidden=true;e.setAttribute('accept','image/jpeg,image/png');if(camera){e.setAttribute('capture','environment');e.setAttribute('data-camera','');}form.append(e);e.onchange=async()=>{const file=e.files?.[0];e.value='';if(!file||owner!==captured||generation!==composerGeneration||ticket!==pickerEpoch||state.busy)return;try{await photo.select(file,()=>composerMode?messageDraft:input.value);}catch(error){if(owner===captured&&ticket===pickerEpoch)status.textContent=error.message;}};return e;};
 function replacePickers(){const ticket=++pickerEpoch;cameraPicker?.remove();libraryPicker?.remove();cameraPicker=picker(true,ticket);libraryPicker=picker(false,ticket);}
 function openPicker(camera){replacePickers();(camera?cameraPicker:libraryPicker).click();}
 replacePickers();
 function renderPhoto(){photoPreview.replaceChildren();const value=photo.value;photoPreview.hidden=!value;if(!value)return;const image=el('img');image.src='data:'+(value.data.startsWith('iVBOR')?'image/png':'image/jpeg')+';base64,'+value.data;image.alt=photoLabel('photo',locale());const remove=button(photoLabel('remove',locale()),()=>{photo.clear();replacePickers();}),retake=button(photoLabel('retake',locale()),()=>openPicker(true));remove.disabled=retake.disabled=state.busy;photoPreview.append(image,remove,retake);}
 const expiryTimer=globalThis.setInterval?.(()=>{renderPhoto();for(const t of state.value?.turns||[])if(t.image&&Date.parse(t.image.expires)<=Date.now()){delete t.image;signature='';render();}},60000);expiryTimer?.unref?.();
 actions.append(button(coachChatLabel('profile',locale()),()=>account('de')));
 let menuReturn=null,menuSelection=null,pointerOpen=false;
 function closeMenu(restore=false){quick.hidden=true;menuTrigger.setAttribute('aria-expanded','false');if(restore){const target=menuReturn?.isConnected?menuReturn:menuTrigger;target.focus({preventScroll:true});if(menuSelection&&target.setSelectionRange)target.setSelectionRange(...menuSelection);}pointerOpen=false;}
 function toggleMenu(){
  if(!quick.hidden){closeMenu(true);return;}
  if(!pointerOpen){menuReturn=menuTrigger;menuSelection=null;}
  quick.hidden=false;menuTrigger.setAttribute('aria-expanded','true');quick.querySelector('button:not(:disabled)')?.focus({preventScroll:true});pointerOpen=false;
 }
 menuTrigger.addEventListener('pointerdown',()=>{pointerOpen=true;menuReturn=doc.activeElement;menuSelection=['TEXTAREA','INPUT'].includes(menuReturn?.tagName)?[menuReturn.selectionStart,menuReturn.selectionEnd]:null;});
 menuTrigger.addEventListener('keydown',e=>{if(['ArrowDown','ArrowUp'].includes(e.key)){e.preventDefault();pointerOpen=false;if(quick.hidden)toggleMenu();if(e.key==='ArrowUp')[...quick.querySelectorAll('button:not(:disabled)')].at(-1)?.focus();}});
 quick.addEventListener('keydown',e=>{
  if(e.key==='Escape'){e.preventDefault();e.stopPropagation();closeMenu(true);return;}
  if(e.key==='Tab'){closeMenu(false);menuTrigger.focus();return;}
  const items=[...quick.querySelectorAll('button:not(:disabled)')],index=items.indexOf(doc.activeElement);
  if(['ArrowDown','ArrowUp','Home','End'].includes(e.key)&&items.length){e.preventDefault();const next=e.key==='Home'?0:e.key==='End'?items.length-1:(index+(e.key==='ArrowDown'?1:-1)+items.length)%items.length;items[next].focus();}
 });
 doc.addEventListener('pointerdown',e=>{if(!quick.hidden&&!composer.contains(e.target))closeMenu(!e.target.closest?.('button,input,textarea,select,a'));});
 doc.addEventListener('keydown',e=>{if(e.key==='Escape'&&!quick.hidden){e.preventDefault();closeMenu(true);}});
 const jump=button('',()=>{follow=true;bottom();checkSeen();});jump.className='coach-jump';form.prepend(jump);
 const atBottom=()=>messages.scrollHeight-messages.clientHeight-messages.scrollTop<80;
 function updateJump(){jump.hidden=atBottom();jump.textContent=pl('latest',locale());}
 function bottom(){manualScroll=false;messages.scrollTop=messages.scrollHeight;lastScroll=messages.scrollTop;updateJump();}
 let observedHeight=0,resizeFrame=0,resizeGrowth=false;
 const contentObserver=globalThis.ResizeObserver?new ResizeObserver(()=>{
  // Keep observed growth through receipt-only renders before the frame runs.
  const height=messages.scrollHeight;resizeGrowth ||= height>observedHeight;observedHeight=height;
  // Jump visibility and scrolling can resize observed content. Defer writes to
  // the next frame rather than feeding another delivery in this observer cycle.
  if(resizeFrame)return;
  resizeFrame=requestAnimationFrame(()=>{
   resizeFrame=0;
   const height=messages.scrollHeight,grew=resizeGrowth||height>observedHeight;resizeGrowth=false;observedHeight=height;
   // Re-read intent after scheduling: manual scrolling and owner/render changes
   // must win over a late image decode.
   if(grew&&hydrated&&follow&&!host.hidden)bottom();else updateJump();
  });
 }):null;
 contentObserver?.observe(messages);
 let lastScroll=0,manualScroll=false;
 messages.addEventListener('wheel',()=>{manualScroll=true;},{passive:true});
 messages.addEventListener('pointerdown',()=>{manualScroll=true;},{passive:true});
 messages.addEventListener('touchstart',()=>{manualScroll=true;},{passive:true});
 messages.addEventListener('keydown',e=>{if(['ArrowUp','ArrowDown','PageUp','PageDown','Home','End',' '].includes(e.key))manualScroll=true;});
 messages.addEventListener('scroll',()=>{if(manualScroll){follow=atBottom();}lastScroll=messages.scrollTop;updateJump();},{passive:true});
 const entryDays=new Set();
 let messageRevision='',hydrated=false,known=new Set(),entered=false;const seeing=new Set(),arriving=new Set();
 messages.addEventListener('animationend',e=>{if(e.animationName==='coach-enter'&&e.target.dataset.turn){arriving.delete(e.target.dataset.turn);e.target.classList.remove('coach-arrival');}});
 let checkingSeen=false;
 async function checkSeen(){
  if(checkingSeen)return;
  checkingSeen=true;
  try {
  if(host.hidden||doc.visibilityState!=='visible'||state.busy||messages.scrollHeight-messages.clientHeight-messages.scrollTop>80)return;
  const bounds=messages.getBoundingClientRect();
  for(const row of messages.querySelectorAll('[data-turn]')){if(host.hidden||doc.visibilityState!=='visible'||state.busy||messages.scrollHeight-messages.clientHeight-messages.scrollTop>80)return;const r=row.getBoundingClientRect(),t=state.value?.turns.find(t=>t.id===row.dataset.turn);if(!t||!coachUnread(t)||seeing.has(t.message_version)||r.top>=bounds.bottom||r.bottom<=bounds.top||Math.min(r.bottom,bounds.bottom)-Math.max(r.top,bounds.top)<Math.min(r.height, bounds.height)*.6)continue;seeing.add(t.message_version);await state.seen(t);seeing.delete(t.message_version);}
  } finally {checkingSeen=false;}
 }
 messages.addEventListener('scroll',checkSeen);doc.addEventListener('visibilitychange',checkSeen);
 const observer=globalThis.IntersectionObserver?new IntersectionObserver(checkSeen,{root:messages,threshold:[0,.6,1]}):null;
 messages.addEventListener('touchstart',e=>{messages.dataset.touch=String(e.touches[0].clientY);},{passive:true});
 messages.addEventListener('touchend',e=>{if(messages.scrollTop===0&&e.changedTouches[0].clientY-Number(messages.dataset.touch)>70)void state.load();},{passive:true});
 let entryQuiet=false,entryQuietTimer=0;
 const quietEntry=()=>entryQuiet&&state.busy&&state.action==='entry';
 const cancelID=()=>(!quietEntry()&&state.pendingID)||state.value?.turns?.find(t=>t.attempt?.assessment_state==='pending')?.attempt.id||state.value?.turns?.find(t=>t.state==='pending')?.id;

 form.onsubmit=async e=>{
  e.preventDefault();
  if(cancelID()){await state.act('cancel','',cancelID());return;}
  if(composerMode){
   if(!input.value.trim()||state.busy)return;
   const id=composerMode,value=input.value;
   saveDraft(id,'');
   await sendAssessment('answer',value,id);
   if(!host.hidden&&(doc.activeElement===input||doc.activeElement===send))input.focus({preventScroll:true});
   return;
  }
  const draft=input.value,generation=composerGeneration;
  let attachment;try{attachment=photo.submission(draft,locale());}catch(error){status.textContent=error.message;return;}
  if(!state.signedIn||state.busy||!draft.trim())return;
  ownSend=true;follow=true;optimistic=draft;input.value='';grow();
  let success=false;try{const dispatch=()=>generation===composerGeneration?state.act('message',draft,'',attachment):false;success=attachment?await photo.dispatch(attachment,dispatch):await dispatch();}catch(error){status.textContent='Photo could not be saved. Try again.';}finally{if(generation===composerGeneration){optimistic=null;signature='';render();}}
  if(generation!==composerGeneration)return;
  if(success&&attachment&&photo.value?.request_id===attachment.request_id)photo.clear();
  if(!success&&!input.value){input.value=draft;grow();}
  if(!host.hidden&&(doc.activeElement===input||doc.activeElement===send))input.focus({preventScroll:true});
 };
 const updateSend=()=>{send.disabled=!state.signedIn||(!cancelID()&&(state.busy||!input.value.trim()));};
 const grow=()=>{input.style.height='auto';input.style.height=Math.min(input.scrollHeight,140)+'px';updateSend();};
 function saveDraft(id,value){
  const captured=owner;
  answerDrafts.set(id,value);
  void answerJournal?.set(id,value).catch(()=>{if(owner===captured){state.error='storage';render();}});
 }
 input.oninput=()=>{
  if(composerMode)saveDraft(composerMode,input.value);
  else photo.text(input.value);
  grow();
 };
 let composing=false,composerMode='',messageDraft='';
 function answerTurn(){if(!state.signedIn)return null;const t=[...coachVisibleTurns(state.value?.turns||[])].reverse().find(t=>t.kind&&!['clarification','nudge'].includes(t.kind));return t&&!t.attempt&&t.prompt&&!['pending','failed','canceled'].includes(t.state)?t:null;}
 function syncComposer(t){
  const mode=t&&!photo.value?t.id:'';
  if(mode!==composerMode){
   // Keep typing uninterrupted when a clarification or a new exercise arrives.
   if(!mode){
    input.value=photo.value?messageDraft:'';
   }else if(!composerMode&&['answer','more','cancel'].includes(state.action)){
    if(input.value)saveDraft(mode,input.value);
    else input.value=answerDrafts.get(mode)||'';
   }else{
    if(!composerMode)messageDraft=input.value;
    input.value=answerDrafts.get(mode)||'';
   }
   composerMode=mode;
   grow();
  }else if(mode&&doc.activeElement!==input){
   const value=answerDrafts.get(mode)||'';
   if(input.value!==value){input.value=value;grow();}
  }
  input.className=mode?'coach-target':'';
  if(mode&&t.language)input.setAttribute('lang',t.language);else input.removeAttribute('lang');
 }
 input.addEventListener('compositionstart',()=>{composing=true;});
 input.addEventListener('compositionend',()=>{composing=false;});
 input.addEventListener('keydown',e=>{
  if(composing||e.isComposing||e.keyCode===229||e.ctrlKey||e.altKey)return;
  if(e.key!=='Enter')return;
  if(e.metaKey){
   e.preventDefault();
   if(input.disabled||input.value.length-(input.selectionEnd-input.selectionStart)>=input.maxLength)return;
   input.setRangeText('\n',input.selectionStart,input.selectionEnd,'end');
   input.dispatchEvent(new InputEvent('input',{bubbles:true,inputType:'insertLineBreak',data:null}));
   return;
  }
  if(e.shiftKey)return;
  e.preventDefault();
  if(e.repeat||input.disabled||state.busy||cancelID()||!input.value.trim())return;
  form.requestSubmit(send);
 });
 function render(){
  title.textContent=interfaceCatalog[locale()]?.Coach||interfaceCatalog.en.Coach;
  const activeExercise=answerTurn();
  renderPhoto();syncComposer(activeExercise);
  mic.hidden=!composerMode;mic.disabled=state.busy;
  mic.title=spokenLabel(locale());mic.setAttribute('aria-label',mic.title);
  mic.dataset.spokenTurn=composerMode;
  activity.sync(owner,JSON.stringify((state.value?.turns||[]).filter(t=>t.attempt?.assessment_state==='completed').map(t=>t.attempt.id)));
  summary.textContent=l(8);refresh.textContent=l(11);const composerLabel=composerMode?coachChatLabel('answerPlaceholder',locale()):l(1);input.placeholder=composerLabel;input.setAttribute('aria-label',composerLabel);send.textContent=l(2);
  input.disabled=!state.signedIn;const pending=cancelID();send.className=pending?'coach-stop':'coach-send';send.textContent=pending?'■':'↑';send.setAttribute('aria-label',pending?({en:'Stop',de:'Stoppen',ru:'Остановить',es:'Detener',fr:'Arrêter'}[locale()]||'Stop'):l(2));updateSend();
  presets.setAttribute('aria-label',coachChatLabel('actions',locale()));
  const mediaLabel=photoLabel('camera',locale())+', '+photoLabel('photo',locale());
  menuTrigger.setAttribute('aria-label',mediaLabel);quick.setAttribute('aria-label',mediaLabel);
  const focusedCommand=quick.hidden?-1:[...quick.children].indexOf(doc.activeElement);
  const focusedPreset=doc.activeElement?.parentNode===presets?doc.activeElement.dataset.action:null;
  presets.replaceChildren(...coachQuickActions(state.value).map(a=>{
   const actionOwner=owner;
   const b=button(a.action==='progress'?coachChatLabel('progressMenu',locale()):coachQuickLabel(a.action,locale()),async()=>{
    if(owner!==actionOwner||!state.signedIn||state.busy||b.parentNode!==presets)return;
    closeMenu(false);ownSend=a.action!=='reveal';if(ownSend)follow=true;
    await state.act(a.action,a.action==='reveal'?'source':coachQuickLabel(a.action,locale()),a.turn_id);
   });
   b.dataset.action=a.action;b.disabled=!state.signedIn||state.busy;
   b.addEventListener('mousedown',event=>{if(doc.activeElement===input)event.preventDefault();});
   return b;
  }));
  quick.replaceChildren();
  for(const key of ['camera','photo']){const actionOwner=owner;const b=button(photoLabel(key,locale()),()=>{if(owner!==actionOwner||state.busy)return;closeMenu(true);openPicker(key==='camera');});b.setAttribute('role','menuitem');b.tabIndex=-1;b.disabled=!state.signedIn||state.busy;quick.append(b);}
  refresh.disabled=!state.signedIn||state.busy;
  const lastExercise=[...coachVisibleTurns(state.value?.turns||[])].reverse().find(t=>t.kind&&!['clarification','nudge'].includes(t.kind));
  const activeEarlier=lastExercise&&!lastExercise.attempt&&!coachRecentTurns([lastExercise],historyNow).length?lastExercise:null;
  if(activeEarlier){const open=button(pl('awaiting',locale()),()=>{const older=coachVisibleTurns(state.value?.turns||[]).filter(t=>!coachRecentTurns([t],historyNow).length),index=older.indexOf(activeEarlier);showEarlier=(Math.floor((older.length-index-1)/50)+1)*50;follow=false;render();[...messages.querySelectorAll('[data-turn]')].find(e=>e.dataset.turn===activeEarlier.id)?.scrollIntoView({block:'center'});});open.className='coach-active-earlier';open.dataset.action='earlier';presets.append(open);}
  presets.hidden=!state.signedIn||!presets.children.length;
  if(focusedPreset)[...presets.children].find(b=>b.dataset.action===focusedPreset)?.focus({preventScroll:true});
  menuTrigger.disabled=quick.children.length===0;if(!state.signedIn)closeMenu(false);if(!quick.hidden&&focusedCommand>=0)quick.children[focusedCommand]?.focus({preventScroll:true});
  status.textContent=state.error&&!state.value?.turns?.some(t=>t.attempt?.assessment_state==='pending')?ct('coach.error.'+state.error,locale()):'';
  if(state.error&&state.signedIn&&!state.busy)status.append(button(l(11),()=>state.load()));
  const next=JSON.stringify([quietEntry(),state.value,state.busy,state.pendingID,state.signedIn,state.error,locale(),showEarlier,checkingSession,optimistic]);if(next===signature)return;signature=next;
  const active=doc.activeElement, focusedTurn=(active?.closest?.('[data-turn]')?.dataset.turn||active?.closest?.('[data-edit-turn]')?.dataset.editTurn), selection=focusedTurn&&active.tagName==='INPUT'?[active.selectionStart,active.selectionEnd]:null;
  const expanded=[...messages.querySelectorAll?.('details[open]')||[]].map(e=>e.closest('[data-turn]')?.dataset.turn);
  const scroll=messages.scrollTop,nearBottom=messages.scrollHeight-messages.clientHeight-scroll<80;
  const nextMessages=el('div');
  const recent=coachRecentTurns(state.value?.turns||[],historyNow);
  const olderCount=coachVisibleTurns(state.value?.turns||[]).length-recent.length;
  if(olderCount){const earlier=button(pl('earlier',locale()),()=>{showEarlier=showEarlier<olderCount?showEarlier+50:0;follow=false;render();messages.scrollTop=0;});earlier.setAttribute('aria-expanded',String(showEarlier>0));earlier.className='coach-earlier';nextMessages.append(earlier);if(showEarlier){const latest=button(pl('latest',locale()),()=>{showEarlier=0;follow=true;latestScroll=true;render();});latest.className='coach-earlier';nextMessages.append(latest);}}
  const loading=checkingSession||(state.signedIn&&!state.value&&!state.error);
  if(loading){const skeleton=el('div',undefined,'coach-skeleton');skeleton.dataset.key='skeleton';skeleton.setAttribute('aria-hidden','true');for(const cls of ['','coach-user',''])skeleton.append(el('span',undefined,cls));nextMessages.append(skeleton);}
  else if(!coachVisibleTurns(state.value?.turns||[]).length&&!optimistic){const bubble=el('div',undefined,'coach-bubble coach-empty');bubble.append(el('p',state.signedIn?l(0):l(26)));nextMessages.append(bubble);}
  // Attempts are stored on their exercise, but may follow several questions.
  let response=null;
  function appendResponse(){
   if(!response)return;
   if(response.answer?.textContent)nextMessages.append(response.answer);
   nextMessages.append(response.feedback);
   response=null;
  }
  for(const turn of coachHistoryWindow(state.value?.turns||[],historyNow,showEarlier)){
   if(response&&(turn.kind!=='clarification'||Date.parse(turn.at)>response.at))appendResponse();
   if(turn.text){const user=el('div',turn.text,'coach-bubble coach-user');user.dataset.key='user:'+turn.id;if(turn.image&&Date.parse(turn.image.expires)>Date.now()){const image=el('img');image.className='coach-photo';image.src='data:image/jpeg;base64,'+turn.image.data;image.alt=photoLabel('photo',locale());const captured=owner;user.append(image,button(photoLabel('remove',locale()),()=>{if(owner===captured)void state.act('delete_image','',turn.id);}));}nextMessages.append(user);}
   let answerBubble=null,resultBubble=null;
   const bubble=el('div',undefined,'coach-bubble');bubble.dataset.turn=turn.id;bubble.dataset.key='coach:'+turn.id;
   if(coachUnread(turn))bubble.classList.add('coach-unread');
   if(hydrated&&!known.has(turn.id)&&!globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches)arriving.add(turn.id);
   if(arriving.has(turn.id))bubble.classList.add('coach-arrival');
   const exercise=turn.kind&&!['clarification','nudge'].includes(turn.kind);
   const instruction=coachShowsInstruction(turn)?el('p',coachInstruction(turn),exercise?'coach-instruction coach-support':undefined):null;
   if(instruction&&!exercise)bubble.append(instruction);
   if(turn.state==='pending'){bubble.append(checking());}
   if(turn.state==='failed'||turn.state==='canceled'){bubble.classList.add('coach-notice');bubble.append(el('p',l(turn.state==='failed'?19:20)));
    // Offer the retry inline on the latest turn instead of hiding it in the + menu.
    if(turn.id===state.value.turns.at(-1)?.id&&coachQuickActions(state.value).some(a=>a.action==='more')){const retryOwner=owner,retry=button(coachChatLabel('retry',locale()),async()=>{if(owner!==retryOwner||!state.signedIn||state.busy)return;ownSend=true;follow=true;await state.act('more',coachQuickLabel('more',locale()),'');});retry.className='coach-retry';retry.disabled=!state.signedIn||state.busy;bubble.append(retry);}}
   if(exercise){
    const presentation=coachExerciseStatus(turn);
    const masked=!sessionAnswers.has(turn.attempt?.id)&&coachMasksAnswer(turn,state.value.turns);
    const card=el('section',undefined,'coach-exercise');card.setAttribute('aria-label',target(turn.target));
    if(instruction)card.append(instruction);
    const prompt=el('p',turn.prompt,'coach-prompt coach-target'),word=turn.target_text;if(turn.language)prompt.setAttribute('lang',turn.language);
    if((turn.original_kind||turn.kind)==='context_translation'&&typeof word==='string'&&word&&turn.prompt?.split(word).length===2){
     const index=turn.prompt.indexOf(word);
     prompt.replaceChildren(el('span',turn.prompt.slice(0,index)),el('strong',word),el('span',turn.prompt.slice(index+word.length)));
    }else if(turn.prompt?.includes('___')){
     const parts=turn.prompt.split('___');
     prompt.replaceChildren(el('span',parts[0]));
     for(const part of parts.slice(1))prompt.append(el('span','___','coach-blank'),el('span',part));
    }
    card.append(prompt);
    const controls=el('div',undefined,'coach-exercise-actions');
    if(turn===activeExercise){
     const captured=owner;
     const skip=button(l(4),()=>{
      if(owner!==captured||state.busy||answerTurn()?.id!==turn.id)return;
      input.focus({preventScroll:true});
      void sendAssessment('skip','',turn.id);
     });
     skip.className='coach-skip';skip.disabled=state.busy;controls.append(skip);
    }
    const sourceLabel=coachSourceLabel(turn.source_id,locale());
    if(sourceLabel&&(turn.source_reveals||(turn.attempt&&!masked&&presentation!=='working'))){
     const href=coachSourceLink(turn.source_id,turn.source);
     if(href){const reference=el('details',undefined,'coach-source'),toggle=el('summary','⋯'),panel=el('div',undefined,'coach-source-panel');
      toggle.setAttribute('aria-label',coachChatLabel('sourceActions',locale()));
      toggle.onclick=event=>{for(const menu of messages.querySelectorAll('.coach-source[open]'))if(menu!==event.currentTarget.parentNode)menu.open=false;};
      reference.ontoggle=event=>{
       const menu=event.currentTarget;
       if(menu.open)menu.querySelector('.coach-source-panel').scrollIntoView({block:'nearest'});
      };
      const link=el('a',ct('coach.openSource',locale()));link.href=href;link.dataset.coachSource=turn.id;link.onclick=()=>{returnSource=turn.id;};
      panel.append(el('small',sourceLabel),link);reference.append(toggle,panel);controls.append(reference);
     }
    }

    if(controls.children.length)card.append(controls);
    if(typeof turn.clue==='string'&&turn.clue&&!coachInstruction(turn)?.includes(turn.clue)){const clue=el('p',turn.clue,'coach-clue coach-support');if(turn.clue_language)clue.setAttribute('lang',turn.clue_language);card.append(clue);}
    if(!turn.attempt){
     if(answerJournal&&!draftRestores.has(turn.id)){const captured=owner;draftRestores.add(turn.id);void answerJournal.restore(turn.id).then(()=>{if(owner===captured&&!answerDrafts.has(turn.id)&&answerJournal.has(turn.id)){answerDrafts.set(turn.id,answerJournal.get(turn.id));signature='';render();}}).catch(()=>{if(owner===captured){state.error='storage';render();}});}
    }else if(masked){
     const reveal=button(coachChatLabel('answer',locale()),()=>state.act('reveal','answer',turn.id));reveal.disabled=state.busy;card.append(reveal);
    }else{
     const a=turn.attempt, pending=a.assessment_state&&a.assessment_state!=='completed';
     const feedback=pending?ct('coach.assessment.'+a.assessment_state,locale()):a.assessment&&!a.excluded&&!a.reviewed_at?(a.assessment.verdict==='correct'?l(13):ct('coach.'+a.assessment.verdict,locale())):l(a.excluded?17:({correct:13,wrong:14,ambiguous:15,skipped:16}[a.outcome]||15));
     answerBubble=el('div',a.answer,'coach-bubble coach-user coach-answer coach-target');if(turn.language)answerBubble.setAttribute('lang',turn.language);answerBubble.dataset.key='answer:'+turn.id;
     answerBubble.dataset.label=ct('coach.yourAnswer',locale());
     resultBubble=el('div',undefined,'coach-bubble coach-assessment coach-'+presentation);resultBubble.dataset.key='assessment:'+turn.id;
     resultBubble.append(a.assessment_state==='pending'?(state.error?el('p',ct('coach.error.'+state.error,locale())):checking()):el(pending||a.outcome==='ambiguous'?'p':'strong',feedback));

     if(a.id&&a.outcome!=='skipped'&&!['pending','completed'].includes(a.assessment_state)){
      const retryOwner=owner,expectedAttemptID=a.id;
      const recheck=button(ct('coach.assessment.recheck',locale()),()=>{
       if(owner!==retryOwner||state.busy||state.value?.turns.find(t=>t.id===turn.id)?.attempt?.id!==expectedAttemptID)return;
       if(window.confirm(ct('coach.assessment.confirm',locale())))void sendAssessment('recheck','',turn.id,expectedAttemptID);
      });
      recheck.disabled=state.busy;
      if(['failed','canceled'].includes(a.assessment_state)){
       recheck.className='coach-retry';resultBubble.append(recheck);
      }else{
       const menu=el('details',undefined,'coach-secondary');menu.append(el('summary','•••'),recheck);resultBubble.append(menu);
      }
     }
     if(a.assessment?.corrected_answer&&a.assessment.verdict!=='correct'){const fix=el('p',a.assessment.corrected_answer,'coach-target');if(turn.language)fix.setAttribute('lang',turn.language);resultBubble.append(fix);}
     if(a.assisted)resultBubble.append(el('small',l(21)));
     if(turn.explanation&&!pending){
      const prefix=feedback+'. ';
      const explanation=turn.explanation.startsWith(prefix)?turn.explanation.slice(prefix.length):turn.explanation;
      if(explanation&&explanation!==feedback+'.')resultBubble.append(el('p',explanation,'coach-explanation'));
     }
    }
    bubble.append(card);
   }

   if(!turn.attempt&&turn.source_reveals&&turn.quote){const hint=el('div',undefined,'coach-hint');hint.append(el('small',coachQuickLabel('reveal',locale())),el('p',turn.quote,'coach-quote coach-target'));if(turn.explanation)hint.append(el('p',turn.explanation));bubble.append(hint);}
   nextMessages.append(bubble);
   if(resultBubble)response={answer:answerBubble,feedback:resultBubble,at:Date.parse(turn.attempt.at)};
  }
  appendResponse();
  if(state.busy&&state.pendingID&&optimistic&&!(state.value?.turns||[]).some(t=>t.id===state.pendingID)){const user=el('div',optimistic,'coach-bubble coach-user');user.dataset.key='user:'+state.pendingID;nextMessages.append(user);}
  if(state.busy&&!quietEntry()&&!state.value?.turns?.some(t=>t.state==='pending'||t.attempt?.assessment_state==='pending')){
   const busy=el('div',undefined,'coach-bubble coach-typing');
   busy.append(state.action==='more'?ct('coach.next',locale()):checking());
   nextMessages.append(busy);
  }
  // Reconcile stable keyed bubbles: refreshing/pending state must not replay
  // every entry animation or discard the currently edited input.
  nextMessages.className=messages.className;nextMessages.setAttribute('role','log');nextMessages.setAttribute('aria-live','polite');
  const handlers=[...nextMessages.querySelectorAll('input')].map(e=>({oninput:e.oninput,onkeydown:e.onkeydown,value:e.value}));
  reconcileDOM(messages,nextMessages);
  [...messages.querySelectorAll('input')].forEach((e,i)=>{e.oninput=handlers[i]?.oninput;e.onkeydown=handlers[i]?.onkeydown;if(handlers[i]&&e.value!==handlers[i].value)e.value=handlers[i].value;});
  for(const row of messages.children){if(expanded.includes(row.dataset?.turn))for(const d of row.querySelectorAll?.('details')||[])d.open=true;if(selection&&(row.dataset?.turn||row.dataset?.editTurn)===focusedTurn){const field=row.querySelector('input');if(field&&!field.disabled){field.focus({preventScroll:true});field.setSelectionRange(...selection);}}}
  messages.scrollTop=scroll;
  const revision=JSON.stringify(coachVisibleTurns(state.value?.turns||[]).map(t=>[t.id,t.state,t.message,t.prompt,t.attempt?.id,t.attempt?.assessment_state]));
  const changedMessages=revision!==messageRevision;messageRevision=revision;
  const shouldScroll=!!state.value&&(!hydrated||ownSend||latestScroll||(changedMessages&&follow&&nearBottom));
  if(shouldScroll)(globalThis.requestAnimationFrame||setTimeout)(()=>{if(!host.hidden&&(ownSend||follow))bottom();});
  ownSend=false;latestScroll=false;
  observedHeight=messages.scrollHeight;
  contentObserver?.disconnect();contentObserver?.observe(messages);for(const row of messages.children)contentObserver?.observe(row);
  turnCount=state.value?.turns?.length||0;
  if(state.value){hydrated=true;known=new Set(state.value.turns.map(t=>t.id));}
  updateJump();
  observer?.disconnect();for(const row of messages.querySelectorAll('[data-turn]'))observer?.observe(row);
  (globalThis.requestAnimationFrame||setTimeout)(checkSeen);
  resize();
  profileContent.replaceChildren(el('p',ct('coach.scope',locale())));
  for(const o of state.value?.observations||[]){const row=el('div',undefined,'coach-observation');row.append(el('strong',target(o.target)+' · '+o.language),el('p',`${l(23)}: ${o.count} · ${l(22)}: ${o.distinct_examples}`),el('small',`${l(13)}: ${o.correct} · ${l(14)}: ${o.needs_practice} · ${l(21)}: ${o.assisted} · ${l(24)}`));profileContent.append(row);}
  if(!state.value?.observations?.length)profileContent.append(el('p',l(9)));
  for(const turn of state.value?.turns||[]){if(!turn.attempt)continue;
   const review=el('details'),label=el('summary',turn.prompt);review.append(label,el('p',turn.attempt.answer));
   for(const [value,i] of [['excluded',28],['correct',29],['wrong',30]]){const b=button(l(i),()=>state.act('review',value,turn.id));b.disabled=state.busy||!!turn.attempt.assessment_state&&turn.attempt.assessment_state!=='completed';review.append(b);}profileContent.append(review);
  }
  profileContent.append(button(l(25),()=>account('de')));
  const reset=button(l(12),()=>{if(window.confirm(l(31)))state.act('reset');});reset.disabled=!state.signedIn||state.busy;profileContent.append(reset);
 }
 function closeSources(focus=false){for(const menu of messages.querySelectorAll('.coach-source[open]')){menu.open=false;if(focus)menu.querySelector('summary')?.focus({preventScroll:true});}}
 doc.addEventListener('keydown',event=>{if(event.key==='Escape'&&messages.querySelector('.coach-source[open]')){event.preventDefault();closeSources(true);}});
 doc.addEventListener('click',event=>{for(const menu of messages.querySelectorAll('.coach-source[open]'))if(!menu.contains(event.target)){const focused=menu.contains(doc.activeElement);menu.open=false;if(focused)menu.querySelector('summary')?.focus({preventScroll:true});}});
 doc.addEventListener('visibilitychange',()=>{if(doc.visibilityState==='visible')enter();else entered=false;});
 render();
 async function enter(){
  if(host.hidden||!state.signedIn){entered=false;return;}
  if(doc.visibilityState!=='visible')return;
  activity.refresh();
  if(entered)return state.load();
  entered=true;
  const generation=composerGeneration;
  const current=()=>generation===composerGeneration&&entered&&!host.hidden&&doc.visibilityState==='visible';
  // Another client may have answered or started an exercise since the last visit.
  if(!await state.load()||!current()||!state.value||state.error)return;
  const day=new Intl.DateTimeFormat('en-CA',{year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date());
  const key=owner+':'+day;
  if(!entryDays.has(key)){
   entryDays.add(key);
   entryQuiet=true;clearTimeout(entryQuietTimer);
   entryQuietTimer=setTimeout(()=>{entryQuiet=false;signature='';render();},700);
   if(!await state.act('entry')||!current())return;
  }
  // Daily entry may have supplied a new prompt or simply returned saved history.
  resumePractice();
 }
 return {identity(session,options={}){spoken.identity(session);const id=session?.user?.id||null;checkingSession=!!options.checking&&!id;if(id!==owner){composerGeneration++;resizeGrowth=false;observedHeight=0;optimistic=null;composing=false;closeMenu(false);owner=id;void photo.identity(id).catch(()=>{if(owner===id)status.textContent='Photo draft could not be restored.';});replacePickers();answerJournal?.identity(id);draftRestores.clear();input.value='';composerMode='';messageDraft='';answerDrafts.clear();sessionAnswers.clear();signature='';returnSource=null;hydrated=false;showEarlier=false;follow=true;known.clear();seeing.clear();entered=false;}state.identity(session);enter();},route(){if(!host.hidden&&!wasVisible){historyNow=Date.now();showEarlier=false;hydrated=false;follow=true;signature='';render();}wasVisible=!host.hidden;if(host.hidden){entered=false;closeMenu(false);spoken.close();}resize();enter();if(!host.hidden&&returnSource){const link=[...messages.querySelectorAll('[data-coach-source]')].find(e=>e.dataset.coachSource===returnSource);link?.closest('details')?.setAttribute('open','');link?.focus({preventScroll:true});}},localize(){signature='';render();grow();}};
}
