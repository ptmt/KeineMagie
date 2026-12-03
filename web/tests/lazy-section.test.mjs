import test from 'node:test';
import assert from 'node:assert/strict';
import {createLazySection} from '../core.mjs';

const flush = () => new Promise(resolve => setImmediate(resolve));

test('held optional import coalesces, mounts with latest revoked identity and current route only', async () => {
  let visible = false, release, loads = 0, mounts = 0;
  const seen = [], busy = [];
  const section = createLazySection({visible:()=>visible,
    loading:value=>busy.push(value),
    load:()=>{ loads++; return new Promise(resolve=>{ release=()=>resolve(()=>{
      mounts++;
      return {identity:(...args)=>seen.push(args), route:()=>seen.push(['route',visible]), localize:()=>seen.push(['localize'])};
    }); }); }
  });
  section.identity({user:{id:'a'},csrf_token:'a'});
  section.route(); await flush();
  assert.equal(loads,0,'unvisited optional sections must not load');
  visible = true; section.route(); section.route(); await flush();
  assert.equal(loads,1);
  section.identity({user:{id:'b'},csrf_token:'b'});
  section.identity(null,{checking:false}); // authoritative 401 while import held
  section.localize(); // mount obtains the current locale through its callback
  visible = false; section.route();
  release(); await flush();
  assert.equal(mounts,1);
  assert.deepEqual(seen,[[null,{checking:false}],['route',false]]);
  assert.deepEqual(busy,[true,false]);
  section.identity({user:{id:'c'},csrf_token:'c'});
  section.identity(null); // mounted private state must clear synchronously
  assert.deepEqual(seen.at(-1),[null]);
  visible = true; section.route(); section.localize();
  assert.deepEqual(seen.slice(-2),[['route',true],['localize']]);
  assert.equal(loads,1,'returning to the section retains its mounted state');
});

test('optional import failure settles independently and exposes explicit retry', async () => {
  let loads = 0, failures = 0, identities = 0;
  const busy = [];
  const section = createLazySection({visible:()=>true, loading:v=>busy.push(v), failed:()=>failures++,
    load:async()=>{
      if (++loads === 1) throw Error('synthetic module transport failure');
      return ()=>({identity:()=>identities++,route(){},localize(){}});
    }
  });
  section.route(); await flush();
  assert.equal(failures,1); assert.deepEqual(busy,[true,false]);
  section.identity(null); section.route(); await flush();
  assert.equal(identities,1); assert.equal(loads,2);
});

for (const failingPhase of ['identity', 'route']) {
  test(`partial ${failingPhase} initialization retries latest identity on the same mounted instance`, async () => {
    let loads = 0, mounts = 0, failures = 0, first = true, routes = 0;
    const identities = [];
    const section = createLazySection({visible:()=>true, failed:()=>failures++, load:async()=>{
      loads++;
      return ()=>{
        mounts++;
        return {
          identity(value) {
            identities.push(value);
            if (failingPhase === 'identity' && first) { first = false; throw Error('synthetic identity initialization'); }
          },
          route() {
            routes++;
            if (failingPhase === 'route' && first) { first = false; throw Error('synthetic route initialization'); }
          },
          localize() {}
        };
      };
    }});
    section.identity({user:{id:'old-owner'},csrf_token:'old'});
    section.route(); await flush();
    assert.equal(failures,1);
    section.identity({user:{id:'replacement-owner'},csrf_token:'replacement'});
    section.identity(null); // A current 401 must also clear the pending instance.
    assert.equal(identities.at(-1),null);
    const beforeRetry = identities.length;
    section.route(); await flush();
    assert.equal(identities.length,beforeRetry+1,'explicit retry must reapply identity initialization');
    assert.equal(identities.at(-1),null,'retry must use the latest identity, including 401');
    assert.equal(loads,1); assert.equal(mounts,1,'retry must not duplicate mount/global listeners');
    assert.equal(routes,failingPhase === 'route' ? 2 : 1);
    section.route(); await flush();
    assert.equal(identities.length,beforeRetry+1,'only initialized instances may take the route-only fast path');
  });
}
