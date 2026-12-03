import test from 'node:test';
import assert from 'node:assert/strict';
import { mountAlpine } from './helpers.mjs';

function loadDetailPage() {
  const { obj } = mountAlpine('pages/file/detail.js', 'fileDetailPage', {
    core: ['utils.js'],
    args: [false],
  });
  return obj;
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
