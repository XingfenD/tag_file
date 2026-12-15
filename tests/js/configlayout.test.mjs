import assert from 'node:assert/strict';
import test from 'node:test';
import { mountAlpine } from './helpers.mjs';
function mount() {
  return mountAlpine('pages/config/main.js', 'configPage', { core: ['utils.js'] }).obj;
}

/* 镜像 ai 块的声明形态：provider 枚举 + 三组条件字段（地址→模型→密钥，
   ollama 无密钥位）+ 两个无条件字段。 */
function aiBoxes() {
  const box = (key, extra = {}) => ({
    key, label: key, description: '', value_type: 'String', container: 'Single',
    default: '', unit: '', show_if: null, rules: [], value: '', has_value: false, invalid: false,
    invalid_reason: '', required: false, ...extra,
  });
  const cond = (key, equals, extra = {}) =>
    box(key, { show_if: { key: 'ai_provider', equals }, ...extra });
  return [
    box('ai_provider', { value: 'ollama', required: true }),
    cond('ollama_url', 'ollama', { required: true }),
    cond('ollama_model', 'ollama'),
    cond('ai_openai_url', 'openai', { required: true }),
    cond('ai_openai_model', 'openai'),
    cond('ai_openai_api_key', 'openai'),
    cond('ai_anthropic_url', 'anthropic', { required: true }),
    cond('ai_anthropic_model', 'anthropic'),
    cond('ai_anthropic_api_key', 'anthropic'),
    box('ai_frame_interval', { required: true }),
    box('ai_max_frames', { required: true }),
  ];
}

function buildGroup(m, provider) {
  const boxes = aiBoxes().map((x) => m.buildField(x));
  boxes[0].value = provider;
  return { id: 'ai', input_boxes: boxes, layout: m.buildLayout(boxes) };
}

test('buildLayout slots conditional fields by per-provider ordinal', () => {
  const m = mount();
  const g = buildGroup(m, 'ollama');
  // provider + 3 个槽 + 2 个无条件字段
  assert.equal(g.layout.length, 6);
  assert.equal(g.layout[0].fields.map((f) => f.key).join('|'), 'ai_provider');
  assert.equal(g.layout[0].conditional, false);
  assert.equal(g.layout[1].fields.map((f) => f.key).join('|'),
    'ollama_url|ai_openai_url|ai_anthropic_url');
  assert.equal(g.layout[2].fields.map((f) => f.key).join('|'),
    'ollama_model|ai_openai_model|ai_anthropic_model');
  // ollama 缺密钥位：第三槽只有两个候选
  assert.equal(g.layout[3].fields.map((f) => f.key).join('|'),
    'ai_openai_api_key|ai_anthropic_api_key');
  assert.equal(g.layout[3].conditional, true);
  assert.equal(g.layout[4].fields.map((f) => f.key).join('|'), 'ai_frame_interval');
  assert.equal(g.layout[5].fields.map((f) => f.key).join('|'), 'ai_max_frames');
});

test('switching provider swaps fields in place; empty slot reports invisible', () => {
  const m = mount();
  const g = buildGroup(m, 'ollama');
  const keysOf = () => g.layout.map((e) => e.fields.map((f) => f.key).join('|')).join('\n');
  const before = keysOf();

  assert.equal(m.slotVisible(g.layout[1], g), true);
  assert.equal(m.slotVisible(g.layout[3], g), false); // ollama 无密钥位 → 整槽收起

  g.input_boxes[0].value = 'openai';
  assert.equal(keysOf(), before); // 槽结构不随切换变化
  assert.equal(m.slotVisible(g.layout[3], g), true);
  assert.equal(m.fieldVisible(g.layout[1].fields[0], g), false); // ollama_url 让位
  assert.equal(m.fieldVisible(g.layout[1].fields[1], g), true);  // openai_url 原位顶上

  g.input_boxes[0].value = 'anthropic';
  assert.equal(keysOf(), before);
  assert.equal(m.fieldVisible(g.layout[2].fields[2], g), true);
});

test('buildField passes the backend required flag through', () => {
  const m = mount();
  const g = buildGroup(m, 'ollama');
  const byKey = Object.fromEntries(g.input_boxes.map((f) => [f.key, f]));
  assert.equal(byKey.ollama_url.required, true);
  assert.equal(byKey.ollama_model.required, false);
  assert.equal(byKey.ai_provider.required, true);
  assert.equal(byKey.ai_frame_interval.required, true);
});

test('unconditional-only blocks keep one entry per field', () => {
  const m = mount();
  const boxes = [
    { key: 'a', value_type: 'String', container: 'Single', rules: [], value: '' },
    { key: 'b', value_type: 'Int', container: 'Single', rules: [], value: '1' },
  ].map((x) => m.buildField(x));
  const layout = m.buildLayout(boxes);
  assert.equal(layout.length, 2);
  assert.ok(layout.every((e) => !e.conditional && e.fields.length === 1));
});
test('dynamic array rows use the shared rules for local validation', () => {
  const m = mount();
  const f = m.buildField({
    key: 'scan_exclude', label: '', description: '', value_type: 'String',
    container: 'DynamicArray', default: '[]', unit: '', show_if: null,
    rules: [{ kind: 'regex', role: 'validate', params: {}, message: '不是合法的正则表达式' }],
    value: '["(", "ok"]', has_value: false, invalid: false, invalid_reason: '', required: false,
  });

  assert.equal(f.widget, 'rows');
  // 校验消息来自规则本身，并点名出错的那一行。
  const message = m.fieldError(f);
  assert.ok(message.includes('不是合法的正则表达式'), `fieldError = ${message}`);
  assert.match(message, /1/, 'error must name the offending row');
  assert.equal(m.rowInvalid(f, 1), false);
});

test('pattern rule validates arbitrary regex and leaves emptiness to required', () => {
  const m = mount();
  const pat = {
    kind: 'pattern', role: 'validate',
    params: { pattern: '^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$' },
    message: 'invalid email',
  };
  const optional = m.buildField({
    key: 'contact', label: '', description: '', value_type: 'String',
    container: 'Single', default: '', unit: '', show_if: null,
    rules: [pat], value: '', has_value: false, invalid: false, invalid_reason: '', required: false,
  });
  assert.equal(m.fieldError(optional), '');
  optional.value = 'not-an-email';
  assert.equal(m.fieldError(optional), 'invalid email');
  optional.value = 'a@b.com';
  assert.equal(m.fieldError(optional), '');

  const required = m.buildField({
    key: 'contact_req', label: '', description: '', value_type: 'String',
    container: 'Single', default: '', unit: '', show_if: null,
    rules: [{ kind: 'required', role: 'validate', params: {}, message: 'empty' }, pat],
    value: '', has_value: false, invalid: false, invalid_reason: '', required: true,
  });
  assert.equal(m.fieldError(required), 'empty');
});

test('buildField derives widgets from container, rules and value_type', () => {
  const m = mount();
  const mk = (extra) => m.buildField({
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
  let resolveReq;
  const { obj } = mountAlpine('pages/config/main.js', 'configPage', {
    stubs: {
      API: {
        get: () => new Promise((r) => { resolveReq = r; }),
        onError: () => {},
      },
    },
  });
  obj.schemaLoaded = false;
  obj.schemaLoadError = 'previous error';
  obj.$nextTick = () => {};

  const pending = obj.loadSchema();
  assert.equal(obj.schemaLoadError, '');

  resolveReq({ ok: true, blocks: [] });
  await pending;
  assert.equal(obj.schemaLoaded, true);
  assert.equal(obj.schemaLoadError, '');
});

// 全部保存：只串行保存脏组，脏字段计数按字段粒度统计。
test('saveAllDirty saves dirty groups in order and counts dirty fields', async () => {
  const obj = mount();
  const box = (key, value, extra = {}) => obj.buildField({
    key, label: key, value_type: 'String', container: 'Single',
    default: value, unit: '', show_if: null, rules: [], value, has_value: true, ...extra,
  });
  obj.blocks = [
    { id: 'a', input_boxes: [box('k1', 'v1')] },
    { id: 'b', input_boxes: [box('k2', 'v2')] },
    { id: 'c', input_boxes: [box('k3', 'v3'), box('k4', 'v4')] },
  ];
  obj.blocks[1].input_boxes[0].value = 'changed';
  obj.blocks[2].input_boxes[0].value = 'changed';
  obj.blocks[2].input_boxes[1].value = 'changed';
  const saved = [];
  obj.saveGroup = (g) => { saved.push(g.id); return Promise.resolve(); };

  assert.equal(obj.dirtyCount(), 3);
  await obj.saveAllDirty();
  assert.deepEqual(saved, ['b', 'c']);

  saved.length = 0;
  obj.blocks.forEach((g) => g.input_boxes.forEach((f) => { f.value = f.savedPayload; }));
  assert.equal(obj.dirtyCount(), 0);
  await obj.saveAllDirty();
  assert.deepEqual(saved, []);
});

// 脏判定按保存形态比对：碰过但值没变不算脏，改回原值即脱脏，secret 非空输入才算改动。
test('fieldDirty compares saved payload instead of touch flags', () => {
  const obj = mount();
  const num = obj.buildField({
    key: 'n', label: 'n', value_type: 'Int', container: 'Single',
    default: '10', unit: '', show_if: null, rules: [], value: '10', has_value: true,
  });
  assert.equal(obj.fieldDirty(num), false);
  obj.touch(num);
  assert.equal(obj.fieldDirty(num), false, 'touched but unchanged is not dirty');
  num.value = '11';
  assert.equal(obj.fieldDirty(num), true);
  num.value = '10';
  assert.equal(obj.fieldDirty(num), false, 'reverting to the saved value clears dirty');

  const secret = obj.buildField({
    key: 's', label: 's', value_type: 'String', container: 'Single',
    default: '', unit: '', show_if: null, rules: [{ kind: 'secret', params: {} }], value: '', has_value: true,
  });
  assert.equal(obj.fieldDirty(secret), false);
  secret.value = 'sk-new';
  assert.equal(obj.fieldDirty(secret), true, 'typing a new secret is dirty');
});
