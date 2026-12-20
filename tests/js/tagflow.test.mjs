import assert from 'node:assert/strict';
import test from 'node:test';
import { fire, mountPage } from './helpers.mjs';

const node = (id, cid, children, name, path) => {
  const n = { tag: { id, name: name || ('t' + id), cid, path: path || ('t' + id), parent_id: 0 } };
  if (children) {
    n.children = children;
    children.forEach((child) => { child.tag.parent_id = id; });
  }
  return n;
};

function buildTagPageTemplate(doc) {
  const root = doc.createElement('div');
  const zone = doc.createElement('div');
  zone.setAttribute('id', 'drag-root-zone');
  zone.className = 'drop-zone';
  root.appendChild(zone);
  const wrap = doc.createElement('div');
  wrap.setAttribute('id', 'tag-list-wrap');
  wrap.setAttribute('x-ref', 'tagListWrap');
  const ul = doc.createElement('ul');
  ul.className = 'tree-root';
  ul.setAttribute('x-ref', 'treeRoot');
  wrap.appendChild(ul);
  root.appendChild(wrap);
  return root;
}

/* tree/categories/values 可以传函数：请求时再取值，用例中途改数据后 refresh() 即生效。 */
function categoryCounts(nodes) {
  const counts = {};
  const walk = (list) => {
    (list || []).forEach((n) => {
      counts[n.tag.cid] = (counts[n.tag.cid] || 0) + 1;
      walk(n.children);
    });
  };
  walk(nodes);
  return counts;
}

function mountTagPage({ tree = [], categories = [{ id: 1, name: 'A' }], values = {}, stubs = {}, core = ['utils.js', 'paged.js'] } = {}) {
  const requests = [];
  const { API: apiOverrides, ...globals } = stubs;
  const read = (v) => (typeof v === 'function' ? v() : v);
  const API = {
    get: async (url) => {
      requests.push(url);
      if (url === '/api/categories') return { ok: true, items: read(categories) };
      if (url.startsWith('/api/tags/values/batch')) return { ok: true, values: read(values) };
      if (url.startsWith('/api/tags?')) {
        const q = new URLSearchParams(url.slice(url.indexOf('?') + 1));
        const all = read(tree);
        if (q.get('view') === 'flat') {
          return { ok: true, view: 'flat', items: [], pagination: { total_pages: 1 }, category_counts: categoryCounts(all) };
        }
        const cid = q.get('category_id');
        return {
          ok: true, view: 'tree',
          tree: cid ? all.filter((n) => String(n.tag.cid) === cid) : all,
          category_counts: categoryCounts(all),
        };
      }
      throw new Error('unexpected request ' + url);
    },
    put: async () => ({ ok: true }),
    post: async () => ({ ok: true }),
    del: async () => ({ ok: true }),
    ...apiOverrides,
  };
  return mountPage(TAG_SCRIPTS, {
    core,
    xData: 'tagPage()',
    build: buildTagPageTemplate,
    stubs: { API, createTargetDrag: () => ({ destroy() {} }), ...globals },
  }).then((m) => ({ ...m, requests }));
}

const TAG_SCRIPTS = ['pages/tag/tree-model.js', 'pages/tag/tree-renderer.js', 'pages/tag/tag-data.js', 'pages/tag/main.js'];

const treeGets = (requests) => requests.filter((u) => u.startsWith('/api/tags?')).length;

test('drop zones slide out only while a tag drag is in flight', async () => {
  const mounted = [];
  const { root, data } = await mountTagPage({
    tree: [node(1, 1)],
    stubs: { createTargetDrag: (_wrap, opts) => { mounted.push(opts); return { destroy() {} }; } },
  });
  assert.equal(data.dragging, false);

  const item = root.querySelector('.tag-tree-node');
  mounted[0].onStart(item);
  assert.equal(data.dragging, true, 'drag start arms the drop zones');

  mounted[0].onEnd(item, null, { cancelled: true });
  assert.equal(data.dragging, false, 'drag end retracts the drop zones');
});

// 折叠由类名驱动：子树常驻 DOM，首次加载折叠全部分支，真实点击只切换类名。
test('collapsed subtrees stay in the DOM and collapse is class-driven', async () => {
  const { root, settle } = await mountTagPage({ tree: [node(1, 1, [node(2, 1)])] });

  const li1 = root.querySelector('.tag-tree-node[data-tag-id="1"]');
  const li2 = root.querySelector('.tag-tree-node[data-tag-id="2"]');
  assert.ok(li1 && li2, 'subtree is rendered even when collapsed');
  assert.equal(li1.classList.contains('collapsed'), true);

  fire(li1.querySelector('[data-action="toggle-collapse"]'), 'click');
  await settle();

  assert.equal(li1.classList.contains('collapsed'), false);
  assert.equal(root.querySelector('.tag-tree-node[data-tag-id="2"]'), li2, 'toggling collapse reuses DOM nodes');
});

// 选中某个分类后，侧栏其余分类的计数不能被过滤后的树清零。
test('sidebar counts come from the unfiltered totals, not the filtered tree', async () => {
  const { data, requests, settle } = await mountTagPage({
    tree: [node(1, 1, [node(2, 1)]), node(3, 2)],
    categories: [{ id: 1, name: 'A' }, { id: 2, name: 'B' }],
  });
  const treeGetsBefore = requests.filter((u) => u.startsWith('/api/tags?view=tree')).length;

  data.selectCategory(2);
  await settle(5);

  assert.equal(data.tree.length, 1, 'the list only carries the selected category');
  assert.equal(requests.filter((u) => u.startsWith('/api/tags?view=tree')).length, treeGetsBefore + 1);
  const items = data.sidebarItems;
  assert.equal(items.find((i) => i.id === '').count, 3);
  assert.equal(items.find((i) => i.id === 1).count, 2);
  assert.equal(items.find((i) => i.id === 2).count, 1);
});

test('destroy during category load does not start the tag list request', async () => {
  let resolveCategories;
  const requests = [];
  const API = {
    get: (url) => {
      requests.push(url);
      if (url === '/api/categories') return new Promise((resolve) => { resolveCategories = resolve; });
      if (url.startsWith('/api/tags/values/batch')) return Promise.resolve({ ok: true, values: {} });
      if (url.startsWith('/api/tags?')) {
        return Promise.resolve({ ok: true, view: 'tree', tree: [], category_counts: {} });
      }
      throw new Error('unexpected request ' + url);
    },
    loadAllTagsSafe: async () => [],
  };
  const { data, settle } = await mountTagPage({ stubs: { API } });
  assert.ok(resolveCategories, 'initial category request is pending');

  data.destroy();
  resolveCategories({ ok: true, items: [{ id: 1, name: 'A' }] });
  await settle(5);

  assert.deepEqual(requests, ['/api/categories']);
  assert.deepEqual(Array.from(data.categories), []);

  await data.reloadCategories();
  assert.deepEqual(requests, ['/api/categories'], 'a destroyed page starts no category request');
});

function pendingCategoryAPI() {
  const pendingCategories = [];
  const pendingTags = [];
  const API = {
    get: (url) => {
      if (url === '/api/categories') return new Promise((resolve) => { pendingCategories.push(resolve); });
      if (url.startsWith('/api/tags?')) return new Promise((resolve) => { pendingTags.push(resolve); });
      if (url.startsWith('/api/tags/values/batch')) return Promise.resolve({ ok: true, values: {} });
      throw new Error('unexpected request ' + url);
    },
    loadAllTagsSafe: async () => [],
  };
  return { API, pendingCategories, pendingTags };
}

test('the latest category reload wins over older responses returning out of order', async () => {
  const { API, pendingCategories, pendingTags } = pendingCategoryAPI();
  const { data, settle } = await mountTagPage({ stubs: { API } });
  pendingCategories[0]({ ok: true, items: [{ id: 1, name: 'A' }] });
  await settle(5);
  pendingTags[0]({ ok: true, view: 'tree', tree: [], category_counts: {} });
  await settle();

  const older = data.reloadCategories();
  const newer = data.reloadCategories();
  pendingCategories[2]({ ok: true, items: [{ id: 2, name: 'B' }] });
  await newer;
  assert.deepEqual(Array.from(data.categories), [{ id: 2, name: 'B' }]);

  pendingCategories[1]({ ok: true, items: [{ id: 1, name: 'A' }] });
  await older;
  assert.deepEqual(Array.from(data.categories), [{ id: 2, name: 'B' }]);
});

test('a stale category response does not end the sidebar loading state of a newer request', async () => {
  const { API, pendingCategories, pendingTags } = pendingCategoryAPI();
  const { data, settle } = await mountTagPage({ stubs: { API } });
  assert.equal(data.catsLoading, true);

  const newer = data.reloadCategories();
  pendingCategories[0]({ ok: true, items: [{ id: 1, name: 'A' }] });
  await settle(5);
  assert.deepEqual(Array.from(data.categories), []);
  assert.equal(data.catsLoading, true);

  assert.ok(pendingTags[0], 'the tag list starts after the first category response');
  pendingTags[0]({ ok: true, view: 'tree', tree: [], category_counts: {} });
  await settle(5);
  assert.equal(data.catsLoading, true, 'the tag list finishing must not settle the newer category load');

  pendingCategories[1]({ ok: true, items: [{ id: 2, name: 'B' }] });
  await newer;
  assert.deepEqual(Array.from(data.categories), [{ id: 2, name: 'B' }]);
  assert.equal(data.catsLoading, false);
});

test('saving a description inline updates that tag and refreshes', async () => {
  const puts = [];
  const { data, requests, settle } = await mountTagPage({
    tree: [node(7, 1)],
    stubs: { API: { put: async (url, body) => { puts.push({ url, body }); return { ok: true, msg: 'ok' }; } } },
  });
  const getsBefore = treeGets(requests);

  await data.saveTagDescription({ id: 7, name: 't7' }, '新描述');
  await settle();

  assert.equal(puts[0].url, '/api/tags/7');
  assert.deepEqual(JSON.parse(JSON.stringify(puts[0].body)), { description: '新描述' });
  assert.ok(treeGets(requests) > getsBefore, 'the tag list is reloaded after saving');
});

test('the edit modal prefills the description from desc', async () => {
  let shown = null;
  const { data } = await mountTagPage({
    tree: [node(3, 1, null, 't3')],
    stubs: { Modal: { show: (opts) => { shown = opts; } } },
  });

  data.editTag({ id: 3, name: 't3', desc: '已有描述', cid: 1 });

  const field = shown.fields.find((f) => f.name === 'description');
  assert.equal(field.value, '已有描述');
});

// 平铺视图的 refresh 只拿当前页，父标签联想必须用整份索引，否则新增/改名后
// 还会弹出上一版树里的旧标签。
test('flat view autocomplete prefers the full tag index over the stale tree', async () => {
  const { data, settle } = await mountTagPage({
    tree: [node(1, 1)],
    stubs: { API: { loadAllTagsSafe: async () => [{ id: 9, name: 't9', path: 't9', cat: 'B', cid: 2 }] } },
  });

  data.switchView('flat');
  await settle(5);

  assert.deepEqual(data.allTags().map((t) => t.id), [9]);
  assert.deepEqual(data.parentTagChoices().map((t) => t.id), [9]);
});

test('loadTagIndex asks the flat all-tags endpoint once per index until a write invalidates it', async () => {
  let calls = 0;
  const { data, settle } = await mountTagPage({
    stubs: {
      API: {
        loadAllTagsSafe: async () => {
          calls++;
          return [{ id: 1, name: 'a', path: 'a', cat: 'A', cid: 1 }];
        },
      },
    },
  });

  data.switchView('flat');
  await settle(5);
  assert.equal(calls, 1);
  assert.deepEqual(data.tagIndex.map((t) => t.id), [1]);

  data.switchView('flat');
  await settle(5);
  assert.equal(calls, 1, 'flat refreshes reuse the loaded index');

  await data.saveTagDescription({ id: 1, name: 'a' }, 'new desc');
  await settle(5);
  assert.equal(calls, 2, 'a write invalidates the index');
});

test('flat tag rows show a dash for roots and the parent name for children', async () => {
  const flat = [
    { id: 1, name: 'parent', cid: 1, category: 'A', path: 'parent', parent_id: 0 },
    { id: 2, name: 'child', cid: 1, category: 'A', path: 'parent / child', parent_id: 1 },
  ];
  const API = {
    get: async (url) => {
      if (url === '/api/categories') return { ok: true, items: [{ id: 1, name: 'A' }] };
      if (url.startsWith('/api/tags/values/batch')) return { ok: true, values: {} };
      if (url.includes('view=flat&')) return { ok: true, view: 'flat', items: flat, pagination: { total_pages: 1 } };
      return { ok: true, view: 'tree', tree: [] };
    },
    loadAllTagsSafe: async () => flat.map((t) => ({ id: t.id, name: t.name, cid: t.cid, cat: t.category, path: t.path })),
  };
  const { root, data, settle } = await mountPage(TAG_SCRIPTS, {
    core: ['utils.js', 'paged.js', 'components.js', 'stores.js'],
    fixture: 'tag', xData: 'tagPage()',
    stubs: { API, createTargetDrag: () => ({ destroy() {} }) },
  });
  await settle(5);
  data.switchView('flat');
  await settle(8);

  assert.deepEqual(Array.from(root.querySelectorAll('tbody tr')).map((tr) => tr.cells[3].textContent), ['—', 'parent']);
});

/* 编辑弹窗的父级必须来自真实节点：只改描述不能把子标签提升为根，拖拽后要按新父级回填。 */
test('editing a child keeps its parent, and a drag moves the parent it edits against', async () => {
  const puts = [];
  let drag;
  const { root, sandbox, settle } = await mountTagPage({
    core: ['utils.js', 'paged.js', 'stores.js'],
    tree: [
      node(1, 1, [node(2, 1, null, 'child', 'parent / child')], 'parent', 'parent'),
      node(3, 1, null, 'other', 'other'),
    ],
    stubs: {
      createTargetDrag: (_wrap, opts) => { drag = opts; return { destroy() {} }; },
      API: { put: async (url, body) => { puts.push({ url, body }); return { ok: true }; } },
    },
  });
  await settle(5);

  const modal = sandbox.Alpine.store('modal');
  const openEdit = async () => {
    fire(root.querySelector('li[data-tag-id="2"] a[data-action="edit"]'), 'click');
    await settle();
    return modal.fields.find((f) => f.name === 'parent_tag_name');
  };

  let parentField = await openEdit();
  assert.equal(parentField.value, 'parent');
  assert.equal(parentField.pickedId, 1);

  modal.fields.find((f) => f.name === 'description').value = 'new';
  await modal.save();
  await settle(5);
  assert.deepEqual(JSON.parse(JSON.stringify(puts[0].body)), { description: 'new' });

  drag.onEnd(root.querySelector('li[data-tag-id="2"]'), { type: 'item', el: root.querySelector('li[data-tag-id="3"]') });
  await settle(5);

  parentField = await openEdit();
  assert.equal(parentField.value, 'other');
  assert.equal(parentField.pickedId, 3);
});

test('a drag move resolving after a category switch reloads the current category and ends loading', async () => {
  let drag;
  let resolvePut;
  const pendingTags = [];
  const API = {
    get: (url) => {
      if (url === '/api/categories') return Promise.resolve({ ok: true, items: [{ id: 1, name: 'A' }, { id: 2, name: 'B' }] });
      if (url.startsWith('/api/tags/values/batch')) return Promise.resolve({ ok: true, values: {} });
      if (url.startsWith('/api/tags?')) return new Promise((resolve) => { pendingTags.push({ url, resolve }); });
      throw new Error('unexpected request ' + url);
    },
    put: () => new Promise((resolve) => { resolvePut = resolve; }),
    loadAllTagsSafe: async () => [],
  };
  const { root, data, settle } = await mountTagPage({
    tree: [node(1, 1, null, 'parent'), node(2, 1, null, 'child')],
    stubs: {
      API,
      createTargetDrag: (_wrap, opts) => { drag = opts; return { destroy() {} }; },
    },
  });
  pendingTags[0].resolve({
    ok: true, view: 'tree', tree: [node(1, 1, null, 'parent'), node(2, 1, null, 'child')],
    category_counts: { 1: 2 },
  });
  await settle(5);
  assert.equal(data.loading, false);

  drag.onEnd(root.querySelector('li[data-tag-id="2"]'), { type: 'item', el: root.querySelector('li[data-tag-id="1"]') });
  await settle();
  assert.ok(resolvePut, 'the drag PUT is in flight');

  data.selectCategory(2);
  await settle();
  assert.equal(data.loading, true);
  assert.equal(pendingTags.length, 2);

  resolvePut({ ok: true });
  await settle(5);
  assert.equal(pendingTags.length, 3, 'the current category is reloaded after invalidate');
  assert.equal(pendingTags[2].url, '/api/tags?view=tree&category_id=2');
  assert.ok(data.tree.some((n) => n.tag.id === 2), 'the old tree is not moved while the category loads');

  pendingTags[1].resolve({
    ok: true, view: 'tree', tree: [node(7, 2, null, 'other')], category_counts: { 1: 2, 2: 1 },
  });
  await settle();
  assert.equal(data.loading, true, 'a stale category response does not end loading');

  pendingTags[2].resolve({
    ok: true, view: 'tree', tree: [node(7, 2, null, 'other')], category_counts: { 1: 2, 2: 1 },
  });
  await settle(5);
  assert.equal(data.loading, false);
  assert.deepEqual(data.tree.map((n) => n.tag.id), [7]);
});

/* ── 分类侧栏：行内改名 / 新建 / 删除 ── */

test('an unchanged rename commits nothing; a failed one keeps the draft; success reloads and refreshes', async () => {
  const puts = [];
  let failPut = false;
  let categories = [{ id: 4, name: '拍摄参数', desc: '' }];
  const { data, requests, settle } = await mountTagPage({
    categories: () => categories,
    stubs: { API: { put: async (url, body) => { puts.push({ url, body }); return failPut ? { ok: false, msg: '名称已存在' } : { ok: true }; } } },
  });

  data.catEditor.startRename({ id: 4, name: '拍摄参数' });
  assert.equal(data.catEditor.editing, 4);
  await data.catEditor.commitRename({ id: 4, name: '拍摄参数' });
  assert.deepEqual(puts, []);
  assert.equal(data.catEditor.editing, null);

  data.catEditor.startRename({ id: 4, name: '拍摄' });
  data.catEditor.draft = '  拍摄参数  ';
  failPut = true;
  await data.catEditor.commitRename({ id: 4, name: '拍摄' });
  assert.equal(puts[0].url, '/api/categories/4');
  assert.deepEqual(JSON.parse(JSON.stringify(puts[0].body)), { name: '拍摄参数' });
  assert.equal(data.catEditor.editing, 4, 'a failed commit keeps the row open with its draft');
  assert.equal(data.catEditor.draft, '  拍摄参数  ');

  const catGets = requests.filter((u) => u === '/api/categories').length;
  const getsBefore = treeGets(requests);
  categories = [{ id: 4, name: '拍摄参数', desc: '' }];
  failPut = false;
  await data.catEditor.commitRename({ id: 4, name: '拍摄' });
  await settle(5);

  assert.equal(data.catEditor.editing, null);
  assert.ok(requests.filter((u) => u === '/api/categories').length > catGets, 'the sidebar list is reloaded');
  assert.ok(treeGets(requests) > getsBefore, 'the tag list is refreshed');
});

test('a blank inline add is silent, a real one POSTs and selects the id the server returns', async () => {
  const posts = [];
  const { data, settle } = await mountTagPage({
    categories: [],
    stubs: { API: { post: async (url, body) => { posts.push({ url, body }); return { ok: true, id: 9 }; } } },
  });

  data.catEditor.startAdd();
  data.catEditor.newName = '   ';
  await data.catEditor.commitAdd();
  assert.deepEqual(posts, []);
  assert.equal(data.catEditor.adding, false);

  data.catEditor.startAdd();
  data.catEditor.newName = ' 版本v2 ';
  await data.catEditor.commitAdd();
  await settle(5);

  assert.equal(posts[0].url, '/api/categories');
  assert.deepEqual(JSON.parse(JSON.stringify(posts[0].body)), { name: '版本v2' });
  assert.deepEqual(JSON.parse(JSON.stringify(data.categories)), [{ id: 9, name: '版本v2', desc: '' }]);
  assert.equal(data.category, '9', 'the new category becomes the active filter');
});

test('removing a category drops the filter and the pending add-form category', async () => {
  let categories = [{ id: 1, name: 'A', desc: '' }, { id: 2, name: 'B', desc: '' }];
  const { data, requests, settle } = await mountTagPage({ categories: () => categories });

  data.selectCategory(2);
  data.addCategoryID = '2';
  data.catEditor.startRename({ id: 2, name: 'B' });
  await settle(5);

  categories = [{ id: 1, name: 'A', desc: '' }];
  const getsBefore = treeGets(requests);
  data.removeCategory({ id: 2, name: 'B' });
  await settle(5);

  assert.equal(data.category, '');
  assert.equal(data.addCategoryID, '');
  assert.equal(data.catEditor.editing, null);
  assert.deepEqual(JSON.parse(JSON.stringify(data.categories)), [{ id: 1, name: 'A', desc: '' }]);
  assert.ok(treeGets(requests) > getsBefore, 'the tag list drops the deleted category filter');
});

/* ── 拖拽移动：本地树数据与 DOM ── */

test('tree refresh reuses nodes across parents and updates only changed rows', async () => {
  let tree = [node(1, 1), node(2, 1, [node(3, 1)])];
  let values = {};
  const { root, data, settle } = await mountTagPage({ tree: () => tree, values: () => values });

  const rootUl = root.querySelector('ul.tree-root');
  const [a, b] = rootUl.children;
  const row = a.firstElementChild;
  const c = b.querySelector('li[data-tag-id="3"]');

  tree = [node(1, 1, [node(3, 1, null, 'new'), node(4, 1)])];
  values = { 3: [{ value: 'abc' }] };
  await data.refresh();
  await settle();

  assert.equal(rootUl.children.length, 1);
  assert.equal(a.firstElementChild, row);
  assert.equal(a.querySelector('li[data-tag-id="3"]'), c);
  assert.ok(c.textContent.includes('new'));
  assert.equal(root.querySelector('li[data-tag-id="2"]'), null);
  assert.ok(root.querySelector('li[data-tag-id="4"]'));
  assert.ok(c.querySelector('[data-value="abc"]'));
  assert.equal(a.firstElementChild, row);
});

test('dropping on the existing parent or root sends no update', async () => {
  const puts = [];
  let drag;
  const { root, settle } = await mountTagPage({
    tree: [node(1, 1, [node(2, 1)])],
    stubs: {
      createTargetDrag: (_wrap, opts) => { drag = opts; return { destroy() {} }; },
      API: { put: async (url, body) => { puts.push({ url, body }); return { ok: true }; } },
    },
  });

  const rootUl = root.querySelector('ul.tree-root');
  const zone = root.querySelector('#drag-root-zone');
  const parent = rootUl.firstElementChild;
  const child = parent.querySelector('li[data-tag-id="2"]');

  drag.onEnd(parent, { type: 'zone', el: zone });
  drag.onEnd(child, { type: 'item', el: parent });
  await settle();
  assert.deepEqual(puts, []);

  drag.onEnd(child, { type: 'zone', el: zone });
  await settle();
  assert.equal(puts.length, 1);
  assert.deepEqual(JSON.parse(JSON.stringify(puts[0].body)), { parent_tag_id: 0 });
  assert.equal(rootUl.children[1], child);
});

test('sibling reorder, insertion and deletion retain surviving elements', async () => {
  let tree = [1, 2, 3].map((id) => node(id, 1));
  const { root, data, settle } = await mountTagPage({ tree: () => tree });
  const rootUl = root.querySelector('ul.tree-root');
  const [a, b, c] = rootUl.children;

  tree = [3, 4, 1].map((id) => node(id, 1));
  await data.refresh();
  await settle();

  const siblings = rootUl.children;
  assert.equal(siblings.length, 3);
  assert.equal(siblings[0], c);
  assert.equal(siblings[1].getAttribute('data-tag-id'), '4');
  assert.equal(siblings[2], a);
  assert.equal(b.parentNode, null);

  tree = [node(2, 1)];
  await data.refresh();
  await settle();
  assert.notEqual(rootUl.firstElementChild, b);
});

test('hidden branches retain collapse until a refresh confirms a leaf', async () => {
  const branch = () => node(1, 1, [node(2, 1)]);
  let tree = [branch()];
  const { root, data, settle } = await mountTagPage({ tree: () => tree });
  const rootUl = root.querySelector('ul.tree-root');
  const original = rootUl.firstElementChild;
  assert.equal(original.classList.contains('collapsed'), true);

  tree = [];
  await data.refresh();
  await settle();
  assert.equal(data.collapsed[1], true, 'collapse survives while the branch is hidden');

  tree = [branch()];
  await data.refresh();
  await settle();
  const parent = rootUl.firstElementChild;
  assert.notEqual(parent, original);
  assert.equal(parent.classList.contains('collapsed'), true);

  tree = [node(1, 1)];
  await data.refresh();
  await settle();
  assert.equal(data.collapsed[1], undefined, 'a confirmed leaf drops its collapse');

  tree = [branch()];
  await data.refresh();
  await settle();
  assert.equal(data.collapsed[1], undefined, 'the dropped collapse does not come back');
});

test('refresh during drag preserves the source across moves and row updates', async () => {
  const branch = (name) => node(3, 1, [node(4, 1)], name);
  let tree = [node(1, 1, [branch('old')]), node(2, 1)];
  let categories = [{ id: 1, name: 'alpha' }];
  let values = { 3: [{ value: 'x' }, { value: 'y' }, { value: 'z' }] };
  const puts = [];
  let drag;
  const { root, data, settle } = await mountTagPage({
    tree: () => tree,
    categories: () => categories,
    values: () => values,
    stubs: {
      createTargetDrag: (_wrap, opts) => { drag = opts; return { destroy() {} }; },
      API: { put: async (url, body) => { puts.push({ url, body }); return { ok: true }; } },
    },
  });

  const rootUl = root.querySelector('ul.tree-root');
  const [a, b] = rootUl.children;
  const source = a.querySelector('li[data-tag-id="3"]');
  drag.onStart(source);
  assert.equal(data.dragging, true);

  tree = [node(1, 1), node(2, 1, [branch('new')])];
  categories = [{ id: 1, name: 'beta' }];
  values = { 3: [{ value: 'y' }, { value: 'x' }, { value: 'w' }] };
  await data.reloadCategories();
  await data.refresh();
  await settle();

  assert.equal(b.querySelector('li[data-tag-id="3"]'), source);
  assert.ok(source.textContent.includes('new'));
  assert.ok(source.textContent.includes('beta'));
  assert.deepEqual(Array.from(source.querySelectorAll('[data-value]')).map((el) => el.getAttribute('data-value')), ['y', 'x', 'w']);
  assert.equal(source.classList.contains('collapsed'), true);

  tree = [node(1, 1, [branch('new')]), node(2, 1)];
  await data.refresh();
  await settle();
  assert.equal(a.querySelector('li[data-tag-id="3"]'), source);
  assert.equal(data.dragging, true);

  drag.onEnd(source, { type: 'item', el: b });
  await settle();
  assert.deepEqual(
    puts.map((p) => [p.url, JSON.parse(JSON.stringify(p.body))]),
    [['/api/tags/3', { parent_tag_id: 2 }]],
  );
});

test('drag moves preserve subtree identity, paths and sibling order without reloading', async () => {
  const puts = [];
  let drag;
  const { root, data, requests, settle } = await mountTagPage({
    tree: [
      node(1, 1, [node(3, 1, [node(6, 1, null, 'F', 'A / C / F')], 'C', 'A / C')], 'A', 'A'),
      node(2, 1, [], 'B', 'B'),
      node(7, 1, null, 'D', 'D'),
    ],
    categories: [{ id: 1, name: '分类' }],
    stubs: {
      createTargetDrag: (_wrap, opts) => { drag = opts; return { destroy() {} }; },
      API: { put: async (url, body) => { puts.push({ url, body }); return { ok: true, msg: '标签已移动' }; } },
    },
  });

  const rootUl = root.querySelector('ul.tree-root');
  const nodeA = rootUl.querySelector('li[data-tag-id="1"]');
  const nodeB = rootUl.querySelector('li[data-tag-id="2"]');
  const nodeC = rootUl.querySelector('li[data-tag-id="3"]');
  const nodeD = rootUl.querySelector('li[data-tag-id="7"]');
  const nodeF = rootUl.querySelector('li[data-tag-id="6"]');
  const getsBefore = treeGets(requests);

  drag.onEnd(nodeC, { type: 'item', el: nodeB });
  await settle();

  assert.equal(puts.length, 1);
  assert.equal(treeGets(requests), getsBefore, 'a successful move must not reload the list');
  assert.equal((data.tree.find((n) => n.tag.id === 1).children || []).length, 0);
  const b = data.tree.find((n) => n.tag.id === 2);
  assert.deepEqual(b.children.map((n) => n.tag.id), [3]);
  assert.equal(b.children[0].tag.path, 'B / C');
  assert.equal(b.children[0].children[0].tag.path, 'B / C / F');
  assert.equal(data.tagIndex.find((t) => t.id === 6).path, 'B / C / F');

  // 源父级失去最后一个子节点：子树从界面移除并清掉失效折叠态。
  assert.equal(nodeA.querySelector('li[data-tag-id]'), null);
  assert.equal(data.collapsed[1], undefined);
  // 目标父级首次获得子节点：节点连同子树移动到目标父级下。
  const bList = nodeC.parentNode;
  assert.equal(bList.children[0], nodeC);
  assert.equal(nodeC.querySelector('li[data-tag-id="6"]'), nodeF);
  assert.equal(nodeC.closest('[data-tag-id="2"]'), nodeB);

  // 目标已有子节点：复用子列表，新节点按排序插到末位/中间。
  drag.onEnd(nodeD, { type: 'item', el: nodeB });
  await settle();
  assert.equal(nodeC.parentNode, bList);
  assert.deepEqual(Array.from(bList.children).map((el) => el.getAttribute('data-tag-id')), ['3', '7']);

  drag.onEnd(nodeA, { type: 'item', el: nodeB });
  await settle();
  assert.equal(nodeC.parentNode, bList);
  assert.deepEqual(Array.from(bList.children).map((el) => el.getAttribute('data-tag-id')), ['1', '3', '7']);

  // 移回顶级：从子列表摘出并按根路径排序插入根列表，目标仍保留子级不降级。
  drag.onEnd(nodeC, { type: 'zone', el: root.querySelector('#drag-root-zone') });
  await settle();
  assert.equal(treeGets(requests), getsBefore);
  assert.deepEqual(Array.from(rootUl.children).map((el) => el.getAttribute('data-tag-id')), ['2', '3']);
  assert.equal(nodeC.parentNode, rootUl);
  assert.deepEqual(Array.from(bList.children).map((el) => el.getAttribute('data-tag-id')), ['1', '7']);
  assert.deepEqual(data.tree.map((n) => n.tag.id), [2, 3]);
  const c = data.tree.find((n) => n.tag.id === 3);
  assert.equal(c.tag.path, 'C');
  assert.equal(c.children[0].tag.path, 'C / F');
  assert.equal(data.tagIndex.find((t) => t.id === 6).path, 'C / F');
});

test('a failed drag move leaves the local tree untouched', async () => {
  const puts = [];
  let drag;
  const { root, data, requests, settle } = await mountTagPage({
    tree: [node(1, 1, null, 'A', 'A'), node(2, 1, null, 'B', 'B')],
    stubs: {
      createTargetDrag: (_wrap, opts) => { drag = opts; return { destroy() {} }; },
      API: { put: async (url, body) => { puts.push({ url, body }); return { ok: false, msg: '名称已存在' }; } },
    },
  });

  const rootUl = root.querySelector('ul.tree-root');
  const [a, b] = rootUl.children;
  const getsBefore = treeGets(requests);

  drag.onEnd(a, { type: 'item', el: b });
  await settle(5);

  assert.deepEqual(puts.map((p) => p.url), ['/api/tags/1']);
  assert.deepEqual(data.tree.map((n) => n.tag.id), [1, 2]);
  assert.deepEqual(Array.from(rootUl.children), [a, b]);
  assert.equal(treeGets(requests), getsBefore, 'a rejected move must not reload the list');
});

/* onDragEnd 的父级由拖放目标元素推导，本地树里不存在的目标无法由真实拖放产生。 */
test('a move whose local target cannot be located falls back to a silent refresh', async () => {
  const puts = [];
  const { data, requests, settle } = await mountTagPage({
    tree: [node(1, 1, null, 'A', 'A')],
    stubs: { API: { put: async (url, body) => { puts.push({ url, body }); return { ok: true, msg: '标签已移动' }; } } },
  });
  const getsBefore = treeGets(requests);

  await data.doDragMove(1, 'Missing', 99);
  await settle();

  assert.equal(puts[0].url, '/api/tags/1');
  assert.ok(treeGets(requests) > getsBefore, 'an unlocatable target reloads the list');
});

test('a missing DOM node is restored from the tree after a move', async () => {
  const puts = [];
  let drag;
  const { root, requests, settle } = await mountTagPage({
    tree: [node(1, 1), node(2, 1)],
    stubs: {
      createTargetDrag: (_wrap, opts) => { drag = opts; return { destroy() {} }; },
      API: { put: async (url, body) => { puts.push({ url, body }); return { ok: true }; } },
    },
  });

  const rootUl = root.querySelector('ul.tree-root');
  const [a, b] = rootUl.children;
  rootUl.removeChild(a);
  const getsBefore = treeGets(requests);

  drag.onEnd(a, { type: 'item', el: b });
  await settle();

  assert.equal(b.querySelector('li[data-tag-id="1"]'), a);
  assert.equal(treeGets(requests), getsBefore, 'the move reuses the tree instead of reloading');
});

test('initDrag mounts one delegated controller, cleans up on re-init and destroy, and forwards drops', async () => {
  const destroyed = [];
  const mounted = [];
  const puts = [];
  const { root, data, settle } = await mountTagPage({
    tree: [node(3, 1, null, 'C', 'C'), node(2, 1, null, 'B', 'B'), node(4, 2, null, 'D', 'D')],
    categories: [{ id: 1, name: 'alpha' }, { id: 2, name: 'beta' }],
    stubs: {
      createTargetDrag: (el, opts) => {
        const idx = mounted.length;
        const ctrl = { el, opts, destroy: () => destroyed.push(idx) };
        mounted.push(ctrl);
        return ctrl;
      },
      API: { put: async (url, body) => { puts.push({ url, body }); return { ok: true }; } },
    },
  });

  assert.equal(mounted.length, 1);
  assert.equal(mounted[0].el.getAttribute('id'), 'tag-list-wrap');

  const rootUl = root.querySelector('ul.tree-root');
  const src = rootUl.querySelector('li[data-tag-id="3"]');
  const dst = rootUl.querySelector('li[data-tag-id="2"]');
  const otherCat = rootUl.querySelector('li[data-tag-id="4"]');

  mounted[0].opts.onHover({ type: 'item', el: otherCat }, src);
  assert.equal(otherCat.classList.contains('drag-target-invalid'), true);
  mounted[0].opts.onHover({ type: 'item', el: dst }, src);
  assert.equal(otherCat.classList.contains('drag-target-invalid'), false);
  assert.equal(dst.classList.contains('drag-target-invalid'), false);

  mounted[0].opts.onEnd(src, { type: 'item', el: dst });
  mounted[0].opts.onEnd(src, { type: 'item', el: otherCat });
  await settle();
  assert.deepEqual(
    puts.map((p) => [p.url, JSON.parse(JSON.stringify(p.body))]),
    [['/api/tags/3', { parent_tag_id: 2 }]],
  );

  data.initDrag();
  assert.deepEqual(destroyed, [0]);
  assert.equal(mounted.length, 2);

  data.destroy();
  data.destroy();
  assert.deepEqual(destroyed, [0, 1]);
});
