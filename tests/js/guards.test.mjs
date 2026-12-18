import assert from 'node:assert/strict';
import test from 'node:test';
import { fire, keydown, loadCore, mountPage } from './helpers.mjs';

function deferred() {
  let resolve, reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

function detailFor(path, extra = {}) {
  const name = path.split('/').pop();
  return {
    file: { id: 1, path, name, size: 10, type: 'image/jpeg',
      tag_cnt: 0, tag_done: false, ai_status: '' },
    media_type: 'image', video_playable: false,
    groups: [{ id: 1, name: 'default', is_default: true, tag_count: 0 }],
    tags: [], pagination: { page: 1, total: 0, total_pages: 0 },
    pending_suggestions: [],
    ...extra,
  };
}

async function mountDetailGuard({
  path = 'a.jpg', detail, tags = [], storage = {}, post, put, get, enqueueAi, showConfirm,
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
      if (req === '/api/files') return { ok: true, tree: [] };
      if (req.startsWith('/api/tags/values?')) return { ok: true, values: [] };
      return { ok: false };
    },
    loadAllTagsSafe: async () => tags,
    fileDetail: async (filePath) => {
      requests.fileDetail.push(filePath);
      const source = detail || detailFor(filePath);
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
      return { ok: true };
    },
    enqueueAi: async (params) => {
      requests.enqueueAi.push(params);
      if (enqueueAi) return enqueueAi(params, requests);
      return { ok: true, msg: '已加入队列', queued: 1, skipped: [] };
    },
    onError: () => {},
  };
  const mounted = await mountPage(['pages/file/recommend.js', 'pages/file/detail.js'], {
    core: ['utils.js', 'ai.js', 'paged.js', 'components.js', 'tree.js'],
    fixture: 'file_detail',
    xData: 'fileDetailPage()',
    url: 'http://localhost/files/detail/' + path.split('/').map(encodeURIComponent).join('/'),
    beforeScripts: (sandbox) => {
      sandbox.Element.prototype.scrollIntoView = function() {};
      for (const [key, value] of Object.entries(storage)) sandbox.localStorage.setItem(key, value);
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

async function mountTagGuard({ tags = [], categories = [{ id: 1, name: 'c' }], post, put } = {}) {
  const requests = { get: [], post: [], put: [], del: [] };
  const API = {
    get: async (req) => {
      requests.get.push(req);
      if (req === '/api/categories') return { ok: true, items: categories };
      if (req.startsWith('/api/tags/values/batch')) return { ok: true, values: {} };
      if (req.startsWith('/api/tags?')) return { ok: true, view: 'tree', tree: tags };
      return { ok: false };
    },
    loadAllTagsSafe: async () => [],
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
      return { ok: true };
    },
    onError: () => {},
  };
  const mounted = await mountPage(['pages/tag/tree-model.js', 'pages/tag/tree-renderer.js', 'pages/tag/tag-data.js', 'pages/tag/main.js'], {
    core: ['utils.js', 'paged.js', 'components.js'],
    fixture: 'tag',
    xData: 'tagPage()',
    stubs: {
      API,
      createTargetDrag: () => ({ destroy() {} }),
    },
  });
  await mounted.settle(8);
  return { ...mounted, requests };
}

async function mountReviewGuard({ tasks = [], post } = {}) {
  const requests = { get: [], post: [] };
  const API = {
    get: async (req) => {
      requests.get.push(req);
      if (req === '/api/files/dirs') return { ok: true, dirs: [] };
      if (req.startsWith('/api/ai/suggestions')) {
        return { ok: true, groups: [], pagination: { page: 1, total: 0, total_pages: 0 } };
      }
      if (req.startsWith('/api/ai/tasks')) {
        return { ok: true, items: tasks, pagination: { page: 1, total: tasks.length, total_pages: 1 } };
      }
      return { ok: false };
    },
    loadAllTagsSafe: async () => [],
    post: async (req, body) => {
      requests.post.push({ url: req, body });
      if (post) return post(req, body, requests);
      return { ok: true, msg: 'ok' };
    },
    onError: () => {},
  };
  const mounted = await mountPage('pages/review/main.js', {
    core: ['utils.js', 'ai.js', 'paged.js', 'components.js', 'scrollspy.js'],
    fixture: 'review',
    xData: 'reviewPage()',
    stubs: { API, subscribeEvents: () => () => {} },
  });
  await mounted.settle(8);
  return { ...mounted, requests };
}

/* ── Shared guard primitive ── */

test('withBusy blocks concurrent calls, returns the result, and releases on settle', async () => {
  const s = loadCore(['utils.js'], {});
  const gate = deferred();
  const owner = { busy: false };
  let runs = 0;
  const run = () => s.withBusy(owner, 'busy', async () => {
    runs++;
    await gate.promise;
    return 'done';
  });

  const first = run();
  const second = run();
  assert.equal(runs, 1);
  assert.equal(owner.busy, true);
  gate.resolve();
  assert.equal(await first, 'done');
  assert.equal(await second, undefined);
  assert.equal(owner.busy, false);

  const third = run();
  assert.equal(runs, 2);
  gate.resolve();
  await third;
});

test('withBusy releases its flag when the action rejects', async () => {
  const s = loadCore(['utils.js'], {});
  const owner = { busy: false };
  await assert.rejects(
    s.withBusy(owner, 'busy', async () => { throw new Error('boom'); }),
    /boom/
  );
  assert.equal(owner.busy, false);
});

test('withBusy isolates guards stored on separate keys of one map', async () => {
  const s = loadCore(['utils.js'], {});
  const gate = deferred();
  const map = {};
  let runs = 0;
  const run = (id) => s.withBusy(map, id, async () => { runs++; await gate.promise; });

  const a = run('a');
  const a2 = run('a');
  const b = run('b');
  assert.equal(runs, 2);
  gate.resolve();
  await Promise.all([a, a2, b]);
  assert.equal(map.a, false);
  assert.equal(map.b, false);
});

/* ── File detail guards ── */

test('toggleTagDone ignores repeated triggers while the request is in flight', async () => {
  const gate = deferred();
  const { doc, data, requests, settle } = await mountDetailGuard({
    post: async () => gate.promise,
  });

  keydown(doc.body, 'Enter', { ctrlKey: true });
  assert.equal(requests.post.length, 1);
  assert.equal(data.tagDoneBusy, true);

  keydown(doc.body, 'Enter', { ctrlKey: true });
  assert.equal(requests.post.length, 1);

  gate.resolve({ ok: true, msg: '' });
  await settle(6);
  assert.equal(data.detail.file.tag_done, true);
  assert.equal(data.tagDoneBusy, false);
});

test('adding tags from the form and recent chips share one in-flight guard', async () => {
  const gate = deferred();
  const { root, data, requests, settle } = await mountDetailGuard({
    tags: [{ id: 9, name: 't9', path: 't9', cat: '', cid: 1 }],
    storage: { tagfile_recent_tags: JSON.stringify([{ id: 7, name: 't7' }]) },
    post: async () => gate.promise,
  });
  const input = root.querySelector('#add-tag-input');
  input.value = 't9';
  fire(input, 'input');
  await settle();
  keydown(input, 'Enter');
  await settle();
  assert.equal(data.addTagSelectedId, 9);

  fire(root.querySelector('.tag-add-form'), 'submit');
  assert.equal(requests.post.length, 1);
  assert.equal(data.tagAdding, true);

  fire(root.querySelector('.recent-tags .tag-clickable'), 'click');
  assert.equal(requests.post.length, 1);

  gate.resolve({ ok: true, msg: '' });
  await settle(6);
  assert.equal(data.tagAdding, false);
  assert.equal(data.addTagSelectedId, 0);
});

/* ── Tag page guards ── */

test('tag creation ignores a second submit while the first is pending', async () => {
  const gate = deferred();
  const { root, data, requests, settle } = await mountTagGuard({
    post: async () => gate.promise,
  });
  const form = root.querySelector('#add-tag-form-inline');
  const input = form.querySelector('input[name="tag_name"]');
  data.addCategoryID = '1';
  input.value = 'new';
  fire(input, 'input');
  await settle();

  fire(form, 'submit');
  fire(form, 'submit');
  assert.equal(requests.post.length, 1);
  assert.equal(data.tagAdding, true);

  gate.resolve({ ok: true, msg: '标签已添加' });
  await settle(6);
  assert.equal(data.tagAdding, false);
});

test('tag drag move ignores a second move while the first is pending', async () => {
  const gate = deferred();
  const { data, requests, settle } = await mountTagGuard({
    put: async () => gate.promise,
  });

  const first = data.doDragMove(1, 'parent', 0);
  const second = data.doDragMove(1, 'other', 0);
  assert.equal(requests.put.length, 1);
  assert.equal(data.dragMoving, true);

  gate.resolve({ ok: true, msg: '标签已移动' });
  await Promise.all([first, second]);
  await settle(5);
  assert.equal(data.dragMoving, false);
});

/* ── Review page task actions ── */

test('retry and refine are guarded per task', async () => {
  const gate = deferred();
  const { root, data, requests, settle } = await mountReviewGuard({
    tasks: [
      { task_id: 5, status: 'failed', can_refine: true },
      { task_id: 6, status: 'failed', can_refine: false },
    ],
    post: async () => gate.promise,
  });
  const rows = Array.from(root.querySelectorAll('#ai-task-tbody tr'));
  const actions = (row) => Array.from(row.querySelectorAll('.col-actions button'));
  const row0 = actions(rows[0]);
  const row1 = actions(rows[1]);

  fire(row0[1], 'click');
  fire(row0[1], 'click');
  fire(row0[0], 'click');
  fire(row1[0], 'click');

  assert.deepEqual(requests.post.map((p) => p.url), [
    '/api/ai/tasks/5/retry', '/api/ai/tasks/6/retry',
  ]);
  assert.equal(data.taskBusy['5'], true);
  assert.equal(data.taskBusy['6'], true);

  gate.resolve({ ok: true, msg: '' });
  await settle(8);
  assert.equal(data.taskBusy['5'], false);
  assert.equal(data.taskBusy['6'], false);
});

/* ── Shared modal / inline edit ── */

test('modal save ignores repeated Enter calls while saving', async () => {
  const gate = deferred();
  let saves = 0;
  const { doc, sandbox, settle } = await mountPage([], {
    core: ['utils.js', 'stores.js'],
    xData: '{}',
    build: (d) => d.createElement('div'),
  });
  await settle();
  const modal = sandbox.Alpine.store('modal');
  modal.show({
    title: 't',
    fields: [{ name: 'x', value: 'v' }],
    onSave: async () => { saves++; return gate.promise; },
  });

  keydown(doc.body, 'Enter');
  keydown(doc.body, 'Enter');
  assert.equal(saves, 1);
  assert.equal(modal.loading, true);

  gate.resolve();
  await settle(6);
  assert.equal(modal.loading, false);
  assert.equal(modal.active, false);
});

async function mountDialogs() {
  const API = {
    get: async (req) => (req === '/api/stats' || req === '/api/meta'
      ? { ok: true, stats: {}, meta: {} }
      : { ok: false }),
  };
  return mountPage([], {
    core: ['utils.js', 'stores.js', 'routes.js', 'nav.js'],
    xData: '{}',
    beforeScripts: (sandbox) => {
      sandbox.Element.prototype.getClientRects = function () { return [{}]; };
    },
    stubs: { API, subscribeEvents: () => () => {} },
    build: (doc) => {
      const wrap = doc.createElement('div');
      const trigger = doc.createElement('button');
      trigger.id = 'trigger';
      const palette = doc.createElement('div');
      palette.id = 'cmd-palette';
      palette.setAttribute('x-data', "dialogFocus({ open: () => $store.palette.open, target: '#cmd-palette-input' })");
      palette.innerHTML = '<input id="cmd-palette-input">';
      const confirm = doc.createElement('div');
      confirm.id = 'confirm-modal';
      confirm.setAttribute('x-data', "dialogFocus({ open: () => $store.confirm.active, target: () => $store.confirm.variant === 'primary' ? '#confirm-ok' : '#confirm-cancel' })");
      confirm.innerHTML = '<button id="confirm-cancel">c</button><button id="confirm-ok">o</button>';
      const form = doc.createElement('div');
      form.id = 'form-modal';
      form.setAttribute('x-data', "dialogFocus({ open: () => $store.modal.active, target: 'input:not([readonly])' })");
      form.innerHTML = '<input id="readonly-input" readonly><input id="editable-input"><button>s</button>';
      wrap.append(trigger, palette, confirm, form);
      return wrap;
    },
  });
}

test('dialogFocus focuses targets, restores stacked focus, and drops stale open tasks', async () => {
  const { doc, sandbox, settle } = await mountDialogs();
  await settle();
  const trigger = doc.getElementById('trigger');
  trigger.focus();
  const palette = sandbox.Alpine.store('palette');
  const confirm = sandbox.Alpine.store('confirm');
  const modal = sandbox.Alpine.store('modal');

  palette.show();
  await settle();
  assert.equal(doc.activeElement, doc.getElementById('cmd-palette-input'));

  confirm.show('x');
  await settle();
  assert.equal(doc.activeElement, doc.getElementById('confirm-cancel'));
  confirm.cancel();
  await settle();
  assert.equal(doc.activeElement, doc.getElementById('cmd-palette-input'));
  palette.close();
  await settle();
  assert.equal(doc.activeElement, trigger);

  confirm.show('x', null, null, { variant: 'primary' });
  await settle();
  assert.equal(doc.activeElement, doc.getElementById('confirm-ok'));
  confirm.cancel();
  await settle();

  modal.show({ title: 'm', fields: [] });
  await settle();
  assert.equal(doc.activeElement, doc.getElementById('editable-input'));
  modal.close();
  await settle();
  assert.equal(doc.activeElement, trigger);

  palette.show();
  await Promise.resolve();
  palette.close();
  await settle();
  assert.equal(doc.activeElement, trigger);
});

test('confirm segments highlight the marked entity at its actual position', async () => {
  const { sandbox, settle } = await mountDialogs();
  await settle();
  const confirm = sandbox.Alpine.store('confirm');
  const msg = 'aa «a» bb';
  confirm.show(msg);
  const segments = JSON.parse(JSON.stringify(confirm.segments));
  const index = segments.findIndex((s) => s.em);
  assert.ok(index >= 0);
  assert.equal(segments.slice(0, index).map((s) => s.text).join(''), 'aa ');
  assert.equal(segments[index].text, 'a');
  assert.equal(segments.map((s) => s.text).join(''), 'aa a bb');
  confirm.cancel();
});

test('global shortcuts keep stacked overlays layered and block palette over modals', async () => {
  const { doc, sandbox, settle } = await mountDialogs();
  await settle();
  const palette = sandbox.Alpine.store('palette');
  const confirm = sandbox.Alpine.store('confirm');
  const modal = sandbox.Alpine.store('modal');

  keydown(doc.body, 'k', { metaKey: true });
  await settle();
  assert.equal(palette.open, true);

  confirm.show('x');
  await settle();
  keydown(doc.body, 'Escape');
  await settle();
  assert.equal(palette.open, false);
  assert.equal(confirm.active, true, 'first Escape closes only the top palette');
  keydown(doc.body, 'Escape');
  await settle();
  assert.equal(confirm.active, false);

  modal.show({ title: 'm', fields: [] });
  await settle();
  keydown(doc.body, 'k', { metaKey: true });
  await settle();
  assert.equal(palette.open, false, 'palette must not open over a modal');
  modal.close();

  confirm.show('x');
  await settle();
  keydown(doc.body, 'k', { metaKey: true });
  await settle();
  assert.equal(palette.open, false, 'palette must not open over a confirm dialog');
  confirm.cancel();
});

test('inline edit ignores enter/save while a save is pending and applies the result once', async () => {
  const gate = deferred();
  const { root, data, sandbox, requests, settle } = await mountDetailGuard({
    path: 'old.jpg',
    detail: detailFor('old.jpg'),
    put: async () => gate.promise,
  });
  const editorEl = root.querySelector('.wb-name span[x-data="inlineEdit"]');
  const editor = sandbox.Alpine.$data(editorEl);

  fire(root.querySelector('.wb-name .inline-edit-display'), 'click');
  await settle();
  const input = root.querySelector('.wb-name input.input-inline');
  input.value = 'new.jpg';
  fire(input, 'input');
  keydown(input, 'Enter');
  keydown(input, 'Enter');
  assert.equal(requests.put.length, 1);
  assert.equal(editor.saving, true);
  assert.equal(editor.editing, false);

  gate.resolve({ ok: true, msg: '' });
  await settle(8);
  assert.equal(requests.put.length, 1);
  assert.equal(data.detail.file.name, 'new.jpg');
  assert.equal(editor.value, 'new.jpg');
  assert.equal(editor.original, 'new.jpg');
  assert.equal(editor.saving, false);

  fire(root.querySelector('.wb-name .inline-edit-display'), 'click');
  await settle();
  assert.equal(editor.editing, true, 'editing is available again after the save settles');
});

test('inline edit rolls back to the original value when saving fails', async () => {
  const { root, data, sandbox, requests, settle } = await mountDetailGuard({
    path: 'old.jpg',
    detail: detailFor('old.jpg'),
    put: async () => { throw new Error('boom'); },
  });
  const editorEl = root.querySelector('.wb-name span[x-data="inlineEdit"]');
  const editor = sandbox.Alpine.$data(editorEl);

  fire(root.querySelector('.wb-name .inline-edit-display'), 'click');
  await settle();
  const input = root.querySelector('.wb-name input.input-inline');
  input.value = 'new.jpg';
  fire(input, 'input');
  keydown(input, 'Enter');
  await settle(8);

  assert.equal(requests.put.length, 1);
  assert.equal(editor.value, 'old.jpg');
  assert.equal(editor.original, 'old.jpg');
  assert.equal(editor.saving, false);
  assert.equal(data.detail.file.name, 'old.jpg');
  assert.equal(editor.display, 'old.jpg');
});
