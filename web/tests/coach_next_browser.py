"""Live web UI, local API fixtures. No provider calls."""
from datetime import date, timedelta
from http.server import ThreadingHTTPServer
import json
import os
from pathlib import Path
from threading import Event, Thread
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
        if b['action'] == 'answer' and b['text'] == 'Explain the case here':
            assert b['allow_clarification']
            data['turns'].append(dict(id=b['request_id'], state='completed', kind='clarification',
                                      text=b['text'], message='This verb takes the accusative.'))
        elif b['action'] == 'answer':
            task = data['turns'][-1]
            task['attempt'] = dict(id=b['request_id'], answer=b['text'], assessment_state='completed',
                                   outcome='correct', assessment={'verdict': 'correct'})
            task['explanation'] = 'Correct. “Den” is the accusative masculine form of the definite article used with “Anzeigentyp” here.'
            data['actions'] = [dict(action='more', turn_id='')]
        if b['action'] == 'skip':
            task = data['turns'][-1]
            task['attempt'] = dict(id=b['request_id'], answer='', outcome='skipped')
            data['actions'] = [dict(action='more', turn_id='')]
        if b['action'] == 'more':
            ready.wait(8)
            data['turns'].append(dict(id=b['request_id'], state='completed', kind='cloze',
                                      message='Complete the sentence.', language='de', target='grammar',
                                      prompt='Wir warten ___ den nächsten Zug.',
                                      clue='Which preposition goes with warten?'))
            data['actions'] = [dict(action='reveal', turn_id=b['request_id'])]
        return self.reply(data)


out = Path(os.environ['TMPDIR']) / 'coach-next'
out.mkdir(exist_ok=True)
ready = Event()
with Server(('127.0.0.1', 0), Coach) as server, sync_playwright() as p:
    Thread(target=server.serve_forever, daemon=True).start()
    browser = p.chromium.launch(executable_path=os.getenv('CHROMIUM_PATH'))
    try:
        for width, height, theme in [(1280, 900, 'light'), (856, 770, 'light'),
                                     (390, 844, 'dark'), (320, 640, 'light')]:
            data, calls, errors = snapshot(), [], []
            ready.clear()
            page = browser.new_page(viewport=dict(width=width, height=height), color_scheme=theme)
            page.on('pageerror', lambda e: errors.append(str(e)))
            page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
            page.goto(f'http://127.0.0.1:{server.server_port}/#coach')
            draft = page.locator('#coach-input')
            plus = page.locator('.coach-menu-trigger')
            expect(draft).to_have_attribute('placeholder', 'Answer or ask…', timeout=10000)
            draft.fill('den')
            expect(page.get_by_role('button', name='Send', exact=True)).to_be_enabled()
            draft.press('Enter')
            expect(page.locator('.coach-success')).to_be_visible()
            expect(page.locator('.coach-typing')).to_have_text('Preparing the next exercise…')
            expect(page.locator('.coach-stop')).to_be_enabled()
            ready.set()
            expect(page.locator('.coach-prompt')).to_have_count(2)
            expect(page.locator('.coach-answer')).to_have_text('den')
            expect(page.locator('.coach-explanation')).to_have_text('“Den” is the accusative masculine form of the definite article used with “Anzeigentyp” here.')
            expect(draft).to_have_attribute('placeholder', 'Answer or ask…')
            expect(draft).to_be_focused()
            expect(draft).to_have_value('')
            mic = page.locator('.coach-composer-shell').get_by_role('button', name='Spoken answer')
            expect(mic).to_be_visible()
            expect(mic).to_have_text('')
            expect(page.get_by_role('button', name='Ask a question')).to_have_count(0)
            plus.hover()
            page.wait_for_timeout(300)
            page.screenshot(path=out / f'{width}.png')
            assert plus.evaluate("""b=>{
                const shell=b.parentElement, sr=shell.getBoundingClientRect(), br=b.getBoundingClientRect();
                const send=shell.querySelector('button[type=submit]').getBoundingClientRect();
                return getComputedStyle(b).borderRadius==='50%' && br.width===44 && br.height===44 &&
                    (br.x-sr.x)===(sr.right-send.right) && (br.y-sr.y)===(br.x-sr.x) &&
                    parseFloat(getComputedStyle(shell).borderTopLeftRadius)===sr.height/2;
            }""")
            assert page.evaluate('document.documentElement.scrollWidth <= innerWidth')
            expect(page.locator('.coach-prompt').last).to_be_in_viewport(ratio=1)
            assert [b['action'] for b in calls if b['action'] not in ('entry', 'seen')] == ['answer', 'more']
            toggle = page.locator('.coach-source summary')
            toggle.click()
            expect(page.locator('.coach-source a')).to_be_in_viewport(ratio=1)
            page.keyboard.press('Escape')
            expect(toggle).to_be_focused()
            skip = page.get_by_role('button', name='Skip', exact=True)
            skipped_id = mic.get_attribute('data-spoken-turn')
            skip.click()
            expect(page.locator('.coach-prompt')).to_have_count(3)
            expect(page.locator('.coach-unanswered')).to_have_text('Skipped')
            expect(page.locator('.coach-answer')).to_have_count(1)
            expect(skip).to_have_count(1)
            expect(mic).to_be_enabled()
            assert mic.get_attribute('data-spoken-turn') != skipped_id
            assert [b['action'] for b in calls if b['action'] not in ('entry', 'seen')] == ['answer', 'more', 'skip', 'more']
            draft.fill('Explain the case here')
            draft.press('Enter')
            expect(page.locator('.coach-messages')).to_contain_text('This verb takes the accusative.')
            expect(page.locator('.coach-prompt')).to_have_count(3)
            expect(draft).to_have_value('')
            expect(mic).to_be_enabled()
            page.route('**/v1/learning/coach/spoken', lambda route: route.fulfill(status=503, json={}))
            mic.click()
            expect(page.locator('.coach-spoken-dialog')).to_be_visible()
            page.keyboard.press('Escape')
            expect(page.locator('.coach-spoken-dialog')).to_be_hidden()

            # A saved answer can outlive the page that submitted it. Daily entry
            # returns history unchanged when the day's prompt was already claimed.
            data, calls = snapshot(), []
            yesterday = (date.today() - timedelta(days=1)).isoformat() + 'T12:00:00Z'
            data['turns'][-1].update(at=yesterday, attempt=dict(
                id='saved', at=yesterday, answer='den', assessment_state='completed', outcome='correct'))
            data['actions'] = [dict(action='more', turn_id='')]
            page.reload()
            expect(page.locator('.coach-prompt').last).to_have_text('Wir warten ___ den nächsten Zug.')
            expect(draft).to_have_attribute('placeholder', 'Answer or ask…')
            expect(page.locator('.coach-skip')).to_have_count(1)
            assert [b['action'] for b in calls if b['action'] != 'seen'] == ['entry', 'more']
            assert not errors, errors
            page.close()
        print('PASS: answer, feedback, auto-next, composer hover and source menu at four viewport sizes')
    finally:
        ready.set()
        browser.close()
        server.shutdown()
