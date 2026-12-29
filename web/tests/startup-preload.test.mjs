import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const read=name=>readFileSync(new URL('../'+name,import.meta.url),'utf8');

test('index preloads exactly the static startup module graph',()=>{
 const graph=new Set(),visit=name=>{
  if(graph.has(name))return;graph.add(name);
  for(const [,dep] of read(name).matchAll(/^import\s[^;]*?from\s*['"]\.\/([^'"]+)['"]/gm))visit(dep);
 };
 visit('app.mjs');
 const preloaded=[...read('index.html').matchAll(/rel="modulepreload" href="\/([^"]+)"/g)].map(m=>m[1]);
 assert.deepEqual(preloaded.sort(),[...graph].sort());
});

test('index has no meta CSP, which would stall the preload scanner; the server header is the policy',()=>{
 assert.doesNotMatch(read('index.html'),/http-equiv="Content-Security-Policy"/i);
});
