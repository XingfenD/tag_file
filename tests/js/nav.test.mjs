import test from 'node:test';
import assert from 'node:assert';
import { loadCore } from './helpers.mjs';

// ── Command palette filtering ──

test('an empty query lists every entry', () => {
  const s = loadCore(['nav.js'], { document: { addEventListener: () => {} }, Alpine: { store: () => null } });
  const all = s.COMMAND_ITEMS;
  assert.equal(s.commandMatches(all, '').length, all.length);
  assert.equal(s.commandMatches(all, '   ').length, all.length);
});

test('the query narrows by label and hint, case-insensitively', () => {
  const s = loadCore(['nav.js'], { document: { addEventListener: () => {} }, Alpine: { store: () => null } });
  assert.deepEqual(s.commandMatches(s.COMMAND_ITEMS, '审').map((i) => i.href), ['/review']);
  assert.deepEqual(s.commandMatches(s.COMMAND_ITEMS, '搜索').map((i) => i.href), ['/search']);
  assert.deepEqual(s.commandMatches(s.COMMAND_ITEMS, '无此入口'), []);
});

// ── Sidebar badge store ──

function loadNav() {
  const listeners = {};
  const stores = {};
  const calls = [];
  const sandbox = loadCore(['utils.js', 'events.js', 'nav.js'], {
    document: { addEventListener: (evt, fn) => { (listeners[evt] = listeners[evt] || []).push(fn); } },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    window: { EventSource: function () { this.addEventListener = () => {}; this.close = () => {}; } },
    API: {
      get: async (url) => {
        calls.push(url);
        if (url.indexOf('/api/ai/suggestions') === 0) return { ok: true, pagination: { total: 4 } };
        if (url.indexOf('/api/ai/tasks') === 0) return { ok: true, pagination: { total: 2 } };
        return { ok: false };
      },
    },
    Alpine: { store: (name, obj) => { if (obj) stores[name] = obj; return stores[name]; } },
  });
  (listeners['alpine:init'] || []).forEach((fn) => fn());
  return { store: stores.nav, calls, sandbox };
}

test('the nav badge reads pending suggestions and running tasks', async () => {
  const { store, calls, sandbox } = loadNav();
  await store.refresh();
  assert.equal(store.pending, 4);
  assert.equal(store.running, 2);
  assert.ok(calls.some((u) => u.indexOf('/api/ai/suggestions') === 0));
  assert.ok(calls.some((u) => u.indexOf('/api/ai/tasks?status=running') === 0));
  assert.equal(sandbox.navBadgeTitle(4, 2), '待审 4 · 运行中 2');
  assert.equal(sandbox.navBadgeTitle(0, 0), '');
});
