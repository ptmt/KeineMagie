"""Actual browser privacy disclosure: no recording/paid request on open."""
import json,urllib.request
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
S=Path('/Users/tinyserve/.hermes/cache/scratch/km003')
O=Path('/Users/tinyserve/Projects/KeineMagie-km003-receipts')
base=json.loads((S/'runtime/ready.json').read_text())['url']
with sync_playwright() as p:
 for engine,path in [('chromium','/Users/tinyserve/Library/Caches/ms-playwright/chromium-1255/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing'),('webkit',str(S/'browsers/webkit-2388/pw_run.sh'))]:
  urllib.request.urlopen(base+'/__fixture/reset').close()
  b=getattr(p,engine).launch(executable_path=path)
  try:
   page=b.new_page(viewport={'width':390,'height':844})
   page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   requests=[];page.on('request',lambda r:requests.append((r.method,r.url)))
   page.goto(base+'/#coach');page.locator('.coach-spoken-entry').first.click()
   dialog=page.get_by_role('dialog');expect(dialog.get_by_role('button',name='Record',exact=True)).to_be_enabled()
   details=dialog.locator('details');assert not details.evaluate('(x)=>x.open')
   page.wait_for_load_state('networkidle');before=len(requests);details.locator('summary').click();expect(details.locator('p')).to_be_visible()
   expect(details.locator('p')).to_contain_text('OpenAI');expect(details.locator('p')).to_contain_text('paid API');expect(details.locator('p')).to_contain_text('24 hours')
   page.wait_for_timeout(300);assert len(requests)==before
   assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
   page.screenshot(path=str(O/f'privacy-{engine}-open.png'))
   details.locator('summary').click();assert not details.evaluate('(x)=>x.open')
   page.screenshot(path=str(O/f'privacy-{engine}-closed.png'))
   print(engine,'privacy disclosure PASS; no request on disclosure')
  finally:b.close()
