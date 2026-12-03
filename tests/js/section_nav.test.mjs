import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore } from './helpers.mjs';

/* components.js 的 alpine:init 回调只做注册；这里把注册到的工厂取出来，
   直接调用 sectionNav() 返回的组件对象，验证真实行为。 */
function loadComponents(stubs = {}) {
  let initCb;
  const components = {};
  loadCore(['scrollspy.js', 'components.js'], {
    Alpine: { data: (name, factory) => { components[name] = factory; } },
    ...stubs,
    document: {
      ...(stubs.document || {}),
      addEventListener: (evt, fn) => { if (evt === 'alpine:init') initCb = fn; },
    },
  });
  initCb();
  return { components };
}

test('sectionNav.jump activates the link and scrolls its target into view', () => {
  const calls = [];
  const target = { scrollIntoView: (opts) => calls.push(opts) };
  const { components } = loadComponents({
    document: {
      addEventListener: () => {},
      getElementById: (id) => (id === 'home-overview' ? target : null),
    },
  });

  const nav = components.sectionNav();
  nav.jump('home-overview');
  assert.equal(nav.active, 'home-overview');
  assert.deepEqual(structuredClone(calls), [{ behavior: 'smooth', block: 'start' }]);

  // 目标不存在时不能假激活：高亮必须和真实滚动一致。
  nav.active = '';
  nav.jump('missing');
  assert.equal(nav.active, '');
  assert.equal(calls.length, 1);
});

test('sectionNav.init observes existing rail targets and stops on destroy', () => {
  const instances = [];
  const links = [
    { getAttribute: () => 'home-overview' },
    { getAttribute: () => 'missing' },
    { getAttribute: () => 'home-progress' },
  ];
  function Observer(cb) {
    this.cb = cb;
    this.targets = [];
    this.observe = (el) => this.targets.push(el);
    this.disconnect = () => { this.disconnected = true; };
    instances.push(this);
  }
  const { components } = loadComponents({
    document: {
      addEventListener: () => {},
      getElementById: (id) => (id === 'missing' ? null : { id }),
    },
    window: { IntersectionObserver: Observer },
    IntersectionObserver: Observer,
  });

  const nav = components.sectionNav();
  nav.$el = { querySelectorAll: () => links };
  nav.init();
  assert.deepEqual(instances[0].targets.map((el) => el.id), ['home-overview', 'home-progress']);

  instances[0].cb([{ isIntersecting: true, target: { id: 'home-progress' } }]);
  assert.equal(nav.active, 'home-progress');

  nav.destroy();
  assert.equal(instances[0].disconnected, true);
});
