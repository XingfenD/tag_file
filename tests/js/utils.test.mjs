import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

// data 源（sprite 定义），不是被测代码：图标名必须真实存在，否则 <use> 只是
// 在浏览器里安静地画不出东西。
function spriteIcons() {
  const html = readFileSync(path.join(ROOT, 'cmd/webui/templates/partials/icons.html'), 'utf8');
  return new Set([...html.matchAll(/<symbol\s+id="i-([a-z0-9-]+)"/g)].map((m) => m[1]));
}

test('iconForMime and iconForName only name icons the sprite defines', () => {
  const defined = spriteIcons();
  assert.ok(defined.size > 0, 'sprite defines no icons');
  const s = loadCore(['utils.js']);

  const byMime = ['image/png', 'video/mp4', 'audio/mpeg', 'application/pdf',
    'application/zip', 'application/octet-stream', ''];
  for (const mime of byMime) {
    const name = s.iconForMime(mime);
    assert.ok(defined.has(name), `iconForMime(${JSON.stringify(mime)}) = ${name}, not in sprite`);
  }

  const byName = ['a.JPG', 'b.png', 'c.mp4', 'd.webm', 'e.mp3', 'f.flac',
    'g.pdf', 'h.zip', 'i.7z', 'noext', '', 'weird.zzz'];
  for (const file of byName) {
    const name = s.iconForName(file);
    assert.ok(defined.has(name), `iconForName(${JSON.stringify(file)}) = ${name}, not in sprite`);
  }

  assert.equal(s.iconForMime('image/png'), 'image');
  assert.equal(s.iconForMime('video/mp4'), 'video');
  assert.equal(s.iconForMime('audio/mpeg'), 'audio');
  assert.equal(s.iconForMime('application/zip'), 'archive');
  assert.equal(s.iconForMime('application/octet-stream'), 'file');
  assert.equal(s.iconForName('a.JPG'), 'image');
  assert.equal(s.iconForName('c.mp4'), 'video');
  assert.equal(s.iconForName('i.7z'), 'archive');
  assert.equal(s.iconForName('noext'), 'file');
});

test('iconHtml takes an optional class and always defines a sprite reference', () => {
  const defined = spriteIcons();
  const s = loadCore(['utils.js']);

  const bare = s.iconHtml('tag');
  assert.match(bare, /class="icon"/);
  assert.ok(bare.includes('href="#i-tag"'));

  const withClass = s.iconHtml('tag', 'icon-sm');
  assert.match(withClass, /class="icon icon-sm"/);
  assert.ok(withClass.includes('href="#i-tag"'));

  for (const name of ['file', 'tag', 'image']) {
    assert.ok(defined.has(name), `test names icon ${name} that the sprite lacks`);
  }
});

test('confirmDelete keeps params in URL query and refreshes only on ok', async () => {
  const calls = [];
  const s = loadCore(['utils.js'], {
    showConfirm: (msg, onOk) => onOk(),
    showToast: () => {},
    API: { del: async (url) => { calls.push(url); return { ok: true, msg: '已删' }; }, onError: () => {} },
  });
  let refreshed = 0;
  s.confirmDelete('确定删除？', '/api/files/group/3?file_path=a%2Fb', { onOk: () => refreshed++ });
  await new Promise(r => setTimeout(r, 0));
  assert.equal(calls[0], '/api/files/group/3?file_path=a%2Fb');
  assert.equal(refreshed, 1);
});

test('confirmDelete does not run onOk on a failure envelope', async () => {
  const toasts = [];
  const s = loadCore(['utils.js'], {
    API: { del: async () => ({ ok: false, msg: '被占用' }), onError: () => {} },
    showToast: (m, t) => toasts.push([m, t]),
  });
  let refreshed = 0;
  s.confirmDelete('删？', '/api/x', { okMsg: '删了', failMsg: '删除失败', onOk: () => refreshed++ });
  await new Promise(r => setTimeout(r, 0));
  assert.equal(refreshed, 0);
  assert.deepEqual(toasts[toasts.length - 1], ['被占用', 'error']);
});

test('confirmDelete routes a rejected del through API.onError without throwing', async () => {
  const errs = [];
  const s = loadCore(['utils.js'], {
    API: { del: async () => { throw new Error('network down'); }, onError: (e) => errs.push(e.message) },
  });
  s.confirmDelete('删？', '/api/x', { onOk: () => assert.fail('must not refresh') });
  await new Promise(r => setTimeout(r, 0));
  assert.deepEqual(errs, ['network down']);
});

test('reportResultOrThrow throws on failure so inlineEdit rolls back', () => {
  const s = loadCore(['utils.js'], { showToast: () => {} });
  assert.throws(() => s.reportResultOrThrow({ ok: false, msg: '重名' }, '', '更新失败'), /重名/);
  assert.doesNotThrow(() => s.reportResultOrThrow({ ok: true }, '已更新', ''));
});

test('confirmDelete success toast defaults to info type', async () => {
  const toasts = [];
  const s = loadCore(['utils.js'], {
    API: { del: async () => ({ ok: true, msg: '已删除' }), onError: () => {} },
    showToast: (m, t) => toasts.push([m, t]),
  });
  s.confirmDelete('删？', '/api/x', { onOk: () => {} });
  await new Promise(r => setTimeout(r, 0));
  assert.deepEqual(toasts, [['已删除', 'info']]);
});

test('reportResultOrThrow success toast prefers server msg over fallback', () => {
  const toasts = [];
  const s = loadCore(['utils.js'], { showToast: (m, t) => toasts.push([m, t]) });
  s.reportResultOrThrow({ ok: true, msg: '标签值已更新' }, '值已更新', '更新失败');
  s.reportResultOrThrow({ ok: true }, '值已更新', '更新失败');
  assert.deepEqual(toasts, [['标签值已更新', 'success'], ['值已更新', 'success']]);
});

function pagerLabels(items) {
  return Array.from(items, (it) => (it.ellipsis ? '…' : it.page));
}

test('pagerPages lists every page when the range is short', () => {
  const s = loadCore(['utils.js']);
  assert.deepEqual(pagerLabels(s.pagerPages(3, 5)), [1, 2, 3, 4, 5]);
  assert.deepEqual(pagerLabels(s.pagerPages(1, 7)), [1, 2, 3, 4, 5, 6, 7]);
  assert.equal(s.pagerPages(1, 0).length, 0);
});

test('pagerPages keeps first, last and the current neighbourhood', () => {
  const s = loadCore(['utils.js']);
  assert.deepEqual(pagerLabels(s.pagerPages(5, 10)), [1, '…', 4, 5, 6, '…', 10]);
  assert.deepEqual(pagerLabels(s.pagerPages(1, 10)), [1, 2, '…', 10]);
  assert.deepEqual(pagerLabels(s.pagerPages(10, 10)), [1, '…', 9, 10]);
  assert.deepEqual(pagerLabels(s.pagerPages(4, 8)), [1, '…', 3, 4, 5, '…', 8]);

  const keys = Array.from(s.pagerPages(5, 10), (it) => it.key);
  assert.equal(new Set(keys).size, keys.length, 'pager keys must be unique');
});

test('decisionButtonHtml emits the shared decision classes and attrs', () => {
  const s = loadCore(['utils.js']);
  const html = s.decisionButtonHtml('soft-danger', '拒绝', 'data-action="reject" data-id="7"');
  assert.match(html, /^<button type="button" class="decision-btn decision-btn--soft-danger decision-btn--sm"/);
  assert.match(html, /data-action="reject"/);
  assert.match(html, /data-id="7"/);
  assert.match(html, />拒绝<\/button>$/);
});

test('reportAiFailures caps per-row toasts and summarizes the rest', () => {
  const toasts = [];
  const s = loadCore(['utils.js'], { showToast: (m, t) => toasts.push([m, t]) });

  s.reportAiFailures([{ id: 1, msg: '重名' }, { id: 2, msg: '' }, { id: 3, msg: '已删除' }]);
  assert.deepEqual(toasts, [
    ['建议 #1 未处理: 重名', 'error'],
    ['建议 #2 未处理: 未知原因', 'error'],
    ['建议 #3 未处理: 已删除', 'error'],
  ]);

  toasts.length = 0;
  s.reportAiFailures([{ id: 4, msg: 'a' }, { id: 5, msg: 'b' }, { id: 6, msg: 'c' }, { id: 7, msg: 'd' }]);
  assert.equal(toasts.length, 4);
  assert.deepEqual(toasts[3], ['另有 1 条未处理', 'error']);
});

test('openSuggestionEditModal shares the three-field form and saves via PUT', async () => {
  let shown = null;
  const puts = [], toasts = [];
  const s = loadCore(['utils.js'], {
    Modal: { show: (opts) => { shown = opts; } },
    API: { put: async (url, body) => { puts.push({ url, body }); return { ok: true, msg: '建议已更新' }; } },
    showToast: (m, t) => toasts.push([m, t]),
  });

  let saved = 0;
  s.openSuggestionEditModal(
    { suggestion_id: 9, final_category_name: '类型', final_tag_name: '人像', final_value: '半身' },
    [{ name: '已有标签' }],
    () => saved++,
  );

  assert.deepEqual(Array.from(shown.fields, (f) => f.name), ['category_name', 'tag_name', 'tag_value']);
  assert.equal(shown.fields[0].value, '类型');
  assert.equal(shown.fields[1].value, '人像');
  assert.equal(shown.fields[1].required, true);
  assert.equal(shown.fields[1].autocomplete.tags.length, 1);
  assert.equal(shown.fields[1].autocomplete.tags[0].name, '已有标签');
  assert.equal(shown.fields[2].value, '半身');

  const result = await shown.onSave({ category_name: ' 类型 ', tag_name: ' 人像 ', tag_value: '' });
  assert.equal(result, undefined);
  assert.equal(puts[0].url, '/api/ai/suggestions/9');
  assert.deepEqual(JSON.parse(JSON.stringify(puts[0].body)), { category_name: '类型', tag_name: '人像', tag_value: '' });
  assert.equal(saved, 1);
  assert.deepEqual(toasts, [['建议已更新', 'success']]);
});

test('openSuggestionEditModal keeps the modal open on a failure envelope', async () => {
  let shown = null;
  const s = loadCore(['utils.js'], {
    Modal: { show: (opts) => { shown = opts; } },
    API: { put: async () => ({ ok: false, msg: '只能编辑待审建议' }) },
    showToast: () => {},
  });

  let saved = 0;
  s.openSuggestionEditModal(
    { suggestion_id: 3, final_category_name: '', final_tag_name: 't', final_value: '' },
    [],
    () => saved++,
  );
  const result = await shown.onSave({ category_name: '', tag_name: 't', tag_value: '' });
  assert.equal(result, false);
  assert.equal(saved, 0);
});
