import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

/* directoryTree 的节点数组住在工厂闭包里：挂载后把 load 需要的浏览器钩子
   （nextTick/afterRender）收成同步，测试只关心状态与响应契约。 */
function mountTree(getFiles) {
  const listeners = {};
  const sandbox = {
    document: { addEventListener: (evt, fn) => { listeners[evt] = fn; } },
    Alpine: { data: (name, fn) => { if (name === 'directoryTree') sandbox.factory = fn; } },
    console,
    API: { get: getFiles },
    escHtml: (s) => String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/"/g, '&quot;'),
    sessionStorage: { getItem: () => null, setItem: () => {} },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  };
  vm.createContext(sandbox);
  vm.runInContext(readFileSync(path.join(ROOT, 'cmd/webui/static/js/core/tree.js'), 'utf8'), sandbox, {
    filename: 'core/tree.js',
  });
  listeners['alpine:init']();

  const store = sandbox.factory({});
  store.$nextTick = (fn) => fn();
  store.afterRender = () => {};
  return store;
}

test('directoryTree keeps its nodes in the factory closure, not on the Alpine store', async () => {
  const store = mountTree(async () => ({ ok: true, tree: [{ name: 'a.txt', path: 'a.txt', is_dir: false }] }));
  // load() is where the tree array would leak into the reactive graph if it
  // were assigned to `this` instead of staying in the closure.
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

test('fileStatusHtml embeds tag count inside the enlarged status dot with split colors and tooltip metadata', () => {
  const store = mountTree(async () => ({ ok: true, tree: [] }));

  // 无状态且 0 标签：不渲染指示器
  assert.equal(store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: '', tag_cnt: 0 }), '');

  // 已完成 + 待审 + 3 个标签：绿黄双拼圆点内嵌数字 3 + 完整提示
  const split = store.fileStatusHtml({ indexed: true, tag_done: true, ai_status: 'pending', tag_cnt: 3 });
  assert.match(split, /tree-dot tree-dot-split/);
  assert.match(split, /--dot-c1:var\(--success\);--dot-c2:var\(--warning\)/);
  assert.match(split, /<span class="tree-dot [^"]*"[^>]*><span class="tree-tag-num">3<\/span><\/span>/);
  assert.match(split, /aria-label="已完成打标 · 有待审 AI 建议 · 已贴 3 个标签"/);

  // 仅识别中：青色脉冲单点，无数字
  const running = store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: 'running', tag_cnt: 0 });
  assert.match(running, /tree-dot-pulse/);
  assert.match(running, /--dot-c1:var\(--accent\)/);
  assert.doesNotMatch(running, /tree-tag-num/);

  // 未索引：空心环，不显示标签数
  const unindexed = store.fileStatusHtml({ indexed: false, tag_done: true, ai_status: 'pending', tag_cnt: 5 });
  assert.match(unindexed, /tree-dot-hollow/);
  assert.match(unindexed, /aria-label="未索引"/);
  assert.doesNotMatch(unindexed, /tree-tag-num/);

  // 仅有标签数（无状态点）：浅底数字圆点
  const tagsOnly = store.fileStatusHtml({ indexed: true, tag_done: false, ai_status: 'approved', tag_cnt: 2 });
  assert.match(tagsOnly, /tree-dot tree-dot-plain/);
  assert.match(tagsOnly, /<span class="tree-tag-num">2<\/span>/);
  assert.match(tagsOnly, /aria-label="已贴 2 个标签"/);
});

test('dirStatusHtml renders progress ring, color-split core AI dot, ratio and tooltip summary', () => {
  const store = mountTree(async () => ({ ok: true, tree: [] }));

  // 1/3 完成 + 子树含 1 个待审、1 个失败 + 累计 2 个标签：环心渲染红黄双拼色
  const mixed = store.dirStatusHtml({
    is_dir: true, file_count: 3, done_count: 1, tag_cnt: 2,
    children: [
      { is_dir: false, indexed: true, ai_status: 'pending' },
      { is_dir: false, indexed: true, ai_status: 'failed' },
      { is_dir: false, indexed: true, ai_status: '' },
    ],
  });
  assert.match(mixed, /tree-dir-ring" style="--pct:33%"/);
  assert.match(mixed, /tree-dir-core tree-dir-core-split/);
  assert.match(mixed, /--core-c1:var\(--danger\);--core-c2:var\(--warning\)/);
  assert.match(mixed, /<span class="tree-dir-ratio">1\/3<\/span>/);
  assert.match(mixed, /data-tree-tip="done:已完成 1 \/ 3 个文件\|pending:1 个文件有待审 AI 建议\|failed:1 个文件识别失败\|tags:累计 2 个标签"/);

  // 三种 AI 活跃态共存：环心渲染三色拼色并带脉冲
  const tri = store.dirStatusHtml({
    is_dir: true, file_count: 3, done_count: 0, tag_cnt: 0,
    children: [
      { is_dir: false, indexed: true, ai_status: 'failed' },
      { is_dir: false, indexed: true, ai_status: 'running' },
      { is_dir: false, indexed: true, ai_status: 'pending' },
    ],
  });
  assert.match(tri, /tree-dir-core tree-dir-core-tri tree-dot-pulse/);
  assert.match(tri, /--core-c1:var\(--danger\);--core-c2:var\(--accent\);--core-c3:var\(--warning\)/);

  // 全部完成且无待审/异常：进度 100%、无中心点、比例文字变绿
  const allDone = store.dirStatusHtml({
    is_dir: true, file_count: 2, done_count: 2, tag_cnt: 0,
    children: [{ is_dir: false, indexed: true, ai_status: 'approved' }],
  });
  assert.match(allDone, /tree-dir-ring is-done" style="--pct:100%"/);
  assert.doesNotMatch(allDone, /tree-dir-core/);
  assert.match(allDone, /<span class="tree-dir-ratio is-done">2\/2<\/span>/);
});
