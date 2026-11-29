import test from 'node:test';
import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { loadCore } from './helpers.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

function loadReviewPage() {
  const listeners = {};
  const sandbox = loadCore(['utils.js'], {
    document: { addEventListener: (evt, fn) => { listeners[evt] = fn; } },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
    sessionStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  });
  let factory = null;
  sandbox.Alpine = { data: (name, fn) => { if (name === 'reviewPage') factory = fn; } };
  vm.runInContext(
    readFileSync(path.join(ROOT, 'cmd/webui/static/js/pages/review/main.js'), 'utf8'),
    sandbox,
    { filename: 'review/main.js' },
  );
  listeners['alpine:init']();
  return factory.call(Object.create(null));
}

// 窄屏堆叠卡片靠 td::before { content: attr(data-label) } 给字段名，review 页
// 的两张表由 JS 拼行，改用行为测试覆盖（服务端模板页在 responsive_test.go 里）。
test('review task and suggestion rows all carry data-label', () => {
  const obj = loadReviewPage();
  obj.tasks = [{
    task_id: 7, file_path: 'dir/a.mp4', file_name: 'a.mp4', status: 'done',
    frame_count: 3, pending_count: 1, updated_at: '2026-11-29', has_raw: true, can_refine: true,
  }];
  obj.suggestions = [{
    suggestion_id: 9, file_path: 'dir/a.mp4', matched_tag_path: 'type/x',
    final_category_name: 'c', category_name: 'c', final_tag_name: 't', tag_name: 't',
    final_value: 'v', tag_value: 'v',
  }];
  obj.selected = [];
  obj.taskBadgeHtml = () => '<span class="badge"></span>';
  obj.fmtTime = () => 'now';
  obj.clip = (s) => s;
  obj.valueCell = () => '<span></span>';

  const html = obj.taskRowsHtml() + obj.sugRowsHtml();
  const tds = html.match(/<td\b[^>]*>/g) || [];
  assert.ok(tds.length > 0, 'row builders produced no <td> at all');
  for (const td of tds) {
    assert.ok(/\bdata-label=/.test(td), 'rendered cell lacks data-label: ' + td);
  }
});
