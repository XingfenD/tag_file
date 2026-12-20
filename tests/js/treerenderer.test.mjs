import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { JSDOM } from 'jsdom';

const STATIC_JS = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../cmd/webui/static/js');

function withRenderer() {
  const dom = new JSDOM('<!doctype html><html><body><ul id="tree"></ul></body></html>', {
    runScripts: 'outside-only',
    url: 'http://localhost/',
  });
  const win = dom.window;
  win.eval(readFileSync(path.join(STATIC_JS, 'core/utils.js'), 'utf8'));
  win.eval(readFileSync(path.join(STATIC_JS, 'pages/tag/tree-renderer.js'), 'utf8'));
  return { win, doc: win.document, container: win.document.getElementById('tree') };
}

const node = (id, cid, children, name, path) => {
  const n = { tag: { id, name: name || ('t' + id), cid, path: path || (name || ('t' + id)), parent_id: 0 } };
  if (children) {
    n.children = children;
    children.forEach((child) => { child.tag.parent_id = id; });
  }
  return n;
};

function makeRenderer(win, opts = {}) {
  const values = opts.values || {};
  return win.createTagTreeRenderer({
    rowData: (tag) => ({
      id: tag.id,
      name: tag.name,
      category: 'C' + tag.cid,
      values: values[tag.id] || [],
    }),
  });
}

test('render reuses nodes across parents and keeps unchanged rows', () => {
  const { win, container } = withRenderer();
  const renderer = makeRenderer(win, { values: { 3: ['a'] } });
  const collapsed = {};
  const tree = [
    node(1, 1, [node(2, 1, [node(3, 1)], 'B', 'A / B'), node(4, 1)], 'A', 'A'),
    node(5, 1, null, 'C', 'C'),
  ];
  renderer.render(container, tree, collapsed);

  const liA = container.querySelector('li[data-tag-id="1"]');
  const liB = liA.querySelector('li[data-tag-id="2"]');
  const liC = container.querySelector('li[data-tag-id="5"]');
  const rowA = liA.firstElementChild;
  const rowB = liB.firstElementChild;
  assert.ok(liC);
  assert.ok(liA.textContent.includes('C1'));
  assert.ok(liB.querySelector('[data-value="a"]'));

  const next = [
    node(5, 1, [node(2, 1, [node(3, 1)], 'B', 'C / B'), node(4, 1)], 'C', 'C'),
    node(1, 1, null, 'A', 'A'),
  ];
  renderer.render(container, next, collapsed);

  assert.equal(container.querySelector('li[data-tag-id="1"]'), liA);
  assert.equal(container.querySelector('li[data-tag-id="5"]'), liC);
  assert.equal(container.querySelector('li[data-tag-id="2"]'), liB);
  assert.equal(liB.parentElement.parentElement, liC);
  assert.equal(liC.querySelector('li[data-tag-id="2"]').firstElementChild, rowB, 'unchanged row survives the move');
  assert.equal(liA.firstElementChild, rowA, 'unchanged row survives sibling removal');
  assert.equal(liA.querySelector('li[data-tag-id]'), null);
  assert.equal(renderer.tagByID(2).name, 'B');
  assert.equal(renderer.tagByID(4).name, 't4');
});

test('render replaces only rows whose data changed and updates branch toggles', () => {
  const { win, container } = withRenderer();
  const values = { 2: ['a'] };
  const renderer = makeRenderer(win, { values });
  const collapsed = {};
  let tree = [node(1, 1, [node(2, 1)], 'A', 'A')];
  renderer.render(container, tree, collapsed);
  const liA = container.querySelector('li[data-tag-id="1"]');
  const liB = liA.querySelector('li[data-tag-id="2"]');
  const rowB = liB.firstElementChild;

  values[2] = ['b'];
  renderer.render(container, tree, collapsed);
  assert.equal(container.querySelector('li[data-tag-id="2"]'), liB);
  assert.notEqual(liB.firstElementChild, rowB, 'a changed row is rebuilt inside the same node');
  assert.ok(liB.querySelector('[data-value="b"]'));

  tree = [node(1, 1, null, 'A', 'A')];
  const toggleBefore = liA.querySelector('.tree-toggle');
  renderer.render(container, tree, collapsed);
  assert.equal(container.querySelector('li[data-tag-id="1"]'), liA);
  assert.equal(liA.querySelector('.tree-children'), null, 'a node that lost its branch drops the child list');
  assert.equal(liA.querySelector('.tree-toggle'), null);
  assert.notEqual(liA.querySelector('.tree-toggle-spacer'), null);
  assert.notEqual(toggleBefore, null);
});

test('syncCollapsed drives classes, prunes stale leaf collapse and preserves hidden entries', () => {
  const { win, container } = withRenderer();
  const renderer = makeRenderer(win);
  let tree = [node(1, 1, [node(2, 1)], 'A', 'A')];
  const collapsed = { 1: true };
  renderer.render(container, tree, collapsed);
  const liA = container.querySelector('li[data-tag-id="1"]');
  assert.equal(liA.classList.contains('collapsed'), true);
  assert.equal(liA.querySelector('.tree-toggle').classList.contains('collapsed'), true);

  collapsed[1] = false;
  renderer.syncCollapsed(collapsed);
  assert.equal(liA.classList.contains('collapsed'), false);
  assert.equal(liA.querySelector('.tree-toggle').classList.contains('collapsed'), false);

  collapsed[1] = true;
  renderer.syncCollapsed(collapsed);
  assert.equal(liA.classList.contains('collapsed'), true);

  tree = [];
  renderer.render(container, tree, collapsed);
  assert.equal(collapsed[1], true, 'a hidden branch keeps its collapse until it reappears');

  tree = [node(1, 1, null, 'A', 'A')];
  renderer.render(container, tree, collapsed);
  assert.equal(collapsed[1], undefined, 'a branch confirmed as a leaf drops its collapse');

  renderer.render(container, [], collapsed);
  assert.equal(renderer.tagByID(1), null);
});

test('destroy clears rendered node lookups and collapse tracking', () => {
  const { win, container } = withRenderer();
  const renderer = makeRenderer(win);
  const collapsed = { 1: true };
  renderer.render(container, [node(1, 1, [node(2, 1)], 'A', 'A')], collapsed);
  assert.equal(renderer.tagByID(1).name, 'A');
  renderer.destroy();
  assert.equal(renderer.tagByID(1), null);
  assert.equal(collapsed[1], true);
});
