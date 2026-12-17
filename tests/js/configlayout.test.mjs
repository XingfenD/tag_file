import assert from 'node:assert/strict';
import test from 'node:test';
import { fire, mountPage } from './helpers.mjs';

function rawField(key, value, extra = {}) {
  return {
    key, label: key, description: '', value_type: 'String', container: 'Single',
    default: value, unit: '', show_if: null, rules: [], value, has_value: true,
    invalid: false, invalid_reason: '', required: false,
    ...extra,
  };
}

async function mountConfig({ blocks = [], get, post } = {}) {
  const API = {
    get: get || (async (url) => (url === '/api/config/schema' ? { ok: true, blocks } : { ok: false })),
    post: post || (async () => ({ ok: true })),
    onError: () => {},
  };
  const mounted = await mountPage('pages/config/main.js', {
    core: ['utils.js', 'components.js', 'scrollspy.js'],
    fixture: 'config',
    xData: 'configPage()',
    stubs: { API },
  });
  await mounted.settle(5);
  return mounted;
}

function setInput(el, value) {
  el.value = value;
  fire(el, 'input');
}

test('unconditional-only blocks keep one entry per field', async () => {
  const { data } = await mountConfig();
  const boxes = [
    { key: 'a', value_type: 'String', container: 'Single', rules: [], value: '' },
    { key: 'b', value_type: 'Int', container: 'Single', rules: [], value: '1' },
  ].map((x) => data.buildField(x));
  const layout = data.buildLayout(boxes);
  assert.equal(layout.length, 2);
  assert.ok(layout.every((e) => !e.conditional && e.fields.length === 1));
});

test('dynamic array rows use the shared rules for local validation', async () => {
  const { data } = await mountConfig();
  const f = data.buildField({
    key: 'scan_exclude', label: '', description: '', value_type: 'String',
    container: 'DynamicArray', default: '[]', unit: '', show_if: null,
    rules: [{ kind: 'regex', role: 'validate', params: {}, message: '不是合法的正则表达式' }],
    value: '["(", "ok"]', has_value: false, invalid: false, invalid_reason: '', required: false,
  });

  assert.equal(f.widget, 'rows');

  const message = data.fieldError(f);
  assert.ok(message.includes('不是合法的正则表达式'), `fieldError = ${message}`);
  assert.match(message, /1/, 'error must name the offending row');
  assert.equal(data.rowInvalid(f, 1), false);
});

test('pattern rule validates arbitrary regex and leaves emptiness to required', async () => {
  const { data } = await mountConfig();
  const pat = {
    kind: 'pattern', role: 'validate',
    params: { pattern: '^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$' },
    message: 'invalid email',
  };
  const optional = data.buildField({
    key: 'contact', label: '', description: '', value_type: 'String',
    container: 'Single', default: '', unit: '', show_if: null,
    rules: [pat], value: '', has_value: false, invalid: false, invalid_reason: '', required: false,
  });
  assert.equal(data.fieldError(optional), '');
  optional.value = 'not-an-email';
  assert.equal(data.fieldError(optional), 'invalid email');
  optional.value = 'a@b.com';
  assert.equal(data.fieldError(optional), '');

  const required = data.buildField({
    key: 'contact_req', label: '', description: '', value_type: 'String',
    container: 'Single', default: '', unit: '', show_if: null,
    rules: [{ kind: 'required', role: 'validate', params: {}, message: 'empty' }, pat],
    value: '', has_value: false, invalid: false, invalid_reason: '', required: true,
  });
  assert.equal(data.fieldError(required), 'empty');
});

test('buildField derives widgets from container, rules and value_type', async () => {
  const { data } = await mountConfig();
  const mk = (extra) => data.buildField({
    key: 'k', label: '', description: '', value_type: 'String',
    container: 'Single', default: '', unit: '', show_if: null,
    rules: [], value: '', has_value: false, invalid: false, invalid_reason: '', required: false,
    ...extra,
  });

  assert.equal(mk({}).widget, 'input');
  assert.equal(mk({ value_type: 'Int', value: '1' }).widget, 'number');
  assert.equal(mk({ container: 'DynamicArray', value: '[]' }).widget, 'rows');
  assert.equal(mk({ rules: [{ kind: 'secret', role: 'behavior', params: {}, hint: 'set' }] }).widget, 'password');
  assert.equal(mk({
    rules: [{ kind: 'oneof', role: 'validate', params: { options: '[{"value":"a","label":"A"}]' } }],
  }).widget, 'select');
});

test('loadSchema clears stale load error while retrying an unloaded schema', async () => {
  let first = true;
  let resolveReq;
  const { root, data, settle } = await mountConfig({
    get: () => {
      if (first) {
        first = false;
        return Promise.resolve({ ok: false, msg: 'schema down' });
      }
      return new Promise((resolve) => { resolveReq = resolve; });
    },
  });
  assert.equal(data.schemaLoaded, false);
  assert.equal(data.schemaLoadError, 'schema down');
  data.schemaLoadError = 'previous error';
  await settle();

  fire(root.querySelector('.config-load-guard button'), 'click');
  assert.equal(data.schemaLoadError, '');

  resolveReq({ ok: true, blocks: [] });
  await settle(5);
  assert.equal(data.schemaLoaded, true);
  assert.equal(data.schemaLoadError, '');
});

test('saveAllDirty saves dirty groups in order and counts dirty fields', async () => {
  const blocks = [
    { id: 'a', title: 'A', order: 1, input_boxes: [rawField('k1', 'v1')] },
    { id: 'b', title: 'B', order: 2, input_boxes: [rawField('k2', 'v2')] },
    { id: 'c', title: 'C', order: 3, input_boxes: [rawField('k3', 'v3'), rawField('k4', 'v4')] },
  ];
  const posts = [];
  const { root, data, settle } = await mountConfig({
    get: async (url) => (url === '/api/config/schema'
      ? { ok: true, blocks: JSON.parse(JSON.stringify(blocks)) }
      : { ok: false }),
    post: async (url, payload) => {
      posts.push({ url, payload: JSON.parse(JSON.stringify(payload)) });
      const block = blocks.find((b) => b.id === payload.group);
      block.input_boxes.forEach((b) => {
        if (payload[b.key] !== undefined) b.value = payload[b.key];
      });
      return { ok: true, msg: '已保存' };
    },
  });

  const groupB = root.querySelector('#config-card-b');
  const groupC = root.querySelector('#config-card-c');
  setInput(groupB.querySelector('input'), 'changed-b');
  const cInputs = groupC.querySelectorAll('input');
  setInput(cInputs[0], 'changed-c1');
  setInput(cInputs[1], 'changed-c2');
  await settle();

  assert.equal(data.dirtyCount, 3);
  fire(root.querySelector('.config-dirty-bar button'), 'click');
  await settle(8);

  assert.deepEqual(posts.map((p) => p.payload.group), ['b', 'c']);
  assert.equal(posts[0].payload.k2, 'changed-b');
  assert.equal(posts[1].payload.k3, 'changed-c1');
  assert.equal(posts[1].payload.k4, 'changed-c2');
  assert.equal(data.dirtyCount, 0);

  posts.length = 0;
  fire(root.querySelector('.config-dirty-bar button'), 'click');
  await settle(5);
  assert.equal(posts.length, 0);
});

test('fieldDirty compares saved payload instead of touch flags', async () => {
  const { data } = await mountConfig();
  const num = data.buildField({
    key: 'n', label: 'n', value_type: 'Int', container: 'Single',
    default: '10', unit: '', show_if: null, rules: [], value: '10', has_value: true,
  });
  assert.equal(data.fieldDirty(num), false);
  data.touch(num);
  assert.equal(data.fieldDirty(num), false, 'touched but unchanged is not dirty');
  num.value = '11';
  assert.equal(data.fieldDirty(num), true);
  num.value = '10';
  assert.equal(data.fieldDirty(num), false, 'reverting to the saved value clears dirty');

  const secret = data.buildField({
    key: 's', label: 's', value_type: 'String', container: 'Single',
    default: '', unit: '', show_if: null, rules: [{ kind: 'secret', params: {} }], value: '', has_value: true,
  });
  assert.equal(data.fieldDirty(secret), false);
  secret.value = 'sk-new';
  assert.equal(data.fieldDirty(secret), true, 'typing a new secret is dirty');
});
