"""Article UI and ambiguous batch retry. Synthetic API, no translation or audio."""
from pathlib import Path
from urllib.parse import urlparse
from playwright.sync_api import sync_playwright, expect

web = Path(__file__).resolve().parents[1]
article = ('Ein sehr langer Satz für einen langen Tag. ' * 30 + '\n') * 2
parts = [dict(title=f'Klima {i}', id=f'part{i}', text=line) for i, line in enumerate(article.splitlines(), 1)]
created = []
previews = []

def handle(route):
    path = urlparse(route.request.url).path
    if path == '/__fixture_session':
        return route.fulfill(json=dict(user=dict(id='test'), csrf_token='fixture'))
    if path == '/v1/learning/dictations':
        assert route.request.method == 'GET'
        return route.fulfill(json=dict(items=parts if created else []))
    if path.endswith('/article'):
        body = route.request.post_data_json
        if body['text'] == 'Ja! ' * 100:
            assert body['preview']
            return route.fulfill(json=dict(parts=parts, remaining=30))
        assert body['text'] == article
        if body['preview']:
            previews.append(body)
            return route.fulfill(json=dict(parts=parts, remaining=1 if body['title']=='Full' else 30))
        created.append(body)
        if len(created)==1:
            return route.abort('failed')
        return route.fulfill(json=dict(items=parts))
    assert not path.startswith('/v1/')
    route.fulfill(path=web / path.lstrip('/'))

with sync_playwright() as pw:
    browser = pw.chromium.launch()
    page = browser.new_page(viewport=dict(width=360,height=780))
    page.set_default_timeout(4000)
    errors = []
    page.on('pageerror', lambda e: errors.append(str(e)))
    page.route('https://dictation.test/**', handle)
    page.goto('https://dictation.test/tests/dictation-policy-fixture.html')
    page.get_by_role('button',name='Add text',exact=True).first.click()
    modal = page.locator('dialog[open]')
    title = modal.get_by_label('Title',exact=True)
    title.fill('Full')
    text = modal.locator('textarea')
    text.fill('Ja! ' * 100)
    expect(modal.locator('summary')).to_have_text('Dictations: 2')
    text.fill(article)
    assert text.input_value() == article, 'Article truncated'
    save = modal.locator('button[type=submit]')
    expect(modal.locator('.dictation-parts')).to_contain_text('1')
    expect(save).to_be_disabled()
    title.fill('Klima')
    expect(save).to_have_text('Save all (2)')
    expect(save).to_be_enabled()
    modal.locator('summary').click()
    expect(modal.locator('details p')).to_have_count(2)
    assert not created
    assert modal.evaluate('e=>e.scrollWidth<=e.clientWidth')
    save.click()
    expect(text).to_be_disabled()
    expect(save).to_have_text('Try again')
    expect(save).to_be_enabled()
    save.click()
    expect(page.locator('.dictation-card')).to_have_count(2)
    assert len(created)==2 and created[0]==created[1] and not created[0]['preview']
    assert len(previews)==2 and not errors, errors
    browser.close()
