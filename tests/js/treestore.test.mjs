import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

test('directoryTree keeps its nodes in the factory closure, not on the Alpine store', async () => {
  const listeners = {};
  const sandbox = {
    document: { addEventListener: (evt, fn) => { listeners[evt] = fn; } },
    Alpine: { data: (name, fn) => { if (name === 'directoryTree') sandbox.factory = fn; } },
    console,
    API: { get: async () => ({ ok: true, tree: [{ name: 'a.txt', path: 'a.txt', is_dir: false }] }) },
    sessionStorage: { getItem: () => null, setItem: () => {} },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  };
  vm.createContext(sandbox);
  vm.runInContext(readFileSync(path.join(ROOT, 'cmd/webui/static/js/core/tree.js'), 'utf8'), sandbox, {
    filename: 'core/tree.js',
  });
  listeners['alpine:init']();

  const store = sandbox.factory({});
  // load() is where the tree array would leak into the reactive graph if it
  // were assigned to `this` instead of staying in the closure.
  store.$nextTick = (fn) => fn();
  store.afterRender = () => {};
  await store.load();

  assert.ok(!('tree' in store), 'the tree must stay out of the reactive graph (no this.tree)');
  assert.ok(!('nodes' in store), 'the node array must stay in the factory closure');
});
