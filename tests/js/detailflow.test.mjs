import assert from 'node:assert/strict';
import test from 'node:test';
import { loadCore, mountAlpine } from './helpers.mjs';
function loadDetailPage(extra = {}) {
  const storage = {};
  const { obj, sandbox } = mountAlpine('pages/file/detail.js', 'fileDetailPage', {
    core: ['utils.js', 'ai.js', 'paged.js'],
    stubs: {
      window: { location: { pathname: '/files/detail/x' }, addEventListener: () => {} },
      localStorage: {
        getItem: (k) => (k in storage ? storage[k] : null),
        setItem: (k, v) => { storage[k] = String(v); },
        removeItem: (k) => { delete storage[k]; },
      },
      ...extra,
    },
  });
  return { obj, sandbox, storage };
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
  const { sandbox } = loadDetailPage();
  const s = sandbox;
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

// ── AI pending suggestions ──

const pendingSug = (id, extra = {}) => ({
  suggestion_id: id, file_id: 1, file_path: 'a.jpg',
  category_name: '类型', tag_name: '人像', tag_value: '',
  final_category_name: '类型', final_tag_name: '人像', final_value: '',
  matched_tag_id: null, matched_tag_path: '', review_status: 'pending',
  ...extra,
});

const detailData = (suggestions, extra = {}) => ({
  file: { id: 1, path: 'a.jpg', name: 'a.jpg', size: 10, type: 'image/jpeg',
    tag_cnt: 0, tag_done: false, ai_status: 'pending' },
  media_type: 'image', video_playable: false,
  groups: [{ id: 1, name: 'default', is_default: true, tag_count: 0 }],
  tags: [], pagination: { page: 1, total: 0, total_pages: 0 },
  pending_suggestions: suggestions,
  ...extra,
});

test('pendingSuggestions is an empty list without a loaded detail', () => {
  const { obj } = loadDetailPage();
  assert.deepEqual(Array.from(obj.pendingSuggestions()), []);
  obj.detail = { pending_suggestions: [pendingSug(1)] };
  assert.equal(obj.pendingSuggestions().length, 1);
});

test('isDefaultGroupActive follows the selected group', () => {
  const { obj } = loadDetailPage();
  obj.detail = { groups: [{ id: 1, is_default: true }, { id: 2, is_default: false }] };

  obj.currentGroupID = 1;
  assert.equal(obj.isDefaultGroupActive(), true);
  obj.currentGroupID = 2;
  assert.equal(obj.isDefaultGroupActive(), false);
  obj.currentGroupID = 99;
  assert.equal(obj.isDefaultGroupActive(), false);
});

test('reviewing one suggestion posts only its id and reloads the detail', async () => {
  const calls = [];
  const { obj } = loadDetailPage({
    API: {
      post: async (url, body) => {
        calls.push({ url, ids: Array.from(body.getAll('ids')) });
        return { ok: true, msg: '已通过 1 条建议', approved: 1, failures: [] };
      },
    },
  });
  obj.reloadGroupsAndTags = () => calls.push({ reload: true });

  await obj.reviewSuggestion(7, 'approve');

  assert.equal(calls[0].url, '/api/ai/suggestions/approve');
  assert.deepEqual(calls[0].ids, ['7']);
  assert.ok(calls.some((c) => c.reload));
  assert.equal(obj.aiReviewBusy, false);
});

test('a review trigger is ignored while a request is already in flight', async () => {
  let posts = 0;
  let release;
  const gate = new Promise((r) => { release = r; });
  const { obj } = loadDetailPage({
    API: {
      post: async () => {
        posts++;
        await gate;
        return { ok: true, msg: 'ok', failures: [] };
      },
    },
  });
  obj.reloadGroupsAndTags = () => {};

  const first = obj.reviewSuggestion(1, 'approve');
  assert.equal(obj.aiReviewBusy, true);
  await obj.reviewSuggestion(2, 'approve');
  release();
  await first;

  assert.equal(posts, 1, 'the concurrent trigger must not post a second request');
  assert.equal(obj.aiReviewBusy, false);
});

test('全部通过 posts every pending id without confirmation', async () => {
  const calls = [];
  let confirms = 0;
  const { obj } = loadDetailPage({
    showConfirm: () => { confirms++; },
    API: {
      post: async (url, body) => {
        calls.push({ url, ids: Array.from(body.getAll('ids')) });
        return { ok: true, msg: '已通过 2 条建议', approved: 2, failures: [] };
      },
    },
  });
  obj.detail = { pending_suggestions: [pendingSug(3), pendingSug(9)] };
  obj.reloadGroupsAndTags = () => {};

  obj.reviewAllSuggestions('approve');
  await new Promise((r) => setTimeout(r, 0));

  assert.equal(confirms, 0);
  assert.equal(calls[0].url, '/api/ai/suggestions/approve');
  assert.deepEqual(calls[0].ids, ['3', '9']);
});

test('全部拒绝 goes through the confirm dialog before rejecting', async () => {
  const posts = [];
  let confirmMsg = '', onOk = null;
  const { obj } = loadDetailPage({
    showConfirm: (msg, cb) => { confirmMsg = msg; onOk = cb; },
    API: {
      post: async (url, body) => {
        posts.push({ url, ids: Array.from(body.getAll('ids')) });
        return { ok: true, msg: '已拒绝 2 条建议', rejected: 2, failures: [] };
      },
    },
  });
  obj.detail = { pending_suggestions: [pendingSug(1), pendingSug(2)] };
  obj.reloadGroupsAndTags = () => {};

  obj.reviewAllSuggestions('reject');
  assert.match(confirmMsg, /(^|\D)2(\D|$)/, 'confirmation names the suggestion count');
  assert.equal(posts.length, 0, 'nothing is rejected before confirming');

  onOk();
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(posts[0].url, '/api/ai/suggestions/reject');
  assert.deepEqual(posts[0].ids, ['1', '2']);
});

test('silent refresh applies pending-suggestion changes and skips identical payloads', async () => {
  let response = null;
  const { obj } = loadDetailPage({
    API: { fileDetail: async () => response },
  });
  obj.$nextTick = (fn) => fn();
  obj.filePath = 'a.jpg';
  obj.loading = false;

  const base = detailData([pendingSug(5)]);
  response = { ok: true, detail: base };
  obj.applyDetail(base);

  // 指纹不变：重复的推送/静默刷新不应重建 detail 对象。
  const kept = obj.detail;
  await obj.silentRefresh();
  assert.equal(obj.detail, kept);

  // 别处编辑了一条建议：final 字段变化必须落位。
  const edited = detailData([pendingSug(5, { final_tag_name: '风景' })]);
  response = { ok: true, detail: edited };
  await obj.silentRefresh();
  assert.notEqual(obj.detail, kept);
  assert.equal(obj.detail.pending_suggestions[0].final_tag_name, '风景');

  // 别处审完了：建议清空、AI 状态更新都要同步。
  const cleared = detailData([], { file: { ...base.file, ai_status: 'approved' } });
  response = { ok: true, detail: cleared };
  await obj.silentRefresh();
  assert.equal(obj.detail.pending_suggestions.length, 0);
  assert.equal(obj.detail.file.ai_status, 'approved');
});

test('一个迟到的旧文件响应不得覆盖切换后的当前文件', async () => {
  let release;
  const gate = new Promise((r) => { release = r; });
  const fileA = { id: 1, path: 'a.jpg', name: 'a.jpg', size: 10, type: 'image/jpeg', tag_cnt: 0, tag_done: false, ai_status: '' };
  const fileB = { id: 2, path: 'b.jpg', name: 'b.jpg', size: 10, type: 'image/jpeg', tag_cnt: 0, tag_done: false, ai_status: '' };
  const { obj } = loadDetailPage({
    history: { pushState: () => {} },
    API: {
      fileDetail: async (filePath) => (filePath === 'a.jpg'
        ? gate.then(() => ({ ok: true, detail: detailData([], { file: fileA }) }))
        : Promise.resolve({ ok: true, detail: detailData([], { file: fileB }) })),
    },
  });
  obj.$nextTick = (fn) => fn();
  obj.filePath = 'a.jpg';

  const first = obj.fetchDetail();
  obj.navigateToFile('b.jpg');
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(obj.detail.file.id, 2);

  release();
  await first;
  assert.equal(obj.detail.file.id, 2, 'the stale A response must not replace B');
});

test('re-recognition clears the pending section optimistically', async () => {
  const { obj } = loadDetailPage({
    API: { enqueueAi: async () => ({ ok: true, msg: '已加入队列', queued: 1, skipped: [] }) },
  });
  obj.detail = {
    file: { id: 1, path: 'a.jpg', ai_status: 'pending' },
    pending_suggestions: [pendingSug(1)],
  };

  await obj.submitAiTask(true);

  assert.equal(obj.detail.pending_suggestions.length, 0);
  assert.equal(obj.detail.file.ai_status, 'running');
});

function loadFilePage(pathname) {
  const sessionStorage = {
    store: {},
    getItem(k) { return Object.prototype.hasOwnProperty.call(this.store, k) ? this.store[k] : null; },
    setItem(k, v) { this.store[k] = String(v); },
    removeItem(k) { delete this.store[k]; },
  };
  const { factories, sandbox } = mountAlpine(['pages/file/recommend.js', 'pages/file/detail.js'], null, {
    core: ['utils.js', 'ai.js', 'paged.js', 'stores.js', 'api.js'],
    stubs: {
      sessionStorage,
      window: { location: { pathname: pathname || '/files/recommend' }, addEventListener: () => {} },
    },
  });
  return { factories, sessionStorage, sandbox };
}

test('mounted instances own their mutable mixin defaults', () => {
  const { factories } = loadFilePage();
  const a = factories.fileDetailPage();
  const b = factories.fileDetailPage();

  // 共享的是模板对象本身：改一个实例的列表不能串到另一个实例。
  a.recSeen.push(1);
  assert.equal(b.recSeen.length, 0, 'a 的已见记录漏进了 b');
  b.recSeen.push(2, 3);
  assert.deepEqual([...a.recSeen], [1], 'b 的已见记录改动了 a');
});

test('the recommend route mounts the mixin; the detail route stays bare', () => {
  const { factories } = loadFilePage();
  const page = factories.fileDetailPage();
  assert.equal(typeof page.nextFile, 'function');
  assert.equal(typeof page.doneAndNext, 'function');
  assert.equal(typeof page.pushSeen, 'function');
  assert.equal(typeof page.readSeen, 'function');
  page.recSeen = [];
  page.pushSeen(7);
  page.pushSeen(8);
  assert.equal(page.recSeenCount, 2);
  const bare = loadFilePage('/files/detail/x').factories.fileDetailPage();
  assert.equal(bare.nextFile, undefined);
  assert.equal(bare.recommend, false);
});

test('fileDetailPage() infers recommend mode from the URL path', () => {
  const withPath = (pathname) => mountAlpine(['pages/file/recommend.js', 'pages/file/detail.js'], null, {
    core: ['utils.js', 'ai.js', 'paged.js', 'stores.js', 'api.js'],
    stubs: {
      window: { location: { pathname }, addEventListener: () => {} },
    },
  }).factories;
  const rec = withPath('/files/recommend').fileDetailPage();
  assert.equal(rec.recommend, true);
  assert.equal(typeof rec.nextFile, 'function', '推荐路径应挂上 recommend mixin');
  const bare = withPath('/files/detail/x').fileDetailPage();
  assert.equal(bare.recommend, false);
  assert.equal(bare.nextFile, undefined);
  // 组件签名只认路径：位置参数不参与模式判定。
  const argless = withPath('/files/detail/x').fileDetailPage(true);
  assert.equal(argless.recommend, false);
});

test('pushSeen caps at RECOMMEND_SEEN_CAP keeping the newest tail and persists', () => {
  const { factories, sessionStorage } = loadFilePage();
  const page = factories.fileDetailPage();
  page.recSeen = Array.from({ length: 500 }, (_, i) => i + 1);
  page.pushSeen(999);
  assert.equal(page.recSeen.length, 500);
  assert.equal(page.recSeen[0], 2);
  assert.equal(page.recSeen[499], 999);
  assert.deepEqual(JSON.parse(sessionStorage.store.tagfile_recommend_seen), page.recSeen);
});

test('readSeen falls back to [] on bad JSON and keeps only positive numbers', () => {
  const { factories, sessionStorage } = loadFilePage();
  const page = factories.fileDetailPage();
  sessionStorage.setItem('tagfile_recommend_seen', 'x{');
  assert.deepEqual(JSON.parse(JSON.stringify(page.readSeen())), []);
  sessionStorage.setItem('tagfile_recommend_seen', JSON.stringify([1, 'a', -2, 0, 3]));
  assert.deepEqual(JSON.parse(JSON.stringify(page.readSeen())), [1, 3]);
});

test('groups page reads groups from the detail response, not a second request', async () => {
  const calls = [];
  const { obj } = mountAlpine('pages/file/groups.js', 'fileGroupsPage', {
    stubs: {
      API: {
        fileDetail: async (path) => {
          calls.push({ detail: path });
          return { ok: true, detail: { file: { name: 'a.jpg' }, groups: [{ id: 7, name: '默认' }] } };
        },
        get: async (url) => {
          calls.push({ get: url });
          return { ok: true };
        },
      },
    },
  });
  obj.filePath = 'dir/a.jpg';

  await obj.load();

  assert.deepEqual(calls, [{ detail: 'dir/a.jpg' }]);
  assert.equal(obj.groups.length, 1);
  assert.equal(obj.error, '');
  assert.equal(obj.loading, false);
});
