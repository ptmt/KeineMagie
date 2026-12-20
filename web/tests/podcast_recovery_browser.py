"""Run via browser_exec helpers. Real app, synthetic owner/API, no paid peers."""
import json,time,shutil
from typing import TYPE_CHECKING, Any
if TYPE_CHECKING:
 def cdp(method: str, **kwargs: Any) -> Any: ...
 def goto_url(url: str) -> Any: ...
 def js(expression: str) -> Any: ...
 def capture_screenshot() -> str: ...
from pathlib import Path
out=Path('/Users/tinyserve/.hermes/cache/scratch/podcast-resilience-evidence');out.mkdir(exist_ok=True)
fixture=r"""
Object.defineProperty(document,'hidden',{configurable:true,get:()=>false});
localStorage.setItem('keinemagie:interface-language:v1','ru');
window.__calls=[];
const common={source_language:'de',target_language:'ru',attempts:1,feed_id:'Feed_A',progress:98,coverage:{recognized_segments:1848,translated_segments:1816,favorite_passages:0},segments:[]};
window.__jobs=[{...common,id:'Job_F',episode_id:'failed',title:'Montag ist frei · synthetic',state:'failed',error_code:'provider_invalid_output',error:'personal translation returned invalid segment mapping; saved progress retained'},{...common,id:'Job_R',episode_id:'recovering',title:'Автоматическое восстановление · synthetic',state:'queued',recovery_at:'2026-12-01T00:00:00Z'},{...common,id:'Job_U',episode_id:'uncertain',title:'Нет подтверждения ответа · synthetic',state:'failed',translation_pending:true,error_code:'provider_outcome_uncertain',error:'translation outcome uncertain; resubmission blocked'}];
window.__feeds=[{id:'Feed_A',title:'Synthetic recovery preview',episodes:window.__jobs.map(j=>({id:j.episode_id,title:j.title,published:'2026-11-24'}))}];
const realFetch=fetch.bind(window);window.fetch=async(path,opts={})=>{
 if(!String(path).startsWith('/v1/'))return realFetch(path,opts);
 window.__calls.push({path,method:opts.method||'GET'});
 const reply=(v,status=200)=>new Response(JSON.stringify(v),{status,headers:{'Content-Type':'application/json'}});
 if(path==='/v1/web/config')return reply({apple_available:true});
 if(path==='/v1/web/session')return reply({user:{id:'synthetic-recovery-owner'},csrf_token:'fixture',provider:{connected:true,selected_model:'fixture'}});
 if(path==='/v1/translations')return reply({items:[]});
 if(path==='/v1/podcasts/subscriptions')return reply({items:window.__feeds});
 if(path==='/v1/podcasts')return reply({items:window.__jobs,worker_available:true});
 if(path==='/v1/podcasts/Job_F/retry'){await new Promise(r=>setTimeout(r,300));window.__jobs[0].state='queued';window.__jobs[0].error='';return reply(window.__jobs[0]);}
 const job=window.__jobs.find(j=>path==='/v1/podcasts/'+j.id);if(job)return reply(job);
 return reply({},404);
};
"""
identifier=cdp('Page.addScriptToEvaluateOnNewDocument',source=fixture)['identifier']
goto_url('http://127.0.0.1:8794/?recovery='+str(time.time_ns())+'#podcasts');time.sleep(1)
checks=[]
def check(name,expr):
 value=js(expr);assert value is True,(name,value);checks.append(name)
check('quiet partial status',"document.querySelector('.podcast-progress').textContent==='Перевод приостановлен'")
check('explicit outlined resume button',"(()=>{const b=document.querySelector('[data-translation-action]');return b.textContent==='Подробнее'&&getComputedStyle(b).borderStyle==='solid'&&b.getBoundingClientRect().height>=44})()")
check('quiet automatic recovery',"(()=>{const r=document.querySelector('[data-state=queued]');return r.textContent.includes('Повторяем…')&&!r.querySelector('.podcast-retry,.error-text')})()")
check('uncertainty offers neither resend nor deletion',"document.querySelector('[data-key=\"episode:Feed_A:uncertain\"] .podcast-actions').textContent==='Подробнее'")
check('technical details secondary',"document.querySelector('[data-key=\"episode:Feed_A:failed\"] details.podcast-error-details')===null")
check('no automatic UI POST',"!window.__calls.some(c=>c.method==='POST')")
for theme in ['light','dark']:
 cdp('Emulation.setEmulatedMedia',features=[{'name':'prefers-color-scheme','value':theme}])
 for width in [390,1440]:
  cdp('Emulation.setDeviceMetricsOverride',width=width,height=1000,deviceScaleFactor=1,mobile=width<700);time.sleep(.3)
  check('no overflow '+theme+str(width),'document.documentElement.scrollWidth<=innerWidth')
  shutil.copy(capture_screenshot(),out/f'recovery-{theme}-{width}.png')
js("document.querySelector('[data-translation-action]').click()")
check('saved progress in dialog',"document.querySelector('.translation-dialog').textContent.includes('1816 из 1848')")
js("const b=document.querySelector('.translation-dialog .primary-button');b.click();b.click()")
for _ in range(30):
 if js("document.querySelector('[data-key=\"episode:Feed_A:failed\"] [data-translation-action]')===null"): break
 time.sleep(.1)
check('manual retry submits once',"window.__calls.filter(c=>c.method==='POST'&&c.path.endsWith('/retry')).length===1")
check('accepted retry removes manual button',"document.querySelector('[data-key=\"episode:Feed_A:failed\"] [data-translation-action]')===null")
cdp('Page.removeScriptToEvaluateOnNewDocument',identifier=identifier)
(out/'checks.json').write_text(json.dumps({'synthetic_only':True,'checks':checks,'passed':len(checks)},ensure_ascii=False,indent=2))
print(json.dumps({'passed':len(checks),'checks':checks,'screenshots':list(map(str,out.glob('*.png')))},ensure_ascii=False))
