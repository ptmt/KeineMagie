"""KM002 real shipped-app acceptance, synthetic owner only; Chromium + WebKit.
Run: EVIDENCE_DIR="$PWD/.build/km002/browser" python3 web/tests/podcast_refresh_browser.py
Requires installed Playwright browsers and permission for a localhost listener.
"""
import copy
import json
import os
from pathlib import Path
from http.server import ThreadingHTTPServer
from threading import Thread
from urllib.parse import urlsplit
import time
from playwright.sync_api import sync_playwright, expect
from podcast_design_fixture import Handler, STATE, JOB, FEED

FEEDS = []
MODE = 'success'
PARTIAL_READY_AT = 0
CALLS = []
class RefreshHandler(Handler):
    def do_GET(self):
        path = urlsplit(self.path).path
        if MODE == 'partial' and PARTIAL_READY_AT and time.monotonic() >= PARTIAL_READY_AT and FEEDS[-1].get('refreshing'):
            FEEDS[-1]['refreshing'] = False
            FEEDS[-1]['episodes'].insert(0, {'id': 'Pending_New', 'title': 'Recovered pending episode', 'published': '2026-11-29T13:00:00Z'})
            STATE['job']['state'] = 'completed'
        if path == '/v1/podcasts/subscriptions':
            CALLS.append(('GET', path))
            return self.reply({'items': FEEDS})
        return super().do_GET()
    def do_POST(self):
        global PARTIAL_READY_AT
        path = urlsplit(self.path).path
        if path in ['/v1/podcasts/subscriptions/refresh', '/v1/podcasts/subscriptions/Feed_A/refresh']:
            body = json.loads(self.rfile.read(int(self.headers.get('Content-Length', '0'))) or b'{}')
            assert body == {} and self.headers.get('X-CSRF-Token') == 'fixture-csrf'
            CALLS.append(('POST', path))
            time.sleep(1)
            if MODE == 'partial':
                FEEDS[0]['refresh_error'] = 'unavailable'
                FEEDS.append({'id': 'Feed_B', 'title': 'Pending synthetic feed', 'refreshing': True, 'episodes': [{'id': 'Pending_Old', 'title': 'Pending feed original'}]})
                STATE['job']['state'] = 'queued'
                PARTIAL_READY_AT = time.monotonic() + 2
                return self.reply({'failed': 1, 'pending': 1})
            if MODE == 'failure':
                FEEDS[0]['refresh_error'] = 'unavailable'
                return self.reply({'error': 'fixture_refresh_failed'}, 502)
            FEEDS[0]['episodes'].insert(0, {'id': 'New_Episode', 'title': 'New upstream episode', 'url': 'https://example.com/new.mp3', 'published': '2026-11-29T12:00:00Z'})
            FEEDS[0]['refreshed_at'] = '2026-11-29T12:00:00Z'
            FEEDS[0].pop('refresh_error', None)
            return self.reply({'failed': 0, 'pending': 0})
        raise AssertionError('Unexpected mutation: ' + path)

if __name__ == '__main__':
    out = Path(os.environ['EVIDENCE_DIR']); out.mkdir(parents=True, exist_ok=True)
    server = ThreadingHTTPServer(('127.0.0.1', 0), RefreshHandler)
    Thread(target=server.serve_forever, daemon=True).start()
    try:
        with sync_playwright() as p:
            for engine in ['chromium', 'webkit']:
                browser = getattr(p, engine).launch()
                for theme in ['light', 'dark']:
                    for width in [1280, 375]:
                        STATE.update(job=dict(JOB), subscribed=True, signed=True, calls=[])
                        FEEDS[:] = [copy.deepcopy(FEED)]
                        FEEDS[0]['episodes'] = FEEDS[0]['episodes'][:4]
                        FEEDS[0]['refreshed_at'] = '2026-11-28T12:00:00Z'
                        MODE = 'success'; CALLS.clear()
                        page = browser.new_page(locale='en-US', color_scheme=theme, viewport={'width': width, 'height': 900})
                        errors = []; page.on('pageerror', lambda error: errors.append(str(error)))
                        page.goto(f'http://127.0.0.1:{server.server_port}/#podcasts')
                        expect(page.locator('.podcast-episode-title').filter(has_text='The Nut Sisters')).to_be_visible()
                        assert not [c for c in CALLS if c[0] == 'POST']
                        page.locator('#podcast-reload').click()
                        expect(page.locator('#podcast-notice')).to_contain_text('Refreshing feeds')
                        expect(page.locator('.podcast-episode-title').filter(has_text='The Nut Sisters')).to_be_visible()
                        expect(page.locator('#podcast-reload')).to_be_disabled()
                        prefix = f'{engine}-{width}-{theme}'
                        page.screenshot(path=str(out / (prefix + '-pending.png')))
                        expect(page.locator('.podcast-episode-title').filter(has_text='New upstream episode')).to_be_visible()
                        expect(page.locator('#podcast-reload')).to_be_enabled()
                        assert len([c for c in CALLS if c[0] == 'POST']) == 1
                        assert CALLS[-1][0] == 'GET'
                        page.screenshot(path=str(out / (prefix + '-success.png')))
                        page.locator('.podcast-feed').first.click()
                        refresh = page.locator('.podcast-feed-controls').get_by_role('button', name='Refresh', exact=True)
                        expect(refresh).to_be_visible()
                        assert refresh.bounding_box()['height'] >= 44
                        page.get_by_role('link', name='← Podcasts', exact=True).click()
                        expect(page.locator('#podcast-reload')).to_be_visible()
                        MODE = 'failure'
                        page.locator('#podcast-reload').click()
                        expect(page.locator('#podcast-notice')).to_contain_text('Could not refresh feeds')
                        expect(page.locator('.podcast-episode-title').filter(has_text='New upstream episode')).to_be_visible()
                        page.screenshot(path=str(out / (prefix + '-error.png')))
                        page.locator('.podcast-episode-feed').first.click()
                        expect(page.get_by_text('Could not refresh feed.', exact=True)).to_be_visible()
                        expect(page.get_by_role('button', name='Refresh', exact=True)).to_be_visible()
                        expect(page.locator('.podcast-episode-title').filter(has_text='New upstream episode')).to_be_visible()
                        page.screenshot(path=str(out / (prefix + '-detail-error.png')))
                        assert page.evaluate('document.documentElement.scrollWidth <= innerWidth')
                        if theme == 'dark' and width == 375:
                            page.get_by_role('link', name='← Podcasts', exact=True).click()
                            MODE = 'partial'; CALLS.clear()
                            page.locator('#podcast-reload').click()
                            expect(page.locator('#podcast-notice')).to_contain_text('Could not refresh feeds')
                            expect(page.locator('.podcast-episode-title').filter(has_text='Pending feed original')).to_be_visible()
                            expect(page.get_by_text('Queued', exact=True)).to_be_visible()
                            page.screenshot(path=str(out / (prefix + '-partial-pending.png')))
                            expect(page.locator('.podcast-episode-title').filter(has_text='Recovered pending episode')).to_be_visible(timeout=15000)
                            expect(page.get_by_text('Queued', exact=True)).to_have_count(0, timeout=15000)
                            expect(page.locator('#podcast-notice')).to_contain_text('Could not refresh feeds')
                            assert len([c for c in CALLS if c[0] == 'POST']) == 1
                            assert len([c for c in CALLS if c[0] == 'GET']) >= 2
                            assert page.evaluate('document.documentElement.scrollWidth <= innerWidth')
                            page.screenshot(path=str(out / (prefix + '-partial-resolved.png')))
                        assert not errors, errors
                        assert not [c for c in STATE['calls'] if c.get('method') not in ['GET']]
                        page.close()
                browser.close()
        print('PASS: Chromium + WebKit, light/dark desktop/narrow, pending/error/success, POST-before-GET, CSRF, cached rows, no AI')
    finally:
        server.shutdown(); server.server_close()
