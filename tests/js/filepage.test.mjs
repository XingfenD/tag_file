import assert from 'node:assert/strict';
import test from 'node:test';
import { fire, loadCore, mountPage } from './helpers.mjs';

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

function buildFileTreeTemplate(doc, sandbox) {
  sandbox.setMediaExts(['jpg'], []);
  const root = doc.createElement('div');
  const treeRoot = doc.createElement('div');
  treeRoot.className = 'tree-root';
  treeRoot.setAttribute('x-ref', 'treeRoot');
  root.appendChild(treeRoot);
  return root;
}

function mountFileTree({ cfg = {}, apiGet } = {}) {
  return mountPage('core/tree.js', {
    core: ['utils.js'],
    xData: 'directoryTree(__cfg)',
    build: buildFileTreeTemplate,
    globals: { __cfg: cfg },
    stubs: {
      API: {
        get: apiGet || (async () => ({ ok: true, tree: [] })),
        mediaExtsReady: Promise.resolve(),
      },
    },
  });
}

test('directoryTree reports empty and error state to onLoaded after rendering', async () => {
  const states = [];
  await mountFileTree({
    cfg: { onLoaded: (state) => states.push(state) },
    apiGet: async () => ({ ok: false, msg: 'boom' }),
  });

  assert.equal(states.length, 1);
  assert.equal(states[0].isEmpty, true);
  assert.equal(states[0].error, 'boom');
});

/* refreshFileRow 是详情页跨页调用的行级契约，文件页自身没有触发它的 DOM 入口。 */
test('refreshFileRow skips unchanged payloads and updates only indicator plus ancestor totals on change', async () => {
  const tree = [
    {
      name: 'dir', path: 'dir', is_dir: true, indexed: false, tag_cnt: 1, file_count: 1, done_count: 0,
      children: [
        { id: 1, name: 'a.jpg', path: 'dir/a.jpg', is_dir: false, indexed: true, tag_cnt: 1, tag_done: false, ai_status: '' },
      ],
    },
  ];
  const { root, data } = await mountFileTree({ apiGet: async () => ({ ok: true, tree }) });

  const rowBefore = root.querySelector('[data-file-path="dir/a.jpg"]');
  const imgBefore = rowBefore.querySelector('img');
  const indBefore = rowBefore.querySelector('[role="img"]');
  const summaryBefore = root.querySelector('[data-tree-path="dir"]').querySelector('summary');
  assert.ok(imgBefore);
  assert.ok(indBefore);
  assert.ok(summaryBefore.textContent.includes('0/1'));

  data.refreshFileRow({ path: 'dir/a.jpg', tag_cnt: 1, tag_done: false, ai_status: '' });
  assert.equal(rowBefore.querySelector('[role="img"]'), indBefore, 'unchanged payload leaves indicator untouched');

  data.refreshFileRow({ path: 'dir/a.jpg', tag_cnt: 3, tag_done: true, ai_status: 'pending' });
  const rowAfter = root.querySelector('[data-file-path="dir/a.jpg"]');
  assert.equal(rowAfter, rowBefore, 'file row itself is never replaced');
  assert.equal(rowAfter.querySelector('img'), imgBefore, 'thumbnail img instance is preserved');
  assert.notEqual(rowAfter.querySelector('[role="img"]'), indBefore, 'indicator element updates in place');
  const summaryAfter = root.querySelector('[data-tree-path="dir"]').querySelector('summary');
  assert.ok(summaryAfter.textContent.includes('1/1'), 'ancestor directory ratio reflects updated done_count');
});

test('directoryTree with lazyUnindexed:false skips /api/files/expand when directories are open', async () => {
  const expandCalls = [];
  const { root } = await mountFileTree({
    cfg: { lazyUnindexed: false },
    apiGet: async (url) => {
      if (url.startsWith('/api/files/expand')) expandCalls.push(url);
      return { ok: true, tree: [{ name: 'sub', path: 'sub', is_dir: true, children: [] }] };
    },
  });

  const dirEl = root.querySelector('[data-tree-path="sub"]');
  dirEl.open = true;
  fire(dirEl, 'toggle', { bubbles: false });

  assert.deepEqual(expandCalls, []);
});
