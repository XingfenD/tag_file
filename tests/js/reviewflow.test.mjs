import assert from 'node:assert/strict';
import test from 'node:test';
import { fire, loadCore, mountPage } from './helpers.mjs';

const sug = (id, reuse) => ({
  suggestion_id: id, file_id: 1, file_path: 'a.jpg', matched_tag_path: reuse ? 'type/x' : '',
  final_category_name: 'c', category_name: 'c', final_tag_name: 't', tag_name: 't',
  final_value: '', tag_value: '',
});

function click(el, init = {}) {
  const view = el.ownerDocument.defaultView;
  el.dispatchEvent(new view.MouseEvent('click', { bubbles: true, cancelable: true, ...init }));
}

async function mountReview({
  dirs = [], tasks = [], suggestionGroups = [], tags = [], get, post, url,
} = {}) {
  const requests = { get: [], post: [] };
  const API = {
    get: async (req) => {
      requests.get.push(req);
      if (get) {
        const result = await get(req);
        if (result !== undefined) return result;
      }
      if (req === '/api/files/dirs') return { ok: true, dirs };
      if (req.startsWith('/api/ai/suggestions')) {
        return {
          ok: true,
          groups: suggestionGroups,
          pagination: { page: 1, total: suggestionGroups.length, total_pages: 1 },
        };
      }
      if (req.startsWith('/api/ai/tasks')) {
        return { ok: true, items: tasks, pagination: { page: 1, total: tasks.length, total_pages: 1 } };
      }
      return { ok: false };
    },
    post: async (req, body) => {
      requests.post.push({ url: req, body });
      if (post) return post(req, body, requests);
      return { ok: true, msg: 'ok', approved: 1, rejected: 2 };
    },
    loadAllTagsSafe: async () => tags,
    onError: () => {},
  };
  const mounted = await mountPage('pages/review/main.js', {
    core: ['utils.js', 'ai.js', 'paged.js', 'components.js', 'scrollspy.js'],
    fixture: 'review',
    xData: 'reviewPage()',
    url,
    stubs: { API, subscribeEvents: () => () => {} },
  });
  await mounted.settle(5);
  return { ...mounted, requests };
}

function suggestionRows(root) {
  return Array.from(root.querySelectorAll('#ai-sug-groups tbody tr'));
}

function rowCheckbox(row) {
  return row.querySelector('input[type="checkbox"]');
}

test('range selection covers both ends and survives direction', () => {
  const s = loadCore(['utils.js', 'ai.js', 'paged.js'], {});
  assert.deepEqual(s.rangeIds([1, 2, 3, 4], 2, 4), [2, 3, 4]);
  assert.deepEqual(s.rangeIds([1, 2, 3, 4], 4, 2), [2, 3, 4]);
  assert.deepEqual(s.rangeIds([1, 2, 3], 9, 2), [2]);
});

test('shift-click extends the selection from the last toggled row', async () => {
  const { root, data, settle } = await mountReview({
    suggestionGroups: [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(2), sug(3), sug(4)] }],
  });
  const rows = suggestionRows(root);
  assert.equal(rows.length, 4);

  click(rowCheckbox(rows[1]));
  await settle();
  assert.deepEqual(Array.from(data.selected), [2]);

  click(rowCheckbox(rows[3]), { shiftKey: true });
  await settle();
  assert.deepEqual(Array.from(data.selected).sort(), [2, 3, 4]);
});

test('setSugFilter resets page, clears selection and fetches with match param', async () => {
  const { root, data, requests, settle } = await mountReview();
  data.sugPage = 3;
  data.selected = [1, 2];
  await settle();
  requests.get.length = 0;

  click(root.querySelector('#ai-sug-filter button:nth-child(2)'));
  await settle(5);

  assert.equal(data.sugPage, 1);
  assert.deepEqual(Array.from(data.selected), []);
  assert.equal(requests.get[0], '/api/ai/suggestions?page=1&match=reuse');
});

test('setSugFilter clears the previous page before the new response lands', async () => {
  let hold = false;
  let resolveHold;
  const { root, data } = await mountReview({
    suggestionGroups: [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(1)] }],
    get: (url) => {
      if (hold && url.startsWith('/api/ai/suggestions')) {
        return new Promise((resolve) => { resolveHold = resolve; });
      }
      return undefined;
    },
  });
  data.sugGroups = [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(1)] }];
  data.suggestions = [sug(1)];
  data.sugPagination = { page: 2, total: 3 };
  data.sugStamp = 'old';
  hold = true;

  click(root.querySelector('#ai-sug-filter button:nth-child(2)'));

  assert.deepEqual(Array.from(data.sugGroups), []);
  assert.deepEqual(Array.from(data.suggestions), []);
  assert.deepEqual(JSON.parse(JSON.stringify(data.sugPagination)), {});
  assert.equal(data.sugStamp, '');
  resolveHold({ ok: true, groups: [], pagination: { page: 1, total: 0, total_pages: 0 } });
});

test('fileAllSelected and fileSomeSelected track partial and full selection per file', async () => {
  const { root, settle } = await mountReview({
    suggestionGroups: [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(2)] }],
  });
  const fileBox = root.querySelector('.sug-file-head input[type="checkbox"]');
  const allBox = root.querySelector('#ai-select-all');
  const rows = suggestionRows(root);

  assert.equal(fileBox.checked, false);
  assert.equal(fileBox.indeterminate, false);
  assert.equal(allBox.checked, false);
  assert.equal(allBox.indeterminate, false);

  click(rowCheckbox(rows[0]));
  await settle();
  assert.equal(fileBox.checked, false);
  assert.equal(fileBox.indeterminate, true);
  assert.equal(allBox.checked, false);
  assert.equal(allBox.indeterminate, true);

  click(rowCheckbox(rows[1]));
  await settle();
  assert.equal(fileBox.checked, true);
  assert.equal(fileBox.indeterminate, false);
  assert.equal(allBox.checked, true);
  assert.equal(allBox.indeterminate, false);
});

test('a silent refresh that supersedes a visible load clears the loading flag', async () => {
  const pending = [];
  const { data, settle } = await mountReview({
    get: (url) => (url.startsWith('/api/ai/tasks')
      ? new Promise((resolve) => { pending.push({ url, resolve }); })
      : undefined),
  });
  assert.equal(pending.length, 1);

  const silent = data.loadTasks(true);
  assert.equal(pending.length, 2);

  pending[1].resolve({ ok: true, items: [], pagination: { page: 1, total: 0, total_pages: 0 } });
  await silent;
  pending[0].resolve({ ok: true, items: [], pagination: { page: 1, total: 0, total_pages: 0 } });
  await settle(5);

  assert.equal(data.taskLoading, false);
});

test('a stale suggestion response cannot overwrite the active filter', async () => {
  const pending = [];
  const { root, data, settle } = await mountReview({
    get: (url) => (url.startsWith('/api/ai/suggestions')
      ? new Promise((resolve) => { pending.push({ url, resolve }); })
      : undefined),
  });
  assert.equal(pending.length, 1);

  click(root.querySelector('#ai-sug-filter button:nth-child(2)'));
  assert.equal(pending.length, 2);

  pending[1].resolve({
    ok: true,
    groups: [{ file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(2), file_id: 2, file_path: 'b.jpg' }] }],
    pagination: { page: 1, total: 1, total_pages: 1 },
  });
  await settle(3);
  pending[0].resolve({
    ok: true,
    groups: [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(1)] }],
    pagination: { page: 1, total: 1, total_pages: 1 },
  });
  await settle(3);

  assert.equal(data.sugFilter, 'reuse');
  assert.deepEqual(Array.from(data.sugGroups, (g) => g.file_id), [2]);
});

test('sugIds follows the grouped render order so shift selection stays contiguous', async () => {
  const { data } = await mountReview({
    suggestionGroups: [
      { file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(10)] },
      { file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(2), file_id: 2 }, { ...sug(3), file_id: 2 }] },
    ],
  });
  assert.deepEqual(Array.from(data.sugIds()), [1, 10, 2, 3]);
});

test('toggleFile selects and clears every suggestion in one file', async () => {
  const { root, data, settle } = await mountReview({
    suggestionGroups: [
      { file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(2)] },
      { file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(3), file_id: 2, file_path: 'b.jpg' }] },
    ],
  });
  const fileBoxes = Array.from(root.querySelectorAll('.sug-file-head input[type="checkbox"]'));

  click(fileBoxes[0]);
  await settle();
  assert.deepEqual(Array.from(data.selected).sort(), [1, 2]);
  assert.equal(fileBoxes[0].checked, true);

  click(fileBoxes[0]);
  await settle();
  assert.deepEqual(Array.from(data.selected), []);
  assert.equal(fileBoxes[0].checked, false);
});

test('grouped suggestion load flattens groups, drops empty groups and prunes stale selection', async () => {
  const pending = [];
  const { root, data, requests, settle } = await mountReview({
    get: (url) => (url.startsWith('/api/ai/suggestions')
      ? new Promise((resolve) => { pending.push({ url, resolve }); })
      : undefined),
  });
  assert.equal(pending[0].url, '/api/ai/suggestions?page=1');
  data.selected = [99];
  await settle();

  pending[0].resolve({
    ok: true,
    groups: [
      { file_id: 1, file_path: 'a.jpg', suggestions: [sug(1)] },
      { file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(2), file_id: 2, file_path: 'b.jpg' }] },
      { file_id: 3, file_path: 'c.jpg', suggestions: [] },
    ],
    pagination: { page: 1, total: 3, total_pages: 1 },
  });
  await settle(5);

  assert.equal(requests.get.find((u) => u.startsWith('/api/ai/suggestions')), '/api/ai/suggestions?page=1');
  assert.deepEqual(Array.from(data.sugGroups, (g) => g.file_id), [1, 2, 3]);
  assert.deepEqual(Array.from(data.suggestions, (s) => s.suggestion_id), [1, 2]);
  assert.deepEqual(Array.from(data.visibleGroups, (g) => g.file_id), [1, 2]);
  assert.deepEqual(Array.from(data.selected), []);
  assert.equal(root.querySelectorAll('.sug-file').length, 2);
});

test('submitReview handles single-row and batch approve/reject', async () => {
  const single = await mountReview({
    suggestionGroups: [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(7)] }],
  });
  const singleGets = single.requests.get.length;
  click(single.root.querySelector('.sug-file tbody .decision-group button'));
  await new Promise((resolve) => setTimeout(resolve, 180));
  await single.settle(5);

  assert.equal(single.requests.post[0].url, '/api/ai/suggestions/approve');
  assert.deepEqual(Array.from(single.requests.post[0].body.getAll('ids')), ['7']);
  assert.ok(single.requests.get.length > singleGets);

  const batch = await mountReview({
    suggestionGroups: [{ file_id: 1, file_path: 'a.jpg', suggestions: [sug(3), sug(4)] }],
    post: async () => ({ ok: true, msg: 'ok', approved: 1, rejected: 2 }),
  });
  const rows = suggestionRows(batch.root);
  click(rowCheckbox(rows[0]));
  click(rowCheckbox(rows[1]));
  await batch.settle();
  assert.deepEqual(Array.from(batch.data.selected).sort(), [3, 4]);
  const batchGets = batch.requests.get.length;

  click(batch.root.querySelector('#ai-reject-btn'));
  await new Promise((resolve) => setTimeout(resolve, 180));
  await batch.settle(5);

  assert.equal(batch.requests.post[0].url, '/api/ai/suggestions/reject');
  assert.deepEqual(Array.from(batch.requests.post[0].body.getAll('ids')), ['3', '4']);
  assert.deepEqual(Array.from(batch.data.selected), []);
  assert.ok(batch.requests.get.length > batchGets);
});
