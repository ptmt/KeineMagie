"""Real shipped app; synthetic local APIs only, including admission/provider state.
Run with EVIDENCE_DIR and installed Playwright Chromium/WebKit.
"""
import copy
import json
import os
import time
from http.server import ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect
from podcast_design_fixture import Handler, STATE, FEED

JOBS = {}
CALLS = []
WALL_UNTIL = 0

class PressureHandler(Handler):
    def do_GET(self):
        path = urlsplit(self.path).path
        if path in ['/v1/podcasts', '/v1/podcasts/subscriptions']:
            CALLS.append(('GET', path))
            if time.monotonic() < WALL_UNTIL:
                data = b'{"error":"podcast rate limited","code":"podcast_read_rate_limit"}'
                self.send_response(429); self.send_header('Content-Type','application/json'); self.send_header('Retry-After','2'); self.end_headers(); self.wfile.write(data); return
            if path.endswith('/subscriptions'):
                feed = copy.deepcopy(FEED)
                feed['episodes'] = [dict(id=f'Episode_{i}', title=f'Синтетический выпуск {i+1}', published='2026-12-04T00:00:00Z', **({'preparation':JOBS[f'Episode_{i}']} if f'Episode_{i}' in JOBS else {})) for i in range(5)]
                return self.reply({'items':[feed]})
            return self.reply({'items':list(JOBS.values()),'worker_available':True})
        if path.startswith('/v1/podcasts/Job_'):
            return self.reply(next(j for j in JOBS.values() if path.endswith(j['id'])))
        return super().do_GET()
    def do_POST(self):
        path = urlsplit(self.path).path
        body = json.loads(self.rfile.read(int(self.headers.get('Content-Length','0'))) or '{}')
        CALLS.append(('POST', path))
        assert self.headers.get('X-CSRF-Token') == 'fixture-csrf'
        if path == '/v1/podcasts':
            assert set(body) == {'feed_id','episode_id','source_language'}
            assert body['feed_id'] == 'Feed_A'
            eid = body['episode_id']
            if eid in JOBS: return self.reply(JOBS[eid],202)
            if len(JOBS) == 4: return self.reply({'code':'podcast_daily_limit'},429)
            JOBS[eid] = dict(id='Job_'+eid,feed_id='Feed_A',episode_id=eid,state='queued',source_language='de',target_language='ru',progress=0,segments=[],attempts=0)
            return self.reply(JOBS[eid],202)
        if path.endswith('/cancel'):
            time.sleep(.4)
            job = next(j for j in JOBS.values() if j['id'] == path.split('/')[-2]);job['state']='canceled';return self.reply(job)
        raise AssertionError('Unexpected synthetic mutation '+path)

if __name__ == '__main__':
    out = Path(os.environ['EVIDENCE_DIR']);out.mkdir(parents=True,exist_ok=True)
    server=ThreadingHTTPServer(('127.0.0.1',0),PressureHandler);Thread(target=server.serve_forever,daemon=True).start()
    origin=f'http://127.0.0.1:{server.server_port}'
    results=[]
    try:
        with sync_playwright() as p:
            for engine in ['chromium','webkit']:
                browser=getattr(p,engine).launch()
                for width,theme in [(390,'light'),(1440,'dark')]:
                    JOBS.clear();CALLS.clear();STATE.update(signed=True,calls=[])
                    context=browser.new_context(viewport={'width':width,'height':1000},color_scheme=theme)
                    # No fixture request may reach a provider or any other host.
                    context.route('**/*',lambda route:route.continue_() if route.request.url.startswith(origin+'/') else route.abort())
                    context.add_init_script("new MutationObserver(()=>{window.__firstPodcastSkeleton ||= document.querySelector('.podcast-skeleton');}).observe(document,{childList:true,subtree:true}); localStorage.setItem('keinemagie:interface-language:v1','ru')")
                    page=context.new_page();errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
                    WALL_UNTIL=time.monotonic()+3
                    page.goto(origin+'/#podcasts')
                    expect(page.locator('#podcast-notice')).to_contain_text('Повторим загрузку автоматически.')
                    expect(page.locator('#podcast-notice')).not_to_have_class('error-text')
                    expect(page.locator('.podcast-skeleton')).to_have_count(3)
                    assert page.evaluate("__firstPodcastSkeleton === document.querySelector('.podcast-skeleton')")
                    assert not JOBS and not [c for c in CALLS if c[0]=='POST']
                    page.wait_for_timeout(450)
                    page.screenshot(path=str(out/f'{engine}-{width}-initial-waiting.png'))
                    expect(page.get_by_text('Синтетический выпуск 1',exact=False).first).to_be_visible(timeout=9000)
                    assert len(CALLS)==4, CALLS
                    WALL_UNTIL=time.monotonic()+3
                    page.evaluate("location.hash='#podcasts/feed/Feed_A'")
                    expect(page.locator('#podcast-notice')).to_contain_text('Повторим загрузку автоматически.')
                    expect(page.get_by_text('Синтетический выпуск 1',exact=True)).to_be_visible()
                    before=len(CALLS)
                    for h in ['#podcasts','#podcasts/feed/Feed_A','#podcasts','#podcasts/feed/Feed_A']:
                        page.evaluate('(h)=>location.hash=h',h);page.wait_for_timeout(70)
                    assert len(CALLS)==before, CALLS
                    expect(page.locator('#podcast-notice')).not_to_have_class('error-text')
                    expect(page.locator('.podcast-skeleton')).to_have_count(0)
                    page.wait_for_timeout(450)
                    page.screenshot(path=str(out/f'{engine}-{width}-retained-waiting.png'))
                    expect(page.locator('#podcast-notice')).to_have_text('',timeout=9000)
                    for i in range(4):
                        row=page.locator(f'[data-key="episode:Feed_A:Episode_{i}"]')
                        row.get_by_role('button',name='Подготовить',exact=True).click()
                        expect(row.get_by_text('В очереди',exact=True)).to_be_visible()
                    assert len(JOBS)==4
                    assert len([c for c in CALLS if c==('POST','/v1/podcasts')])==4
                    page.screenshot(path=str(out/f'{engine}-{width}-accepted-queue.png'))
                    page.locator('[data-key="episode:Feed_A:Episode_4"]').get_by_role('button',name='Подготовить',exact=True).click()
                    expect(page.locator('#podcast-notice')).to_contain_text('00:00 UTC')
                    assert len(JOBS)==4
                    row=page.locator('[data-key="episode:Feed_A:Episode_0"]')
                    row.get_by_role('button',name='Отмена',exact=True).click()
                    expect(row).to_have_attribute('data-state','canceled')
                    page.screenshot(path=str(out/f'{engine}-{width}-canceled.png'))
                    assert not errors,errors
                    assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
                    results.append(dict(engine=engine,width=width,theme=theme,accepted=len(JOBS),posts=[c for c in CALLS if c[0]=='POST'],errors=errors))
                    context.close()
                browser.close()
        (out/'results.json').write_text(json.dumps({'synthetic_only':True,'results':results},ensure_ascii=False,indent=2))
        print('PASS: neutral initial GET waiting with skeleton recovers; retained rows; cooldown coalescing; four explicit Russian queued jobs; daily cap; cancel; Chromium/WebKit mobile/desktop')
    finally:server.shutdown();server.server_close()
