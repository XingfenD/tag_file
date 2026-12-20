import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { JSDOM } from 'jsdom';

const STATIC_JS = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../cmd/webui/static/js');

function loadData() {
  const dom = new JSDOM('<!doctype html><html><body></body></html>', {
    runScripts: 'outside-only',
    url: 'http://localhost/',
  });
  const win = dom.window;
  const toasts = [];
  win.showToast = (msg, type) => toasts.push([msg, type]);
  for (const file of ['core/utils.js', 'core/paged.js', 'pages/tag/tree-model.js', 'pages/tag/tag-data.js']) {
    win.eval(readFileSync(path.join(STATIC_JS, file), 'utf8'));
  }
  return { win, toasts, data: win.createTagDataSource() };
}

const node = (id, cid, children, name, path) => {
  const n = { tag: { id, name: name || ('t' + id), cid, path: path || (name || ('t' + id)), parent_id: 0 } };
  if (children) {
    n.children = children;
    children.forEach((child) => { child.tag.parent_id = id; });
  }
  return n;
};

function makePage(win, over = {}) {
  const page = {
    view: 'tree',
    depthLimit: 20,
    category: '',
    query: '',
    page: 1,
    tree: [],
    flatItems: [],
    tagIndex: [],
    pagination: {},
    sideCounts: {},
    sideTotal: 0,
    valuesMap: {},
    collapsed: {},
    loading: false,
    error: '',
    _initialized: false,
    collapseAll: function() { this.collapsed = win.TagTreeModel.collapseIDs(this.tree); },
    ...over,
  };
  return page;
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));
const plain = (v) => JSON.parse(JSON.stringify(v));

test('tree refresh loads depth limit, rows, sidebar counts and values once', async () => {
  const { win, data } = loadData();
  const urls = [];
  const tree = [node(1, 1, [node(2, 1)]), node(3, 2)];
  win.API = {
    get: async (url) => {
      urls.push(url);
      if (url === '/api/tags?view=tree') {
        return {
          ok: true, view: 'tree', depth_limit: 17, tree,
          pagination: { total_pages: 1 }, category_counts: { 1: 2, 2: 1 },
        };
      }
      if (url.startsWith('/api/tags/values/batch')) return { ok: true, values: { 1: [{ value: 'x' }] } };
      throw new Error('unexpected ' + url);
    },
  };
  const page = makePage(win);
  await data.refresh(page);
  await settle();

  assert.deepEqual(urls, [
    '/api/tags?view=tree',
    '/api/tags/values/batch?ids=' + encodeURIComponent('1,2,3'),
  ]);
  assert.equal(page.depthLimit, 17);
  assert.equal(page.view, 'tree');
  assert.equal(page.tree, tree);
  assert.deepEqual(plain(page.pagination), { total_pages: 1 });
  assert.deepEqual(plain(page.sideCounts), { 1: 2, 2: 1 });
  assert.equal(page.sideTotal, 3);
  assert.deepEqual(plain(page.collapsed), { 1: true });
  assert.equal(page._initialized, true);
  assert.deepEqual(plain(page.valuesMap), { 1: [{ value: 'x' }] });
});

test('flat search clears the old tree and requests values only for current rows', async () => {
  const { win, data } = loadData();
  const urls = [];
  let indexCalls = 0;
  const allTags = [{ id: 5, name: 'child', path: 'parent / child', cat: 'A', cid: 3 }];
  win.API = {
    get: async (url) => {
      urls.push(url);
      if (url.startsWith('/api/tags?')) {
        return {
          ok: true, view: 'flat',
          items: [{ id: 5, name: 'child', cid: 3, path: 'parent / child' }],
          pagination: { total_pages: 1 }, depth_limit: 19, category_counts: { 1: 9, 3: 2 },
        };
      }
      if (url.startsWith('/api/tags/values/batch')) return { ok: true, values: { 5: [{ value: 'v' }] } };
      throw new Error('unexpected ' + url);
    },
    loadAllTagsSafe: async () => { indexCalls++; return allTags; },
  };
  const page = makePage(win, {
    query: 'foo bar', category: '3', page: 2,
    tree: [node(1, 1)], sideCounts: { 1: 99 }, sideTotal: 99,
  });
  await data.refresh(page);
  await settle();

  assert.equal(urls[0], '/api/tags?view=flat&category_id=3&q=foo%20bar&page=2');
  assert.equal(page.view, 'flat');
  assert.equal(page.depthLimit, 19);
  assert.equal(page.flatItems.length, 1);
  assert.equal(page.tree.length, 0, 'flat search must not keep the previous tree');
  assert.equal(indexCalls, 1);
  assert.deepEqual(plain(page.tagIndex), allTags);
  assert.deepEqual(plain(page.sideCounts), { 1: 9, 3: 2 });
  assert.equal(page.sideTotal, 11);
  assert.equal(urls[1], '/api/tags/values/batch?ids=5');
});

test('filtered tree refresh reuses response category counts without reloading the full tree', async () => {
  const { win, data } = loadData();
  const urls = [];
  const filtered = [node(3, 2)];
  win.API = {
    get: async (url) => {
      urls.push(url);
      if (url === '/api/tags?view=tree&category_id=2') {
        return { ok: true, view: 'tree', tree: filtered, category_counts: { 1: 2, 2: 1 } };
      }
      if (url.startsWith('/api/tags/values/batch')) return { ok: true, values: {} };
      throw new Error('unexpected ' + url);
    },
  };
  const page = makePage(win, { category: '2' });
  await data.refresh(page);
  await settle();

  assert.equal(page.tree, filtered);
  assert.equal(urls.filter((u) => u === '/api/tags?view=tree').length, 0);
  assert.deepEqual(plain(page.sideCounts), { 1: 2, 2: 1 });
  assert.equal(page.sideTotal, 3);
});

test('a stale list response after invalidate changes nothing and starts no follow-up loads', async () => {
  const { win, data } = loadData();
  const pending = {};
  let indexCalls = 0;
  const urls = [];
  win.API = {
    get: (url) => {
      urls.push(url);
      return new Promise((done) => { pending[url] = done; });
    },
    loadAllTagsSafe: async () => { indexCalls++; return [{ id: 100 }]; },
  };
  const oldTree = [node(1, 1)];
  const page = makePage(win, {
    view: 'flat',
    tree: oldTree,
    flatItems: [{ id: 5 }],
    tagIndex: [{ id: 9 }],
    valuesMap: { 9: [{ value: 'old' }] },
    sideCounts: { 1: 99 },
    sideTotal: 99,
    depthLimit: 20,
  });

  const load = data.refresh(page);
  data.invalidate();
  pending['/api/tags?view=flat&page=1']({
    ok: true, view: 'flat', items: [{ id: 100 }], pagination: { total_pages: 1 },
    depth_limit: 7, category_counts: { 1: 1 },
  });
  await load;
  await settle();

  assert.equal(page.depthLimit, 20, 'stale response must not update the depth limit');
  assert.equal(page.tree, oldTree);
  assert.equal(page.flatItems[0].id, 5);
  assert.equal(page.flatItems.length, 1);
  assert.ok(!urls.some((u) => u.startsWith('/api/tags/values/batch')));
  assert.equal(indexCalls, 0);
  assert.deepEqual(plain(page.tagIndex), [{ id: 9 }]);
  assert.deepEqual(plain(page.valuesMap), { 9: [{ value: 'old' }] });
  assert.deepEqual(plain(page.sideCounts), { 1: 99 });
  assert.equal(page.sideTotal, 99);
});

test('invalidate cancels in-flight index and value responses', async () => {
  const { win, data } = loadData();
  const pending = { list: null, index: null, value: null };
  const urls = [];
  win.API = {
    get: (url) => {
      urls.push(url);
      return new Promise((done) => {
        if (url.startsWith('/api/tags/values/batch')) pending.value = done;
        else pending.list = done;
      });
    },
    loadAllTagsSafe: () => new Promise((done) => { pending.index = done; }),
  };
  const page = makePage(win, {
    view: 'flat',
    tagIndex: [{ id: 9 }],
    valuesMap: { 9: [{ value: 'old' }] },
    _initialized: true,
  });

  const load = data.refresh(page);
  pending.list({ ok: true, view: 'flat', items: [{ id: 100 }], pagination: {}, category_counts: {} });
  await load;
  assert.ok(pending.index, 'index request started after list');
  assert.ok(pending.value, 'value request started after list');
  data.invalidate();
  pending.index([{ id: 100 }]);
  pending.value({ ok: true, values: { 100: [{ value: 'new' }] } });
  await settle();

  assert.ok(urls.some((u) => u.startsWith('/api/tags/values/batch?ids=100')));
  assert.deepEqual(plain(page.tagIndex), [{ id: 9 }]);
  assert.deepEqual(plain(page.valuesMap), { 9: [{ value: 'old' }] });
});

test('flat refreshes share the tag index until invalidate, while newer value responses win', async () => {
  const { win, data } = loadData();
  const lists = [];
  const indexes = [];
  const values = [];
  win.API = {
    get: (url) => new Promise((done) => {
      if (url.startsWith('/api/tags/values/batch')) values.push(done);
      else lists.push(done);
    }),
    loadAllTagsSafe: () => new Promise((done) => { indexes.push(done); }),
  };
  const page = makePage(win, { view: 'flat' });

  const first = data.refresh(page);
  lists[0]({ ok: true, view: 'flat', items: [{ id: 1 }], pagination: {}, category_counts: {} });
  await first;
  const second = data.refresh(page);
  lists[1]({ ok: true, view: 'flat', items: [{ id: 2 }], pagination: {}, category_counts: {} });
  await second;
  assert.equal(indexes.length, 1, 'concurrent flat refreshes share one index request');

  indexes[0]([{ id: 2 }]);
  values[1]({ ok: true, values: { 2: [{ value: 'new' }] } });
  await settle();
  assert.deepEqual(plain(page.tagIndex), [{ id: 2 }]);
  assert.deepEqual(plain(page.valuesMap), { 2: [{ value: 'new' }] });

  values[0]({ ok: true, values: { 1: [{ value: 'old' }] } });
  await settle();
  assert.deepEqual(plain(page.valuesMap), { 2: [{ value: 'new' }] });

  const third = data.refresh(page);
  lists[2]({ ok: true, view: 'flat', items: [{ id: 3 }], pagination: {}, category_counts: {} });
  await third;
  await settle();
  assert.equal(indexes.length, 1, 'the loaded index is reused across refreshes');
  assert.deepEqual(plain(page.tagIndex), [{ id: 2 }]);
  values[2]({ ok: true, values: { 3: [{ value: 'latest' }] } });
  await settle();

  data.invalidate();
  const fourth = data.refresh(page);
  lists[3]({ ok: true, view: 'flat', items: [{ id: 4 }], pagination: {}, category_counts: {} });
  await fourth;
  assert.equal(indexes.length, 2, 'invalidate clears the cached index');
  indexes[1]([{ id: 4 }]);
  values[3]({ ok: true, values: { 4: [{ value: 'fresh' }] } });
  await settle();
  assert.deepEqual(plain(page.tagIndex), [{ id: 4 }]);
  assert.deepEqual(plain(page.valuesMap), { 4: [{ value: 'fresh' }] });
});

test('a failed tag index load is not cached so the next flat refresh retries it', async () => {
  const { win, data } = loadData();
  const lists = [];
  const indexes = [];
  const values = [];
  const net = [];
  win.API = {
    NET: net,
    get: (url) => new Promise((done) => {
      if (url.startsWith('/api/tags/values/batch')) values.push(done);
      else lists.push(done);
    }),
    loadAllTagsSafe: () => new Promise((done) => { indexes.push(done); }),
  };
  const page = makePage(win, { view: 'flat' });

  const first = data.refresh(page);
  lists[0]({ ok: true, view: 'flat', items: [{ id: 1 }], pagination: {}, category_counts: {} });
  await first;
  assert.equal(indexes.length, 1);
  indexes[0](net);
  values[0]({ ok: true, values: { 1: [] } });
  await settle();
  assert.deepEqual(plain(page.tagIndex), [], 'a failed index load yields no candidates');

  const second = data.refresh(page);
  lists[1]({ ok: true, view: 'flat', items: [{ id: 1 }], pagination: {}, category_counts: {} });
  await second;
  assert.equal(indexes.length, 2, 'a failed index load is not cached');
  indexes[1]([{ id: 7, name: 'cand', path: 'cand', cat: 'A', cid: 1 }]);
  values[1]({ ok: true, values: { 1: [] } });
  await settle();
  assert.deepEqual(plain(page.tagIndex), [{ id: 7, name: 'cand', path: 'cand', cat: 'A', cid: 1 }]);
});

test('tag index ignores late responses after leaving the flat view', async () => {
  const { win, data } = loadData();
  const pending = { list: null, index: null, value: null };
  win.API = {
    get: (url) => new Promise((done) => {
      if (url.startsWith('/api/tags/values/batch')) pending.value = done;
      else pending.list = done;
    }),
    loadAllTagsSafe: () => new Promise((done) => { pending.index = done; }),
  };
  const page = makePage(win, { view: 'flat', tagIndex: [{ id: 7 }] });
  const load = data.refresh(page);
  pending.list({ ok: true, view: 'flat', items: [{ id: 8 }], pagination: {}, category_counts: {} });
  await load;
  page.view = 'tree';
  pending.index([{ id: 8 }]);
  pending.value({ ok: true, values: { 8: [{ value: 'late' }] } });
  await settle();
  assert.deepEqual(plain(page.tagIndex), [{ id: 7 }]);
});

test('value failure reports one error toast and keeps the loaded list and counts', async () => {
  const { win, toasts, data } = loadData();
  const tree = [node(1, 1)];
  win.API = {
    get: async (url) => {
      if (url.startsWith('/api/tags/values/batch')) return { ok: false, msg: '值加载失败' };
      return { ok: true, view: 'tree', tree, category_counts: { 1: 1 } };
    },
  };
  const page = makePage(win, {
    tree: [node(1, 1)], valuesMap: { 1: [{ value: 'old' }] },
    sideCounts: { 1: 5 }, sideTotal: 5,
  });
  await data.refresh(page);
  await settle();

  assert.equal(toasts.length, 1);
  assert.equal(toasts[0][1], 'error');
  assert.equal(page.tree, tree);
  assert.deepEqual(plain(page.sideCounts), { 1: 1 });
  assert.equal(page.sideTotal, 1);
  assert.deepEqual(plain(page.valuesMap), {});
});
