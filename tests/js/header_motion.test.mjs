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

// 滚动进度是连续量：0 在顶部，range 处到 1，中间线性。
test('headerProgress interpolates linearly and clamps at both ends', () => {
  const s = loadSidebar();

  assert.equal(s.headerProgress(0), 0);
  assert.equal(s.headerProgress(-20), 0);
  assert.equal(s.headerProgress(40), 0.5);
  assert.equal(s.headerProgress(80), 1);
  assert.equal(s.headerProgress(400), 1);
  assert.equal(s.headerProgress(30, 60), 0.5);
});

test('bindHeaderScroll writes the progress variable and never hides the header', () => {
  const props = {};
  const scrollListeners = [];
  let classToggles = 0;

  const headerEl = {
    matches: () => false,
    offsetHeight: 55,
    classList: { contains: () => false, toggle: () => { classToggles++; } },
  };
  const mainEl = {
    scrollTop: 0,
    scrollHeight: 1000,
    clientHeight: 500,
    querySelector: (sel) => {
      if (sel === '.page-header') return headerEl;
      if (sel === '.dir-sidebar') return {};
      return null;
    },
    addEventListener: (evt, fn) => { if (evt === 'scroll') scrollListeners.push(fn); },
    classList: { toggle: () => { classToggles++; } },
    style: { setProperty: (k, v) => { props[k] = v; } },
  };

  loadSidebar({
    document: { querySelector: (sel) => (sel === '.main' ? mainEl : null) },
    window: {
      requestAnimationFrame: (fn) => fn(),
      getComputedStyle: () => ({ marginBottom: '16px' }),
    },
  });

  assert.equal(scrollListeners.length, 1);
  assert.equal(props['--header-progress'], '0.0000');

  mainEl.scrollTop = 35.5;
  scrollListeners[0]();
  assert.ok(Math.abs(parseFloat(props['--header-progress']) - 0.5) < 1e-4);
  mainEl.scrollTop = 71;
  scrollListeners[0]();
  assert.equal(parseFloat(props['--header-progress']), 1);

  mainEl.scrollTop = 200;
  scrollListeners[0]();
  assert.equal(parseFloat(props['--header-progress']), 1);
  assert.equal(classToggles, 0, 'the continuous header must not toggle state classes');
});

// 工作台的标题已经固定在目录栏顶部，没有整页滚动可跟随。
test('bindHeaderScroll leaves workbench rail headers alone', () => {
  const listeners = [];
  let wrote = false;
  const headerEl = { classList: { contains: (c) => c === 'page-header--rail' } };
  const mainEl = {
    scrollTop: 40,
    querySelector: () => headerEl,
    addEventListener: (evt, fn) => listeners.push(fn),
    style: { setProperty: () => { wrote = true; } },
  };

  loadSidebar({ document: { querySelector: (sel) => (sel === '.main' ? mainEl : null) } });

  assert.equal(listeners.length, 0);
  assert.equal(wrote, false);
});

// 可滚距离不足一个行程时，范围取可滚距离。
test('headerScrollRange shrinks to the available scroll distance', () => {
  const s = loadSidebar();

  assert.equal(s.headerScrollRange(1000, 500), 80);
  assert.equal(s.headerScrollRange(812, 766), 46);
  assert.equal(s.headerScrollRange(500, 500), 80);
  assert.equal(s.headerScrollRange(300, 500), 80);
});

// 没有目录侧栏的页面（如文件管理）不做标题收缩。
test('bindHeaderScroll skips pages without a rail sidebar', () => {
  const listeners = [];
  let wrote = false;
  const headerEl = { classList: { contains: () => false } };
  const mainEl = {
    scrollTop: 40,
    querySelector: (sel) => (sel === '.page-header' ? headerEl : null),
    addEventListener: (evt, fn) => listeners.push(fn),
    style: { setProperty: () => { wrote = true; } },
  };

  loadSidebar({ document: { querySelector: (sel) => (sel === '.main' ? mainEl : null) } });

  assert.equal(listeners.length, 0);
  assert.equal(wrote, false);
});

// 短页面滚到底时 scrollTop 常常差不到 1px；最后这一段必须收满。
test('bindHeaderScroll pins the progress at the bottom of a short page', () => {
  const props = {};
  const listeners = [];
  const headerEl = { classList: { contains: () => false } };
  const mainEl = {
    scrollTop: 0,
    scrollHeight: 539,
    clientHeight: 500,
    querySelector: (sel) => (sel === '.page-header' ? headerEl : {}),
    addEventListener: (evt, fn) => { if (evt === 'scroll') listeners.push(fn); },
    style: { setProperty: (k, v) => { props[k] = v; } },
  };

  loadSidebar({
    document: { querySelector: (sel) => (sel === '.main' ? mainEl : null) },
    window: { requestAnimationFrame: (fn) => fn() },
  });

  mainEl.scrollTop = 38.5;
  listeners[0]();
  assert.equal(props['--header-progress'], '1.0000');
});

// 进度范围就是「标题高度 + 下边距」：内容顶端到达原标题栏顶时动画收满。
test('headerTravelRange spans the header block down to the content top', () => {
  const s = loadSidebar();

  assert.equal(s.headerTravelRange(55, 16), 71);
  assert.equal(s.headerTravelRange(45, 26), 71);
  assert.equal(s.headerTravelRange(0, 0), 80);
  assert.equal(s.headerTravelRange(0, 0, 120), 120);
});

// 异步内容或窗口尺寸变化后，进度在下一次滚动前就要重算。
test('bindHeaderScroll recomputes on resize and content resize', () => {
  const props = {};
  const resizeListeners = [];
  const observed = [];
  let roCallback;
  const layoutEl = {};
  const headerEl = {
    offsetHeight: 55,
    classList: { contains: () => false },
  };
  const mainEl = {
    scrollTop: 0,
    scrollHeight: 1000,
    clientHeight: 500,
    querySelector: (sel) => {
      if (sel === '.page-header') return headerEl;
      if (sel === '.dir-sidebar') return {};
      if (sel === '.page-layout') return layoutEl;
      return null;
    },
    addEventListener: () => {},
    style: { setProperty: (k, v) => { props[k] = v; } },
  };
  function ResizeObserver(cb) {
    roCallback = cb;
    this.observe = (el) => observed.push(el);
  }

  loadSidebar({
    document: { querySelector: (sel) => (sel === '.main' ? mainEl : null) },
    window: {
      requestAnimationFrame: (fn) => fn(),
      getComputedStyle: () => ({ marginBottom: '16px' }),
      addEventListener: (evt, fn) => { if (evt === 'resize') resizeListeners.push(fn); },
      ResizeObserver,
    },
  });

  assert.deepEqual(observed, [layoutEl]);
  assert.equal(resizeListeners.length, 1);

  mainEl.scrollTop = 35.5;
  resizeListeners[0]();
  assert.ok(Math.abs(parseFloat(props['--header-progress']) - 0.5) < 1e-4);

  mainEl.scrollTop = 71;
  roCallback();
  assert.equal(parseFloat(props['--header-progress']), 1);
});
