"""Actual web app, synthetic owner/RSS art only; no AI or production calls."""
import copy, io, json, os, re, time
from pathlib import Path
from threading import Thread, Event
from http.server import ThreadingHTTPServer
from urllib.parse import urlsplit, parse_qs
from PIL import Image, ImageDraw
from playwright.sync_api import sync_playwright, expect
from podcast_design_fixture import Handler, STATE, JOB

FEEDS = []
FAIL = False
HOLD = False
RELEASE = Event()
CALLS = []
ART = {}
for name, color in [('feed', '#a8b5c0'), ('episode', '#d7a779')]:
    image = Image.new('RGB', (128,128), color)
    ImageDraw.Draw(image).text((12,52), 'TEST '+name, fill='black')
    b=io.BytesIO(); image.save(b,format='PNG'); ART[name]=b.getvalue()
class CoversHandler(Handler):
    def do_GET(self):
        path=urlsplit(self.path).path
        CALLS.append(('GET', self.path))
        if path == '/v1/podcasts/subscriptions':
            snapshot=copy.deepcopy(FEEDS)
            if HOLD: RELEASE.wait(5)
            try:
                return self.reply({'items':snapshot} if not FAIL else {}, 503 if FAIL else 200)
            except BrokenPipeError:
                # Logout intentionally aborts this pending synthetic response.
                return
        if path.endswith('/artwork'):
            if 'Feed_B' in path or parse_qs(urlsplit(self.path).query).get('episode') == ['Episode_1']:
                return self.reply({},404)
            data=ART['episode' if 'episode=' in self.path else 'feed']
            self.send_response(200); self.send_header('Content-Type','image/png'); self.end_headers(); self.wfile.write(data); return
        return super().do_GET()
    def do_POST(self):
        path=urlsplit(self.path).path
        CALLS.append(('POST',path))
        if path == '/v1/podcasts/subscriptions/refresh':
            self.rfile.read(int(self.headers.get('Content-Length','0')))
            return self.reply({})
        return super().do_POST()

def setup():
    global FAIL
    FAIL=False; CALLS.clear()
    STATE.update(job={**JOB,'coverage':{'recognized_segments':12,'translated_segments':12,'favorite_passages':2}}, signed=True, calls=[])
    FEEDS[:]=[
      {'id':'Feed_A','title':'Radio RTW · Synthetic','artwork_url':'https://example.invalid/feed.png','episodes':[
       {'id':'Episode_'+str(i),'title':['Repeated title','Long synthetic episode — Straße, город, caractères <img src=x>','Repeated title','Older excluded'][i], 'published':f'2026-11-{30-i:02d}T12:00:00Z','artwork_url':'https://example.invalid/episode.png'} for i in range(4)]},
      {'id':'Feed_B','title':'Second synthetic podcast','artwork_url':'https://example.invalid/broken.png','episodes':[{'id':'Episode_0','title':'Repeated title','published':'2026-11-29T18:00:00Z'}]},
      {'id':'Feed_C','title':'Empty synthetic subscription','episodes':[]}]

if __name__ == '__main__':
    out=Path(os.environ['EVIDENCE_DIR']);out.mkdir(parents=True,exist_ok=True)
    server=ThreadingHTTPServer(('127.0.0.1',0),CoversHandler);Thread(target=server.serve_forever,daemon=True).start()
    results=[]
    try:
      with sync_playwright() as p:
       for engine in ['chromium','webkit']:
        browser=getattr(p,engine).launch()
        for width in [1280,375]:
         for theme in ['light','dark']:
          setup()
          page=browser.new_page(viewport={'width':width,'height':950},color_scheme=theme,locale='en-US')
          page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','ru')")
          errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
          HOLD=True;RELEASE.clear()
          page.goto(f'http://127.0.0.1:{server.server_port}/#podcasts')
          expect(page.locator('.podcast-skeleton')).to_have_count(3)
          expect(page.locator('.podcast-subscriptions')).to_have_count(0)
          HOLD=False;RELEASE.set()
          rows=page.locator('.podcast-library-episodes > .podcast-episode')
          expect(rows).to_have_count(4)
          assert rows.evaluate_all('(rows)=>rows.map(r=>r.dataset.key)') == ['episode:Feed_A:Episode_0','episode:Feed_B:Episode_0','episode:Feed_A:Episode_1','episode:Feed_A:Episode_2']
          expect(rows.first.locator('.podcast-episode-title')).to_have_text('Radio RTW · Synthetic - Repeated title')
          expect(page.locator('.podcast-subscriptions .podcast-feed')).to_have_count(3)
          assert page.locator('#podcast-content a a, #podcast-content a button').count()==0
          expect(rows.first.locator('img')).to_have_js_property('naturalWidth',128)
          expect(rows.nth(2).locator('img')).to_have_attribute('src',re.compile(r'^/v1/podcasts/subscriptions/Feed_A/artwork\?v=[0-9a-z]+$'))
          expect(rows.nth(1).locator('img')).to_have_count(0)
          expect(rows.first).to_contain_text('12 / 12')
          expect(rows.first).to_contain_text('2')
          assert not [c for c in CALLS if c[0]=='POST']
          assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
          prefix=f'{engine}-{width}-{theme}'
          page.screenshot(path=str(out/(prefix+'.png')),full_page=True)
          rows.nth(1).locator('.podcast-episode-title a').click()
          expect(page).to_have_url(__import__('re').compile('.*#podcasts/feed/Feed_B\\?episode=Episode_0$'))
          expect(page.get_by_role('button',name='Подготовить',exact=True)).to_be_visible()
          page.go_back(); expect(rows).to_have_count(4)
          rows.first.locator('.podcast-episode-title a').click()
          expect(page).to_have_url(__import__('re').compile('.*/podcasts/episodes/.*'))
          page.reload();expect(page.locator('[data-job="Fixture_Ready"]')).to_be_visible()
          page.go_back();expect(rows).to_have_count(4)
          page.locator('.podcast-subscriptions .podcast-feed').last.click()
          expect(page.locator('#podcasts-title')).to_have_text('Empty synthetic subscription')
          page.go_back();expect(rows).to_have_count(4)
          rows.nth(1).locator('.podcast-episode-feed').click()
          expect(page.locator('#podcasts-title')).to_have_text('Second synthetic podcast')
          page.go_back();expect(rows).to_have_count(4)
          focus=rows.first.locator('.podcast-episode-title a');focus.focus()
          page.keyboard.press('Tab')
          assert page.evaluate("document.activeElement.matches('a,button,summary') && document.activeElement.matches(':focus-visible')")
          focus.focus()
          page.evaluate("document.querySelector('#podcast-reload').click()")
          expect(focus).to_be_focused()
          page.wait_for_timeout(200)
          page.evaluate('window.scrollTo(0,220)')
          scroll=page.evaluate('scrollY')
          page.evaluate("document.querySelector('#podcast-reload').click()")
          page.wait_for_timeout(250)
          assert abs(page.evaluate('scrollY')-scroll)<=1
          expect(focus).to_be_focused()
          FAIL=True;page.locator('#podcast-reload').click();page.wait_for_timeout(300)
          expect(rows).to_have_count(4);expect(page.locator('.podcast-subscriptions .podcast-feed')).to_have_count(3)
          FAIL=False
          # Preserve actual job states/actions and exact coverage through flat-list refresh.
          job=STATE['job']; assert isinstance(job,dict)
          job.update(state='translating',progress=70)
          page.locator('#podcast-reload').click()
          expect(rows.first.locator('progress')).to_have_count(1)
          expect(rows.first.get_by_role('button',name='Отмена',exact=True)).to_be_visible()
          job.update(state='failed',error='Synthetic mapping error; saved progress retained')
          page.locator('#podcast-reload').click()
          expect(rows.first.locator('button.podcast-retry')).to_be_visible()
          expect(rows.first.locator('button.podcast-retry')).to_have_text('Продолжить перевод')
          expect(rows.first).to_contain_text('12 / 12')
          expect(rows.first).to_contain_text('Synthetic mapping error')
          page.wait_for_timeout(250)
          page.screenshot(path=str(out/(prefix+'-failed.png')),full_page=True)
          FEEDS[0]['episodes'][0]['title']='Radio RTW · Synthetic - Already prefixed'
          page.locator('#podcast-reload').click()
          expect(rows.first.locator('.podcast-episode-title')).to_have_text('Radio RTW · Synthetic - Already prefixed')
          for locale in ['de','en','ru','es','fr']:
            page.locator('#interface-language-header').select_option(locale)
            assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
            expect(rows.first.locator('.podcast-episode-title')).to_have_text('Radio RTW · Synthetic - Already prefixed')
          FEEDS.clear()
          job.pop('feed_id',None); job.pop('episode_id',None)
          page.locator('#podcast-reload').click()
          expect(page.locator('.podcast-imports .podcast-cover')).to_have_count(1)
          STATE['job']=None
          page.locator('#podcast-reload').click();expect(rows).to_have_count(0)
          expect(page.locator('.podcast-subscriptions')).to_have_count(0)
          assert not errors,errors
          assert not [c for c in STATE['calls'] if c['method'] != 'GET']
          FAIL=True;page.reload()
          expect(page.locator('#podcast-notice')).to_contain_text('Подготовка недоступна')
          expect(page.locator('.podcast-subscriptions')).to_have_count(0)
          setup();page.locator('#podcast-reload').click();expect(rows).to_have_count(4)
          HOLD=True;RELEASE.clear()
          page.locator('#podcast-reload').click();page.wait_for_timeout(100)
          page.locator('#account').click();page.locator('#logout').click()
          expect(rows).to_have_count(0);expect(page.locator('.podcast-subscriptions')).to_have_count(0)
          HOLD=False;RELEASE.set();page.wait_for_timeout(250)
          expect(rows).to_have_count(0);expect(page.locator('.podcast-subscriptions')).to_have_count(0)
          results.append({'engine':engine,'width':width,'theme':theme,'rows':4,'subscriptions':3,'checks':'art preference/fallback, exact title, per-feed cap, ordering, routes/back/reload, focus, refresh failure, five locales, empty, no AI'})
          page.close()
        browser.close()
      (out/'results.json').write_text(json.dumps(results,indent=2))
      print(json.dumps(results,indent=2))
    finally: server.shutdown();server.server_close()
