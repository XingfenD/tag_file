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

/* ── 事件委托单源（住在 pages/tag/main.js）── */
const fakeRoot = () => {
  const listeners = {};
  return {
    addEventListener: (evt, fn) => { (listeners[evt] = listeners[evt] || []).push(fn); },
    fire: (evt, e) => (listeners[evt] || []).forEach((fn) => fn(e)),
  };
};
const elWith = (action) => ({ getAttribute: (k) => (k === 'data-action' ? action : null) });

test('delegate dispatches by data-action and ignores misses', () => {
  const { sandbox } = loadTagPage();
  const root = fakeRoot();
  const hits = [];
  sandbox.delegate(root, 'click', {
    retry: (el, e) => hits.push(['retry', el, e]),
  });
  const e1 = { target: { closest: () => elWith('retry') }, preventDefault: () => {} };
  root.fire('click', e1);
  assert.equal(hits.length, 1);
  assert.equal(hits[0][1].getAttribute('data-action'), 'retry');
  assert.equal(hits[0][2], e1);
  root.fire('click', { target: { closest: () => null } });
  root.fire('click', { target: { closest: () => elWith('nope') }, preventDefault: () => {} });
  assert.equal(hits.length, 1);
});
