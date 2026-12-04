import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore, mountAlpine } from './helpers.mjs';

function loadPage(file, name, extra = {}) {
  const rel = file.replace(/^cmd\/webui\/static\/js\//, '');
  return mountAlpine(rel, name, { core: ['utils.js'], stubs: { window: {}, ...extra } });
}

// ── File tree filters ──

test('tree filters keep the matching files', () => {
  const s = loadCore(['utils.js'], {});
  const indexed = { indexed: true, ai_status: 'pending' };
  const unindexed = { indexed: false, ai_status: '' };
  assert.equal(s.treeNodeMatches(indexed, 'all'), true);
  assert.equal(s.treeNodeMatches(unindexed, 'all'), true);
  assert.equal(s.treeNodeMatches(unindexed, 'unindexed'), true);
  assert.equal(s.treeNodeMatches(indexed, 'unindexed'), false);
  assert.equal(s.treeNodeMatches(indexed, 'indexed'), true);
  assert.equal(s.treeNodeMatches(unindexed, 'indexed'), false);
  assert.equal(s.treeNodeMatches(indexed, 'ai'), true);
  assert.equal(s.treeNodeMatches({ indexed: true, ai_status: '' }, 'ai'), false);
});

// ── Search URL round-trip ──

test('search state round-trips through a URL query token', () => {
  const s = loadCore(['utils.js'], {});
  const state = { query: { logic: 'and', conditions: [{ type: 'filename', op: 'contains', value: '日志' }] }, view: 'grid' };
  const token = s.encodeSearchState(state);
  assert.deepEqual(JSON.parse(JSON.stringify(s.decodeSearchState(token))), state);
  assert.equal(s.decodeSearchState('not-json'), null);
});

// ── Config dirty indicator and filter ──

test('a touched field makes its group dirty until the schema is reloaded', () => {
  const { obj } = loadPage('cmd/webui/static/js/pages/config/main.js', 'configPage');
  obj.blocks = [{ id: 'ai', title: 'AI', input_boxes: [
    { key: 'model', label: '模型', description: '识图模型', touched: false },
    { key: 'api_key', label: 'Key', description: '', touched: false },
  ] }];
  assert.equal(obj.groupDirty(obj.blocks[0]), false);
  obj.touch(obj.blocks[0].input_boxes[0]);
  assert.equal(obj.groupDirty(obj.blocks[0]), true);
});

test('the config filter hides groups with no matching field', () => {
  const { obj } = loadPage('cmd/webui/static/js/pages/config/main.js', 'configPage');
  const g = { id: 'ai', title: 'AI 设置', input_boxes: [
    { key: 'model', label: '模型', description: '识图模型' },
    { key: 'scan_exclude', label: '排除规则', description: '扫描排除' },
  ] };
  assert.equal(obj.groupVisible(g), true);
  obj.filter = '排除';
  assert.equal(obj.groupVisible(g), true);
  obj.filter = '扫描';
  assert.equal(obj.groupVisible(g), true);
  obj.filter = '不存在';
  assert.equal(obj.groupVisible(g), false);
});

test('the search page writes its query and view back to the URL', () => {
  const replaced = [];
  const { obj } = loadPage('cmd/webui/static/js/pages/search/main.js', 'searchPage', {
    window: { location: { pathname: '/search', search: '' }, history: { replaceState: (a, b, url) => replaced.push(url) } },
    API: { loadAllTagsSafe: async () => [] },
  });
  obj._lastQuery = { logic: 'and', conditions: [{ type: 'filename', op: 'contains', value: 'x' }] };
  obj.resultView = 'grid';
  obj.syncUrl();
  assert.equal(replaced.length, 1);
  const token = new URLSearchParams(replaced[0].split('?')[1]).get('q');
  const state = JSON.parse(decodeURIComponent(token));
  assert.equal(state.view, 'grid');
  assert.deepEqual(state.query, obj._lastQuery);
});
