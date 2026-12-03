import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore } from './helpers.mjs';

// ── Command palette filtering ──

const INJECTED = [
  { label: '首页', hint: '控制台', href: '/' },
  { label: 'AI打标', hint: '识别任务与待审建议', href: '/review' },
  { label: '标签搜索', hint: '按条件找文件', href: '/search' },
];

function loadPalette() {
  return loadCore(['nav.js'], {
    document: { addEventListener: () => {} },
    window: { TAGFILE_COMMAND_ITEMS: INJECTED },
    Alpine: { store: () => null },
  });
}

test('the palette reads the nav list injected by the template', () => {
  const s = loadPalette();
  assert.deepEqual(Array.from(s.COMMAND_ITEMS), INJECTED);
});

test('an empty query lists every entry', () => {
  const s = loadPalette();
  const all = s.COMMAND_ITEMS;
  assert.equal(s.commandMatches(all, '').length, all.length);
  assert.equal(s.commandMatches(all, '   ').length, all.length);
});

test('the query narrows by label and hint, case-insensitively', () => {
  const s = loadPalette();
  assert.deepEqual(Array.from(s.commandMatches(s.COMMAND_ITEMS, '审'), (i) => i.href), ['/review']);
  assert.deepEqual(Array.from(s.commandMatches(s.COMMAND_ITEMS, '搜索'), (i) => i.href), ['/search']);
  assert.deepEqual(Array.from(s.commandMatches(s.COMMAND_ITEMS, '无此入口')), []);
});

// ── Sidebar badge store ──

function loadNav() {
  const listeners = {};
  const stores = {};
  const calls = [];
  const sandbox = loadCore(['utils.js', 'events.js', 'components.js', 'nav.js'], {
    document: {
      addEventListener: (evt, fn) => { (listeners[evt] = listeners[evt] || []).push(fn); },
      getElementById: () => null,
    },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    window: { location: {}, TAGFILE_COMMAND_ITEMS: INJECTED, EventSource: function () { this.addEventListener = () => {}; this.close = () => {}; } },
    API: {
      get: async (url) => {
        calls.push(url);
        if (url === '/api/stats') return { ok: true, stats: { pending_suggestions: 4, running_tasks: 2 } };
        return { ok: false };
      },
    },
    Alpine: {
      store: (name, obj) => { if (obj) stores[name] = obj; return stores[name]; },
      data: () => {},
      nextTick: (fn) => fn(),
    },
  });
  (listeners['alpine:init'] || []).forEach((fn) => fn());
  return { store: stores.nav, calls, sandbox };
}

test('the nav badge reads pending suggestions and running tasks', async () => {
  const { store, calls, sandbox } = loadNav();
  calls.length = 0;
  await store.refresh();
  assert.equal(store.pending, 4);
  assert.equal(store.running, 2);
  assert.deepEqual(calls, ['/api/stats']);
  assert.equal(sandbox.navBadgeTitle(4, 2), '待审 4 · 运行中 2');
  assert.equal(sandbox.navBadgeTitle(0, 0), '');
});

test('the command palette moves the highlight with the arrow keys and enters the selection', () => {
  const { store, sandbox } = loadNav();
  const palette = sandbox.Alpine.store('palette');
  palette.show();
  assert.equal(palette.open, true);
  assert.equal(palette.highlight, 0);

  const down = { key: 'ArrowDown', preventDefault: () => {} };
  palette.onKeydown(down);
  assert.equal(palette.highlight, 1);
  palette.onKeydown(down);
  assert.equal(palette.highlight, 2);
  palette.onKeydown({ key: 'ArrowUp', preventDefault: () => {} });
  assert.equal(palette.highlight, 1);

  palette.onKeydown({ key: 'Enter', preventDefault: () => {} });
  assert.equal(sandbox.window.location.href, palette.items[1].href);
  assert.equal(store.pending, 0);
});

test('the command palette consumes Escape while open and bubbles it when closed', () => {
  const { sandbox } = loadNav();
  const palette = sandbox.Alpine.store('palette');
  palette.show();
  let stopped = 0;
  palette.onKeydown({ key: 'Escape', preventDefault: () => {}, stopPropagation: () => { stopped++; } });
  assert.equal(palette.open, false);
  assert.equal(stopped, 1);
  palette.onKeydown({ key: 'Escape', preventDefault: () => {}, stopPropagation: () => { stopped++; } });
  assert.equal(stopped, 1);
});
