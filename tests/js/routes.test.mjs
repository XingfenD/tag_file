import assert from 'node:assert/strict';
import test from 'node:test';
import { mountPage } from './helpers.mjs';

function bootNav() {
  return mountPage(['core/nav.js'], {
    core: ['utils.js', 'components.js', 'routes.js'],
    xData: 'sidebarNav()',
    build: (doc) => doc.createElement('nav'),
    stubs: {
      API: { get: async () => ({ ok: true, stats: {} }) },
      subscribeEvents: () => () => {},
    },
  });
}

test('routes: nav list carries full metadata on unique routes', async () => {
  const { sandbox } = await bootNav();
  const items = sandbox.TAGFILE_NAV_ITEMS;
  assert.ok(Array.isArray(items) && items.length > 0, 'TAGFILE_NAV_ITEMS 应为非空数组');
  const routes = new Set();
  for (const it of items) {
    assert.ok(it.route.startsWith('/'), `route ${it.route} 应以 / 开头`);
    assert.ok(!routes.has(it.route), `route ${it.route} 重复`);
    routes.add(it.route);
    assert.ok(it.active && it.label && it.icon && it.hint, `导航项 ${it.route} 元信息不全`);
  }
});

test('routes: detail paths map to files, recommend stays its own key', async () => {
  const { sandbox, data } = await bootNav();
  assert.equal(sandbox.navActiveForPath('/files/detail/a/b.mp4'), 'files');
  assert.equal(sandbox.navActiveForPath('/files/recommend'), 'recommend');
  assert.equal(sandbox.navActiveForPath('/tags'), 'tags');
  assert.equal(sandbox.navActiveForPath('/'), 'home');
  assert.equal(sandbox.navActiveForPath('/nope'), '');
  assert.equal(data.activeKey, 'home', '挂载在 / 时侧栏高亮首页');
});

test('palette store sources items from routes and filters by label or hint', async () => {
  const { sandbox } = await bootNav();
  const palette = sandbox.Alpine.store('palette');
  const items = palette.items;
  const review = items.find((it) => it.href === '/review');
  assert.ok(review && review.label && review.hint, '清单应含带文案的 review 入口');
  assert.ok(items.every((it) => it.href && it.label), '每个入口应有 href 与 label');

  palette.query = review.label.slice(-2);
  const hits = [...palette.filtered].map((it) => it.href);
  assert.ok(hits.includes('/review'), '按自身标签过滤应命中自身');
  assert.ok(hits.length < items.length, '过滤必须收窄结果');

  palette.query = '';
  assert.equal(palette.filtered.length, items.length);
});

test('palette Enter on an empty result does not close the palette', async () => {
  const { sandbox } = await bootNav();
  const palette = sandbox.Alpine.store('palette');
  palette.show();
  palette.query = 'no-such-command-entry';
  assert.equal(palette.filtered.length, 0);
  let prevented = false;
  palette.onKeydown({
    key: 'Enter',
    preventDefault() { prevented = true; },
    stopPropagation() {},
  });
  assert.equal(prevented, false);
  assert.equal(palette.open, true);
});

test('palette Tab does not select and the first ArrowDown highlights the first entry', async () => {
  const { sandbox } = await bootNav();
  const palette = sandbox.Alpine.store('palette');
  palette.show();
  let prevented = false;
  palette.onKeydown({
    key: 'Tab',
    preventDefault() { prevented = true; },
    stopPropagation() {},
  });
  assert.equal(prevented, false, 'Tab stays with the browser focus order');
  assert.equal(palette.open, true);

  palette.onKeydown({
    key: 'ArrowDown',
    preventDefault() { prevented = true; },
    stopPropagation() {},
  });
  assert.equal(prevented, true);
  assert.equal(palette.highlight, 0, 'first ArrowDown lands on the first filtered entry');
});
