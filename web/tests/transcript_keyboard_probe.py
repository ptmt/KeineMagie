"""Compare macOS WebKit traversal against exact base with real DOM controls."""
from episode_fixture import Handler,JOB,PATH
import episode_fixture
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from playwright.sync_api import sync_playwright
import json
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
results=[]
try:
 with sync_playwright() as p:
  for engine in ['chromium','webkit']:
   browser=getattr(p,engine).launch()
   for version,root in [('base',Path('/private/tmp/km-transcript-compact-base/web')),('candidate',Path(__file__).resolve().parents[1])]:
    episode_fixture.ROOT=root
    context=browser.new_context();page=context.new_page()
    page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
    page.goto(f'http://127.0.0.1:{server.server_port}'+PATH+'?section=transcript')
    page.locator('#episode-mark-studied').wait_for()
    for key in ['Tab','Alt+Tab']:
     page.locator('#episode-mark-studied').focus();page.keyboard.press(key)
     results.append({'engine':engine,'source':version,'key':key,'active':page.evaluate("({tag:document.activeElement.tagName,id:document.activeElement.id,label:document.activeElement.getAttribute('aria-label'),pressed:document.activeElement.getAttribute('aria-pressed')})")})
    context.close()
   browser.close()
 Path('docs/evidence/transcript-compact/keyboard-probe.json').write_text(json.dumps(results,indent=2));print(json.dumps(results))
finally:server.shutdown()
