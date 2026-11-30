import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

function loadReviewPage(extra = {}) {
  const listeners = {};
  const sandbox = loadCore(['utils.js'], {
    document: { addEventListener: (e, f) => { listeners[e] = f; } },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    ...extra,
  });
  let factory = null;
  sandbox.Alpine = { data: (n, f) => { if (n === 'reviewPage') factory = f; } };
  vm.runInContext(readFileSync(path.join(ROOT, 'cmd/webui/static/js/pages/review/main.js'), 'utf8'), sandbox, { filename: 'review/main.js' });
  listeners['alpine:init']();
  return { obj: factory.call(Object.create(null)), sandbox };
}

const sug = (id, reuse) => ({
  suggestion_id: id, file_id: 1, file_path: 'a.jpg', matched_tag_path: reuse ? 'type/x' : '',
  final_category_name: 'c', category_name: 'c', final_tag_name: 't', tag_name: 't',
  final_value: '', tag_value: '',
});

test('range selection covers both ends and survives direction', () => {
  const s = loadCore(['utils.js'], {});
  assert.deepEqual(s.rangeIds([1, 2, 3, 4], 2, 4), [2, 3, 4]);
  assert.deepEqual(s.rangeIds([1, 2, 3, 4], 4, 2), [2, 3, 4]);
  assert.deepEqual(s.rangeIds([1, 2, 3], 9, 2), [2]);
});

test('shift-click extends the selection from the last toggled row', () => {
  const { obj } = loadReviewPage();
  obj.suggestions = [sug(1), sug(2), sug(3), sug(4)];
  obj.selected = [];
  obj.lastToggledId = 0;

  obj.toggleOne(2, true, false);
  assert.deepEqual(obj.selected, [2]);
  obj.toggleOne(4, true, true);
  assert.deepEqual(obj.selected.slice().sort(), [2, 3, 4]);
});

test('the reuse/new filter narrows rows and the selectable ids', () => {
  const { obj } = loadReviewPage();
  obj.suggestions = [sug(1, true), sug(2, false), sug(3, true)];

  obj.sugFilter = 'reuse';
  assert.deepEqual(obj.filteredSuggestions().map((s) => s.suggestion_id), [1, 3]);
  obj.sugFilter = 'new';
  assert.deepEqual(obj.filteredSuggestions().map((s) => s.suggestion_id), [2]);
  obj.sugFilter = 'all';
  assert.equal(obj.filteredSuggestions().length, 3);
  assert.deepEqual(obj.sugIds(), [1, 2, 3]);
});

test('a single-row approve posts only that id and refreshes', async () => {
  const calls = [];
  const { obj } = loadReviewPage({
    API: {
      post: async (url, body) => {
        calls.push({ url, ids: Array.from(body.getAll('ids')) });
        return { ok: true, msg: 'ok', approved: 1 };
      },
    },
  });
  obj.refresh = () => calls.push({ refresh: true });
  await obj.reviewOne(7, 'approve');
  assert.equal(calls[0].url, '/api/ai/suggestions/approve');
  assert.deepEqual(calls[0].ids, ['7']);
  assert.ok(calls.some((c) => c.refresh));
});

test('the enqueue form starts collapsed and toggles open', () => {
  const { obj } = loadReviewPage();
  assert.equal(obj.enqueueOpen, false);
  obj.toggleEnqueue();
  assert.equal(obj.enqueueOpen, true);
});
