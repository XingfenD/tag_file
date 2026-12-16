import assert from 'node:assert/strict';
import test from 'node:test';
import { loadCore, mountAlpine } from './helpers.mjs';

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
