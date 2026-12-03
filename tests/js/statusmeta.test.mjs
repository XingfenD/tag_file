import test from 'node:test';
import assert from 'node:assert/strict';
import { mountAlpine } from './helpers.mjs';

function loadReviewPage() {
  return mountAlpine('pages/review/main.js', 'reviewPage', { core: ['utils.js'] });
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
    assert.equal(obj.taskBadgeClass(status), 'badge ' + badgeClass);
    assert.equal(obj.taskStatusLabel(status), meta.label);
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
