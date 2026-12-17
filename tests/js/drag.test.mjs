import assert from 'node:assert/strict';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { loadCore } from './helpers.mjs';

function createDragEnv({ hit = () => null, useRaf = false } = {}) {
  const dom = new JSDOM('<!doctype html><html><body></body></html>', { pretendToBeVisual: true });
  const doc = dom.window.document;
  const win = dom.window;
  const listeners = new Map();
  const captureOf = (opts) => !!(typeof opts === 'boolean' ? opts : opts && opts.capture);
  const track = (target) => {
    const add = target.addEventListener.bind(target);
    const remove = target.removeEventListener.bind(target);
    target.addEventListener = (type, fn, opts) => {
      const key = type + '|' + captureOf(opts);
      if (!listeners.has(key)) listeners.set(key, new Set());
      listeners.get(key).add(fn);
      return add(type, fn, opts);
    };
    target.removeEventListener = (type, fn, opts) => {
      const set = listeners.get(type + '|' + captureOf(opts));
      if (set) set.delete(fn);
      return remove(type, fn, opts);
    };
  };
  track(doc);
  track(win);
  doc.elementFromPoint = (x, y) => hit(x, y);
  win.getSelection = () => ({ removeAllRanges: () => {} });

  const timers = [];
  const rafQueue = [];
  const stubs = {
    document: doc,
    window: win,
    setTimeout: (fn, ms) => {
      timers.push({ fn, ms });
      return timers.length;
    },
    clearTimeout: (id) => { if (timers[id - 1]) timers[id - 1].fn = null; },
  };
  if (useRaf) {
    stubs.requestAnimationFrame = (fn) => { rafQueue.push(fn); return rafQueue.length; };
    stubs.cancelAnimationFrame = (id) => { if (rafQueue[id - 1]) rafQueue[id - 1] = null; };
  }
  const sandbox = loadCore(['drag.js'], stubs);

  const dispatch = (target, type, props = {}) => {
    const ev = new win.Event(type, { bubbles: true, cancelable: true });
    Object.assign(ev, props);
    target.dispatchEvent(ev);
    return ev;
  };
  const countListeners = () => {
    let n = 0;
    for (const set of listeners.values()) n += set.size;
    return n;
  };

  return {
    doc,
    win,
    createTargetDrag: sandbox.createTargetDrag,
    timers,
    activeListenerCount: countListeners,
    emitDoc: (type, props) => dispatch(doc, type, props),
    emitWin: (type, props) => dispatch(win, type, props),
    fire: (target, type, props) => dispatch(target, type, props),
    lastTimer: () => timers[timers.length - 1],
    flushRaf: () => {
      const batch = rafQueue.splice(0, rafQueue.length);
      for (const fn of batch) if (fn) fn();
    },
  };
}

function makeTreeItem(doc, id, name, withChild = false) {
  const li = doc.createElement('li');
  li.className = 'tag-tree-node';
  li.id = 'node-' + id;
  li.setAttribute('data-tag-id', String(id));
  li.setAttribute('data-tag-name', name);
  const row = doc.createElement('div');
  row.className = 'tag-tree-row-main';
  const btn = doc.createElement('button');
  btn.className = 'btn';
  row.appendChild(btn);
  li.appendChild(row);
  let child = null;
  let childUl = null;
  if (withChild) {
    childUl = doc.createElement('ul');
    childUl.className = 'tree-children';
    child = makeTreeItem(doc, id * 10, name + '-child');
    childUl.appendChild(child.li);
    li.appendChild(childUl);
  }
  return { li, row, btn, child, childUl };
}

test('non-primary clicks, filtered controls, outside-handle clicks, and sub-threshold jitter never start a drag', () => {
  const env = createDragEnv();
  const root = env.doc.createElement('div');
  const a = makeTreeItem(env.doc, 1, 'A', true);
  root.appendChild(a.li);

  let starts = 0;
  env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    handleSelector: ':scope > .tag-tree-row-main',
    filterSelector: 'button',
    threshold: 5,
    onStart: () => { starts++; },
  });

  for (const [id, target, props] of [
    [1, a.row, { button: 2, clientX: 20, clientY: 20 }],
    [2, a.btn, { button: 0, clientX: 20, clientY: 20 }],
    [3, a.childUl, { button: 0, clientX: 20, clientY: 20 }],
  ]) {
    env.fire(target, 'pointerdown', { pointerId: id, ...props });
    env.emitDoc('pointermove', { pointerId: id, clientX: 60, clientY: 60 });
    env.emitDoc('pointerup', { pointerId: id, clientX: 60, clientY: 60 });
  }

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 4, clientX: 20, clientY: 20 });
  env.emitDoc('pointermove', { pointerId: 4, clientX: 23, clientY: 22 });
  env.emitDoc('pointerup', { pointerId: 4, clientX: 23, clientY: 22 });

  assert.equal(starts, 0);
  assert.equal(env.doc.body.children.length, 0);
  assert.equal(env.activeListenerCount(), 0);
});

test('dragging skips descendants, clones only the preview row, deduplicates hover, and reports drop target', () => {
  let hitEl = null;
  const env = createDragEnv({ hit: () => hitEl });
  const root = env.doc.createElement('div');
  const zone = env.doc.createElement('div');
  zone.className = 'drop-zone';
  zone.id = 'drag-root-zone';
  root.appendChild(zone);
  const a = makeTreeItem(env.doc, 1, 'A', true);
  const b = makeTreeItem(env.doc, 2, 'B');
  root.appendChild(a.li);
  root.appendChild(b.li);

  const hovers = [];
  const events = [];
  env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    zoneSelector: '.drop-zone',
    previewSelector: ':scope > .tag-tree-row-main',
    onStart: (src) => events.push(['start', src]),
    onHover: (target) => hovers.push(target ? [target.type, target.el] : null),
    onEnd: (src, target, meta) => events.push(['end', src, target, meta]),
  });

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 1, clientX: 30, clientY: 30 });
  hitEl = a.child.row;
  env.emitDoc('pointermove', { pointerId: 1, clientX: 40, clientY: 30 });
  assert.equal(events[0][0], 'start');
  assert.equal(a.li.classList.contains('drag-source'), true);
  assert.equal(env.doc.body.classList.contains('drag-active'), true);
  assert.equal(a.child.li.classList.contains('drag-target'), false);

  const preview = env.doc.body.children[0];
  assert.equal(preview.classList.contains('drag-preview'), true);
  assert.equal(preview.id, '');
  assert.equal(preview.querySelector('.tree-children'), null);
  assert.ok(preview.querySelector('.tag-tree-row-main'));

  hitEl = b.row;
  env.emitDoc('pointermove', { pointerId: 1, clientX: 45, clientY: 80 });
  env.emitDoc('pointermove', { pointerId: 1, clientX: 46, clientY: 81 });
  assert.equal(b.li.classList.contains('drag-target'), true);
  assert.equal(hovers.length, 1);
  assert.equal(hovers[0][0], 'item');
  assert.equal(hovers[0][1], b.li);

  hitEl = zone;
  env.emitDoc('pointermove', { pointerId: 1, clientX: 47, clientY: 5 });
  assert.equal(b.li.classList.contains('drag-target'), false);
  assert.equal(zone.classList.contains('drop-active'), true);

  env.emitDoc('pointerup', { pointerId: 1, clientX: 47, clientY: 5 });
  assert.equal(zone.classList.contains('drop-active'), false);
  assert.equal(a.li.classList.contains('drag-source'), false);
  assert.equal(env.doc.body.classList.contains('drag-active'), false);
  assert.equal(env.doc.body.children.length, 0);
  assert.equal(events[1][1], a.li);
  assert.equal(events[1][2].type, 'zone');
  assert.equal(events[1][2].el, zone);
  assert.equal(events[1][3].cancelled, false);

  const clickEv = env.emitDoc('click', {});
  assert.equal(clickEv.defaultPrevented, true);
  assert.equal(env.activeListenerCount(), 0);
});

test('Escape, window blur (pending and active), and destroy cancel cleanly with zero leaked listeners', () => {
  let hitEl = null;
  const env = createDragEnv({ hit: () => hitEl });
  const root = env.doc.createElement('div');
  const a = makeTreeItem(env.doc, 1, 'A');
  const b = makeTreeItem(env.doc, 2, 'B');
  root.appendChild(a.li);
  root.appendChild(b.li);

  let rootDown = 0;
  const addRoot = root.addEventListener.bind(root);
  const removeRoot = root.removeEventListener.bind(root);
  root.addEventListener = (type, fn, opts) => {
    if (type === 'pointerdown') rootDown++;
    return addRoot(type, fn, opts);
  };
  root.removeEventListener = (type, fn, opts) => {
    if (type === 'pointerdown') rootDown--;
    return removeRoot(type, fn, opts);
  };

  const ends = [];
  const ctrl = env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    onEnd: (src, target, meta) => ends.push({ src, target, meta }),
  });

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 1, clientX: 10, clientY: 10 });
  env.emitWin('blur', {});
  assert.equal(env.activeListenerCount(), 0);
  assert.equal(ends.length, 0);

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 2, clientX: 10, clientY: 10 });
  hitEl = b.row;
  env.emitDoc('pointermove', { pointerId: 2, clientX: 30, clientY: 10 });
  env.emitDoc('keydown', { key: 'Escape' });
  assert.equal(b.li.classList.contains('drag-target'), false);
  assert.equal(a.li.classList.contains('drag-source'), false);
  assert.equal(env.doc.body.children.length, 0);
  assert.equal(env.activeListenerCount(), 0);
  assert.equal(ends[0].target, null);
  assert.equal(ends[0].meta.cancelled, true);

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 3, clientX: 10, clientY: 10 });
  env.emitDoc('pointermove', { pointerId: 3, clientX: 30, clientY: 10 });
  env.emitWin('blur', {});
  assert.equal(env.activeListenerCount(), 0);
  assert.equal(ends[1].meta.cancelled, true);

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 4, clientX: 10, clientY: 10 });
  env.emitDoc('pointermove', { pointerId: 4, clientX: 30, clientY: 10 });
  ctrl.destroy();
  assert.equal(ends[2].meta.cancelled, true);
  assert.equal(ends[2].meta.destroyed, true);
  assert.equal(env.activeListenerCount(), 0);
  assert.equal(rootDown, 0);
});

test('touch yields to scroll before hold delay and locks touchmove scroll once activated', () => {
  const env = createDragEnv();
  const root = env.doc.createElement('div');
  const a = makeTreeItem(env.doc, 1, 'A');
  root.appendChild(a.li);

  let starts = 0;
  env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    touchDelay: 120,
    threshold: 5,
    onStart: () => { starts++; },
  });

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 1, pointerType: 'touch', clientX: 10, clientY: 10 });
  let prevented = false;
  env.emitDoc('touchmove', { preventDefault: () => { prevented = true; } });
  assert.equal(prevented, false);
  const firstTimer = env.lastTimer();
  env.emitDoc('pointermove', { pointerId: 1, pointerType: 'touch', clientX: 10, clientY: 25 });
  assert.equal(firstTimer.fn, null);
  assert.equal(starts, 0);
  assert.equal(env.activeListenerCount(), 0);

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 2, pointerType: 'touch', clientX: 10, clientY: 10 });
  const holdTimer = env.lastTimer();
  assert.equal(holdTimer.ms, 120);
  holdTimer.fn();
  assert.equal(starts, 1);

  const touchMove = env.emitDoc('touchmove', {});
  assert.equal(touchMove.defaultPrevented, true);
  env.emitDoc('pointercancel', { pointerId: 2, pointerType: 'touch' });
  assert.equal(env.activeListenerCount(), 0);
});

test('pointerup resolves final release coordinates before rAF flushes', () => {
  let hitEl = null;
  const env = createDragEnv({ hit: () => hitEl, useRaf: true });
  const root = env.doc.createElement('div');
  const a = makeTreeItem(env.doc, 1, 'A');
  const b = makeTreeItem(env.doc, 2, 'B');
  root.appendChild(a.li);
  root.appendChild(b.li);

  let dropped = null;
  env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    onEnd: (_src, target) => { dropped = target; },
  });

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 1, clientX: 10, clientY: 10 });
  env.emitDoc('pointermove', { pointerId: 1, clientX: 25, clientY: 10 });
  hitEl = b.row;
  env.emitDoc('pointermove', { pointerId: 1, clientX: 25, clientY: 90 });
  env.emitDoc('pointerup', { pointerId: 1, clientX: 25, clientY: 90 });

  assert.equal(dropped.type, 'item');
  assert.equal(dropped.el, b.li);
});

test('auto-scrolls near top/bottom edges only when pointer is horizontally inside container', () => {
  const env = createDragEnv({ useRaf: true });
  const root = env.doc.createElement('div');
  Object.defineProperty(root, 'getBoundingClientRect', {
    value: () => ({ left: 100, top: 100, width: 300, height: 200, bottom: 300, right: 400 }),
  });
  Object.defineProperty(root, 'scrollTop', { value: 50, writable: true, configurable: true });
  Object.defineProperty(root, 'scrollHeight', { value: 600, writable: true, configurable: true });
  Object.defineProperty(root, 'clientHeight', { value: 200, writable: true, configurable: true });
  const a = makeTreeItem(env.doc, 1, 'A');
  root.appendChild(a.li);

  env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    scrollEdge: 32,
    scrollSpeed: 10,
  });

  env.fire(a.row, 'pointerdown', { button: 0, pointerId: 1, clientX: 150, clientY: 200 });
  env.emitDoc('pointermove', { pointerId: 1, clientX: 150, clientY: 295 });
  assert.ok(root.scrollTop > 50);

  const afterDown = root.scrollTop;
  env.emitDoc('pointermove', { pointerId: 1, clientX: 40, clientY: 295 });
  env.flushRaf();
  assert.equal(root.scrollTop, afterDown);

  env.emitDoc('pointermove', { pointerId: 1, clientX: 150, clientY: 105 });
  env.flushRaf();
  assert.ok(root.scrollTop < afterDown);

  env.emitDoc('pointerup', { pointerId: 1, clientX: 150, clientY: 105 });
});
