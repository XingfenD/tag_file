import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

function loadDetailPage() {
  const listeners = {};
  const sandbox = loadCore(['utils.js'], {
    document: { addEventListener: (evt, fn) => { listeners[evt] = fn; } },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  });
  let factory = null;
  sandbox.Alpine = { data: (name, fn) => { if (name === 'fileDetailPage') factory = fn; } };
  vm.runInContext(
    readFileSync(path.join(ROOT, 'cmd/webui/static/js/pages/file/detail.js'), 'utf8'),
    sandbox,
    { filename: 'file/detail.js' },
  );
  listeners['alpine:init']();
  return factory.call(Object.create(null), false);
}

// 舞台媒体在解码完成前保持透明；换到另一个文件时必须重新进入未加载态，
// 否则新文件会顶着上一张的 is-loaded 直接出现（黑底白闪）。
test('a different file resets the stage fade, the same file keeps it', () => {
  const obj = loadDetailPage();
  obj.$nextTick = () => {};
  obj.refreshSidebarRow = () => {};

  obj.stageLoaded = true;
  obj.applyDetail({ file: { id: 2 }, groups: [] });
  assert.equal(obj.stageLoaded, false, 'new file must wait for its own load event');

  obj.stageLoaded = true;
  obj.applyDetail({ file: { id: 2 }, groups: [] });
  assert.equal(obj.stageLoaded, true, 'same file refresh must not flash');
});
