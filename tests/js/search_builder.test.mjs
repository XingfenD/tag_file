import assert from 'node:assert/strict';
import test from 'node:test';
import { fire, keydown, mountPage } from './helpers.mjs';

const SCHEMA = [
  { type: 'filename', ops: ['contains', 'not_contains', 'equals'] },
  { type: 'tag', ops: ['has', 'not_has'] },
  { type: 'tag_value', ops: ['has', 'not_has'] },
  { type: 'size', ops: ['gt', 'gte', 'lt', 'lte'] },
  { type: 'ext', ops: ['in', 'not_in'] },
  { type: 'date', ops: ['gt', 'gte', 'lt', 'lte'] },
];

async function mountSearch({
  url,
  tags = [],
  search,
  pagination = { default_page_size: 20, max_page_size: 100 },
  values = {},
  valuesFailures = 0,
  tagsFailures = 0,
  tagsRejections = 0,
} = {}) {
  const searchRequests = [];
  const valuesRequests = [];
  const tagRequests = [];
  const toasts = [];
  let remainingValueFailures = valuesFailures;
  let remainingTagFailures = tagsFailures;
  let remainingTagRejections = tagsRejections;
  const NET = [];
  const API = {
    NET,
    get: async (req) => {
      if (req === '/api/search/schema') return { ok: true, types: SCHEMA, limits: { max_depth: 8, max_terms: 128, max_rows: 512 }, pagination };
      if (req.startsWith('/api/tags/values/batch?')) {
        valuesRequests.push(req);
        if (remainingValueFailures > 0) {
          remainingValueFailures -= 1;
          return { ok: false, msg: 'values down' };
        }
        return { ok: true, values };
      }
      return { ok: false };
    },
    loadAllTagsSafe: async () => {
      tagRequests.push('/api/tags?view=flat&all=1');
      if (remainingTagRejections > 0) {
        remainingTagRejections -= 1;
        throw new Error('tags down');
      }
      if (remainingTagFailures > 0) {
        remainingTagFailures -= 1;
        return API.NET;
      }
      return tags;
    },
    postJSON: async (req, payload) => {
      searchRequests.push({ url: req, ...payload });
      return search ? search(payload) : { ok: true, results: [], pagination: { total: 0, page: 1, total_pages: 0 } };
    },
  };
  const mounted = await mountPage('pages/search/main.js', {
    core: ['utils.js', 'paged.js', 'components.js', 'scrollspy.js'],
    fixture: 'search',
    xData: 'searchPage()',
    stubs: { API, showToast: (msg, type) => toasts.push([msg, type]) },
    url,
  });
  await mounted.settle(5);
  return { ...mounted, searchRequests, toasts, valuesRequests, tagRequests };
}

function setInput(el, value) {
  el.value = value;
  fire(el, 'input');
}

async function addCondition(root, settle) {
  fire(root.querySelector('#add-condition-btn'), 'click');
  await settle();
}

async function addGroup(root, settle) {
  fire(root.querySelector('#add-group-btn'), 'click');
  await settle();
}

function menuTrigger(container, label) {
  return Array.from(container.querySelectorAll('[role="combobox"]'))
    .find((el) => el.tagName === 'BUTTON' && el.textContent.trim() === label);
}

async function chooseOption(container, currentLabel, nextLabel, settle) {
  const trigger = menuTrigger(container, currentLabel);
  assert.ok(trigger, `应有显示“${currentLabel}”的菜单`);
  fire(trigger, 'click');
  await settle();
  assert.equal(trigger.getAttribute('aria-expanded'), 'true', '点击后菜单展开');
  const list = container.ownerDocument.getElementById(trigger.getAttribute('aria-controls'));
  assert.ok(list, '菜单触发器通过 aria-controls 指向列表');
  const option = Array.from(list.querySelectorAll('[role="option"]'))
    .find((el) => el.textContent.trim() === nextLabel);
  assert.ok(option, `菜单里应有“${nextLabel}”选项`);
  fire(option, 'click');
  await settle();
  assert.equal(trigger.getAttribute('aria-expanded'), 'false', '选择后菜单收起');
}

function removeRowButton(row) {
  return row.querySelector('button[aria-label="删除条件"]');
}

function rowsIn(container) {
  return Array.from(container.querySelectorAll('button[aria-label="删除条件"]'))
    .map((btn) => btn.parentElement);
}

function groups(root) {
  const builder = root.querySelector('#query-builder');
  return Array.from(root.querySelectorAll('button[aria-label="删除分组"]'))
    .map((btn) => {
      let el = btn;
      while (el.parentElement && el.parentElement !== builder) el = el.parentElement;
      return el;
    });
}

function topRows(root) {
  const groupEls = groups(root);
  return rowsIn(root).filter((row) => !groupEls.some((group) => group.contains(row)));
}

function groupRows(group) {
  return rowsIn(group);
}

function textInput(row) {
  return row.querySelector('input[type="text"]');
}

function tagInput(row) {
  return row.querySelector('input:not([role])');
}

function valueInput(row) {
  return row.querySelector('input[role="combobox"]');
}

function valueList(valueInputEl) {
  return valueInputEl.ownerDocument.getElementById(valueInputEl.getAttribute('aria-controls'));
}

function optionLabels(list) {
  return Array.from(list.querySelectorAll('[role="option"]')).map((el) => el.textContent.trim());
}

test('builder buttons add and remove rows and groups by identity', async () => {
  const { root, data, settle } = await mountSearch();

  await addCondition(root, settle);
  await addCondition(root, settle);
  assert.equal(data.root.conditions.length, 2);
  assert.equal(topRows(root).length, 2);

  await addGroup(root, settle);
  assert.equal(data.root.conditions.length, 3);
  const group = data.root.conditions[2];
  assert.equal(data.isGroup(group), true);
  assert.equal(groups(root).length, 1);

  const groupEl = groups(root)[0];
  const addInGroup = Array.from(groupEl.querySelectorAll('button'))
    .find((btn) => btn.textContent.trim() === '+ 条件');
  assert.ok(addInGroup, '分组提供添加条件按钮');
  fire(addInGroup, 'click');
  await settle();
  assert.equal(group.conditions.length, 2);
  assert.equal(groupRows(groupEl).length, 2);

  fire(removeRowButton(groupRows(groupEl)[0]), 'click');
  await settle();
  assert.equal(group.conditions.length, 1, 'a row inside a group is removable');

  fire(removeRowButton(topRows(root)[0]), 'click');
  await settle();
  assert.equal(data.root.conditions.length, 2, 'a top-level row is removable');

  data.removeRow({ qbid: 'qbn-never' });
  assert.equal(data.root.conditions.length, 2, 'an unknown id changes nothing');
});

test('deleting a rendered row removes that row rather than its neighbor', async () => {
  const { root, data, settle } = await mountSearch();
  await addCondition(root, settle);
  await addCondition(root, settle);

  const rows = topRows(root);
  setInput(textInput(rows[0]), 'first');
  setInput(textInput(rows[1]), 'second');
  await settle();

  fire(removeRowButton(topRows(root)[0]), 'click');
  await settle();

  assert.equal(data.root.conditions.length, 1);
  assert.equal(data.root.conditions[0].value, 'second');
  assert.equal(topRows(root).length, 1);
});

test('toggleLogic flips a group between AND and OR', async () => {
  const { root, data, settle } = await mountSearch();
  await addGroup(root, settle);

  const group = data.root.conditions[0];
  const toggle = Array.from(groups(root)[0].querySelectorAll('button'))
    .find((btn) => /^(AND|OR)$/.test(btn.textContent.trim()));
  assert.ok(toggle, '分组提供逻辑切换按钮');
  assert.equal(group.logic, 'and');

  fire(toggle, 'click');
  await settle();
  assert.equal(group.logic, 'or');

  fire(toggle, 'click');
  await settle();
  assert.equal(group.logic, 'and');
});

test('buildQuery projects rows and drops empty ones without mutating the tree', async () => {
  const { root, data, settle } = await mountSearch();
  await addCondition(root, settle);
  await addCondition(root, settle);
  await addCondition(root, settle);

  const rows = topRows(root);
  setInput(textInput(rows[0]), '  report  ');
  setInput(textInput(rows[1]), '   ');
  await chooseOption(rows[2], '文件名', '文件类型', settle);
  setInput(textInput(topRows(root)[2]), 'jpg, png, ');
  await settle();

  assert.deepEqual(JSON.parse(JSON.stringify(data.buildQuery())), {
    logic: 'and',
    conditions: [
      { type: 'filename', op: 'contains', value: 'report' },
      { type: 'ext', op: 'in', value: ['jpg', 'png'] },
    ],
  });
  assert.equal(data.root.conditions.length, 3);
});

test('tag_value without a tag is dropped instead of querying an unnamed tag', async () => {
  const { root, data, settle } = await mountSearch();
  await addCondition(root, settle);
  const rowEl = topRows(root)[0];
  await chooseOption(rowEl, '文件名', '标签值', settle);

  setInput(valueInput(rowEl), 'only-value');
  await settle();
  assert.equal(data.buildQuery().conditions.length, 0);

  setInput(tagInput(rowEl), '画师');
  await settle();
  const cond = data.buildQuery().conditions[0];
  assert.equal(cond.tag, '画师');
  assert.equal(cond.value, 'only-value');
});

test('tag_value value autocomplete merges same-name tag presets and ignores differently named alias tags', async () => {
  const tags = [
    { id: 1, name: '画师', path: '画师' },
    { id: 2, name: '画师', path: '别名/画师' },
    { id: 3, name: '别名', path: '别名/画师' },
  ];
  const { root, data, settle, valuesRequests } = await mountSearch({
    tags,
    values: {
      1: [{ id: 11, value: 'A' }],
      2: [{ id: 12, value: 'A' }, { id: 13, value: 'B' }],
      3: [{ id: 14, value: 'C' }],
    },
  });
  await addCondition(root, settle);
  const rowEl = topRows(root)[0];
  await chooseOption(rowEl, '文件名', '标签值', settle);

  setInput(tagInput(rowEl), '画师');
  await settle();
  const input = valueInput(rowEl);
  fire(input, 'focus');
  await settle(5);

  assert.equal(valuesRequests.length, 1);
  const requestedIds = new URL(valuesRequests[0], 'http://localhost').searchParams.get('ids').split(',').sort();
  assert.deepEqual(requestedIds, ['1', '2'], '只请求同名标签的预设值');
  const list = valueList(input);
  const labels = optionLabels(list).sort();
  assert.deepEqual(labels, ['A', 'B']);
  assert.ok(!labels.includes('C'), '异名标签的预设值不进入候选列表');

  keydown(input, 'ArrowDown');
  await settle();
  const enter = keydown(input, 'Enter');
  await settle();
  assert.equal(enter.defaultPrevented, true);
  assert.equal(input.value, 'A');
  assert.equal(data.root.conditions[0].value, 'A');
  const condition = data.buildQuery().conditions.find((c) => c.type === 'tag_value');
  assert.deepEqual(JSON.parse(JSON.stringify(condition)), { type: 'tag_value', op: 'has', tag: '画师', value: 'A' });
});

test('tag_value value autocomplete allows free input when presets are empty', async () => {
  const { root, data, settle, valuesRequests } = await mountSearch({
    tags: [{ id: 1, name: '画师' }],
    values: { 1: [] },
  });
  await addCondition(root, settle);
  const rowEl = topRows(root)[0];
  await chooseOption(rowEl, '文件名', '标签值', settle);
  setInput(tagInput(rowEl), '画师');
  await settle();

  const input = valueInput(rowEl);
  fire(input, 'focus');
  await settle(5);
  assert.equal(valuesRequests.length, 1);
  assert.equal(input.getAttribute('aria-expanded'), 'false');

  setInput(input, 'custom');
  await settle();
  assert.equal(data.root.conditions[0].value, 'custom');
  const condition = data.buildQuery().conditions.find((c) => c.type === 'tag_value');
  assert.deepEqual(JSON.parse(JSON.stringify(condition)), { type: 'tag_value', op: 'has', tag: '画师', value: 'custom' });
});

test('tag_value preset failures retry on next focus', async () => {
  const { root, data, settle, toasts, valuesRequests } = await mountSearch({
    tags: [{ id: 1, name: '画师' }],
    values: { 1: [{ id: 11, value: 'A' }] },
    valuesFailures: 1,
  });
  await addCondition(root, settle);
  const rowEl = topRows(root)[0];
  await chooseOption(rowEl, '文件名', '标签值', settle);
  setInput(tagInput(rowEl), '画师');
  await settle();

  const input = valueInput(rowEl);
  fire(input, 'focus');
  await settle(5);
  assert.equal(valuesRequests.length, 1);
  assert.equal(toasts.at(-1)[1], 'error');
  assert.equal(input.getAttribute('aria-expanded'), 'true');
  const list = valueList(input);

  fire(input, 'blur');
  fire(input, 'focus');
  await settle(5);
  assert.equal(valuesRequests.length, 2);
  assert.deepEqual(optionLabels(list), ['A']);
});

test('tag_value preset requests are shared across rows with the same tag name', async () => {
  const { root, settle, valuesRequests } = await mountSearch({
    tags: [{ id: 1, name: '画师' }],
    values: { 1: [{ id: 11, value: 'A' }] },
  });
  await addCondition(root, settle);
  await addCondition(root, settle);
  const rows = topRows(root);
  for (const rowEl of rows) {
    await chooseOption(rowEl, '文件名', '标签值', settle);
    setInput(tagInput(rowEl), '画师');
  }
  await settle();

  const inputs = rows.map(valueInput);
  fire(inputs[0], 'focus');
  fire(inputs[1], 'focus');
  await settle(5);

  assert.equal(valuesRequests.length, 1);
  for (const input of inputs) {
    assert.deepEqual(optionLabels(valueList(input)), ['A']);
  }
});

for (const [mode, options] of [
  ['sentinel', { tagsFailures: 1 }],
  ['rejection', { tagsRejections: 1 }],
]) {
  test(`tag_value preset loader retries after an initial all-tags failure (${mode})`, async () => {
    const { root, settle, toasts, valuesRequests, tagRequests } = await mountSearch({
      tags: [{ id: 1, name: '画师' }],
      values: { 1: [{ id: 11, value: 'A' }] },
      ...options,
    });
    await addCondition(root, settle);
    const rowEl = topRows(root)[0];
    await chooseOption(rowEl, '文件名', '标签值', settle);
    setInput(tagInput(rowEl), '画师');
    await settle();

    const input = valueInput(rowEl);
    fire(input, 'focus');
    await settle(5);
    assert.equal(tagRequests.length, 1);
    assert.equal(valuesRequests.length, 0);
    assert.equal(toasts.at(-1)[1], 'error');

    fire(input, 'blur');
    fire(input, 'focus');
    await settle(5);
    assert.equal(tagRequests.length, 2);
    assert.equal(valuesRequests.length, 1);
    assert.deepEqual(optionLabels(valueList(input)), ['A']);
  });
}

test('tag_value presets handle prototype-named tags and values', async () => {
  const { root, settle, valuesRequests } = await mountSearch({
    tags: [{ id: 1, name: 'constructor' }],
    values: {
      1: [
        { id: 11, value: 'constructor' },
        { id: 12, value: '__proto__' },
        { id: 13, value: 'toString' },
        { id: 14, value: 'A' },
      ],
    },
  });
  await addCondition(root, settle);
  const rowEl = topRows(root)[0];
  await chooseOption(rowEl, '文件名', '标签值', settle);
  setInput(tagInput(rowEl), 'constructor');
  await settle();

  const input = valueInput(rowEl);
  fire(input, 'focus');
  await settle(5);
  assert.equal(valuesRequests.length, 1);
  assert.deepEqual(optionLabels(valueList(input)), ['constructor', '__proto__', 'toString', 'A']);
});

test('size row uses the 1 MB default the controls show', async () => {
  const { root, data, settle } = await mountSearch();
  await addCondition(root, settle);
  const rowEl = topRows(root)[0];
  await chooseOption(rowEl, '文件名', '文件大小', settle);

  assert.equal(data.buildQuery().conditions[0].value, 1048576);

  const num = rowEl.querySelector('input[type="number"]');
  setInput(num, '5');
  await settle();
  assert.equal(data.buildQuery().conditions[0].value, 5242880);

  setInput(num, '0');
  await settle();
  const zero = data.buildQuery().conditions[0];
  assert.ok(zero, 'size 0 must stay a condition');
  assert.equal(zero.value, 0);

  setInput(num, '2');
  await chooseOption(rowEl, 'MB', 'KB', settle);
  assert.equal(data.buildQuery().conditions[0].value, 2048);
});

test('groups round-trip through buildQuery and empty groups disappear', async () => {
  const { root, data, settle } = await mountSearch();
  await addCondition(root, settle);
  setInput(textInput(topRows(root)[0]), 'report');
  await settle();

  await addGroup(root, settle);
  const firstGroup = groups(root)[0];
  const firstGroupRow = groupRows(firstGroup)[0];
  await chooseOption(firstGroupRow, '文件名', '文件类型', settle);
  setInput(textInput(firstGroupRow), 'jpg');
  await settle();

  await addGroup(root, settle);
  assert.equal(data.root.conditions.length, 3);
  const secondGroup = groups(root)[1];
  fire(removeRowButton(groupRows(secondGroup)[0]), 'click');
  await settle();
  assert.equal(data.root.conditions[2].conditions.length, 0);

  data.root.logic = 'or';
  await settle();

  assert.deepEqual(JSON.parse(JSON.stringify(data.buildQuery())), {
    logic: 'or',
    conditions: [
      { type: 'filename', op: 'contains', value: 'report' },
      { logic: 'and', conditions: [{ type: 'ext', op: 'in', value: ['jpg'] }] },
    ],
  });
});

test('history backfill rebuilds the rows and their values', async () => {
  const { root, data, searchRequests, settle } = await mountSearch();
  const query = {
    logic: 'or',
    conditions: [
      { type: 'size', op: 'gt', value: 1048576 },
      { logic: 'and', conditions: [{ type: 'filename', op: 'contains', value: 'log' }] },
    ],
  };

  data.useHistory({ query });
  await settle(5);

  assert.equal(searchRequests.length, 1);
  assert.deepEqual(JSON.parse(JSON.stringify(searchRequests[0].query)), query);
  assert.deepEqual(JSON.parse(JSON.stringify(data.buildQuery())), query);
  assert.equal(root.querySelector('input[type="number"]').value, '1');
  assert.equal(root.querySelector('input[type="text"]').value, 'log');
});

function leafKey(c) {
  const value = Array.isArray(c.value) ? c.value.join(',') : String(c.value);
  return [c.type, c.op, c.tag || '', value].join('|');
}

function collectLeaves(group, out) {
  for (const c of group.conditions || []) {
    if (c.conditions) collectLeaves(c, out);
    else out.add(leafKey(c));
  }
}

function evalQuery(group, values) {
  const logic = group.logic === 'or' ? 'or' : 'and';
  const results = (group.conditions || []).map((c) => (c.conditions ? evalQuery(c, values) : !!values[leafKey(c)]));
  return logic === 'or' ? results.some(Boolean) : results.every(Boolean);
}

function assertQueryEquivalent(query, built) {
  const leaves = new Set();
  collectLeaves(query, leaves);
  collectLeaves(built, leaves);
  const keys = [...leaves];
  for (let mask = 0; mask < (1 << keys.length); mask++) {
    const values = {};
    keys.forEach((key, i) => { values[key] = !!(mask & (1 << i)); });
    assert.equal(evalQuery(built, values), evalQuery(query, values), `boolean assignment ${mask}`);
  }
  for (const top of built.conditions) {
    if (top.conditions) {
      assert.ok(top.conditions.every((c) => !c.conditions), 'groups only contain rows');
    }
  }
}

test('a restored group deeper than the builder renders keeps its boolean meaning', async () => {
  const { data, settle } = await mountSearch();
  const query = {
    logic: 'and',
    conditions: [
      { logic: 'or', conditions: [
        { type: 'filename', op: 'contains', value: 'a' },
        { logic: 'and', conditions: [
          { type: 'ext', op: 'in', value: ['jpg'] },
          { type: 'date', op: 'gt', value: '2026-01-01' },
        ] },
      ] },
    ],
  };

  data.useHistory({ query });
  await settle(5);
  assertQueryEquivalent(query, JSON.parse(JSON.stringify(data.buildQuery())));
});

test('AND over nested OR groups preserves boolean equivalence via distribution', async () => {
  const { data, settle } = await mountSearch();
  const leaf = (value) => ({ type: 'filename', op: 'contains', value });
  const query = {
    logic: 'and',
    conditions: [{
      logic: 'and',
      conditions: [
        { logic: 'or', conditions: [leaf('a'), leaf('b')] },
        { logic: 'or', conditions: [leaf('c'), leaf('d')] },
      ],
    }],
  };

  data.useHistory({ query });
  await settle(5);
  assertQueryEquivalent(query, JSON.parse(JSON.stringify(data.buildQuery())));
});

test('deep history expansion enforces depth, term and row limits', async (t) => {
  const leaf = (value) => ({ type: 'filename', op: 'contains', value });
  let deep = leaf('x');
  for (let i = 0; i < 9; i++) deep = { logic: 'and', conditions: [deep] };
  const rowsChildren = [
    { logic: 'or', conditions: [leaf('a'), leaf('b')] },
    { logic: 'or', conditions: [leaf('c'), leaf('d')] },
  ];
  for (let i = 0; i < 128; i++) rowsChildren.push(leaf('v' + i));
  const cases = [
    ['depth', { logic: 'and', conditions: [deep] }],
    ['terms', {
      logic: 'and',
      conditions: [{
        logic: 'and',
        conditions: [{
          logic: 'or',
          conditions: Array.from({ length: 129 }, (_, i) => leaf('t' + i)),
        }],
      }],
    }],
    ['rows', { logic: 'and', conditions: [{ logic: 'and', conditions: rowsChildren }] }],
  ];

  for (const [name, query] of cases) {
    await t.test(name, async () => {
      const { data, searchRequests, toasts, settle } = await mountSearch();
      data.useHistory({ query });
      await settle(3);
      assert.equal(data.root.conditions.length, 0);
      assert.equal(searchRequests.length, 0);
      assert.equal(toasts.length, 1);
      assert.equal(toasts[0][1], 'error');
    });
  }
});

test('search requests use the page size published by schema', async () => {
  const { data, searchRequests } = await mountSearch({
    pagination: { default_page_size: 30, max_page_size: 100 },
  });
  data.root.conditions.push({ type: 'filename', op: 'contains', value: 'cat' });
  await data.doSearch(1);
  assert.equal(searchRequests.length, 1);
  assert.equal(searchRequests[0].page_size, 30);
});

test('restoreFromUrl triggers one search request and queryToSummary distinguishes logic and tag_value', async () => {
  const query = {
    logic: 'or',
    conditions: [
      { type: 'filename', op: 'contains', value: 'cat' },
      { type: 'tag_value', op: 'has', tag: '画师', value: 'A' },
    ],
  };
  const url = 'http://localhost/search?q=' + encodeURIComponent(JSON.stringify({ query, view: 'grid' }));
  const { root, data, sandbox, searchRequests } = await mountSearch({ url });

  assert.equal(searchRequests.length, 1, 'restoreFromUrl must issue exactly one search');
  assert.deepEqual(JSON.parse(JSON.stringify(searchRequests[0].query)), query);
  assert.equal(data.resultView, 'grid');

  const summary = sandbox.queryToSummary(query, data.schema);
  const andSummary = sandbox.queryToSummary({ ...query, logic: 'and' }, data.schema);
  assert.equal(sandbox.queryToSummary(query, null), summary, 'missing schema still formats operator labels');
  assert.ok(summary.includes('cat'));
  assert.ok(summary.includes('画师') && summary.includes('A'));
  assert.notEqual(summary, andSummary, 'OR and AND groups must summarize differently');
});
