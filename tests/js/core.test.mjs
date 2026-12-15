import assert from 'node:assert/strict';
import { readdirSync } from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { loadCore, loadPage, mapStore, mountAlpine } from './helpers.mjs';
function withFetch(status, envelope) {
  const toasts = [];
  const body = () => new Response(JSON.stringify(envelope), {
    status, headers: { 'Content-Type': 'application/json' },
  });
  const s = loadCore(['api.js', 'utils.js'], {
    fetch: async () => body(),
    Response,
    showToast: (m, t) => toasts.push([m, t]),
  });
  return { s, toasts };
}

test('enqueueAi: non-2xx failure envelope returns null and toasts server msg', async () => {
  const { s, toasts } = withFetch(400, { ok: false, msg: '目录不存在' });
  const d = await s.API.enqueueAi(new URLSearchParams([['paths', 'x.mp4']]));
  assert.equal(d, null);
  assert.deepEqual(toasts, [['目录不存在', 'error']]);
});

test('fileDetail assembles query from provided opts only', async () => {
  const urls = [];
  const s = loadCore(['api.js', 'utils.js'], {
    fetch: async (u) => { if (u !== '/api/ai/media/exts') urls.push(u); return new Response(JSON.stringify({ ok: true, detail: {} }), { status: 200, headers: { 'Content-Type': 'application/json' } }); },
    Response,
  });
  await s.API.fileDetail('sub/中 a.mp4', { groupId: 2, page: 3 });
  assert.equal(urls[0], '/api/files/detail/sub/%E4%B8%AD%20a.mp4?group_id=2&page=3');
  await s.API.fileDetail('x.mp4', {});
  assert.equal(urls[1], '/api/files/detail/x.mp4');
  await s.API.fileDetail('y.mp4', { page: 2 });
  assert.equal(urls[2], '/api/files/detail/y.mp4?page=2');
  // group_id=0 表示“服务端自选默认组”，不上线；后端把 0 当非法 ID 拒绝
  await s.API.fileDetail('z.mp4', { groupId: 0 });
  assert.equal(urls[3], '/api/files/detail/z.mp4');
});

test('enqueueAi: ok envelope passes through untouched (queued/skipped intact)', async () => {
  const env = { ok: true, msg: '已加入队列 1 个', queued: 1, skipped: [{ path: 'y.mp4', reason: '已识别' }] };
  const { s, toasts } = withFetch(200, env);
  const d = await s.API.enqueueAi(new URLSearchParams([['paths', 'x.mp4'], ['force', 'true']]));
  assert.deepEqual(d, env);
  assert.deepEqual(toasts, []);
});

test('loadAllTags fetches the whole list in one request', async () => {
  const urls = [];
  const s = loadCore(['api.js', 'utils.js'], {
    fetch: async (u) => {
      if (u !== '/api/ai/media/exts') urls.push(u);
      return new Response(JSON.stringify({
        ok: true,
        view: 'flat',
        items: [{ id: 1, name: '标签', path: '类型/标签', cid: 2 }],
        pagination: { page: 1, total: 1 },
      }), { status: 200, headers: { 'Content-Type': 'application/json' } });
    },
    Response,
  });

  const all = await s.API.loadAllTags();
  assert.equal(urls.length, 1);
  assert.equal(urls[0], '/api/tags?view=flat&all=1');
  assert.deepEqual(structuredClone(all), [{ name: '标签', path: '类型/标签', cat: '', cid: 2, id: 1 }]);
});

test('mutation methods fall back to a failure envelope on non-JSON responses', async () => {
  const s = loadCore(['api.js', 'utils.js'], {
    fetch: async () => new Response('Bad Gateway', { status: 502, headers: { 'Content-Type': 'text/plain' } }),
    Response,
  });
  const d = await s.API.post('/api/categories', { name: 'x' });
  assert.deepEqual(structuredClone(d), { ok: false, msg: 'HTTP 502' });
});

function configGroup(stored, cfg, opts = {}) {
  return mountAlpine(['core/components.js'], 'configGroup', {
    core: ['utils.js'],
    stubs: {
      localStorage: { getItem: () => stored, setItem: () => {} },
      location: { hash: opts.hash || '' },
    },
    args: [cfg],
    props: opts.domId ? { $el: { id: opts.domId } } : null,
    initialize: true,
  }).obj;
}

test('configGroup falls back to startCollapsed when nothing is stored', () => {
  assert.equal(configGroup(null, { id: 'home-scan', startCollapsed: true }).collapsed, true);
  assert.equal(configGroup(null, { id: 'home-scan' }).collapsed, false);
});

test('configGroup lets a stored choice win over startCollapsed', () => {
  assert.equal(configGroup('{"home-scan":false}', { id: 'home-scan', startCollapsed: true }).collapsed, false);
  assert.equal(configGroup('{"home-scan":true}', { id: 'home-scan', startCollapsed: false }).collapsed, true);
});

test('configGroup expands on a matching #hash without overwriting the stored choice', () => {
  const group = configGroup('{"home-scan":true}', { id: 'home-scan', startCollapsed: true },
    { hash: '#home-scan', domId: 'home-scan' });
  assert.equal(group.collapsed, false);
});

test('configGroup leaves other #hash targets collapsed', () => {
  const group = configGroup('{"home-scan":true}', { id: 'home-scan', startCollapsed: true },
    { hash: '#ai-sug-card', domId: 'home-scan' });
  assert.equal(group.collapsed, true);
});

// 锚点里写的是卡片的 DOM id（ai-enqueue-card、config-card-<id>），存储键用的是
// 另一个 id；按存储键判断会让跨页链接落在折叠条上。
test('configGroup matches the #hash against the element id, not the storage id', () => {
  const group = configGroup('{"ai-enqueue":true}', { id: 'ai-enqueue', startCollapsed: true },
    { hash: '#ai-enqueue-card', domId: 'ai-enqueue-card' });
  assert.equal(group.collapsed, false);
});

test('configGroup.expand opens the group and persists the choice', () => {
  const ls = mapStore({ tagfile_home_scan_collapsed: '{"home-scan":true}' });
  const group = mountAlpine(['core/components.js'], 'configGroup', {
    core: ['utils.js'],
    stubs: { localStorage: ls },
    args: [{ id: 'home-scan', key: 'tagfile_home_scan_collapsed', startCollapsed: true }],
    initialize: true,
  }).obj;
  assert.equal(group.collapsed, true);

  group.expand();

  assert.equal(group.collapsed, false);
  assert.deepEqual(ls.store, { tagfile_home_scan_collapsed: '{"home-scan":false}' });
});

test('configGroup clips only during the body height transition and unbinds on destroy', () => {
  const listeners = new Map();
  const body = {
    addEventListener: (evt, fn) => listeners.set(evt, fn),
    removeEventListener: (evt, fn) => {
      if (listeners.get(evt) === fn) listeners.delete(evt);
    },
  };
  const group = mountAlpine(['core/components.js'], 'configGroup', {
    core: ['utils.js'],
    args: [{ id: 'home-scan' }],
    props: {
      $el: { id: 'home-scan', querySelector: (sel) => (sel === '.config-group-body' ? body : null) },
    },
    initialize: true,
  }).obj;

  listeners.get('transitionrun')({ target: {}, propertyName: 'grid-template-rows' });
  listeners.get('transitionrun')({ target: body, propertyName: 'border-color' });
  assert.equal(group.clipBody, false);

  listeners.get('transitionrun')({ target: body, propertyName: 'grid-template-rows' });
  assert.equal(group.clipBody, true);
  listeners.get('transitionend')({ target: body, propertyName: 'border-color' });
  listeners.get('transitioncancel')({ target: body, propertyName: 'opacity' });
  assert.equal(group.clipBody, true);
  listeners.get('transitionend')({ target: body, propertyName: 'grid-template-rows' });
  assert.equal(group.clipBody, false);

  listeners.get('transitionrun')({ target: body, propertyName: 'grid-template-rows' });
  listeners.get('transitioncancel')({ target: body, propertyName: 'grid-template-rows' });
  assert.equal(group.clipBody, false);

  group.destroy();
  assert.equal(listeners.size, 0);
});

/* subscribeEvents：有 EventSource 走推送、没有才轮询兜底，unsubscribe 收口两条资源。
   沙箱注入假 EventSource（记录构造/监听/关闭）与假 interval 计时器。 */
function fakeES() {
  const instances = [];
  class ES {
    constructor(url) {
      this.url = url;
      this.listeners = {};
      this.closed = 0;
      instances.push(this);
    }
    addEventListener(name, fn) { this.listeners[name] = fn; }
    close() { this.closed++; }
  }
  return { ES, instances };
}

function timerStubs() {
  const state = { next: 1, registered: [], cleared: [] };
  return {
    state,
    setInterval: (fn, ms) => {
      const id = state.next++;
      state.registered.push({ id, fn, ms });
      return id;
    },
    clearInterval: (id) => { state.cleared.push(id); },
  };
}

test('uses EventSource and ignores interval when available', () => {
  const { ES, instances } = fakeES();
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: { EventSource: ES }, setInterval: t.setInterval, clearInterval: t.clearInterval });
  let events = 0;
  const unsub = s.subscribeEvents('/api/ai/events', { onEvent: () => { events++; }, onFallback: () => { throw new Error('must not poll'); }, interval: 5000 });
  assert.equal(instances.length, 1);
  assert.equal(instances[0].url, '/api/ai/events');
  instances[0].listeners.change({});
  assert.equal(events, 1);
  unsub();
  assert.equal(instances[0].closed, 1);
  assert.equal(t.state.registered.length, 0);
});

test('falls back to polling without EventSource', () => {
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: {}, setInterval: t.setInterval, clearInterval: t.clearInterval });
  let polls = 0;
  const unsub = s.subscribeEvents('/api/ai/events', { onEvent: () => {}, onFallback: () => { polls++; }, interval: 3000 });
  assert.equal(t.state.registered.length, 1);
  assert.equal(t.state.registered[0].ms, 3000);
  t.state.registered[0].fn();
  assert.equal(polls, 1);
  unsub();
  assert.deepEqual(t.state.cleared, [t.state.registered[0].id]);
});

test('unsubscribe is idempotent', () => {
  const { ES } = fakeES();
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: { EventSource: ES }, setInterval: t.setInterval, clearInterval: t.clearInterval });
  const unsub = s.subscribeEvents('/x', { onEvent: () => {}, onFallback: () => {}, interval: 1000 });
  unsub();
  unsub();
});

test('event object is passed through to onEvent', () => {
  const { ES, instances } = fakeES();
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: { EventSource: ES }, setInterval: t.setInterval, clearInterval: t.clearInterval });
  let got = null;
  s.subscribeEvents('/x', { onEvent: (e) => { got = e; }, onFallback: () => {}, interval: 1000 });
  const evt = { data: 'change' };
  instances[0].listeners.change(evt);
  assert.equal(got, evt);
});

test('opts.event overrides the listened event name; default stays change', () => {
  const { ES, instances } = fakeES();
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: { EventSource: ES }, setInterval: t.setInterval, clearInterval: t.clearInterval });
  let custom = 0;
  s.subscribeEvents('/x', { event: 'progress', onEvent: () => { custom++; }, onFallback: () => {}, interval: 1000 });
  assert.ok(instances[0].listeners.progress);
  assert.equal(instances[0].listeners.change, undefined);
  instances[0].listeners.progress({});
  assert.equal(custom, 1);
});

test('subscribers on the same url share one EventSource until the last leaves', () => {
  const { ES, instances } = fakeES();
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: { EventSource: ES }, setInterval: t.setInterval, clearInterval: t.clearInterval });
  let a = 0, b = 0;
  const unsubA = s.subscribeEvents('/api/ai/events', { onEvent: () => { a++; }, onFallback: () => {}, interval: 3000 });
  const unsubB = s.subscribeEvents('/api/ai/events', { onEvent: () => { b++; }, onFallback: () => {}, interval: 5000 });

  assert.equal(instances.length, 1, 'one page must not hold two SSE connections to the same stream');
  instances[0].listeners.change({});
  assert.equal(a, 1);
  assert.equal(b, 1);

  unsubA();
  assert.equal(instances[0].closed, 0, 'closing early would starve the remaining subscriber');
  unsubB();
  assert.equal(instances[0].closed, 1);
});

test('subscribers on the same url share one polling timer', () => {
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: {}, setInterval: t.setInterval, clearInterval: t.clearInterval });
  let a = 0, b = 0;
  const unsubA = s.subscribeEvents('/x', { onEvent: () => {}, onFallback: () => { a++; }, interval: 3000 });
  const unsubB = s.subscribeEvents('/x', { onEvent: () => {}, onFallback: () => { b++; }, interval: 3000 });

  assert.equal(t.state.registered.length, 1, 'one page must not poll the same stream twice');
  t.state.registered[0].fn();
  assert.equal(a, 1);
  assert.equal(b, 1);

  unsubA();
  assert.deepEqual(t.state.cleared, []);
  unsubB();
  assert.deepEqual(t.state.cleared, [t.state.registered[0].id]);
});

test('different event names on one url stay independent streams', () => {
  const { ES, instances } = fakeES();
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: { EventSource: ES }, setInterval: t.setInterval, clearInterval: t.clearInterval });
  s.subscribeEvents('/x', { event: 'progress', onEvent: () => {}, onFallback: () => {}, interval: 1000 });
  s.subscribeEvents('/x', { onEvent: () => {}, onFallback: () => {}, interval: 1000 });
  assert.equal(instances.length, 2);
});

test('fallback polling tracks the shortest active interval across subscribe and unsubscribe', () => {
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: {}, setInterval: t.setInterval, clearInterval: t.clearInterval });
  const unsubSlow = s.subscribeEvents('/api/ai/events', { onEvent: () => {}, onFallback: () => {}, interval: 15000 });
  assert.equal(t.state.registered.length, 1);
  assert.equal(t.state.registered[0].ms, 15000);

  const unsubFast = s.subscribeEvents('/api/ai/events', { onEvent: () => {}, onFallback: () => {}, interval: 3000 });
  assert.equal(t.state.registered.length, 2);
  assert.equal(t.state.registered[1].ms, 3000);
  assert.deepEqual(t.state.cleared, [t.state.registered[0].id]);

  unsubFast();
  assert.equal(t.state.registered.length, 3);
  assert.equal(t.state.registered[2].ms, 15000);
  assert.deepEqual(t.state.cleared, [t.state.registered[0].id, t.state.registered[1].id]);

  unsubSlow();
  assert.deepEqual(t.state.cleared, [
    t.state.registered[0].id,
    t.state.registered[1].id,
    t.state.registered[2].id,
  ]);
});

test('ai badges render only server-declared file statuses', async () => {
  const s = loadCore(['utils.js', 'ai.js'], {
    API: {
      get: async (url) => url === '/api/ai/schema'
        ? { ok: true, ai_statuses: ['running', 'failed', 'pending', 'approved'] }
        : { ok: true },
    },
  });
  assert.equal(s.aiBadgeText('pending'), '', 'schema 未加载前徽章不渲染');

  await s.ensureAiSchema();

  assert.equal(s.aiBadgeText('pending'), '待审');
  assert.equal(s.aiBadgeText('rejected'), '', 'rejected 不在服务端文件级枚举内，不得出徽章');
  assert.equal(s.aiBadgeText('queued'), '', 'queued 是任务态，不是文件态');
});

/* 页面目录条目按 scroll-margin-top 对齐区块，让开吸顶标题栏。 */
function sectionNav(ids) {
  const calls = { top: [], into: [] };
  const els = {};
  ids.forEach((id) => {
    els[id] = { id, scrollIntoView: (o) => calls.into.push([id, o.block, o.behavior]) };
  });
  const obj = mountAlpine(['core/components.js'], 'sectionNav', {
    core: ['scrollspy.js'],
    stubs: {
      document: {
        getElementById: (id) => els[id] || null,
        querySelector: (sel) => (sel === '.main'
          ? { scrollTo: (o) => calls.top.push([o.top, o.behavior]) }
          : null),
      },
    },
    props: { $el: { querySelectorAll: () => ids.map((id) => ({ getAttribute: () => id })) } },
    initialize: true,
  }).obj;
  return { obj, calls };
}

test('sectionNav returns the first entry to the page top', () => {
  const { obj, calls } = sectionNav(['home-overview', 'home-workflows']);
  obj.jump('home-overview');
  assert.deepEqual(calls.top, [[0, 'smooth']]);
  assert.deepEqual(calls.into, []);
});

test('sectionNav keeps scroll-margin alignment for the remaining entries', () => {
  const { obj, calls } = sectionNav(['home-overview', 'home-workflows']);
  obj.jump('home-workflows');
  assert.deepEqual(calls.top, []);
  assert.deepEqual(calls.into, [['home-workflows', 'start', 'smooth']]);
});

test('sectionNav automatically re-collects anchors inserted after init and cleans up observers', () => {
  const calls = { top: [], into: [] };
  const els = {};
  const anchors = [];
  const mos = [];
  const ios = [];
  const add = (id) => {
    els[id] = { id, scrollIntoView: (o) => calls.into.push([id, o.block]) };
    anchors.push({ getAttribute: () => id });
  };
  class FakeMutationObserver {
    constructor(cb) { this.cb = cb; this.disconnected = false; mos.push(this); }
    observe(target, opts) { this.target = target; this.opts = opts; }
    disconnect() { this.disconnected = true; }
  }
  class FakeIntersectionObserver {
    constructor(cb) { this.cb = cb; this.observed = []; this.disconnected = false; ios.push(this); }
    observe(el) { this.observed.push(el); }
    disconnect() { this.disconnected = true; }
  }
  const obj = mountAlpine(['core/components.js'], 'sectionNav', {
    core: ['scrollspy.js'],
    stubs: {
      MutationObserver: FakeMutationObserver,
      IntersectionObserver: FakeIntersectionObserver,
      document: {
        getElementById: (id) => els[id] || null,
        querySelector: (sel) => (sel === '.main'
          ? { scrollTo: (o) => calls.top.push([o.top, o.behavior]) }
          : null),
      },
    },
    props: { $el: { querySelectorAll: () => anchors } },
    initialize: true,
  }).obj;

  assert.equal(mos.length, 1);
  assert.equal(ios.length, 0);

  add('card-a');
  add('card-b');
  mos[0].cb();
  assert.equal(ios.length, 1);
  assert.deepEqual(ios[0].observed.map((el) => el.id), ['card-a', 'card-b']);

  obj.jump('card-a');
  assert.deepEqual(calls.top, [[0, 'smooth']]);
  obj.jump('card-b');
  assert.deepEqual(calls.into, [['card-b', 'start']]);

  mos[0].cb();
  assert.equal(ios.length, 1);
  assert.equal(ios[0].disconnected, false);

  add('card-c');
  mos[0].cb();
  assert.equal(ios.length, 2);
  assert.equal(ios[0].disconnected, true);
  assert.deepEqual(ios[1].observed.map((el) => el.id), ['card-a', 'card-b', 'card-c']);

  obj.destroy();
  assert.equal(mos[0].disconnected, true);
  assert.equal(ios[1].disconnected, true);
});

test('fileThumbHtml uses the thumbnail endpoint with async lazy decoding for indexed images only', () => {
  const s = loadCore(['utils.js']);
  s.setMediaExts(['jpg', 'png', 'webp'], ['mp4']);

  const imgHtml = s.fileThumbHtml(42, 'photo.jpg', 'file-thumb-sm');
  assert.match(imgHtml, /src="\/api\/files\/thumb\/42"/);
  assert.match(imgHtml, /loading="lazy"/);
  assert.match(imgHtml, /decoding="async"/);

  const mimeHtml = s.fileThumbHtml(7, 'image/png', '');
  assert.match(mimeHtml, /src="\/api\/files\/thumb\/7"/);

  assert.doesNotMatch(s.fileThumbHtml(0, 'photo.jpg', ''), /<img\b/);
  assert.doesNotMatch(s.fileThumbHtml(9, 'clip.mp4', ''), /<img\b/);
  assert.doesNotMatch(s.fileThumbHtml(10, 'notes.txt', ''), /<img\b/);
});

// base.html renders page scripts inside {{template "content"}} before loading core/*.js,
// so page scripts must evaluate top-level statements without referencing core globals.
test('all page scripts evaluate top-level code before core scripts load', () => {
  const pagesRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../cmd/webui/static/js/pages');
  const scripts = [];
  (function walk(dir, rel) {
    for (const ent of readdirSync(dir, { withFileTypes: true })) {
      const nextRel = rel ? `${rel}/${ent.name}` : ent.name;
      if (ent.isDirectory()) walk(path.join(dir, ent.name), nextRel);
      else if (ent.name.endsWith('.js')) scripts.push(nextRel);
    }
  })(pagesRoot, '');

  assert.ok(scripts.length > 0);
  for (const script of scripts) {
    assert.doesNotThrow(() => {
      loadPage([script], {
        window: {},
        document: { addEventListener: () => {} },
      });
    }, `${script} must not call core globals at top level`);
  }
});
