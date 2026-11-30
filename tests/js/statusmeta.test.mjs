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
  return { obj: factory.call(Object.create(null)), sandbox };
}

// 任务状态与 AI 状态共用一份元数据：徽章配色和文案只能从 STATUS_META 取，
// 页面里再抄一份 map 就会出现「同一状态两种颜色」。
test('task badges read the shared status metadata', () => {
  const { obj, sandbox } = loadReviewPage();
  const cases = { queued: 'badge-ai-pending', running: 'badge-ai-running', done: 'badge-done', failed: 'badge-ai-failed' };

  for (const [status, badgeClass] of Object.entries(cases)) {
    const meta = sandbox.statusMeta(status);
    assert.ok(meta, `no metadata for ${status}`);
    assert.equal(meta.badgeClass, badgeClass);
    const html = obj.taskBadgeHtml({ status, task_id: 1 });
    assert.ok(html.includes('badge ' + badgeClass), `${status} badge = ${html}`);
    assert.ok(html.includes(meta.label), `${status} label missing from ${html}`);
  }
});

test('AI badges and task badges resolve through the same table', () => {
  const { obj, sandbox } = loadReviewPage();
  assert.equal(sandbox.aiBadgeClass('approved'), 'badge-ai-approved');
  assert.equal(sandbox.aiBadgeClass('failed'), sandbox.statusMeta('failed').badgeClass);
  assert.equal(sandbox.aiBadgeText('pending'), sandbox.statusMeta('pending').label);
  assert.equal(sandbox.aiStatusMeta('queued'), null, 'queued is a task state, not an AI state');
  assert.equal(obj.taskStatusLabel('running'), sandbox.statusMeta('running').label);
  assert.equal(obj.taskStatusLabel('unknown'), 'unknown');
});
