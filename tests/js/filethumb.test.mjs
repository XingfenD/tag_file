import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore } from './helpers.mjs';

const s = loadCore(['utils.js'], {});

// 图片走懒加载缩略图；非媒体与不可解码的类型回退成类型图标，不发出 raw 请求。
test('an image gets a lazy raw thumbnail', () => {
  const html = s.fileThumbHtml(7, 'image/jpeg', 'file-thumb-preview');
  assert.ok(html.includes('/api/files/raw/7'));
  assert.ok(html.includes('loading="lazy"'));
  assert.ok(html.includes('file-thumb-preview'));
  assert.ok(html.includes('onerror'), 'a broken thumbnail must fall back to the icon');
});

test('a named image (no mime string) still resolves to a thumbnail', () => {
  const html = s.fileThumbHtml(9, 'holiday/photo.png', '');
  assert.ok(html.includes('/api/files/raw/9'));
});

test('non-media and unknown types render the icon fallback without a raw URL', () => {
  for (const type of ['application/pdf', 'notes.txt', '', null]) {
    const html = s.fileThumbHtml(3, type, '');
    assert.ok(!html.includes('/api/files/raw/3'), type + ' requested a thumbnail');
    assert.ok(html.includes('class="file-thumb'), type + ' lost the wrapper');
    assert.ok(html.includes('<svg'), type + ' has no icon');
  }
});

test('a missing id never produces a raw request', () => {
  const html = s.fileThumbHtml(0, 'image/jpeg', '');
  assert.ok(!html.includes('/api/files/raw/'));
});
