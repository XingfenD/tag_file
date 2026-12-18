import assert from 'node:assert/strict';
import test from 'node:test';
import { fire, keydown, loadCore, mountPage } from './helpers.mjs';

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

function detailForPath(path, suggestions = [], extra = {}) {
  const name = path.split('/').pop();
  return detailData(suggestions, {
    file: {
      id: 1, path, name, size: 10, type: 'image/jpeg',
      tag_cnt: 0, tag_done: false, ai_status: '',
    },
    ...extra,
  });
}

async function mountDetail({
  path = 'a.jpg', url, detail, fileDetail, tree = [], tags = [], storage = {}, session = {},
  get, post, put, del, enqueueAi, showConfirm,
} = {}) {
  const requests = { get: [], fileDetail: [], post: [], put: [], del: [], enqueueAi: [] };
  const API = {
    get: async (req) => {
      requests.get.push(req);
      if (get) {
        const result = await get(req, requests);
        if (result !== undefined) return result;
      }
      if (req === '/api/ai/schema') {
        return { ok: true, ai_statuses: ['pending', 'running', 'failed', 'approved', 'rejected'] };
      }
      if (req === '/api/files') return { ok: true, tree: JSON.parse(JSON.stringify(tree)) };
      if (req.startsWith('/api/tags/values?')) return { ok: true, values: [] };
      if (req.startsWith('/api/files/random')) return { ok: true, file: null };
      return { ok: false };
    },
    loadAllTagsSafe: async () => tags,
    fileDetail: async (filePath, opts) => {
      requests.fileDetail.push({ filePath, opts: JSON.parse(JSON.stringify(opts || {})) });
      if (fileDetail) return fileDetail(filePath, opts, requests);
      const source = detail === undefined ? detailForPath(filePath) : detail;
      return { ok: true, detail: JSON.parse(JSON.stringify(source)) };
    },
    post: async (req, body) => {
      requests.post.push({ url: req, body });
      if (post) return post(req, body, requests);
      return { ok: true, msg: 'ok' };
    },
    put: async (req, body) => {
      requests.put.push({ url: req, body });
      if (put) return put(req, body, requests);
      return { ok: true, msg: 'ok' };
    },
    del: async (req) => {
      requests.del.push(req);
      if (del) return del(req, requests);
      return { ok: true };
    },
    enqueueAi: async (params) => {
      requests.enqueueAi.push(params);
      if (enqueueAi) return enqueueAi(params, requests);
      return { ok: true, msg: '已加入队列', queued: 1, skipped: [] };
    },
    onError: () => {},
  };
  const targetUrl = url || ('http://localhost/files/detail/' + path.split('/').map(encodeURIComponent).join('/'));
  const mounted = await mountPage(['pages/file/recommend.js', 'pages/file/detail.js'], {
    core: ['utils.js', 'ai.js', 'paged.js', 'components.js', 'tree.js'],
    fixture: 'file_detail',
    xData: 'fileDetailPage()',
    url: targetUrl,
    beforeScripts: (sandbox) => {
      sandbox.Element.prototype.scrollIntoView = function() {};
      for (const [key, value] of Object.entries(storage)) sandbox.localStorage.setItem(key, value);
      for (const [key, value] of Object.entries(session)) sandbox.sessionStorage.setItem(key, value);
    },
    stubs: {
      API,
      subscribeEvents: () => () => {},
      ...(showConfirm ? { showConfirm } : {}),
    },
  });
  await mounted.settle(10);
  return { ...mounted, requests };
}

function treeFile(path, extra = {}) {
  return {
    name: path.split('/').pop(), path, is_dir: false, indexed: true,
    tag_cnt: 0, tag_done: false, ai_status: '', file_size: 10,
    ...extra,
  };
}

async function remountRecommend(mounted, { get } = {}) {
  const session = {};
  for (let i = 0; i < mounted.sandbox.sessionStorage.length; i++) {
    const key = mounted.sandbox.sessionStorage.key(i);
    session[key] = mounted.sandbox.sessionStorage.getItem(key);
  }
  return mountDetail({
    url: mounted.sandbox.location.href,
    session,
    ...(get ? { get } : {}),
  });
}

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

test('formatDuration renders seconds, minutes and hours', async () => {
  const { sandbox: s } = await mountDetail();
  assert.equal(s.formatDuration(0), '0:00');
  assert.equal(s.formatDuration(75), '1:15');
  assert.equal(s.formatDuration(3725), '1:02:05');
  assert.equal(s.formatDuration(NaN), '');
});

test('/ focuses the tag search box and ignores typing contexts', async () => {
  const { root, doc } = await mountDetail();
  const input = root.querySelector('#add-tag-input');
  assert.ok(input);

  const bodyEv = keydown(doc.body, '/');
  assert.equal(doc.activeElement, input);
  assert.equal(bodyEv.defaultPrevented, true);

  const inputEv = keydown(input, '/');
  assert.equal(doc.activeElement, input);
  assert.equal(inputEv.defaultPrevented, false, 'typing a slash must not steal focus');
});

test('Cmd/Ctrl+Enter marks done in direct mode and advances in recommend mode', async () => {
  const direct = await mountDetail();
  keydown(direct.doc.body, 'Enter', { ctrlKey: true });
  await direct.settle(5);

  assert.equal(direct.requests.post[0].url, '/api/files/done');
  assert.deepEqual(JSON.parse(JSON.stringify(direct.requests.post[0].body)), {
    file_path: 'a.jpg', done: 'true',
  });
  assert.equal(direct.data.detail.file.tag_done, true);

  const fileA = { id: 1, path: 'a.jpg', name: 'a.jpg', size: 10, type: 'image/jpeg', tag_cnt: 0, tag_done: false, ai_status: '' };
  const recommend = await mountDetail({
    url: 'http://localhost/files/recommend',
    detail: detailData([], { file: fileA }),
    get: (req) => {
      if (req.startsWith('/api/files/random')) {
        return { ok: true, file: fileA, pool_total: 2, remaining: 1 };
      }
      return undefined;
    },
  });
  const beforeRandom = recommend.requests.get.filter((u) => u.startsWith('/api/files/random')).length;
  keydown(recommend.doc.body, 'Enter', { metaKey: true });
  await recommend.settle(8);

  assert.equal(recommend.requests.post[0].url, '/api/files/done');
  assert.equal(
    recommend.requests.get.filter((u) => u.startsWith('/api/files/random')).length,
    beforeRandom + 1,
  );
});

test('remembering a tag keeps a deduped, capped recent list in localStorage', async () => {
  const { root, data, sandbox, settle } = await mountDetail();
  data.recentTags = [];
  for (let i = 1; i <= 10; i++) data.rememberTag({ id: i, name: 't' + i });
  await settle();

  assert.equal(data.recentTags.length, 8);
  assert.equal(data.recentTags[0].name, 't10');
  assert.equal(root.querySelectorAll('.recent-tags .tag').length, 8);

  data.rememberTag({ id: 10, name: 't10' });
  await settle();
  assert.equal(data.recentTags.length, 8);
  assert.equal(data.recentTags[0].name, 't10', 're-used tag moves to the front');
  assert.deepEqual(JSON.parse(sandbox.localStorage.getItem('tagfile_recent_tags')).map((t) => t.id),
    Array.from(data.recentTags, (t) => t.id));
});

test('clicking a recent chip tags the file directly', async () => {
  const { root, requests, settle } = await mountDetail({
    path: 'a/b.jpg',
    detail: detailForPath('a/b.jpg', [], {
      groups: [{ id: 3, name: 'default', is_default: true, tag_count: 0 }],
    }),
    storage: {
      tagfile_recent_tags: JSON.stringify([{ id: 7, name: '裤子' }]),
    },
  });
  const chip = root.querySelector('.recent-tags .tag-clickable');
  const detailCalls = requests.fileDetail.length;

  fire(chip, 'click');
  await settle(6);

  assert.equal(requests.post[0].url, '/api/files/tag');
  assert.deepEqual(JSON.parse(JSON.stringify(requests.post[0].body)), {
    file_path: 'a/b.jpg', group_id: 3, tag_id: 7, tag_value: '',
  });
  assert.ok(requests.fileDetail.length > detailCalls);
});

test('pendingSuggestions is an empty list without a loaded detail', async () => {
  const { data, settle } = await mountDetail({
    fileDetail: () => new Promise(() => {}),
  });
  assert.equal(data.detail, null);
  assert.deepEqual(Array.from(data.pendingSuggestions), []);

  data.detail = detailData([pendingSug(1)]);
  await settle();
  assert.equal(data.pendingSuggestions.length, 1);
});

test('isDefaultGroupActive follows the selected group', async () => {
  const detail = detailData([], {
    groups: [
      { id: 1, name: 'default', is_default: true, tag_count: 0 },
      { id: 2, name: 'other', is_default: false, tag_count: 0 },
    ],
  });
  const { root, data, settle } = await mountDetail({ detail });
  const tabs = Array.from(root.querySelectorAll('.tabs .tab'));
  assert.equal(tabs.length, 2);

  fire(tabs[1], 'click');
  await settle(5);
  assert.equal(data.isDefaultGroupActive, false);

  fire(tabs[0], 'click');
  await settle(5);
  assert.equal(data.isDefaultGroupActive, true);

  data.currentGroupID = 99;
  assert.equal(data.isDefaultGroupActive, false);
});

test('reviewing one suggestion posts only its id and reloads the detail', async () => {
  const { root, data, requests, settle } = await mountDetail({
    detail: detailData([pendingSug(7)]),
    post: async () => ({ ok: true, msg: '已通过 1 条建议', approved: 1, failures: [] }),
  });
  const detailCalls = requests.fileDetail.length;
  const approve = root.querySelector('.ai-sug-row .decision-group button');

  fire(approve, 'click');
  await settle(8);

  assert.equal(requests.post[0].url, '/api/ai/suggestions/approve');
  assert.deepEqual(Array.from(requests.post[0].body.getAll('ids')), ['7']);
  assert.ok(requests.fileDetail.length > detailCalls);
  assert.equal(data.aiReviewBusy, false);
});

test('a review trigger is ignored while a request is already in flight', async () => {
  let release;
  const gate = new Promise((resolve) => { release = resolve; });
  const { root, data, requests, settle } = await mountDetail({
    detail: detailData([pendingSug(1), pendingSug(2)]),
    post: async () => {
      await gate;
      return { ok: true, msg: 'ok', approved: 1, failures: [] };
    },
  });
  const buttons = Array.from(root.querySelectorAll('.ai-sug-row .decision-group button'));

  fire(buttons[0], 'click');
  assert.equal(requests.post.length, 1);
  assert.equal(data.aiReviewBusy, true);
  fire(buttons[0], 'click');
  assert.equal(requests.post.length, 1, 'the concurrent trigger must not post a second request');

  release();
  await settle(8);
  assert.equal(data.aiReviewBusy, false);
});

test('全部通过 posts every pending id without confirmation', async () => {
  let confirms = 0;
  const { root, requests, settle } = await mountDetail({
    detail: detailData([pendingSug(3), pendingSug(9)]),
    showConfirm: (msg, onOk) => { confirms++; if (onOk) onOk(); },
    post: async () => ({ ok: true, msg: '已通过 2 条建议', approved: 2, failures: [] }),
  });

  fire(root.querySelector('.ai-sug-head .decision-group button'), 'click');
  await settle(8);

  assert.equal(confirms, 0);
  assert.equal(requests.post[0].url, '/api/ai/suggestions/approve');
  assert.deepEqual(Array.from(requests.post[0].body.getAll('ids')), ['3', '9']);
});

test('全部拒绝 goes through the confirm dialog before rejecting', async () => {
  const posts = [];
  let confirmed = 0;
  let onOk = null;
  const { root, requests, settle } = await mountDetail({
    detail: detailData([pendingSug(1), pendingSug(2)]),
    showConfirm: (msg, cb) => { confirmed++; onOk = cb; },
    post: async (url, body) => {
      posts.push({ url, ids: Array.from(body.getAll('ids')) });
      return { ok: true, msg: '已拒绝 2 条建议', rejected: 2, failures: [] };
    },
  });
  const buttons = Array.from(root.querySelectorAll('.ai-sug-head .decision-group button'));

  fire(buttons[1], 'click');
  assert.equal(confirmed, 1, 'reject asks for confirmation first');
  assert.equal(requests.post.length, 0, 'nothing is rejected before confirming');

  await onOk();
  await settle(5);
  assert.equal(posts[0].url, '/api/ai/suggestions/reject');
  assert.deepEqual(posts[0].ids, ['1', '2']);
});

test('silent refresh applies pending-suggestion changes and skips identical payloads', async () => {
  let response = null;
  const base = detailForPath('a.jpg', [pendingSug(5)]);
  response = { ok: true, detail: JSON.parse(JSON.stringify(base)) };
  const { root, data, settle } = await mountDetail({
    detail: base,
    fileDetail: async () => response,
  });
  assert.equal(data.loading, false);

  const kept = data.detail;
  await data.silentRefresh();
  await settle();
  assert.equal(data.detail, kept);

  const edited = detailForPath('a.jpg', [pendingSug(5, { final_tag_name: '风景' })]);
  response = { ok: true, detail: edited };
  await data.silentRefresh();
  await settle();
  assert.notEqual(data.detail, kept);
  assert.equal(data.detail.pending_suggestions[0].final_tag_name, '风景');
  assert.equal(root.querySelector('.ai-sug-name').textContent, '风景');

  const cleared = detailData([], { file: { ...base.file, ai_status: 'approved' } });
  response = { ok: true, detail: cleared };
  await data.silentRefresh();
  await settle();
  assert.equal(data.detail.pending_suggestions.length, 0);
  assert.equal(data.detail.file.ai_status, 'approved');
});

test('一个迟到的旧文件响应不得覆盖切换后的当前文件', async () => {
  let release;
  const gate = new Promise((resolve) => { release = resolve; });
  const fileA = { id: 1, path: 'a.jpg', name: 'a.jpg', size: 10, type: 'image/jpeg', tag_cnt: 0, tag_done: false, ai_status: '' };
  const fileB = { id: 2, path: 'b.jpg', name: 'b.jpg', size: 10, type: 'image/jpeg', tag_cnt: 0, tag_done: false, ai_status: '' };
  const { data, settle } = await mountDetail({
    path: 'a.jpg',
    fileDetail: (filePath) => (filePath === 'a.jpg'
      ? gate.then(() => ({ ok: true, detail: detailData([], { file: fileA }) }))
      : Promise.resolve({ ok: true, detail: detailData([], { file: fileB }) })),
  });

  await data.navigateToFile('b.jpg');
  assert.equal(data.detail.file.id, 2);

  release();
  await settle(5);
  assert.equal(data.detail.file.id, 2, 'the stale A response must not replace B');
});

test('a stale silent refresh cannot overwrite an explicit reload of the same view', async () => {
  const base = detailForPath('a.jpg', [pendingSug(1)]);
  const gate = Promise.withResolvers();
  let calls = 0;
  const { data, settle } = await mountDetail({
    detail: base,
    fileDetail: async (_path, opts) => {
      calls++;
      if (calls === 2) {
        await gate.promise;
        return { ok: true, detail: detailForPath('a.jpg', [pendingSug(99)]) };
      }
      if (calls >= 3) return { ok: true, detail: detailForPath('a.jpg', [pendingSug(2)]) };
      return { ok: true, detail: base };
    },
  });

  const stale = data.silentRefresh();
  const reload = data.reloadGroupsAndTags();
  await reload;
  await settle(4);
  assert.equal(data.detail.pending_suggestions[0].suggestion_id, 2);

  gate.resolve();
  await stale;
  await settle(4);
  assert.equal(data.detail.pending_suggestions[0].suggestion_id, 2,
    'the pre-reload silent response must not replace the explicit reload result');
});

test('recommend pushes a detail URL that refreshes back into recommend mode', async () => {
  const rec = await mountDetail({
    url: 'http://localhost/files/recommend',
    get: async (req) => {
      if (req.startsWith('/api/files/random')) {
        return { ok: true, file: { id: 1, path: 'dir/a b.jpg' }, pool_total: 12, remaining: 7 };
      }
      return undefined;
    },
  });
  assert.equal(rec.data.recommend, true);
  assert.equal(rec.sandbox.location.pathname, '/files/detail/dir/a%20b.jpg');
  assert.equal(rec.sandbox.location.search, '?from=recommend');

  const progress = rec.data.recProgress;
  assert.ok(progress > 0);
  const refreshed = await remountRecommend(rec);
  assert.equal(refreshed.data.recommend, true);
  assert.equal(refreshed.data.filePath, 'dir/a b.jpg');
  assert.equal(refreshed.data.recTotal, rec.data.recTotal);
  assert.equal(refreshed.data.recRemaining, rec.data.recRemaining);
  assert.equal(refreshed.data.recProgress, progress);
});

test('an empty recommend result clears the old file and stats before refresh and sidebar navigation', async () => {
  const get = async (req) => {
    if (!req.startsWith('/api/files/random')) return undefined;
    const scope = new URLSearchParams(req.slice(req.indexOf('?') + 1)).get('scope');
    return scope === 'todo'
      ? { ok: true, file: { id: 1, path: 'a.jpg' }, pool_total: 8, remaining: 6 }
      : { ok: true, file: null };
  };
  const rec = await mountDetail({
    url: 'http://localhost/files/recommend',
    tree: [treeFile('a.jpg')],
    get,
  });
  assert.equal(rec.data.detail.file.path, 'a.jpg');
  assert.ok(rec.data.recTotal > 0);

  rec.data.recScope = 'all';
  await rec.data.nextFile();
  await rec.settle(5);
  assert.equal(rec.data.recEmpty, true);
  assert.equal(rec.data.detail, null);
  assert.equal(rec.data.filePath, '');
  assert.equal(rec.data.recTotal, 0);
  assert.equal(rec.data.recRemaining, 0);
  assert.equal(rec.sandbox.location.pathname, '/files/recommend');

  const refreshed = await remountRecommend(rec, {
    get: async (req) => (req.startsWith('/api/files/random') ? { ok: true, file: null } : undefined),
  });
  assert.equal(refreshed.data.recScope, 'all');
  assert.equal(refreshed.data.recEmpty, true);
  assert.equal(refreshed.data.detail, null);
  assert.equal(refreshed.data.recTotal, 0);
  assert.equal(refreshed.data.recRemaining, 0);

  const rowA = rec.root.querySelector('#wb-dir-tree .tree-file[data-file-path="a.jpg"] a');
  assert.ok(rowA);
  rowA.dispatchEvent(new rec.doc.defaultView.MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
  await rec.settle(8);
  assert.equal(rec.data.recEmpty, false);
  assert.equal(rec.data.filePath, 'a.jpg');
  assert.equal(rec.data.detail.file.path, 'a.jpg');
  assert.ok(rec.root.querySelector('.wb-name'));
  assert.equal(rec.sandbox.location.pathname, '/files/detail/a.jpg');
  assert.equal(rec.sandbox.location.search, '?from=recommend');

  const reopened = await remountRecommend(rec);
  assert.equal(reopened.data.recommend, true);
  assert.equal(reopened.data.recEmpty, false);
  assert.equal(reopened.data.filePath, 'a.jpg');
  assert.ok(reopened.root.querySelector('.wb-pipeline'));
});

test('a failed recommend range switch refreshes into the selected scope without old progress', async () => {
  let fail = false;
  const rec = await mountDetail({
    url: 'http://localhost/files/recommend',
    get: async (req) => {
      if (!req.startsWith('/api/files/random')) return undefined;
      if (fail) return { ok: false, msg: 'random failed' };
      return { ok: true, file: { id: 1, path: 'a.jpg' }, pool_total: 8, remaining: 6 };
    },
  });
  assert.ok(rec.data.recTotal > 0);

  fail = true;
  rec.data.recScope = 'untagged';
  await rec.data.nextFile();
  await rec.settle(5);
  assert.ok(rec.data.error);
  assert.equal(rec.data.detail, null);
  assert.equal(rec.data.recTotal, 0);
  assert.equal(rec.data.recRemaining, 0);
  assert.equal(rec.sandbox.location.pathname, '/files/recommend');

  const refreshed = await remountRecommend(rec, {
    get: async (req) => {
      if (!req.startsWith('/api/files/random')) return undefined;
      return { ok: false, msg: 'random failed' };
    },
  });
  assert.equal(refreshed.data.recScope, 'untagged');
  assert.equal(refreshed.data.error !== '', true);
  assert.equal(refreshed.data.detail, null);
  assert.equal(refreshed.data.recTotal, 0);
  assert.equal(refreshed.data.recRemaining, 0);
  assert.equal(refreshed.requests.fileDetail.length, 0);
  assert.ok(refreshed.requests.get.some((url) => url.includes('scope=untagged')));
});

test('recommend disables scope changes while a next-file request is in flight', async () => {
  const gate = Promise.withResolvers();
  let defer = false;
  const { root, data, settle } = await mountDetail({
    url: 'http://localhost/files/recommend',
    get: async (req) => {
      if (!req.startsWith('/api/files/random')) return undefined;
      if (defer) {
        await gate.promise;
        return { ok: true, file: { id: 2, path: 'b.jpg' }, pool_total: 4, remaining: 3 };
      }
      return { ok: true, file: { id: 1, path: 'a.jpg' }, pool_total: 4, remaining: 3 };
    },
  });
  const trigger = root.querySelector('.wb-pipeline .select-menu-trigger');
  assert.equal(trigger.disabled, false);

  defer = true;
  const pending = data.nextFile();
  await settle();
  assert.equal(trigger.disabled, true);

  gate.resolve();
  await pending;
  await settle();
  assert.equal(trigger.disabled, false);
});

test('re-recognition clears the pending section optimistically', async () => {
  const { root, data, requests, settle } = await mountDetail({
    detail: detailData([pendingSug(1)], {
      file: { id: 1, path: 'a.jpg', name: 'a.jpg', size: 10, type: 'image/jpeg', tag_cnt: 0, tag_done: false, ai_status: 'pending' },
    }),
  });

  fire(root.querySelector('#ai-recognize-btn'), 'click');
  await settle(8);

  const params = requests.enqueueAi[0];
  assert.deepEqual(Array.from(params.getAll('paths')), ['a.jpg']);
  assert.equal(params.get('force'), 'true');
  assert.equal(data.detail.pending_suggestions.length, 0);
  assert.equal(data.detail.file.ai_status, 'running');
});

test('mounted instances own their mutable mixin defaults', async () => {
  const { doc, sandbox, settle } = await mountPage(
    ['pages/file/recommend.js', 'pages/file/detail.js'],
    {
      core: ['utils.js', 'ai.js', 'paged.js'],
      xData: '{}',
      url: 'http://localhost/files/recommend',
      build: (d) => {
        const wrap = d.createElement('div');
        for (const id of ['inst-a', 'inst-b']) {
          const el = d.createElement('div');
          el.id = id;
          el.setAttribute('x-data', 'fileDetailPage()');
          wrap.appendChild(el);
        }
        return wrap;
      },
      stubs: {
        API: {
          get: async (req) => (req === '/api/ai/schema'
            ? { ok: true, ai_statuses: [] }
            : req.startsWith('/api/files/random') ? { ok: true, file: null } : { ok: false }),
          loadAllTagsSafe: async () => [],
          onError: () => {},
        },
        subscribeEvents: () => () => {},
      },
    },
  );
  await settle(8);
  const a = sandbox.Alpine.$data(doc.getElementById('inst-a'));
  const b = sandbox.Alpine.$data(doc.getElementById('inst-b'));

  a.recSeen.push(1);
  assert.equal(b.recSeen.length, 0, 'a 的已见记录漏进了 b');
  b.recSeen.push(2, 3);
  assert.deepEqual(Array.from(a.recSeen), [1], 'b 的已见记录改动了 a');
});

test('the recommend route mounts the mixin; the detail route stays bare', async () => {
  const recommend = await mountDetail({
    url: 'http://localhost/files/recommend',
  });
  const page = recommend.data;
  assert.equal(typeof page.nextFile, 'function');
  assert.equal(typeof page.doneAndNext, 'function');
  assert.equal(typeof page.pushSeen, 'function');
  assert.equal(typeof page.readSeen, 'function');
  assert.equal(page.recommend, true);

  const detail = await mountDetail();
  assert.equal(detail.data.nextFile, undefined);
  assert.equal(detail.data.recommend, false);
});

test('pushSeen caps at the server-provided exclude cap keeping the newest tail and persists', async () => {
  const { data, sandbox } = await mountDetail({
    url: 'http://localhost/files/recommend',
  });
  data.recSeenCap = 500;
  data.recSeen = Array.from({ length: 500 }, (_, i) => i + 1);
  data.pushSeen(999);

  assert.equal(data.recSeen.length, 500);
  assert.equal(data.recSeen[0], 2);
  assert.equal(data.recSeen[499], 999);
  assert.deepEqual(
    JSON.parse(sandbox.sessionStorage.getItem('tagfile_recommend_seen')),
    Array.from(data.recSeen),
  );
});

test('readSeen falls back to [] on bad JSON and keeps only positive numbers', async () => {
  const { data, sandbox } = await mountDetail({
    url: 'http://localhost/files/recommend',
  });
  sandbox.sessionStorage.setItem('tagfile_recommend_seen', 'x{');
  assert.deepEqual(JSON.parse(JSON.stringify(data.readSeen())), []);

  sandbox.sessionStorage.setItem('tagfile_recommend_seen', JSON.stringify([1, 'a', -2, 0, 3]));
  assert.deepEqual(JSON.parse(JSON.stringify(data.readSeen())), [1, 3]);
});

test('inline group rename saves trimmed changes and ignores no-op blurs', async () => {
  const detail = detailForPath('dir/a.jpg', [], {
    groups: [
      { id: 1, name: 'default', is_default: true, tag_count: 1 },
      { id: 4, name: '元数据', is_default: false, tag_count: 2 },
    ],
  });
  const { root, data, requests, settle } = await mountDetail({ path: 'dir/a.jpg', detail });
  const detailCalls = requests.fileDetail.length;
  const editButton = () => Array.from(root.querySelectorAll('.tabs .tab'))[1].querySelector('.tab-edit');
  const renameInput = () => root.querySelector('.tabs .tab.is-editing input.input-inline');

  fire(editButton(), 'click');
  await settle();
  assert.equal(data.groupEditor.editing, 4);
  assert.equal(renameInput().value, '元数据');
  fire(renameInput(), 'blur');
  await settle();
  assert.equal(data.groupEditor.editing, 0);
  assert.equal(requests.put.length, 0);

  fire(editButton(), 'click');
  await settle();
  const input = renameInput();
  input.value = '  拍摄参数  ';
  fire(input, 'input');
  await settle();
  fire(input, 'blur');
  await settle(6);

  assert.equal(requests.put[0].url, '/api/files/group/4');
  assert.deepEqual(JSON.parse(JSON.stringify(requests.put[0].body)), {
    file_path: 'dir/a.jpg', group_name: '拍摄参数',
  });
  assert.equal(data.detail.groups[1].name, '拍摄参数');
  assert.equal(root.querySelectorAll('.tabs .tab')[1].querySelector('.tab-name').textContent, '拍摄参数');
  assert.equal(requests.fileDetail.length, detailCalls, 'a group rename touches only the tab label, no detail reload');
});

test('inline group add switches to the id the server returns', async () => {
  const detail = detailForPath('dir/a.jpg');
  const { root, data, requests, settle } = await mountDetail({
    path: 'dir/a.jpg',
    detail,
    post: async () => ({ ok: true, id: 9 }),
  });
  const addButton = () => root.querySelector('.tabs .tab-add');
  const addInput = () => root.querySelector('.tabs .tab.is-editing input.input-inline');

  fire(addButton(), 'click');
  await settle();
  assert.equal(data.groupEditor.adding, true);
  addInput().value = '   ';
  fire(addInput(), 'input');
  await settle();
  fire(addInput(), 'blur');
  await settle();
  assert.equal(data.groupEditor.adding, false);
  assert.equal(requests.post.length, 0);

  fire(addButton(), 'click');
  await settle();
  const input = addInput();
  input.value = ' 版本v2 ';
  fire(input, 'input');
  await settle();
  fire(input, 'blur');
  await settle(6);

  assert.equal(data.groupEditor.adding, false);
  assert.equal(requests.post[0].url, '/api/files/group');
  assert.deepEqual(JSON.parse(JSON.stringify(requests.post[0].body)), {
    file_path: 'dir/a.jpg', group_name: '版本v2',
  });
  assert.equal(data.currentGroupID, 9);
  assert.ok(requests.fileDetail.some((call) => call.opts.groupId === 9));
});

test('navigateToFile keeps the workbench mounted via switching, resets draft and reveals sidebar immediately', async () => {
  let release;
  const gate = new Promise((resolve) => { release = resolve; });
  const fileA = { id: 1, path: 'a.jpg', name: 'a.jpg', size: 10, type: 'image/jpeg', tag_cnt: 0, tag_done: false, ai_status: '' };
  const fileB = { id: 2, path: 'b.jpg', name: 'b.jpg', size: 12, type: 'image/jpeg', tag_cnt: 1, tag_done: true, ai_status: '' };
  const { root, data, sandbox, requests, settle } = await mountDetail({
    path: 'a.jpg',
    detail: detailData([], { file: fileA }),
    tree: [treeFile('a.jpg'), treeFile('b.jpg')],
    fileDetail: (filePath) => (filePath === 'b.jpg'
      ? gate.then(() => ({ ok: true, detail: detailData([], { file: fileB }) }))
      : Promise.resolve({ ok: true, detail: detailData([], { file: fileA }) })),
  });
  assert.equal(data.loading, false);
  assert.equal(data.detail.file.id, 1);

  data.addTagSelectedId = 9;
  data.addTagValue = 'draft';
  data.tagValueChoices = [{ value: 'x' }];
  data.groupEditor.editing = 4;
  data.groupEditor.draft = '改名草稿';
  data.groupEditor.adding = true;
  data.groupEditor.newName = '新建草稿';
  data.stageLoaded = true;
  data.stageMeta = '100×100';
  await settle();

  const switching = data.navigateToFile('b.jpg');

  assert.equal(data.loading, false, 'switching files must not fall back to cold loading');
  assert.equal(data.switching, true);
  assert.equal(data.addTagSelectedId, 0);
  assert.equal(data.addTagValue, '');
  assert.deepEqual(Array.from(data.tagValueChoices), []);
  assert.equal(data.groupEditor.editing, 0);
  assert.equal(data.groupEditor.adding, false);
  assert.equal(data.groupEditor.newName, '');
  assert.equal(data.stageLoaded, false);
  assert.equal(data.stageMeta, '');
  assert.equal(root.querySelector('.tree-file[data-file-path="b.jpg"]').classList.contains('tree-current'), true);
  assert.equal(root.querySelector('.tree-file[data-file-path="a.jpg"]').classList.contains('tree-current'), false);
  assert.equal(sandbox.location.pathname, '/files/detail/b.jpg');
  assert.equal(requests.fileDetail.some((call) => call.filePath === 'b.jpg'), true);

  release();
  await switching;
  await settle();
  assert.equal(data.switching, false);
  assert.equal(data.detail.file.id, 2);
});

test('shortcut during initial detail load does not cache empty refs', async () => {
  const gate = Promise.withResolvers();
  const { root, data, doc, settle } = await mountDetail({
    path: 'a.jpg',
    fileDetail: () => gate.promise.then(() => ({ ok: true, detail: detailForPath('a.jpg') })),
  });
  assert.equal(data.loading, true);
  keydown(doc.body, '/');
  gate.resolve();
  await settle(8);
  assert.equal(data.loading, false);

  const input = root.querySelector('#add-tag-input');
  keydown(doc.body, '/');
  assert.equal(doc.activeElement, input);
});

test('bracket navigation follows sorted indexed files including collapsed directories', async () => {
  const tree = [
    treeFile('a.jpg'),
    treeFile('b.jpg'),
    treeFile('skip.jpg', { indexed: false }),
    {
      name: 'sub', path: 'sub', is_dir: true,
      children: [
        treeFile('sub/d.jpg'),
        treeFile('sub/e.jpg', { indexed: false }),
        treeFile('sub/f.jpg'),
      ],
    },
  ];
  const { root, data, doc, settle } = await mountDetail({ path: 'a.jpg', tree });
  assert.equal(root.querySelector('[data-tree-path="sub"]').open, false);

  keydown(doc.body, ']');
  await settle(5);
  assert.equal(data.filePath, 'b.jpg');
  keydown(doc.body, ']');
  await settle(5);
  assert.equal(data.filePath, 'sub/d.jpg');
  keydown(doc.body, ']');
  await settle(5);
  assert.equal(data.filePath, 'sub/f.jpg');
  keydown(doc.body, ']');
  await settle(5);
  assert.equal(data.filePath, 'a.jpg');
  keydown(doc.body, '[');
  await settle(5);
  assert.equal(data.filePath, 'sub/f.jpg');

  data.applySort('name', 'desc');
  await settle();
  keydown(doc.body, ']');
  await settle(5);
  assert.equal(data.filePath, 'sub/d.jpg');
  keydown(doc.body, ']');
  await settle(5);
  assert.equal(data.filePath, 'b.jpg');
});

test('renameFile updates url, detail and sidebar in place without a full reload', async () => {
  const treeNodes = [treeFile('sub/old.jpg')];
  const { root, data, sandbox, requests, settle } = await mountDetail({
    path: 'sub/old.jpg',
    detail: detailForPath('sub/old.jpg'),
    tree: treeNodes,
    put: async (url) => {
      if (url === '/api/files/rename') {
        treeNodes.splice(0, treeNodes.length, treeFile('sub/new.jpg'));
      }
      return { ok: true, msg: '文件已重命名为 «new.jpg»' };
    },
  });
  const detailCalls = requests.fileDetail.length;
  const treeCallsBefore = requests.get.filter((u) => u === '/api/files').length;

  fire(root.querySelector('.wb-name .inline-edit-display'), 'click');
  await settle();
  const input = root.querySelector('.wb-name input.input-inline');
  input.value = 'new.jpg';
  fire(input, 'input');
  await settle();
  keydown(input, 'Enter');
  await settle(8);

  assert.equal(requests.put[0].url, '/api/files/rename');
  assert.deepEqual(JSON.parse(JSON.stringify(requests.put[0].body)), {
    file_path: 'sub/old.jpg', new_name: 'new.jpg',
  });
  assert.equal(data.filePath, 'sub/new.jpg');
  assert.equal(data.detail.file.path, 'sub/new.jpg');
  assert.equal(data.detail.file.name, 'new.jpg');
  assert.equal(sandbox.location.pathname, '/files/detail/sub/new.jpg');
  assert.ok(requests.get.filter((u) => u === '/api/files').length > treeCallsBefore);
  assert.equal(root.querySelector('.tree-file[data-file-path="sub/new.jpg"]').classList.contains('tree-current'), true);
  assert.equal(requests.fileDetail.length, detailCalls, 'rename must not reload the detail');
});
