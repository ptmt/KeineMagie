"""Synthetic Go job through the real episode route. No external traffic."""
from typing import Any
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
base = dict(fx.JOB)
release = threading.Event()
posts = []


class RecoveryHandler(fx.Handler):
    def do_POST(self):
        data = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        posts.append((self.path, data, self.headers.get('X-CSRF-Token')))
        release.wait(5)
        self.reply({}, 409)


def exercise(browser, engine, origin, mode):
    sample = mode in ('desktop', 'mobile', 'library', 'feed', 'unblocked', 'legacy-retry', 'direct', 'unavailable', 'stale')
    if sample:
        # The 25 actual boundaries from the reported 304 / 1299 case.
        ends = [304,352,379,416,449,499,534,572,601,631,675,739,776,818,
                851,903,943,990,1022,1070,1128,1157,1198,1240,1286,1299]
        blocked = [{'batch_id':str(a), 'positions':list(range(a,b)), 'cause':'gateway'}
                   for a,b in zip(ends,ends[1:])]
        job: dict[str, Any] = dict(base, title='Karius & Baktus', episode_id='ep', state='failed',
                   coverage={'recognized_segments':1299,'translated_segments':304},
                   segments=[dict(seg,translation=seg['translation'] if i<304 else '')
                             for i,seg in enumerate(base['segments'][:1299])])
        if mode=='direct':
            job.pop('feed_id')
            job.pop('episode_id')
        if mode=='unavailable':
            job['translation_pending']=True
        elif mode != 'legacy-retry':
            job.update(translation_pending=True,translation_recovery={'token':'current','blocked':[] if mode=='unblocked' else blocked,'continue_batches':3 if mode in ('library','unblocked') else 0})
    else:
        suffix = '' if mode in ('modern', 'override') else '.' + mode
        job = json.loads(Path(os.environ['KM_RECOVERY_JSON'] + suffix).read_text())
    fx.JOB = job if sample else {**base, **job}
    fx.SUFFIX = hashlib.sha256(job['id'].encode()).hexdigest()[:12]
    path = fx.PATH.rsplit('-', 1)[0] + '-' + fx.SUFFIX
    endpoint = '/v1/podcasts/' + job['id']
    if mode == 'override':
        fx.JOB['translation_recovery']['historical_uncertainty'] = True
    posts.clear()
    release.clear()
    width = 1280 if mode=='desktop' else 320 if mode=='feed' else 390
    page = browser.new_page(viewport={'width': width, 'height': 844})
    def intercept(route):
        if not route.request.url.startswith(origin + '/'):
            return route.abort()
        if fx.fulfill_fixture_asset(route,origin):
            return
        if sample and route.request.url.endswith('/v1/podcasts/subscriptions'):
            return route.fulfill(json={'items':[{'id':'Fixture_Feed','title':'Radio RTW','episodes':[{'id':'ep','title':job['title']}]}]})
        if sample and route.request.url.endswith('/v1/podcasts'):
            return route.fulfill(json={'items':[{k:v for k,v in job.items() if k!='segments'}],'worker_available':True})
        route.continue_()
    page.route('**/*',intercept)
    page.add_init_script("if(!localStorage.getItem('keinemagie:interface-language:v1'))localStorage.setItem('keinemagie:interface-language:v1','ru')")
    errors=[]
    page.on('pageerror', lambda error: errors.append(str(error)))
    page.on('dialog', lambda d: (errors.append(d.message), d.dismiss()))
    listing=mode in ('library','feed','legacy-retry','direct','unavailable','stale')
    page.goto(origin + (('/#podcasts/feed/Fixture_Feed' if mode=='feed' else '/#podcasts') if listing else path + '?section=summary'))
    retry = page.locator('[data-translation-action=details]')
    if mode == 'completed':
        expect(page.locator('body')).to_contain_text('Synthetic summary')
        assert job['deletion_prohibited'] and not posts
        expect(page.locator('.destructive-action, [data-translation-action]')).to_have_count(0)
        page.close()
        print('PASS', engine, mode)
        return
    expect(retry).to_have_count(1)
    expect(retry).to_have_text('Подробнее')
    expect(page.locator('.podcast-progress').first).to_have_text('Перевод приостановлен')
    assert not posts and page.evaluate('document.documentElement.scrollWidth <= innerWidth')
    assert '305–352' not in page.locator('body').inner_text()
    page.screenshot(path=str(out / f'{engine}-{mode}.png'), animations='disabled')
    if not listing:
        page.locator('#episode-tab-transcript').click()
        expect(page.locator('#episode-transcript')).to_contain_text(job['segments'][0]['text'])
        page.go_back()
        expect(page.locator('#episode-summary')).to_be_visible()
    modal=page.locator('dialog.translation-dialog[open]')
    resume=modal.get_by_role('button',name='Продолжить перевод',exact=True)
    cancel=modal.get_by_role('button',name='Отмена',exact=True)
    retry.focus()
    retry.press('Enter')
    expect(cancel).to_be_focused()
    if sample:
        warning = modal.get_by_text('снова израсходовать часть месячной квоты')
        expect(warning).to_have_count(int(bool(job.get('translation_recovery', {}).get('blocked'))))
    if mode=='unavailable':
        expect(resume).to_have_count(0)
        cancel.click()
        assert not posts and not errors
        page.close()
        return
    expect(resume).to_be_enabled()
    if sample:
        expect(modal).to_contain_text('304 из 1299')
        expect(modal).to_contain_text('995')
    assert '305–352' not in modal.inner_text()
    assert modal.evaluate('d=>d.scrollWidth<=d.clientWidth')
    page.screenshot(path=str(out / f'{engine}-{mode}-dialog.png'), animations='disabled')
    page.keyboard.press('Tab')
    expect(resume).to_be_focused()
    page.keyboard.press('Escape')
    expect(retry).to_be_focused()
    retry.click()
    cancel.click()
    assert not posts
    retry.click()
    if mode=='stale':
        page.evaluate("location.hash='#podcasts/feed/Fixture_Feed'")
        expect(modal).to_have_count(0)
        assert not posts and not errors
        page.close()
        return
    try:
        fx.STATE['calls'].clear()
        resume.evaluate('b=>{b.click(); b.click()}')
        expect(retry).to_be_disabled()
    finally:
        release.set()
    expect(retry).to_be_enabled()
    if mode=='legacy-retry':
        assert posts==[(endpoint+'/retry',{},'fixture-csrf')]
    else:
        assert ('GET', endpoint, None) in fx.STATE['calls']
        projection=job['translation_recovery']
        expected = {'token':projection['token'],'action':'continue'}
        if projection['blocked']:
            expected.update(action='retry_remaining',confirm_duplicate_quota=True)
        assert posts == [(endpoint + '/translation-recovery', expected, 'fixture-csrf')]
    if mode=='mobile':
        for lang,label in [('en','Continue translation'),('de','Übersetzung fortsetzen'),('es','Continuar traducción'),('fr','Continuer la traduction')]:
            page.evaluate("l=>localStorage.setItem('keinemagie:interface-language:v1',l)",lang)
            page.reload()
            retry.click()
            expect(modal).to_contain_text(label)
            expect(modal).to_contain_text({'en':'monthly quota again', 'de':'erneut Monatskontingent',
                                           'es':'volver a consumir', 'fr':'à nouveau de votre quota mensuel'}[lang])
            assert modal.evaluate('d=>d.scrollWidth<=d.clientWidth')
            page.keyboard.press('Escape')
            assert len(posts)==1
    assert not errors,errors
    page.close()
    print('PASS', engine, mode)


if __name__ == '__main__':
    server = ThreadingHTTPServer(('127.0.0.1', 0), RecoveryHandler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    try:
        with sync_playwright() as pw:
            for engine in ['chromium', 'webkit']:
                browser = getattr(pw, engine).launch(executable_path=os.getenv(engine.upper() + '_PATH'))
                modes=['desktop','mobile','library','feed','unblocked','legacy-retry','direct','unavailable','stale']
                if os.getenv('KM_RECOVERY_JSON'):
                    modes+=['modern','override','historical','definite','invalid','legacy','completed']
                for old in modes:
                    exercise(browser, engine, f'http://127.0.0.1:{server.server_port}', old)
                browser.close()
    finally:
        server.shutdown()