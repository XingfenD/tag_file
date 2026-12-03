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

test('fileStatusHtml reflects index, completion, AI status, and tag count contracts', () => {
  const store = mountTree(async () => ({ ok: true, tree: [] }));

  // 无状态且 0 标签：不渲染指示器
  assert.equal(store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: '', tag_cnt: 0 }), '');

  // 已完成 + 待审 + 3 个标签：双拼圆点、含数字 3 与完整无障碍描述
  const split = store.fileStatusHtml({ indexed: true, tag_done: true, ai_status: 'pending', tag_cnt: 3 });
  assert.ok(split.includes('tree-dot-split'), 'combined done+pending uses split dot');
  assert.ok(split.includes('>3<'), 'embeds tag count');
  assert.ok(split.includes('已完成打标') && split.includes('待审') && split.includes('3 个标签'));

  // 仅识别中：脉冲态且不显示标签数
  const running = store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: 'running', tag_cnt: 0 });
  assert.ok(running.includes('tree-dot-pulse'), 'running uses pulse indicator');
  assert.ok(!running.includes('tree-tag-num'), 'zero tag count is omitted');

  // 未索引：空心环且不显示标签数
  const unindexed = store.fileStatusHtml({ indexed: false, tag_done: true, ai_status: 'pending', tag_cnt: 5 });
  assert.ok(unindexed.includes('tree-dot-hollow'), 'unindexed renders hollow ring');
  assert.ok(unindexed.includes('未索引'));
  assert.ok(!unindexed.includes('tree-tag-num'), 'unindexed omits tag count');

  // 仅有标签数：纯数字圆点
  const tagsOnly = store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: 'approved', tag_cnt: 2 });
  assert.ok(tagsOnly.includes('tree-dot-plain'), 'tags-only renders plain dot');
  assert.ok(tagsOnly.includes('>2<'));
});

test('file rows put the size before the status dot so dots share one column', () => {
  const store = mountTree(async () => ({ ok: true, tree: [] }));
  const html = store.fileRowHtml({
    id: 1, name: 'a.png', path: 'a.png', indexed: true, file_size: 12,
    tag_done: true, tag_cnt: 1,
  });
  assert.ok(html.indexOf('tree-size') < html.indexOf('tree-ind'),
    'file size must sit before the status dot');
});

test('dirStatusHtml reflects completion ratio, subtree AI states, column order, and tooltip entries', () => {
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
  assert.ok(mixed.includes('tree-dir-core-split'), 'two active AI states split the core dot');
  assert.ok(mixed.includes('>1/3<'), 'shows completion ratio');
  assert.ok(mixed.indexOf('tree-dir-ratio') < mixed.indexOf('tree-dir-ind'),
    'ratio must sit before the fixed-width indicator column');
  assert.ok(mixed.indexOf('tree-dir-ratio') < mixed.indexOf('tree-dir-ring'),
    'ratio must sit before the ring so directory rings share one column');
  assert.ok(mixed.includes('已完成 1 / 3') && mixed.includes('待审') && mixed.includes('失败') && mixed.includes('累计 2 个标签'));

  const tri = store.dirStatusHtml({
    is_dir: true, file_count: 3, done_count: 0, tag_cnt: 0,
    children: [
      { is_dir: false, indexed: true, ai_status: 'failed' },
      { is_dir: false, indexed: true, ai_status: 'running' },
      { is_dir: false, indexed: true, ai_status: 'pending' },
    ],
  });
  assert.ok(tri.includes('tree-dir-core-tri') && tri.includes('tree-dot-pulse'), 'three AI states render pulsing tri-split core');

  const allDone = store.dirStatusHtml({
    is_dir: true, file_count: 2, done_count: 2, tag_cnt: 0,
    children: [{ is_dir: false, indexed: true, ai_status: 'approved' }],
  });
  assert.ok(allDone.includes('is-done') && allDone.includes('>2/2<'));
  assert.ok(!allDone.includes('tree-dir-core'), 'all-done subtree with no active AI state omits core dot');
});
