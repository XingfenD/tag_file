import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

function loadFilePage() {
  const sessionStorage = {
    store: {},
    getItem(k) { return Object.prototype.hasOwnProperty.call(this.store, k) ? this.store[k] : null; },
    setItem(k, v) { this.store[k] = String(v); },
    removeItem(k) { delete this.store[k]; },
  };
  const factories = {};
  const sandbox = loadCore(['utils.js', 'stores.js', 'api.js'], {
    document: {
      addEventListener: (evt, fn) => { if (evt === 'alpine:init') fn(); },
      getElementById: () => null,
      querySelector: () => null,
    },
    sessionStorage,
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    window: { location: { pathname: '/files/detail/x' }, addEventListener: () => {} },
    Alpine: { data: (name, fn) => { factories[name] = fn; }, store: () => ({}), effect: () => {} },
  });
  for (const f of ['pages/file/recommend.js', 'pages/file/detail.js']) {
    vm.runInContext(readFileSync(path.join(ROOT, 'cmd/webui/static/js', f), 'utf8'), sandbox, { filename: f });
  }
  return { factories, sessionStorage, sandbox };
}

test('mounted instances never share the mixin literal mutable defaults', () => {
  const { factories, sandbox } = loadFilePage();
  const a = factories.fileDetailPage(true);
  const b = factories.fileDetailPage(true);
  assert.notEqual(a.recSeen, sandbox.recommendMixin.recSeen);
  assert.notEqual(a.recSeen, b.recSeen);
});

test('fileDetailPage(true) mounts the recommend mixin; (false) stays bare', () => {
  const { factories } = loadFilePage();
  const page = factories.fileDetailPage(true);
  assert.equal(typeof page.nextFile, 'function');
  assert.equal(typeof page.doneAndNext, 'function');
  assert.equal(typeof page.pushSeen, 'function');
  assert.equal(typeof page.readSeen, 'function');
  page.recSeen = [];
  page.pushSeen(7);
  page.pushSeen(8);
  assert.equal(page.recSeenCount, 2);
  const bare = factories.fileDetailPage(false);
  assert.equal(bare.nextFile, undefined);
  assert.equal(bare.recommend, false);
});

test('pushSeen caps at RECOMMEND_SEEN_CAP keeping the newest tail and persists', () => {
  const { factories, sessionStorage } = loadFilePage();
  const page = factories.fileDetailPage(true);
  page.recSeen = Array.from({ length: 500 }, (_, i) => i + 1);
  page.pushSeen(999);
  assert.equal(page.recSeen.length, 500);
  assert.equal(page.recSeen[0], 2);
  assert.equal(page.recSeen[499], 999);
  assert.deepEqual(JSON.parse(sessionStorage.store.tagfile_recommend_seen), page.recSeen);
});

test('readSeen falls back to [] on bad JSON and keeps only positive numbers', () => {
  const { factories, sessionStorage } = loadFilePage();
  const page = factories.fileDetailPage(true);
  sessionStorage.setItem('tagfile_recommend_seen', 'x{');
  assert.deepEqual(JSON.parse(JSON.stringify(page.readSeen())), []);
  sessionStorage.setItem('tagfile_recommend_seen', JSON.stringify([1, 'a', -2, 0, 3]));
  assert.deepEqual(JSON.parse(JSON.stringify(page.readSeen())), [1, 3]);
});
