import assert from 'node:assert/strict';
import test from 'node:test';
import { mountAlpine } from './helpers.mjs';

function bootNav(pathname) {
  return mountAlpine(['core/routes.js', 'core/nav.js'], null, {
    stubs: {
      API: { get: async () => ({ ok: true, stats: {} }) },
      subscribeEvents: () => () => {},
      window: { location: { pathname: pathname || '/' } },
    },
  });
}

test('routes: nav list carries full metadata on unique routes', () => {
  const { sandbox } = bootNav();
  const items = sandbox.TAGFILE_NAV_ITEMS;
  assert.ok(Array.isArray(items) && items.length > 0, 'TAGFILE_NAV_ITEMS 应为非空数组');
  const routes = new Set();
  for (const it of items) {
    assert.ok(it.route.startsWith('/'), `route ${it.route} 应以 / 开头`);
    assert.ok(!routes.has(it.route), `route ${it.route} 重复`);
    routes.add(it.route);
    assert.ok(it.active && it.label && it.icon && it.hint, `导航项 ${it.route} 元信息不全`);
  }
  for (const r of ['/', '/categories', '/tags', '/files', '/review', '/search', '/config']) {
    assert.ok(routes.has(r), `导航缺少路由 ${r}`);
  }
});

test('routes: detail/groups paths map to files, recommend stays its own key', () => {
  const { sandbox } = bootNav();
  assert.equal(sandbox.navActiveForPath('/files/detail/a/b.mp4'), 'files');
  assert.equal(sandbox.navActiveForPath('/files/groups/x'), 'files');
  assert.equal(sandbox.navActiveForPath('/files/recommend'), 'recommend');
  assert.equal(sandbox.navActiveForPath('/tags'), 'tags');
  assert.equal(sandbox.navActiveForPath('/'), 'home');
  assert.equal(sandbox.navActiveForPath('/nope'), '');
});

test('palette store sources items from routes and filters by label or hint', () => {
  const { stores } = bootNav();
  const items = stores.palette.items;
  assert.ok(items.some((it) => it.href === '/review' && it.label === 'AI打标'), '清单应含 review 入口');
  assert.ok(items.every((it) => it.href && it.label), '每个入口应有 href 与 label');

  stores.palette.query = '打标';
  const hits = [...stores.palette.filtered()].map((it) => it.href);
  assert.deepEqual(hits, ['/review']);

  stores.palette.query = '';
  assert.equal(stores.palette.filtered().length, items.length);
});
