"""Real UI and shared API; all requests intercepted, no provider or server."""
from pathlib import Path
from urllib.parse import urlparse
from playwright.sync_api import sync_playwright, expect

web = Path(__file__).resolve().parents[1]
legacy = dict(id='one', title='Test one', revision=7, mode='whole', step=0, replays=0,
              draft='Черновик', checked=False, plan=[dict(kind='whole', asset=0)], ready=[])
manual = dict(legacy, playback_policy_version=2, mode='sentences',
              pacing=dict(repeats=3, gap_seconds=4),
              playback=dict(cursor=0, listens=[], whole_starts=0),
              plan=[dict(kind='whole', asset=0)] + [dict(kind='sentence', asset=i) for i in (1, 2)])
token = 'ab' * 32
root = '/v1/learning/dictations'
html = """<!doctype html><meta charset=utf-8><link rel=stylesheet href=/styles.css>
<link rel=stylesheet href=/dictation.css><main id=dictation></main><script type=module>
import {createAPI} from '/core.mjs';import {mountDictation} from '/dictation.mjs';
mountDictation({host:document.querySelector('main'),api:createAPI(),locale:()=>'ru'})
.identity({user:{id:'fixture'},csrf_token:'fixture'});
</script>"""


def route(request):
    url = urlparse(request.request.url).path
    if url == '/':
        return request.fulfill(content_type='text/html', body=html)
    if url == root:
        return request.fulfill(json={'items': [record]})
    if url == root + '/one':
        return request.fulfill(json=record)
    if url.startswith(root + '/one/audio/') and url != root + '/one/audio/0':
        errors.append('unexpected continuation')
    if url == root + '/one/audio/0' and request.request.method == 'POST':
        posts.append(request.request.post_data_json)
        if len(posts) == 1:
            return request.fulfill(status=409, json=dict(code='speech_recovery_needed',
                reason='completed_audio_unavailable', retry_token=token))
        return request.fulfill(json={'ready': True})
    if url.endswith(('.mjs', '.css')):
        return request.fulfill(path=web / Path(url).name)
    request.abort()


with sync_playwright() as pw:
    for engine in (pw.chromium, pw.webkit):
        for record in (legacy, manual):
            posts, errors, prompts = [], [], []
            browser = engine.launch()
            page = browser.new_page(viewport={'width': 360, 'height': 800})
            page.set_default_timeout(4000)
            page.on('pageerror', lambda e: errors.append(str(e)))
            page.route('**/*', route)
            page.goto('https://fixture.invalid/')
            page.locator('.dictation-card').click()
            page.get_by_role('button', name='Подготовить аудио').click()
            retry = page.get_by_role('button', name='Создать аудио заново')
            expect(retry).to_be_enabled()
            assert page.evaluate('document.documentElement.scrollWidth <= innerWidth')
            def confirm(dialog):
                prompts.append(dialog.message)
                dialog.dismiss() if len(prompts) == 1 else dialog.accept()
            page.on('dialog', confirm)
            retry.click()
            assert posts == [{'revision': 7}] and 'платная попытка' in prompts[0]
            retry.press('Enter')
            expect(page.get_by_role('button', name='Слушать')).to_be_enabled()
            expect(page.locator('main textarea:visible')).to_have_value('Черновик')
            assert posts == [{'revision': 7}, {'revision': 7, 'retry_token': token}]
            assert len(prompts) == 2 and not errors, errors
            browser.close()
            print(engine.name, 'OK')