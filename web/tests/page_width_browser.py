"""Check that the web pages align with the Podcasts library."""
from http.server import ThreadingHTTPServer
from os import getenv
from threading import Thread

from playwright.sync_api import sync_playwright
from episode_fixture import Handler, PATH


def bounds(page, selector):
    element = page.locator(selector)
    element.wait_for(state='visible')
    assert page.evaluate('document.documentElement.scrollWidth <= innerWidth'), selector
    return element.evaluate('el => { const r = el.getBoundingClientRect(); return [r.left, r.right] }')


with ThreadingHTTPServer(('127.0.0.1', 0), Handler) as server, sync_playwright() as p:
    Thread(target=server.serve_forever, daemon=True).start()
    origin = f'http://127.0.0.1:{server.server_port}'
    browser = p.chromium.launch(executable_path=getenv('CHROMIUM_PATH'))
    page = browser.new_page()
    try:
        for width in (1440, 900, 390, 320):
            page.set_viewport_size({'width': width, 'height': 900})
            page.goto(origin + '/#podcasts')
            library = bounds(page, '#podcasts > .section-heading')
            for section in ('translator', 'dictation', 'coach'):
                page.locator(f'.section-nav a[href="#{section}"]').click()
                actual = bounds(page, '#' + section)
                assert actual == library, (width, section, actual, library)
            page.goto(origin + PATH)
            reader = bounds(page, '.episode-reader:not(.episode-public-shell)')
            assert reader == library, (width, 'episode', reader, library)
    finally:
        browser.close()
        server.shutdown()
