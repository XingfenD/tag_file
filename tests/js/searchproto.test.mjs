import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

// search.html 两个 qb-proto 原型渲染产物（partials 以全 token 参数渲染后的形状）的测试替身。
const PROTOS = {
  'qb-proto-tagsearch':
    '<div class="__QBOCLS__" style="position:relative" x-data="tagSearch({ __QBCFG__ })" @tag-selected="__QBPICK__">' +
    '<input class="__QBCLS__" x-model="value" placeholder="__QBPH__" autocomplete="off" data-path="__QBDP__" data-field="__QBDF__"' +
    ' :class="{\'tag-selected\': selectedId}" @input="render" @focus="render" @keydown="onKeydown">' +
    '<div class="dropdown" :class="{active: open}"><template x-for="(t, i) in filtered" :key="\'\' + t.id">' +
    '<div class="dropdown-item" :class="{highlighted: i === highlight}" @mouseover="highlight = i" @mousedown.prevent="select(t)">' +
    '<span x-text="t.path || t.name"></span> <small x-text="\' (\' + (t.cat || \'\') + \')\'"></small></div></template></div></div>',
  'qb-proto-selectmenu':
    '<div class="select-menu __QBCLS__" data-path="__QBDP__" data-field="__QBDF__" x-data="selectMenu({ __QBCFG__ })"' +
    ' @click.outside="close()" @keydown.escape.window="close()">' +
    '<button type="button" x-ref="trigger" class="select-menu-trigger" role="combobox"></button>' +
    '<div class="dropdown select-menu-list" :class="{active: open}" role="listbox" :id="listId">' +
    '<template x-for="(o, i) in options" :key="o.value"><div class="dropdown-item" role="option"></div></template></div></div>',
};

function loadSearchPage() {
  const listeners = {};
  const sandbox = loadCore(['utils.js'], {
    document: {
      addEventListener: (evt, fn) => { listeners[evt] = fn; },
      getElementById: (id) => (PROTOS[id] ? { innerHTML: PROTOS[id] } : null),
    },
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

test('builderHtml clones partial prototypes and leaves no marker tokens', () => {
  const obj = loadSearchPage();
  obj.root.conditions = [
    { type: 'tag', op: 'has' },
    { type: 'tag_value', op: 'has' },
    { type: 'filename', op: 'contains' },
    { type: 'size', op: 'gt' },
  ];
  const html = obj.builderHtml;
  // 原型独有的形状标记：克隆生效的判据（手写骨架字符串里没有）。
  assert.ok(html.includes('style="position:relative"'));
  // 行参数注入
  assert.ok(html.includes(`onRowTagPicked('0', $event.detail.name)`));
  assert.ok(html.includes(`data-path="2" data-field="value"`));
  assert.ok(html.includes('x-data="selectMenu({ options: () => typeOptions()'));
  assert.ok(html.includes(`rowUnit('3')`));
  // token 必须全部替换干净
  assert.ok(!html.includes('__QB'));
});

test('missing prototype nodes degrade to empty output instead of throwing', () => {
  const listeners = {};
  const sandbox = loadCore(['utils.js'], {
    document: {
      addEventListener: (evt, fn) => { listeners[evt] = fn; },
      getElementById: () => null,
    },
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
  const obj = factory.call(Object.create(null));
  obj.root.conditions = [{ type: 'tag', op: 'has' }, { type: 'size', op: 'gt' }];
  assert.doesNotThrow(() => obj.builderHtml);
});
