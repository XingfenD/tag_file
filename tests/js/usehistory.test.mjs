import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

function loadSearchPage() {
  const listeners = {};
  const sandbox = loadCore(['utils.js'], {
    document: {
      addEventListener: (evt, fn) => { listeners[evt] = fn; },
      getElementById: () => null,
    },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  });
  let factory = null;
  sandbox.Alpine = { data: (name, fn) => { if (name === 'searchPage') factory = fn; } };
  vm.runInContext(
    readFileSync(path.join(ROOT, 'cmd/webui/static/js/pages/search/main.js'), 'utf8'),
    sandbox,
    { filename: 'search/main.js' },
  );
  listeners['alpine:init']();
  const comp = Object.create(null);
  const obj = factory.call(comp);
  obj.searchCalls = [];
  obj.doSearch = function (page) { obj.searchCalls.push(page); };
  return obj;
}

test('useHistory refills builder from a history entry and runs search', () => {
  const obj = loadSearchPage();
  const h = {
    raw: '{}',
    query: {
      logic: 'or',
      conditions: [
        { type: 'filename', op: 'contains', value: 'abc' },
        { logic: 'and', conditions: [{ type: 'ext', op: 'in', value: ['png', 'jpg'] }] },
        { type: 'size', op: 'gte', value: 2097152 },
      ],
    },
    summary: 'x',
  };
  obj.useHistory(h);
  assert.equal(obj.root.logic, 'or');
  assert.equal(obj.root.conditions.length, 3);
  const row0 = obj.root.conditions[0];
  assert.deepEqual({ type: row0.type, op: row0.op }, { type: 'filename', op: 'contains' });
  const sub = obj.root.conditions[1];
  assert.equal(sub.conditions.length, 1);
  assert.equal(sub.conditions[0].type, 'ext');
  assert.equal(obj.root.conditions[2].type, 'size');
  assert.deepEqual(obj.searchCalls, [1]);
  // 回填的行值要能原样长回同一个查询（钉住 rowVals 值库与单位/数组换算整条链路）。
  const roundTrip = JSON.parse(JSON.stringify(obj.buildQuery()));
  assert.deepEqual(roundTrip, JSON.parse(JSON.stringify(h.query)));
});

test('useHistory ignores entries without a query', () => {
  const obj = loadSearchPage();
  obj.useHistory({ raw: 'bad' });
  assert.deepEqual(obj.searchCalls, []);
});
