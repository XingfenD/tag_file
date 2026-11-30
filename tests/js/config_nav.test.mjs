import test from 'node:test';
import assert from 'node:assert';
import { loadPage } from './helpers.mjs';

function loadConfig() {
  let initCb;
  const components = {};
  const sandbox = loadPage(['config/main.js'], {
    document: { addEventListener: (evt, fn) => { if (evt === 'alpine:init') initCb = fn; } },
    Alpine: { data: (name, factory) => { components[name] = factory; } },
  });
  initCb();
  return { sandbox, components };
}

test('observeCards re-observes the rendered cards and tracks the active id', () => {
  const calls = [];
  const disconnected = [];
  const targets = [{ id: 'config-card-a' }];
  const { sandbox, components } = loadConfig();
  sandbox.document.querySelectorAll = () => targets;
  sandbox.observeSections = (els, margin, cb) => {
    calls.push({ els, margin, cb });
    return () => disconnected.push(margin);
  };

  const page = components.configPage();
  page.observeCards();

  assert.equal(calls.length, 1);
  assert.equal(calls[0].els, targets);
  assert.equal(calls[0].margin, '-96px 0px -60% 0px');
  calls[0].cb('config-card-a');
  assert.equal(page.activeNav, 'config-card-a');

  page.observeCards();
  assert.deepEqual(disconnected, ['-96px 0px -60% 0px']);
  assert.equal(calls.length, 2);
});
