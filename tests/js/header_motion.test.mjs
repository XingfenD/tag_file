import test from 'node:test';
import assert from 'node:assert';
import { loadCore } from './helpers.mjs';

function loadSidebar(stubs = {}) {
  return loadCore(['sidebar.js'], {
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    document: {
      documentElement: { style: { setProperty: () => {}, removeProperty: () => {} }, classList: { toggle: () => false } },
      getElementById: () => null,
      querySelectorAll: () => [],
      querySelector: () => null,
      ...(stubs.document || {}),
    },
    ...(stubs.window ? { window: stubs.window } : {}),
  });
}

test('computeHeaderMotion stays full at top, hides on scroll down, and compacts on scroll up', () => {
  const s = loadSidebar();

  // 顶部静止区：完整展示
  const atTop = s.computeHeaderMotion(0, 10, false);
  assert.deepEqual(atTop, { compact: false, hidden: false, nextPrevY: 10 });

  // 向下滚动超过阈值：收起让出视野
  const down = s.computeHeaderMotion(10, 80, false);
  assert.deepEqual(down, { compact: true, hidden: true, nextPrevY: 80 });

  // 微小抖动（小于 6px）：保持隐藏且累积参考点
  const jitter = s.computeHeaderMotion(80, 77, true);
  assert.deepEqual(jitter, { compact: true, hidden: true, nextPrevY: 80 });

  // 明显向上回滚：以紧凑态浮现
  const up = s.computeHeaderMotion(80, 65, true);
  assert.deepEqual(up, { compact: true, hidden: false, nextPrevY: 65 });

  // 回到顶部：恢复完整态
  const backTop = s.computeHeaderMotion(65, 0, false);
  assert.deepEqual(backTop, { compact: false, hidden: false, nextPrevY: 0 });
});

test('computeHeaderMotion guards against bottom bounce and focus within header', () => {
  const s = loadSidebar();

  const bounce = s.computeHeaderMotion(400, 385, true, { atBottom: true });
  assert.deepEqual(bounce, { compact: true, hidden: true, nextPrevY: 385 });

  const focused = s.computeHeaderMotion(40, 120, false, { focusWithin: true });
  assert.deepEqual(focused, { compact: true, hidden: false, nextPrevY: 120 });
});

test('bindHeaderScroll toggles compact and hidden classes on .main scroll', () => {
  const headerClasses = new Set();
  const mainClasses = new Set();
  const scrollListeners = [];

  const headerEl = {
    matches: () => false,
    classList: {
      toggle: (cls, on) => (on ? headerClasses.add(cls) : headerClasses.delete(cls)),
    },
  };
  const mainEl = {
    scrollTop: 0,
    scrollHeight: 1000,
    clientHeight: 500,
    querySelector: (sel) => (sel === '.page-header' ? headerEl : null),
    addEventListener: (evt, fn) => { if (evt === 'scroll') scrollListeners.push(fn); },
    classList: {
      toggle: (cls, on) => (on ? mainClasses.add(cls) : mainClasses.delete(cls)),
    },
  };

  loadSidebar({
    document: { querySelector: (sel) => (sel === '.main' ? mainEl : null) },
    window: { requestAnimationFrame: (fn) => fn() },
  });

  assert.equal(scrollListeners.length, 1);

  mainEl.scrollTop = 120;
  scrollListeners[0]();
  assert.equal(headerClasses.has('is-compact'), true);
  assert.equal(headerClasses.has('is-hidden'), true);
  assert.equal(mainClasses.has('header-hidden'), true);

  mainEl.scrollTop = 90;
  scrollListeners[0]();
  assert.equal(headerClasses.has('is-compact'), true);
  assert.equal(headerClasses.has('is-hidden'), false);
  assert.equal(mainClasses.has('header-hidden'), false);
});
