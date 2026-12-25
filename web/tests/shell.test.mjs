import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

const html = await readFile(new URL('../index.html', import.meta.url), 'utf8');
const js = await readFile(new URL('../app.mjs', import.meta.url), 'utf8');

test('minimal translator keeps accessible controls and history without enrichment panels or remote code', () => {
  for (const id of ['translator', 'source-text', 'language-direction', 'swap', 'result', 'history-list', 'account-dialog', 'translate', 'cancel', 'copy', 'clear']) {
    assert.match(html, new RegExp(`id="${id}"`), id);
  }
  assert.match(html, /aria-live="polite"/);
  assert.match(html, /<label[^>]*for="source-text"/);
  assert.doesNotMatch(html, /(?:src|href)="https?:/);
  assert.doesNotMatch(html, /id="(?:idioms|patterns|vocabulary)"|page-heading|page-footer|empty-result|connection-banner|<aside/);
  assert.doesNotMatch(js, /sessionStorage|innerHTML|Bearer/);
  assert.match(js, /promptStore\(window.localStorage, session.user.id\)/);
  assert.doesNotMatch(js, /localStorage\.(?:setItem|getItem)/);
  assert.doesNotMatch(js, /\$\('(?:idioms|patterns|vocabulary|model-note)'\)/);
});

test('initial HTML is locked before scripts resolve and offers one Apple sign-in button in the account dialog', () => {
 for (const id of ['source-text','language-direction','swap','clear','add-prompt','translate']) assert.match(html,new RegExp(`<[^>]+id="${id}"[^>]*\\sdisabled(?:\\s|>)`),id);
 const dialog = html.match(/<dialog id="account-dialog"[\s\S]*?<\/dialog>/)[0];
 assert.equal(dialog.match(/src="\/apple-sign-in-de.png"/g).length, 1);
 assert.match(dialog, /id="apple-login"[^>]*disabled><img src="\/apple-sign-in-de.png"/);
});

test('header contains real section routes with honest unavailable pages', () => {
  const header = html.match(/<header[\s\S]*?<\/header>/)[0];
  assert.match(header, /<nav[^>]*aria-label="Bereiche"/);
  for (const [route, label] of [['translator', 'Übersetzer'], ['dictation', 'Diktat'], ['podcasts', 'Podcasts'], ['coach', 'Coach']]) {
    assert.match(header, new RegExp(`<a href="#${route}"[^>]*>(?:<span>)?${label}(?:</span><small>Noch nicht verfügbar</small>)?</a>`));
    assert.match(html, new RegExp(`<section id="${route}"`));
    if (route === 'dictation') { assert.match(html, /class="dictation-page"/); assert.match(js, /mountDictation/); assert.doesNotMatch(header, /href="#dictation" aria-disabled/); }
  }
  assert.match(js, /addEventListener\('hashchange'/);
  assert.match(js, /aria-current/);
});
