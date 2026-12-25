"""Actual Go handlers -> actual browser app; synthetic provider only."""
from pathlib import Path
import os,subprocess,time,json,urllib.request,tempfile
from playwright.sync_api import sync_playwright,expect
ROOT=Path(__file__).resolve().parents[2]
OUT=Path(os.environ.get('COACH_PARITY_EVIDENCE',str(Path.home()/'.hermes/cache/scratch/coach-web-parity-evidence')));OUT.mkdir(parents=True,exist_ok=True)
with tempfile.TemporaryDirectory(prefix='coach-web-go-',dir=os.environ.get('TMPDIR')) as work:
 ready=Path(work)/'ready.json';log=open(OUT/'go-fixture.log','w');process=subprocess.Popen(['go','test','-count=1','-run','^TestCoachWebParityFixture$','-v','.'],cwd=ROOT/'server',env={**os.environ,'KM_COACH_WEB_FIXTURE':str(ready),'TMPDIR':work},stdout=log,stderr=subprocess.STDOUT)
 try:
  for _ in range(300):
   if ready.exists():break
   if process.poll() is not None:raise RuntimeError('Go fixture exited; see log')
   time.sleep(.1)
  config=json.loads(ready.read_text());url=config['url']
  with sync_playwright() as p:
   browser=p.chromium.launch();page=browser.new_page(viewport={'width':390,'height':844});errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
   page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   page.goto(url+'/#coach');expect(page.locator('.coach-clue')).to_have_text('a period of practical work experience',timeout=15000)
   expect(page.locator('.coach-prompt')).to_have_text('Ich mache ein ___ bei euch.')
   assert 'Praktikum' not in page.locator('.coach-messages').inner_text();page.screenshot(path=str(OUT/'go-clue-active-mobile.png'))
   draft=page.locator('#coach-input')
   draft.fill('What does euch mean?');draft.press('Enter')
   expect(page.locator('.coach-messages')).to_contain_text('Here euch means you in the plural.')
   expect(page.locator('.coach-prompt')).to_have_count(1)
   expect(page.locator('.coach-assessment')).to_have_count(0)
   expect(draft).to_have_value('')
   page.reload()
   expect(page.locator('.coach-messages')).to_contain_text('What does euch mean?')
   expect(draft).to_have_value('')
   draft.fill('  Praktikum  ');page.get_by_role('button',name='Send',exact=True).click();expect(page.locator('.coach-assessment.coach-success')).to_be_visible(timeout=10000)
   transcript=page.locator('.coach-messages').inner_text()
   assert transcript.index('Here euch means') < transcript.index('Praktikum') < transcript.index('Correct'),transcript
   expect(page.locator('.coach-prompt')).to_have_text(['Ich mache ein ___ bei euch.', 'Ich mache ___ Praktikum bei euch.'])
   expect(page.locator('#coach-input')).to_have_attribute('placeholder','Answer or ask…')
   expect(page.locator('.coach-assessment.coach-success')).to_be_visible()
   assert page.locator('.coach-answer').text_content()=='  Praktikum  ';page.screenshot(path=str(OUT/'go-clue-correct-mobile.png'))
   page.get_by_role('button',name='Skip',exact=True).click()
   expect(page.locator('.coach-unanswered')).to_contain_text('Skipped')
   expect(page.locator('.coach-prompt').last).to_have_text('Ich mache ein Praktikum ___ euch.')
   expect(page.locator('.coach-composer-shell .coach-spoken-entry')).to_be_enabled()
   page.locator('.coach-activity-day[aria-current=date]').click();expect(page.get_by_role('dialog')).to_contain_text('Coach: 1');expect(page.get_by_role('dialog')).to_contain_text('Translator: 1');expect(page.get_by_role('dialog')).to_contain_text('Podcasts: 0');page.screenshot(path=str(OUT/'go-activity-breakdown-mobile.png'))
   assert not errors;browser.close()
  with urllib.request.urlopen(url+'/__fixture/stop') as response:receipt=json.load(response)
  assert receipt['calls']==5,receipt
  process.wait(timeout=15);assert process.returncode==0
  (OUT/'go-browser-receipt.json').write_text(json.dumps({'synthetic_provider':True,'real_go_handlers':True,'provider_calls':receipt['calls'],'errors':errors},indent=2));print('PASS real Go → browser: exercise, natural question, exact typed answer, assessment, auto-next after answer and skip, retained activity (5 synthetic calls)')
 finally:
  if process.poll() is None:process.terminate();process.wait(timeout=10)
  log.close()
