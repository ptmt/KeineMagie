"""Live web UI, local API fixtures. No provider calls."""
from datetime import date, timedelta
from http.server import ThreadingHTTPServer
import json
import re
import os
from pathlib import Path
from threading import Thread
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import expect, sync_playwright
from episode_fixture import Handler


def snapshot():
    return dict(observations=[], actions=[], turns=[
        dict(id='old', at='2000-01-01T10:00:00Z', state='completed', message='Earlier chat'),
        dict(id='ad', state='completed', kind='cloze', language='de', target='grammar',
             source_id='translation:ad', message='Fill in the blank.',
             prompt='Ich habe ___ Anzeigentyp geändert.',
             clue='Refers to the specific ad type that was changed, equivalent to “the” here.')
    ])


class Server(ThreadingHTTPServer):
    request_queue_size = 32


class Coach(Handler):
    def do_GET(self):
        if self.path == '/v1/learning/coach':
            return self.reply(data)
        if self.path.startswith('/v1/learning/activity?'):
            start = date.fromisoformat(parse_qs(urlsplit(self.path).query)['start'][0])
            return self.reply(dict(sources={'coach': 'retained'}, days=[
                dict(date=str(start + timedelta(days=i)), known_count=n)
                for i, n in enumerate([3, 4, 1, 10, 0, 2, 0])]))
        return super().do_GET()

    def do_POST(self):
        if self.path != '/v1/learning/coach':
            return self.mutate()
        b = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        calls.append(b)
        if b['action'] == 'recheck':
            data['turns'][-1]['attempt'].update(assessment_state='completed', outcome='wrong')
        return self.reply(data)


out = Path(os.environ['TMPDIR']) / 'coach-answer-retry'
out.mkdir(exist_ok=True)

with Server(('127.0.0.1', 0), Coach) as server, sync_playwright() as p:
    Thread(target=server.serve_forever, daemon=True).start()
    browser = p.chromium.launch(executable_path=os.getenv('CHROMIUM_PATH'))
    try:
        for width, height, theme in [(1280, 900, 'light'), (856, 770, 'light'),
                                     (390, 844, 'dark'), (320, 640, 'light')]:
            data, calls, errors = snapshot(), [], []
            task = data['turns'][-1]
            task.update(answer_reveals=1, attempt=dict(id='saved', answer='ohne', outcome='ambiguous', assessment_state='failed'))
            data['turns'].insert(1, dict(task,id='before',attempt=dict(id='ok', answer='den', outcome='correct',assessment_state='completed')))
            page = browser.new_page(viewport=dict(width=width, height=height), color_scheme=theme)
            page.on('pageerror', lambda e: errors.append(str(e)))
            page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
            page.goto(f'http://127.0.0.1:{server.server_port}/#coach')
            answer = page.locator('.coach-answer').last
            expect(answer).to_have_text('ohne')
            retry = page.locator('.coach-assessment').last.get_by_role('button',name='Check again with AI')
            expect(retry).to_be_visible(timeout=2000)
            assert answer.evaluate("e=>getComputedStyle(e,'::before').content.includes('Your answer')")
            assert page.locator('[data-turn=ad]').evaluate("e=>parseFloat(getComputedStyle(e).borderTopWidth)>0")
            page.locator('#coach').evaluate('e=>Promise.all(e.getAnimations({subtree:true}).filter(a=>a.effect.getTiming().iterations===1).map(a=>a.finished.catch(()=>{})))')
            page.screenshot(path=out / f'{width}.png')
            page.once('dialog',lambda d:d.dismiss())
            retry.click()
            assert not any(c['action']=='recheck' for c in calls)
            page.once('dialog',lambda d:d.accept())
            retry.click()
            expect(retry).to_have_count(0)
            expect(page.locator('.coach-assessment').last).to_have_class(re.compile('coach-incorrect'))
            assert [(c['turn_id'], c.get('expected_attempt_id')) for c in calls if c['action']=='recheck']==[('ad', 'saved')]
            expect(answer).to_have_text('ohne')
            assert not errors,errors
            page.close()
    finally:
        browser.close()
        server.shutdown()
