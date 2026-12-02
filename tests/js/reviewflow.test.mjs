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
  obj.sugGroups = [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(2), sug(3), sug(4)] }];
  obj.selected = [];
  obj.lastToggledId = 0;

  obj.toggleOne(2, true, false);
  assert.deepEqual(obj.selected, [2]);
  obj.toggleOne(4, true, true);
  assert.deepEqual(obj.selected.slice().sort(), [2, 3, 4]);
});

test('setSugFilter resets page, clears selection and fetches with match param', async () => {
  const urls = [];
  const { obj } = loadReviewPage({
    API: {
      get: async (url) => {
        urls.push(url);
        return { ok: true, groups: [], pagination: { page: 1, total: 0, total_pages: 0 } };
      },
    },
  });
  obj.sugPage = 3;
  obj.selected = [1, 2];

  await obj.setSugFilter('reuse');

  assert.equal(obj.sugPage, 1);
  assert.deepEqual(obj.selected, []);
  assert.equal(urls[0], '/api/ai/suggestions?group_by=file&page=1&match=reuse');
});

test('setSugFilter clears the previous page before the new response lands', () => {
  const { obj } = loadReviewPage({
    API: { get: () => new Promise(() => {}) },
  });
  obj.sugGroups = [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(1)] }];
  obj.suggestions = [sug(1)];
  obj.sugPagination = { page: 2, total: 3 };
  obj.sugStamp = 'old';

  obj.setSugFilter('reuse');

  assert.deepEqual(obj.sugGroups, []);
  assert.deepEqual(obj.suggestions, []);
  assert.deepEqual(obj.sugPagination, {});
  assert.equal(obj.sugStamp, '');
});

test('fileAllSelected and fileSomeSelected track partial and full selection per file', () => {
  const { obj } = loadReviewPage();
  obj.sugGroups = [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(2)] }];
  const group = obj.visibleGroups()[0];

  obj.selected = [];
  assert.equal(obj.fileAllSelected(group), false);
  assert.equal(obj.fileSomeSelected(group), false);

  obj.selected = [1];
  assert.equal(obj.fileAllSelected(group), false);
  assert.equal(obj.fileSomeSelected(group), true);

  obj.selected = [1, 2];
  assert.equal(obj.fileAllSelected(group), true);
  assert.equal(obj.fileSomeSelected(group), false);
});

test('a silent refresh that supersedes a visible load clears the loading flag', async () => {
  const pending = [];
  const { obj } = loadReviewPage({
    API: {
      get: (url) => new Promise((resolve) => { pending.push({ url, resolve }); }),
    },
  });
  const visible = obj.loadTasks(false);
  const silent = obj.loadTasks(true);

  // 静默刷新先落地，初始加载随后作为过期响应返回。
  pending[1].resolve({ ok: true, items: [], pagination: { page: 1, total: 0, total_pages: 0 } });
  await silent;
  pending[0].resolve({ ok: true, items: [], pagination: { page: 1, total: 0, total_pages: 0 } });
  await visible;

  assert.equal(obj.taskLoading, false);
});

test('a stale suggestion response cannot overwrite the active filter', async () => {
  const pending = [];
  const { obj } = loadReviewPage({
    API: {
      get: (url) => new Promise((resolve) => { pending.push({ url, resolve }); }),
    },
  });
  const first = obj.loadSuggestions(false);
  const second = obj.setSugFilter('reuse');

  // 新过滤先返回，旧请求最后返回：旧数据不能覆盖当前过滤。
  pending[1].resolve({
    ok: true,
    groups: [{ file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(2), file_id: 2, file_path: 'b.jpg' }] }],
    pagination: { page: 1, total: 1, total_pages: 1 },
  });
  await second;
  pending[0].resolve({
    ok: true,
    groups: [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(1)] }],
    pagination: { page: 1, total: 1, total_pages: 1 },
  });
  await first;

  assert.equal(obj.sugFilter, 'reuse');
  assert.deepEqual(obj.sugGroups.map((g) => g.file_id), [2]);
});

test('sugIds follows the grouped render order so shift selection stays contiguous', () => {
  const { obj } = loadReviewPage();
  obj.sugGroups = [
    { file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(10)] },
    { file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(2), file_id: 2 }, { ...sug(3), file_id: 2 }] },
  ];
  assert.deepEqual(obj.sugIds(), [1, 10, 2, 3]);
});

test('toggleFile selects and clears every suggestion in one file', () => {
  const { obj } = loadReviewPage();
  obj.sugGroups = [
    { file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(2)] },
    { file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(3), file_id: 2, file_path: 'b.jpg' }] },
  ];
  obj.selected = [];

  obj.toggleFile(1, true);
  assert.deepEqual(obj.selected.slice().sort(), [1, 2]);
  assert.equal(obj.fileAllSelected(obj.visibleGroups()[0]), true);

  obj.toggleFile(1, false);
  assert.deepEqual(obj.selected, []);
});

test('grouped suggestion load flattens groups, drops empty groups and prunes stale selection', async () => {
  const urls = [];
  const { obj } = loadReviewPage({
    API: {
      get: async (url) => {
        urls.push(url);
        return {
          ok: true,
          groups: [
            { file_id: 1, file_path: 'a.jpg', suggestions: [sug(1)] },
            { file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(2), file_id: 2, file_path: 'b.jpg' }] },
            { file_id: 3, file_path: 'c.jpg', suggestions: [] },
          ],
          pagination: { page: 1, total: 3, total_pages: 1 },
        };
      },
    },
  });
  obj.selected = [99];

  await obj.loadSuggestions(false);

  assert.equal(urls[0], '/api/ai/suggestions?group_by=file&page=1');
  assert.deepEqual(obj.sugGroups.map((g) => g.file_id), [1, 2, 3]);
  assert.deepEqual(obj.suggestions.map((s) => s.suggestion_id), [1, 2]);
  assert.deepEqual(obj.visibleGroups().map((g) => g.file_id), [1, 2]); // 空组不渲染
  assert.deepEqual(obj.selected, []);
});

test('submitReview handles single-row and batch approve/reject', async () => {
  const calls = [];
  const { obj } = loadReviewPage({
    API: {
      post: async (url, body) => {
        calls.push({ url, ids: Array.from(body.getAll('ids')) });
        return { ok: true, msg: 'ok', approved: 1, rejected: 2 };
      },
    },
  });
  obj.refresh = () => calls.push({ refresh: true });

  await obj.submitReview([7], 'approve');
  assert.equal(calls[0].url, '/api/ai/suggestions/approve');
  assert.deepEqual(calls[0].ids, ['7']);
  assert.ok(calls.some((c) => c.refresh));

  calls.length = 0;
  obj.selected = [3, 4];
  await obj.reviewBatch('reject');
  assert.equal(calls[0].url, '/api/ai/suggestions/reject');
  assert.deepEqual(calls[0].ids, ['3', '4']);
  assert.deepEqual(obj.selected, []);
});

