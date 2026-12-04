import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore, parseHTML, findFirst, attrNames } from './helpers.mjs';

const s = loadCore(['utils.js'], {});

// 图片走懒加载缩略图；非媒体与不可解码的类型回退成类型图标，不发出 raw 请求。
test('an image gets a lazy raw thumbnail', () => {
  const tokens = parseHTML(s.fileThumbHtml(7, 'image/jpeg', 'file-thumb-preview'));
  assert.ok(findFirst(tokens, { tag: 'span', cls: 'file-thumb-preview' }), 'caller class rides on the wrapper');
  const img = findFirst(tokens, { tag: 'img' });
  assert.ok(img, 'an image renders an <img>');
  assert.equal(img.attrs.src, '/api/files/raw/7');
  assert.equal(img.attrs.loading, 'lazy');
  assert.ok(attrNames(img).includes('onerror'), 'a broken thumbnail must fall back to the icon');
});

test('a named image (no mime string) still resolves to a thumbnail', () => {
  const img = findFirst(parseHTML(s.fileThumbHtml(9, 'holiday/photo.png', '')), { tag: 'img' });
  assert.ok(img, 'png by name renders an <img>');
  assert.equal(img.attrs.src, '/api/files/raw/9');
});

test('non-media and unknown types render the icon fallback without a raw URL', () => {
  for (const type of ['application/pdf', 'notes.txt', '', null]) {
    const tokens = parseHTML(s.fileThumbHtml(3, type, ''));
    assert.equal(findFirst(tokens, { tag: 'img' }), null, type + ' requested a thumbnail');
    assert.ok(findFirst(tokens, { cls: 'file-thumb' }), type + ' lost the wrapper');
    assert.ok(findFirst(tokens, { tag: 'use' }), type + ' has no icon');
  }
});

test('a missing id never produces a raw request', () => {
  assert.equal(findFirst(parseHTML(s.fileThumbHtml(0, 'image/jpeg', '')), { tag: 'img' }), null);
});
