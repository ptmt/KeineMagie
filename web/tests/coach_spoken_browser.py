"""Real app, actual MediaRecorder and private TCP transport; synthetic input/provider."""
import json,os,time,urllib.request
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
ROOT=Path(__file__).resolve().parents[2]
OUT=Path(os.environ.get('KM_SPOKEN_RECEIPTS','/Users/tinyserve/Projects/KeineMagie-km003-receipts'))
SCRATCH=Path('/Users/tinyserve/.hermes/cache/scratch/km003/runtime')
config=json.loads((SCRATCH/'ready.json').read_text());base=config['url']
with sync_playwright() as p:
 browser=p.chromium.launch(executable_path='/Users/tinyserve/Library/Caches/ms-playwright/chromium-1255/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing',args=['--use-fake-device-for-media-stream','--use-fake-ui-for-media-stream','--use-file-for-fake-audio-capture='+str(SCRATCH/'generated-speech.wav')])
 context=browser.new_context(viewport={'width':390,'height':844},permissions=['microphone'])
 page=context.new_page();errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
 page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
 page.goto(base+'/#coach')
 entry=page.locator('.coach-spoken-entry').first;expect(entry).to_be_visible(timeout=15000)
 page.screenshot(path=str(OUT/'web-early-entry.png'))
 entry.click();dialog=page.get_by_role('dialog');expect(dialog.get_by_role('button',name='Record',exact=True)).to_be_enabled(timeout=10000)
 page.screenshot(path=str(OUT/'web-early-spoken.png'))
 assert page.evaluate('isSecureContext')
 dialog.get_by_role('button',name='Record',exact=True).click();expect(dialog.get_by_role('button',name='Stop recording',exact=True)).to_be_visible(timeout=10000)
 page.wait_for_timeout(1700);dialog.get_by_role('button',name='Stop recording',exact=True).click()
 expect(dialog.locator('audio')).to_be_visible(timeout=10000)
 page.screenshot(path=str(OUT/'web-recording-preview.png'))
 assert not dialog.locator('audio').evaluate('(a)=>!a.paused'),'no autoplay'
 dialog.get_by_role('button',name='Transcribe',exact=True).click()
 expect(dialog.locator('textarea')).to_be_visible(timeout=15000)
 expect(dialog.locator('textarea')).to_have_value('Ich warte auf den Bus.')
 page.screenshot(path=str(OUT/'web-transcript-preview.png'))
 assert not errors,errors
 browser.close()
(OUT/'web-early-receipt.json').write_text(json.dumps({'browser':'Chromium','synthetic_input':'generated German speech via fake audio capture device','provider':'synthetic TCP OpenAI protocol fixture, not live recognition','errors':errors},indent=2))
print('PASS early actual capture, explicit stop/upload, transcript preview, no autoplay')
