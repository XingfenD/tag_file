import assert from 'node:assert/strict';
import test from 'node:test';
import { mountAlpine } from './helpers.mjs';
/* 构建器的行骨架住在 templates/partials/qb_row.html，由 Alpine 的 x-for 直接绑定
   行对象；本文件测 main.js 的结构与查询逻辑：行默认值、类型切换、按稳定 id
   删除、查询投影与历史恢复。type/op 合法值夹具模拟 /api/search/schema 的返回。 */
const SCHEMA_FIXTURE = [
  { type: 'filename', ops: ['contains', 'not_contains', 'equals'] },
  { type: 'tag', ops: ['has', 'not_has'] },
  { type: 'tag_value', ops: ['has', 'not_has'] },
  { type: 'size', ops: ['gt', 'gte', 'lt', 'lte'] },
  { type: 'ext', ops: ['in', 'not_in'] },
  { type: 'date', ops: ['gt', 'gte', 'lt', 'lte'] },
];

function loadSearchPage(extra = {}) {
  const { obj, sandbox } = mountAlpine('pages/search/main.js', 'searchPage', {
    core: ['utils.js', 'paged.js'],
    stubs: extra,
  });
  obj._sandbox = sandbox;
  sandbox.SEARCH_SCHEMA = SCHEMA_FIXTURE;
  return obj;
}

test('a fresh page carries one AND group with one filename row', () => {
  const obj = loadSearchPage();

  assert.equal(obj.isGroup(obj.root), true);
  assert.equal(obj.root.logic, 'and');
  const row = obj.root.conditions[0];
  assert.equal(row.type, 'filename');
  assert.equal(row.op, 'contains');
  assert.equal(row.num, '1');
  assert.equal(row.unit, '1048576');
  assert.ok(row.qbid && obj.root.qbid && row.qbid !== obj.root.qbid, 'row and group carry distinct ids');
});

test('addRow / addTopGroup / removeRow edit the tree by identity', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];

  obj.addRow(obj.root);
  obj.addRow(obj.root);
  assert.equal(obj.root.conditions.length, 2);

  obj.addTopGroup();
  assert.equal(obj.root.conditions.length, 3);
  const group = obj.root.conditions[2];
  assert.equal(obj.isGroup(group), true);

  obj.addRow(group);
  assert.equal(group.conditions.length, 2);

  obj.removeRow(group.conditions[0]);
  assert.equal(group.conditions.length, 1, 'a row inside a group is removable');
  obj.removeRow(obj.root.conditions[0]);
  assert.equal(obj.root.conditions.length, 2, 'a top-level row is removable');

  obj.removeRow({ qbid: 'qbn-never' });
  assert.equal(obj.root.conditions.length, 2, 'an unknown id changes nothing');
});

test('removeRow finds a row handed back as a proxy copy', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];
  obj.addRow(obj.root);

  // Alpine 模板里传回的行是代理对象：身份不等，只能靠 qbid 定位。
  const copy = JSON.parse(JSON.stringify(obj.root.conditions[0]));
  obj.removeRow(copy);
  assert.equal(obj.root.conditions.length, 0);
});

test('toggleLogic flips a group between AND and OR', () => {
  const obj = loadSearchPage();
  assert.equal(obj.root.logic, 'and');
  obj.toggleLogic(obj.root);
  assert.equal(obj.root.logic, 'or');
  obj.toggleLogic(obj.root);
  assert.equal(obj.root.logic, 'and');
});

test('opsOf follows the row type and setRowType resets the row', () => {
  const obj = loadSearchPage();
  const row = obj.root.conditions[0];

  assert.equal(Array.from(obj.opsOf(row), (o) => o.value).join(','), 'contains,not_contains,equals');
  row.value = 'report';
  obj.setRowType(row, 'size');

  assert.equal(row.type, 'size');
  assert.equal(row.op, 'gt', 'the op must land inside the new type\'s set');
  assert.equal(Array.from(obj.opsOf(row), (o) => o.value).join(','), 'gt,gte,lt,lte');
  assert.equal(row.value, '', 'a stale value must not survive a type switch');
  assert.equal(row.num, '1');
  assert.equal(row.unit, '1048576');
});

test('type and op labels resolve through the frontend copy tables', () => {
  const obj = loadSearchPage();
  const row = obj.root.conditions[0];

  const firstType = obj.typeOptions()[0];
  assert.equal(firstType.value, 'filename');
  assert.equal(firstType.label, '文件名');
  obj.setRowType(row, 'date');
  const firstOp = obj.opsOf(row)[0];
  assert.equal(firstOp.value, 'gt');
  assert.equal(firstOp.label, '晚于',
    'date 的 gt 必须走 (type, op) 二元组文案，而不是 size 的「大于」');
});

test('without a fetched schema the builder degrades to the filename fallback', () => {
  const obj = loadSearchPage();
  obj._sandbox.SEARCH_SCHEMA = null;
  const row = obj.root.conditions[0];

  assert.equal(obj.typeOptions().length, 0);
  assert.equal(Array.from(obj.opsOf(row), (o) => o.value).join(','), 'contains');
  obj.setRowType(row, 'size');
  assert.equal(row.op, 'contains', '未知类型回退到首类型的操作符集');
});

test('fetchSchema installs the served snapshot', async () => {
  const obj = loadSearchPage();
  obj._sandbox.SEARCH_SCHEMA = null;
  obj._sandbox.API = { get: async () => ({ ok: true, types: SCHEMA_FIXTURE }) };

  await obj.fetchSchema();

  assert.equal(JSON.stringify(obj._sandbox.SEARCH_SCHEMA), JSON.stringify(SCHEMA_FIXTURE));
  assert.equal(Array.from(obj.opsOf({ type: 'ext' }), (o) => o.value).join(','), 'in,not_in');
});

test('a failed fetchSchema leaves the builder degraded', async () => {
  const obj = loadSearchPage();
  obj._sandbox.SEARCH_SCHEMA = null;
  obj._sandbox.API = { get: async () => { throw new Error('HTTP 500'); } };

  await obj.fetchSchema();

  assert.equal(obj._sandbox.SEARCH_SCHEMA, null);
  assert.equal(Array.from(obj.opsOf({ type: 'tag' }), (o) => o.value).join(','), 'contains');
});

test('buildQuery projects rows and drops empty ones', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];

  const name = rowIn(obj, obj.root, 'filename');
  name.value = '  report  ';
  const blank = rowIn(obj, obj.root, 'filename');
  blank.value = '   ';
  const ext = rowIn(obj, obj.root, 'ext');
  ext.value = 'jpg, png, ';

  assert.deepEqual(JSON.parse(JSON.stringify(obj.buildQuery())), {
    logic: 'and',
    conditions: [
      { type: 'filename', op: 'contains', value: 'report' },
      { type: 'ext', op: 'in', value: ['jpg', 'png'] },
    ],
  });
  assert.equal(obj.root.conditions.length, 3, 'buildQuery must not mutate the tree');
});

test('tag_value without a tag is dropped instead of querying an unnamed tag', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];

  const row = rowIn(obj, obj.root, 'tag_value');
  row.value = 'only-value';
  assert.equal(obj.buildQuery().conditions.length, 0);

  row.tag = '画师';
  const cond = obj.buildQuery().conditions[0];
  assert.equal(cond.tag, '画师');
  assert.equal(cond.value, 'only-value');
});

test('size row uses the 1 MB default the controls show', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];

  rowIn(obj, obj.root, 'size');
  assert.equal(obj.buildQuery().conditions[0].value, 1048576);

  const row = obj.root.conditions[0];
  row.num = '5';
  assert.equal(obj.buildQuery().conditions[0].value, 5 * 1048576);

  row.num = '0';
  const zero = obj.buildQuery().conditions[0];
  assert.ok(zero, 'size 0 must stay a condition');
  assert.equal(zero.value, 0);

  row.num = '2';
  row.unit = '1024';
  assert.equal(obj.buildQuery().conditions[0].value, 2048);
});

test('groups round-trip through buildQuery and empty groups disappear', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [];
  obj.root.logic = 'or';

  const first = rowIn(obj, obj.root, 'filename');
  first.value = 'report';

  obj.addTopGroup();
  const group = obj.root.conditions[1];
  group.logic = 'and';
  group.conditions = [];
  const second = rowIn(obj, group, 'ext', 'in');
  second.value = 'jpg';

  obj.addTopGroup();
  const empty = obj.root.conditions[2];
  empty.conditions = [];

  assert.deepEqual(JSON.parse(JSON.stringify(obj.buildQuery())), {
    logic: 'or',
    conditions: [
      { type: 'filename', op: 'contains', value: 'report' },
      { logic: 'and', conditions: [{ type: 'ext', op: 'in', value: ['jpg'] }] },
    ],
  });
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

test('a restored group deeper than the builder renders is hoisted, not dropped', () => {
  const obj = loadSearchPage();
  obj.doSearch = () => {};

  obj.useHistory({
    query: {
      logic: 'and',
      conditions: [
        { logic: 'or', conditions: [
          { type: 'filename', op: 'contains', value: 'a' },
          { logic: 'and', conditions: [{ type: 'ext', op: 'in', value: ['jpg'] }] },
        ] },
      ],
    },
  });

  assert.equal(obj.root.conditions.length, 1, 'the deep group must not add a third level');
  assert.equal(obj.isGroup(obj.root.conditions[0]), true);
  const query = JSON.parse(JSON.stringify(obj.buildQuery()));
  assert.deepEqual(query.conditions[0].conditions.map((c) => c.type), ['filename', 'ext'],
    'the hoisted row keeps its own condition');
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

/* 行只能由组件工厂建出来（才带得到 qbid 与默认取值），
   测试里的捷径就是「往某个组里加一行并改成目标类型」。 */
function rowIn(obj, group, type, op) {
  obj.addRow(group);
  const row = group.conditions[group.conditions.length - 1];
  obj.setRowType(row, type);
  if (op) row.op = op;
  return row;
}
