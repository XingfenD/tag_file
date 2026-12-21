import assert from 'node:assert/strict';
import test from 'node:test';
import { fire, keydown, loadCore, mountPage } from './helpers.mjs';

const tag = (id, name, cid = 1) => ({ tag: { id, name, path: name, cid } });

function mountTagPage({ tree = [] } = {}) {
  const API = {
    get: async (url) => {
      if (url === '/api/categories') return { ok: true, items: [{ id: 1, name: 'c' }] };
      if (url.startsWith('/api/tags/values/batch')) return { ok: true, values: {} };
      if (url.startsWith('/api/tags?')) return { ok: true, view: 'tree', tree };
      throw new Error('unexpected request ' + url);
    },
    loadAllTagsSafe: async () => [],
    put: async () => ({ ok: true }),
    post: async () => ({ ok: true }),
    del: async () => ({ ok: true }),
  };
  return mountPage(['pages/tag/tree-model.js', 'pages/tag/tree-renderer.js', 'pages/tag/tag-data.js', 'pages/tag/main.js'], {
    core: ['utils.js', 'paged.js', 'components.js', 'stores.js'],
    fixture: 'tag',
    xData: 'tagPage()',
    stubs: { API, createTargetDrag: () => ({ destroy() {} }) },
  });
}

function field(root) {
  return {
    input: root.querySelector('#parent_tag_select'),
    dropdown: root.querySelector('#parent-tag-dropdown'),
  };
}

const items = (dropdown) => Array.from(dropdown.querySelectorAll('.dropdown-item'));
const highlighted = (dropdown) => items(dropdown).findIndex((el) => el.classList.contains('highlighted'));

function mountAutocompleteField({
  model = 'value',
  idModel = '',
  options = '',
  source = '',
  sourceArg = '',
  resetModel = '',
  emptyText = '',
  errorText = '',
  limit = '',
  selectFirst = 'false',
  directoryOnly = false,
  initial = {},
} = {}) {
  const toasts = [];
  const sourceCalls = [];
  const outer = {
    value: initial.value || '',
    pickedId: initial.pickedId || '',
    reset: initial.reset || 0,
    tag: initial.tag || '',
    staticOptions: initial.staticOptions || [],
    picked: [],
    source: null,
    pick: function(detail) { this.picked.push(detail); },
  };
  if (initial.source) {
    outer.source = function(arg) {
      sourceCalls.push(arg);
      return initial.source(arg);
    };
  }

  const mounted = mountPage([], {
    core: ['utils.js', 'components.js'],
    xData: '__autocompleteOuter()',
    globals: { __autocompleteOuter: () => outer },
    stubs: { showToast: (msg, type) => toasts.push([msg, type]) },
    build: (doc) => {
      const root = doc.createElement('div');
      root.setAttribute('x-data', '__autocompleteOuter()');
      const field = doc.createElement('div');
      field.setAttribute('x-data', 'autocompleteField');
      const data = {
        model,
        idModel,
        options,
        source,
        sourceArg,
        resetModel,
        emptyText,
        errorText,
        limit: limit ? String(limit) : '',
        selectFirstOnEnter: selectFirst,
        pickMethod: 'pick',
        dropdownId: initial.dropdownId || '',
        directoryOnly: directoryOnly ? 'true' : '',
      };
      for (const [key, val] of Object.entries(data)) {
        if (val !== '') field.dataset[key] = val;
      }

      const input = doc.createElement('input');
      const inputAttrs = {
        'x-model': 'value',
        autocomplete: 'off',
        role: 'combobox',
        'aria-autocomplete': 'list',
        'aria-haspopup': 'listbox',
        ':placeholder': 'placeholderText',
        ':aria-expanded': "panelVisible ? 'true' : 'false'",
        ':aria-controls': 'listId',
        ':aria-activedescendant': "open && highlight >= 0 && filtered[highlight] ? optionId(highlight) : null",
        '@input': 'onInput($event)',
        '@focus': 'onFocus()',
        '@blur': 'close()',
        '@keydown': 'onKeydown($event)',
      };
      for (const [key, val] of Object.entries(inputAttrs)) input.setAttribute(key, val);

      const list = doc.createElement('div');
      list.className = 'dropdown glass glass--pop';
      list.setAttribute('role', 'listbox');
      list.setAttribute(':id', 'listId');
      list.setAttribute(':class', "{active: panelVisible}");
      list.setAttribute('@dropdown-close', 'close(); $event.preventDefault()');

      const skel = doc.createElement('div');
      skel.className = 'skel skel-dropdown';
      skel.setAttribute('x-show', 'loading');
      list.appendChild(skel);

      const error = doc.createElement('div');
      error.className = 'dropdown-empty';
      error.setAttribute('x-show', '!loading && !!error && !!errorText');
      error.setAttribute('x-text', 'error || errorText');
      list.appendChild(error);

      const empty = doc.createElement('div');
      empty.className = 'dropdown-empty';
      empty.setAttribute('x-show', '!loading && !error && filtered.length === 0 && !!emptyText');
      empty.setAttribute('x-text', 'emptyText');
      list.appendChild(empty);

      const tpl = doc.createElement('template');
      tpl.setAttribute('x-for', '(o, i) in filtered');
      tpl.setAttribute(':key', 'optionKey(o, i)');
      const item = doc.createElement('div');
      item.className = 'dropdown-item';
      item.setAttribute('role', 'option');
      item.setAttribute(':id', 'optionId(i)');
      item.setAttribute(':class', '{highlighted: i === highlight}');
      item.setAttribute(':aria-selected', "i === highlight ? 'true' : 'false'");
      item.setAttribute('@mouseover', 'highlight = i');
      item.setAttribute('@mousedown.prevent', 'select(o)');
      item.setAttribute('x-text', 'o.label');
      tpl.content.appendChild(item);

      field.appendChild(input);
      field.appendChild(list);
      list.appendChild(tpl);
      root.appendChild(field);
      return root;
    },
  });

  return mounted.then((m) => ({ ...m, toasts, sourceCalls }));
}

const optionItems = (root) => Array.from(root.querySelectorAll('.dropdown-item'));
const visibleOptionLabels = (root) => optionItems(root)
  .filter((el) => el.closest('.dropdown').classList.contains('active'))
  .map((el) => el.textContent.trim());
const fieldInput = (root) => root.querySelector('input[role="combobox"]');
const fieldList = (root) => root.querySelector('[role="listbox"]');

test('suggestStep wraps in both directions and no-ops on empty', () => {
  const s = loadCore(['components.js'], { document: { addEventListener: () => {} } });
  assert.equal(s.suggestStep(-1, 3, 1), 0);
  assert.equal(s.suggestStep(0, 3, -1), 2);
  assert.equal(s.suggestStep(2, 3, 1), 0);
  assert.equal(s.suggestStep(-1, 0, 1), -1);
});

test('creating dropdown instances registers no window listeners', async () => {
  const { sandbox, settle } = await mountTagPage();
  const added = [];
  const orig = sandbox.addEventListener.bind(sandbox);
  sandbox.addEventListener = (type, fn, opts) => { added.push(type); return orig(type, fn, opts); };

  for (let i = 0; i < 5; i++) {
    for (const name of ['tagSearch', 'selectMenu']) {
      const el = sandbox.document.createElement('div');
      el.setAttribute('x-data', name);
      sandbox.document.body.appendChild(el);
    }
  }
  await settle();

  assert.deepEqual(added, []);
});

test('tagSearch arrow keys open the list and wrap the highlight', async () => {
  const { root, data, settle } = await mountTagPage({ tree: [tag(1, 'tag0'), tag(2, 'tag1')] });
  const { input, dropdown } = field(root);
  data.addParent = 'tag';
  await settle();

  assert.equal(dropdown.classList.contains('active'), false);
  let ev = keydown(input, 'ArrowDown');
  assert.equal(ev.defaultPrevented, true);
  await settle();
  assert.equal(dropdown.classList.contains('active'), true);
  assert.equal(highlighted(dropdown), 0);

  keydown(input, 'ArrowDown');
  await settle();
  assert.equal(highlighted(dropdown), 1);
  keydown(input, 'ArrowDown');
  await settle();
  assert.equal(highlighted(dropdown), 0);
  keydown(input, 'ArrowUp');
  await settle();
  assert.equal(highlighted(dropdown), 1);
});

test('tagSearch Enter with no highlight picks the first item', async () => {
  const { root, data, settle } = await mountTagPage({ tree: [tag(1, 'tag0'), tag(2, 'tag1')] });
  const { input, dropdown } = field(root);
  input.value = 'tag';
  fire(input, 'input');
  await settle();
  assert.equal(highlighted(dropdown), -1);

  const ev = keydown(input, 'Enter');
  await settle();

  assert.equal(ev.defaultPrevented, true);
  assert.equal(input.value, 'tag0');
  assert.equal(data.addParent, 'tag0');
  assert.equal(data.addParentId, 1);
  assert.equal(input.classList.contains('tag-selected'), true);
  assert.equal(dropdown.classList.contains('active'), false);
});

test('tagSearch Escape closes and resets', async () => {
  const { root, settle } = await mountTagPage({ tree: [tag(1, 'tag0'), tag(2, 'tag1')] });
  const { input, dropdown } = field(root);
  input.value = 'tag';
  fire(input, 'input');
  await settle();
  keydown(input, 'ArrowDown');
  await settle();
  assert.equal(highlighted(dropdown), 0);

  keydown(input, 'Escape');
  await settle();

  assert.equal(dropdown.classList.contains('active'), false);
  assert.equal(highlighted(dropdown), -1);
});

test('tagSearch Escape is consumed by the open list and bubbles when closed', async () => {
  const { root, settle } = await mountTagPage({ tree: [tag(1, 'tag0'), tag(2, 'tag1')] });
  const { input, dropdown } = field(root);
  input.value = 'tag';
  fire(input, 'input');
  await settle();

  let reached = 0;
  const onDoc = () => { reached++; };
  root.ownerDocument.addEventListener('keydown', onDoc);

  keydown(input, 'Escape');
  await settle();
  assert.equal(dropdown.classList.contains('active'), false);
  assert.equal(reached, 0, '列表开着时 Esc 不外泄');

  keydown(input, 'Escape');
  await settle();
  assert.equal(reached, 1, '列表已关时 Esc 继续冒泡');

  root.ownerDocument.removeEventListener('keydown', onDoc);
});

test('autocompleteField filters and limits normalized options and shows empty text only when configured', async () => {
  const { root, settle } = await mountAutocompleteField({
    options: 'staticOptions',
    emptyText: '无匹配',
    limit: 2,
    initial: {
      staticOptions: ['alpha', { id: 2, name: 'Beta', path: 'dir/Beta' }, { value: 'gamma', label: 'Gamma' }],
    },
  });
  const input = fieldInput(root);
  const list = fieldList(root);

  fire(input, 'focus');
  await settle();
  assert.equal(list.classList.contains('active'), true);
  assert.deepEqual(visibleOptionLabels(root), ['alpha', 'dir/Beta']);

  input.value = 'bet';
  fire(input, 'input');
  await settle();
  assert.deepEqual(visibleOptionLabels(root), ['dir/Beta']);

  input.value = 'zzz';
  fire(input, 'input');
  await settle();
  assert.equal(list.classList.contains('active'), true);
  const emptyRow = list.querySelectorAll('.dropdown-empty')[1];
  assert.ok(emptyRow.textContent.trim().length > 0);

  const second = await mountAutocompleteField({ options: 'staticOptions', initial: { staticOptions: ['alpha'] } });
  const input2 = fieldInput(second.root);
  fire(input2, 'focus');
  await second.settle();
  input2.value = 'zzz';
  fire(input2, 'input');
  await second.settle();
  assert.equal(fieldList(second.root).classList.contains('active'), false);
});

test('autocompleteField loads async source once per source arg and retries after failure', async () => {
  let mode = 'pending';
  let release;
  const pending = new Promise((resolve) => { release = resolve; });
  let failFirst = true;
  const { root, data, settle, toasts, sourceCalls } = await mountAutocompleteField({
    source: 'source',
    sourceArg: 'tag',
    emptyText: '无匹配',
    errorText: '加载失败',
    initial: {
      source: async () => {
        if (mode === 'pending') return pending;
        if (failFirst) {
          failFirst = false;
          return { ok: false, msg: 'boom' };
        }
        return { ok: true, options: ['one', 'two'] };
      },
    },
  });
  const input = fieldInput(root);
  const list = fieldList(root);

  fire(input, 'focus');
  await new Promise((r) => setTimeout(r, 25));
  await settle();
  assert.equal(sourceCalls.length, 1);
  assert.equal(list.querySelector('.skel').style.display, '');

  release({ ok: true, options: ['one', 'two'] });
  await settle();
  assert.deepEqual(visibleOptionLabels(root), ['one', 'two']);

  fire(input, 'blur');
  fire(input, 'focus');
  await settle();
  assert.equal(sourceCalls.length, 1, 'cached source result is reused');

  mode = 'fail';
  data.tag = 'changed';
  await settle();
  fire(input, 'focus');
  await settle();
  assert.equal(sourceCalls.length, 2);
  assert.equal(toasts.at(-1)[1], 'error');
  const errorRow = list.querySelectorAll('.dropdown-empty')[0];
  assert.ok(errorRow.textContent.includes('boom'));

  fire(input, 'blur');
  fire(input, 'focus');
  await settle();
  assert.equal(sourceCalls.length, 3);
  assert.deepEqual(visibleOptionLabels(root), ['one', 'two']);
});

test('autocompleteField ignores stale source responses and does not reopen after blur', async () => {
  const gates = {};
  const { root, data, settle, sourceCalls } = await mountAutocompleteField({
    source: 'source',
    sourceArg: 'tag',
    initial: {
      source: (arg) => new Promise((resolve) => { gates[arg] = resolve; }),
    },
  });
  const input = fieldInput(root);
  const list = fieldList(root);

  data.tag = 'first';
  await settle();
  fire(input, 'focus');
  await settle();
  assert.deepEqual(sourceCalls, ['first']);

  data.tag = 'second';
  await settle();
  fire(input, 'focus');
  await settle();
  assert.deepEqual(sourceCalls, ['first', 'second']);

  gates.second({ ok: true, options: ['second-option'] });
  await settle();
  gates.first({ ok: true, options: ['first-option'] });
  await settle();
  assert.deepEqual(visibleOptionLabels(root), ['second-option']);

  fire(input, 'blur');
  data.tag = 'third';
  await settle();
  fire(input, 'focus');
  await settle();
  fire(input, 'blur');
  gates.third({ ok: true, options: ['third-option'] });
  await settle();
  assert.equal(list.classList.contains('active'), false);
});

test('autocompleteField keyboard, ARIA, selection, manual input and reset contracts hold', async () => {
  const { root, data, doc, settle } = await mountAutocompleteField({
    idModel: 'pickedId',
    options: 'staticOptions',
    resetModel: 'reset',
    selectFirst: 'false',
    initial: { staticOptions: [{ id: 7, name: 'Beta' }, { value: 'gamma', label: 'Gamma' }] },
  });
  const input = fieldInput(root);
  const list = fieldList(root);

  fire(input, 'focus');
  await settle();
  assert.equal(input.getAttribute('aria-expanded'), 'true');
  assert.equal(input.getAttribute('aria-controls'), list.id);
  assert.equal(list.getAttribute('role'), 'listbox');

  keydown(input, 'ArrowDown');
  await settle();
  const first = list.querySelector('.dropdown-item');
  assert.equal(first.classList.contains('highlighted'), true);
  assert.equal(input.getAttribute('aria-activedescendant'), first.id);
  assert.equal(first.getAttribute('aria-selected'), 'true');

  const enter = keydown(input, 'Enter');
  await settle();
  assert.equal(enter.defaultPrevented, true);
  assert.equal(data.value, 'Beta');
  assert.equal(data.pickedId, '7');
  assert.equal(data.picked[0].value, '7');
  assert.equal(data.picked[0].label, 'Beta');
  assert.equal(data.picked[0].option.name, 'Beta');
  assert.equal(list.classList.contains('active'), false);

  input.value = 'manual';
  fire(input, 'input');
  await settle();
  assert.equal(data.value, 'manual');
  assert.equal(data.pickedId, '');

  input.value = 'ga';
  fire(input, 'input');
  await settle();
  assert.equal(list.classList.contains('active'), true);
  const esc = keydown(input, 'Escape');
  assert.equal(esc.defaultPrevented, false);
  await settle();
  assert.equal(list.classList.contains('active'), false);

  fire(input, 'focus');
  await settle();
  const bare = keydown(input, 'Enter');
  assert.equal(bare.defaultPrevented, false, 'no highlight and selectFirst false leaves Enter alone');

  data.reset += 1;
  await settle();
  assert.equal(data.value, '');
  assert.equal(data.pickedId, '');
  assert.equal(list.classList.contains('active'), false);
});

test('autocompleteField skips keydown handling during IME composition', async () => {
  const { root, settle } = await mountAutocompleteField({
    options: 'staticOptions',
    initial: { staticOptions: ['alpha', 'beta'] },
  });
  const input = fieldInput(root);
  const list = fieldList(root);
  fire(input, 'focus');
  await settle();

  const composing = keydown(input, 'ArrowDown', { isComposing: true });
  await settle();
  assert.equal(composing.defaultPrevented, false);
  assert.equal(list.querySelectorAll('.dropdown-item.highlighted').length, 0);

  const legacy = new (root.ownerDocument.defaultView.KeyboardEvent)('keydown', {
    key: 'ArrowDown', bubbles: true, cancelable: true,
  });
  Object.defineProperty(legacy, 'keyCode', { value: 229 });
  input.dispatchEvent(legacy);
  await settle();
  assert.equal(legacy.defaultPrevented, false);
  assert.equal(list.querySelectorAll('.dropdown-item.highlighted').length, 0);

  const enter = new (root.ownerDocument.defaultView.KeyboardEvent)('keydown', {
    key: 'Enter', bubbles: true, cancelable: true, isComposing: true,
  });
  input.dispatchEvent(enter);
  await settle();
  assert.equal(enter.defaultPrevented, false);
  assert.equal(list.classList.contains('active'), true, 'composition does not close the panel');
});

test('autocompleteField Enter closes an open panel without a highlight while preserving default and suppressing late results', async () => {
  let release;
  const pending = new Promise((resolve) => { release = resolve; });
  const { root, settle } = await mountAutocompleteField({
    source: 'source',
    initial: { source: () => pending },
  });
  const input = fieldInput(root);
  const list = fieldList(root);
  fire(input, 'focus');
  await settle();
  assert.equal(list.classList.contains('active'), true, 'loading panel is visible');

  const enter = keydown(input, 'Enter');
  assert.equal(enter.defaultPrevented, false, 'bare Enter preserves the default form action');
  await settle();
  assert.equal(list.classList.contains('active'), false);
  assert.equal(input.getAttribute('aria-expanded'), 'false');

  release({ ok: true, options: ['one', 'two'] });
  await settle();
  assert.equal(list.classList.contains('active'), false, 'late source results do not reopen the panel');

  input.value = 'tw';
  fire(input, 'input');
  await settle();
  assert.equal(list.classList.contains('active'), true, 'typing re-enables the panel');
  assert.deepEqual(visibleOptionLabels(root), ['two']);
});

test('autocompleteField scrolls the highlighted option into view', async () => {
  const { root, sandbox, settle } = await mountAutocompleteField({
    options: 'staticOptions',
    initial: { staticOptions: ['a', 'b', 'c', 'd'] },
  });
  const calls = [];
  sandbox.HTMLElement.prototype.scrollIntoView = function(opts) {
    calls.push({ id: this.id, block: opts && opts.block });
  };
  const input = fieldInput(root);
  const list = fieldList(root);
  fire(input, 'focus');
  await settle();

  keydown(input, 'ArrowDown');
  await settle();
  const items = list.querySelectorAll('.dropdown-item');
  assert.deepEqual(calls.at(-1), { id: items[0].id, block: 'nearest' });

  keydown(input, 'ArrowUp');
  await settle();
  assert.deepEqual(calls.at(-1), { id: items[3].id, block: 'nearest' });
});

test('autocompleteField destroy invalidates in-flight source loads', async () => {
  let release;
  const pending = new Promise((resolve) => { release = resolve; });
  const { root, sandbox, settle } = await mountAutocompleteField({
    source: 'source',
    initial: { source: () => pending },
  });
  const fieldEl = root.querySelector('[x-data="autocompleteField"]');
  const comp = sandbox.Alpine.$data(fieldEl);
  const input = fieldInput(root);
  fire(input, 'focus');
  await settle();
  assert.equal(comp.loading, true);

  comp.destroy();
  release({ ok: true, options: ['late'] });
  await settle();
  assert.equal(comp.loading, true, 'late response is ignored after destroy');
  assert.deepEqual(Array.from(comp.options), []);
});

test('directory autocomplete expands a lone dot while value fields filter literally', async () => {
  const dir = await mountAutocompleteField({
    options: 'staticOptions',
    directoryOnly: true,
    initial: { staticOptions: ['docs', 'photos/2026'] },
  });
  const dirInput = fieldInput(dir.root);
  dirInput.value = '.';
  fire(dirInput, 'input');
  await dir.settle();
  assert.deepEqual(visibleOptionLabels(dir.root), ['docs', 'photos/2026']);

  const values = await mountAutocompleteField({
    options: 'staticOptions',
    initial: { staticOptions: ['1.0', 'v2'] },
  });
  const valInput = fieldInput(values.root);
  valInput.value = '.';
  fire(valInput, 'input');
  await values.settle();
  assert.deepEqual(visibleOptionLabels(values.root), ['1.0']);
});

function mountReviewPage({ dirs = [], dirFailures = 0 } = {}) {
  let remainingFailures = dirFailures;
  const API = {
    get: async (url) => {
      if (url === '/api/files/dirs') {
        if (remainingFailures > 0) {
          remainingFailures -= 1;
          return { ok: false, msg: 'boom' };
        }
        return { ok: true, dirs };
      }
      if (url.startsWith('/api/ai/suggestions')) return { ok: true, groups: [], pagination: { page: 1, total: 0, total_pages: 0 } };
      if (url.startsWith('/api/ai/tasks')) return { ok: true, items: [], pagination: { page: 1, total: 0, total_pages: 0 } };
      return { ok: true };
    },
    loadAllTagsSafe: async () => [],
  };
  return mountPage('pages/review/main.js', {
    core: ['utils.js', 'ai.js', 'paged.js', 'components.js', 'stores.js', 'scrollspy.js'],
    fixture: 'review',
    xData: 'reviewPage()',
    stubs: { API, subscribeEvents: () => () => {} },
  });
}

test('loadWorkspaceDirs shares in-flight requests, caches success, and retries failures', async () => {
  const calls = [];
  let release;
  const s = loadCore(['utils.js'], {
    API: {
      get: (url) => {
        calls.push(url);
        return new Promise((resolve) => { release = resolve; });
      },
    },
  });
  const p1 = s.loadWorkspaceDirs();
  const p2 = s.loadWorkspaceDirs();
  assert.deepEqual(calls, ['/api/files/dirs']);
  release({ ok: true, dirs: ['docs'] });
  const [r1, r2] = await Promise.all([p1, p2]);
  assert.deepEqual(JSON.parse(JSON.stringify(r1)), { ok: true, options: ['docs'] });
  assert.deepEqual(JSON.parse(JSON.stringify(r2)), { ok: true, options: ['docs'] });
  const r3 = await s.loadWorkspaceDirs();
  assert.deepEqual(JSON.parse(JSON.stringify(r3)), { ok: true, options: ['docs'] });
  assert.equal(calls.length, 1, 'successful result is cached for the page lifetime');

  const failCalls = [];
  let fail = true;
  const s2 = loadCore(['utils.js'], {
    API: {
      get: async (url) => {
        failCalls.push(url);
        if (fail) {
          fail = false;
          return { ok: false, msg: 'boom' };
        }
        return { ok: true, dirs: ['docs'] };
      },
    },
  });
  const f1 = await s2.loadWorkspaceDirs();
  assert.deepEqual(JSON.parse(JSON.stringify(f1)), { ok: false, msg: 'boom' });
  assert.equal(failCalls.length, 1);
  const f2 = await s2.loadWorkspaceDirs();
  assert.deepEqual(JSON.parse(JSON.stringify(f2)), { ok: true, options: ['docs'] });
  assert.equal(failCalls.length, 2, 'failure is not cached');
});

test('dir suggestions: arrows wrap, bare Enter submits, Escape closes', async () => {
  const { root, data, doc, settle } = await mountReviewPage({ dirs: ['a', 'ab'] });
  const input = root.querySelector('#ai-enqueue-dir');
  const list = root.querySelector('#ai-enqueue-dir-list');

  assert.equal(input.getAttribute('role'), 'combobox');
  assert.equal(input.getAttribute('aria-controls'), 'ai-enqueue-dir-list');
  assert.equal(list.id, 'ai-enqueue-dir-list');
  assert.equal(list.getAttribute('role'), 'listbox');
  assert.equal(input.getAttribute('aria-expanded'), 'false');

  fire(input, 'focus');
  await settle();
  assert.equal(list.classList.contains('active'), true);
  assert.equal(input.getAttribute('aria-expanded'), 'true');
  assert.equal(highlighted(list), -1);

  keydown(input, 'ArrowDown');
  await settle();
  assert.equal(highlighted(list), 0);
  const first = list.querySelectorAll('.dropdown-item')[0];
  assert.equal(input.getAttribute('aria-activedescendant'), first.id);
  assert.equal(first.getAttribute('aria-selected'), 'true');
  keydown(input, 'ArrowDown');
  await settle();
  assert.equal(highlighted(list), 1);
  keydown(input, 'ArrowUp');
  await settle();
  assert.equal(highlighted(list), 0);

  const enter = keydown(input, 'Enter');
  await settle();
  assert.equal(enter.defaultPrevented, true);
  assert.equal(input.value, 'a');
  assert.equal(list.classList.contains('active'), false);
  assert.equal(input.getAttribute('aria-expanded'), 'false');

  keydown(input, 'Escape');
  await settle();
  assert.equal(highlighted(list), -1);

  fire(input, 'focus');
  await settle();
  assert.equal(list.classList.contains('active'), true);
  keydown(doc.body, 'Escape');
  await settle();
  assert.equal(list.classList.contains('active'), false);
  fire(input, 'focus');
  await settle();
  const bareEnter = keydown(input, 'Enter');
  await settle();
  assert.equal(bareEnter.defaultPrevented, false, '无高亮时 Enter 放行给表单提交');
  assert.equal(list.classList.contains('active'), false, '无高亮时 Enter 同时关闭列表');
  assert.equal(input.getAttribute('aria-expanded'), 'false');
  assert.equal(input.value, 'a');
  assert.equal(data.dir, 'a');
});

test('review dir autocomplete reports failure and retries on next focus', async () => {
  const { root, settle, sandbox } = await mountReviewPage({ dirs: ['docs'], dirFailures: 1 });
  const input = root.querySelector('#ai-enqueue-dir');
  const list = root.querySelector('#ai-enqueue-dir-list');

  fire(input, 'focus');
  await settle();
  const toast = sandbox.Alpine.store('toast').items.at(-1);
  assert.equal(toast.type, 'error');
  assert.ok(toast.msg.includes('boom'));
  const errorRow = list.querySelectorAll('.dropdown-empty')[0];
  assert.ok(errorRow.textContent.includes('boom'));
  assert.equal(list.classList.contains('active'), true);

  fire(input, 'blur');
  fire(input, 'focus');
  await settle();
  assert.deepEqual(visibleOptionLabels(list), ['docs']);
});

test('document Escape closes the review dir suggestions', async () => {
  const { root, doc, settle } = await mountReviewPage({ dirs: ['a', 'ab'] });
  const input = root.querySelector('#ai-enqueue-dir');
  const list = root.querySelector('#ai-enqueue-dir-list');
  fire(input, 'focus');
  await settle();
  assert.equal(input.getAttribute('aria-expanded'), 'true');
  assert.equal(list.classList.contains('active'), true);

  keydown(doc.body, 'Escape');
  await settle();
  assert.equal(input.getAttribute('aria-expanded'), 'false');
  assert.equal(list.classList.contains('active'), false);
});

test('document Escape closes active dropdowns via dropdown-close events before modals', async () => {
  const { root, data, doc, sandbox, settle } = await mountTagPage({ tree: [tag(1, 'tag0')] });
  const { input, dropdown } = field(root);
  data.addParent = 'tag';
  input.value = 'tag';
  fire(input, 'input');
  const trigger = root.querySelector('#add-category');
  fire(trigger, 'click');
  await settle();
  assert.equal(dropdown.classList.contains('active'), true);
  const menu = trigger.parentElement.querySelector('.select-menu-list');
  assert.equal(menu.classList.contains('active'), true);

  const modal = sandbox.Alpine.store('modal');
  modal.show({ title: 't', fields: [] });
  await settle();

  keydown(doc.body, 'Escape');
  await settle();
  assert.equal(dropdown.classList.contains('active'), false);
  assert.equal(menu.classList.contains('active'), false);
  assert.equal(modal.active, true, 'closing a dropdown leaves the modal open');

  keydown(doc.body, 'Escape');
  await settle();
  assert.equal(modal.active, false);
});
