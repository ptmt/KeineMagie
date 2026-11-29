"""Actual IndexedDB all-owner retention, fixed deadlines and negative control."""
import json,os
from pathlib import Path
from playwright.sync_api import sync_playwright
S=Path('/Users/tinyserve/.hermes/cache/scratch/km003/runtime');BASE=json.loads((S/'ready.json').read_text())['url']
with sync_playwright() as p:
 b=p.chromium.launch(executable_path='/Users/tinyserve/Library/Caches/ms-playwright/chromium-1255/chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing')
 page=b.new_page()
 if os.environ.get('KM_NEGATIVE_RETENTION')=='1':
  def strip(route):
   response=route.fetch();source=response.text();a=source.index(' function sweepDB(');z=source.index('\n const database=',a);source=source[:a]+' function sweepDB(db,now){return Promise.resolve(0);}\n'+source[z:];route.fulfill(response=response,body=source)
  page.route('**/coach-spoken.mjs',strip)
 page.goto(BASE)
 result=page.evaluate('''async()=>{
  const db=await new Promise((resolve,reject)=>{const r=indexedDB.open('keinemagie-spoken-v1',1);r.onupgradeneeded=()=>r.result.createObjectStore('drafts');r.onsuccess=()=>resolve(r.result);r.onerror=()=>reject(r.error);});
  const deadline=Date.now()+60000;
  await new Promise((resolve,reject)=>{const tx=db.transaction('drafts','readwrite'),s=tx.objectStore('drafts');s.put({audio:new Blob(['private audio']),expiresAt:Date.now()-100},'abandoned-owner-a');s.put({result:{transcript:'private original',preview:'private edit'},expiresAt:Date.now()-100},'abandoned-owner-b');s.put({audio:new Blob(['fresh']),expiresAt:deadline},'fresh');tx.oncomplete=resolve;tx.onerror=()=>reject(tx.error);});
  const {spokenDraftStore}=await import('/coach-spoken.mjs');const store=spokenDraftStore();await store.load('fresh');
  const keys=()=>new Promise((resolve,reject)=>{const r=db.transaction('drafts').objectStore('drafts').getAllKeys();r.onsuccess=()=>resolve(r.result);r.onerror=()=>reject(r.error);});
  const afterSweep=await keys();await store.save('fresh',{audio:new Blob(['fresh']),expiresAt:deadline+999999});const saved=await store.load('fresh');await store.sweep(deadline+1);
  return {afterSweep,fixed:saved.expiresAt===deadline,remaining:await keys()};
 }''')
 assert result['afterSweep']==['fresh'],result
 assert result['fixed'],result
 assert result['remaining']==[],result
 b.close()
 print(json.dumps(result))
