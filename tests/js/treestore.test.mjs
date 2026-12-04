import test from 'node:test';
import assert from 'node:assert/strict';
import { mountAlpine } from './helpers.mjs';

/* directoryTree 的节点数组住在工厂闭包里：挂载后把 load 需要的浏览器钩子
   （nextTick/afterRender）收成同步，测试只关心状态与响应契约。 */
function mountTree(getFiles) {
  const { obj: store } = mountAlpine('core/tree.js', 'directoryTree', {
    core: ['utils.js'],
    stubs: { API: { get: getFiles } },
    args: [{}],
  });
  store.$nextTick = (fn) => fn();
  store.afterRender = () => {};
  return store;
}

test('directoryTree keeps its nodes in the factory closure, not on the Alpine store', async () => {
  const store = mountTree(async () => ({ ok: true, tree: [{ name: 'a.txt', path: 'a.txt', is_dir: false }] }));
  await store.load();

  assert.ok(!('tree' in store), 'the tree must stay out of the reactive graph (no this.tree)');
  assert.ok(!('nodes' in store), 'the node array must stay in the factory closure');
});

test('an ok response with a null tree renders the empty state, not an error', async () => {
  const store = mountTree(async () => ({ ok: true, msg: 'ok', tree: null }));
  await store.load();

  assert.equal(store.error, '', 'msg carries the success notice, not an error');
  assert.equal(store.isEmpty, true);
  assert.equal(store.loading, false);
});

test('fileStatusHtml reflects index, completion, AI status, and tag count', () => {
  const store = mountTree(async () => ({ ok: true, tree: [] }));

  assert.equal(store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: '', tag_cnt: 0 }), '');

  const split = store.fileStatusHtml({ indexed: true, tag_done: true, ai_status: 'pending', tag_cnt: 3 });
  assert.ok(split.includes('tree-dot-split'));
  assert.ok(split.includes('>3<'), 'embeds the tag count');

  const running = store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: 'running', tag_cnt: 0 });
  assert.ok(running.includes('tree-dot-pulse'));
  assert.ok(!running.includes('tree-tag-num'));

  const unindexed = store.fileStatusHtml({ indexed: false, tag_done: true, ai_status: 'pending', tag_cnt: 5 });
  assert.ok(unindexed.includes('tree-dot-hollow'));
  assert.ok(!unindexed.includes('tree-tag-num'));

  const tagsOnly = store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: 'approved', tag_cnt: 2 });
  assert.ok(tagsOnly.includes('tree-dot-plain'));
  assert.ok(tagsOnly.includes('>2<'));
});

test('file rows put the size before the status dot', () => {
  const store = mountTree(async () => ({ ok: true, tree: [] }));
  const html = store.fileRowHtml({
    id: 1, name: 'a.png', path: 'a.png', indexed: true, file_size: 12,
    tag_done: true, tag_cnt: 1,
  });
  assert.ok(html.indexOf('tree-size') < html.indexOf('tree-ind'));
});

test('dirStatusHtml reflects completion ratio and subtree AI states', () => {
  const store = mountTree(async () => ({ ok: true, tree: [] }));

  const mixed = store.dirStatusHtml({
    is_dir: true, file_count: 3, done_count: 1, tag_cnt: 2,
    children: [
      { is_dir: false, indexed: true, ai_status: 'pending' },
      { is_dir: false, indexed: true, ai_status: 'failed' },
      { is_dir: false, indexed: true, ai_status: '' },
    ],
  });
  assert.ok(mixed.includes('tree-dir-ring'));
  assert.ok(mixed.includes('tree-dir-core-split'));
  assert.ok(mixed.includes('>1/3<'));
  assert.ok(mixed.indexOf('tree-dir-ratio') < mixed.indexOf('tree-dir-ind'));

  const tri = store.dirStatusHtml({
    is_dir: true, file_count: 3, done_count: 0, tag_cnt: 0,
    children: [
      { is_dir: false, indexed: true, ai_status: 'failed' },
      { is_dir: false, indexed: true, ai_status: 'running' },
      { is_dir: false, indexed: true, ai_status: 'pending' },
    ],
  });
  assert.ok(tri.includes('tree-dir-core-tri'));

  const allDone = store.dirStatusHtml({
    is_dir: true, file_count: 2, done_count: 2, tag_cnt: 0,
    children: [{ is_dir: false, indexed: true, ai_status: 'approved' }],
  });
  assert.ok(allDone.includes('is-done') && allDone.includes('>2/2<'));
  assert.ok(!allDone.includes('tree-dir-core'));
});
