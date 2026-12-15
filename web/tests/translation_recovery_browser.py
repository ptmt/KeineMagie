"""Synthetic Go job through the real episode route. No external traffic."""
import hashlib
import json
import os
import threading
from http.server import ThreadingHTTPServer
from pathlib import Path
from playwright.sync_api import sync_playwright, expect
import episode_fixture as fx

out = Path(os.environ['EVIDENCE_DIR'])
out.mkdir(parents=True, exist_ok=True)
job = json.loads(Path(os.environ['KM_RECOVERY_JSON']).read_text())
fx.JOB.update(job)
fx.SUFFIX = hashlib.sha256(job['id'].encode()).hexdigest()[:12]
path = fx.PATH.rsplit('-', 1)[0] + '-' + fx.SUFFIX
endpoint = '/v1/podcasts/' + job['id']
projection = job['translation_recovery']
assert projection['continue_batches'] == 5
batch = projection['blocked'][0]
assert batch['positions'] == list(range(877, 941))
release = threading.Event()
posts = []


class RecoveryHandler(fx.Handler):
    def do_POST(self):
        data = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        posts.append((self.path, data, self.headers.get('X-CSRF-Token')))
        release.wait(5)
        self.reply({}, 409)


def exercise(browser, engine, origin, historical):
    fx.JOB['translation_recovery'] = {**projection, 'historical_uncertainty': historical}
    posts.clear()
    release.clear()
    page = browser.new_page(viewport={'width': 375 if historical else 1100, 'height': 850})
    page.route('**/*', lambda route: route.continue_() if route.request.url.startswith(origin + '/') else route.abort())
    page.add_init_script("if(!localStorage.getItem('keinemagie:interface-language:v1'))localStorage.setItem('keinemagie:interface-language:v1','en')")
    page.on('pageerror', lambda error: print('page error', error))
    page.goto(origin + path + '?section=summary')
    retry = page.locator('[data-translation-action=retry]')
    more = page.locator('[data-translation-action=continue]')
    expect(retry).to_be_enabled()
    expect(retry).to_contain_text('878–941')
    expect(more).to_have_count(0 if historical else 1)
    expect(page.locator('body')).to_contain_text('Synthetic summary')
    assert not posts and page.evaluate('document.documentElement.scrollWidth <= innerWidth')
    page.screenshot(path=str(out / f'{engine}-{historical}.png'))
    page.locator('#episode-tab-transcript').click()
    expect(page.locator('#episode-transcript')).to_contain_text('Example 0.')
    page.go_back()
    expect(page.locator('#episode-summary')).to_be_visible()
    assert not posts
    consent = []
    page.once('dialog', lambda d: (consent.append(d.message), d.dismiss()))
    retry.focus()
    retry.press('Enter')
    assert '878–941' in consent[0] and 'personal quota' in consent[0] and 'again' in consent[0]
    expect(retry).to_be_focused()
    assert not posts
    page.once('dialog', lambda d: (consent.append(d.message), d.accept()))
    try:
        (retry if historical else more).click()
        expect(retry).to_be_disabled()
        if not historical:
            expect(more).to_be_disabled()
            assert '5' in consent[-1] and 'personal quota' in consent[-1]
        fx.STATE['calls'].clear()
    finally:
        release.set()
    expect(retry).to_be_enabled()
    assert ('GET', endpoint, None) in fx.STATE['calls']
    expect(page.locator('body')).to_contain_text('Synthetic summary')
    page.reload()
    expect(retry).to_be_enabled()
    expected = {'token': projection['token'], 'action': 'continue'}
    if historical:
        expected.update(action='retry', batch_id=batch['batch_id'], confirm_duplicate_quota=True)
    assert posts == [(endpoint + '/translation-recovery', expected, 'fixture-csrf')]
    for language in ['ru', 'de', 'es', 'fr']:
        page.evaluate("language => localStorage.setItem('keinemagie:interface-language:v1',language)", language)
        page.reload()
        expect(retry).to_be_enabled()
        expect(retry).to_contain_text('878–941')
        assert page.evaluate('document.documentElement.scrollWidth <= innerWidth')
        assert len(posts) == 1
    page.close()
    print('PASS', engine, 'historical', historical)


if __name__ == '__main__':
    server = ThreadingHTTPServer(('127.0.0.1', 0), RecoveryHandler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    try:
        with sync_playwright() as pw:
            for engine in ['chromium', 'webkit']:
                browser = getattr(pw, engine).launch(executable_path=os.getenv(engine.upper() + '_PATH'))
                for old in [True, False]:
                    exercise(browser, engine, f'http://127.0.0.1:{server.server_port}', old)
                browser.close()
    finally:
        server.shutdown()
