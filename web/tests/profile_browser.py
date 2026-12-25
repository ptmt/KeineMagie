"""Profile navigation and responsive layout with local synthetic accounts."""
from http.server import ThreadingHTTPServer
import os
from pathlib import Path
from threading import Thread

from playwright.sync_api import expect, sync_playwright
from episode_fixture import Handler, STATE

server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
Thread(target=server.serve_forever, daemon=True).start()
origin = f'http://127.0.0.1:{server.server_port}/'
try:
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch()
        page = browser.new_page(locale='en-US')
        errors = []
        page.on('pageerror', lambda error: errors.append(str(error)))
        page.goto(origin + '#translator')
        page.locator('#source-text').fill('Keep this draft')
        page.locator('#account').click()
        expect(page).to_have_url(origin + '#profile')
        expect(page.locator('main > section:visible')).to_have_id('profile')
        expect(page.locator('#account')).to_have_attribute('aria-current', 'page')
        expect(page.locator('dialog[open]')).to_have_count(0)
        expect(page.locator('#profile-cefr')).to_be_enabled()
        expect(page.locator('#provider-connect')).to_be_hidden()
        page.route('**/v1/provider', lambda route: route.fulfill(json={
            'connected': True, 'status': 'catalog_unavailable', 'selected_model': '',
            'message': 'Model catalog unavailable'
        }))
        with page.expect_response('**/v1/provider'):
            page.locator('#retry-session').click()
        expect(page.locator('#provider-status')).to_have_class('connected')
        expect(page.locator('#provider-detail')).to_be_hidden()
        expect(page.locator('#provider-connect')).to_be_hidden()
        connected = dict(de='Verbunden', es='Conectado', fr='Connecté', ru='Подключено', en='Connected')
        for width, theme in [(1280, 'light'), (390, 'dark'), (320, 'light'), (768, 'light')]:
            page.set_viewport_size(dict(width=width, height=844))
            page.emulate_media(color_scheme=theme)
            for locale in ['de', 'es', 'fr', 'ru', 'en']:
                page.select_option('#interface-language-account', locale)
                expect(page.locator('#interface-language-header')).to_have_value(locale)
                expect(page.locator('#provider-status')).to_have_text(connected[locale])
                assert page.evaluate('document.documentElement.scrollWidth <= innerWidth'), (width, locale)
            expect(page).to_have_title('Keine Magie · Profile')
            if directory := os.getenv('EVIDENCE_DIR'):
                page.screenshot(path=str(Path(directory) / f'profile-{width}.png'), full_page=True, animations="disabled")
        page.go_back()
        expect(page.locator('#source-text')).to_be_visible()
        expect(page.locator('#source-text')).to_have_value('Keep this draft')
        page.go_forward()
        expect(page.locator('#profile-cefr')).to_be_enabled()
        assert sum(path == '/v1/learning/profiles/de' for _, path, _ in STATE['calls']) == 2
        page.locator('#profile-back').click()
        expect(page.locator('#source-text')).to_be_visible()
        STATE['history'] = []
        page.goto(origin + '#profile')
        page.reload()
        expect(page.locator('#profile-cefr')).to_be_enabled()
        expect(page.locator('#profile-cefr')).to_have_value('B1')
        page.locator('#profile-history-label').click()
        expect(page.locator('#profile-history-empty')).to_have_text('No assessments yet.')
        page.locator('#profile-back').click()
        expect(page).to_have_url(origin + '#translator')
        STATE['signed'] = False
        page.goto(origin + '#profile')
        page.reload()
        page.locator('#profile-signin').click()
        expect(page.locator('#apple-login')).to_be_visible()
        expect(page.locator('#learning-profile')).to_be_hidden()
        assert not errors, errors
        browser.close()
        print('Profile navigation, draft, languages, layout, reload and guest access passed')
finally:
    server.shutdown()
