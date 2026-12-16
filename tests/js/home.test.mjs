import assert from 'node:assert/strict';
import test from 'node:test';
import { mountAlpine } from './helpers.mjs';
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
function loadHomePage(stats, opts = {}) {
  const calls = [];
  const intervals = createIntervals();
  const { obj, sandbox } = mountAlpine('pages/home/main.js', 'homePage', {
    core: ['utils.js'],
    stubs: {
      API: {
        get: async (url) => {
          calls.push(url);
          if (url === '/api/stats') return { ok: true, stats };
          return { ok: false };
        },
        post: opts.post || (async () => ({ ok: true })),
        onError: () => {},
      },
      subscribeEvents: opts.subscribeEvents || (() => () => {}),
      setInterval: intervals.setInterval,
      clearInterval: intervals.clearInterval,
    },
  });
  return { obj, calls, sandbox, flushIntervals: intervals.flush };
}

// 首页只发一次聚合请求即可填充全部控制台统计数。
test('home reads one stats request and renders every console number', async () => {
  const { obj, calls } = loadHomePage({
    files: 8, done_files: 2, categories: 3, tags: 12, configs: 5,
    pending_suggestions: 4, running_tasks: 1,
  });
  await obj.init();

  assert.equal(obj.loading, false);
  assert.deepEqual(calls, ['/api/stats']);
  assert.equal(obj.files, 8);
  assert.equal(obj.done, 2);
  assert.equal(obj.pending, 4);
  assert.equal(obj.running, 1);
  assert.equal(obj.categories, 3);
  assert.equal(obj.tags, 12);
  assert.equal(obj.configs, 5);
  assert.equal(obj.completionPct(), 25);
});

test('a successful scan refreshes the stats', async () => {
  const { obj, calls } = loadHomePage({ files: 1 }, {
    post: async () => ({ ok: true, msg: '扫描完成' }),
  });
  await obj.submitScan();
  assert.deepEqual(calls, ['/api/stats']);
});

test('a failed scan leaves the console numbers alone', async () => {
  const { obj, calls } = loadHomePage({ files: 1 }, {
    post: async () => ({ ok: false, msg: '扫描失败' }),
  });
  await obj.submitScan();
  assert.deepEqual(calls, []);
});

test('completion is 0 on an empty library and never exceeds 100', () => {
  const { obj } = loadHomePage({});
  assert.equal(obj.completionPct(), 0);
  obj.files = 2;
  obj.done = 5;
  assert.equal(obj.completionPct(), 100);
});

// 「扫描目录」入口：先让折叠卡展开，再滚过去；只有一条折叠条时用户还得再点一次。
test('the scan shortcut expands the scan card before scrolling to it', () => {
  const { obj, sandbox } = loadHomePage({});
  const scrolled = [];
  const dispatched = [];
  sandbox.document.getElementById = (id) => (id === 'home-scan'
    ? { scrollIntoView: (opts) => scrolled.push(opts) }
    : null);
  obj.$dispatch = (name, detail) => dispatched.push([name, detail]);

  obj.openScan();

  assert.deepEqual(dispatched, [['expand-section', 'home-scan']]);
  assert.deepEqual(structuredClone(scrolled), [{ behavior: 'smooth', block: 'start' }]);
});

// 首帧直出，之后的 AI 推送刷新走 count-up 到目标值。
test('home subscribes to AI events and animates stats on push', async () => {
  let stats = { files: 8, done_files: 2, categories: 3, tags: 12, configs: 5 };
  const calls = [];
  const intervals = createIntervals();
  let push = null;
  const { obj } = mountAlpine('pages/home/main.js', 'homePage', {
    core: ['utils.js'],
    stubs: {
      API: { get: async (url) => { calls.push(url); return { ok: true, stats }; }, onError: () => {} },
      subscribeEvents: (url, opts) => { push = opts.onEvent; return () => {}; },
      setInterval: intervals.setInterval,
      clearInterval: intervals.clearInterval,
    },
  });
  await obj.init();
  assert.equal(calls.length, 1);
  assert.equal(typeof push, 'function', 'push handler captured');

  stats = { files: 10, done_files: 4, categories: 3, tags: 12, configs: 5 };
  await push();
  intervals.flush();
  assert.equal(calls.length, 2);
  assert.equal(obj.files, 10);
  assert.equal(obj.done, 4);
});

test('home keeps the last known stats when a refresh fails and resets error on recovery', async () => {  let ok = false;
  const { obj } = mountAlpine('pages/home/main.js', 'homePage', {
    core: ['utils.js'],
    stubs: {
      API: {
        get: async () => (ok ? { ok: true, stats: { files: 3 } } : { ok: false, msg: '统计不可用' }),
      },
    },
  });
  assert.equal(obj.loading, true);

  await obj.refreshStats();
  assert.equal(obj.loading, false);
  assert.equal(obj.files, '-');
  assert.ok(obj.error);

  ok = true;
  await obj.refreshStats();
  assert.equal(obj.loading, false);
  assert.equal(obj.files, 3);
  assert.equal(obj.error, '');
});
