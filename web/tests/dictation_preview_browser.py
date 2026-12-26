"""Mounted dictation preview with local, synthetic translations and no paid audio."""
import os
from pathlib import Path
from urllib.parse import urlparse
from playwright.sync_api import expect, sync_playwright

web = Path(__file__).resolve().parents[1]
out = os.environ.get('DICTATION_PREVIEW_EVIDENCE')
title = 'SZ - Was kann das Individuum schon tun? Oh, eine ganze Menge 1'
source = 'Was kann ein einzelner Mensch für das Klima tun? Anna fährt jetzt mit dem Rad zur Arbeit. Auf ihre Einladung hin lassen auch zwei Kollegen das Auto stehen.'
translation = 'Что может сделать один человек для защиты климата? Теперь Анна ездит на работу на велосипеде. По её предложению двое коллег тоже оставляют машину дома.'
plan = [dict(kind='whole', asset=0)]
for n in range(1, 4):
    for i in range(3):
        plan.append(dict(kind='sentence_repeat' if i else 'sentence', asset=n, sentence=n, fragment=1))
plan.append(dict(kind='final', asset=0))
record = dict(id='preview', title=title, language='de', mode='sentences', draft='', ready=[], revision=0,
              playback_policy_version=2, pacing=dict(repeats=3, gap_seconds=3), playback=dict(cursor=0), plan=plan)

def handle(route):
    path = urlparse(route.request.url).path
    if path == '/__fixture_session':
        return route.fulfill(json=dict(user=dict(id='test'), csrf_token='fixture'))
    if path == '/v1/learning/dictations':
        return route.fulfill(json=dict(items=[dict(id='preview', title=title)]))
    if path.endswith('/preview/preview'):
        if route.request.method == 'PUT':
            assert route.request.post_data_json == dict(text='Unter ' + source, revision=0)
            return route.fulfill(json=dict(record, revision=1))
        if route.request.method == 'GET':
            return route.fulfill(json=dict(text=source, can_translate=True))
        return route.fulfill(json=dict(translation=translation))
    if path == '/v1/learning/dictations/preview':
        return route.fulfill(json=record)
    if '/audio/' in path:
        return route.fulfill(json=dict(ready=True))
    file = web / path.lstrip('/')
    route.fulfill(path=file)

with sync_playwright() as pw:
    browser = pw.chromium.launch()
    page = browser.new_page()
    errors = []
    page.on('pageerror', lambda e: errors.append(str(e)))
    page.route('https://dictation.test/**', handle)
    page.goto('https://dictation.test/tests/dictation-policy-fixture.html')
    page.locator('.dictation-card').click()
    preview = page.locator('.dictation-preview')
    original, translated = preview.locator('[lang=de]'), preview.locator('[lang=ru]')
    expect(original).to_have_text(source)
    expect(translated).to_have_text(translation)
    edit = preview.get_by_role('button', name='Edit text')
    edit.click(timeout=2000)
    editor = page.locator('dialog[open] textarea')
    expect(editor).to_have_value(source)
    editor.fill('')
    expect(page.locator('dialog[open] button[type=submit]')).to_be_disabled()
    page.keyboard.press('Escape')
    expect(original).to_have_text(source)
    player = page.locator('.dictation-player > button').first
    draft = page.locator('.dictation-work textarea')
    timeline = page.locator('.dictation-timeline')
    check = page.get_by_role('button', name='Check', exact=True)
    expect(timeline).to_have_count(0)
    expect(draft).to_have_count(0)
    expect(check).to_have_count(0)
    for width in [1100, 760, 390, 320]:
        page.set_viewport_size(dict(width=width, height=900))
        for theme in ['light', 'dark']:
            page.emulate_media(color_scheme=theme)
            for locale in ['de', 'ru', 'es', 'fr', 'en']:
                page.get_by_label('Fixture locale').select_option(locale)
                a, b = original.bounding_box(), translated.bounding_box()
                if width > 600:
                    assert a['x'] + a['width'] < b['x'] and a['y'] == b['y']
                else:
                    assert a['y'] + a['height'] < b['y'] and a['x'] == b['x']
                assert page.evaluate('document.documentElement.scrollWidth <= innerWidth')
                assert preview.bounding_box()['width'] == player.bounding_box()['width']
                assert preview.evaluate('e => e.scrollHeight <= e.clientHeight + 1')
                expect(timeline).to_have_count(0)
            if out:
                page.locator('main').screenshot(path=f'{out}/{width}-{theme}.png', animations='disabled')
    edit.click()
    editor.fill('Unter ' + source)
    editor.evaluate('e => e.setSelectionRange(2, 4)')
    page.get_by_label('Fixture locale').evaluate("e => {e.value='ru';e.dispatchEvent(new Event('change'))}")
    expect(editor).to_have_value('Unter ' + source)
    assert editor.evaluate('e=>[e.selectionStart,e.selectionEnd]') == [2,4]
    assert editor.evaluate('e=>e.closest("dialog").scrollWidth <= e.closest("dialog").clientWidth')
    if out:
        page.screenshot(path=f'{out}/edit.png')
    page.locator('dialog[open] button[type=submit]').click()
    expect(original).to_have_text('Unter ' + source)
    expect(translated).to_have_count(0)
    page.get_by_label('Fixture locale').select_option('en')
    assert page.evaluate('calls.filter(c=>c.method==="PUT").length') == 1
    assert page.evaluate('calls.filter(c=>c.method==="POST").map(c=>c.path)') == ['/v1/learning/dictations/preview/preview']
    page.get_by_role('button', name='More options').click()
    expect(page.get_by_role('button', name='Show original')).to_have_count(0)
    page.get_by_role('button', name='Close', exact=True).click()
    player.click()
    expect(preview).to_have_count(0)
    expect(player).to_have_text('Play')
    expect(draft).to_be_visible()
    expect(draft).to_have_value('')
    expect(check).to_be_visible()
    toggle = page.locator('.dictation-outline-toggle')
    expect(toggle).to_be_visible()
    expect(toggle).to_have_attribute('aria-expanded', 'false')
    expect(toggle).to_contain_text('Whole text first')
    expect(timeline).to_be_hidden()
    toggle.click()
    expect(timeline).to_be_visible()
    expect(timeline.locator('[data-timeline-phase]')).to_have_count(5)
    assert timeline.bounding_box()['y'] < player.bounding_box()['y']
    toggle.click()
    expect(timeline).to_be_hidden()
    page.set_viewport_size(dict(width=760, height=900))
    page.emulate_media(color_scheme='light')
    expect(toggle).to_be_hidden()
    expect(timeline).to_be_visible()
    assert timeline.evaluate("e => e.children[0].offsetTop < e.children[1].offsetTop")
    assert timeline.bounding_box()['x'] + timeline.bounding_box()['width'] < draft.bounding_box()['x']
    assert draft.bounding_box()['width'] == player.bounding_box()['width']
    if out:
        page.locator('main').screenshot(path=f'{out}/dictation.png', animations='disabled')
    page.get_by_role('button', name='More options').click()
    expect(page.get_by_role('button', name='Show original')).to_be_visible()
    page.get_by_role('button', name='Close', exact=True).click()
    assert source not in page.locator('main').inner_text()
    assert not errors, errors
    browser.close()
