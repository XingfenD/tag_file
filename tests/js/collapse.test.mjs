import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore } from './helpers.mjs';

function configGroup(stored, cfg, opts = {}) {
  let initCb;
  const components = {};
  loadCore(['utils.js', 'components.js'], {
    Alpine: { data: (name, factory) => { components[name] = factory; } },
    document: { addEventListener: (evt, fn) => { if (evt === 'alpine:init') initCb = fn; } },
    localStorage: { getItem: () => stored, setItem: () => {} },
    location: { hash: opts.hash || '' },
  });
  initCb();
  const obj = components.configGroup(cfg);
  if (opts.domId) obj.$el = { id: opts.domId };
  obj.init();
  return obj;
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
  const written = [];
  let initCb;
  const components = {};
  loadCore(['utils.js', 'components.js'], {
    Alpine: { data: (name, factory) => { components[name] = factory; } },
    document: { addEventListener: (evt, fn) => { if (evt === 'alpine:init') initCb = fn; } },
    localStorage: {
      getItem: () => '{"home-scan":true}',
      setItem: (key, value) => written.push([key, value]),
    },
  });
  initCb();
  const group = components.configGroup({ id: 'home-scan', key: 'tagfile_home_scan_collapsed', startCollapsed: true });
  group.init();
  assert.equal(group.collapsed, true);

  group.expand();

  assert.equal(group.collapsed, false);
  assert.deepEqual(written, [['tagfile_home_scan_collapsed', '{"home-scan":false}']]);
});
