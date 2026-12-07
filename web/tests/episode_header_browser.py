"""Offline real-app episode header regression (Chromium + WebKit).

Run: KM_EPISODE_HEADER_EVIDENCE=/scratch/path python episode_header_browser.py
200% reflow EMULATION halves a 1280px layout viewport to 640 CSS px;
it is not native browser zoom, text-only zoom, or a device-scale-factor test.
"""
import json
import os
import time
from pathlib import Path
from threading import Thread
from http.server import ThreadingHTTPServer
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright
from episode_fixture import Handler, JOB, PATH, STATE

OUT = Path(os.environ['KM_EPISODE_HEADER_EVIDENCE'])
OUT.mkdir(parents=True, exist_ok=True)
BASE_TITLE = JOB['title']
TITLES = {
    'en': 'A long conversation about language, everyday life and learning together · synthetic episode',
    'de': 'Ein langes Gespräch über Sprache, Alltagsgeschichten und gemeinsames Lernen · synthetische Folge',
    'ru': 'Долгий разговор о языке, повседневной жизни и совместном обучении · синтетический выпуск',
}
server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
Thread(target=server.serve_forever, daemon=True).start()
origin = f'http://127.0.0.1:{server.server_port}'
STATE['artwork_url'] = 'https://example.invalid/synthetic-cover'
results = []

def geometry(page):
    return page.evaluate('''() => Object.fromEntries(['.episode-cover','.episode-heading','.episode-nav'].map(s=>{
      const r=document.querySelector(s).getBoundingClientRect();return [s,{x:r.x,y:r.y,width:r.width,height:r.height}]}))''')

try:
    with sync_playwright() as p:
        for engine in ['chromium', 'webkit']:
            browser = getattr(p, engine).launch()
            # Original short-title failure first, followed by the full long-title matrix.
            cases = [(320, 'en', 'failed', 'light', 'original-repro')]
            cases += [(w, lang, state, theme, mode)
                      for w, mode in [(320,'normal'), (375,'normal'), (1440,'normal'), (640,'200%-reflow-emulation-1280-to-640')]
                      for lang in TITLES for state in ['failed','queued','translating','completed']
                      for theme in ['light','dark']]
            for width, lang, state, theme, mode in cases:
                case = dict(engine=engine, width=width, locale=lang, state=state, theme=theme, mode=mode)
                name = '-'.join(map(str, case.values()))
                JOB.update(title=BASE_TITLE if mode=='original-repro' else TITLES[lang], state=state,
                           error='Synthetic failure' if state=='failed' else '')
                context = browser.new_context(viewport={'width':width,'height':1000}, color_scheme=theme, service_workers='block')
                context.add_init_script("localStorage.setItem('keinemagie:interface-language:v1',"+json.dumps(lang)+")")
                page = context.new_page()
                errors, escaped, held = [], [], []
                page.on('pageerror', lambda e: errors.append(str(e)))
                def route(r):
                    if not r.request.url.startswith(origin+'/'):
                        escaped.append(r.request.url)
                        return r.abort()
                    assert r.request.method=='GET', r.request.method
                    if urlsplit(r.request.url).path.endswith('/artwork'):
                        held.append(r)
                        return
                    r.continue_()
                context.route('**/*', route)
                try:
                    page.goto(origin+PATH, wait_until='domcontentloaded')
                    page.locator('.episode-heading h2').wait_for(state='attached')
                    page.wait_for_function('() => document.querySelectorAll("[role=tab]").length===4')
                    page.wait_for_timeout(80)
                    before = geometry(page)
                    assert before['.episode-heading']['width'] >= 180, ('usable title width', before)
                    assert before['.episode-nav']['y'] < 900, ('bounded navigation', before)
                    if state=='failed':
                        assert page.locator('.episode-actions').inner_text().find({'en':'Continue translation','de':'Übersetzung fortsetzen','ru':'Продолжить перевод'}[lang])>=0, 'localized retry'
                    if state in ['queued','translating']:
                        assert page.locator('.episode-actions').inner_text().find({'en':'Cancel','de':'Abbrechen','ru':'Отмена'}[lang])>=0, 'localized cancel'
                    artwork_deadline=time.monotonic()+3
                    while not held and time.monotonic()<artwork_deadline:page.wait_for_timeout(20)
                    assert held, 'delayed artwork requested'
                    for r in held: r.fulfill(status=404, body='synthetic broken cover')
                    page.wait_for_function('() => !document.querySelector(".episode-cover img")')
                    assert before==geometry(page), 'broken cover must preserve geometry'
                    assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'), 'page overflow'
                    assert page.locator('.episode-heading h2').evaluate('(e)=>parseFloat(getComputedStyle(e).fontSize)>=22'), 'readable title'
                    for selector in ['.episode-header a, .episode-actions button:visible, .episode-actions summary', '.episode-nav [role=tab]']:
                        for el in page.locator(selector).all():
                            assert el.evaluate('(e)=>{const r=e.getBoundingClientRect();return r.width>=44&&r.height>=44&&parseFloat(getComputedStyle(e).fontSize)>=13}'), ('readable 44px target', el.inner_text())
                    # Open the actual disclosure without invoking its destructive action.
                    menu_checks = []
                    overflow = page.locator('.episode-actions summary')
                    if overflow.count():
                        overflow.focus(); page.keyboard.press('Enter')
                        assert overflow.evaluate('(e)=>e.parentElement.open'), 'keyboard open'
                        for scroll in [0, 24]:
                            page.evaluate('(y)=>scrollTo(0,y)', scroll)
                            page.wait_for_timeout(80)
                            items = page.locator('.episode-actions .podcast-overflow-panel button').all()
                            assert items, 'open disclosure has an action'
                            for item in items:
                                assert item.evaluate('''(e)=>{
                                  const r=e.getBoundingClientRect();
                                  const hit=(x,y)=>{const a=document.elementFromPoint(x,y);return a===e||e.contains(a)};
                                  return r.height>=44&&r.width>=44&&r.left>=0&&r.right<=innerWidth&&r.top>=0&&r.bottom<=innerHeight
                                    &&hit(r.x+r.width/2,r.y+r.height/2)&&hit(r.x+2,r.y+2)&&hit(r.right-2,r.bottom-2);
                                }'''), ('full visible menu target', item.inner_text(), scroll)
                                menu_checks.append(item.evaluate('''(e)=>{
                                  const r=e.getBoundingClientRect(),at=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);
                                  return {text:e.textContent,center_hit:at?.textContent,x:r.x,y:r.y,width:r.width,height:r.height,scrollY};
                                }'''))
                        if width==320 and (mode=='original-repro' or state=='failed'):
                            page.screenshot(path=str(OUT/(name+'-overflow.png')))
                        page.keyboard.press('Escape')
                        assert not overflow.evaluate('(e)=>e.parentElement.open'), 'Escape closes'
                        assert overflow.evaluate('(e)=>e===document.activeElement'), 'focus returns'
                        page.evaluate('scrollTo(0,0)')
                    # Keyboard activation and auto-scroll must make each tab reachable.
                    for tab in page.locator('.episode-nav [role=tab]').all():
                        tab.focus(); page.keyboard.press('Enter')
                        assert tab.get_attribute('aria-selected')=='true'
                        assert tab.evaluate('(e)=>{const r=e.getBoundingClientRect(),n=e.parentElement.getBoundingClientRect();return r.left>=n.left-1&&r.right<=n.right+1&&r.left>=0&&r.right<=innerWidth}'), 'tab reachable within viewport'
                    page.locator('#episode-tab-transcript').click()
                    search = page.locator('#episode-find')
                    search.fill('Satz 2012.')
                    search.evaluate('(e)=>window.headerSearchNode=e')
                    page.locator('#episode-tab-summary').click()
                    page.locator('#episode-tab-transcript').click()
                    assert search.input_value()=='Satz 2012.'
                    assert search.evaluate('(e)=>e===window.headerSearchNode'), 'search stays mounted'
                    assert page.locator('[role=tabpanel]:visible').count()==1
                    assert not errors, errors
                    assert not escaped, escaped
                    page.evaluate('scrollTo(0,0)')
                    if mode=='original-repro' or (width==320 and state=='failed') or (mode.startswith('200%') and state in ['failed','completed'] and lang in ['en','ru']):
                        page.screenshot(path=str(OUT/(name+'.png')))
                    results.append({**case,'geometry':before,'open_menu_checks':menu_checks,'actions':page.locator('.episode-actions').inner_text() if page.locator('.episode-actions').count() else '', 'passed':True})
                except Exception as e:
                    page.screenshot(path=str(OUT/'failure.png'), full_page=True)
                    (OUT/'failure.json').write_text(json.dumps({**case,'geometry':geometry(page),'error':str(e)},indent=2))
                    raise
                finally:
                    context.close()
            browser.close()
    assert all(c[0]=='GET' for c in STATE['calls']), 'read-only synthetic APIs'
    (OUT/'results.json').write_text(json.dumps({'synthetic_only':True,'native_zoom_tested':False,'cases':results},indent=2))
    print(json.dumps({'passed':len(results),'evidence':str(OUT)}))
finally:
    server.shutdown()
    server.server_close()
