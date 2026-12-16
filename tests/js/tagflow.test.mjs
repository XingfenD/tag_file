import assert from 'node:assert/strict';
import test from 'node:test';
import { createFakeDocument, loadCore, mountAlpine } from './helpers.mjs';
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

const node = (id, cid, children, name, path) => {
  const n = { tag: { id, name: name || ('t' + id), cid, path: path || ('t' + id) } };
  if (children) n.children = children;
  return n;
};

test('drop zones slide out only while a tag drag is in flight', () => {
  let captured = null;
  const { obj } = loadTagPage({
    createTargetDrag: (_wrap, opts) => {
      captured = opts;
      return { destroy: () => {} };
    },
  });
  obj.$el = { querySelector: () => ({}) };
  obj.initDrag();
  assert.equal(obj.dragging, false);

  const item = {
    getAttribute: (k) => (k === 'data-tag-id' ? '1' : 't1'),
    contains: () => false,
  };
  captured.onStart(item);
  assert.equal(obj.dragging, true, 'drag start arms the drop zones');
  captured.onEnd(item, null, { cancelled: true });
  assert.equal(obj.dragging, false, 'drag end retracts the drop zones');
});

// 折叠由类名驱动：子树常驻 DOM，renderTree 建树后由 syncCollapsedDom 映射 .collapsed。
test('collapsed subtrees stay in the DOM and collapse is class-driven', () => {
  const doc = createFakeDocument();
  const rootUl = doc.createElement('ul');
  rootUl.className = 'tree-root';
  doc.body.appendChild(rootUl);
  const { obj } = loadTagPage({ document: doc });
  obj.$refs = { treeRoot: rootUl };
  obj.tree = [node(1, 1, [node(2, 1)])];
  obj.collapsed = { 1: true };
  obj.renderTree();

  const li1 = rootUl.querySelector('.tag-tree-node[data-tag-id="1"]');
  const li2 = rootUl.querySelector('.tag-tree-node[data-tag-id="2"]');
  assert.ok(li1 && li2, 'subtree is rendered even when collapsed');
  assert.equal(li1.classList.contains('collapsed'), true);

  obj.collapsed = {};
  obj.syncCollapsedDom();
  assert.equal(li1.classList.contains('collapsed'), false);
  assert.equal(rootUl.querySelector('.tag-tree-node[data-tag-id="2"]'), li2, 'toggling collapse reuses DOM nodes');
});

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

test('the edit modal prefills the description from desc', () => {
  let shown = null;
  const { obj } = loadTagPage({
    Modal: { show: (opts) => { shown = opts; } },
  });
  obj.allTags = () => [];
  obj.parentOf = () => '';
  obj.editTag({ id: 3, name: 't3', desc: '已有描述', cid: 1 });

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

/* ── 分类侧栏：行内改名 / 新建 / 删除 ── */

test('an unchanged rename commits nothing; a failed one keeps the draft; success reloads and refreshes', async () => {
  const puts = [], gets = [];
  let refreshes = 0, failPut = false;
  const { obj } = loadTagPage({
    API: {
      put: async (url, body) => { puts.push({ url, body }); return failPut ? { ok: false, msg: '名称已存在' } : { ok: true }; },
      get: async (url) => { gets.push(url); return { ok: true, items: [{ id: 4, name: '拍摄参数', desc: '' }] }; },
    },
  });
  obj.catEditor.page = obj;
  obj.refresh = () => { refreshes++; };
  obj.categories = [{ id: 4, name: '拍摄参数', desc: '' }];

  obj.catEditor.startRename({ id: 4, name: '拍摄参数' });
  assert.equal(obj.catEditor.editing, 4);
  await obj.catEditor.commitRename({ id: 4, name: '拍摄参数' });
  assert.deepEqual(puts, []);
  assert.equal(obj.catEditor.editing, null);

  obj.categories = [{ id: 4, name: '拍摄', desc: '' }];
  obj.catEditor.startRename({ id: 4, name: '拍摄' });
  obj.catEditor.draft = '  拍摄参数  ';
  failPut = true;
  await obj.catEditor.commitRename({ id: 4, name: '拍摄' });
  assert.equal(puts[0].url, '/api/categories/4');
  assert.deepEqual(JSON.parse(JSON.stringify(puts[0].body)), { name: '拍摄参数' });
  assert.equal(obj.catEditor.editing, 4, 'a failed commit keeps the row open with its draft');
  assert.equal(obj.catEditor.draft, '  拍摄参数  ');

  failPut = false;
  await obj.catEditor.commitRename({ id: 4, name: '拍摄' });
  assert.ok(gets.includes('/api/categories'));
  assert.equal(refreshes, 1);
  assert.equal(obj.catEditor.editing, null);
});

test('a blank inline add is silent, a real one POSTs and selects the id the server returns', async () => {
  const posts = [], selected = [];
  const { obj } = loadTagPage({
    API: {
      post: async (url, body) => { posts.push({ url, body }); return { ok: true, id: 9 }; },
    },
  });
  obj.catEditor.page = obj;
  obj.selectCategory = (id) => { selected.push(id); };
  obj.categories = [];

  obj.catEditor.startAdd();
  obj.catEditor.newName = '   ';
  await obj.catEditor.commitAdd();
  assert.deepEqual(posts, []);
  assert.equal(obj.catEditor.adding, false);

  obj.catEditor.startAdd();
  obj.catEditor.newName = ' 版本v2 ';
  await obj.catEditor.commitAdd();
  assert.equal(posts[0].url, '/api/categories');
  assert.deepEqual(JSON.parse(JSON.stringify(posts[0].body)), { name: '版本v2' });
  assert.deepEqual(selected, [9]);
  assert.deepEqual(JSON.parse(JSON.stringify(obj.categories)), [{ id: 9, name: '版本v2', desc: '' }]);
});

test('removing a category drops the filter and the pending add-form category', async () => {
  let refreshes = 0;
  const { obj } = loadTagPage({
    API: { get: async () => ({ ok: true, items: [{ id: 1, name: 'A', desc: '' }] }) },
  });
  obj.refresh = () => { refreshes++; };
  obj.categories = [{ id: 1, name: 'A', desc: '' }, { id: 2, name: 'B', desc: '' }];
  obj.category = '2';
  obj.addCategoryID = '2';
  obj.catEditor.editing = 2;

  await obj.afterCategoryRemoved(2);
  assert.equal(obj.category, '');
  assert.equal(obj.addCategoryID, '');
  assert.equal(obj.catEditor.editing, null);
  assert.equal(obj.categories.length, 1);
  assert.equal(refreshes, 1);
});

/* ── 拖拽移动：本地树数据与 DOM ── */

function fakeTagDom() {
  const doc = createFakeDocument();
  const root = doc.createElement('div');
  const host = doc.createElement('div');
  host.id = 'tag-list-wrap';
  const rootUl = doc.createElement('ul');
  rootUl.className = 'tree-root';
  host.appendChild(rootUl);
  root.appendChild(host);
  doc.body.appendChild(root);
  return { doc, root, host, rootUl };
}

function watchTagTree(obj, dom) {
  const window = { Element: class {}, ShadowRoot: class {} };
  // 只启用 Alpine 的响应式引擎，页面挂载由测试控制。
  const runtime = loadCore(['../../vendor/alpinejs.min.js'], {
    window, document: dom.doc, MutationObserver: class {}, queueMicrotask() {},
  });
  runtime.queueMicrotask = queueMicrotask;
  const { reactive, watch } = window.Alpine;
  const state = reactive({ tree: obj.tree, categories: obj.categories, collapsed: obj.collapsed, valuesMap: obj.valuesMap });
  for (const key of Object.keys(state)) {
    Object.defineProperty(obj, key, { get: () => state[key], set: value => { state[key] = value; } });
  }
  obj.$el = dom.root;
  obj.$refs = { treeRoot: dom.rootUl };
  obj.$nextTick = window.Alpine.nextTick;
  obj.$watch = (key, callback) => watch(() => obj[key], callback);
  obj.loadInitial = () => {};
  obj.init();
  obj.renderTree();
}

test('tree refresh reuses nodes across parents and updates only changed rows', async () => {
  const dom = fakeTagDom();
  const { obj } = loadTagPage({ document: dom.doc });
  obj.tree = [node(1, 1), node(2, 1, [node(3, 1)])];
  watchTagTree(obj, dom);
  const [a, b] = dom.rootUl.children;
  const row = a.firstElementChild;
  const c = b.querySelector('li[data-tag-id]');
  obj.tree = [node(1, 1, [node(3, 1, null, 'new'), node(4, 1)])];
  await obj.$nextTick();
  assert.equal(dom.rootUl.children.length, 1);
  assert.equal(a.firstElementChild, row);
  assert.equal(a.querySelector('li[data-tag-id]'), c);
  assert.ok(c.textContent.includes('new'));
  assert.equal(obj.nodeOf(c).name, 'new');
  assert.equal(obj.tagByID(2), null);
  assert.ok(obj.tagByID(4));
  obj.valuesMap = { 3: [{ value: 'abc' }] };
  await obj.$nextTick();
  assert.ok(c.querySelector('[data-value="abc"]'));
  assert.equal(a.firstElementChild, row);
});

test('dropping on the existing parent or root sends no update', async () => {
  const dom = fakeTagDom();
  const puts = [];
  const { obj } = loadTagPage({
    document: dom.doc,
    API: { put: async (...args) => { puts.push(args); return { ok: true }; } },
  });
  obj.tree = [node(1, 1, [node(2, 1)])];
  watchTagTree(obj, dom);
  const parent = dom.rootUl.firstElementChild;
  const child = parent.querySelector('li[data-tag-id]');
  obj.onDragEnd(parent, { type: 'zone', el: { id: 'drag-root-zone' } });
  obj.onDragEnd(child, { type: 'item', el: parent });
  await obj.$nextTick();
  assert.equal(puts.length, 0);
  obj.onDragEnd(child, { type: 'zone', el: { id: 'drag-root-zone' } });
  await obj.$nextTick();
  assert.equal(puts.length, 1);
  assert.equal(dom.rootUl.children[1], child);
});

test('sibling reorder, insertion and deletion retain surviving elements', async () => {
  const dom = fakeTagDom();
  const { obj } = loadTagPage({ document: dom.doc });
  obj.tree = [1, 2, 3].map(id => node(id, 1));
  watchTagTree(obj, dom);
  const [a, b, c] = dom.rootUl.children;
  obj.tree = [3, 4, 1].map(id => node(id, 1));
  await obj.$nextTick();
  const siblings = dom.rootUl.children;
  assert.equal(siblings.length, 3);
  assert.equal(siblings[0], c);
  assert.equal(siblings[1].getAttribute('data-tag-id'), '4');
  assert.equal(siblings[2], a);
  assert.equal(b.parentNode, null);
  obj.tree = [node(2, 1)];
  await obj.$nextTick();
  assert.notEqual(dom.rootUl.firstElementChild, b);
});

test('hidden branches retain collapse until a refresh confirms a leaf', async () => {
  const dom = fakeTagDom();
  const { obj } = loadTagPage({ document: dom.doc });
  const branch = () => node(1, 1, [node(2, 1)]);
  obj.tree = [branch()];
  obj.collapsed = { 1: true };
  watchTagTree(obj, dom);
  const original = dom.rootUl.firstElementChild;
  obj.tree = [];
  await obj.$nextTick();
  assert.equal(obj.collapsed[1], true);
  obj.tree = [branch()];
  await obj.$nextTick();
  const parent = dom.rootUl.firstElementChild;
  assert.notEqual(parent, original);
  assert.equal(obj.collapsed[1], true);
  obj.tree = [node(1, 1)];
  await obj.$nextTick();
  assert.equal(obj.collapsed[1], undefined);
  obj.tree = [branch()];
  await obj.$nextTick();
  assert.equal(obj.collapsed[1], undefined);
});

test('refresh during drag preserves the source across moves and row updates', async () => {
  const dom = fakeTagDom();
  let drag;
  const { obj } = loadTagPage({
    document: dom.doc,
    createTargetDrag: (_, opts) => { drag = opts; return { destroy() {} }; },
  });
  const branch = name => node(3, 1, [node(4, 1)], name);
  obj.tree = [node(1, 1, [branch('old')]), node(2, 1)];
  obj.categories = [{ id: 1, name: 'alpha' }];
  obj.valuesMap = { 3: [{ value: 'x' }, { value: 'y' }, { value: 'z' }] };
  watchTagTree(obj, dom);
  const [a, b] = dom.rootUl.children;
  const source = a.querySelector('li[data-tag-id="3"]');
  drag.onStart(source);
  obj.tree = [node(1, 1), node(2, 1, [branch('new')])];
  obj.categories = [{ id: 1, name: 'beta' }];
  obj.valuesMap = { 3: [{ value: 'y' }, { value: 'x' }, { value: 'w' }] };
  obj.collapsed = { 3: true };
  await obj.$nextTick();
  assert.equal(b.querySelector('li[data-tag-id="3"]'), source);
  assert.ok(source.textContent.includes('new'));
  assert.ok(source.textContent.includes('beta'));
  assert.deepEqual(source.querySelectorAll('[data-value]').map(el => el.getAttribute('data-value')), ['y', 'x', 'w']);
  assert.equal(obj.collapsed[3], true);
  obj.tree = [node(1, 1, [branch('new')]), node(2, 1)];
  await obj.$nextTick();
  assert.equal(a.querySelector('li[data-tag-id="3"]'), source);
  assert.equal(obj.dragging, true);
  const moves = [];
  obj.doDragMove = (...args) => moves.push(args);
  drag.onEnd(source, { type: 'item', el: b });
  assert.deepEqual(moves, [[3, 'new', 't2', 2]]);
});

test('drag moves preserve subtree identity, paths and sibling order without reloading', async () => {
  const puts = [];
  let gets = 0;
  let refreshes = 0;
  const dom = fakeTagDom();
  const { obj } = loadTagPage({
    API: {
      put: async (url, body) => { puts.push({ url, body }); return { ok: true, msg: '标签已移动' }; },
      get: async () => { gets++; return { ok: true }; },
    },
    document: dom.doc,
  });
  obj.categories = [{ id: 1, name: '分类' }];
  obj.tree = [
    node(1, 1, [node(3, 1, [node(6, 1, null, 'F', 'A / C / F')], 'C', 'A / C')], 'A', 'A'),
    node(2, 1, [], 'B', 'B'),
    node(7, 1, null, 'D', 'D'),
  ];
  watchTagTree(obj, dom);
  const nodeA = dom.rootUl.querySelector('li[data-tag-id="1"]');
  const nodeB = dom.rootUl.querySelector('li[data-tag-id="2"]');
  const nodeC = dom.rootUl.querySelector('li[data-tag-id="3"]');
  const nodeF = dom.rootUl.querySelector('li[data-tag-id="6"]');

  obj.refresh = () => { refreshes++; return Promise.resolve(); };
  obj.collapsed = { 1: true };
  obj.syncCollapsedDom();

  await obj.doDragMove(3, 'C', 'B', 2);
  await obj.$nextTick();

  assert.equal(puts.length, 1);
  assert.equal(gets, 0);
  assert.equal(refreshes, 0, 'a successful move must not trigger a list reload');
  assert.equal((obj.tree.find((n) => n.tag.id === 1).children || []).length, 0);
  const b = obj.tree.find((n) => n.tag.id === 2);
  assert.deepEqual(b.children.map((n) => n.tag.id), [3]);
  assert.equal(b.children[0].tag.path, 'B / C');
  assert.equal(b.children[0].children[0].tag.path, 'B / C / F');
  assert.equal(obj.tagIndex.find((t) => t.id === 6).path, 'B / C / F');
  assert.equal(obj.nodeOf(nodeC).path, 'B / C');
  assert.equal(obj.nodeOf(nodeF).path, 'B / C / F');

  // 源父级失去最后一个子节点：子树从界面移除并清掉失效折叠态。
  assert.equal(nodeA.querySelector('li[data-tag-id]'), null);
  assert.equal(obj.collapsed[1], undefined);
  // 目标父级首次获得子节点：节点移动到目标父级下。
  const bList = nodeC.parentNode;
  assert.equal(bList.children[0], nodeC);
  assert.equal(nodeC.closest('[data-tag-id="2"]'), nodeB);

  // 目标已有子节点：复用子列表，新节点按排序插到末位/中间。
  await obj.doDragMove(7, 'D', 'B', 2);
  await obj.$nextTick();
  assert.equal(nodeC.parentNode, bList);
  assert.deepEqual(bList.children.map((el) => el.getAttribute('data-tag-id')), ['3', '7']);

  await obj.doDragMove(1, 'A', 'B', 2);
  await obj.$nextTick();
  assert.equal(nodeC.parentNode, bList);
  assert.deepEqual(bList.children.map((el) => el.getAttribute('data-tag-id')), ['1', '3', '7']);

  // 移回顶级：从子列表摘出并按根路径排序插入根列表，目标仍保留子级不降级。
  await obj.doDragMove(3, 'C', '', 0);
  await obj.$nextTick();
  assert.equal(refreshes, 0);
  assert.deepEqual(dom.rootUl.children.map((el) => el.getAttribute('data-tag-id')), ['2', '3']);
  assert.equal(nodeC.parentNode, dom.rootUl);
  assert.deepEqual(bList.children.map((el) => el.getAttribute('data-tag-id')), ['1', '7']);
  assert.deepEqual(obj.tree.map((n) => n.tag.id), [2, 3]);
  const c = obj.tree.find((n) => n.tag.id === 3);
  assert.equal(c.tag.path, 'C');
  assert.equal(c.children[0].tag.path, 'C / F');
  assert.equal(obj.tagIndex.find((t) => t.id === 6).path, 'C / F');
  assert.equal(obj.nodeOf(nodeC).path, 'C');
});

test('a failed drag move leaves the local tree untouched', async () => {
  let refreshes = 0;
  const { obj } = loadTagPage({
    API: { put: async () => ({ ok: false, msg: '名称已存在' }) },
  });
  obj.tree = [node(1, 1, null, 'A', 'A'), node(2, 1, null, 'B', 'B')];
  obj.refresh = () => { refreshes++; };
  const before = JSON.stringify(obj.tree);

  await obj.doDragMove(1, 'A', 'B', 2);

  assert.equal(JSON.stringify(obj.tree), before);
  assert.equal(refreshes, 0);
});

test('a move whose local target cannot be located falls back to a silent refresh', async () => {
  let refreshArg = null;
  const { obj } = loadTagPage({
    API: { put: async () => ({ ok: true, msg: '标签已移动' }) },
  });
  obj.tree = [node(1, 1, null, 'A', 'A')];
  obj.refresh = (silent) => { refreshArg = silent; return Promise.resolve(); };

  await obj.doDragMove(1, 'A', 'Missing', 99);

  assert.equal(refreshArg, true);
});

test('a missing DOM node is restored from the tree after a move', async () => {
  const dom = fakeTagDom();
  const { obj } = loadTagPage({
    document: dom.doc,
    API: { put: async () => ({ ok: true }) },
  });
  obj.tree = [node(1, 1), node(2, 1)];
  watchTagTree(obj, dom);
  const [a, b] = dom.rootUl.children;
  dom.rootUl.removeChild(a);
  obj.refresh = () => assert.fail('unexpected reload');
  await obj.doDragMove(1, 't1', 't2', 2);
  await obj.$nextTick();
  assert.equal(b.querySelector('li[data-tag-id="1"]'), a);
});

test('initDrag mounts one delegated controller, cleans up on re-init and destroy, and forwards drops', () => {
  const destroyed = [];
  const mounted = [];
  const moved = [];
  const wrap = { id: 'tag-list-wrap' };
  const { obj } = loadTagPage({
    createTargetDrag: (el, opts) => {
      const idx = mounted.length;
      const ctrl = { el, opts, destroy: () => destroyed.push(idx) };
      mounted.push(ctrl);
      return ctrl;
    },
  });
  obj.$el = { querySelector: (sel) => (sel === '#tag-list-wrap' ? wrap : null) };
  obj.tree = [node(3, 1, null, 'C', 'C'), node(2, 1, null, 'B', 'B'), node(4, 2, null, 'D', 'D')];
  obj.doDragMove = (...args) => moved.push(args);

  obj.initDrag();
  assert.equal(mounted.length, 1);
  assert.equal(mounted[0].el, wrap);

  const makeNode = (id) => {
    const classes = new Set();
    return {
      getAttribute: (k) => (k === 'data-tag-id' ? String(id) : null),
      contains: () => false,
      classList: { add: (c) => classes.add(c), remove: (c) => classes.delete(c), contains: (c) => classes.has(c) },
    };
  };
  const src = makeNode(3);
  const dst = makeNode(2);
  const otherCat = makeNode(4);

  mounted[0].opts.onHover({ type: 'item', el: otherCat }, src);
  assert.equal(otherCat.classList.contains('drag-target-invalid'), true);
  mounted[0].opts.onHover({ type: 'item', el: dst }, src);
  assert.equal(otherCat.classList.contains('drag-target-invalid'), false);
  assert.equal(dst.classList.contains('drag-target-invalid'), false);

  mounted[0].opts.onEnd(src, { type: 'item', el: dst });
  mounted[0].opts.onEnd(src, { type: 'item', el: otherCat });
  mounted[0].opts.onEnd(src, { type: 'zone', el: { id: 'drag-root-zone' } });
  assert.deepEqual(moved, [
    [3, 'C', 'B', 2],
  ]);

  obj.initDrag();
  assert.deepEqual(destroyed, [0]);
  assert.equal(mounted.length, 2);

  obj.destroy();
  obj.destroy();
  assert.deepEqual(destroyed, [0, 1]);
});
