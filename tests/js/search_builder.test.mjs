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

async function pickMenu(menu, index, settle) {
  fire(menu.querySelector('.select-menu-trigger'), 'click');
  await settle();
  const option = menu.querySelectorAll('.select-menu-list .dropdown-item')[index];
  assert.ok(option, `菜单里应有第 ${index} 个选项`);
  fire(option, 'click');
  await settle();
}

function removeRowButton(row) {
  return Array.from(row.children).find((el) => el.tagName === 'BUTTON');
}

function topRows(root) {
  return Array.from(root.querySelectorAll('#query-builder .qb-row'))
    .filter((row) => !row.closest('.qb-group'));
}

function groupRows(group) {
  return Array.from(group.querySelectorAll('.qb-row'));
}

function groups(root) {
  return Array.from(root.querySelectorAll('.qb-group'));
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
  const addInGroup = groupEl.querySelector('.qb-actions button');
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

  const inputs = Array.from(root.querySelectorAll('.qb-val-name'));
  setInput(inputs[0], 'first');
  setInput(inputs[1], 'second');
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
  const toggle = groups(root)[0].querySelector('.qb-logic-toggle');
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
  setInput(rows[0].querySelector('.qb-val-name'), '  report  ');
  setInput(rows[1].querySelector('.qb-val-name'), '   ');
  await pickMenu(rows[2].querySelector('.qb-type'), 4, settle);
  setInput(topRows(root)[2].querySelector('.qb-val-ext'), 'jpg, png, ');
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
  await pickMenu(rowEl.querySelector('.qb-type'), 2, settle);

  setInput(rowEl.querySelector('.qb-val-input'), 'only-value');
  await settle();
  assert.equal(data.buildQuery().conditions.length, 0);

  setInput(rowEl.querySelector('.qb-tag-input'), '画师');
  await settle();
  const cond = data.buildQuery().conditions[0];
  assert.equal(cond.tag, '画师');
  assert.equal(cond.value, 'only-value');
});

test('tag_value value autocomplete merges same-name tag presets and writes picked value', async () => {
  const tags = [
    { id: 1, name: '画师', path: '画师' },
    { id: 2, name: '画师', path: '别名/画师' },
  ];
  const { root, data, settle, valuesRequests } = await mountSearch({
    tags,
    values: {
      1: [{ id: 11, value: 'A' }],
      2: [{ id: 12, value: 'A' }, { id: 13, value: 'B' }],
    },
  });
  await addCondition(root, settle);
  const rowEl = topRows(root)[0];
  await pickMenu(rowEl.querySelector('.qb-type'), 2, settle);

  setInput(rowEl.querySelector('.qb-tag-input'), '画师');
  await settle();
  const valueInput = rowEl.querySelector('.qb-val-input.qb-val-short');
  fire(valueInput, 'focus');
  await settle(5);

  assert.equal(valuesRequests.length, 1);
  assert.equal(new URL(valuesRequests[0], 'http://localhost').searchParams.get('ids'), '1,2');
  const list = rowEl.querySelector('#' + valueInput.getAttribute('aria-controls'));
  const labels = Array.from(list.querySelectorAll('.dropdown-item')).map((el) => el.textContent.trim());
  assert.deepEqual(labels, ['A', 'B']);

  keydown(valueInput, 'ArrowDown');
  await settle();
  const enter = keydown(valueInput, 'Enter');
  await settle();
  assert.equal(enter.defaultPrevented, true);
  assert.equal(valueInput.value, 'A');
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
  await pickMenu(rowEl.querySelector('.qb-type'), 2, settle);
  setInput(rowEl.querySelector('.qb-tag-input'), '画师');
  await settle();

  const valueInput = rowEl.querySelector('.qb-val-input.qb-val-short');
  fire(valueInput, 'focus');
  await settle(5);
  assert.equal(valuesRequests.length, 1);
  const list = rowEl.querySelector('#' + valueInput.getAttribute('aria-controls'));
  assert.equal(list.classList.contains('active'), false);

  setInput(valueInput, 'custom');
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
  await pickMenu(rowEl.querySelector('.qb-type'), 2, settle);
  setInput(rowEl.querySelector('.qb-tag-input'), '画师');
  await settle();

  const valueInput = rowEl.querySelector('.qb-val-input.qb-val-short');
  fire(valueInput, 'focus');
  await settle(5);
  assert.equal(valuesRequests.length, 1);
  assert.equal(toasts.at(-1)[1], 'error');
  const list = rowEl.querySelector('#' + valueInput.getAttribute('aria-controls'));
  assert.equal(list.classList.contains('active'), true);

  fire(valueInput, 'blur');
  fire(valueInput, 'focus');
  await settle(5);
  assert.equal(valuesRequests.length, 2);
  assert.deepEqual(Array.from(list.querySelectorAll('.dropdown-item')).map((el) => el.textContent.trim()), ['A']);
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
    await pickMenu(rowEl.querySelector('.qb-type'), 2, settle);
    setInput(rowEl.querySelector('.qb-tag-input'), '画师');
  }
  await settle();

  const valueInputs = rows.map((rowEl) => rowEl.querySelector('.qb-val-input.qb-val-short'));
  fire(valueInputs[0], 'focus');
  fire(valueInputs[1], 'focus');
  await settle(5);

  assert.equal(valuesRequests.length, 1);
  for (const rowEl of rows) {
    const valueInput = rowEl.querySelector('.qb-val-input.qb-val-short');
    const list = rowEl.querySelector('#' + valueInput.getAttribute('aria-controls'));
    assert.deepEqual(Array.from(list.querySelectorAll('.dropdown-item')).map((el) => el.textContent.trim()), ['A']);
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
    await pickMenu(rowEl.querySelector('.qb-type'), 2, settle);
    setInput(rowEl.querySelector('.qb-tag-input'), '画师');
    await settle();

    const valueInput = rowEl.querySelector('.qb-val-input.qb-val-short');
    fire(valueInput, 'focus');
    await settle(5);
    assert.equal(tagRequests.length, 1);
    assert.equal(valuesRequests.length, 0);
    assert.equal(toasts.at(-1)[1], 'error');

    fire(valueInput, 'blur');
    fire(valueInput, 'focus');
    await settle(5);
    assert.equal(tagRequests.length, 2);
    assert.equal(valuesRequests.length, 1);
    const list = rowEl.querySelector('#' + valueInput.getAttribute('aria-controls'));
    assert.deepEqual(Array.from(list.querySelectorAll('.dropdown-item')).map((el) => el.textContent.trim()), ['A']);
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
  await pickMenu(rowEl.querySelector('.qb-type'), 2, settle);
  setInput(rowEl.querySelector('.qb-tag-input'), 'constructor');
  await settle();

  const valueInput = rowEl.querySelector('.qb-val-input.qb-val-short');
  fire(valueInput, 'focus');
  await settle(5);
  assert.equal(valuesRequests.length, 1);
  const list = rowEl.querySelector('#' + valueInput.getAttribute('aria-controls'));
  assert.deepEqual(
    Array.from(list.querySelectorAll('.dropdown-item')).map((el) => el.textContent.trim()),
    ['constructor', '__proto__', 'toString', 'A'],
  );
});

test('size row uses the 1 MB default the controls show', async () => {
  const { root, data, settle } = await mountSearch();
  await addCondition(root, settle);
  const rowEl = topRows(root)[0];
  await pickMenu(rowEl.querySelector('.qb-type'), 3, settle);

  assert.equal(data.buildQuery().conditions[0].value, 1048576);

  const num = rowEl.querySelector('.qb-val-number');
  setInput(num, '5');
  await settle();
  assert.equal(data.buildQuery().conditions[0].value, 5242880);

  setInput(num, '0');
  await settle();
  const zero = data.buildQuery().conditions[0];
  assert.ok(zero, 'size 0 must stay a condition');
  assert.equal(zero.value, 0);

  setInput(num, '2');
  await pickMenu(rowEl.querySelector('.qb-val-unit'), 1, settle);
  assert.equal(data.buildQuery().conditions[0].value, 2048);
});

test('groups round-trip through buildQuery and empty groups disappear', async () => {
  const { root, data, settle } = await mountSearch();
  await addCondition(root, settle);
  setInput(topRows(root)[0].querySelector('.qb-val-name'), 'report');
  await settle();

  await addGroup(root, settle);
  const firstGroup = groups(root)[0];
  await pickMenu(firstGroup.querySelector('.qb-row .qb-type'), 4, settle);
  setInput(firstGroup.querySelector('.qb-val-ext'), 'jpg');
  await settle();

  await addGroup(root, settle);
  assert.equal(data.root.conditions.length, 3);
  const secondGroup = groups(root)[1];
  fire(removeRowButton(secondGroup.querySelector('.qb-row')), 'click');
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
  assert.equal(root.querySelector('.qb-val-number').value, '1');
  assert.equal(root.querySelector('.qb-val-name').value, 'log');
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
  assert.equal(root.querySelector('#result-view-toggle button:nth-child(2)').classList.contains('active'), true);

  const summary = sandbox.queryToSummary(query, data.schema);
  const andSummary = sandbox.queryToSummary({ ...query, logic: 'and' }, data.schema);
  assert.equal(sandbox.queryToSummary(query, null), summary, 'missing schema still formats operator labels');
  assert.ok(summary.includes('cat'));
  assert.ok(summary.includes('画师') && summary.includes('A'));
  assert.notEqual(summary, andSummary, 'OR and AND groups must summarize differently');
});
