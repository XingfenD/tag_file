import assert from 'node:assert/strict';
import test from 'node:test';
import { fire, mountPage } from './helpers.mjs';

function createIntervals() {
  let nextId = 1;
  const timers = new Map();
  return {
    setInterval: (fn) => { const id = nextId++; timers.set(id, fn); return id; },
    clearInterval: (id) => { timers.delete(id); },
    flush: () => {
      let guard = 0;
      while (timers.size) {
        if (++guard > 1000) throw new Error('intervals did not settle');
        for (const [id, fn] of [...timers]) {
          if (timers.has(id)) fn();
        }
      }
    },
  };
}

function mountHome(stats, opts = {}) {
  const calls = [];
  const intervals = createIntervals();
  const mounted = mountPage('pages/home/main.js', {
    core: ['utils.js', 'components.js', 'scrollspy.js', ...(opts.core || [])],
    fixture: 'home',
    xData: 'homePage()',
    stubs: {
      API: {
        get: async (url) => {
          calls.push(url);
          if (url === '/api/meta') return { ok: true, meta: { core_version: '1', webui_version: '1' } };
          if (url !== '/api/stats') return { ok: false };
          const s = typeof stats === 'function' ? stats() : stats;
          return s ? { ok: true, stats: s } : { ok: false, msg: '统计不可用' };
        },
        post: opts.post || (async () => ({ ok: true })),
        upload: async () => ({ ok: true }),
        onError: () => {},
      },
      subscribeEvents: opts.subscribeEvents || (() => () => {}),
      setInterval: intervals.setInterval,
      clearInterval: intervals.clearInterval,
    },
  });
  return mounted.then(async (m) => {
    await m.settle(5);
    return { ...m, calls, flushIntervals: intervals.flush };
  });
}

test('home reads one stats request and renders every console number', async () => {
  const { data, calls } = await mountHome({
    files: 8, done_files: 2, categories: 3, tags: 12, configs: 5,
    pending_suggestions: 4, running_tasks: 1,
  });

  assert.deepEqual(calls, ['/api/stats']);
  assert.equal(data.loading, false);
  assert.equal(data.files, 8);
  assert.equal(data.done, 2);
  assert.equal(data.pending, 4);
  assert.equal(data.running, 1);
  assert.equal(data.categories, 3);
  assert.equal(data.tags, 12);
  assert.equal(data.configs, 5);
  assert.equal(data.completionPct, 25);
});

test('a successful scan refreshes the stats', async () => {
  const { root, calls, settle } = await mountHome({ files: 1 }, {
    post: async () => ({ ok: true, msg: '扫描完成' }),
  });
  const before = calls.length;

  fire(root.querySelector('#home-scan-scan-form'), 'submit');
  await settle(5);

  assert.equal(calls.length, before + 1);
  assert.equal(calls[calls.length - 1], '/api/stats');
});

test('a failed scan leaves the console numbers alone', async () => {
  const { root, calls, settle } = await mountHome({ files: 1 }, {
    post: async () => ({ ok: false, msg: '扫描失败' }),
  });
  const before = calls.length;

  fire(root.querySelector('#home-scan-scan-form'), 'submit');
  await settle(5);

  assert.equal(calls.length, before);
});

test('completion is 0 on an empty library and never exceeds 100', async () => {
  const { data } = await mountHome({});
  assert.equal(data.completionPct, 0);

  data.files = 2;
  data.done = 5;
  assert.equal(data.completionPct, 100);
});

test('the scan shortcut expands the scan card before scrolling to it', async () => {
  const { root, sandbox, settle } = await mountHome({});
  const card = root.querySelector('#home-scan');
  const body = card.querySelector('.config-group-body');
  const scrolled = [];
  card.scrollIntoView = (opts) => scrolled.push(opts);
  const expanded = [];
  sandbox.addEventListener('expand-section', (e) => expanded.push(e.detail));

  assert.equal(body.classList.contains('is-collapsed'), true);
  fire(root.querySelector('.workflow-grid a[href="#home-scan"]'), 'click');
  await settle();

  assert.deepEqual(expanded, ['home-scan']);
  assert.equal(body.classList.contains('is-collapsed'), false);
  assert.deepEqual(structuredClone(scrolled), [{ behavior: 'smooth', block: 'start' }]);
});

test('home subscribes to AI events and animates stats on push', async () => {
  let stats = { files: 8, done_files: 2, categories: 3, tags: 12, configs: 5 };
  let push = null;
  const { data, calls, flushIntervals } = await mountHome(() => stats, {
    subscribeEvents: (url, opts) => { push = opts.onEvent; return () => {}; },
  });
  assert.equal(calls.length, 1);
  assert.equal(typeof push, 'function', 'push handler captured');

  stats = { files: 10, done_files: 4, categories: 3, tags: 12, configs: 5 };
  await push();
  flushIntervals();

  assert.equal(calls.length, 2);
  assert.equal(data.files, 10);
  assert.equal(data.done, 4);
});

test('home keeps the last known stats when a refresh fails and resets error on recovery', async () => {
  let ok = false;
  const { data, settle } = await mountHome(() => (ok ? { files: 3 } : null));
  assert.equal(data.loading, false);
  assert.equal(data.files, '-');
  assert.ok(data.error);

  ok = true;
  await data.refreshStats();
  await settle();

  assert.equal(data.files, 3);
  assert.equal(data.error, '');
});

test('home and nav share one stats request on load and per SSE event', async () => {
  let stats = { files: 1, pending_suggestions: 2, running_tasks: 1 };
  const subs = [];
  const { data, sandbox, calls, settle, flushIntervals } = await mountHome(() => stats, {
    core: ['routes.js', 'nav.js'],
    subscribeEvents: (url, opts) => { subs.push(opts); return () => {}; },
  });
  const statsCalls = () => calls.filter((url) => url === '/api/stats').length;
  assert.equal(statsCalls(), 1);

  stats = { files: 2, pending_suggestions: 0, running_tasks: 0 };
  subs.forEach((s) => s.onEvent());
  await settle(5);
  flushIntervals();

  assert.equal(statsCalls(), 2);
  assert.equal(sandbox.Alpine.store('nav').pending, 0);
  assert.equal(data.pending, 0);
});
