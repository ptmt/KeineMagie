"""Detail-first SPA module deadline: stable recovery and no late hidden mount."""
from episode_fixture import Handler, JOB
from http.server import ThreadingHTTPServer
from threading import Thread
from playwright.sync_api import sync_playwright, expect
from pathlib import Path
import os, json, subprocess

OUT = Path(os.environ['EVIDENCE_DIR']); OUT.mkdir(parents=True, exist_ok=True)
server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
Thread(target=server.serve_forever, daemon=True).start()
origin = f'http://127.0.0.1:{server.server_port}'
failures = []
try:
 with sync_playwright() as p:
  for engine in ['chromium', 'webkit']:
   browser = getattr(p, engine).launch(); page = browser.new_page()
   held = []; calls = []; errors = []
   page.on('pageerror', lambda e: errors.append(str(e)))
   page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
   def route(r):
    calls.append([r.request.method, r.request.url[len(origin):]])
    if os.environ.get('APP_SHA') and r.request.url.endswith('/app.mjs'):
     r.fulfill(content_type='text/javascript',body=subprocess.check_output(['git','show',os.environ['APP_SHA']+':web/app.mjs']))
    elif r.request.url.endswith('/episode-view.mjs'): held.append(r)
    else: r.continue_()
   page.route('**/*', route)
   try:
    page.goto(origin + '/#podcasts/job/' + JOB['id'], wait_until='commit')
    page.wait_for_function("()=>document.querySelector('#header-account')?.dataset.identityKnown==='true'")
    page.wait_for_timeout(500)
    assert any((c[1] == '/v1/podcasts/' + JOB['id'] or c[1].startswith('/v1/podcasts/episodes/')) for c in calls)
    assert held, 'module actually held while full detail completes'
    if not os.environ.get('DEADLINE_ONLY'):expect(page.locator('.episode-public-shell')).to_be_visible(timeout=500)
    expect(page.locator('.episode-shell-retry')).to_be_visible(timeout=10000)
    page.wait_for_timeout(8500)  # No automatic restart or disappearing error.
    expect(page.locator('.episode-shell-retry')).to_be_visible(timeout=500)
    for r in held: r.continue_()
    page.wait_for_timeout(250)
    assert page.locator('.episode-heading h2').count() == 0, 'expired completion cannot mount'
    expect(page.locator('.episode-shell-retry')).to_be_visible(timeout=500)
    before = len([c for c in calls if (c[1] == '/v1/podcasts/' + JOB['id'] or c[1].startswith('/v1/podcasts/episodes/'))])
    page.locator('.episode-shell-retry').evaluate('(e)=>{e.click();e.click()}')
    expect(page.locator('.episode-heading h2')).to_be_visible()
    assert page.locator('.episode-heading h2').count() == 1
    page.wait_for_timeout(300)
    assert len([c for c in calls if (c[1] == '/v1/podcasts/' + JOB['id'] or c[1].startswith('/v1/podcasts/episodes/'))]) == before, 'module retry reuses detail'
    assert not errors, errors
    assert all(c[0] == 'GET' for c in calls)
    print(json.dumps({'engine': engine, 'passed': True, 'calls': calls}), flush=True)
   except Exception as e:
    page.screenshot(path=str(OUT / f'{engine}-failure.png'))
    failures.append([engine, str(e)])
    print(json.dumps({'engine': engine, 'failure': str(e), 'calls': calls, 'errors': errors}), flush=True)
   finally: browser.close()
finally: server.shutdown()
assert not failures, failures
