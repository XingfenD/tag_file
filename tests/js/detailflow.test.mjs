import assert from 'node:assert/strict';
import test from 'node:test';
import { loadCore, mapStore, mountAlpine } from './helpers.mjs';
function loadDetailPage(extra = {}) {
  const { obj, sandbox } = mountAlpine('pages/file/detail.js', 'fileDetailPage', {
    core: ['utils.js', 'ai.js', 'paged.js'],
    stubs: {
      window: { location: { pathname: '/files/detail/x' }, addEventListener: () => {} },
      localStorage: mapStore(),
      ...extra,
    },
  });
  return { obj, sandbox };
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
  const sessionStorage = mapStore();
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

test('inline group rename saves trimmed changes and ignores no-op blurs', async () => {
  const puts = [];
  let reloads = 0;
  const { obj } = loadDetailPage({
    API: {
      put: async (url, body) => {
        puts.push({ url, file_path: body.get('file_path'), group_name: body.get('group_name') });
        return { ok: true, msg: '标签组已重命名' };
      },
    },
  });
  obj.$nextTick = (fn) => fn();
  obj.filePath = 'dir/a.jpg';
  const group = { id: 4, name: '元数据', is_default: false, tag_count: 2 };
  obj.detail = detailData([], { groups: [{ id: 1, name: 'default', is_default: true, tag_count: 1 }, group] });
  obj.reloadGroupsAndTags = async () => { reloads++; };

  // Unchanged name exits edit mode without hitting the network.
  obj.startRenameGroup(group);
  assert.equal(obj.editingGroupID, 4);
  assert.equal(obj.editingGroupName, '元数据');
  await obj.commitRenameGroup(group);
  assert.equal(obj.editingGroupID, 0);
  assert.equal(puts.length, 0);

  // Real rename PUTs the trimmed name, updates local label and reloads.
  obj.startRenameGroup(group);
  obj.editingGroupName = '  拍摄参数  ';
  await obj.commitRenameGroup(group);
  assert.deepEqual(puts, [{ url: '/api/files/group/4', file_path: 'dir/a.jpg', group_name: '拍摄参数' }]);
  assert.equal(group.name, '拍摄参数');
  assert.equal(reloads, 1);
});

test('inline group add creates and switches to the new group, while empty blur cancels quietly', async () => {
  const posts = [];
  const switched = [];
  const { obj } = loadDetailPage({
    API: {
      post: async (url, body) => {
        posts.push({ url, body });
        return { ok: true, msg: '标签组已创建' };
      },
    },
  });
  obj.$nextTick = (fn) => fn();
  obj.filePath = 'dir/a.jpg';
  obj.currentGroupID = 1;
  obj.detail = detailData([]);
  obj.reloadGroupsAndTags = async () => {
    obj.detail.groups = [
      { id: 1, name: 'default', is_default: true, tag_count: 1 },
      { id: 9, name: '版本v2', is_default: false, tag_count: 0 },
    ];
  };
  obj.switchGroup = (id) => { switched.push(id); obj.currentGroupID = id; };

  // Empty blur exits add mode without posting or toasting an error.
  obj.startAddGroup();
  assert.equal(obj.addingGroup, true);
  obj.newGroupName = '   ';
  await obj.commitAddGroup();
  assert.equal(obj.addingGroup, false);
  assert.equal(posts.length, 0);

  // Non-empty submit creates the group and activates its tab.
  obj.startAddGroup();
  obj.newGroupName = ' 版本v2 ';
  await obj.commitAddGroup();
  assert.equal(obj.addingGroup, false);
  assert.equal(posts.length, 1);
  assert.equal(posts[0].url, '/api/files/group');
  assert.deepEqual(JSON.parse(JSON.stringify(posts[0].body)), { file_path: 'dir/a.jpg', group_name: '版本v2' });
  assert.deepEqual(switched, [9]);
});

test('navigateToFile keeps the workbench mounted via switching, resets draft and reveals sidebar immediately', async () => {
  let release;
  const gate = new Promise((r) => { release = r; });
  const reveals = [];
  const pushed = [];
  const fileA = { id: 1, path: 'a.jpg', name: 'a.jpg', size: 10, type: 'image/jpeg', tag_cnt: 0, tag_done: false, ai_status: '' };
  const fileB = { id: 2, path: 'b.jpg', name: 'b.jpg', size: 12, type: 'image/jpeg', tag_cnt: 1, tag_done: true, ai_status: '' };
  const { obj } = loadDetailPage({
    history: { pushState: (...args) => pushed.push(args) },
    API: {
      fileDetail: async () => gate.then(() => ({ ok: true, detail: detailData([], { file: fileB }) })),
    },
  });
  obj.$nextTick = (fn) => fn();
  obj.revealSidebar = () => reveals.push(obj.filePath);
  obj.refreshSidebarRow = () => {};
  obj.detail = detailData([], { file: fileA });
  obj.loading = false;
  obj.filePath = 'a.jpg';
  obj.addTagSelectedId = 9;
  obj.addTagValue = 'draft';
  obj.tagValueChoices = [{ value: 'x' }];
  obj.editingGroupID = 4;
  obj.editingGroupName = '改名草稿';
  obj.addingGroup = true;
  obj.newGroupName = '新建草稿';
  obj.stageLoaded = true;
  obj.stageMeta = '100×100';

  obj.navigateToFile('b.jpg');

  assert.equal(obj.loading, false, 'switching files must not fall back to cold loading');
  assert.equal(obj.switching, true);
  assert.equal(obj.addTagSelectedId, 0);
  assert.equal(obj.addTagValue, '');
  assert.deepEqual([...obj.tagValueChoices], []);
  assert.equal(obj.editingGroupID, 0);
  assert.equal(obj.addingGroup, false);
  assert.equal(obj.newGroupName, '');
  assert.equal(obj.stageLoaded, false);
  assert.equal(obj.stageMeta, '');
  assert.equal(reveals[0], 'b.jpg', 'sidebar highlights target path before the detail request returns');
  assert.equal(pushed[0][2], '/files/detail/b.jpg');

  release();
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(obj.switching, false);
  assert.equal(obj.detail.file.id, 2);
});

test('renameFile updates url, detail and sidebar in place without a full reload', async () => {
  const replaced = [];
  const treeLoads = [];
  const reveals = [];
  const { obj } = loadDetailPage({
    history: { replaceState: (...args) => replaced.push(args) },
    API: {
      put: async () => ({ ok: true, msg: '文件已重命名为 «new.jpg»' }),
    },
  });
  obj.filePath = 'sub/old.jpg';
  obj.detail = detailData([], {
    file: { id: 1, path: 'sub/old.jpg', name: 'old.jpg', size: 10, type: 'image/jpeg', tag_cnt: 0, tag_done: false, ai_status: '' },
  });
  obj.treeApi = () => ({ load: async (opts) => treeLoads.push(opts) });
  obj.revealSidebar = () => reveals.push(obj.filePath);

  await obj.renameFile('new.jpg');

  assert.equal(obj.filePath, 'sub/new.jpg');
  assert.equal(obj.detail.file.path, 'sub/new.jpg');
  assert.equal(obj.detail.file.name, 'new.jpg');
  assert.equal(replaced[0][2], '/files/detail/sub/new.jpg');
  assert.deepEqual(JSON.parse(JSON.stringify(treeLoads)), [{ silent: true }]);
  assert.deepEqual(reveals, ['sub/new.jpg']);
});

function mountTree(cfg = {}, { apiGet, el, document: docStub } = {}) {
  return mountAlpine('core/tree.js', 'directoryTree', {
    core: ['utils.js'],
    args: [cfg],
    props: { $el: el || { querySelector: () => null }, $nextTick: (fn) => fn() },
    stubs: {
      ...(docStub ? { document: docStub } : {}),
      API: {
        get: apiGet || (async () => ({ ok: true, tree: [] })),
        mediaExtsReady: Promise.resolve(),
      },
    },
  });
}

test('refreshFileRow skips unchanged payloads and updates only indicator plus ancestor totals on change', async () => {
  const tree = [
    {
      name: 'dir', path: 'dir', is_dir: true, indexed: false, tag_cnt: 1, file_count: 1, done_count: 0,
      children: [
        { id: 1, name: 'a.jpg', path: 'dir/a.jpg', is_dir: false, indexed: true, tag_cnt: 1, tag_done: false, ai_status: '' },
      ],
    },
  ];
  let indReplaced = 0;
  let rowReplaced = 0;
  let dirInserted = '';
  const fakeInd = { replaceWith: () => { indReplaced++; }, remove: () => {} };
  const fakeRow = {
    getAttribute: (k) => (k === 'data-file-path' ? 'dir/a.jpg' : ''),
    querySelector: (sel) => (sel === '.tree-ind' ? fakeInd : null),
    appendChild: () => { indReplaced++; },
    replaceWith: () => { rowReplaced++; },
  };
  const fakeSummary = {
    querySelectorAll: () => [],
    insertAdjacentHTML: (_pos, html) => { dirInserted = html; },
  };
  const fakeDir = {
    getAttribute: (k) => (k === 'data-tree-path' ? 'dir' : ''),
    querySelector: () => fakeSummary,
  };
  const fakeContainer = {
    querySelectorAll: (sel) => (sel === '.tree-file' ? [fakeRow] : sel === '.tree-dir' ? [fakeDir] : []),
  };
  const { obj } = mountTree({}, {
    apiGet: async () => ({ ok: true, tree }),
    el: { querySelector: () => fakeContainer },
    document: { createElement: () => ({ innerHTML: '', firstElementChild: { tag: 'ind' } }) },
  });
  await obj.load();

  obj.refreshFileRow({ path: 'dir/a.jpg', tag_cnt: 1, tag_done: false, ai_status: '' });
  assert.equal(indReplaced, 0);
  assert.equal(rowReplaced, 0);

  obj.refreshFileRow({ path: 'dir/a.jpg', tag_cnt: 3, tag_done: true, ai_status: 'pending' });
  assert.equal(indReplaced, 1, 'indicator element updates in place');
  assert.equal(rowReplaced, 0, 'file row and its thumbnail img are never replaced');
  assert.ok(dirInserted.includes('1/1'), 'ancestor directory ratio reflects updated done_count');
});

test('directoryTree with lazyUnindexed:false skips /api/files/expand when directories are open', () => {
  const expandCalls = [];
  const fakeDir = {
    open: true,
    dataset: {},
    getAttribute: (k) => (k === 'data-tree-path' ? 'sub' : ''),
    querySelector: () => null,
    addEventListener: () => {},
  };
  const fakeContainer = {
    dataset: {},
    querySelectorAll: (sel) => (sel === '.tree-dir[data-tree-path]' ? [fakeDir] : []),
    closest: () => null,
    addEventListener: () => {},
  };
  const { obj } = mountTree({ lazyUnindexed: false }, {
    apiGet: async (url) => {
      if (url.startsWith('/api/files/expand')) expandCalls.push(url);
      return { ok: true, tree: [] };
    },
    el: { querySelector: () => fakeContainer },
  });
  obj.afterRender();
  assert.deepEqual(expandCalls, []);
});

test('directoryTree binds in-place file click even when treeHtml runs with .tree-root as $el', () => {
  const listeners = {};
  const clicked = [];
  const fakeContainer = {
    dataset: {},
    classList: { contains: (c) => c === 'tree-root' },
    querySelector: () => null,
    querySelectorAll: () => [],
    closest: () => null,
    addEventListener: (evt, fn) => { listeners[evt] = fn; },
  };
  const fakeHost = {
    querySelector: (sel) => (sel === '.tree-root' ? fakeContainer : null),
  };
  const { obj } = mountTree({ onFileClick: (node) => clicked.push(node) }, {
    el: fakeHost,
    apiGet: async () => ({ ok: true, tree: [] }),
  });
  obj.init();

  // Mirror Alpine evaluating x-html="treeHtml()" on the child .tree-root element.
  const childScope = Object.create(obj);
  childScope.$el = fakeContainer;
  childScope.treeHtml();

  assert.equal(typeof listeners.click, 'function', 'click delegation must bind onto .tree-root');

  let prevented = 0;
  const fakeLink = { textContent: 'b.mp4' };
  const fakeRow = {
    getAttribute: (k) => (k === 'data-file-path' ? 'dir/b.mp4' : ''),
    querySelector: () => fakeLink,
  };
  listeners.click({
    button: 0, metaKey: false, ctrlKey: false, shiftKey: false,
    preventDefault: () => { prevented++; },
    target: {
      closest: (sel) => {
        if (sel === '.tree-file:not(.tree-unindexed)') return fakeRow;
        if (sel === '.tree-file a') return fakeLink;
        return null;
      },
    },
  });

  assert.equal(prevented, 1, 'anchor click must prevent native page reload');
  assert.deepEqual(JSON.parse(JSON.stringify(clicked)), [{ path: 'dir/b.mp4', name: 'b.mp4' }]);
});
