import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore } from './helpers.mjs';

// 按参数名读 URL，不耦合查询串的拼接顺序。
function urlParts(raw) {
  const u = new URL(raw, 'http://local');
  return { path: u.pathname, get: (k) => u.searchParams.get(k) };
}

test('clampToLastPage returns last page only when out of range', () => {
  const s = loadCore(['utils.js']);
  assert.equal(s.clampToLastPage({ total_pages: 2 }, 3), 2);
  assert.equal(s.clampToLastPage({ total_pages: 2 }, 1), null);
  assert.equal(s.clampToLastPage({ total_pages: 2 }, 2), null);
  assert.equal(s.clampToLastPage({ total_pages: 0 }, 3), null);
  assert.equal(s.clampToLastPage({}, 1), null);
});

test('loadPaged re-fetches the last page when the requested one fell off', async () => {
  const urls = [];
  const s = loadCore(['utils.js'], {
    API: {
      get: async (u) => {
        urls.push(u);
        if (urls.length === 1) return { ok: true, items: [], pagination: { page: 2, total_pages: 2 } };
        return { ok: true, items: ['尾巴行'], pagination: { page: 2, total_pages: 2 } };
      },
      onError: () => {},
    },
  });
  const self = { page: 3, items: [], pagination: {}, loading: false };
  await s.loadPaged(self, { url: '/api/x' }, false);
  assert.equal(urls.length, 2);
  assert.equal(urlParts(urls[1]).get('page'), '2');
  assert.deepEqual(self.items, ['尾巴行']);
  assert.equal(self.page, 2);
});

test('silent loadPaged keeps loading untouched, toasts nothing, warns on reject', async () => {
  const toasts = [], warns = [];
  const warnMsg = '[paged] 静默加载失败，下一次继续:';
  const s = loadCore(['utils.js'], {
    API: { get: async () => { throw new Error('net'); }, onError: () => { warns.push('onError-ran'); } },
    showToast: (m, t) => toasts.push([m, t]),
    console: { warn: (...a) => warns.push(a) },
  });
  const self = { page: 1, items: [], pagination: {}, loading: false };
  await s.loadPaged(self, { url: '/api/x', warnMsg }, true);
  assert.equal(self.loading, false);
  assert.deepEqual(toasts, []);
  // 静默失败留一条 console.warn: 前缀是调用方给的, 错误本身作为独立参数递出去。
  assert.equal(warns.length, 1);
  assert.equal(warns[0][0], warnMsg);
  assert.match(String(warns[0][1]), /net/);
});

test('failed envelope toasts d.msg and keeps items on screen', async () => {
  const toasts = [];
  const s = loadCore(['utils.js'], {
    API: { get: async () => ({ ok: false, msg: '数据库锁' }), onError: () => {} },
    showToast: (m, t) => toasts.push([m, t]),
  });
  const self = { page: 1, items: ['旧行'], pagination: {}, loading: false };
  await s.loadPaged(self, { url: '/api/x', errMsg: '加载失败' }, false);
  assert.deepEqual(toasts, [['数据库锁', 'error']]);
  assert.deepEqual(self.items, ['旧行']);
  assert.equal(self.loading, false);
});

test('silent loadPaged stays quiet on a failed envelope too', async () => {
  const toasts = [];
  const s = loadCore(['utils.js'], {
    API: { get: async () => ({ ok: false, msg: '数据库锁' }), onError: () => {} },
    showToast: (m, t) => toasts.push([m, t]),
  });
  const self = { page: 1, items: ['旧行'], pagination: {}, loading: false };
  await s.loadPaged(self, { url: '/api/x' }, true);
  assert.deepEqual(toasts, []);
  assert.equal(self.loading, false);
  assert.deepEqual(self.items, ['旧行']);
});

test('pagedList clearSearch resets query/page and goToPage keeps query', async () => {
  const urls = [];
  const s = loadCore(['utils.js'], {
    API: { get: async (u) => { urls.push(u); return { ok: true, items: [], pagination: {} }; }, onError: () => {} },
  });
  const self = s.pagedList({ url: (p) => '/api/c?page=' + p.page + (p.q ? '&q=' + encodeURIComponent(p.q) : '') });
  self.q = '旧词';
  self.queryInput = '旧词';
  self.page = 4;
  await new Promise(r => { self.clearSearch(); setTimeout(r, 0); });
  assert.equal(self.q, '');
  assert.equal(self.queryInput, '');
  assert.equal(self.page, 1);
  assert.equal(urlParts(urls[0]).path, '/api/c');
  assert.equal(urlParts(urls[0]).get('page'), '1');
  assert.equal(urlParts(urls[0]).get('q'), null);
  self.q = '尾巴';
  await new Promise(r => { self.goToPage(3); setTimeout(r, 0); });
  assert.equal(self.page, 3);
  assert.equal(urlParts(urls[1]).path, '/api/c');
  assert.equal(urlParts(urls[1]).get('page'), '3');
  assert.equal(urlParts(urls[1]).get('q'), '尾巴');
});

test('pagedList.doSearch trims query, resets page and refreshes', async () => {
  const urls = [];
  const s = loadCore(['utils.js'], {
    API: { get: async (u) => { urls.push(u); return { ok: true, items: [], pagination: {} }; }, onError: () => {} },
  });
  const self = Object.assign(s.pagedList({ url: (p) => '/api/c?page=' + p.page + (p.q ? '&q=' + encodeURIComponent(p.q) : '') }), {});
  self.queryInput = '  尾巴  ';
  self.page = 5;
  await new Promise(r => { self.doSearch(); setTimeout(r, 0); });
  assert.equal(self.q, '尾巴');
  assert.equal(self.page, 1);
  assert.equal(urlParts(urls[0]).path, '/api/c');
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
  const s = loadCore(['utils.js'], { API: { onError: () => {} } });
  const self = { page: 1, items: [], pagination: {}, loading: false, stamp: '' };
  const spec = stampSpec(async () => ({ ok: true, items: rows.slice(), pagination: { page: 1, total: 2 } }), () => { afters++; });
  await s.loadPaged(self, spec, true);
  const firstItems = self.items, firstPag = self.pagination;
  assert.equal(afters, 1);
  assert.equal(self.stamp, '1|2|a,b');
  // 第二次返回内容相同的新数组：引用必须原封不动（相同字符串重复赋值即重建 DOM）。
  await s.loadPaged(self, spec, true);
  assert.equal(self.items, firstItems);
  assert.equal(self.pagination, firstPag);
  assert.equal(afters, 1);
});

test('stamp guard lets a real data change through', async () => {
  let payload = { ok: true, items: ['a'], pagination: { page: 1, total: 1 } };
  let afters = 0;
  const s = loadCore(['utils.js'], { API: { onError: () => {} } });
  const self = { page: 1, items: [], pagination: {}, loading: false, stamp: '' };
  const spec = stampSpec(async () => payload, () => { afters++; });
  await s.loadPaged(self, spec, true);
  payload = { ok: true, items: ['a', 'c'], pagination: { page: 1, total: 2 } };
  await s.loadPaged(self, spec, true);
  assert.equal(self.items.join(','), 'a,c');
  assert.equal(self.stamp, '1|2|a,c');
  assert.equal(afters, 2);
});

test('stamp guard treats a pagination-only move as a change', async () => {
  let payload = { ok: true, items: ['a'], pagination: { page: 1, total: 4 } };
  const s = loadCore(['utils.js'], { API: { onError: () => {} } });
  const self = { page: 1, items: [], pagination: {}, loading: false, stamp: '' };
  const spec = stampSpec(async () => payload);
  await s.loadPaged(self, spec, true);
  const firstPag = self.pagination;
  payload = { ok: true, items: ['a'], pagination: { page: 2, total: 4 } };
  self.page = 2;
  await s.loadPaged(self, spec, true);
  assert.notEqual(self.pagination, firstPag);
  assert.equal(self.pagination.page, 2);
});

test('specs without stampKey keep assigning unconditionally (backward compatible)', async () => {
  const s = loadCore(['utils.js'], {
    API: { get: async () => ({ ok: true, items: ['x'], pagination: { page: 1 } }), onError: () => {} },
  });
  const self = { page: 1, items: [], pagination: {}, loading: false };
  await s.loadPaged(self, { url: '/api/x' }, true);
  const first = self.items;
  await s.loadPaged(self, { url: '/api/x' }, true);
  assert.notEqual(self.items, first);
});
