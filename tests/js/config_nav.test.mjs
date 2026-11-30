import test from 'node:test';
import assert from 'node:assert';
import { loadPage } from './helpers.mjs';

const CARD_SELECTOR = '.config-group, #config-card-export';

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
  const selectors = [];
  const targets = [{ id: 'config-card-a' }];
  const { sandbox, components } = loadConfig();
  sandbox.document.querySelectorAll = (sel) => {
    selectors.push(sel);
    return sel === CARD_SELECTOR ? targets : [];
  };
  sandbox.observeSections = (els, margin, cb) => {
    calls.push({ els, margin, cb });
    return () => disconnected.push(margin);
  };

  const page = components.configPage();
  page.observeCards();

  assert.deepEqual(selectors, [CARD_SELECTOR]);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].els, targets);
  assert.equal(calls[0].margin, '-96px 0px -60% 0px');
  calls[0].cb('config-card-a');
  assert.equal(page.activeNav, 'config-card-a');

  page.observeCards();
  assert.deepEqual(disconnected, ['-96px 0px -60% 0px']);
  assert.equal(calls.length, 2);
});

test('loadSchema attaches the config observer from the next tick', async () => {
  const calls = [];
  const targets = [{ id: 'config-card-a' }];
  const { sandbox, components } = loadConfig();
  sandbox.document.querySelectorAll = (sel) => (sel === CARD_SELECTOR ? targets : []);
  sandbox.observeSections = (els, margin, cb) => {
    calls.push({ els, margin, cb });
    return () => {};
  };
  sandbox.API = {
    get: async () => ({ ok: true, blocks: [{ id: 'a', title: 'A', order: 0, input_boxes: [] }] }),
  };

  const page = components.configPage();
  let tick;
  page.$nextTick = (fn) => { tick = fn; };

  await page.loadSchema();

  assert.equal(calls.length, 0, 'cards are not in the DOM until the tick renders them');
  assert.equal(typeof tick, 'function');
  tick();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].els, targets);
});
