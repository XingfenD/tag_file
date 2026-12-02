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
  const suggestion = {
    suggestion_id: 9, file_id: 1, file_path: 'dir/a.mp4', matched_tag_path: 'type/x',
    final_category_name: 'c', category_name: 'c', final_tag_name: 't', tag_name: 't',
    final_value: 'v', tag_value: 'v',
  };
  obj.sugGroups = [
    { file_id: 1, file_path: 'dir/a.mp4', suggestions: [suggestion] },
    { file_id: 2, file_path: '', suggestions: [{ ...suggestion, suggestion_id: 10, file_id: 2, file_path: '' }] },
  ];
  obj.selected = [];
  obj.taskBadgeHtml = () => '<span class="badge"></span>';
  obj.fmtTime = () => 'now';
  obj.clip = (s) => s;
  obj.valueCell = () => '<span></span>';

  const html = obj.taskRowsHtml() + obj.sugGroupsHtml();
  assert.equal((html.match(/class="sug-file-head"/g) || []).length, 2, 'one header per file expected');
  const fileChecks = html.match(/<input\b[^>]*data-action="toggle-file"[^>]*>/g) || [];
  assert.equal(fileChecks.length, 2, 'one file select-all per group expected');
  for (const box of fileChecks) {
    assert.match(box, /\baria-label="[^"]+"/, 'file select-all lacks an accessible name: ' + box);
  }
  assert.equal((html.match(/class="decision-group"/g) || []).length, 2, 'review rows do not use the shared decision group');
  const tds = html.match(/<td\b[^>]*>/g) || [];
  assert.ok(tds.length > 0, 'row builders produced no <td> at all');
  for (const td of tds) {
    assert.ok(/\bdata-label=/.test(td), 'rendered cell lacks data-label: ' + td);
  }

  // 任务行的缩略图与文件名必须同组：堆叠模式下 td 用 space-between 分配
  // 标签与值，散落的三个子节点会把缩略图甩到单元格中间。
  const grouped = html.match(/<span class="file-cell"><span class="file-thumb[^"]*"[\s\S]*?<\/span><a href="/g) || [];
  assert.equal(grouped.length, 1, 'task file cell must group the thumbnail with its name');

  // 文件记录已缺失时组头不请求缩略图、不给详情链接，但建议仍可审核。
  const missing = obj.sugGroupHtml(obj.sugGroups[1]);
  const head = (missing.match(/<div class="sug-file-head">([\s\S]*?)<\/div>/) || [])[1] || '';
  assert.ok(head, 'missing-file group has no header');
  assert.ok(!/file-thumb/.test(head), 'missing-file header must not render a thumbnail');
  assert.ok(!/href=/.test(head), 'missing-file header must not link to a detail page');
});
