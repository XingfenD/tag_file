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

test('tree refresh loads depth limit, rows, sidebar counts and values once', async () => {
  const { win, data } = loadData();
  const urls = [];
  const tree = [node(1, 1, [node(2, 1)]), node(3, 2)];
  win.API = {
    get: async (url) => {
      urls.push(url);
      if (url === '/api/tags?view=tree') return { ok: true, view: 'tree', depth_limit: 17, tree, pagination: { total_pages: 1 } };
      if (url.startsWith('/api/tags/values/batch')) return { ok: true, values: { 1: [{ value: 'x' }] } };
      throw new Error('unexpected ' + url);
    },
  };
  const page = makePage(win);
  await data.refresh(page);
  await settle();

  assert.equal(urls[0], '/api/tags?view=tree');
  assert.equal(page.depthLimit, 17);
  assert.equal(page.view, 'tree');
  assert.equal(page.tree, tree);
  assert.deepEqual(JSON.parse(JSON.stringify(page.pagination)), { total_pages: 1 });
  assert.deepEqual(JSON.parse(JSON.stringify(page.sideCounts)), { 1: 2, 2: 1 });
  assert.equal(page.sideTotal, 3);
  assert.deepEqual(JSON.parse(JSON.stringify(page.collapsed)), { 1: true });
  assert.equal(page._initialized, true);
  assert.equal(urls[1], '/api/tags/values/batch?ids=' + encodeURIComponent('1,2,3'));
  assert.deepEqual(JSON.parse(JSON.stringify(page.valuesMap)), { 1: [{ value: 'x' }] });
});

test('flat and search refresh keep their query shape and load the full tag index', async () => {
  const { win, data } = loadData();
  const urls = [];
  let indexCalls = 0;
  const allTags = [{ id: 5, name: 'child', path: 'parent / child', cat: 'A', cid: 3 }];
  win.API = {
    get: async (url) => {
      urls.push(url);
      if (url.startsWith('/api/tags?')) return { ok: true, view: 'flat', items: [{ id: 5, name: 'child', cid: 3, path: 'parent / child' }], pagination: { total_pages: 1 }, depth_limit: 19 };
      if (url.startsWith('/api/tags/values/batch')) return { ok: true, values: { 5: [{ value: 'v' }] } };
      throw new Error('unexpected ' + url);
    },
    loadAllTagsSafe: async () => { indexCalls++; return allTags; },
  };
  const page = makePage(win, { query: 'foo bar', category: '3', page: 2 });
  await data.refresh(page);
  await settle();

  assert.equal(urls[0], '/api/tags?view=flat&category_id=3&q=foo%20bar&page=2');
  assert.equal(page.view, 'flat');
  assert.equal(page.depthLimit, 19);
  assert.equal(page.flatItems.length, 1);
  assert.equal(indexCalls, 1);
  assert.deepEqual(JSON.parse(JSON.stringify(page.tagIndex)), allTags);
  assert.ok(urls.includes('/api/tags/values/batch?ids=5'));
});

test('a filtered tree refresh keeps sidebar counts on the unfiltered tree', async () => {
  const { win, data } = loadData();
  const urls = [];
  const filtered = [node(3, 2)];
  const full = [node(1, 1), node(3, 2)];
  win.API = {
    get: async (url) => {
      urls.push(url);
      if (url === '/api/tags?view=tree&category_id=2') return { ok: true, view: 'tree', tree: filtered };
      if (url === '/api/tags?view=tree') return { ok: true, view: 'tree', tree: full };
      if (url.startsWith('/api/tags/values/batch')) return { ok: true, values: {} };
      throw new Error('unexpected ' + url);
    },
  };
  const page = makePage(win, { category: '2' });
  await data.refresh(page);
  await settle();

  assert.equal(page.tree, filtered);
  assert.equal(urls[1], '/api/tags?view=tree');
  assert.deepEqual(JSON.parse(JSON.stringify(page.sideCounts)), { 1: 1, 2: 1 });
  assert.equal(page.sideTotal, 2);
});

test('invalidate cancels in-flight list, count, index and value responses', async () => {
  const { win, data } = loadData();
  const resolve = {};
  const urls = [];
  win.API = {
    get: (url) => {
      urls.push(url);
      return new Promise((done) => { resolve[url] = done; });
    },
    loadAllTagsSafe: () => new Promise((done) => { resolve.index = done; }),
  };
  const page = makePage(win, {
    view: 'flat',
    tree: [node(1, 1)],
    flatItems: [{ id: 5 }],
    tagIndex: [{ id: 9 }],
    valuesMap: { 9: [{ value: 'old' }] },
    sideCounts: { 1: 99 },
    sideTotal: 99,
  });

  const listLoad = data.refresh(page);
  const countsLoad = data.reloadSideCounts(page);
  const indexLoad = data.loadTagIndex(page);
  const valuesLoad = data.loadValues(page);
  data.invalidate();

  resolve['/api/tags?view=flat&page=1']({ ok: true, view: 'flat', items: [{ id: 100 }], pagination: {} });
  resolve['/api/tags?view=tree']({ ok: true, view: 'tree', tree: [node(100, 1)] });
  resolve.index([{ id: 100 }]);
  resolve['/api/tags/values/batch?ids=' + encodeURIComponent('1,5')]({ ok: true, values: { 1: [{ value: 'new' }] } });
  await Promise.all([listLoad, countsLoad, indexLoad, valuesLoad]);
  await settle();

  assert.equal(page.view, 'flat', 'refresh still fixes the effective view before the request');
  assert.deepEqual(JSON.parse(JSON.stringify(page.tree)), [{ tag: { id: 1, name: 't1', cid: 1, path: 't1', parent_id: 0 } }]);
  assert.equal(page.flatItems.length, 1);
  assert.equal(page.flatItems[0].id, 5);
  assert.ok(urls.includes('/api/tags?view=flat&page=1'));
  assert.ok(urls.includes('/api/tags?view=tree'));
  assert.ok(urls.includes('/api/tags/values/batch?ids=' + encodeURIComponent('1,5')));
  assert.deepEqual(JSON.parse(JSON.stringify(page.tagIndex)), [{ id: 9 }]);
  assert.deepEqual(JSON.parse(JSON.stringify(page.valuesMap)), { 9: [{ value: 'old' }] });
  assert.deepEqual(JSON.parse(JSON.stringify(page.sideCounts)), { 1: 99 });
  assert.equal(page.sideTotal, 99);
});

test('newer index and count responses win over older in-flight ones', async () => {
  const { win, data } = loadData();
  const pending = { index: [], counts: [] };
  win.API = {
    get: () => new Promise((done) => { pending.counts.push(done); }),
    loadAllTagsSafe: () => new Promise((done) => { pending.index.push(done); }),
  };
  const page = makePage(win, { view: 'flat' });

  const indexFirst = data.loadTagIndex(page);
  const indexSecond = data.loadTagIndex(page);
  pending.index[1]([{ id: 2 }]);
  await indexSecond;
  pending.index[0]([{ id: 1 }]);
  await indexFirst;
  assert.deepEqual(JSON.parse(JSON.stringify(page.tagIndex)), [{ id: 2 }]);

  const countsFirst = data.reloadSideCounts(page);
  const countsSecond = data.reloadSideCounts(page);
  pending.counts[1]({ ok: true, view: 'tree', tree: [node(2, 2)] });
  await countsSecond;
  pending.counts[0]({ ok: true, view: 'tree', tree: [node(1, 1)] });
  await countsFirst;
  assert.deepEqual(JSON.parse(JSON.stringify(page.sideCounts)), { 2: 1 });
  assert.equal(page.sideTotal, 1);
});

test('tag index ignores late responses after leaving the flat view', async () => {
  const { win, data } = loadData();
  let done;
  win.API = {
    loadAllTagsSafe: () => new Promise((resolve) => { done = resolve; }),
  };
  const page = makePage(win, { view: 'flat', tagIndex: [{ id: 7 }] });
  const load = data.loadTagIndex(page);
  page.view = 'tree';
  done([{ id: 8 }]);
  await load;
  assert.deepEqual(JSON.parse(JSON.stringify(page.tagIndex)), [{ id: 7 }]);
});

test('value and sidebar failures report once and reset only the failed data', async () => {
  const { win, toasts, data } = loadData();
  win.API = {
    get: async (url) => {
      if (url.startsWith('/api/tags/values/batch')) return { ok: false, msg: '值加载失败' };
      return { ok: false, msg: '计数加载失败' };
    },
  };
  const page = makePage(win, { tree: [node(1, 1)], flatItems: [{ id: 2 }], sideCounts: { 1: 5 }, sideTotal: 5 });
  await data.reloadSideCounts(page);
  await data.loadValues(page);
  assert.equal(toasts[0][0], '计数加载失败');
  assert.equal(toasts[1][0], '值加载失败');
  assert.deepEqual(JSON.parse(JSON.stringify(page.sideCounts)), { 1: 5 });
  assert.equal(page.sideTotal, 5);
  assert.deepEqual(JSON.parse(JSON.stringify(page.valuesMap)), {});
});
