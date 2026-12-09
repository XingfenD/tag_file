import assert from 'node:assert/strict';
import test from 'node:test';
import { mountAlpine } from './helpers.mjs';
function loadTagPage(extra = {}) {
  const timers = [];
  const { obj, sandbox } = mountAlpine('pages/tag/main.js', 'tagPage', {
    core: ['utils.js', 'paged.js'],
    stubs: {
      setTimeout: (fn, ms) => { timers.push({ fn, ms }); return timers.length; },
      clearTimeout: (id) => { if (timers[id - 1]) timers[id - 1].fn = null; },
      ...extra,
    },
  });
  return { obj, timers, sandbox };
}

const node = (id, cid, children) => ({ tag: { id, name: 't' + id, cid, path: 't' + id }, children: children || [] });

// 选中某个分类后，侧栏其余分类的计数不能被过滤后的树清零。
test('sidebar counts come from the unfiltered totals, not the filtered tree', () => {
  const { obj } = loadTagPage();
  obj.categories = [{ id: 1, name: 'A' }, { id: 2, name: 'B' }];
  obj.updateSideCounts([node(1, 1, [node(2, 1)]), node(3, 2)]);

  obj.category = '2';
  obj.tree = [node(3, 2)];
  const items = obj.sidebarItems();
  assert.equal(items.find((i) => i.id === '').count, 3);
  assert.equal(items.find((i) => i.id === 1).count, 2);
  assert.equal(items.find((i) => i.id === 2).count, 1);
});

test('saving a description inline updates that tag and refreshes', async () => {
  const calls = [];
  const { obj } = loadTagPage({
    API: { put: async (url, body) => { calls.push({ url, body }); return { ok: true, msg: 'ok' }; } },
  });
  obj.refresh = () => calls.push({ refresh: true });
  await obj.saveTagDescription({ id: 7, name: 't7' }, '新描述');

  assert.equal(calls[0].url, '/api/tags/7');
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0].body)), { tag_name: 't7', description: '新描述' });
  assert.ok(calls.some((c) => c.refresh));
});

test('hovering a collapsed node while dragging expands it after the delay', () => {
  const { obj, timers } = loadTagPage();
  obj.collapsed = { 5: true };
  obj._scheduleExpand(5);
  assert.equal(timers.length, 1);
  assert.equal(timers[0].ms, 500);
  timers[0].fn();
  assert.equal(obj.collapsed[5], undefined, 'node should be expanded after the hover delay');
});

test('the flat-view edit modal prefills the description from desc', () => {
  let shown = null;
  const { obj } = loadTagPage({
    Modal: { show: (opts) => { shown = opts; } },
  });
  obj.allTags = () => [];
  obj.parentOf = () => '';
  obj.editFlatTag({ id: 3, name: 't3', desc: '已有描述', cid: 1 });

  const field = shown.fields.find((f) => f.name === 'description');
  assert.equal(field.value, '已有描述');
});

// 平铺视图的 refresh 只拿当前页，父标签联想必须用整份索引，否则新增/改名后
// 还会弹出上一版树里的旧标签。
test('flat view autocomplete prefers the full tag index over the stale tree', () => {
  const { obj } = loadTagPage();
  obj.tree = [node(1, 1)];
  obj.tagIndex = [{ id: 9, name: 't9', path: 't9', cat: 'B', cid: 2 }];

  const tags = obj.allTags();
  assert.deepEqual(tags.map((t) => t.id), [9]);
  assert.deepEqual(obj.parentTagChoices().map((t) => t.id), [9]);
});

test('loadTagIndex asks the flat all-tags endpoint', async () => {
  let calls = 0;
  const { obj } = loadTagPage({
    API: {
      loadAllTagsSafe: async () => {
        calls++;
        return [{ id: 1, name: 'a', path: 'a', cat: 'A', cid: 1 }];
      },
    },
  });
  await obj.loadTagIndex();
  assert.equal(calls, 1);
  assert.deepEqual(obj.tagIndex.map((t) => t.id), [1]);
});

test('the edit modal sends the parent tag name, not its full path', () => {
  const { obj } = loadTagPage();
  assert.equal(obj.parentOf({ path: 'A / B / C', name: 'C' }), 'B');
  assert.equal(obj.parentOf({ path: 'A / C', name: 'C' }), 'A');
  assert.equal(obj.parentOf({ path: 'C', name: 'C' }), '');
});

/* ── 分类侧栏：行内改名 / 新建 / 删除 / 详情卡描述 ── */

function loadCategoryPage(extra = {}) {
  const { obj } = loadTagPage(extra);
  obj.$nextTick = (fn) => fn();
  return obj;
}

test('an unchanged rename commits nothing, a trimmed one PUTs and reloads', async () => {
  const puts = [], gets = [];
  let refreshes = 0;
  const obj = loadCategoryPage({
    API: {
      put: async (url, body) => { puts.push({ url, body }); return { ok: true }; },
      get: async (url) => { gets.push(url); return { ok: true, items: [{ id: 4, name: '拍摄参数', desc: '' }] }; },
    },
  });
  obj.refresh = () => { refreshes++; };
  obj.categories = [{ id: 4, name: '拍摄参数', desc: '' }];

  obj.startRenameCategory({ id: 4, name: '拍摄参数' });
  await obj.commitRenameCategory({ id: 4, name: '拍摄参数' });
  assert.deepEqual(puts, []);
  assert.equal(obj.editingCatID, null);

  obj.categories = [{ id: 4, name: '拍摄', desc: '' }];
  obj.startRenameCategory({ id: 4, name: '拍摄' });
  obj.editingCatName = '  拍摄参数  ';
  await obj.commitRenameCategory({ id: 4, name: '拍摄' });
  assert.equal(puts[0].url, '/api/categories/4');
  assert.deepEqual(JSON.parse(JSON.stringify(puts[0].body)), { name: '拍摄参数' });
  assert.ok(gets.includes('/api/categories?all=1'));
  assert.equal(refreshes, 1);
});

test('a blank inline add is silent, a real one POSTs and selects the new category', async () => {
  const posts = [], selected = [];
  const obj = loadCategoryPage({
    API: {
      post: async (url, body) => { posts.push({ url, body }); return { ok: true }; },
      get: async () => ({ ok: true, items: [{ id: 9, name: '版本v2', desc: '' }] }),
    },
  });
  obj.refresh = () => {};
  obj.selectCategory = (id) => { selected.push(id); };
  obj.categories = [];

  obj.startAddCategory();
  obj.newCategoryName = '   ';
  await obj.commitAddCategory();
  assert.deepEqual(posts, []);
  assert.equal(obj.addingCategory, false);

  obj.startAddCategory();
  obj.newCategoryName = ' 版本v2 ';
  await obj.commitAddCategory();
  assert.equal(posts[0].url, '/api/categories');
  assert.deepEqual(JSON.parse(JSON.stringify(posts[0].body)), { name: '版本v2' });
  assert.deepEqual(selected, [9]);
});

test('removing a category drops the filter and the pending add-form category', async () => {
  let refreshes = 0;
  const obj = loadCategoryPage({
    API: { get: async () => ({ ok: true, items: [{ id: 1, name: 'A', desc: '' }] }) },
  });
  obj.refresh = () => { refreshes++; };
  obj.categories = [{ id: 1, name: 'A', desc: '' }, { id: 2, name: 'B', desc: '' }];
  obj.category = '2';
  obj.addCategoryID = '2';
  obj.editingCatID = 2;

  await obj.afterCategoryRemoved(2);
  assert.equal(obj.category, '');
  assert.equal(obj.addCategoryID, '');
  assert.equal(obj.editingCatID, null);
  assert.equal(obj.categories.length, 1);
  assert.equal(refreshes, 1);
});

test('the category description save throws on failure and reloads without refreshing the list', async () => {
  const puts = [];
  let ok = false, refreshes = 0;
  const obj = loadCategoryPage({
    API: {
      put: async (url, body) => { puts.push({ url, body }); return { ok }; },
      get: async () => ({ ok: true, items: [{ id: 1, name: 'A', desc: '新描述' }] }),
    },
  });
  obj.refresh = () => { refreshes++; };
  obj.categories = [{ id: 1, name: 'A', desc: '' }];
  obj.category = '1';

  await assert.rejects(() => obj.saveCategoryDesc('x'));

  ok = true;
  await obj.saveCategoryDesc('  新描述  ');
  assert.deepEqual(JSON.parse(JSON.stringify(puts[1].body)), { name: 'A', description: '新描述' });
  assert.equal(obj.categories[0].desc, '新描述');
  assert.equal(refreshes, 0);
});
