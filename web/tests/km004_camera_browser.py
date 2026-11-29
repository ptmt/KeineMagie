"""KM004 actual Go handlers + packaged web assets, generated image, synthetic provider only."""
from pathlib import Path
import os, subprocess, tempfile, time, json, urllib.request
from playwright.sync_api import sync_playwright, expect
from PIL import Image, ImageDraw
ROOT = Path(__file__).resolve().parents[2]
OUT = Path(os.environ.get('KM004_EVIDENCE', str(Path.home()/'Projects/KeineMagie-km004-receipts/browser')))
OUT.mkdir(parents=True, exist_ok=True)
results=[]
with tempfile.TemporaryDirectory(prefix='km004-browser-',dir=str(Path.home()/'.hermes/cache/scratch')) as work:
    work=Path(work); fixture=work/'synthetic.png'
    im=Image.new('RGB',(640,400),'#f8e4ab'); draw=ImageDraw.Draw(im); draw.rectangle((80,60,560,340),outline='#5d3954',width=12); draw.text((120,160),'SYNTHETIC PHOTO FIXTURE',fill='black'); im.save(fixture)
    replacement=work/'synthetic-replacement.png'
    Image.new('RGB',(640,400),'#27b875').save(replacement)
    with sync_playwright() as p:
        for engine in ['chromium','webkit']:
            for theme in ['light','dark']:
                name=engine+'-'+theme; ready=work/(name+'.json'); log=open(OUT/(name+'-fixture.log'),'w')
                process=subprocess.Popen(['go','test','-run','^TestKM004CameraBrowserFixture$','-count=1','-v','.'],cwd=ROOT/'server',env={**os.environ,'KM004_CAMERA_BROWSER_FIXTURE':str(ready),'TMPDIR':str(work)},stdout=log,stderr=subprocess.STDOUT)
                browser=None
                try:
                    for _ in range(600):
                        if ready.exists():break
                        if process.poll() is not None:raise RuntimeError('fixture exited')
                        time.sleep(.1)
                    config=json.loads(ready.read_text()); url=config['url']
                    browser=getattr(p,engine).launch(); page=browser.new_page(viewport={'width':390,'height':844},color_scheme=theme)
                    errors=[]; page.on('pageerror',lambda error:errors.append(str(error))); page.on('console',lambda msg: print('BROWSER', 'CSP error' if 'Content Security Policy' in msg.text else 'browser error') if msg.type=='error' else None)
                    page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
                    page.goto(url+'/#coach'); expect(page.locator('#coach-input')).to_be_enabled(timeout=15000)
                    expect(page.locator('.coach-menu-trigger')).to_be_enabled(); page.locator('#coach-input').fill('  What is in this photo?\nKeep this exact question.  ')
                    page.locator('.coach-menu-trigger').click(); expect(page.get_by_role('menuitem',name='Camera',exact=True)).to_be_visible(); expect(page.get_by_role('menuitem',name='Photo',exact=True)).to_be_visible()
                    page.keyboard.press('Escape'); expect(page.locator('#coach-input')).to_have_value('  What is in this photo?\nKeep this exact question.  ')
                    page.locator('.coach-menu-trigger').click()
                    with page.expect_file_chooser() as chooser:
                        page.get_by_role('menuitem',name='Photo',exact=True).click()
                    chooser.value.set_files(str(fixture)); pick=page.locator('.coach-composer input[type=file]').last
                    expect(page.locator('.coach-photo-preview')).to_be_visible()
                    expect(page.locator('.coach-photo-preview img')).to_be_visible(); expect(page.locator('.coach-photo-preview img')).to_have_js_property('complete',True); assert page.locator('.coach-photo-preview img').evaluate('(img)=>img.naturalWidth>0'), 'photo preview failed to decode/render under production CSP'; page.wait_for_timeout(500); page.screenshot(path=str(OUT/(name+'-preview.png')))
                    assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
                    pick.set_input_files([]); expect(page.locator('.coach-photo-preview')).to_be_visible()
                    with urllib.request.urlopen(url+'/__fixture/stats') as r: before=json.load(r)
                    assert before['photos']==0, before
                    page.reload(); expect(page.locator('#coach-input')).to_be_enabled(timeout=15000)
                    expect(page.locator('.coach-photo-preview')).to_be_visible(timeout=5000)
                    expect(page.locator('#coach-input')).to_have_value('  What is in this photo?\nKeep this exact question.  ')
                    # A failed replacement save must never leave photo A displayed while B can send.
                    page.evaluate("""() => {window.km004OldPreview=document.querySelector('.coach-photo-preview img').src;window.km004SaveFailed=false;const put=IDBObjectStore.prototype.put;IDBObjectStore.prototype.put=function(...args){IDBObjectStore.prototype.put=put;window.km004SaveFailed=true;throw new DOMException('synthetic disk full','QuotaExceededError');};}""")
                    page.locator('.coach-menu-trigger').click()
                    with page.expect_file_chooser() as chooser:
                        page.get_by_role('menuitem',name='Photo',exact=True).click()
                    chooser.value.set_files(str(replacement))
                    page.wait_for_function('() => window.km004SaveFailed===true')
                    page.wait_for_function("() => document.querySelector('.coach-photo-preview img').src!==window.km004OldPreview",timeout=5000)
                    shown=page.locator('.coach-photo-preview img').get_attribute('src').split(',',1)[1]
                    matches=[]
                    def check_association(request):
                        if request.method=='POST' and request.url.endswith('/v1/learning/coach'):
                            body=request.post_data_json
                            if body.get('image'):matches.append(body['image']==shown)
                    page.on('request',check_association)
                    page.locator('.coach-composer button[type=submit]').click()
                    expect(page.get_by_text('Synthetic photo transport accepted. No real vision inference ran.',exact=True)).to_be_visible(timeout=15000)
                    assert matches==[True], 'sent image did not match presented preview'
                    page.remove_listener('request',check_association)
                    expect(page.locator('.coach-user').filter(has=page.locator('img'))).to_contain_text('  What is in this photo?\nKeep this exact question.  ')
                    expect(page.locator('.coach-user img')).to_be_visible(); assert page.locator('.coach-user img').evaluate('(img)=>img.complete&&img.naturalWidth>0'), 'history image failed to render'; page.wait_for_timeout(500); page.screenshot(path=str(OUT/(name+'-sent.png')))
                    page.reload(); expect(page.locator('.coach-user img')).to_be_visible(timeout=15000)
                    page.locator('.coach-user').get_by_role('button',name='Remove photo',exact=True).click(); expect(page.locator('.coach-user img')).to_have_count(0)
                    expect(page.locator('.coach-user')).to_contain_text('What is in this photo?')
                    page.reload(); expect(page.locator('#coach-input')).to_be_enabled(timeout=15000); expect(page.locator('.coach-user img')).to_have_count(0)
                    # Lose the acknowledgement after real server dispatch, then reload and explicitly retry.
                    page.locator('#coach-input').fill('Uncertain synthetic photo question')
                    page.locator('.coach-menu-trigger').click()
                    with page.expect_file_chooser() as chooser:
                        page.get_by_role('menuitem',name='Photo',exact=True).click()
                    chooser.value.set_files(str(fixture))
                    expect(page.locator('.coach-photo-preview')).to_be_visible()
                    lost=[]; photo_retries=[]
                    def track_photo(request):
                        if request.method=='POST' and request.url.endswith('/v1/learning/coach'):
                            body=request.post_data_json
                            if body.get('image'): photo_retries.append({'request_id':body['request_id'],'locale':body['locale']})
                    page.on('request',track_photo)
                    def lose_ack(route):
                        request=route.request
                        body=request.post_data_json if request.method=='POST' else None
                        if body and body.get('action')=='message' and body.get('image') and not lost:
                            response=route.fetch(); assert response.status==200
                            lost.append(body['request_id']); route.abort()
                        else: route.continue_()
                    page.route('**/v1/learning/coach',lose_ack)
                    page.locator('.coach-composer button[type=submit]').click()
                    page.wait_for_timeout(800); assert len(lost)==1
                    page.unroute('**/v1/learning/coach',lose_ack); page.reload()
                    expect(page.locator('#coach-input')).to_have_value('Uncertain synthetic photo question',timeout=15000)
                    page.locator('#interface-language-header').select_option('de')
                    expect(page.locator('.coach-photo-preview')).to_be_visible()
                    page.locator('.coach-composer button[type=submit]').click()
                    expect(page.locator('.coach-photo-preview')).to_be_hidden(timeout=15000)
                    assert photo_retries[-1]==photo_retries[0], 'uncertain retry changed frozen request identity or locale'
                    with urllib.request.urlopen(url+'/__fixture/stop') as r: receipt=json.load(r)
                    assert receipt['photos']==2,receipt
                    assert not errors,errors
                    process.wait(timeout=15); assert process.returncode==0
                    results.append({'engine':engine,'theme':theme,'viewport':'390x844','synthetic_provider':True,'real_go_handlers':True,'photo_requests':receipt['photos'],'errors':errors,'passed':True})
                finally:
                    if browser:browser.close()
                    if process.poll() is None:process.terminate();process.wait(timeout=15)
                    log.close()
                    (OUT/'results.json').write_text(json.dumps(results,indent=2))
print(json.dumps(results,indent=2))
