import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore } from './helpers.mjs';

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
