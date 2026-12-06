"""Disposable production Go HTTPS fixture; never a live account/provider."""
import json, os
from pathlib import Path
from playwright.sync_api import sync_playwright, expect
out=Path(os.environ['EVIDENCE_DIR']); info=json.loads(Path(os.environ.get('CANONICAL_BROWSER_READY',out/'browser-ready.json')).read_text());base=info['url'];results=[]
def ranges(page, job):
 failures=[]
 for block in page.locator('.episode-paragraph').all():
  first=int(block.get_attribute('id').removeprefix('episode-paragraph-'))
  unit=next(u for u in job['transcript_units'] if u['segment_ids'][0]==first)
  start=job['segments'][unit['segment_ids'][0]]['start'];end=job['segments'][unit['segment_ids'][-1]]['end']
  stamp=lambda value:f'{int(value//60)}:{int(value%60):02d}'
  expected=f'{stamp(start)}–{stamp(end)}'
  times=block.locator('time');header=block.locator('.episode-segment-header time')
  if times.count()!=1 or header.count()!=1 or header.inner_text()!=expected:
   failures.append({'block':first,'expected':expected,'actual':times.all_text_contents()})
 return failures
with sync_playwright() as p:
 for engine in os.environ.get('CANONICAL_BROWSER_ENGINE','chromium,webkit').split(','):
  browser=getattr(p,engine).launch()
  ctx=browser.new_context(ignore_https_errors=True,reduced_motion='reduce',viewport={'width':1280,'height':900})
  ctx.add_cookies([{'name':info['cookie_name'],'value':info['cookie'],'url':base,'httpOnly':True,'secure':True,'sameSite':'Strict'}])
  page=ctx.new_page();page.add_init_script("localStorage.setItem('keinemagie:interface-language:v1','en')")
  errors=[];page.on('pageerror',lambda e: errors.append(str(e)))
  range_failures={};range_jobs={}
  for kind in ['canonical','legacy']:
   page.goto(base+info[kind+'_path']+'?section=transcript');page.locator('#episode-star-0').wait_for()
   range_jobs[kind]=page.request.get(base+'/v1/podcasts/'+info[kind+'_id']).json()
   range_failures[kind]=ranges(page,range_jobs[kind])
  assert not any(range_failures.values()),range_failures
  matrix=[]
  if os.environ.get("CANONICAL_BROWSER_MATRIX") == "1":
   for kind in ['legacy','canonical']:
    for width in [320,375,1280]:
     page.set_viewport_size({'width':width,'height':900})
     page.goto(base+info[kind+'_path']+'?section=transcript');page.locator('#episode-star-0').wait_for()
     assert not ranges(page,range_jobs[kind]),{'kind':kind,'width':width}
     for block in page.locator('.episode-paragraph').all():
      assert block.locator('.episode-segment-star').count()==1
      assert block.locator('.episode-quote summary').count()==1
      size=block.locator('.episode-segment-star').bounding_box()
      assert size['width']>=44 and size['height']>=44,{'kind':kind,'width':width,'size':size}
     assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),{'kind':kind,'width':width}
     first=page.locator('.episode-paragraph').first
     first.scroll_into_view_if_needed()
     left=first.locator('.episode-original').bounding_box();right=first.locator('.episode-translated').bounding_box()
     assert left['x']+left['width']<=right['x'] and abs(left['y']-right['y'])<2,{'kind':kind,'width':width,'left':left,'right':right}
     stamp=first.locator('time').bounding_box()
     assert stamp['x']>=0 and stamp['x']+stamp['width']<=width and stamp['y']>=0 and stamp['y']+stamp['height']<=900
     hit=first.locator('.episode-segment-star').evaluate('(e)=>{const r=e.getBoundingClientRect();const hit=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);return e===hit||e.contains(hit)}')
     assert hit,{'kind':kind,'width':width,'star_hit':False}
     page.screenshot(path=str(out/f'{kind}-matrix-{engine}-{width}.png'))
     matrix.append({'kind':kind,'width':width,'full_ranges':True,'one_44_point_star_per_block':True})
   results.append({'engine':engine,'matrix':matrix,'page_errors':errors})
   assert not errors,errors
   (out/('browser-results-'+engine+'-matrix.json')).write_text(json.dumps(results,indent=2))
   import urllib.request,ssl
   urllib.request.urlopen(base+'/__fixture/stop',context=ssl._create_unverified_context()).read()
   browser.close()
   print(json.dumps(results,indent=2))
   raise SystemExit(0)
  page.goto(base+info['legacy_path']+'?section=transcript');page.locator('#episode-star-0').wait_for()
  expect(page.locator('#episode-star-0')).to_have_attribute('data-mark-state','mixed' if os.environ.get('CANONICAL_BROWSER_ENGINE') or engine=='chromium' else 'none')
  if page.locator('#episode-star-0').get_attribute('data-mark-state')=='mixed':expect(page.locator('#episode-star-0')).to_have_text('★')
  first=page.locator('#episode-paragraph-0')
  assert first.locator('.episode-segment-star').count()==1 and first.locator('time').count()==1 and first.locator('.episode-quote summary').count()==1
  assert first.locator('.episode-original [data-segment]').count()==2
  geometry=first.locator('.episode-segment-star').evaluate('(e)=>{const r=e.getBoundingClientRect();return {width:r.width,height:r.height,hit:e===document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)||e.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2))}}')
  assert geometry['width']>=44 and geometry['height']>=44 and geometry['hit'],geometry
  page.screenshot(path=str(out/f'legacy-initial-{engine}.png'))
  # A real click issues one atomic desired-state mutation through CSRF middleware.
  mutations=[];page.on('request',lambda r: mutations.append(r.url) if r.method=='PUT' and '/transcript-units/' in r.url else None)
  page.locator('#episode-star-0').click();expect(page.locator('#episode-star-0')).to_have_attribute('data-mark-state','all')
  page.reload();expect(page.locator('#episode-star-0')).to_have_attribute('data-mark-state','all')
  page.locator('#episode-star-0').click();expect(page.locator('#episode-star-0')).to_have_attribute('data-mark-state','none')
  # The source selection resolves the second constituent and second occurrence.
  page.evaluate('''()=>{const el=document.querySelector('[data-transcript-text="text"][data-segment="1"]');const r=document.createRange();r.setStart(el.firstChild,5);r.setEnd(el.firstChild,9);const s=getSelection();s.removeAllRanges();s.addRange(r);document.dispatchEvent(new Event('selectionchange'));}''')
  first.locator('.episode-quote summary').click();form=first.locator('form');expect(form).to_have_attribute('data-segment','1');expect(form).to_have_attribute('data-selection-start','5')
  with page.expect_response(lambda r:r.url.endswith('/v1/learning/vocabulary') and r.request.method=='POST') as receipt:form.locator('[type=submit]').click()
  saved=receipt.value.json();assert receipt.value.status==201 and saved['segment_id']==1 and saved['from_utf16']==5 and saved['to_utf16']==9,saved
  first=page.locator('#episode-paragraph-0');first.locator('.episode-quote summary').click();first.locator('form').wait_for()
  # Cross-constituent selection is explicitly blocked, as is translation selection.
  for mode in ['cross','translation']:
   page.evaluate('''mode=>{const a=document.querySelector(mode==='cross'?'[data-transcript-text="text"][data-segment="0"]':'[data-transcript-text="translation"][data-segment="0"]');const b=mode==='cross'?document.querySelector('[data-transcript-text="text"][data-segment="1"]'):a;const r=document.createRange();r.setStart(a.firstChild,0);r.setEnd(b.firstChild,2);const s=getSelection();s.removeAllRanges();s.addRange(r);document.dispatchEvent(new Event('selectionchange'));}''',mode)
   expect(page.locator('#episode-paragraph-0 form [type=submit]')).to_be_disabled()
  # Full transcript search crosses the original page boundary and retains anchors.
  search=page.locator('#episode-find');search.fill('Across boundary');page.locator('[data-match-direction="1"]').click()
  expect(page.locator('#episode-segment-99 mark')).to_have_text('Across');expect(page.locator('#episode-segment-100 mark')).to_have_text('boundary')
  search.fill('Café');page.locator('[data-match-direction="1"]').click();expect(page.locator('#episode-segment-100 mark')).to_have_text('Café')
  # One-shot Go readback failure follows an acknowledged atomic mark.
  page.request.get(base+'/__fixture/fail-read');page.locator('#episode-star-99').click();expect(page.locator('#episode-star-99')).to_have_attribute('data-mark-state','all')
  expect(page.locator('[data-mark-readback-failed]')).to_be_visible();assert page.locator('[data-mark-readback-failed]').evaluate('(e)=>{const r=e.getBoundingClientRect();return r.top>=0&&r.bottom<=innerHeight}'), 'readback warning is outside viewport';page.screenshot(path=str(out/f'readback-failure-{engine}.png'));page.locator('#episode-mark-readback-retry').click();expect(page.locator('[data-mark-readback-failed]')).to_have_count(0)
  page.reload();expect(page.locator('#episode-star-0')).to_be_visible();search=page.locator('#episode-find');search.fill('Across boundary');page.locator('[data-match-direction="1"]').click();expect(page.locator('#episode-star-99')).to_have_attribute('data-mark-state','all');page.locator('#episode-star-99').click();expect(page.locator('#episode-star-99')).to_have_attribute('data-mark-state','none')
  page.screenshot(path=str(out/f'legacy-{engine}.png'),full_page=True)
  assert len(mutations)==4,mutations
  # Canonical units are exactly persisted provider units, each with one control.
  page.goto(base+info['canonical_path']+'?section=transcript');page.locator('#episode-star-0').wait_for()
  assert page.locator('.episode-paragraph').count()==2
  assert page.locator('.episode-paragraph .episode-segment-star').count()==2
  for block in page.locator('.episode-paragraph').all():assert block.locator('time').count()==1 and block.locator('.episode-quote summary').count()==1 and block.locator('.episode-original [data-segment]').count()==1
  page.locator('#episode-star-0').click();expect(page.locator('#episode-star-0')).to_have_attribute('data-mark-state','all');page.reload();expect(page.locator('#episode-star-0')).to_have_attribute('data-mark-state','all');page.locator('#episode-star-0').click();expect(page.locator('#episode-star-0')).to_have_attribute('data-mark-state','none')
  page.locator('#episode-paragraph-0 .episode-quote summary').click();canonical_form=page.locator('#episode-paragraph-0 form');canonical_form.locator('input').fill('Ada')
  with page.expect_response(lambda r:r.url.endswith('/v1/learning/vocabulary') and r.request.method=='POST') as manual:canonical_form.locator('[type=submit]').click()
  manual_saved=manual.value.json();assert manual.value.status==201 and manual_saved.get('source_version') and 'from_utf16' not in manual_saved,manual_saved
  page.screenshot(path=str(out/f'canonical-{engine}.png'),full_page=True)
  for width in [375,320]:
   page.set_viewport_size({'width':width,'height':900})
   left=page.locator('.episode-original').first.bounding_box();right=page.locator('.episode-translated').first.bounding_box()
   assert left['x']+left['width']<=right['x'] and abs(left['y']-right['y'])<2,{'width':width,'left':left,'right':right}
   assert page.evaluate('document.documentElement.scrollWidth<=innerWidth'),width
   assert not ranges(page,range_jobs['canonical'])
   page.locator('#episode-star-0').click();expect(page.locator('#episode-star-0')).to_have_attribute('data-mark-state','all');page.locator('#episode-star-0').click();expect(page.locator('#episode-star-0')).to_have_attribute('data-mark-state','none')
   page.screenshot(path=str(out/f'canonical-{engine}-{width}.png'),full_page=True)
  fences=page.evaluate("""async id=>{
   const {createAPI}=await import('/core.mjs');const {createEpisodeView}=await import('/episode-view.mjs');
   const real=createAPI(async(path,options)=>{const response=await fetch(path,options);if(!response.ok)throw Error('Synthetic fence API '+options.method+' '+path+' status '+response.status);return response;}),session=await real.request('/v1/web/session'),source=await real.request('/v1/podcasts/'+id);
   const route='/v1/learning/episodes/'+id+'/transcript-units/'+source.transcript_units[0].id;
   const options={method:'PUT',body:{favorite:false},csrf:session.csrf_token,passageOwner:session.user.id};
   await real.request(route,options);
   const root=document.createElement('article');root.id='fence-fixture';document.body.append(root);
   let hold='write',release=null,reached=false;
   const api={request:async(path,opts)=>{const value=await real.request(path,opts);
    if(hold==='write'&&opts?.method==='PUT'&&path===route || hold==='read'&&opts?.method!=='PUT'&&path==='/v1/podcasts/'+id){hold='';reached=true;return new Promise(resolve=>release=()=>resolve(value));}
    return value;}};
   const view=createEpisodeView({api});view.identity(session);view.render(root,{...source,coverage:{...source.coverage,favorite_segment_ids:[]}});
   const wait=()=>new Promise(r=>setTimeout(r,20));const until=async predicate=>{for(let i=0;i<200;i++){if(predicate())return;await wait();}throw Error('fence fixture timeout');};
   await until(()=>root.querySelector('#episode-tab-transcript'));root.querySelector('#episode-tab-transcript').click();
   root.querySelector('#episode-star-0').click();await until(()=>reached);
   await real.request(route,options);const newer=await real.request('/v1/podcasts/'+id);view.render(root,newer);
   const states=[];const observer=new MutationObserver(()=>states.push(root.querySelector('#episode-star-0')?.dataset.markState));observer.observe(root,{subtree:true,attributes:true,attributeFilter:['data-mark-state']});
   release();await until(()=>!root.querySelector('#episode-star-0').disabled);observer.disconnect();
   const receiptRevisionFenced=!states.includes('all')&&root.querySelector('#episode-star-0').dataset.markState==='none';
   hold='write';reached=false;root.querySelector('#episode-star-0').click();await until(()=>reached);
   view.render(root,{...source,source_version:source.source_version+'-replacement',coverage:{...source.coverage,favorite_segment_ids:[]}});
   const sourceReset=!root.querySelector('#episode-star-0').disabled;release();await wait();await wait();
   const sourceFenced=root.querySelector('#episode-star-0').dataset.markState==='none';
   await real.request(route,options);view.render(root,{...source,coverage:{...source.coverage,favorite_segment_ids:[]}});await wait();
   hold='read';reached=false;root.querySelector('#episode-star-0').click();await until(()=>reached);
   view.identity({user:{id:'replacement-owner'},csrf_token:'synthetic'});release();await wait();await wait();
   const ownerPurged=root.textContent==='';view.dispose();await real.request(route,options);
   return {sourceReset,sourceFenced,ownerPurged,receiptRevisionFenced};
  }""",info['canonical_id'])
  assert all(fences.values()),fences
  page.goto(base+info['raw_path']+'?section=transcript');page.locator('#episode-star-0').wait_for()
  for star in page.locator('.episode-segment-star').all():expect(star).to_be_disabled()
  for quote in page.locator('.episode-quote summary').all():expect(quote).to_have_attribute('aria-disabled','true')
  session=page.request.get(base+'/v1/web/session').json();headers={'Origin':base,'X-CSRF-Token':session['csrf_token']}
  assert page.request.put(base+'/v1/learning/episodes/'+info['raw_id']+'/passages/0',data={'favorite':True},headers=headers).status==409
  assert page.request.put(base+'/v1/learning/episodes/'+info['canonical_id']+'/passages/0',data={'favorite':True},headers=headers).status==409
  page.wait_for_function('()=>{const el=document.querySelector(".episode-reader");if(!el)return false;for(let p=el;p;p=p.parentElement){if(Number(getComputedStyle(p).opacity)<.99)return false;}return true;}')
  page.screenshot(path=str(out/f'raw-readonly-{engine}.png'),full_page=True)
  # Static tests/credentials are not publicly served.
  assert page.request.get(base+'/tests/canonical_transcript_browser.py').status==404
  assert not errors,errors
  results.append({'engine':engine,'full_group_range_one_time':True,'old_one_control':True,'canonical_blocks':2,'atomic_puts':len(mutations),'exact_occurrence':[1,5,9],'selection_fences':True,'readback_failure_retained':True,'search_unicode_pagination':True,'geometry':geometry,'page_errors':errors,'raw_annotations_blocked':True,'manual_quote_versioned':True,'reduced_motion':True,'viewports':[1280,375,320],'matrix':matrix,'late_response_fences':fences})
  browser.close()
 # Stop this disposable fixture after its requested engine(s) finish.
 import urllib.request,ssl
 urllib.request.urlopen(base+'/__fixture/stop',context=ssl._create_unverified_context()).read()
(out/('browser-results-'+os.environ['CANONICAL_BROWSER_ENGINE']+'.json' if os.environ.get('CANONICAL_BROWSER_ENGINE') else 'browser-results.json')).write_text(json.dumps(results,indent=2));print(json.dumps(results,indent=2))
