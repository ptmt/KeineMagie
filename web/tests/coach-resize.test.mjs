import test from 'node:test';
import assert from 'node:assert/strict';
import {fixture} from './coach-mount-fixture.mjs';

test('image resize defers geometry writes outside observer delivery and retains reading intent', async()=>{
 const previous=globalThis.ResizeObserver;let deliver;
 globalThis.ResizeObserver=class {constructor(cb){deliver=cb;}observe(){}unobserve(){}disconnect(){}};
 try {
  const f=fixture({snapshot:{turns:[],observations:[]}});
  f.controller.identity(f.session);await f.show();
  deliver();await f.flush();
  const old=f.messages.scrollTop;
  f.messages.scrollHeight=1800;
  deliver();deliver();
  assert.equal(f.messages.scrollTop,old,'must not synchronously write scrolling/layout during ResizeObserver delivery');
  assert.equal(f.frames.length,1,'resize callbacks coalesce into one frame');
  await f.flush();assert.equal(f.messages.scrollTop,1400,'new image height still follows at bottom');
  f.messages.scrollHeight=2000;deliver();
  f.controller.localize();
  await f.flush();assert.equal(f.messages.scrollTop,1600,'receipt-only render cannot discard queued image growth');
  f.messages.scrollHeight=2200;deliver();
  f.messages.dispatch('wheel');f.messages.scrollTop=50;f.messages.dispatch('scroll');
  await f.flush();assert.equal(f.messages.scrollTop,50,'manual reading wins before deferred resize work');
 } finally {globalThis.ResizeObserver=previous;}
});
