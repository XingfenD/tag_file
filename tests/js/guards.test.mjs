import assert from 'node:assert/strict';
import test from 'node:test';
import { loadCore, mapStore, mountAlpine } from './helpers.mjs';

function deferred() {
  let resolve, reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

function loadDetailPage(extra = {}) {
  return mountAlpine('pages/file/detail.js', 'fileDetailPage', {
    core: ['utils.js', 'ai.js', 'paged.js'],
    stubs: {
      window: { location: { pathname: '/files/detail/x' }, addEventListener: () => {} },
      localStorage: mapStore(),
      ...extra,
    },
  }).obj;
}

function loadTagPage(extra = {}) {
  return mountAlpine('pages/tag/main.js', 'tagPage', {
    core: ['utils.js', 'paged.js'],
    stubs: extra,
  }).obj;
}

function loadReviewPage(extra = {}) {
  return mountAlpine('pages/review/main.js', 'reviewPage', {
    core: ['utils.js', 'ai.js', 'paged.js'],
    stubs: extra,
  }).obj;
}

function loadInlineEdit(onSave) {
  const input = { value: 'new', focus: () => {}, select: () => {} };
  return mountAlpine('core/components.js', 'inlineEdit', {
    core: ['utils.js'],
    args: [{ value: () => 'old', onSave }],
    props: { $nextTick: (fn) => fn(), $refs: { input } },
    initialize: true,
  }).obj;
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
  let posts = 0;
  const obj = loadDetailPage({
    API: { post: async () => { posts++; return gate.promise; } },
  });
  obj.detail = { file: { path: 'a.jpg', tag_done: false } };
  obj.mirrorFileField = (f, key, val) => { f[key] = val; };

  const first = obj.toggleTagDone();
  obj.onKeydown({ key: 'Enter', ctrlKey: true, target: { tagName: 'BODY' }, preventDefault: () => {} });
  assert.equal(posts, 1);
  assert.equal(obj.tagDoneBusy, true);

  gate.resolve({ ok: true, msg: '' });
  await first;
  assert.equal(obj.detail.file.tag_done, true);
  assert.equal(obj.tagDoneBusy, false);
});

test('adding tags from the form and recent chips share one in-flight guard', async () => {
  const gate = deferred();
  const posts = [];
  const obj = loadDetailPage({
    API: { post: async (url, body) => { posts.push({ url, body }); return gate.promise; } },
  });
  obj.filePath = 'a.jpg';
  obj.addTagSelectedId = 9;
  obj.addTagSelectedName = 't9';
  obj.addTagValue = '';
  obj.reloadGroupsAndTags = () => {};

  const first = obj.submitAddTag();
  const second = obj.quickAddRecent({ id: 7, name: 't7' });
  assert.equal(posts.length, 1);
  assert.equal(obj.tagAdding, true);

  gate.resolve({ ok: true, msg: '' });
  await Promise.all([first, second]);
  assert.equal(obj.tagAdding, false);
  assert.equal(obj.addTagSelectedId, 0);
});

/* ── Tag page guards ── */

test('tag creation ignores a second submit while the first is pending', async () => {
  const gate = deferred();
  let posts = 0;
  const obj = loadTagPage({
    API: { post: async () => { posts++; return gate.promise; } },
  });
  obj.addCategoryID = '1';
  obj.addName = 'new';
  obj.refresh = () => {};

  const first = obj.submitAddTag();
  const second = obj.submitAddTag();
  assert.equal(posts, 1);
  assert.equal(obj.tagAdding, true);

  gate.resolve({ ok: true, msg: '标签已添加' });
  await Promise.all([first, second]);
  assert.equal(obj.tagAdding, false);
});

test('tag drag move ignores a second move while the first is pending', async () => {
  const gate = deferred();
  let puts = 0;
  const obj = loadTagPage({
    API: { put: async () => { puts++; return gate.promise; } },
  });
  obj.refresh = () => {};

  const first = obj.doDragMove(1, 't1', 'parent');
  const second = obj.doDragMove(1, 't1', 'other');
  assert.equal(puts, 1);
  assert.equal(obj.dragMoving, true);

  gate.resolve({ ok: true, msg: '标签已移动' });
  await Promise.all([first, second]);
  assert.equal(obj.dragMoving, false);
});

/* ── Review page task actions ── */

test('retry and refine are guarded per task', async () => {
  const gate = deferred();
  const calls = [];
  const obj = loadReviewPage({
    API: {
      post: async (url, body) => {
        calls.push({ url, id: body.task_id });
        return gate.promise;
      },
    },
  });
  obj.refresh = () => {};

  const first = obj.retryTask(5);
  const dup = obj.retryTask(5);
  const overlap = obj.refineTask(5);
  const other = obj.retryTask(6);
  assert.deepEqual(calls.map((c) => c.id), [5, 6]);
  assert.equal(obj.taskBusy[5], true);
  assert.equal(obj.taskBusy[6], true);

  gate.resolve({ ok: true, msg: '' });
  await Promise.all([first, dup, overlap, other]);
  assert.equal(obj.taskBusy[5], false);
  assert.equal(obj.taskBusy[6], false);
});

/* ── Shared modal / inline edit ── */

test('modal save ignores repeated Enter calls while saving', async () => {
  const gate = deferred();
  let saves = 0;
  const { stores } = mountAlpine(['core/stores.js'], null, {
    core: ['utils.js'],
    stubs: { window: {}, Alpine: { nextTick: () => {} } },
  });
  const modal = stores.modal;
  modal.show({
    title: 't',
    fields: [{ name: 'x', value: 'v' }],
    onSave: async () => { saves++; return gate.promise; },
  });

  const first = modal.save();
  const second = modal.save();
  assert.equal(saves, 1);
  assert.equal(modal.loading, true);

  gate.resolve();
  await Promise.all([first, second]);
  assert.equal(modal.loading, false);
  assert.equal(modal.active, false);
});

test('inline edit ignores enter/save while a save is pending and applies the result once', async () => {
  const gate = deferred();
  let saves = 0;
  const obj = loadInlineEdit(async () => { saves++; return gate.promise; });
  obj.enter();
  const first = obj.save();
  obj.enter();
  obj.save();
  assert.equal(saves, 1);
  assert.equal(obj.editing, false);

  gate.resolve();
  await first;
  assert.equal(obj.value, 'new');
  assert.equal(obj.original, 'new');
  assert.equal(obj.saving, false);

  obj.enter();
  assert.equal(obj.editing, true, 'editing is available again after the save settles');
});

test('inline edit rolls back to the original value when saving fails', async () => {
  const gate = deferred();
  const obj = loadInlineEdit(async () => gate.promise);
  obj.enter();
  const first = obj.save();
  gate.reject(new Error('boom'));
  await first;
  assert.equal(obj.value, 'old');
  assert.equal(obj.original, 'old');
  assert.equal(obj.saving, false);
});
