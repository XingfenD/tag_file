import assert from 'node:assert/strict';
import test from 'node:test';
import { loadCore, mountAlpine } from './helpers.mjs';
// 按参数名读 URL，不耦合查询串的拼接顺序。
function urlParts(raw) {
  const u = new URL(raw, 'http://local');
  return { path: u.pathname, get: (k) => u.searchParams.get(k) };
}

test('clampToLastPage returns last page only when out of range', () => {
  const s = loadCore(['utils.js', 'paged.js']);
  assert.equal(s.clampToLastPage({ total_pages: 2 }, 3), 2);
  assert.equal(s.clampToLastPage({ total_pages: 2 }, 1), null);
  assert.equal(s.clampToLastPage({ total_pages: 2 }, 2), null);
  assert.equal(s.clampToLastPage({ total_pages: 0 }, 3), null);
  assert.equal(s.clampToLastPage({}, 1), null);
});

test('loadPaged clamps the local page onto the backend answer without refetching', async () => {
  const urls = [];
  const s = loadCore(['utils.js', 'paged.js'], {
    API: {
      get: async (u) => {
        urls.push(u);
        return { ok: true, items: ['尾巴行'], pagination: { page: 2, total_pages: 2 } };
      },
      onError: () => {},
    },
  });
  const self = { page: 3, items: [], pagination: {}, loading: false };
  await s.createListLoader({ url: '/api/x' }).load(self, false);
  assert.equal(urls.length, 1);
  assert.equal(urlParts(urls[0]).get('page'), '3');
  assert.deepEqual(self.items, ['尾巴行']);
  assert.equal(self.page, 2);
});

test('silent loadPaged keeps loading untouched, toasts nothing, warns on reject', async () => {
  const toasts = [], warns = [];
  const warnMsg = '[paged] 静默加载失败，下一次继续:';
  const s = loadCore(['utils.js', 'paged.js'], {
    API: { get: async () => { throw new Error('net'); }, onError: () => { warns.push('onError-ran'); } },
    showToast: (m, t) => toasts.push([m, t]),
    console: { warn: (...a) => warns.push(a) },
  });
  const self = { page: 1, items: [], pagination: {}, loading: false };
  await s.createListLoader({ url: '/api/x', warnMsg }).load(self, true);
  assert.equal(self.loading, false);
  assert.deepEqual(toasts, []);
  // 静默失败留一条 console.warn: 前缀是调用方给的, 错误本身作为独立参数递出去。
  assert.equal(warns.length, 1);
  assert.equal(warns[0][0], warnMsg);
  assert.match(String(warns[0][1]), /net/);
});

test('failed envelope toasts d.msg and keeps items on screen', async () => {
  const toasts = [];
  const s = loadCore(['utils.js', 'paged.js'], {
    API: { get: async () => ({ ok: false, msg: '数据库锁' }), onError: () => {} },
    showToast: (m, t) => toasts.push([m, t]),
  });
  const self = { page: 1, items: ['旧行'], pagination: {}, loading: false };
  await s.createListLoader({ url: '/api/x', errMsg: '加载失败' }).load(self, false);
  assert.deepEqual(toasts, [['数据库锁', 'error']]);
  assert.deepEqual(self.items, ['旧行']);
  assert.equal(self.loading, false);
});

test('silent loadPaged stays quiet on a failed envelope too', async () => {
  const toasts = [];
  const s = loadCore(['utils.js', 'paged.js'], {
    API: { get: async () => ({ ok: false, msg: '数据库锁' }), onError: () => {} },
    showToast: (m, t) => toasts.push([m, t]),
  });
  const self = { page: 1, items: ['旧行'], pagination: {}, loading: false };
  await s.createListLoader({ url: '/api/x' }).load(self, true);
  assert.deepEqual(toasts, []);
  assert.equal(self.loading, false);
  assert.deepEqual(self.items, ['旧行']);
});

test('categoryPage clearSearch resets query/page and goToPage keeps query', async () => {
  const urls = [];
  const { obj: self } = mountAlpine(['pages/category/main.js'], 'categoryPage', {
    core: ['utils.js', 'paged.js'],
    stubs: { API: { get: async (u) => { urls.push(u); return { ok: true, items: [], pagination: {} }; }, onError: () => {} } },
  });
  self.q = '旧词';
  self.queryInput = '旧词';
  self.page = 4;
  await new Promise(r => { self.clearSearch(); setTimeout(r, 0); });
  assert.equal(self.q, '');
  assert.equal(self.queryInput, '');
  assert.equal(self.page, 1);
  assert.equal(urlParts(urls[0]).path, '/api/categories');
  assert.equal(urlParts(urls[0]).get('page'), '1');
  assert.equal(urlParts(urls[0]).get('q'), null);
  self.q = '尾巴';
  await new Promise(r => { self.goToPage(3); setTimeout(r, 0); });
  assert.equal(self.page, 3);
  assert.equal(urlParts(urls[1]).path, '/api/categories');
  assert.equal(urlParts(urls[1]).get('page'), '3');
  assert.equal(urlParts(urls[1]).get('q'), '尾巴');
});

test('categoryPage.doSearch trims query, resets page and refreshes', async () => {
  const urls = [];
  const { obj: self } = mountAlpine(['pages/category/main.js'], 'categoryPage', {
    core: ['utils.js', 'paged.js'],
    stubs: { API: { get: async (u) => { urls.push(u); return { ok: true, items: [], pagination: {} }; }, onError: () => {} } },
  });
  self.queryInput = '  尾巴  ';
  self.page = 5;
  await new Promise(r => { self.doSearch(); setTimeout(r, 0); });
  assert.equal(self.q, '尾巴');
  assert.equal(self.page, 1);
  assert.equal(urlParts(urls[0]).path, '/api/categories');
  assert.equal(urlParts(urls[0]).get('page'), '1');
  assert.equal(urlParts(urls[0]).get('q'), '尾巴');
});

/* ── stampKey/stampOf 指纹去重（重复刷新落到空闲页必须零重画） ── */
const stampSpec = (get, after) => ({
  url: '/api/x',
  fetch: get,
  stampKey: 'stamp',
  stampOf: (items, p) => (p.page || 1) + '|' + (p.total || 0) + '|' + items.join(','),
  after,
});

test('stamp guard skips assignment and after when data is unchanged', async () => {
  const rows = ['a', 'b'];
  let afters = 0;
  const s = loadCore(['utils.js', 'paged.js'], { API: { onError: () => {} } });
  const self = { page: 1, items: [], pagination: {}, loading: false, stamp: '' };
  const spec = stampSpec(async () => ({ ok: true, items: rows.slice(), pagination: { page: 1, total: 2 } }), () => { afters++; });
  const loader = s.createListLoader(spec);
  await loader.load(self, true);
  const firstItems = self.items, firstPag = self.pagination;
  assert.equal(afters, 1);
  assert.equal(self.stamp, '1|2|a,b');
  // 第二次返回内容相同的新数组：引用必须原封不动（相同字符串重复赋值即重建 DOM）。
  await loader.load(self, true);
  assert.equal(self.items, firstItems);
  assert.equal(self.pagination, firstPag);
  assert.equal(afters, 1);
});

test('stamp guard lets a real data change through', async () => {
  let payload = { ok: true, items: ['a'], pagination: { page: 1, total: 1 } };
  let afters = 0;
  const s = loadCore(['utils.js', 'paged.js'], { API: { onError: () => {} } });
  const self = { page: 1, items: [], pagination: {}, loading: false, stamp: '' };
  const spec = stampSpec(async () => payload, () => { afters++; });
  const loader = s.createListLoader(spec);
  await loader.load(self, true);
  payload = { ok: true, items: ['a', 'c'], pagination: { page: 1, total: 2 } };
  await loader.load(self, true);
  assert.equal(self.items.join(','), 'a,c');
  assert.equal(self.stamp, '1|2|a,c');
  assert.equal(afters, 2);
});

test('stamp guard treats a pagination-only move as a change', async () => {
  let payload = { ok: true, items: ['a'], pagination: { page: 1, total: 4 } };
  const s = loadCore(['utils.js', 'paged.js'], { API: { onError: () => {} } });
  const self = { page: 1, items: [], pagination: {}, loading: false, stamp: '' };
  const spec = stampSpec(async () => payload);
  const loader = s.createListLoader(spec);
  await loader.load(self, true);
  const firstPag = self.pagination;
  payload = { ok: true, items: ['a'], pagination: { page: 2, total: 4 } };
  self.page = 2;
  await loader.load(self, true);
  assert.notEqual(self.pagination, firstPag);
  assert.equal(self.pagination.page, 2);
});

test('specs without stampKey keep assigning unconditionally (backward compatible)', async () => {
  const s = loadCore(['utils.js', 'paged.js'], {
    API: { get: async () => ({ ok: true, items: ['x'], pagination: { page: 1 } }), onError: () => {} },
  });
  const self = { page: 1, items: [], pagination: {}, loading: false };
  const loader = s.createListLoader({ url: '/api/x' });
  await loader.load(self, true);
  const first = self.items;
  await loader.load(self, true);
  assert.notEqual(self.items, first);
});

test('one loader serves every instance of a shared list', async () => {
  let resolveReq;
  const pending = new Promise(r => { resolveReq = r; });
  const s = loadCore(['utils.js', 'paged.js'], { API: { onError: () => {} } });
  const loader = s.createListLoader({ fetch: () => pending });
  const a = { page: 1, items: [], pagination: {}, loading: true };
  const b = { page: 1, items: [], pagination: {}, loading: true };
  const la = loader.load(a, false);
  const lb = loader.load(b, false);
  resolveReq({ ok: true, items: ['新行'], pagination: {} });
  await Promise.all([la, lb]);
  // 后发起的 B 落地；先发起的 A 被判过期，不写任何状态。
  assert.deepEqual(a.items, []);
  assert.deepEqual(Array.from(b.items), ['新行']);
});

test('decodePath returns the raw value for malformed URIs', () => {
  const s = loadCore(['utils.js', 'paged.js']);
  assert.equal(s.decodePath('%E0%A4%A'), '%E0%A4%A');
  assert.equal(s.decodePath('a%20b'), 'a b');
});

test('pathFromLocation strips the route prefix and decodes', () => {
  const s = loadCore(['utils.js', 'paged.js'], {
    window: { location: { pathname: '/files/groups/%E4%B8%AD%20a.mp4' } },
  });
  assert.equal(s.pathFromLocation('/files/groups/'), '中 a.mp4');
});

test('fileDetailHref builds the encoded detail URL', () => {
  const s = loadCore(['utils.js', 'paged.js']);
  assert.equal(s.fileDetailHref('sub/中 a.mp4'), '/files/detail/sub/%E4%B8%AD%20a.mp4');
});

test('readStoredJSON falls back on missing key, bad JSON and null', () => {
  const s = loadCore(['utils.js', 'paged.js']);
  const mk = (v) => ({ getItem: () => v });
  assert.deepEqual(Array.from(s.readStoredJSON(mk(null), 'k', ['fb'])), ['fb']);
  assert.deepEqual(Array.from(s.readStoredJSON(mk(''), 'k', ['fb'])), ['fb']);
  assert.deepEqual(Array.from(s.readStoredJSON(mk('not json'), 'k', ['fb'])), ['fb']);
  assert.deepEqual(Array.from(s.readStoredJSON(mk('null'), 'k', ['fb'])), ['fb']);
  assert.equal(s.readStoredJSON(mk('{"a":1}'), 'k', {}).a, 1);
});

test('readSortState mirrors the sortControls key schema', () => {
  const store = {};
  const s = loadCore(['utils.js', 'paged.js'], {
    sessionStorage: { getItem: (k) => (k in store ? store[k] : null) },
  });
  let st = s.readSortState('tagfile_tree', { field: 'name', order: 'asc' });
  assert.deepEqual({ ...st }, { field: 'name', order: 'asc' });
  store['tagfile_tree_sort_field'] = 'size';
  store['tagfile_tree_sort_order'] = 'desc';
  st = s.readSortState('tagfile_tree', { field: 'name', order: 'asc' });
  assert.deepEqual({ ...st }, { field: 'size', order: 'desc' });
});

function fakeRoot() {
  const listeners = {};
  return {
    addEventListener: (evt, fn) => { listeners[evt] = fn; },
    fire: (evt, e) => listeners[evt](e),
  };
}
test('createSelection single-sources toggle/toggleAll/prune/allSelected', () => {
  const s = loadCore(['utils.js', 'paged.js']);
  const bag = Object.assign({ suggestions: [] }, s.createSelection('selected'));
  const sel = () => Array.from(bag.selected); // 沙箱内生成的数组跨 realm，归一后再比结构
  bag.toggle(1, true);
  bag.toggle(2, true);
  assert.deepEqual(sel(), [1, 2]);
  bag.toggle(1, false);
  assert.deepEqual(sel(), [2]);
  bag.toggleAll([1, 2, 3], true);
  assert.deepEqual(sel(), [1, 2, 3]);
  assert.equal(bag.allSelected([1, 2, 3]), true);
  assert.equal(bag.allSelected([1, 2]), false);
  assert.equal(bag.allSelected([]), false);
  bag.prune([2, 3]);
  assert.deepEqual(sel(), [2, 3]);
  bag.toggleAll([2, 3], false);
  assert.deepEqual(sel(), []);
});
