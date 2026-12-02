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
    page.on('pageerror',lambda e:errors.append(str(e)))
    def route(request):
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
     # Only the test releases the synthetic worker; production dispatch requires
     # the already persisted explicit consent. This is not a second admission.
     request=urllib.request.Request(origin+'/__fixture/process',data=b'',method='POST')
     with urllib.request.urlopen(request) as response:result=json.load(response)
     assert result['synthetic_calls']==(1 if attempt==2 else 13)
     # The normal app polling must leave working state without a manual reload.
     if attempt==2:action.wait_for()
     else:page.locator('#episode-summary .episode-citation').first.wait_for()
     assert len(posts)==attempt-1,'worker completion must not auto-submit'
     page.reload()
     if attempt==2:action.wait_for()
     else:
      page.locator('#episode-summary').filter(has_text='Synthetic grounded summary.').wait_for()
      page.locator('#episode-summary .episode-citation').first.wait_for()
     assert len(posts)==attempt-1,'reload must not submit'
    page.screenshot(path=str(OUT/f'{engine}-saved.png'),full_page=True)
    with urllib.request.urlopen(origin+'/v1/learning/episodes/'+job_id+'/summary') as response:saved=json.load(response)
    assert saved['state']=='completed' and saved['result']['narrative'] and 'recovery_token' not in saved
    assert not errors,errors
    assert not external,external
    with urllib.request.urlopen(urllib.request.Request(origin+'/__fixture/stop',data=b'',method='POST')) as response:assert response.status==200
    assert process.wait(timeout=20)==0,'backend preservation assertions failed'
    receipts.append({'engine':engine,'synthetic_only':True,'real_summary_handler_store_worker':True,'new_explicit_consents':2,'summary_dispatches':13,'translation_dispatches':0,'saved_steps':12,'segments_hash_preserved':1848,'reloaded_saved_summary':True,'cancel_focus':True,'page_errors':errors,'external_requests':len(external)})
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
