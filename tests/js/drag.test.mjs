import assert from 'node:assert/strict';
import test from 'node:test';
import { loadCore } from './helpers.mjs';

class MiniNode {
  constructor(tag, classes = '', attrs = {}) {
    this.tagName = tag.toUpperCase();
    this.attrs = { ...attrs };
    this.id = attrs.id || '';
    this._classes = new Set(classes.split(/\s+/).filter(Boolean));
    this.children = [];
    this.parentNode = null;
    this.style = {};
    this._rect = { left: 10, top: 20, width: 200, height: 30, bottom: 50, right: 210 };
    this._listeners = new Map();
    this.classList = {
      add: (c) => this._classes.add(c),
      remove: (c) => this._classes.delete(c),
      contains: (c) => this._classes.has(c),
    };
  }
  appendChild(child) {
    if (child.parentNode) child.parentNode.removeChild(child);
    this.children.push(child);
    child.parentNode = this;
    return child;
  }
  removeChild(child) {
    const i = this.children.indexOf(child);
    if (i >= 0) this.children.splice(i, 1);
    child.parentNode = null;
    return child;
  }
  contains(node) {
    let cur = node;
    while (cur) {
      if (cur === this) return true;
      cur = cur.parentNode;
    }
    return false;
  }
  matches(selector) {
    return selector.split(',').some((part) => {
      const s = part.trim();
      if (!s) return false;
      if (s.startsWith('.')) return this._classes.has(s.slice(1));
      if (s.startsWith('#')) return this.id === s.slice(1);
      return this.tagName === s.toUpperCase();
    });
  }
  closest(selector) {
    let cur = this;
    while (cur) {
      if (cur.matches && cur.matches(selector)) return cur;
      cur = cur.parentNode;
    }
    return null;
  }
  querySelector(selector) {
    const s = selector.trim();
    if (s.startsWith(':scope > ')) {
      const sub = s.slice(':scope > '.length).trim();
      return this.children.find((c) => c.matches(sub)) || null;
    }
    for (const c of this.children) {
      if (c.matches(s)) return c;
      const hit = c.querySelector(s);
      if (hit) return hit;
    }
    return null;
  }
  cloneNode(deep) {
    const copy = new MiniNode(this.tagName, Array.from(this._classes).join(' '), { ...this.attrs });
    if (deep) {
      for (const c of this.children) copy.appendChild(c.cloneNode(true));
    }
    return copy;
  }
  removeAttribute(k) {
    delete this.attrs[k];
    if (k === 'id') this.id = '';
  }
  getBoundingClientRect() {
    return { ...this._rect };
  }
  addEventListener(type, fn) {
    if (!this._listeners.has(type)) this._listeners.set(type, new Set());
    this._listeners.get(type).add(fn);
  }
  removeEventListener(type, fn) {
    const set = this._listeners.get(type);
    if (set) set.delete(fn);
  }
  dispatch(type, event) {
    const set = this._listeners.get(type);
    if (!set) return;
    for (const fn of Array.from(set)) fn(event);
  }
}

function createDragEnv({ hit = () => null, useRaf = false } = {}) {
  const docListeners = new Map();
  const winListeners = new Map();
  const timers = [];
  const rafQueue = [];
  const body = new MiniNode('body');

  const bind = (map) => ({
    addEventListener(type, fn) {
      if (!map.has(type)) map.set(type, new Set());
      map.get(type).add(fn);
    },
    removeEventListener(type, fn) {
      const set = map.get(type);
      if (set) set.delete(fn);
    },
  });

  const emit = (map, type, evt) => {
    const set = map.get(type);
    if (!set) return;
    for (const fn of Array.from(set)) fn(evt);
  };

  const countListeners = (map) => {
    let n = 0;
    for (const set of map.values()) n += set.size;
    return n;
  };

  const document = {
    body,
    ...bind(docListeners),
    elementFromPoint: (x, y) => hit(x, y),
  };
  const window = {
    ...bind(winListeners),
    getSelection: () => ({ removeAllRanges: () => {} }),
  };

  const stubs = {
    document,
    window,
    setTimeout: (fn, ms) => {
      const entry = { fn, ms };
      timers.push(entry);
      return timers.length;
    },
    clearTimeout: (id) => { if (timers[id - 1]) timers[id - 1].fn = null; },
  };
  if (useRaf) {
    stubs.requestAnimationFrame = (fn) => { rafQueue.push(fn); return rafQueue.length; };
    stubs.cancelAnimationFrame = (id) => { if (rafQueue[id - 1]) rafQueue[id - 1] = null; };
  }

  const sandbox = loadCore(['drag.js'], stubs);

  return {
    createTargetDrag: sandbox.createTargetDrag,
    body,
    timers,
    activeListenerCount: () => countListeners(docListeners) + countListeners(winListeners),
    emitDoc: (type, evt) => emit(docListeners, type, evt),
    emitWin: (type, evt) => emit(winListeners, type, evt),
    lastTimer: () => timers[timers.length - 1],
    flushRaf: () => {
      const batch = rafQueue.splice(0, rafQueue.length);
      for (const fn of batch) if (fn) fn();
    },
  };
}

function makeTreeItem(id, name, withChild = false) {
  const li = new MiniNode('li', 'tag-tree-node', { id: 'node-' + id, 'data-tag-id': String(id), 'data-tag-name': name });
  const row = new MiniNode('div', 'tag-tree-row-main');
  const btn = new MiniNode('button', 'btn');
  row.appendChild(btn);
  li.appendChild(row);
  let child = null;
  let childUl = null;
  if (withChild) {
    childUl = new MiniNode('ul', 'tree-children');
    child = makeTreeItem(id * 10, name + '-child');
    childUl.appendChild(child.li);
    li.appendChild(childUl);
  }
  return { li, row, btn, child, childUl };
}

test('non-primary clicks, filtered controls, outside-handle clicks, and sub-threshold jitter never start a drag', () => {
  const env = createDragEnv();
  const root = new MiniNode('div');
  const a = makeTreeItem(1, 'A', true);
  root.appendChild(a.li);

  let starts = 0;
  env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    handleSelector: ':scope > .tag-tree-row-main',
    filterSelector: 'button',
    threshold: 5,
    onStart: () => { starts++; },
  });

  for (const [id, evt] of [
    [1, { button: 2, clientX: 20, clientY: 20, target: a.row }],
    [2, { button: 0, clientX: 20, clientY: 20, target: a.btn }],
    [3, { button: 0, clientX: 20, clientY: 20, target: a.childUl }],
  ]) {
    root.dispatch('pointerdown', { pointerId: id, ...evt });
    env.emitDoc('pointermove', { pointerId: id, clientX: 60, clientY: 60 });
    env.emitDoc('pointerup', { pointerId: id, clientX: 60, clientY: 60 });
  }

  root.dispatch('pointerdown', { button: 0, pointerId: 4, clientX: 20, clientY: 20, target: a.row });
  env.emitDoc('pointermove', { pointerId: 4, clientX: 23, clientY: 22 });
  env.emitDoc('pointerup', { pointerId: 4, clientX: 23, clientY: 22 });

  assert.equal(starts, 0);
  assert.equal(env.body.children.length, 0);
  assert.equal(env.activeListenerCount(), 0);
});

test('dragging skips descendants, clones only the preview row, deduplicates hover, and reports drop target', () => {
  let hitEl = null;
  const env = createDragEnv({ hit: () => hitEl });
  const root = new MiniNode('div');
  const zone = new MiniNode('div', 'drop-zone', { id: 'drag-root-zone' });
  const a = makeTreeItem(1, 'A', true);
  const b = makeTreeItem(2, 'B');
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

  root.dispatch('pointerdown', { button: 0, pointerId: 1, clientX: 30, clientY: 30, target: a.row });
  hitEl = a.child.row;
  env.emitDoc('pointermove', { pointerId: 1, clientX: 40, clientY: 30 });
  assert.equal(events[0][0], 'start');
  assert.equal(a.li.classList.contains('drag-source'), true);
  assert.equal(env.body.classList.contains('drag-active'), true);
  assert.equal(a.child.li.classList.contains('drag-target'), false);

  const preview = env.body.children[0];
  assert.equal(preview.classList.contains('drag-preview'), true);
  assert.equal(preview.id, '');
  assert.equal(preview.querySelector('.tree-children'), null);
  assert.ok(preview.querySelector('.tag-tree-row-main'));

  hitEl = b.row;
  env.emitDoc('pointermove', { pointerId: 1, clientX: 45, clientY: 80 });
  env.emitDoc('pointermove', { pointerId: 1, clientX: 46, clientY: 81 });
  assert.equal(b.li.classList.contains('drag-target'), true);
  assert.deepEqual(hovers, [['item', b.li]]);

  hitEl = zone;
  env.emitDoc('pointermove', { pointerId: 1, clientX: 47, clientY: 5 });
  assert.equal(b.li.classList.contains('drag-target'), false);
  assert.equal(zone.classList.contains('drop-active'), true);

  env.emitDoc('pointerup', { pointerId: 1, clientX: 47, clientY: 5 });
  assert.equal(zone.classList.contains('drop-active'), false);
  assert.equal(a.li.classList.contains('drag-source'), false);
  assert.equal(env.body.classList.contains('drag-active'), false);
  assert.equal(env.body.children.length, 0);
  assert.equal(events[1][1], a.li);
  assert.equal(events[1][2].type, 'zone');
  assert.equal(events[1][2].el, zone);
  assert.equal(events[1][3].cancelled, false);

  let clickBlocked = false;
  env.emitDoc('click', { preventDefault: () => { clickBlocked = true; }, stopPropagation: () => {} });
  assert.equal(clickBlocked, true);
  assert.equal(env.activeListenerCount(), 0);
});

test('Escape, window blur (pending and active), and destroy cancel cleanly with zero leaked listeners', () => {
  const root = new MiniNode('div');
  const a = makeTreeItem(1, 'A');
  const b = makeTreeItem(2, 'B');
  root.appendChild(a.li);
  root.appendChild(b.li);

  const env = createDragEnv({ hit: () => b.row });
  const ends = [];
  const ctrl = env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    onEnd: (src, target, meta) => ends.push({ src, target, meta }),
  });

  root.dispatch('pointerdown', { button: 0, pointerId: 1, clientX: 10, clientY: 10, target: a.row });
  env.emitWin('blur', {});
  assert.equal(env.activeListenerCount(), 0);
  assert.equal(ends.length, 0);

  root.dispatch('pointerdown', { button: 0, pointerId: 2, clientX: 10, clientY: 10, target: a.row });
  env.emitDoc('pointermove', { pointerId: 2, clientX: 30, clientY: 10 });
  env.emitDoc('keydown', { key: 'Escape', preventDefault: () => {} });
  assert.equal(b.li.classList.contains('drag-target'), false);
  assert.equal(a.li.classList.contains('drag-source'), false);
  assert.equal(env.body.children.length, 0);
  assert.equal(env.activeListenerCount(), 0);
  assert.equal(ends[0].target, null);
  assert.equal(ends[0].meta.cancelled, true);

  root.dispatch('pointerdown', { button: 0, pointerId: 3, clientX: 10, clientY: 10, target: a.row });
  env.emitDoc('pointermove', { pointerId: 3, clientX: 30, clientY: 10 });
  env.emitWin('blur', {});
  assert.equal(env.activeListenerCount(), 0);
  assert.equal(ends[1].meta.cancelled, true);

  root.dispatch('pointerdown', { button: 0, pointerId: 4, clientX: 10, clientY: 10, target: a.row });
  env.emitDoc('pointermove', { pointerId: 4, clientX: 30, clientY: 10 });
  ctrl.destroy();
  assert.equal(ends[2].meta.cancelled, true);
  assert.equal(ends[2].meta.destroyed, true);
  assert.equal(env.activeListenerCount(), 0);
  assert.equal((root._listeners.get('pointerdown') || new Set()).size, 0);
});

test('touch yields to scroll before hold delay and locks touchmove scroll once activated', () => {
  const env = createDragEnv();
  const root = new MiniNode('div');
  const a = makeTreeItem(1, 'A');
  root.appendChild(a.li);

  let starts = 0;
  env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    touchDelay: 120,
    threshold: 5,
    onStart: () => { starts++; },
  });

  root.dispatch('pointerdown', { button: 0, pointerId: 1, pointerType: 'touch', clientX: 10, clientY: 10, target: a.row });
  let prevented = false;
  env.emitDoc('touchmove', { cancelable: true, preventDefault: () => { prevented = true; } });
  assert.equal(prevented, false);
  const firstTimer = env.lastTimer();
  env.emitDoc('pointermove', { pointerId: 1, pointerType: 'touch', clientX: 10, clientY: 25 });
  assert.equal(firstTimer.fn, null);
  assert.equal(starts, 0);
  assert.equal(env.activeListenerCount(), 0);

  root.dispatch('pointerdown', { button: 0, pointerId: 2, pointerType: 'touch', clientX: 10, clientY: 10, target: a.row });
  const holdTimer = env.lastTimer();
  assert.equal(holdTimer.ms, 120);
  holdTimer.fn();
  assert.equal(starts, 1);

  env.emitDoc('touchmove', { cancelable: true, preventDefault: () => { prevented = true; } });
  assert.equal(prevented, true);
  env.emitDoc('pointercancel', { pointerId: 2, pointerType: 'touch' });
  assert.equal(env.activeListenerCount(), 0);
});

test('pointerup resolves final release coordinates before rAF flushes', () => {
  let hitEl = null;
  const env = createDragEnv({ hit: () => hitEl, useRaf: true });
  const root = new MiniNode('div');
  const a = makeTreeItem(1, 'A');
  const b = makeTreeItem(2, 'B');
  root.appendChild(a.li);
  root.appendChild(b.li);

  let dropped = null;
  env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    onEnd: (_src, target) => { dropped = target; },
  });

  root.dispatch('pointerdown', { button: 0, pointerId: 1, clientX: 10, clientY: 10, target: a.row });
  env.emitDoc('pointermove', { pointerId: 1, clientX: 25, clientY: 10 });
  hitEl = b.row;
  env.emitDoc('pointermove', { pointerId: 1, clientX: 25, clientY: 90 });
  env.emitDoc('pointerup', { pointerId: 1, clientX: 25, clientY: 90 });

  assert.equal(dropped.type, 'item');
  assert.equal(dropped.el, b.li);
});

test('auto-scrolls near top/bottom edges only when pointer is horizontally inside container', () => {
  const env = createDragEnv({ useRaf: true });
  const root = new MiniNode('div');
  root._rect = { left: 100, top: 100, width: 300, height: 200, bottom: 300, right: 400 };
  root.scrollTop = 50;
  root.scrollHeight = 600;
  root.clientHeight = 200;
  const a = makeTreeItem(1, 'A');
  root.appendChild(a.li);

  env.createTargetDrag(root, {
    itemSelector: '.tag-tree-node',
    scrollEdge: 32,
    scrollSpeed: 10,
  });

  root.dispatch('pointerdown', { button: 0, pointerId: 1, clientX: 150, clientY: 200, target: a.row });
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
