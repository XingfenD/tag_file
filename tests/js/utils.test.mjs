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
  const html = s.decisionButtonHtml('ghost-danger', '拒绝', 'data-action="reject" data-id="7"');
  assert.match(html, /^<button type="button" class="decision-btn decision-btn--ghost-danger decision-btn--sm"/);
  assert.match(html, /data-action="reject"/);
  assert.match(html, /data-id="7"/);
  assert.match(html, />拒绝<\/button>$/);
});
