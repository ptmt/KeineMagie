"""Guest editor gate, real web UI and local synthetic session only."""
from pathlib import Path
from typing import Any
from playwright.sync_api import sync_playwright

fixture = Path(__file__).with_name('episode_browser.py')
ns: dict[str, Any] = {'__file__': str(fixture)}
exec(compile(fixture.read_text().split('try:\n with sync_playwright()')[0], str(fixture), 'exec'), ns)
try:
    with sync_playwright() as pw:
        for engine, width, locale, label in [(pw.chromium, 390, 'en', 'Sign in to continue'),
                                             (pw.webkit, 1280, 'ru', 'Войдите, чтобы продолжить')]:
            browser = engine.launch()
            page = browser.new_page(locale=locale, viewport={'width': width, 'height': 820})
            page.set_default_timeout(4000)
            ns['SIGNED'] = False
            page.goto(ns['origin'])
            invite = page.locator('#editor-sign-in')
            invite.wait_for()
            assert invite.inner_text() == label and page.locator('#source-text').is_disabled()
            assert not page.locator('#account-indicator').is_visible()
            invite.click()
            page.locator('#account-dialog[open]').wait_for()
            page.keyboard.press('Escape')
            ns['SIGNED'] = True
            page.reload()
            page.wait_for_selector('#source-text:enabled')
            assert not invite.is_visible() and page.locator('#account-indicator').is_visible()
            browser.close()
finally:
    ns['server'].shutdown()
