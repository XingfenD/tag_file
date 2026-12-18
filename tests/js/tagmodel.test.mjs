import assert from 'node:assert/strict';
import test from 'node:test';
import { loadPage } from './helpers.mjs';

const model = () => loadPage(['tag/tree-model.js']).TagTreeModel;
const plain = (v) => JSON.parse(JSON.stringify(v));

const node = (id, cid, children, name, path) => {
  const n = { tag: { id, name: name || ('t' + id), cid, path: path || (name || ('t' + id)), parent_id: 0 } };
  if (children) {
    n.children = children;
    children.forEach((child) => { child.tag.parent_id = id; });
  }
  return n;
};

test('findEntry and byID locate nested nodes and their parent', () => {
  const m = model();
  const tree = [node(1, 1, [node(2, 1, [node(3, 1)])])];
  const hit = m.findEntry(tree, 3, null);
  assert.equal(hit.node.tag.id, 3);
  assert.equal(hit.parent.tag.id, 2);
  assert.equal(hit.list, hit.parent.children);
  assert.equal(m.findEntry(tree, 9, null), null);
  assert.equal(m.byID(tree, 2).name, 't2');
  assert.equal(m.byID(tree, 9), null);
});

test('flatten walks pre-order with category names and paths', () => {
  const m = model();
  const tree = [node(1, 1, [node(2, 1)], 'parent', 'parent'), node(3, 2, null, 'other', 'other')];
  const rows = m.flatten(tree, (cid) => (cid === 1 ? 'A' : 'B'));
  assert.deepEqual(plain(rows), [
    { name: 'parent', path: 'parent', cat: 'A', cid: 1, id: 1 },
    { name: 't2', path: 't2', cat: 'A', cid: 1, id: 2 },
    { name: 'other', path: 'other', cat: 'B', cid: 2, id: 3 },
  ]);
});

test('counts, collectIDs and collapseIDs summarize the forest', () => {
  const m = model();
  const tree = [node(1, 1, [node(2, 1), node(4, 1, null, 'leaf')]), node(3, 2)];
  assert.deepEqual(plain(m.counts(tree)), { counts: { 1: 3, 2: 1 }, total: 4 });

  const flat = [{ id: 2 }, { id: 5 }, { id: 1 }];
  assert.deepEqual(plain(m.collectIDs(tree, flat)), [1, 2, 4, 3, 5]);
  assert.deepEqual(plain(m.collectIDs([], [])), []);

  assert.deepEqual(plain(m.collapseIDs(tree)), { 1: true });
  assert.deepEqual(plain(m.collapseIDs([node(1, 1, [])])), {});
});

test('applyMove rehomes, sorts siblings, updates paths and repairs empty parents', () => {
  const m = model();
  const tree = [
    node(1, 1, [node(3, 1, [node(6, 1, null, 'F', 'A / C / F')], 'C', 'A / C')], 'A', 'A'),
    node(2, 1, [], 'B', 'B'),
    node(7, 1, null, 'D', 'D'),
  ];
  const a = tree[0];
  const b = tree[1];
  const c = m.findEntry(tree, 3, null).node;

  assert.equal(m.applyMove(tree, 3, 2, 20), true);
  assert.equal(c.tag.path, 'B / C');
  assert.equal(c.tag.parent_id, 2);
  assert.equal(c.children[0].tag.path, 'B / C / F');
  assert.equal(a.children, undefined, 'the old parent loses its empty child list');
  assert.deepEqual(plain(b.children.map((n) => n.tag.id)), [3]);

  assert.equal(m.applyMove(tree, 7, 2, 20), true);
  assert.deepEqual(plain(b.children.map((n) => n.tag.id)), [3, 7], 'siblings sort by path');

  assert.equal(m.applyMove(tree, 1, 2, 20), true);
  assert.deepEqual(plain(b.children.map((n) => n.tag.id)), [1, 3, 7]);

  assert.equal(m.applyMove(tree, 3, 0, 20), true);
  assert.deepEqual(plain(b.children.map((n) => n.tag.id)), [1, 7]);
  assert.equal(c.tag.path, 'C');
  assert.equal(c.children[0].tag.path, 'C / F');
  assert.deepEqual(plain(tree.map((n) => n.tag.id)), [2, 3]);
});

test('applyMove rejects missing, self and descendant targets without mutation', () => {
  const m = model();
  const tree = [node(1, 1, [node(2, 1, [node(3, 1)])])];
  const before = JSON.parse(JSON.stringify(tree));

  assert.equal(m.applyMove(tree, 1, 2, 20), false);
  assert.equal(m.applyMove(tree, 1, 3, 20), false);
  assert.equal(m.applyMove(tree, 1, 1, 20), false);
  assert.equal(m.applyMove(tree, 1, 99, 20), false);
  assert.equal(m.applyMove(tree, 99, 1, 20), false);
  assert.equal(m.applyMove(tree, 2, 1, 20), true, 'the existing parent is a no-op');
  assert.deepEqual(plain(tree), before);
});

test('paths truncate at the shared depth limit with the leading ellipsis', () => {
  const m = model();
  const tree = [node(1, 1, null, 'A', 'A')];
  const a = m.findEntry(tree, 1, null).node;
  a.children = [node(2, 1, null, 'B', 'A / B')];
  a.children[0].tag.parent_id = 1;
  a.children[0].children = [node(3, 1, null, 'C', 'A / B / C')];
  a.children[0].children[0].tag.parent_id = 2;
  a.children[0].children[0].children = [node(4, 1, null, 'D', 'A / B / C / D')];
  a.children[0].children[0].children[0].tag.parent_id = 3;

  m.refreshPaths(tree, 2);
  assert.equal(a.tag.path, 'A');
  assert.equal(a.children[0].tag.path, 'A / B');
  assert.equal(a.children[0].children[0].tag.path, 'A / B / C');
  assert.equal(a.children[0].children[0].children[0].tag.path, '... / B / C / D');
  assert.equal(m.formatPath(['A', 'B', 'C'], 2), 'A / B / C');
  assert.equal(m.formatPath(['A', 'B', 'C', 'D'], 2), '... / B / C / D');
});

test('applyMove refreshes paths using the supplied depth limit', () => {
  const m = model();
  const tree = [node(1, 1, null, 'A', 'A'), node(2, 1, null, 'B', 'B'), node(3, 1, null, 'C', 'C')];
  const target = m.findEntry(tree, 1, null).node;
  target.children = [node(4, 1, [node(5, 1, null, 'E', 'A / D / E')], 'D', 'A / D')];
  target.children[0].tag.parent_id = 1;
  target.children[0].children[0].tag.parent_id = 4;

  assert.equal(m.applyMove(tree, 1, 2, 20), true);
  assert.equal(target.tag.path, 'B / A');
  assert.equal(target.children[0].tag.path, 'B / A / D');
  assert.equal(target.children[0].children[0].tag.path, 'B / A / D / E');

});

test('applyMove truncates paths when the target parent sits near the depth limit', () => {
  const m = model();
  const c = node(3, 1, null, 'C', 'R / C');
  const r = node(10, 1, [c], 'R', 'R');
  const a = node(1, 1, [node(4, 1, [node(5, 1, null, 'E', 'A / D / E')], 'D', 'A / D')], 'A', 'A');
  const tree = [a, r];

  assert.equal(m.applyMove(tree, 1, 3, 1), true);
  assert.equal(a.tag.path, '... / C / A');
  assert.equal(a.children[0].tag.path, '... / A / D');
  assert.equal(a.children[0].children[0].tag.path, '... / D / E');
});
