import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

function loadHomePage(stats, opts = {}) {
  const listeners = {};
  const calls = [];
  const sandbox = loadCore(['utils.js'], {
    document: { addEventListener: (evt, fn) => { listeners[evt] = fn; } },
    API: {
      get: async (url) => {
        calls.push(url);
        if (url === '/api/stats') return { ok: true, stats };
        return { ok: false };
      },
      post: opts.post || (async () => ({ ok: true })),
      onError: () => {},
    },
  });
  let factory = null;
  sandbox.Alpine = { data: (name, fn) => { if (name === 'homePage') factory = fn; } };
  vm.runInContext(
    readFileSync(path.join(ROOT, 'cmd/webui/static/js/pages/home/main.js'), 'utf8'),
    sandbox,
    { filename: 'home/main.js' },
  );
  listeners['alpine:init']();
  return { obj: factory.call(Object.create(null)), calls };
}

// 首页只发一次聚合请求；旧实现拉整棵文件树再在前端递归计数。
test('home reads one stats request and renders every console number', async () => {
  const { obj, calls } = loadHomePage({
    files: 8, done_files: 2, categories: 3, tags: 12, configs: 5,
    pending_suggestions: 4, running_tasks: 1,
  });
  await obj.init();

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
