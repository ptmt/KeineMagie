"""Cold podcast mount/notice trace: real shipped modules, held synthetic API only."""
from pathlib import Path
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from threading import Thread
import json, os
from playwright.sync_api import sync_playwright
ROOT = Path(os.environ.get('ASSET_ROOT', Path(__file__).resolve().parents[1]))
OUT = Path(os.environ.get('EVIDENCE_DIR', '/Users/tinyserve/.hermes/cache/scratch/podcast-checking'))
OUT.mkdir(parents=True, exist_ok=True)
WIDTH=int(os.environ.get('WIDTH','390'))
ORDER=os.environ.get('ORDER','config-first')
FEEDS=[{'id':f'Feed_{i}','title':f'Fixture podcast {i}','episodes':[{'id':f'Episode_{i}','title':f'Fixture episode {i}','published':'2026-11-30T12:00:00Z'}]} for i in range(8)]
class Handler(SimpleHTTPRequestHandler):
    def __init__(self, *a, **kw): super().__init__(*a, directory=str(ROOT), **kw)
    def log_message(self, *a): pass
server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
Thread(target=server.serve_forever, daemon=True).start()
results=[]
try:
    with sync_playwright() as p:
        for engine in os.environ.get('BROWSERS','chromium,webkit').split(','):
            browser=getattr(p,engine).launch()
            page=browser.new_page(locale='ru-RU',viewport={'width':WIDTH,'height':844})
            held={}; calls=[]; errors=[]
            page.on('pageerror',lambda e: errors.append(str(e)))
            def api(route):
                assert route.request.method=='GET', 'Fixture must never dispatch a paid/mutating request'
                path=route.request.url.split(server.server_port.__str__())[-1]
                calls.append(path)
                held.setdefault(path,[]).append(route)
            page.route('**/v1/**',api)
            page.add_init_script("""window.trace=[];window.mounts=0;window.unmounts=0;
              document.addEventListener('DOMContentLoaded',()=>{
                const content=document.querySelector('#podcast-content');
                window.fullContentMounts=1;window.fullContentUnmounts=0;
                const countRoot=n=>Number(n.id==='podcast-content')+(n.querySelectorAll?.('#podcast-content').length||0);
                new MutationObserver(records=>{for(const r of records){for(const n of r.addedNodes)window.fullContentMounts+=countRoot(n);for(const n of r.removedNodes)window.fullContentUnmounts+=countRoot(n);}}).observe(document.body,{childList:true,subtree:true});
                const sample=()=>{const state={notice:document.querySelector('#podcast-notice').textContent,
                  skeletons:content.querySelectorAll('.podcast-skeleton').length,
                  lists:content.querySelectorAll('.podcast-list').length,
                  rows:content.querySelectorAll('.podcast-episode').length, busy:content.getAttribute('aria-busy')};
                  if(JSON.stringify(state)!==JSON.stringify(window.trace.at(-1)))window.trace.push(state);};
                new MutationObserver(records=>{for(const r of records){for(const n of r.addedNodes)if(n.matches?.('.podcast-list'))window.mounts++;for(const n of r.removedNodes)if(n.matches?.('.podcast-list'))window.unmounts++;}sample();}).observe(content,{childList:true,subtree:true,attributes:true});
                new MutationObserver(sample).observe(document.querySelector('#podcast-notice'),{childList:true});sample();
              });""")
            def flush(path,value,status=200):
                page.wait_for_function('true')
                assert held.get(path), (path,calls)
                routes=held.pop(path)
                for r in routes:r.fulfill(status=status,content_type='application/json',body=json.dumps(value))
                page.wait_for_timeout(200)
            page.goto(f'http://127.0.0.1:{server.server_port}/#podcasts')
            page.wait_for_timeout(350)
            initial=page.evaluate("window.initialShell=[...document.querySelectorAll('#podcast-content .podcast-skeleton')]; ({shells:initialShell.length,noticeOpacity:getComputedStyle(document.querySelector('#podcast-notice')).opacity,top:document.querySelector('#podcast-content').getBoundingClientRect().top})")
            page.screenshot(path=str(OUT/f'{engine}-01-checking.png'))
            # Hold identity beyond the shipped 800ms CSS defer, so the real
            # paint-only blank -> checking transition is measured as well.
            page.wait_for_timeout(900)
            initial['slowNoticeOpacity']=page.locator('#podcast-notice').evaluate('(n)=>getComputedStyle(n).opacity')
            page.screenshot(path=str(OUT/f'{engine}-01b-slow-checking.png'))
            if ORDER=='config-first':flush('/v1/web/config',{'apple_available':True,'pairing_available':True})
            page.screenshot(path=str(OUT/f'{engine}-02-config.png'))
            assert not page.locator('#podcast-content').inner_text()
            assert '/v1/podcasts' not in calls and '/v1/podcasts/subscriptions' not in calls, 'Unknown identity must not read private library'
            flush('/v1/web/session',{'user':{'id':'fixture-owner'},'csrf_token':'fixture-csrf'})
            loading=page.evaluate("({retained:initialShell.length===3&&initialShell.every((n,i)=>n===document.querySelectorAll('#podcast-content .podcast-skeleton')[i]),busy:document.querySelector('#podcast-content').getAttribute('aria-busy'),top:document.querySelector('#podcast-content').getBoundingClientRect().top})")
            page.screenshot(path=str(OUT/f'{engine}-03-loading.png'))
            flush('/v1/podcasts/subscriptions',{'items':FEEDS})
            flush('/v1/podcasts',{'items':[],'worker_available':True})
            page.screenshot(path=str(OUT/f'{engine}-04-loaded.png'))
            if ORDER=='session-first':flush('/v1/web/config',{'apple_available':True,'pairing_available':True})
            cold=page.evaluate('({trace,mounts,unmounts,top:document.querySelector("#podcast-content").getBoundingClientRect().top})')
            cold['sessionReads']=calls.count('/v1/web/session')
            page.evaluate("window.anchor=document.querySelector('.podcast-episode-title a');anchor.focus({preventScroll:true});window.scrollTo(0,320);window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
            page.wait_for_timeout(200)
            refreshheld=page.evaluate('({trace,mounts,unmounts,top:document.querySelector("#podcast-content").getBoundingClientRect().top+scrollY,scroll:scrollY,retained:anchor===document.querySelector(".podcast-episode-title a"),focused:document.activeElement===anchor})')
            flush('/v1/web/session',{'user':{'id':'fixture-owner'},'csrf_token':'fixture-csrf'})
            if held.get('/v1/podcasts/subscriptions'):flush('/v1/podcasts/subscriptions',{'items':FEEDS})
            if held.get('/v1/podcasts'):flush('/v1/podcasts',{'items':[],'worker_available':True})
            result={'engine':engine,'width':WIDTH,'order':ORDER,'initial':initial,'loading':loading,'cold':cold,'refreshHeld':refreshheld,'final':page.evaluate('({trace,mounts,unmounts,top:document.querySelector("#podcast-content").getBoundingClientRect().top+scrollY,scroll:scrollY,retained:anchor===document.querySelector(".podcast-episode-title a"),focused:document.activeElement===anchor})'),'calls':calls,'errors':errors}
            result['fullContent']=page.evaluate('({mounts:fullContentMounts,unmounts:fullContentUnmounts})')
            # An actual owner transition must discard private rows, unlike a
            # same-owner background check. Late reads cannot retain old content.
            page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
            page.wait_for_timeout(100)
            flush('/v1/web/session',{'user':{'id':'other-fixture-owner'},'csrf_token':'other-fixture-csrf'})
            assert not page.locator('#podcast-content').inner_text()
            assert page.evaluate('!anchor.isConnected')
            flush('/v1/podcasts/subscriptions',{'items':[]})
            flush('/v1/podcasts',{'items':[],'worker_available':True})
            page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
            page.wait_for_timeout(100)
            flush('/v1/web/session',{},401)
            assert not page.locator('#podcast-content').inner_text()
            assert page.locator('#podcast-add').is_disabled()
            assert page.locator('#podcast-content .podcast-skeleton').count()==0
            result['owner_change_and_401']='passed'
            results.append(result)
            (OUT/'transitions.json').write_text(json.dumps(results,ensure_ascii=False,indent=2))
            print(json.dumps(result,ensure_ascii=False))
            for routes in list(held.values()):
                for r in routes:
                    try:r.abort()
                    except Exception:pass
            page.unroute_all(behavior='ignoreErrors')
            browser.close()
    for result in results:
        assert result['initial']['shells']==3, (result['engine'],'Cold identity must use the same non-private loading shell as library reads')
        assert result['initial']['noticeOpacity']=='1', 'Checking status must not fade in after an arbitrary delay'
        assert result['loading']['retained'], 'Session/config must not replace the loading shell'
        assert result['loading']['busy']=='true', 'Loading state must reach the mounted accessible content'
        assert result['final']['retained'] and result['final']['focused']
        assert result['final']['unmounts']==0
        assert result['cold']['mounts']==result['final']['mounts']==1, 'Primary library list mounts exactly once'
        assert result['cold']['sessionReads']==1, 'Cold bootstrap validates identity once, not once per auxiliary response'
        assert result['fullContent']=={'mounts':1,'unmounts':0}, 'Full content root must remain mounted'
        assert not any(s['notice'] for s in result['cold']['trace']), 'Pending reads show no status copy'
        shapes=[(bool(s['skeletons']),bool(s['lists'])) for s in result['cold']['trace']]
        assert [s for i,s in enumerate(shapes) if not i or s!=shapes[i-1]]==[(True,False),(False,True)], 'One loading shell followed by one list; no empty intermediate surface'
        assert result['cold']['top']==result['refreshHeld']['top']==result['final']['top'], 'Background checking must not shift mounted rows'
        assert result['initial']['top']==result['loading']['top']==result['cold']['top'], 'Initial loading shell and list share their top edge'
        assert result['refreshHeld']['scroll']==result['final']['scroll']==320, 'Background checking must preserve scroll'
        assert not result['errors']
finally:server.shutdown()
