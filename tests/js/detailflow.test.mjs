import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

function loadDetailPage(extra = {}) {
  const listeners = {};
  const storage = {};
  const doc = { addEventListener: (evt, fn) => { listeners[evt] = fn; }, getElementById: () => null };
  Object.assign(doc, extra.document || {});
  doc.addEventListener = (evt, fn) => { listeners[evt] = fn; };
  delete extra.document;
  const sandbox = loadCore(['utils.js'], {
    document: doc,
    localStorage: {
      getItem: (k) => (k in storage ? storage[k] : null),
      setItem: (k, v) => { storage[k] = String(v); },
      removeItem: (k) => { delete storage[k]; },
    },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    ...extra,
  });
  let factory = null;
  sandbox.Alpine = { data: (name, fn) => { if (name === 'fileDetailPage') factory = fn; } };
  vm.runInContext(
    readFileSync(path.join(ROOT, 'cmd/webui/static/js/pages/file/detail.js'), 'utf8'),
    sandbox,
    { filename: 'file/detail.js' },
  );
  listeners['alpine:init']();
  return { obj: factory.call(Object.create(null), false), sandbox, storage };
}

// ── Pure helpers ──

test('adjacentPath steps and wraps, and a stale current starts at the first row', () => {
  const s = loadCore(['utils.js'], {});
  const rows = ['a', 'b', 'c'];
  assert.equal(s.adjacentPath(rows, 'b', 1), 'c');
  assert.equal(s.adjacentPath(rows, 'b', -1), 'a');
  assert.equal(s.adjacentPath(rows, 'c', 1), 'a');
  assert.equal(s.adjacentPath(rows, 'a', -1), 'c');
  assert.equal(s.adjacentPath(rows, 'gone', 1), 'a');
  assert.equal(s.adjacentPath([], 'a', 1), '');
});

test('formatDuration renders seconds, minutes and hours', () => {
  const s = loadCore(['utils.js'], {});
  assert.equal(s.formatDuration(0), '0:00');
  assert.equal(s.formatDuration(75), '1:15');
  assert.equal(s.formatDuration(3725), '1:02:05');
  assert.equal(s.formatDuration(NaN), '');
});

// ── Workbench keyboard flow ──

test('/ focuses the tag search box and ignores typing contexts', () => {
  const focused = [];
  const { obj } = loadDetailPage({
    document: {
      addEventListener: () => {},
      getElementById: (id) => (id === 'add-tag-input' ? { focus: () => focused.push(id) } : null),
    },
  });
  let prevented = 0;
  obj.onKeydown({ key: '/', target: { tagName: 'BODY' }, preventDefault: () => { prevented++; } });
  assert.deepEqual(focused, ['add-tag-input']);
  assert.equal(prevented, 1);

  obj.onKeydown({ key: '/', target: { tagName: 'INPUT' }, preventDefault: () => { prevented++; } });
  assert.equal(prevented, 1, 'typing a slash must not steal focus');
});

test('Cmd/Ctrl+Enter marks done in direct mode and advances in recommend mode', () => {
  const { obj } = loadDetailPage();
  let direct = 0, recommend = 0;
  obj.toggleTagDone = () => direct++;
  obj.doneAndNext = () => recommend++;

  const ev = { key: 'Enter', metaKey: true, target: { tagName: 'BODY' }, preventDefault: () => {} };
  obj.recommend = false;
  obj.onKeydown(ev);
  assert.equal(direct, 1);
  assert.equal(recommend, 0);

  obj.recommend = true;
  obj.onKeydown(ev);
  assert.equal(direct, 1);
  assert.equal(recommend, 1);
});

// ── Recent tag chips ──

test('remembering a tag keeps a deduped, capped recent list in localStorage', () => {
  const { obj } = loadDetailPage();
  obj.recentTags = [];
  for (let i = 1; i <= 10; i++) obj.rememberTag({ id: i, name: 't' + i });
  assert.equal(obj.recentTags.length, 8);
  assert.equal(obj.recentTags[0].name, 't10');

  obj.rememberTag({ id: 10, name: 't10' });
  assert.equal(obj.recentTags.length, 8);
  assert.equal(obj.recentTags[0].name, 't10', 're-used tag moves to the front');
});

test('clicking a recent chip tags the file directly', async () => {
  const calls = [];
  const { obj } = loadDetailPage({
    API: {
      post: async (url, body) => { calls.push({ url, body }); return { ok: true, msg: 'ok' }; },
    },
  });
  obj.filePath = 'a/b.jpg';
  obj.currentGroupID = 3;
  obj.reloadGroupsAndTags = () => calls.push({ reload: true });
  await obj.quickAddRecent({ id: 7, name: '裤子' });

  assert.equal(calls[0].url, '/api/files/tag');
  assert.deepEqual(JSON.parse(JSON.stringify(calls[0].body)), {
    file_path: 'a/b.jpg', group_id: 3, tag_id: 7, tag_value: '',
  });
  assert.ok(calls.some((c) => c.reload));
});
