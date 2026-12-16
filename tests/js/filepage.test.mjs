import assert from 'node:assert/strict';
import test from 'node:test';
import { createFakeDocument, loadCore, mountAlpine } from './helpers.mjs';

function createScanState(API, afterChange) {
  const sandbox = loadCore(['utils.js'], {
    API,
    FormData: class { constructor(form) { this.form = form; } },
  });
  return sandbox.createScanImportState(afterChange);
}

test('scan submit ignores repeat triggers while a request is in flight', async () => {
  let release;
  const gate = new Promise((resolve) => { release = resolve; });
  let posts = 0;
  let changes = 0;
  const state = createScanState({
    post: async () => { posts++; await gate; return { ok: true, msg: '扫描完成' }; },
  }, async () => { changes++; });

  const first = state.submitScan();
  await state.submitScan();
  assert.equal(posts, 1);
  assert.equal(state.scanning, true);

  release();
  await first;
  assert.equal(changes, 1);
  assert.equal(state.scanning, false);
});

test('import submit guards repeats and ignores a missing form', async () => {
  let release;
  const gate = new Promise((resolve) => { release = resolve; });
  let uploads = 0;
  const state = createScanState({
    upload: async () => { uploads++; await gate; return { ok: true, msg: '导入完成' }; },
  }, () => {});

  await state.submitImport(null);
  assert.equal(uploads, 0);

  const first = state.submitImport({ id: 1 });
  await state.submitImport({ id: 2 });
  assert.equal(uploads, 1);
  assert.equal(state.importing, true);

  release();
  await first;
  assert.equal(state.importing, false);
});

test('onFilePicked mirrors the picked filename and clears on cancel', () => {
  const state = createScanState({}, null);

  state.onFilePicked({ target: { files: [{ name: 'a.jpg' }] } });
  assert.equal(state.importPath, 'a.jpg');

  state.onFilePicked({ target: { files: [] } });
  assert.equal(state.importPath, '');
});

test('directoryTree reports empty and error state to onLoaded after rendering', async () => {
  const states = [];
  const { obj } = mountAlpine('core/tree.js', 'directoryTree', {
    core: ['utils.js'],
    args: [{ onLoaded: (state) => states.push(state) }],
    props: { $el: { querySelector: () => null }, $nextTick: (fn) => fn() },
    stubs: {
      API: {
        get: async () => ({ ok: false, msg: '加载失败' }),
        mediaExtsReady: Promise.resolve(),
      },
    },
  });

  await obj.load();
  obj.renderTree();

  assert.equal(states.length, 1);
  assert.equal(states[0].isEmpty, true);
  assert.equal(states[0].error, '加载失败');
});

function mountTree(cfg = {}, { apiGet } = {}) {
  const doc = createFakeDocument();
  const host = doc.createElement('div');
  const treeRoot = doc.createElement('ul');
  host.appendChild(treeRoot);
  doc.body.appendChild(host);
  return mountAlpine('core/tree.js', 'directoryTree', {
    core: ['utils.js'],
    args: [cfg],
    props: { $el: host, $refs: { treeRoot }, $nextTick: (fn) => fn() },
    stubs: {
      document: doc,
      window: { innerWidth: 1200 },
      API: {
        get: apiGet || (async () => ({ ok: true, tree: [] })),
        mediaExtsReady: Promise.resolve(),
      },
    },
  });
}

test('refreshFileRow skips unchanged payloads and updates only indicator plus ancestor totals on change', async () => {
  const tree = [
    {
      name: 'dir', path: 'dir', is_dir: true, indexed: false, tag_cnt: 1, file_count: 1, done_count: 0,
      children: [
        { id: 1, name: 'a.jpg', path: 'dir/a.jpg', is_dir: false, indexed: true, tag_cnt: 1, tag_done: false, ai_status: '' },
      ],
    },
  ];
  const { obj, sandbox } = mountTree({}, {
    apiGet: async () => ({ ok: true, tree }),
  });
  sandbox.setMediaExts(['jpg'], []);
  await obj.load();
  obj.renderTree();

  const rowBefore = obj.$refs.treeRoot.querySelector('[data-file-path="dir/a.jpg"]');
  const imgBefore = rowBefore.querySelector('img');
  const indBefore = rowBefore.querySelector('[role="img"]');
  const summaryBefore = obj.$refs.treeRoot.querySelector('[data-tree-path="dir"]').querySelector('summary');
  assert.ok(imgBefore);
  assert.ok(indBefore);
  assert.ok(summaryBefore.textContent.includes('0/1'));

  obj.refreshFileRow({ path: 'dir/a.jpg', tag_cnt: 1, tag_done: false, ai_status: '' });
  assert.equal(rowBefore.querySelector('[role="img"]'), indBefore, 'unchanged payload leaves indicator untouched');

  obj.refreshFileRow({ path: 'dir/a.jpg', tag_cnt: 3, tag_done: true, ai_status: 'pending' });
  const rowAfter = obj.$refs.treeRoot.querySelector('[data-file-path="dir/a.jpg"]');
  assert.equal(rowAfter, rowBefore, 'file row itself is never replaced');
  assert.equal(rowAfter.querySelector('img'), imgBefore, 'thumbnail img instance is preserved');
  assert.notEqual(rowAfter.querySelector('[role="img"]'), indBefore, 'indicator element updates in place');
  const summaryAfter = obj.$refs.treeRoot.querySelector('[data-tree-path="dir"]').querySelector('summary');
  assert.ok(summaryAfter.textContent.includes('1/1'), 'ancestor directory ratio reflects updated done_count');
});

test('directoryTree with lazyUnindexed:false skips /api/files/expand when directories are open', async () => {
  const expandCalls = [];
  const { obj } = mountTree({ lazyUnindexed: false }, {
    apiGet: async (url) => {
      if (url.startsWith('/api/files/expand')) expandCalls.push(url);
      return { ok: true, tree: [{ name: 'sub', path: 'sub', is_dir: true, children: [] }] };
    },
  });
  await obj.load();
  obj.renderTree();
  const dirEl = obj.$refs.treeRoot.querySelector('[data-tree-path="sub"]');
  dirEl.open = true;
  obj.afterRender();
  assert.deepEqual(expandCalls, []);
});
