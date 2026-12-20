import assert from 'node:assert/strict';
import { readdirSync } from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { fire, loadCore, loadPage, mountPage } from './helpers.mjs';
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
    fetch: async (u) => { urls.push(u); return new Response(JSON.stringify({ ok: true, detail: {} }), { status: 200, headers: { 'Content-Type': 'application/json' } }); },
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
      urls.push(u);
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

test('loadAllTagsSafe keeps failures distinct from an empty tag list', async () => {
  const responses = [
    { status: 400, body: { ok: false, msg: '查询失败' } },
    { status: 200, body: { ok: true, view: 'flat', items: [], pagination: {} } },
    new Error('network down'),
  ];
  const s = loadCore(['api.js', 'utils.js'], {
    fetch: async () => {
      const next = responses.shift();
      if (next instanceof Error) throw next;
      return new Response(JSON.stringify(next.body), { status: next.status, headers: { 'Content-Type': 'application/json' } });
    },
    Response,
  });

  assert.equal(await s.API.loadAllTagsSafe(), s.API.NET, 'business failure maps to the sentinel');
  const empty = await s.API.loadAllTagsSafe();
  assert.deepEqual(structuredClone(empty), [], 'an empty success stays an empty list');
  assert.notEqual(empty, s.API.NET);
  assert.equal(await s.API.loadAllTagsSafe(), s.API.NET, 'network failure maps to the sentinel');
});

test('mutation methods fall back to a failure envelope on non-JSON responses', async () => {
  const s = loadCore(['api.js', 'utils.js'], {
    fetch: async () => new Response('Bad Gateway', { status: 502, headers: { 'Content-Type': 'text/plain' } }),
    Response,
  });
  const d = await s.API.post('/api/categories', { name: 'x' });
  assert.deepEqual(structuredClone(d), { ok: false, msg: 'HTTP 502' });
});

async function mountHomeAt({ url, storage = {}, stubs = {} } = {}) {
  const mounted = await mountPage('pages/home/main.js', {
    core: ['utils.js', 'components.js', 'scrollspy.js'],
    fixture: 'home',
    xData: 'homePage()',
    url,
    beforeScripts: (sandbox) => {
      for (const [key, value] of Object.entries(storage)) sandbox.localStorage.setItem(key, value);
    },
    stubs: {
      API: {
        get: async (req) => (req === '/api/stats' ? { ok: true, stats: {} } : { ok: false }),
        post: async () => ({ ok: true }),
        upload: async () => ({ ok: true }),
        onError: () => {},
      },
      subscribeEvents: () => () => {},
      ...stubs,
    },
  });
  await mounted.settle(5);
  return mounted;
}

async function mountConfigFixture({ url, storage = {} } = {}) {
  const mounted = await mountPage('pages/config/main.js', {
    core: ['utils.js', 'components.js', 'scrollspy.js'],
    fixture: 'config',
    xData: 'configPage()',
    url,
    beforeScripts: (sandbox) => {
      for (const [key, value] of Object.entries(storage)) sandbox.localStorage.setItem(key, value);
    },
    stubs: {
      API: {
        get: async (req) => (req === '/api/config/schema'
          ? { ok: true, blocks: [{ id: 'demo', title: 'Demo', order: 1, input_boxes: [] }] }
          : { ok: false }),
        post: async () => ({ ok: true }),
        onError: () => {},
      },
    },
  });
  await mounted.settle(5);
  return mounted;
}

function configGroupData(mounted, selector) {
  return mounted.sandbox.Alpine.$data(mounted.doc.querySelector(selector));
}

test('configGroup falls back to startCollapsed when nothing is stored', async () => {
  const config = await mountConfigFixture();
  assert.equal(configGroupData(config, '#config-card-demo').collapsed, false);
  const home = await mountHomeAt();
  assert.equal(configGroupData(home, '#home-scan').collapsed, true);
});

test('configGroup lets a stored choice win over startCollapsed', async () => {
  const home = await mountHomeAt({
    storage: { tagfile_home_scan_collapsed: '{"home-scan":false}' },
  });
  assert.equal(configGroupData(home, '#home-scan').collapsed, false);

  const config = await mountConfigFixture({
    storage: { tagfile_config_collapsed: '{"demo":true}' },
  });
  assert.equal(configGroupData(config, '#config-card-demo').collapsed, true);
});

test('configGroup expands on a matching #hash without overwriting the stored choice', async () => {
  const home = await mountHomeAt({
    url: 'http://localhost/#home-scan',
    storage: { tagfile_home_scan_collapsed: '{"home-scan":true}' },
  });
  assert.equal(configGroupData(home, '#home-scan').collapsed, false);
  assert.equal(home.sandbox.localStorage.getItem('tagfile_home_scan_collapsed'), '{"home-scan":true}');
});

test('configGroup leaves other #hash targets collapsed', async () => {
  const home = await mountHomeAt({
    url: 'http://localhost/#ai-sug-card',
    storage: { tagfile_home_scan_collapsed: '{"home-scan":true}' },
  });
  assert.equal(configGroupData(home, '#home-scan').collapsed, true);
});

test('configGroup matches the #hash against the element id, not the storage id', async () => {
  const mounted = await mountPage(['core/components.js'], {
    core: ['utils.js'],
    xData: "configGroup({ id: 'ai-enqueue', startCollapsed: true })",
    url: 'http://localhost/#ai-enqueue-card',
    beforeScripts: (sandbox) => {
      sandbox.localStorage.setItem('tagfile_config_collapsed', '{"ai-enqueue":true}');
    },
    build: (doc) => {
      const el = doc.createElement('div');
      el.id = 'ai-enqueue-card';
      return el;
    },
  });
  await mounted.settle(5);
  assert.equal(mounted.data.collapsed, false);
});

test('config page expands the card targeted by its prefixed hash anchor', async () => {
  const config = await mountConfigFixture({
    url: 'http://localhost/#config-card-demo',
    storage: { tagfile_config_collapsed: '{"demo":true}' },
  });
  assert.equal(configGroupData(config, '#config-card-demo').collapsed, false);
});

test('configGroup.expand opens the group and persists the choice', async () => {
  const home = await mountHomeAt({
    storage: { tagfile_home_scan_collapsed: '{"home-scan":true}' },
  });
  const group = configGroupData(home, '#home-scan');
  assert.equal(group.collapsed, true);

  home.sandbox.dispatchEvent(new home.sandbox.CustomEvent('expand-section', { detail: 'home-scan' }));
  await home.settle();

  assert.equal(group.collapsed, false);
  assert.equal(home.sandbox.localStorage.getItem('tagfile_home_scan_collapsed'), '{"home-scan":false}');
});

/* subscribeEvents：有 EventSource 走推送、没有才轮询兜底，unsubscribe 收口两条资源。
   沙箱注入假 EventSource（记录构造/监听/关闭）与假 interval 计时器。 */
function fakeES() {
  const instances = [];
  class ES {
    constructor(url) {
      this.url = url;
      this.listeners = {};
      this.onerror = null;
      this.closed = 0;
      instances.push(this);
    }
    addEventListener(name, fn) { (this.listeners[name] = this.listeners[name] || []).push(fn); }
    emit(name, evt) {
      (this.listeners[name] || []).forEach((fn) => fn(evt));
      if (name === 'error' && typeof this.onerror === 'function') this.onerror(evt);
    }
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
  instances[0].emit('change', {});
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

test('EventSource errors close the stream and fall back to polling', () => {
  const { ES, instances } = fakeES();
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: { EventSource: ES }, setInterval: t.setInterval, clearInterval: t.clearInterval });
  let polls = 0;
  const unsub = s.subscribeEvents('/api/ai/events', { onEvent: () => {}, onFallback: () => { polls++; }, interval: 3000 });
  assert.equal(t.state.registered.length, 0);
  instances[0].emit('error', {});
  assert.equal(instances[0].closed, 1);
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
  instances[0].emit('change', evt);
  assert.equal(got, evt);
});

test('opts.event overrides the listened event name; default stays change', () => {
  const { ES, instances } = fakeES();
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: { EventSource: ES }, setInterval: t.setInterval, clearInterval: t.clearInterval });
  let custom = 0;
  s.subscribeEvents('/x', { event: 'progress', onEvent: () => { custom++; }, onFallback: () => {}, interval: 1000 });
  instances[0].emit('progress', {});
  assert.equal(custom, 1);
  instances[0].emit('change', {});
  assert.equal(custom, 1, 'default change listener is not registered when event is overridden');
});

test('subscribers on the same url share one EventSource until the last leaves', () => {
  const { ES, instances } = fakeES();
  const t = timerStubs();
  const s = loadCore(['events.js'], { window: { EventSource: ES }, setInterval: t.setInterval, clearInterval: t.clearInterval });
  let a = 0, b = 0;
  const unsubA = s.subscribeEvents('/api/ai/events', { onEvent: () => { a++; }, onFallback: () => {}, interval: 3000 });
  const unsubB = s.subscribeEvents('/api/ai/events', { onEvent: () => { b++; }, onFallback: () => {}, interval: 5000 });

  assert.equal(instances.length, 1, 'one page must not hold two SSE connections to the same stream');
  instances[0].emit('change', {});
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

  assert.equal(s.aiBadgeText('rejected'), '', 'rejected 不在服务端文件级枚举内，不得出徽章');
  assert.equal(s.aiBadgeText('queued'), '', 'queued 是任务态，不是文件态');
});

test('ensureAiSchema retries after a failed fetch instead of caching the failure', async () => {
  let calls = 0;
  const s = loadCore(['utils.js', 'ai.js'], {
    API: {
      get: async () => {
        calls++;
        return calls === 1 ? { ok: false, msg: 'offline' } : { ok: true, ai_statuses: ['pending'] };
      },
    },
  });
  assert.equal(await s.ensureAiSchema(), null);
  const second = await s.ensureAiSchema();
  assert.equal(second.ok, true);
  assert.equal(calls, 2);
  assert.notEqual(s.aiBadgeText('pending'), '');
});

test('formatSize handles empty, negative and non-numeric sizes', () => {
  const s = loadCore(['utils.js']);
  assert.equal(s.formatSize(0), '0 B');
  assert.equal(s.formatSize(1536), '1.5 KB');
  const invalid = s.formatSize(null);
  assert.equal(typeof invalid, 'string');
  assert.ok(invalid.length > 0);
  assert.notEqual(invalid, s.formatSize(0), 'invalid size must not look like zero bytes');
  for (const bad of [undefined, '', -1, NaN, Infinity, 'nope']) {
    assert.equal(s.formatSize(bad), invalid, `fallback for ${String(bad)}`);
  }
});

test('sectionNav returns the first entry to the page top', async () => {
  const { root, doc } = await mountHomeAt();
  const calls = { top: [], into: [] };
  doc.querySelector('.main').scrollTo = (o) => calls.top.push([o.top, o.behavior]);
  root.querySelector('#home-overview').scrollIntoView = (o) => calls.into.push(['home-overview', o.block, o.behavior]);

  fire(root.querySelector('aside.section-nav a[data-target="home-overview"]'), 'click');

  assert.deepEqual(calls.top, [[0, 'smooth']]);
  assert.deepEqual(calls.into, []);
});

test('sectionNav keeps scroll-margin alignment for the remaining entries', async () => {
  const { root, doc } = await mountHomeAt();
  const calls = { top: [], into: [] };
  doc.querySelector('.main').scrollTo = (o) => calls.top.push([o.top, o.behavior]);
  root.querySelector('#home-workflows').scrollIntoView = (o) => calls.into.push(['home-workflows', o.block, o.behavior]);

  fire(root.querySelector('aside.section-nav a[data-target="home-workflows"]'), 'click');

  assert.deepEqual(calls.top, []);
  assert.deepEqual(calls.into, [['home-workflows', 'start', 'smooth']]);
});

test('sectionNav automatically re-collects anchors inserted after init and cleans up observers', async () => {
  const calls = { top: [], into: [] };
  const ios = [];
  class FakeIntersectionObserver {
    constructor(cb) { this.cb = cb; this.observed = []; this.disconnected = false; ios.push(this); }
    observe(el) { this.observed.push(el); }
    disconnect() { this.disconnected = true; }
  }
  const { root, doc, sandbox, settle } = await mountHomeAt({
    stubs: { IntersectionObserver: FakeIntersectionObserver },
  });
  const main = doc.querySelector('.main');
  main.scrollTo = (o) => calls.top.push([o.top, o.behavior]);
  const nav = root.querySelector('aside.section-nav');
  const navData = sandbox.Alpine.$data(nav);
  const list = nav.querySelector('.section-nav-list');
  const observedIds = () => ios
    .filter((io) => !io.disconnected)
    .flatMap((io) => io.observed.map((el) => el.id));
  const addTarget = (id) => {
    const link = doc.createElement('a');
    link.className = 'row section-nav-item';
    link.setAttribute('data-target', id);
    list.appendChild(link);
    const section = doc.createElement('div');
    section.id = id;
    section.scrollIntoView = (o) => calls.into.push([id, o.block, o.behavior]);
    root.appendChild(section);
  };

  assert.deepEqual(observedIds(), ['home-overview', 'home-workflows', 'home-scan', 'home-backup']);

  addTarget('card-a');
  addTarget('card-b');
  await settle(3);
  assert.deepEqual(observedIds().slice(-2), ['card-a', 'card-b']);

  navData.jump('home-overview');
  assert.deepEqual(calls.top, [[0, 'smooth']]);
  navData.jump('card-a');
  assert.deepEqual(calls.into, [['card-a', 'start', 'smooth']]);

  const observerCount = ios.length;
  nav.appendChild(doc.createTextNode('noop'));
  await settle(3);
  assert.equal(ios.length, observerCount);

  addTarget('card-c');
  await settle(3);
  assert.deepEqual(observedIds().slice(-3), ['card-a', 'card-b', 'card-c']);

  navData.destroy();
  assert.deepEqual(observedIds(), []);
  addTarget('card-d');
  await settle(3);
  assert.deepEqual(observedIds(), []);
});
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
