import test from 'node:test';
import assert from 'node:assert';
import { loadCore } from './helpers.mjs';

function configGroup(stored, cfg) {
  let initCb;
  const components = {};
  loadCore(['utils.js', 'components.js'], {
    Alpine: { data: (name, factory) => { components[name] = factory; } },
    document: { addEventListener: (evt, fn) => { if (evt === 'alpine:init') initCb = fn; } },
    localStorage: { getItem: () => stored, setItem: () => {} },
  });
  initCb();
  const obj = components.configGroup(cfg);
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
