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
