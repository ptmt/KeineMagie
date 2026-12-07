"""Synthetic stores + actual Go handlers + actual web source navigation; no AI."""
from pathlib import Path
import os,subprocess,time,json,urllib.request,tempfile,signal
from playwright.sync_api import sync_playwright,expect
ROOT=Path(__file__).resolve().parents[2]
OUT=Path(os.environ.get('EVIDENCE_DIR',ROOT/'docs/coach-balanced-evidence/browser'))
OUT.mkdir(parents=True,exist_ok=True)
with tempfile.TemporaryDirectory(prefix='km-balanced-browser-') as work:
 ready=Path(work)/'ready.json'
 with (OUT/'fixture.log').open('w') as log:
  process=subprocess.Popen(['go','test','-count=1','-run','^TestCoachBalancedBrowserFixture$','-v','.'],cwd=ROOT/'server',env={**os.environ,'KM_BALANCED_BROWSER_FIXTURE':str(ready),'TMPDIR':work},stdout=log,stderr=subprocess.STDOUT,start_new_session=True)
  try:
   for _ in range(300):
    if ready.exists():break
    if process.poll() is not None:raise RuntimeError('fixture exited; inspect fixture.log')
    time.sleep(.1)
   url=json.loads(ready.read_text())['url']
   checked=[]
   with sync_playwright() as p:
    browser=getattr(p,os.environ.get('BROWSER','chromium')).launch()
    page=browser.new_page(viewport={'width':390,'height':844})
    errors=[];page.on('pageerror',lambda e:errors.append(e.stack))
    page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
    for family,label in [('dictation','Dictation reference'),('vocabulary','Saved vocabulary context'),('translation','Saved translation'),('podcast','Starred podcast passage')]:
     with urllib.request.urlopen(url+'/__fixture/select?family='+family) as response:source=json.load(response)
     page.goto(url+'/#coach')
     expect(page.locator('.coach-prompt')).to_be_visible(timeout=15000)
     assert not page.locator('[data-coach-source]').count(),'source link exposed before disclosure'
     page.locator('.coach-menu-trigger').click()
     page.get_by_role('menuitem',name='Hint',exact=True).click()
     link=page.locator('[data-coach-source="balanced-browser"]')
     expect(page.locator('.coach-source summary')).to_be_visible(timeout=10000)
     page.locator('.coach-source summary').click()
     expect(page.locator('.coach-source')).to_contain_text(label)
     expect(link).to_be_visible(timeout=10000)
     href=link.get_attribute('href');assert href and source['source_id'] not in link.inner_text()
     page.screenshot(path=str(OUT/(family+'-source.png')))
     link.click()
     if family=='dictation':
      expect(page.locator('.dictation-heading')).to_contain_text('Synthetic balanced dictation',timeout=15000)
     elif family=='translation':
      expect(page.locator('#translator')).to_be_visible()
      expect(page.locator('#translator')).to_contain_text('Ich warte auf den Bus.',timeout=15000)
     else:
      expect(page).to_have_url(__import__('re').compile('.*#podcasts/job/'+source['job_id']),timeout=15000)
      expect(page.locator('#podcasts')).to_be_visible()
      expect(page.locator('#podcasts')).to_contain_text('Paket',timeout=15000)
      expect(page.locator('#episode-vocabulary' if family=='vocabulary' else '#episode-transcript')).to_be_visible()
     page.screenshot(path=str(OUT/(family+'-original.png')))
     checked.append({'family':family,'label':label,'href':href})
    assert not errors,errors
    browser.close()
   with urllib.request.urlopen(url+'/__fixture/stop') as response:receipt=json.load(response)
   assert receipt['calls']==0,receipt
   process.wait(timeout=15);assert process.returncode==0
   (OUT/'receipt.json').write_text(json.dumps({'synthetic_only':True,'real_go_handlers':True,'provider_calls':receipt['calls'],'links':checked,'page_errors':errors},indent=2)+'\n')
   print('PASS: four human source labels and actual original navigation; zero provider calls')
  finally:
   if process.poll() is None:os.killpg(process.pid,signal.SIGTERM);process.wait(timeout=10)
