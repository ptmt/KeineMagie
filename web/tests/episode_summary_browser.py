"""Summary admission regressions: real UI, synthetic promises and intercepted local assets."""
from pathlib import Path
from urllib.parse import urlsplit
import json, os, mimetypes
from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]
ORIGIN = 'http://localhost:8123'
def fixture(route):
 path=urlsplit(route.request.url).path
 if not route.request.url.startswith(ORIGIN+'/'):
  route.abort(); return
 if path=='/harness':
  route.fulfill(content_type='text/html',body='<!doctype html><html lang="en"><div id="host"></div></html>'); return
 target=(ROOT/path.lstrip('/')).resolve()
 if target.parent==ROOT and target.is_file():
  route.fulfill(content_type='text/javascript',body=target.read_text()); return
 route.abort()

receipts=[]
try:
 with sync_playwright() as p:
  for engine in os.environ.get('SUMMARY_BROWSER_ENGINES','chromium,webkit').split(','):
   try: browser=getattr(p,engine).launch()
   except Exception as error:
    receipts.append({'engine':engine,'launch_error':str(error).split('Call log:')[0]});continue
   page=browser.new_page(); errors=[]
   page.on('pageerror',lambda e:errors.append(str(e)))
   page.route('**/*',fixture)
   page.goto(ORIGIN+'/harness')
   page.evaluate('''async()=>{
    const {setInterfaceLanguage}=await import('/i18n.mjs');window.setLanguage=setInterfaceLanguage;setLanguage('en');
    window.messages=(await import('/episode-i18n.mjs')).episodeMessages;
    const {createEpisodeView}=await import('/episode-view.mjs');
    window.calls=[];window.config={};window.sequence=0;
    const api={request:async(path,options={})=>{
     calls.push({path,method:options.method,body:options.body});
     if(options.method==='POST'){
      if(config.defer)return await new Promise((resolve,reject)=>{window.resolvePost=resolve;window.rejectPost=reject});
      if(config.postError)throw Object.assign(new Error('synthetic admission error'),config.postError);
      return {state:'pending'};
     }
     if(path.endsWith('/summary')&&config.continuation){
      config.reads=(config.reads||0)+1;
      return {job_state:'completed',state:'attention',error_code:'summary_outcome_unknown',continuation_token:(config.reads===1?'b':'c').repeat(64),...(config.changed&&config.reads>1?{job_state:'queued'}:{})};
     }
     if(path.endsWith('/summary')&&config.final)return {state:'attention',error_code:'summary_outcome_unknown',final_reduction_token:'f'.repeat(64)};
     if(path.endsWith('/summary')){if(config.noOffer)return {state:'attention',error_code:'summary_invalid_output'};config.offerReads=(config.offerReads||0)+1;if(config.offerReads===1){if(config.statusError)throw new Error('synthetic status failure');if(config.deferStatus)return await new Promise(resolve=>{window.resolveStatus=resolve});return {state:'attention',error_code:'summary_invalid_output',recovery_token:'a'.repeat(64)};}if(config.offerError)throw Object.assign(new Error('synthetic offer'),config.offerError);if(config.deferOffer)return await new Promise(resolve=>{window.resolveOffer=resolve});return {state:'attention',error_code:'summary_invalid_output',recovery_token:'a'.repeat(64)};}
     if(path.endsWith('/analysis')){if(config.getError)throw Object.assign(new Error('synthetic GET'),config.getError);return {state:'pending'};}
     if(path.includes('/profiles/'))return {cefr:'unknown'};
     if(config.vocabularyError)throw new Error('synthetic vocabulary GET');
     return {items:[]};
    }};
    window.reader=createEpisodeView({api,refresh:async()=>{if(config.refreshError)throw new Error('synthetic refresh');}});
    reader.identity({user:{id:'owner-a'},csrf_token:'synthetic'});
    window.mount=(change={},settings={})=>{config=settings;window.job={id:'synthetic-'+(++sequence),title:'Synthetic episode',state:'completed',source_language:'de',target_language:'en',segments:[{text:'Hallo',translation:'Hello',start:0,end:1}],...change};reader.render(document.getElementById('host'),job);};
    window.posts=()=>calls.filter(c=>c.method==='POST').length;
    mount({}, {postError:{status:409,code:'summary_transcript_required'}});
   }''')
   def ready(): page.wait_for_function("!document.querySelector('#episode-summary').textContent.includes(messages[document.documentElement.lang]?.loading || 'Loading…')")
   def mount(change=None,config=None):
    page.evaluate('([job,config])=>mount(job,config)',[change or {},config or {}]); ready()
   def click():
    page.locator('#episode-summary button:enabled').last.click()
    page.wait_for_function("!document.querySelector('#episode-summary button:disabled') || document.querySelector('#episode-summary').textContent.includes(messages.en.summaryRunning)")
   ready()
   for language in ['en','de','ru','es','fr']:
    page.evaluate('(language)=>setLanguage(language)',language)
    before=page.evaluate('posts()')
    mount({'summary':{'state':'attention','error_code':'summary_input_rejected'}})
    text=page.locator('#episode-summary').inner_text()
    assert page.evaluate('(language)=>messages[language].summaryInputRejected',language) in text,'local failure needs actionable no-send copy'
    assert page.evaluate('(language)=>messages[language].summaryOutcomeUnknown',language) not in text,'local failure must not claim unknown paid outcome'
    assert page.evaluate('posts()')==before,'rendering local failure must not send'
   page.evaluate("setLanguage('en')")
   live={'state':'failed','error_code':'provider_outcome_uncertain','error':'Summary-only admission rejected','translation_pending':True,'summary':{'state':'pending'},'coverage':{'recognized_segments':1848,'translated_segments':1848,'favorite_passages':7},'segments':[{'text':f'Quelle {i}','translation':f'Translation {i}','start':i,'end':i+1} for i in range(1848)]}
   before=page.evaluate('posts()');mount(live)
   assert page.locator('#episode-summary button:enabled').count()==1,'live terminal pending summary must offer explicit recovery'
   assert page.evaluate('messages.en.summaryRunning') not in page.locator('#episode-summary').inner_text(),'failed summary is not running'
   assert page.evaluate('messages.en.summaryStopped') in page.locator('.episode-header').inner_text()
   assert page.evaluate('posts()')==before,'render must never POST'
   for language in ['en','de','ru','es','fr']:
    page.evaluate('(lang)=>{setLanguage(lang);reader.localize()}',language)
    assert page.evaluate('(lang)=>messages[lang].summaryStopped',language) in page.locator('.episode-header').inner_text()
    assert page.locator('#episode-summary button:enabled').count()==1
   page.evaluate("setLanguage('en');reader.localize()")
   assert page.evaluate('posts()')==before,'localize must never POST'
   assert page.evaluate('job.coverage.favorite_passages')==7
   snapshot=page.evaluate('JSON.stringify(job)')
   page.locator('#episode-summary button:enabled').click()
   page.get_by_text('Creating summary…',exact=True).wait_for()
   assert page.evaluate('JSON.stringify(job)')==snapshot,'no source metadata wipes'
   assert page.evaluate('posts()')==before+1
   assert page.evaluate('job.summary.state')=='pending','source metadata must not be mutated'
   for state in ['queued','fetching','transcribing','translating']:
    mount({**live,'state':state})
    assert page.locator('#episode-summary button:enabled').count()==0,state
    assert page.evaluate('messages.en.summaryRunning') in page.locator('#episode-summary').inner_text()
   mount(config={'postError':{'status':409,'code':'summary_transcript_required'}});click()
   assert page.locator('#episode-summary').inner_text().find('complete transcript') >= 0, 'POST must show typed create error'
   assert page.get_by_text('Could not load. Try again.',exact=True).count()==0, 'POST is not a load failure'
   for code,key in [('summary_existing_episode','summaryExistingEpisode'),('summary_queue_full','summaryCapacity'),('summary_storage_unavailable','summaryStorage'),('summary_attention','summaryAttention'),('summary_connection_required','summaryConnection')]:
    mount(config={'postError':{'code':code,'status':409}})
    page.locator('#episode-summary button:enabled').click()
    page.wait_for_function('(key)=>document.querySelector("#episode-summary").textContent.includes(messages.en[key])',arg=key)
   for language in ['en','de','ru','es','fr']:
    page.evaluate('(lang)=>{setLanguage(lang);reader.localize()}',language)
    expected=page.evaluate('(lang)=>messages[lang].summaryConnection',language)
    assert expected in page.locator('#episode-summary').inner_text()
   page.evaluate("setLanguage('en');reader.localize()")
   mount(config={'postError':{}})
   page.locator('#episode-summary button:enabled').click()
   page.get_by_text(page.evaluate('messages.en.summaryCreateUnknown'),exact=True).wait_for()
   assert page.locator('#episode-summary button:enabled').count()==0,'unconfirmed POST cannot be sent again'
   mount({**live},{'getError':{'code':'analysis_checkpoint_unavailable','status':503}})
   assert page.locator('#episode-summary button:enabled').filter(has_text='Continue summary').count()==1, 'independent summary must survive analysis GET error'
   assert page.evaluate('messages.en.analysisStorage') in page.locator('#episode-summary').inner_text()
   before=page.evaluate('posts()');page.get_by_role('button',name='Try again',exact=True).click()
   ready();assert page.evaluate('posts()')==before,'GET retry cannot POST'
   before=page.evaluate('posts()');page.locator('#episode-summary button:enabled').filter(has_text='Continue summary').click()
   page.get_by_text('Creating summary…',exact=True).wait_for()
   assert page.evaluate('posts()')==before+1
   for change in [{'segments':[]},{'segments':[{'text':'Hallo','translation':''}]},{'state':'transcribing'},{'error_code':'provider_invalid_output'},{'summary':{'state':'generating'}},{'summary':{'state':'attention','error_code':'summary_outcome_unknown'}},{'summary':{'state':'attention','error_code':'summary_invalid_output'}}]:
    mount({'state':'failed','error_code':'provider_outcome_uncertain',**change})
    assert page.locator('#episode-summary button:enabled').count()==0,change
   before=page.evaluate('posts()')
   double={'state':'failed','error_code':'provider_outcome_uncertain','translation_pending':True,'segments':[{'text':'Hallo','start':0,'end':1}], 'summary':{'state':'attention','error_code':'summary_outcome_unknown'}}
   action=page.locator('#episode-summary-recover')
   summary=page.locator('#episode-summary')
   for language in ['de','ru','es','fr','en']:
    page.evaluate('(lang)=>setLanguage(lang)',language)
    copy=page.evaluate('(lang)=>messages[lang]',language)
    mount(double)
    assert not action.count(),'ordinary token cannot authorize unknown outcome'
    assert copy['summaryOutcomeUnknown'] in summary.inner_text()
    mount(double,{'final':True})
    assert action.is_enabled()
    assert copy['summaryOutcomeUnknown'] not in summary.inner_text(),language
    assert copy['summaryFinalAvailable'] in summary.inner_text()
    dialogs=[]
    page.once('dialog',lambda dialog:(dialogs.append(dialog.message),dialog.dismiss()))
    action.click()
    assert dialogs==[copy['summaryFinalConsent']]
    assert page.evaluate('posts()')==before and action.is_enabled()
    assert copy['summaryFinalAvailable'] in summary.inner_text()
   assert 'charged twice' in dialogs[0]
   page.once('dialog',lambda dialog:dialog.accept());action.click()
   assert page.evaluate('posts()')==before+1
   assert page.evaluate("calls.filter(c=>c.method==='POST').at(-1).body")=={'final_reduction_token':'f'*64,'confirm_duplicate_quota':True,'accept_additional_usage':True}
   before=page.evaluate('posts()')
   partial={'summary':{'state':'attention','error_code':'summary_outcome_unknown'}}
   for language in ['de','ru','es','fr','en']:
    page.evaluate('(lang)=>setLanguage(lang)',language)
    copy=page.evaluate('(lang)=>messages[lang]',language)
    mount(partial,{'continuation':True})
    assert action.count()==1 and action.is_enabled() and action.inner_text()==copy['summaryContinue'], language
    assert copy['notGenerated'] not in summary.inner_text() and copy['summaryOutcomeUnknown'] not in summary.inner_text()
    dialogs=[]
    page.once('dialog',lambda dialog:(dialogs.append(dialog.message),dialog.dismiss()))
    action.click()
    assert dialogs==[copy['summaryContinuationConsent']] and page.evaluate('posts()')==before
   mount(partial,{'continuation':True,'changed':True})
   action.click()
   assert not action.count() and page.evaluate('posts()')==before
   mount(partial,{'continuation':True})
   page.once('dialog',lambda dialog:dialog.accept());action.click()
   assert page.evaluate('posts()')==before+1
   assert page.evaluate("calls.filter(c=>c.method==='POST').at(-1).body")=={'continuation_token':'c'*64,'confirm_duplicate_quota':True,'accept_additional_usage':True}
   before=page.evaluate('posts()');mount(config={'refreshError':True})
   assert page.evaluate('posts()')==before,'mount must never POST'
   page.locator('#episode-summary button:enabled').click();page.get_by_text('Creating summary…',exact=True).wait_for()
   assert page.get_by_text('Could not load. Try again.',exact=True).count()==0,'refresh exception must not relabel admitted POST'
   assert page.locator('#episode-summary button:enabled').count()==0
   mount(config={'vocabularyError':True})
   assert page.get_by_text('Could not load. Try again.',exact=True).count()>=1,'unrelated GET error remains a load error'
   mount(config={'defer':True});page.locator('#episode-summary button:enabled').click()
   page.evaluate("reader.identity({user:{id:'owner-b'},csrf_token:'synthetic'});mount();resolvePost({state:'pending'})")
   ready();assert 'Creating summary' not in page.locator('#episode-summary').inner_text(),'stale POST must not mutate new owner'
   mount(config={'defer':True});page.locator('#episode-summary button:enabled').click()
   page.evaluate("reader.identity({user:{id:'owner-c'},csrf_token:'synthetic'});mount();rejectPost(Object.assign(new Error('old owner'),{code:'summary_queue_full',status:429}))")
   ready();assert 'queue' not in page.locator('#episode-summary').inner_text().lower(),'stale error must not mutate new owner'
   before=page.evaluate('posts()')
   mount()
   page.evaluate("reader.render(document.getElementById('host'),{...job,summary:{state:'attention',error_code:'summary_invalid_output'}})")
   page.evaluate('()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))')
   assert page.locator('#episode-summary-recover').count()==1,'a newly rejected first attempt needs a fresh read-only eligibility check'
   assert page.evaluate('posts()')==before
   mount({'summary':{'state':'attention','error_code':'summary_invalid_output'}},{'deferStatus':True})
   page.evaluate("config.noOffer=true;reader.render(document.getElementById('host'),{...job,updated_at:'synthetic-new-receipt'});resolveStatus({recovery_token:'a'.repeat(64)})")
   page.evaluate('()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))')
   assert page.locator('#episode-summary-recover').count()==0,'new terminal receipt must supersede old eligibility'
   assert page.evaluate('messages.en.summaryStatusUnavailable') not in page.locator('#episode-summary').inner_text(),'superseded read cancellation must not replace fresh status'
   mount({'summary':{'state':'attention','error_code':'summary_invalid_output'}},{'noOffer':True})
   assert page.locator('#episode-summary-recover').count()==0, 'a denied recovery offer must not allow a paid retry'
   assert page.evaluate('messages.en.summaryInvalid') in page.locator('#episode-summary').inner_text()
   assert page.evaluate('messages.en.summaryRecoveryUnavailable') in page.locator('#episode-summary').inner_text()
   for language in ['en','de','ru','es','fr']:
    page.evaluate('(lang)=>{setLanguage(lang);reader.localize()}',language)
    assert page.evaluate('(lang)=>messages[lang].summaryInvalid',language) in page.locator('#episode-summary').inner_text()
    assert page.locator('#episode-summary-recover').count()==0
   page.evaluate("setLanguage('en');reader.localize()")
   assert page.evaluate('posts()')==before,'read-only eligibility cannot POST'
   mount({'summary':{'state':'attention','error_code':'summary_invalid_output'}},{'statusError':True})
   assert page.locator('#episode-summary-recover').count()==0,'failed status read is not permission'
   page.get_by_text(page.evaluate('messages.en.summaryStatusUnavailable'),exact=True).wait_for()
   page.get_by_role('button',name=page.evaluate('messages.en.summaryRefreshStatus'),exact=True).click()
   page.locator('#episode-summary-recover:enabled').wait_for()
   assert page.evaluate('posts()')==before,'status refresh is GET-only'
   mount({'summary':{'state':'attention','error_code':'summary_invalid_output'}},{'deferStatus':True})
   assert page.locator('#episode-summary-recover').count()==0,'pending status is not permission'
   page.evaluate("reader.identity({user:{id:'status-next-owner'},csrf_token:'synthetic'});mount({summary:{state:'attention',error_code:'summary_invalid_output'}},{noOffer:true});resolveStatus({recovery_token:'a'.repeat(64)})")
   ready();assert page.locator('#episode-summary-recover').count()==0,'stale read cannot enable replacement owner'
   assert page.evaluate('posts()')==before
   mount({'summary':{'state':'attention','error_code':'summary_invalid_output'}})
   assert page.locator('#episode-summary button:enabled').count()==1,'completed invalid output needs explicit cost-consent recovery action'
   assert page.evaluate('posts()')==before,'opening rejected summary cannot send'
   for language in ['en','de','ru','es','fr']:
    page.evaluate('(lang)=>{setLanguage(lang);reader.localize()}',language)
    expected=page.evaluate('(lang)=>messages[lang].summaryRecoveryConsent',language)
    dialogs=[]
    page.once('dialog',lambda dialog:(dialogs.append(dialog.message),dialog.dismiss()))
    page.locator('#episode-summary button:enabled').focus()
    page.keyboard.press('Enter')
    page.wait_for_function("!document.querySelector('#episode-summary button').disabled")
    assert dialogs==[expected],'localized explicit usage consent'
    assert page.locator('#episode-summary button').evaluate('(button)=>document.activeElement===button'), 'Recovery cancel must restore keyboard focus to its action'
    assert page.evaluate('posts()')==before,'keyboard cancellation cannot POST'
   page.evaluate("setLanguage('en');reader.localize()")
   assert page.evaluate('posts()')==before,'declining consent cannot send'
   page.once('dialog',lambda dialog:dialog.accept())
   page.locator('#episode-summary button:enabled').click()
   page.get_by_text('Creating summary…',exact=True).wait_for()
   assert page.evaluate('posts()')==before+1
   assert page.evaluate("calls.filter(c=>c.method==='POST').at(-1).body") == {'recovery_token':'a'*64,'accept_additional_usage':True}
   before=page.evaluate('posts()')
   mount({'summary':{'state':'attention','error_code':'summary_invalid_output'}},{'deferOffer':True})
   page.locator('#episode-summary button:enabled').click()
   page.evaluate("reader.identity({user:{id:'owner-after-offer'},csrf_token:'synthetic'});mount();resolveOffer({recovery_token:'a'.repeat(64)})")
   ready();assert page.evaluate('posts()')==before,'late recovery offer cannot prompt or send for replacement owner'
   # Delayed offers must not recover focus or authorize a POST in another view.
   recovery={'summary':{'state':'attention','error_code':'summary_invalid_output'}}
   stale_dialogs=[]
   def reject_stale_dialog(dialog):
    stale_dialogs.append(dialog.message);dialog.accept()
   page.on('dialog',reject_stale_dialog)
   for transition in ['owner','job','route','route-return','section','host']:
    mount(recovery,{'deferOffer':True})
    page.evaluate('()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))')
    before=page.evaluate('posts()')
    page.locator('#episode-summary-recover').focus();page.keyboard.press('Enter')
    page.wait_for_function("typeof resolveOffer==='function'")
    page.evaluate('''transition=>{
     if(transition==='owner'){reader.identity({user:{id:'replacement-owner'},csrf_token:'synthetic'});mount({summary:{state:'attention',error_code:'summary_invalid_output'}});}
     if(transition==='job')mount({summary:{state:'attention',error_code:'summary_invalid_output'}});
     if(transition==='route'){history.pushState({},'', '/elsewhere');reader.routeChanged();}
     if(transition==='route-return'){const url=location.href;history.replaceState(history.state,'','/elsewhere');reader.routeChanged();history.replaceState(history.state,'',url);reader.routeChanged();}
     if(transition==='section')document.querySelector('#episode-tab-transcript').click();
     if(transition==='host'){const next=document.createElement('div');document.getElementById('host').replaceWith(next);next.id='host';reader.render(next,job);}
     const sentinel=document.createElement('button');sentinel.id='destination';sentinel.textContent='Destination';document.body.append(sentinel);sentinel.focus();
     resolveOffer({recovery_token:'a'.repeat(64)});delete window.resolveOffer;
    }''',transition)
    page.evaluate('()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))')
    assert not stale_dialogs, f'{transition}: stale offer must not prompt'
    assert page.evaluate('posts()')==before, f'{transition}: no stale POST'
    assert page.locator('#destination').evaluate('(button)=>document.activeElement===button'),f'{transition}: do not steal destination focus'
    page.evaluate("document.getElementById('destination').remove();history.replaceState({},'', '/harness')")
   page.remove_listener('dialog',reject_stale_dialog)
   before=page.evaluate('posts()')
   mount(recovery,{'offerError':{'status':503,'code':'summary_connection_required'}})
   page.locator('#episode-summary-recover').focus();page.keyboard.press('Enter')
   page.get_by_text(page.evaluate('messages.en.summaryConnection'),exact=True).wait_for()
   assert page.locator('#episode-summary-recover').evaluate('(button)=>!button.disabled&&document.activeElement===button'),'offer failure restores enabled action focus'
   assert page.evaluate('posts()')==before,'offer failure cannot POST'
   mount(recovery,{'deferOffer':True})
   page.evaluate('()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))')
   page.locator('#episode-summary-recover').focus();page.keyboard.press('Enter')
   page.wait_for_function("typeof resolveOffer==='function'")
   page.locator('#episode-tab-summary').focus()
   page.once('dialog',lambda dialog:dialog.dismiss())
   page.evaluate("resolveOffer({recovery_token:'a'.repeat(64)});delete window.resolveOffer")
   page.wait_for_function("!document.querySelector('#episode-summary-recover').disabled")
   assert page.locator('#episode-tab-summary').evaluate('(button)=>document.activeElement===button'),'cancel must not steal deliberately moved focus'
   assert page.evaluate('posts()')==before
   # A stale/rejected offer is not an unknown paid send. Fresh GET may offer
   # another explicit attempt; the previous POST must not disable it forever.
   mount(recovery,{'postError':{'status':409,'code':'summary_recovery_not_permitted'}})
   before=page.evaluate('posts()')
   page.once('dialog',lambda dialog:dialog.accept())
   page.locator('#episode-summary-recover').click()
   page.wait_for_function("!document.querySelector('#episode-summary-recover').disabled")
   assert page.evaluate('posts()')==before+1,'refused admission must not auto-POST'
   assert page.evaluate('config.offerReads')>=3,'refused stale consent needs a read-only refresh'
   assert not errors,errors
   # Exercise the real app's injected status renderer and counts-only library row.
   app_page=browser.new_page();app_errors=[];app_calls=[]
   app_page.on('pageerror',lambda e:app_errors.append(str(e)))
   app_job={**live,'id':'Synthetic_Live_Summary','title':'Synthetic live summary'}
   app_offer=True
   def app_fixture(route):
    path=urlsplit(route.request.url).path
    if not route.request.url.startswith(ORIGIN+'/'):route.abort();return
    if path.startswith('/v1/'):
     app_calls.append((route.request.method,path))
     body={};status=200
     if path=='/v1/web/config':body={'apple_available':True}
     elif path=='/v1/web/session':body={'user':{'id':'synthetic-app-owner'},'csrf_token':'fixture','provider':{'connected':True,'selected_model':'fixture'}}
     elif path=='/v1/podcasts':body={'items':[{**app_job,'segments':[]}],'worker_available':True}
     elif path in ['/v1/translations','/v1/podcasts/subscriptions']:body={'items':[]}
     elif path=='/v1/podcasts/'+app_job['id']:body=app_job
     elif path.endswith('/summary') and app_job['state']=='completed' and app_job['summary'].get('error_code')=='summary_outcome_unknown':body={**app_job['summary'],'job_state':'completed','continuation_token':'b'*64}
     elif path.endswith('/summary') and app_job['summary'].get('error_code')=='summary_outcome_unknown':body={**app_job['summary'],'final_reduction_token':'f'*64}
     elif path.endswith('/summary'):body={'state':'attention','error_code':'summary_invalid_output',**({'recovery_token':'a'*64} if app_offer else {})}
     elif path.endswith('/analysis'):body={'state':'pending'}
     elif path.startswith('/v1/learning/profiles/'):body={'cefr':'unknown'}
     elif path.startswith('/v1/learning/vocabulary'):body={'items':[]}
     else:status=404
     route.fulfill(status=status,content_type='application/json',body=json.dumps(body));return
    target=(ROOT/('index.html' if path=='/' else path.lstrip('/'))).resolve()
    if target.parent==ROOT and target.is_file():
     route.fulfill(content_type=mimetypes.guess_type(str(target))[0] or 'text/javascript',body=target.read_bytes());return
    route.abort()
   app_page.route('**/*',app_fixture)
   for language in ['en','de','ru','es','fr']:
    app_page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1',"+json.dumps(language)+")")
    app_page.goto(ORIGIN+'/#podcasts')
    app_page.get_by_role('link',name='Synthetic live summary',exact=True).wait_for()
    expected=page.evaluate('(lang)=>messages[lang].summaryStopped',language)
    assert expected in app_page.locator('#podcast-content .podcast-progress').inner_text(),'counts-only library row status'
    app_page.get_by_role('link',name='Synthetic live summary',exact=True).click()
    app_page.locator('#episode-summary button:enabled').wait_for()
    assert expected in app_page.locator('.episode-header').inner_text(),'real app reader header status'
   app_job={**app_job,'source_language':'de','target_language':'en','error':'','state':'completed','error_code':'',**recovery}
   for language in ['en','de','ru','es','fr']:
    app_page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1',"+json.dumps(language)+")")
    app_page.goto(ORIGIN+'/#podcasts')
    app_page.get_by_role('link',name='Synthetic live summary',exact=True).click()
    action=app_page.locator('#episode-summary-recover:enabled');action.wait_for()
    # Initial navigation restores tab/scroll focus on animation frames. Exercise
    # the user's keyboard action only after that existing restoration settles.
    app_page.evaluate('()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))')
    action.focus();dialogs=[]
    app_page.once('dialog',lambda dialog:(dialogs.append(dialog.message),dialog.dismiss()))
    with app_page.expect_event('dialog'):
     app_page.keyboard.press('Enter')
    action.wait_for()
    assert dialogs==[page.evaluate('(lang)=>messages[lang].summaryRecoveryConsent',language)]
    assert action.evaluate('(button)=>document.activeElement===button'),'full-app keyboard cancel returns to same action'
    assert not [c for c in app_calls if c[0]=='POST'],'full-app keyboard cancel cannot POST'
    if os.environ.get('SUMMARY_SCREENSHOT_DIR'):
     app_page.set_viewport_size({'width':390,'height':844})
     app_page.screenshot(path=str(Path(os.environ['SUMMARY_SCREENSHOT_DIR'])/f'p2-{engine}-{language}.png'),full_page=True)
   app_offer=False
   for language in ['en','de','ru','es','fr']:
    app_page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1',"+json.dumps(language)+")")
    app_page.goto(ORIGIN+'/#podcasts')
    app_page.get_by_role('link',name='Synthetic live summary',exact=True).click()
    app_page.get_by_text(page.evaluate('(lang)=>messages[lang].summaryRecoveryUnavailable',language),exact=True).wait_for()
    assert app_page.locator('#episode-summary-recover').count()==0,'full app must respect a denied recovery offer'
    assert page.evaluate('(lang)=>messages[lang].summaryInvalid',language) in app_page.locator('#episode-summary').inner_text()
    if os.environ.get('SUMMARY_SCREENSHOT_DIR'):
     app_page.set_viewport_size({'width':390,'height':844})
     app_page.screenshot(path=str(Path(os.environ['SUMMARY_SCREENSHOT_DIR'])/f'unavailable-{engine}-{language}.png'),full_page=True)
   assert not [c for c in app_calls if c[0]=='POST'],'full app load/navigation must never POST'
   app_job={**app_job,**double,'deletion_prohibited':True,'coverage':{'recognized_segments':1009,'translated_segments':0},'segments':[{'text':f'Quelle {i}','start':i,'end':i+1} for i in range(1009)]}
   app_page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','ru')")
   app_page.goto(ORIGIN+'/#podcasts')
   app_page.get_by_role('link',name='Synthetic live summary',exact=True).click()
   dialogs=[]
   app_page.once('dialog',lambda dialog:(dialogs.append(dialog.message),dialog.dismiss()))
   with app_page.expect_event('dialog'):
    app_page.locator('#episode-summary-recover:enabled').click()
   assert dialogs==[page.evaluate('messages.ru.summaryFinalConsent')]
   assert not [c for c in app_calls if c[0]=='POST'],'final reduction cancel cannot POST'
   app_job={**app_job,**partial,'state':'completed','translation_pending':False,'error_code':'','coverage':{'recognized_segments':1264,'translated_segments':1264},'segments':[{'text':f'Quelle {i}','translation':f'Текст {i}','start':i,'end':i+1} for i in range(1264)]}
   app_page.set_viewport_size({'width':1280,'height':650})
   app_page.goto(ORIGIN+'/#podcasts')
   app_page.get_by_role('link',name='Synthetic live summary',exact=True).click()
   action=app_page.locator('#episode-summary-recover:enabled');action.wait_for()
   assert page.evaluate('messages.ru.summaryContinuationAvailable') in app_page.locator('#episode-summary').inner_text()
   if os.environ.get('SUMMARY_SCREENSHOT_DIR'):
    app_page.screenshot(path=str(Path(os.environ['SUMMARY_SCREENSHOT_DIR'])/f'continuation-{engine}.png'))
   dialogs=[]
   app_page.once('dialog',lambda dialog:(dialogs.append(dialog.message),dialog.dismiss()))
   with app_page.expect_event('dialog',timeout=5000):
    action.click()
   assert dialogs==[page.evaluate('messages.ru.summaryContinuationConsent')]
   assert not [c for c in app_calls if c[0]=='POST'],'continuation cancel cannot POST'
   assert not app_errors,app_errors
   app_page.close()
   receipts.append({'engine':engine,'synthetic_only':True,'posts':page.evaluate('posts()'),'page_errors':errors,'full_app_locales':5,'keyboard_cancel_focus_locales':5,'full_app_keyboard_cancel_focus_locales':5,'stale_view_cases':6,'offer_failure_focus':True,'moved_focus_preserved':True,'explicit_accept_posts':1,'app_posts':0})
   browser.close()
finally:
 print(json.dumps(receipts))
assert all('launch_error' not in result for result in receipts), 'Browser launch blocked; see receipts'
