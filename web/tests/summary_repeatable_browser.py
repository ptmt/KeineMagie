"""Full-app two-engine synthetic acceptance against the REAL summary/store/worker.
No external provider, production data or real authentication. The Go fixture
retains original consumed history and verifies all 1848 translations by hash.
"""
from pathlib import Path
import json, os, signal, subprocess, time, urllib.request
from playwright.sync_api import sync_playwright

ROOT=Path(__file__).resolve().parents[2]
OUT=Path(os.environ['SUMMARY_REPEATABLE_EVIDENCE']).resolve()
OUT.mkdir(parents=True,exist_ok=True)
receipts=[]
delay_library=os.environ.get('SUMMARY_DELAY_LIBRARY')=='1'
with sync_playwright() as playwright:
 for engine in ['chromium','webkit']:
  ready=OUT/f'{engine}-ready.json'
  if ready.exists():ready.unlink()
  with (OUT/f'{engine}-backend.log').open('w') as log:
   env={**os.environ,'SUMMARY_REPEATABLE_BROWSER_READY':str(ready)}
   process=subprocess.Popen(['go','test','-race','-count=1','-run','^TestSummaryRepeatableBrowserFixture$','-v','.'],cwd=ROOT/'server',env=env,stdout=log,stderr=subprocess.STDOUT,start_new_session=True)
   browser=None;page=None;errors=[];posts=[]
   try:
    deadline=time.monotonic()+90
    while not ready.exists() and process.poll() is None and time.monotonic()<deadline:time.sleep(.1)
    assert ready.exists(),'fixture failed to start; inspect backend log'
    data=json.loads(ready.read_text());origin=data['url'];job_id=data['job_id']
    browser=getattr(playwright,engine).launch()
    page=browser.new_page(viewport={'width':390,'height':844});errors=[];posts=[];external=[]
    if engine=='chromium':page.context.grant_permissions(['clipboard-read','clipboard-write'])
    page.on('pageerror',lambda e:errors.append(str(e)))
    held=[];list_reads=[];arm_list=[delay_library]
    def route(request):
     assert page is not None
     if request.request.url==origin+'/v1/podcasts' and request.request.method=='GET':
      list_reads.append(len(posts))
      if arm_list[0]:
       arm_list[0]=False;held.append((request,request.fetch()));return
      if delay_library:page.evaluate('window.__postAdmissionLibraryRead=true')
     if request.request.url.startswith('blob:'+origin+'/'):request.continue_();return
     if not request.request.url.startswith(origin+'/'):external.append(request.request.url);request.abort();return
     if request.request.method=='POST':posts.append({'path':request.request.url.removeprefix(origin),'body':request.request.post_data_json})
     request.continue_()
    page.route('**/*',route)
    page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','ru')")
    url=origin+'/#podcasts/job/'+job_id
    page.goto(url)
    action=page.locator('#episode-summary-recover:enabled')
    action.wait_for();assert action.inner_text()=='Повторить создание';assert not posts
    assert 'Расшифровка и перевод готовы' in page.locator('.episode-header').inner_text(),'ready must not imply a saved summary'
    page.evaluate('()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)))')
    action.focus();dialogs=[]
    page.once('dialog',lambda dialog:(dialogs.append(dialog.message),dialog.dismiss()))
    with page.expect_event('dialog'):
     page.keyboard.press('Enter')
    action.wait_for()
    page.wait_for_function("document.activeElement?.id==='episode-summary-recover'")
    assert not posts
    assert action.evaluate('(b)=>document.activeElement===b'),'cancel focus lost'
    assert len(dialogs)==1 and 'расход' in dialogs[0] and '12' in dialogs[0]
    page.screenshot(path=str(OUT/f'{engine}-retry.png'),full_page=True)
    tokens=[]
    for attempt in [2,3]:
     page.once('dialog',lambda dialog:dialog.accept())
     action.click()
     page.get_by_text('Краткое содержание создаётся…',exact=True).wait_for()
     assert len(posts)==attempt-1,'one click must send exactly one admission'
     body=posts[-1]['body'];assert body['accept_additional_usage'] is True
     assert body['recovery_token'] not in tokens;tokens.append(body['recovery_token'])
     assert page.locator('#episode-summary-recover').count()==0
     page.screenshot(path=str(OUT/f'{engine}-working-{attempt}.png'),full_page=True)
     reader_before=None
     if delay_library:
      # Keep the actual reader DOM/focus/scroll while counts-only state changes.
      reader_before=page.evaluate("() => {const tab=document.querySelector('#episode-tab-summary');tab.focus({preventScroll:true});window.scrollTo(0,40);window.__readerTab=tab;return {y:scrollY,segments:document.querySelectorAll('[id^=episode-segment-]').length};}")
      assert reader_before['segments']>0
      assert len(held)==1,'pre-admission list must be held'
      stale,response=held.pop()
      stale.fulfill(response=response)
      # A deterministic barrier, not a sleep: the buggy app renders unavailable;
      # the fixed app starts an authoritative GET before releasing this worker.
      page.wait_for_function("() => window.__postAdmissionLibraryRead || document.querySelector('#episode-summary')?.textContent.includes('Нужна техническая диагностика')",timeout=10000)
     # Only the test releases the synthetic worker; production dispatch requires
     # the already persisted explicit consent. This is not a second admission.
     request=urllib.request.Request(origin+'/__fixture/process',data=b'',method='POST')
     with urllib.request.urlopen(request) as response:result=json.load(response)
     assert result['synthetic_calls']==(1 if attempt==2 else 13)
     # The normal app polling must leave working state without a manual reload.
     if attempt==2:action.wait_for(timeout=12000)
     else:page.locator('#episode-summary .episode-citation').first.wait_for(timeout=12000)
     assert len(posts)==attempt-1,'worker completion must not auto-submit'
     if delay_library:
      assert page.evaluate('window.__postAdmissionLibraryRead===true'),'post-admission reconciliation must make a fresh GET'
      assert reader_before is not None
      reader_after=page.evaluate("() => ({y:scrollY,segments:document.querySelectorAll('[id^=episode-segment-]').length,focus:document.activeElement===window.__readerTab})")
      assert reader_after['segments']==reader_before['segments'],'counts-only GET lost loaded transcript'
      assert reader_after['focus'],'reconciliation stole reader focus'
      assert abs(reader_after['y']-reader_before['y'])<=1,'reconciliation changed scroll position'
      page.screenshot(path=str(OUT/f'{engine}-delayed-terminal-{attempt}.png'),full_page=True)
      arm_list[0]=attempt==2
     page.reload()
     if attempt==2:action.wait_for()
     else:
      page.locator('#episode-summary').filter(has_text='A grounded synthetic point.').wait_for()
      page.locator('#episode-summary .episode-citation').first.wait_for()
     assert len(posts)==attempt-1,'reload must not submit'
    page.screenshot(path=str(OUT/f'{engine}-saved.png'),full_page=True)
    with urllib.request.urlopen(origin+'/v1/learning/episodes/'+job_id+'/summary') as response:saved=json.load(response)
    assert saved['state']=='completed' and saved['result']['narrative'] and 'recovery_token' not in saved
    citation=saved['result']['narrative'][0]['citations'][0]
    assert citation['evidence_id'] and citation['quote'] in saved['result']['narrative'][0]['text']
    rendered=page.locator('#episode-summary .episode-citation').first
    assert rendered.text_content().endswith(citation['quote'])
    # Native selection/copy reads the resolved public quote, not an evidence ID.
    selected=rendered.evaluate('(el)=>{const r=document.createRange();r.selectNodeContents(el);getSelection().removeAllRanges();getSelection().addRange(r);return getSelection().toString()}')
    assert selected==rendered.text_content()
    if engine=='chromium':
     page.keyboard.press('ControlOrMeta+C')
     assert page.evaluate('navigator.clipboard.readText()')==selected
    page.evaluate('getSelection().removeAllRanges()')
    assert not errors,errors
    assert not external,external
    with urllib.request.urlopen(urllib.request.Request(origin+'/__fixture/stop',data=b'',method='POST')) as response:assert response.status==200
    assert process.wait(timeout=20)==0,'backend preservation assertions failed'
    receipts.append({'engine':engine,'delayed_pre_admission_lists':2 if delay_library else 0,'list_reads':len(list_reads),'delayed_reader_focus_scroll':delay_library,'synthetic_only':True,'real_summary_handler_store_worker':True,'new_explicit_consents':2,'summary_dispatches':13,'translation_dispatches':0,'saved_steps':12,'segments_hash_preserved':1848,'reloaded_saved_summary':True,'cancel_focus':True,'page_errors':errors,'external_requests':len(external)})
   except Exception:
    if page:
     page.screenshot(path=str(OUT/f'{engine}-failure.png'),full_page=True)
     (OUT/f'{engine}-failure.json').write_text(json.dumps({'url':page.url,'text':page.locator('body').inner_text(),'errors':errors,'posts':posts},ensure_ascii=False,indent=2))
    raise
   finally:
    if browser:browser.close()
    if process.poll() is None:os.killpg(process.pid,signal.SIGTERM);process.wait(timeout=15)
(OUT/'browser-receipts.json').write_text(json.dumps(receipts,indent=2))
assert len(receipts)==2
print(json.dumps(receipts))
