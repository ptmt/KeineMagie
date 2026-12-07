"""Public bootstrap watchdog: synthetic assets only, real module evaluation."""
from episode_fixture import Handler, PATH, fulfill_fixture_asset
from http.server import ThreadingHTTPServer
from threading import Thread
from pathlib import Path
from playwright.sync_api import sync_playwright, expect
import os, json, subprocess, time
OUT=Path(os.environ['EVIDENCE_DIR']); OUT.mkdir(parents=True,exist_ok=True)
BASE='a5d74cb842af1a06c0ae690d61d463611b8b4c1f'
OLD='f09a67734febd9d1975e5af7b1ca1fcccb17bf20'
old={f:subprocess.check_output(['git','show',OLD+':web/'+f]) for f in ['bootstrap.js','app.mjs']}
oldcore=subprocess.check_output(['git','show',BASE+':web/core.mjs'])
server=ThreadingHTTPServer(('127.0.0.1',0),Handler);Thread(target=server.serve_forever,daemon=True).start()
origin=f'http://127.0.0.1:{server.server_port}'; results=[]
scenarios=os.environ.get('CASES','failed-current,failed-archive,held-static,late-static,app-failed,app-rejected,html-missing-app,fast,warm,long-read,old-bootstrap,old-app,old-app-session-timeout,session-timeout,late-failure,403,401').split(',')
try:
 with sync_playwright() as pw:
  for engine in ['chromium','webkit']:
   browser=getattr(pw,engine).launch()
   for scenario in scenarios:
    page=browser.new_page(); held=[]; calls=[]; errors=[]; state={'recovered':False}; startup_timers=None; start=time.monotonic()
    page.on('pageerror',lambda e:errors.append(str(e)))
    page.add_init_script('''window.watchdogTimers=[];const realSetTimeout=setTimeout,realClearTimeout=clearTimeout;window.setTimeout=(fn,ms,...args)=>{if(ms!==10000)return realSetTimeout(fn,ms,...args);const record={cleared:false,fired:false};watchdogTimers.push(record);record.id=realSetTimeout(()=>{record.fired=true;fn(...args)},ms);return record.id};window.clearTimeout=id=>{for(const r of watchdogTimers)if(r.id===id)r.cleared=true;realClearTimeout(id)};''')
    page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
    def route(r):
     path=r.request.url[len(origin):]; calls.append([r.request.method,path])
     if path=='/profile-sync.mjs' and scenario.startswith('failed-') and not state['recovered']:return r.abort('connectionreset')
     if path=='/profile-sync.mjs' and scenario in ['held-static','late-static','late-failure'] and not state['recovered']:held.append(r);return
     if path=='/app.mjs' and scenario=='app-failed' and not state['recovered']:return r.abort()
     if path=='/app.mjs' and scenario=='app-rejected' and not state['recovered']:return r.fulfill(content_type='text/javascript',body="throw new Error('synthetic app rejection')")
     if path==PATH and scenario=='html-missing-app' and not state['recovered']:
      return r.fulfill(content_type='text/html',body=(Path('web/index.html').read_text().replace('<script src="/app.mjs" type="module"></script>','')))
     if path=='/v1/web/session' and scenario in ['long-read','session-timeout','old-app-session-timeout']:held.append(r);return
     if path.startswith('/v1/podcasts') and scenario in ['403','401']:return r.fulfill(status=int(scenario),content_type='application/json',body='{}')
     overrides={}
     if scenario=='failed-archive':overrides['core.mjs']=oldcore
     if scenario in ['old-app','old-app-session-timeout']:overrides['app.mjs']=old['app.mjs']
     if scenario=='old-bootstrap':overrides['bootstrap.js']=old['bootstrap.js']
     if not fulfill_fixture_asset(r,origin,overrides):r.continue_()
    page.route('**/*',route)
    try:
     page.goto(origin+PATH,wait_until='commit')
     failures=scenario.startswith('failed-') or scenario in ['held-static','late-static','late-failure','app-failed','app-rejected','html-missing-app']
     if failures:
      recovery=page.locator('#bootstrap-recovery');expect(recovery).to_be_visible(timeout=12000)
      expect(recovery).to_have_attribute('role','alert')
      button=recovery.get_by_role('button',name='Reload page');expect(button).to_be_visible();button.focus();expect(button).to_be_focused()
      assert not any(c[1].startswith('/v1/') for c in calls),'no private/API reads before app handoff'
      expect(page.locator('.episode-heading h2')).to_have_count(0)
      page.screenshot(path=str(OUT/f'{engine}-{scenario}-recovery.png'))
      page.wait_for_timeout(300);assert not any(c[1].startswith('/v1/') for c in calls),'no automatic reload'
      startup_timers=page.evaluate('watchdogTimers')
      state['recovered']=True
      if scenario=='late-static':
       for r in held:r.continue_()
      elif scenario=='late-failure':
       for r in held:r.abort()
       page.wait_for_timeout(150);expect(recovery).to_be_visible();button.click()
      else:button.click()
      expect(page.locator('.episode-heading h2')).to_be_visible(timeout=5000)
      expect(recovery).to_have_count(0)
      expect(page.locator('[role=alert]:visible')).to_have_count(0)
      page.screenshot(path=str(OUT/f'{engine}-{scenario}-recovered-ready.png'))
      assert sum(c[1]=='/v1/web/session' for c in calls)==1,'one init after recovery'
     elif scenario in ['long-read','session-timeout','old-app-session-timeout']:
      page.wait_for_timeout(10500)
      expect(page.locator('#bootstrap-recovery')).to_have_count(0)
      if scenario!='old-app-session-timeout':expect(page.locator('.episode-shell-retry')).to_be_visible()
      else:expect(page.locator('#podcast-notice')).to_contain_text('Could not check')
      for r in held:r.continue_()
      page.wait_for_timeout(100);expect(page.locator('.episode-heading h2')).to_have_count(0)
     elif scenario in ['403','401']:
      page.wait_for_timeout(10500);expect(page.locator('#bootstrap-recovery')).to_have_count(0)
      expect(page.locator('.episode-heading h2')).to_have_count(0)
     else:
      expect(page.locator('.episode-heading h2')).to_be_visible(timeout=5000)
      if scenario=='warm':
       page.evaluate("window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}))")
      page.wait_for_timeout(10500);expect(page.locator('#bootstrap-recovery')).to_have_count(0)
      page.screenshot(path=str(OUT/f'{engine}-{scenario}-ready.png'))
     timers=page.evaluate('watchdogTimers')
     if scenario!='old-bootstrap':
      assert timers and timers[0]['cleared'],'handoff clears idle watchdog'
      assert (startup_timers or timers)[0]['fired']==failures,'only failed bootstrap reaches watchdog'
     if scenario!='app-rejected':assert not errors,errors
     else:assert errors==['synthetic app rejection'],errors
     assert all(c[0]=='GET' for c in calls),'no mutations'
     result={'engine':engine,'scenario':scenario,'passed':True,'seconds':round(time.monotonic()-start,2),'calls':calls,'expected_pageerrors':errors,'watchdog_timers':timers,'startup_timers':startup_timers}
    except Exception as e:
     result={'engine':engine,'scenario':scenario,'passed':False,'failure':str(e),'calls':calls,'errors':errors}
     page.screenshot(path=str(OUT/f'{engine}-{scenario}-failure.png'))
    results.append(result);(OUT/'results.json').write_text(json.dumps(results,indent=2));print(json.dumps(result),flush=True);page.close()
   browser.close()
finally:server.shutdown()
assert all(r['passed'] for r in results),[(r['engine'],r['scenario'],r.get('failure')) for r in results if not r['passed']]
