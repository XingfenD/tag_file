import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore, mountAlpine } from './helpers.mjs';

/* ── 原语 ── */
function core() {
  return loadCore(['components.js'], {
    document: { addEventListener: () => {} },
    Alpine: { data: () => {}, effect: () => {} },
  });
}

test('suggestStep wraps in both directions and no-ops on empty', () => {
  const s = core();
  assert.equal(s.suggestStep(-1, 3, 1), 0);
  assert.equal(s.suggestStep(0, 3, -1), 2);
  assert.equal(s.suggestStep(2, 3, 1), 0);
  assert.equal(s.suggestStep(-1, 0, 1), -1);
});

/* ── tagSearch 宿主（selectFirstOnEnter: true）── */
function mountTagSearch(n) {
  const factories = {};
  loadCore(['components.js'], {
    document: { addEventListener: (evt, fn) => { if (evt === 'alpine:init') fn(); } },
    Alpine: { data: (name, factory) => { factories[name] = factory; }, effect: () => {} },
  });
  const tags = Array.from({ length: n }, (_, i) => ({ id: i, name: 'tag' + i, path: 'tag' + i, cat: 'c' }));
  const m = factories.tagSearch({ tags });
  m.$dispatch = () => {};
  m.init();
  return m;
}

const key = (m, k, obj) => m.onKeydown(Object.assign({ key: k, preventDefault: () => { obj.prevented = true; }, stopPropagation: () => {} }, obj || {}));

test('creating dropdown instances registers no window listeners', () => {
  const factories = {};
  const added = [];
  loadCore(['components.js'], {
    document: { addEventListener: (evt, fn) => { if (evt === 'alpine:init') fn(); } },
    Alpine: { data: (name, fn) => { factories[name] = fn; }, effect: () => {} },
    window: { addEventListener: (evt) => { added.push(evt); } },
  });
  for (let i = 0; i < 5; i++) {
    factories.tagSearch({ tags: [] }).init();
    factories.selectMenu({ options: [] }).init();
  }
  assert.deepEqual(added, []);
});

test('tagSearch arrow keys open the list and wrap the highlight', () => {
  const m = mountTagSearch(2);
  m.value = 'tag';
  const ev = { prevented: false };
  key(m, 'ArrowDown', ev);
  assert.equal(m.open, true);
  assert.equal(m.highlight, 0);
  key(m, 'ArrowDown', ev);
  assert.equal(m.highlight, 1);
  key(m, 'ArrowDown', ev);
  assert.equal(m.highlight, 0);
  key(m, 'ArrowUp', ev);
  assert.equal(m.highlight, 1);
  assert.equal(ev.prevented, true);
});

test('tagSearch Enter with no highlight picks the first item', () => {
  const m = mountTagSearch(2);
  m.value = 'tag';
  m.render();
  assert.equal(m.highlight, -1);
  const ev = { prevented: false };
  key(m, 'Enter', ev);
  assert.equal(ev.prevented, true);
  assert.equal(m.value, 'tag0');
});

test('tagSearch Escape closes and resets', () => {
  const m = mountTagSearch(2);
  m.value = 'tag';
  m.render();
  key(m, 'Escape', {});
  assert.equal(m.open, false);
  assert.equal(m.highlight, -1);
});

test('tagSearch Escape is consumed by the open list and bubbles when closed', () => {
  const m = mountTagSearch(2);
  m.value = 'tag';
  m.render();
  let stopped = 0;
  key(m, 'Escape', { stopPropagation: () => { stopped++; } });
  assert.equal(m.open, false);
  assert.equal(stopped, 1);
  // 列表已关：事件必须继续冒泡，外层弹窗才能接住第二次 Esc。
  key(m, 'Escape', { stopPropagation: () => { stopped++; } });
  assert.equal(stopped, 1);
});

/* ── review 页目录联想宿主（selectFirstOnEnter: false）── */
function loadReviewPage() {
  const { obj } = mountAlpine(['pages/review/main.js'], 'reviewPage', {
    core: ['utils.js', 'components.js'],
    stubs: {
      window: {},
      sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    },
  });
  return obj;
}

test('dir suggestions: arrows wrap, bare Enter submits, Escape closes', () => {
  const p = loadReviewPage();
  p.dirOptions = ['a', 'ab'];
  p.dirLoaded = true;
  p.dir = '';
  const ev = { prevented: false };
  p.onDirKeydown({ key: 'ArrowDown', preventDefault: () => { ev.prevented = true; } });
  assert.equal(p.dirOpen, true);
  assert.equal(p.dirHighlight, 0);
  p.onDirKeydown({ key: 'ArrowDown', preventDefault: () => {} });
  assert.equal(p.dirHighlight, 1);
  p.onDirKeydown({ key: 'ArrowUp', preventDefault: () => {} });
  assert.equal(p.dirHighlight, 0);
  p.onDirKeydown({ key: 'Enter', preventDefault: () => { ev.prevented = true; } });
  assert.equal(ev.prevented, true);
  assert.equal(p.dir, 'a');
  // 聚焦/输入会重开列表并把高亮清零；此时 Enter 必须放行给表单提交。
  p.onDirKeydown({ key: 'Escape', preventDefault: () => {}, stopPropagation: () => {} });
  assert.equal(p.dirOpen, false);
  assert.equal(p.dirHighlight, -1);
  p.openDir();
  assert.equal(p.dirOpen, true);
  const ev2 = { prevented: false };
  p.onDirKeydown({ key: 'Enter', preventDefault: () => { ev2.prevented = true; } });
  assert.equal(ev2.prevented, false);
  assert.equal(p.dir, 'a');
});
