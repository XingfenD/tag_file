import assert from 'node:assert/strict';
import test from 'node:test';
import { loadCore, mountPage } from './helpers.mjs';

function createScanState(API, afterChange) {
  const sandbox = loadCore(['utils.js'], {
    API,
    FormData: class { constructor(form) { this.form = form; } },
  });
  return sandbox.createScanImportState(afterChange);
}

for (const [submit, method, busy] of [
  ['submitScan', 'post', 'scanning'],
  ['submitImport', 'upload', 'importing'],
]) {
  test(`${submit} ignores duplicate submissions and refreshes once on success`, async () => {
    const gate = Promise.withResolvers();
    const bodies = [];
    let changes = 0;
    const state = createScanState({
      [method]: (_url, body) => { bodies.push(body); return gate.promise; },
    }, () => { changes++; });
    state.scanDir = 'docs';
    const form = {};
    const pending = [state[submit](form), state[submit](form)];
    assert.equal(bodies.length, 1);
    if (method === 'post') assert.equal(bodies[0].dir, 'docs');
    else assert.equal(bodies[0].form, form);
    assert.equal(changes, 0);
    assert.equal(state[busy], true);
    gate.resolve({ ok: true });
    await Promise.all(pending);
    assert.equal(changes, 1);
    assert.equal(state[busy], false);
  });
}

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

function mountFileTree({ cfg = {}, apiGet }) {
  return mountPage('core/tree.js', {
    core: ['utils.js'],
    xData: 'directoryTree(__cfg)',
    build: buildFileTreeTemplate,
    globals: { __cfg: cfg },
    stubs: { API: { get: apiGet, mediaExtsReady: Promise.resolve() } },
  });
}

test('directoryTree reports a failed load to onLoaded once', async () => {
  const states = [];
  await mountFileTree({
    cfg: { onLoaded: (state) => states.push(state) },
    apiGet: async () => ({ ok: false, msg: 'boom' }),
  });

  assert.equal(states.length, 1);
  assert.equal(states[0].isEmpty, true);
  assert.ok(states[0].error);
});

test('file page sorts rows and clears the filter empty state when a match arrives', async () => {
  const a = { id: 1, name: 'a.jpg', path: 'a.jpg', indexed: true };
  const b = { id: 2, name: 'b.jpg', path: 'b.jpg', indexed: true };
  let tree = [b, a];
  const { root, data, settle } = await mountPage('pages/file/tree.js', {
    core: ['utils.js', 'paged.js', 'components.js', 'tree.js'],
    fixture: 'file',
    xData: 'fileTreePage()',
    stubs: { API: { get: async () => ({ ok: true, tree }) }, requestAnimationFrame: cb => setTimeout(cb, 0) },
  });
  const host = root.querySelector('#file-tree');
  const noMatches = host.querySelector('use[href="#i-search"]').closest('.empty');
  const paths = () => Array.from(host.querySelectorAll('.tree-file'), el => el.dataset.filePath);
  assert.deepEqual(paths(), ['a.jpg', 'b.jpg']);
  data.applySort('name', 'desc');
  await settle();
  assert.deepEqual(paths(), ['b.jpg', 'a.jpg']);
  data.setTreeFilter('ai');
  await settle();
  assert.deepEqual(paths(), []);
  assert.notEqual(noMatches.style.display, 'none');
  tree = [a, { ...b, ai_status: 'pending' }];
  data.selectedPaths = ['a.jpg'];
  await data.reloadTree();
  await settle();
  assert.deepEqual(paths(), ['b.jpg']);
  assert.deepEqual(Array.from(data.selectedPaths), []);
  assert.equal(noMatches.style.display, 'none');
});

test('a failed silent reload keeps the current tree visible', async () => {
  let response = { ok: true, tree: [{ id: 1, name: 'a.jpg', path: 'a.jpg', indexed: true }] };
  const { root, data, settle } = await mountFileTree({ apiGet: async () => response });
  response = { ok: false };
  await data.load({ silent: true });
  await settle();
  assert.ok(root.querySelector('[data-file-path="a.jpg"]'));
  assert.equal(data.error, '');
  assert.equal(data.loading, false);
});

/* refreshFileRow 是详情页跨页调用的行级契约，文件页自身没有触发它的 DOM 入口。 */
test('refreshFileRow skips unchanged payloads and updates only indicator plus ancestor totals on change', async () => {
  const tree = [{
    name: 'dir', path: 'dir', is_dir: true, tag_cnt: 1, file_count: 1, done_count: 0,
    children: [{ id: 1, name: 'a.jpg', path: 'dir/a.jpg', indexed: true, tag_cnt: 1 }],
  }];
  const { root, data, settle } = await mountFileTree({ apiGet: async () => ({ ok: true, tree }) });

  const rowBefore = root.querySelector('[data-file-path="dir/a.jpg"]');
  const imgBefore = rowBefore.querySelector('img');
  const indBefore = rowBefore.querySelector('[role="img"]');
  const ratio = () => root.querySelector('[data-tree-path="dir"] .tree-dir-ratio').textContent;
  assert.ok(imgBefore);
  assert.ok(indBefore);
  assert.equal(ratio(), '0/1');

  data.refreshFileRow({ path: 'dir/a.jpg', tag_cnt: 1, tag_done: false, ai_status: '' });
  assert.equal(rowBefore.querySelector('[role="img"]'), indBefore, 'unchanged payload leaves indicator untouched');

  data.refreshFileRow({ path: 'dir/a.jpg', tag_cnt: 3, tag_done: true, ai_status: 'running' });
  await settle();
  const rowAfter = root.querySelector('[data-file-path="dir/a.jpg"]');
  assert.equal(rowAfter, rowBefore, 'file row itself is never replaced');
  assert.equal(rowAfter.querySelector('img'), imgBefore, 'thumbnail img instance is preserved');
  assert.equal(rowAfter.querySelector('[role="img"] .tree-tag-num')?.textContent, '3');
  assert.ok(rowAfter.querySelector('[role="img"] .tree-dot-split.tree-dot-pulse'));
  assert.equal(ratio(), '1/1');
});

for (const [cfg, expected] of [
  [{}, ['/api/files/expand?dir=sub']],
  [{ lazyUnindexed: false }, []],
]) {
  test(`opening a directory ${expected.length ? 'loads' : 'skips'} unindexed files`, async () => {
    const calls = [];
    const { root, settle } = await mountFileTree({
      cfg,
      apiGet: async (url) => {
        if (url === '/api/files') return { ok: true, tree: [{ name: 'sub', path: 'sub', is_dir: true }] };
        calls.push(url);
        return { ok: true, unindexed: [{ name: 'a.jpg', path: 'sub/a.jpg' }] };
      },
    });
    const dir = root.querySelector('[data-tree-path="sub"]');
    dir.open = true;
    await settle();
    assert.deepEqual(calls, expected);
    assert.equal(dir.querySelectorAll('[data-file-path="sub/a.jpg"]').length, expected.length);
  });
}
