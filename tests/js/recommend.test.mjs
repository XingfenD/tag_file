import test from 'node:test';
import assert from 'node:assert/strict';
import { mountAlpine } from './helpers.mjs';

function loadFilePage() {
  const sessionStorage = {
    store: {},
    getItem(k) { return Object.prototype.hasOwnProperty.call(this.store, k) ? this.store[k] : null; },
    setItem(k, v) { this.store[k] = String(v); },
    removeItem(k) { delete this.store[k]; },
  };
  const { factories, sandbox } = mountAlpine(['pages/file/recommend.js', 'pages/file/detail.js'], null, {
    core: ['utils.js', 'stores.js', 'api.js'],
    stubs: {
      sessionStorage,
      window: { location: { pathname: '/files/detail/x' }, addEventListener: () => {} },
    },
  });
  return { factories, sessionStorage, sandbox };
}

test('mounted instances own their mutable mixin defaults', () => {
  const { factories } = loadFilePage();
  const a = factories.fileDetailPage(true);
  const b = factories.fileDetailPage(true);

  // 共享的是模板对象本身：改一个实例的列表不能串到另一个实例。
  a.recSeen.push(1);
  assert.equal(b.recSeen.length, 0, 'a 的已见记录漏进了 b');
  b.recSeen.push(2, 3);
  assert.deepEqual([...a.recSeen], [1], 'b 的已见记录改动了 a');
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
