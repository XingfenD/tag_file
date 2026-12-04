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
