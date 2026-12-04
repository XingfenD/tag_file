import test from 'node:test';
import assert from 'node:assert/strict';
import { mountAlpine } from './helpers.mjs';

// The query-builder skeletons come from the two <template> prototypes rendered
// by search.html; these fixtures stand in for them in the sandbox.
const PROTOS = {
  'qb-proto-tagsearch':
    '<div class="qb-tagwrap pos-rel" x-data="tagSearch({ tags: () => allTags, value: () => rowField(\'__PATH__\', \'__FIELD__\') })" @tag-selected="onRowTagPicked(\'__PATH__\', \'__FIELD__\', $event.detail.name)">' +
    '<input class="__INPUT_CLASS__" x-model="value" placeholder="__PLACEHOLDER__" autocomplete="off" data-path="__PATH__" data-field="__FIELD__"></div>',
  'qb-proto-selectmenu':
    '<div class="select-menu __WIDTH_CLASS__" data-path="__PATH__" data-field="__FIELD__" x-data="selectMenu({ __CFG_EXPR__ })"></div>',
};

function loadSearchPage(extra = {}) {
  const { obj, sandbox } = mountAlpine('pages/search/main.js', 'searchPage', {
    core: ['utils.js'],
    stubs: {
      document: {
        getElementById: (id) => (PROTOS[id] ? { innerHTML: PROTOS[id] } : null),
      },
      ...extra,
    },
  });
  obj._sandbox = sandbox;
  return obj;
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

  // data-path 是事件委托读回行的唯一契约，每行必须各不相同。
  for (let i = 0; i < 4; i++) {
    assert.ok(html.includes(`data-path="${i}"`), `row ${i} has no data-path`);
  }
});

test('onRowTagPicked writes to the addressed row only', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];
  const first = obj.addRowTo(obj.root, '');
  const second = obj.addRowTo(obj.root, '');
  obj.setRowField(first.path, 'value', 'keep');

  const input = { value: '' };
  obj.$el = { querySelector: () => input };
  obj.onRowTagPicked(second.path, 'value', 'picked');

  assert.equal(input.value, 'picked');
  assert.deepEqual(JSON.parse(JSON.stringify(obj.buildQuery())), {
    logic: 'and',
    conditions: [
      { type: 'filename', op: 'contains', value: 'keep' },
      { type: 'filename', op: 'contains', value: 'picked' },
    ],
  });
});

test('tag_value pick fills the tag field, never the value field', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];
  const row = obj.addRowTo(obj.root, '');
  obj.setRowField(row.path, 'type', 'tag_value');
  obj.setRowField(row.path, 'value', 'A');

  obj.$el = { querySelector: () => null };
  obj.onRowTagPicked(row.path, 'tag', '画师');

  const cond = obj.buildQuery().conditions[0];
  assert.equal(cond.tag, '画师');
  assert.equal(cond.value, 'A');
});

test('size row uses the 1 MB default the controls show', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];
  const row = obj.addRowTo(obj.root, '');
  obj.setRowField(row.path, 'type', 'size');

  assert.equal(obj.buildQuery().conditions[0].value, 1048576);

  obj.setRowField(row.path, 'num', '5');
  assert.equal(obj.buildQuery().conditions[0].value, 5 * 1048576);

  obj.setRowField(row.path, 'num', '0');
  const zero = obj.buildQuery().conditions[0];
  assert.ok(zero, 'size 0 must stay a condition');
  assert.equal(zero.value, 0);
});

test('tag_value without a tag is dropped instead of querying an unnamed tag', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];
  const row = obj.addRowTo(obj.root, '');
  obj.setRowField(row.path, 'type', 'tag_value');
  obj.setRowField(row.path, 'value', 'only-value');

  assert.equal(obj.buildQuery().conditions.length, 0);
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

test('builder rows clone the prototype and leave no placeholder behind', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [{ type: 'tag', op: 'has' }, { type: 'size', op: 'gt' }];

  const before = { tag: PROTOS['qb-proto-tagsearch'], menu: PROTOS['qb-proto-selectmenu'] };
  PROTOS['qb-proto-tagsearch'] = before.tag.replace('<div', '<div data-proto="tagsearch"');
  PROTOS['qb-proto-selectmenu'] = before.menu.replace('<div', '<div data-proto="selectmenu"');
  const html = obj.builderHtml;
  PROTOS['qb-proto-tagsearch'] = before.tag;
  PROTOS['qb-proto-selectmenu'] = before.menu;

  assert.ok(html.includes('data-proto="tagsearch"'), 'tag row did not come from the prototype');
  assert.ok(html.includes('data-proto="selectmenu"'), 'menu row did not come from the prototype');
  assert.ok(!html.includes('__'), 'unreplaced prototype token in ' + html);
  assert.ok(html.includes('data-path="0"') && html.includes('data-field="value"'));
  assert.ok(html.includes('class="qb-val-input qb-val-name"'));
  assert.ok(html.includes("selectMenu({ options: () => unitOptions()"));
});

test('restoreFromUrl triggers one search request and queryToSummary renders OR and tag_value', () => {
  const query = {
    logic: 'or',
    conditions: [
      { type: 'filename', op: 'contains', value: 'cat' },
      { type: 'tag_value', op: 'has', tag: '画师', value: 'A' },
    ],
  };
  const win = { location: { search: '' } };
  const obj = loadSearchPage({ window: win, URLSearchParams });
  win.location.search = '?q=' + obj._sandbox.encodeSearchState({ query, view: 'grid' });

  let searchCalls = 0;
  obj.doSearch = () => { searchCalls++; };
  obj.restoreFromUrl();
  assert.equal(searchCalls, 1, 'restoreFromUrl must issue exactly one search');
  assert.equal(obj.resultView, 'grid');

  const summary = obj._sandbox.queryToSummary(query);
  assert.ok(summary.includes(' OR '), 'OR group must join with OR: ' + summary);
  assert.ok(summary.includes('画师') && summary.includes('A'), 'tag_value summary must include tag and value: ' + summary);
});

test('renderBuilder destroys the replaced subtree before initializing the new one', () => {
  const order = [];
  const el = { innerHTML: '' };
  const obj = loadSearchPage({
    document: { getElementById: () => el },
    Alpine: {
      destroyTree: () => order.push('destroy'),
      initTree: () => order.push('init'),
    },
  });
  el.innerHTML = 'stale';
  obj.renderBuilder('<div>fresh</div>');
  assert.deepEqual(order, ['destroy', 'init']);
  assert.equal(el.innerHTML, '<div>fresh</div>');
});

test('restored rows keep their values after Alpine proxies them', () => {
  const rawOf = new WeakMap();
  const proxify = (v) => {
    if (!v || typeof v !== 'object') return v;
    if (rawOf.has(v)) return v;
    const p = new Proxy(v, {});
    rawOf.set(p, v);
    return p;
  };
  const obj = loadSearchPage({ Alpine: { raw: (r) => rawOf.get(r) || r } });
  obj.doSearch = () => {};

  obj.useHistory({ query: { logic: 'and', conditions: [{ type: 'filename', op: 'contains', value: 'log' }] } });
  obj.root.conditions = obj.root.conditions.map(proxify);

  const cond = obj.buildQuery().conditions[0];
  assert.equal(cond.value, 'log', 'proxied rows must resolve to the same value entry');
});
