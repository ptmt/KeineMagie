"""Actual shipped HTML/modules, synthetic API only. No owner credentials or paid calls."""
from pathlib import Path
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from threading import Thread
import json, os
from playwright.sync_api import sync_playwright
ROOT = Path(__file__).resolve().parents[1]
class Handler(SimpleHTTPRequestHandler):
    def __init__(self, *a, **kw): super().__init__(*a, directory=str(ROOT), **kw)
    def log_message(self, *a): pass
server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
Thread(target=server.serve_forever, daemon=True).start()
try:
    with sync_playwright() as p:
        for engine in os.environ.get('BROWSERS', 'chromium,webkit').split(','):
            browser = getattr(p, engine).launch()
            page = browser.new_page(locale='ru-RU')
            errors = []
            page.on('pageerror', lambda e: errors.append(str(e)))
            page.add_init_script("""
                AbortSignal.timeout = undefined;
                window.__calls=[];window.__mode=window.name||'guest';window.__held=[];
                window.fetch=async (path,opts={})=>{
                    window.__calls.push(path);
                    const reply=(v,s=200)=>new Response(JSON.stringify(v),{status:s});
                    if(path==='/v1/web/config')return reply({apple_available:false,pairing_available:true});
                    if(path==='/v1/web/session'){
                        if(window.__mode==='revoked-body')return new Response(new ReadableStream({start(){}}),{status:401});
                        if(window.__mode==='body')return new Response(new ReadableStream({start(){}}),{status:200});
                        if(window.__mode==='hold')return new Promise(resolve=>window.__held.push(resolve));
                        if(window.__mode==='fail')throw new TypeError('fixture transport unavailable');
                        return window.__mode==='guest'?reply({},401):reply({user:{id:'fixture-owner'},csrf_token:'fixture-csrf'});
                    }
                    if(path==='/v1/translations'||path==='/v1/provider')return new Promise(()=>{});
                    if(path==='/v1/podcasts/subscriptions')return reply({items:[{id:'Feed_A',title:'Private fixture podcast',episodes:[]}]});
                    if(path==='/v1/podcasts')return reply({items:[],worker_available:true});
                    return reply({},404);
                };
            """)
            base = os.environ.get('BASE_URL', f'http://127.0.0.1:{server.server_port}')
            page.goto(base+'/#podcasts')
            page.wait_for_timeout(500)
            checking = page.locator('#podcast-notice').inner_text()
            print(json.dumps({'engine':engine,'notice':checking,'errors':errors,'calls':page.evaluate('window.__calls')},ensure_ascii=False))
            assert 'Проверка сеанса' not in checking, 'Session checking is permanently stuck without AbortSignal.timeout'
            assert not errors, errors
            assert '/v1/web/session' in page.evaluate('window.__calls')
            # Authenticated fixture: hold provider/history; session alone unlocks podcasts.
            page.evaluate("window.__mode='owner';window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
            page.locator('#podcast-content').get_by_text('Private fixture podcast',exact=True).wait_for()
            assert '/v1/provider' not in page.evaluate('window.__calls')
            page.evaluate("window.__mode='hold';document.querySelector('#retry-session').click()")
            page.wait_for_timeout(100)
            before=page.evaluate("window.__calls.filter(p=>p==='/v1/web/session').length")
            page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
            page.wait_for_timeout(200)
            after=page.evaluate("window.__calls.filter(p=>p==='/v1/web/session').length")
            assert after==before+1, 'Restored page must replace a suspended session reader immediately'
            assert 'Private fixture podcast' in page.locator('#podcast-content').inner_text(), 'Keep verified same-owner content during revalidation'
            page.evaluate("window.__held[0](new Response(JSON.stringify({user:{id:'stale-owner'},csrf_token:'stale'})))")
            page.wait_for_timeout(100)
            assert 'Private fixture podcast' in page.locator('#podcast-content').inner_text()
            assert 'в фоне' in page.locator('#podcast-notice').inner_text(), 'Old finalizer must not clear replacement checking state'
            page.wait_for_function("() => document.querySelector('#podcast-notice').textContent.includes('Не удалось')",timeout=11000)
            retry=page.locator('#podcast-reload')
            assert retry.inner_text() == 'Проверить снова', 'Session failure must label its retry explicitly'
            assert retry.is_visible(), 'Bounded failure must expose an explicit retry'
            page.evaluate("window.__mode='guest'")
            retry.click()
            page.wait_for_function("() => !document.querySelector('#podcast-content').textContent")
            page.evaluate("window.__held[1](new Response(JSON.stringify({user:{id:'stale-owner'},csrf_token:'stale'})))")
            page.wait_for_timeout(100)
            assert not page.locator('#podcast-content').inner_text(), 'Late timed-out identity must not revive revoked content'
            assert not errors, errors
            page.evaluate("window.name='hold'")
            page.reload()
            page.wait_for_function("() => document.querySelector('#podcast-notice').textContent.includes('Не удалось')",timeout=11000)
            assert not page.locator('#podcast-content').inner_text(), 'Cold failed identity never grants private access'
            assert page.locator('#podcast-reload').is_visible() and page.locator('#podcast-reload').is_enabled()
            page.evaluate("window.__mode='fail'")
            page.locator('#podcast-reload').click()
            page.wait_for_function("() => document.querySelector('#podcast-notice').textContent.includes('Не удалось')")
            assert page.locator('#podcast-reload').is_enabled(), 'Transport failure must remain retryable'
            page.evaluate("window.__mode='owner'")
            page.locator('#podcast-reload').click()
            page.locator('#podcast-content').get_by_text('Private fixture podcast',exact=True).wait_for()
            assert '/v1/provider' not in page.evaluate('window.__calls')
            assert not errors, errors
            page.evaluate("window.__mode='body';document.querySelector('#retry-session').click()")
            page.wait_for_function("() => document.querySelector('#podcast-notice').textContent.includes('Не удалось')",timeout=11000)
            assert 'Private fixture podcast' in page.locator('#podcast-content').inner_text(), 'Stalled success body is bounded without fabricating revocation'
            page.evaluate("window.__mode='revoked-body';document.querySelector('#retry-session').click()")
            page.wait_for_function("() => !document.querySelector('#podcast-content').textContent", timeout=1000)
            assert not errors, errors
            print(json.dumps({'engine':engine,'lifecycle_and_cold_retry':'passed','errors':errors}))
            browser.close()
finally:
    server.shutdown()
