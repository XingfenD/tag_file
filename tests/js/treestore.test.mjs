import test from 'node:test';
import assert from 'node:assert/strict';
import { mountAlpine, parseHTML, findFirst, textOf, before } from './helpers.mjs';

/* directoryTree 的节点数组住在工厂闭包里：挂载后把 load 需要的浏览器钩子
   （nextTick/afterRender）收成同步，测试只关心状态与渲染结果。 */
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

const dot = (tokens) => findFirst(tokens, { cls: 'tree-dot' });
const tagNum = (tokens) => {
  const el = findFirst(tokens, { cls: 'tree-tag-num' });
  return el ? textOf(tokens, el) : null;
};

test('directoryTree 通过重渲染扳机交出载入的节点', async () => {
  const store = mountTree(async () => ({ ok: true, tree: [{ name: 'a.txt', path: 'a.txt', is_dir: false }] }));
  assert.equal(store.renderToken, 0, '载入之前不渲染');
  await store.load();

  assert.equal(store.renderToken, 1, 'load 恰好 bump 一次整树重渲染扳机');
  assert.equal(store.isEmpty, false);
  const row = findFirst(parseHTML(store.treeHtml()), { cls: 'tree-file' });
  assert.ok(row, '载入的节点渲染成文件行');
  assert.equal(row.attrs['data-file-path'], 'a.txt');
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

  const split = parseHTML(store.fileStatusHtml({ indexed: true, tag_done: true, ai_status: 'pending', tag_cnt: 3 }));
  assert.ok(dot(split).attrs.class.includes('tree-dot-split'));
  assert.equal(tagNum(split), '3', 'embeds the tag count');

  const running = parseHTML(store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: 'running', tag_cnt: 0 }));
  assert.ok(dot(running).attrs.class.includes('tree-dot-pulse'));
  assert.equal(tagNum(running), null);

  const unindexed = parseHTML(store.fileStatusHtml({ indexed: false, tag_done: true, ai_status: 'pending', tag_cnt: 5 }));
  assert.ok(dot(unindexed).attrs.class.includes('tree-dot-hollow'));
  assert.equal(tagNum(unindexed), null, '未索引的文件不报标签数');

  const tagsOnly = parseHTML(store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: 'approved', tag_cnt: 2 }));
  assert.ok(dot(tagsOnly).attrs.class.includes('tree-dot-plain'));
  assert.equal(tagNum(tagsOnly), '2');
});

test('file rows put the size before the status dot', () => {
  const store = mountTree(async () => ({ ok: true, tree: [] }));
  const tokens = parseHTML(store.fileRowHtml({
    id: 1, name: 'a.png', path: 'a.png', indexed: true, file_size: 12,
    tag_done: true, tag_cnt: 1,
  }));
  const size = findFirst(tokens, { cls: 'tree-size' });
  const ind = findFirst(tokens, { cls: 'tree-ind' });
  assert.ok(size && ind, 'size and indicator cells both render');
  assert.ok(before(tokens, size, ind), 'size must precede the indicator');
});

test('dirStatusHtml reflects completion ratio and subtree AI states', () => {
  const store = mountTree(async () => ({ ok: true, tree: [] }));

  const mixedTokens = store.dirStatusHtml({
    is_dir: true, file_count: 3, done_count: 1, tag_cnt: 2,
    children: [
      { is_dir: false, indexed: true, ai_status: 'pending' },
      { is_dir: false, indexed: true, ai_status: 'failed' },
      { is_dir: false, indexed: true, ai_status: '' },
    ],
  });
  const mixed = parseHTML(mixedTokens);
  const ring = findFirst(mixed, { cls: 'tree-dir-ring' });
  const core = findFirst(mixed, { cls: 'tree-dir-core' });
  assert.ok(ring && core);
  assert.ok(core.attrs.class.includes('tree-dir-core-split'));
  const ratio = findFirst(mixed, { cls: 'tree-dir-ratio' });
  assert.equal(textOf(mixed, ratio), '1/3');
  assert.ok(before(mixed, ratio, findFirst(mixed, { cls: 'tree-dir-ind' })), 'ratio precedes the ring');

  const tri = parseHTML(store.dirStatusHtml({
    is_dir: true, file_count: 3, done_count: 0, tag_cnt: 0,
    children: [
      { is_dir: false, indexed: true, ai_status: 'failed' },
      { is_dir: false, indexed: true, ai_status: 'running' },
      { is_dir: false, indexed: true, ai_status: 'pending' },
    ],
  }));
  assert.ok(findFirst(tri, { cls: 'tree-dir-core' }).attrs.class.includes('tree-dir-core-tri'));

  const allDone = parseHTML(store.dirStatusHtml({
    is_dir: true, file_count: 2, done_count: 2, tag_cnt: 0,
    children: [{ is_dir: false, indexed: true, ai_status: 'approved' }],
  }));
  assert.ok(findFirst(allDone, { cls: 'tree-dir-ring' }).attrs.class.includes('is-done'));
  assert.equal(textOf(allDone, findFirst(allDone, { cls: 'tree-dir-ratio' })), '2/2');
  assert.equal(findFirst(allDone, { cls: 'tree-dir-core' }), null, '全完成的目录不留 AI 聚合心点');
});
