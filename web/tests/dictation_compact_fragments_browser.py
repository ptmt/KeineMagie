"""Compact hierarchy, actual mounted UI with synthetic provenance/ledgers only."""
import json,mimetypes,os
from pathlib import Path
from urllib.parse import urlparse
from playwright.sync_api import sync_playwright,expect
repo=Path(__file__).resolve().parents[2]
out=Path(os.environ.get('COMPACT_EVIDENCE',repo/'docs/evidence/compact-fragments/web'));out.mkdir(parents=True,exist_ok=True)
results=[]
with sync_playwright() as pw:
 for engine in os.environ.get('TIMELINE_ENGINES','chromium,webkit').split(','):
  browser=getattr(pw,engine).launch()
  for variant in ['mapped','mixed','flat']:
   plan=[dict(kind='whole',asset=0)]
   for sentence,count in enumerate([2,1,8,1,1,1,1,1,1],1):
    for fragment in range(1,count+1):
     meta=dict(sentence=sentence,fragment=fragment) if variant=='mapped' or variant=='mixed' and sentence!=3 else {}
     for repeat in range(3):plan.append(dict(kind='sentence' if repeat==0 else 'sentence_repeat',asset=fragment%2+1,**meta))
   plan.append(dict(kind='final',asset=0))
   for phase in ['ready','partial','playing','writing','stopped','finished']:
    listens=[] if phase=='ready' else [dict(step=s,ended=True,intent='planned') for s in [0,1,2,3,4]]+[dict(step=5,ended=True,intent='extra'),dict(step=6,ended=True,stopped=True,intent='planned')]
    if phase=='finished':listens=[dict(step=s,ended=True,intent='planned') for s in range(len(plan))]
    playback=dict(revision=1,cursor={'ready':0,'partial':7,'playing':5,'writing':10,'stopped':0,'finished':len(plan)-1}[phase],whole_starts=1,listens=listens)
    if phase=='playing':playback['active']=dict(step=5,id='synthetic',intent='planned')
    record=dict(id='compact',title='Compact plan',language='de',created='2026-11-27T00:00:00Z',mode='sentences',step=0,replays=0,draft='',revision=1,checked=False,assisted=False,plan=plan,ready=list(range(len(plan))),playback_policy_version=2,pacing=dict(repeats=3,gap_seconds=3),playback=playback)
    ctx=browser.new_context(viewport=dict(width=390,height=844));ctx.add_init_script('window.fixtureRecord='+json.dumps(record))
    def route(r):
     file=repo/'web'/urlparse(r.request.url).path.lstrip('/');assert file.is_relative_to(repo/'web')
     r.fulfill(path=str(file),content_type=mimetypes.guess_type(file)[0] or ('text/javascript' if file.suffix=='.mjs' else 'text/plain'))
    ctx.route('https://timeline.test/**',route);page=ctx.new_page();errors=[];page.on('pageerror',lambda e:errors.append(str(e)))
    page.goto('https://timeline.test/tests/dictation-timeline-fixture.html');page.get_by_role('button',name='Compact plan').click()
    toggle=page.locator('.dictation-outline-toggle')
    expect(toggle).to_have_attribute('aria-expanded','false')
    expect(page.locator('.dictation-timeline')).to_be_hidden()
    if phase=='playing':expect(toggle).to_contain_text('Play 2 of 3')
    if phase=='playing' and variant=='mapped':
     page.locator('main').screenshot(path=str(out/'mobile-closed.png'),animations='disabled')
    toggle.click()
    if phase=='playing' and variant=='mapped':
     page.locator('main').screenshot(path=str(out/'mobile-open.png'),animations='disabled')
     page.set_viewport_size(dict(width=1024,height=900))
     page.locator('main').screenshot(path=str(out/'desktop.png'),animations='disabled')
     page.set_viewport_size(dict(width=390,height=844))
    expect(page.locator('.dictation-timeline')).to_be_visible()
    if variant!='flat':
     first=page.locator('.dictation-sentence details').first
     if phase in ['playing','partial']:
      assert first.evaluate('e=>e.open')
     else:
      assert not first.evaluate('e=>e.open')
      first.locator('summary').click()
     parts=first.locator('.dictation-fragment')
     expect(parts).to_have_count(2)
     expect(parts.first).to_contain_text('Fragment 1.1')
     expect(parts.last).to_contain_text('Fragment 1.2')
     assert parts.first.bounding_box()['y'] < parts.last.bounding_box()['y']
     first.locator('summary').click()
     expect(parts.first).to_be_hidden()
     first.locator('summary').click()
     expect(parts.first).to_be_visible()
     expect(page.locator('.dictation-timeline')).not_to_contain_text('Fragment 2.1')
     for n in range(1,10):
      if variant=='mixed' and n==3:continue
      expect(page.locator('.dictation-timeline').get_by_text('Sentence '+str(n),exact=True)).to_have_count(1)
    page.screenshot(path=str(out/f'{engine}-{variant}-{phase}.png'),full_page=True)
    rows=page.locator('[data-timeline-phase]');expect(rows).to_have_count(19)
    assert page.locator('[aria-current=step]').count()==1
    if phase not in ['ready','finished']:
     assert 'is-complete' not in rows.nth(2).get_attribute('class')
    if phase=='playing':expect(page.locator('[aria-current=step]')).to_contain_text('Play 2 of 3')
    if phase=='writing':expect(page.locator('[aria-current=step]')).to_contain_text('Writing')
    if phase=='finished':expect(page.locator('[data-timeline-phase].is-complete')).to_have_count(19)
    expect(page.locator('.dictation-timeline button')).to_have_count(0)
    if variant=='mapped':assert 'Fragment 2.1' in rows.nth(3).get_attribute('aria-label')
    for locale in (['en','de','ru','es','fr'] if variant=='mapped' and phase=='playing' else ['en']):
     page.evaluate('(locale)=>{window.fixtureLocale=locale;fixtureController.localize()}',locale)
     page.set_viewport_size(dict(width=375,height=844))
     if toggle.get_attribute('aria-expanded')=='false':toggle.click()
     for width in [375,1100]:
      page.set_viewport_size(dict(width=width,height=844))
      for theme in ['light','dark']:
       page.emulate_media(color_scheme=theme)
       for size in ['16px','32px']:
        page.evaluate('(size)=>document.documentElement.style.fontSize=size',size)
        assert page.evaluate('document.documentElement.scrollWidth<=innerWidth')
        assert rows.evaluate_all('(rows)=>rows.every(e=>e.getBoundingClientRect().right<=innerWidth)')
        if variant=='mapped' and phase=='playing':
         if width==375 and size=='32px':
          group=page.locator('.dictation-sentence details').nth(1)
          group.locator('summary').click()
          a=group.locator('.dictation-fragment').first.bounding_box();b=group.locator('.dictation-fragment').last.bounding_box();assert b['y']>a['y']
          group.locator('summary').click()
         page.screenshot(path=str(out/f'{engine}-{locale}-{width}-{theme}-{size}.png'),full_page=True,animations='disabled')
    page.evaluate('window.savedRows=[...document.querySelectorAll("[data-timeline-phase]")];fixtureController.localize()')
    assert page.evaluate('savedRows.every((e,i)=>e===document.querySelectorAll("[data-timeline-phase]")[i])')
    assert not page.evaluate('calls.some(c=>c.method==="POST")');assert not errors,errors
    results.append(dict(engine=engine,variant=variant,phase=phase,phases=19));ctx.close()
  browser.close()
(out/'result.json').write_text(json.dumps(dict(result='PASS',cases=results),indent=2));print('PASS',len(results),'cases')
