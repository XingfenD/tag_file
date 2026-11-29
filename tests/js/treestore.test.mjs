import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

// 目录树是工厂闭包里的裸 store，刻意不进 Alpine 响应式图（tree.js 头注）。
// 一旦整棵树挂到组件对象上（this.tree = …），每次 tick 都会深度代理整棵树。
test('directoryTree keeps its node array out of the reactive store', () => {
  const listeners = {};
  let factory = null;
  const sandbox = {
    document: { addEventListener: (evt, fn) => { listeners[evt] = fn; } },
    console,
    API: { get: async () => ({ ok: true, tree: [] }) },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  };
  vm.createContext(sandbox);
  sandbox.Alpine = { data: (name, fn) => { if (name === 'directoryTree') factory = fn; } };
  vm.runInContext(
    readFileSync(path.join(ROOT, 'cmd/webui/static/js/core/tree.js'), 'utf8'),
    sandbox,
    { filename: 'tree.js' },
  );
  listeners['alpine:init']();
  const store = factory({});
  assert.ok(!('tree' in store), 'the tree must stay in the factory closure, not on the Alpine store');
  assert.ok(!('nodes' in store), 'the node array must stay in the factory closure');
});
