import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

function loadSearchPage() {
  const listeners = {};
  const sandbox = loadCore(['utils.js'], {
    document: { addEventListener: (evt, fn) => { listeners[evt] = fn; } },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  });
  let factory = null;
  sandbox.Alpine = { data: (name, fn) => { if (name === 'searchPage') factory = fn; } };
  vm.runInContext(
    readFileSync(path.join(ROOT, 'cmd/webui/static/js/pages/search/main.js'), 'utf8'),
    sandbox,
    { filename: 'search/main.js' },
  );
  listeners['alpine:init']();
  return factory.call(Object.create(null));
}

test('builderHtml gives every row its own path', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [
    { type: 'tag', op: 'has' },
    { type: 'tag_value', op: 'has' },
    { type: 'filename', op: 'contains' },
    { type: 'size', op: 'gt' },
  ];
  const html = obj.builderHtml;

  for (let i = 0; i < 4; i++) {
    assert.ok(html.includes(`data-path="${i}"`), `row ${i} has no data-path`);
  }
  // 只看行为契约，不绑定具体格式化后的表达式文本。
  assert.match(html, /onRowTagPicked\(\s*'0'\s*,/);
  assert.match(html, /data-path="2"\s+data-field="value"/);
  assert.match(html, /x-data="[^"]*selectMenu\s*\(/);
  assert.match(html, /rowUnit\(\s*'3'\s*\)/);
});

test('rows and nested groups round-trip through buildQuery', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];

  const first = obj.addRowTo(obj.root, '');
  obj.setRowField(first.path, 'value', 'report');

  obj.addTopGroup();
  const nested = obj.root.conditions[1];
  const second = obj.addRowTo(nested, '1');
  obj.setRowField(second.path, 'type', 'ext');
  obj.setRowField(second.path, 'value', 'jpg, png, ');

  assert.deepEqual(JSON.parse(JSON.stringify(obj.buildQuery())), {
    logic: 'and',
    conditions: [
      { type: 'filename', op: 'contains', value: 'report' },
      { logic: 'and', conditions: [{ type: 'ext', op: 'in', value: ['jpg', 'png'] }] },
    ],
  });

  obj.root.conditions.splice(0, 1);
  assert.equal(obj.buildQuery().conditions.length, 1);
});

test('history backfill rebuilds the rows and their values', () => {
  const obj = loadSearchPage();
  obj.doSearch = () => {}; // the restore is the unit under test, not the follow-up request

  obj.useHistory({
    query: {
      logic: 'or',
      conditions: [
        { type: 'size', op: 'gt', value: 1048576 },
        { logic: 'and', conditions: [{ type: 'filename', op: 'contains', value: 'log' }] },
      ],
    },
  });

  assert.deepEqual(JSON.parse(JSON.stringify(obj.buildQuery())), {
    logic: 'or',
    conditions: [
      { type: 'size', op: 'gt', value: 1048576 },
      { logic: 'and', conditions: [{ type: 'filename', op: 'contains', value: 'log' }] },
    ],
  });
});
