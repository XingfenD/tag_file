/* ═══════════════════════════════════════════
   TagFile — 路由清单（core）
   侧边栏导航与命令面板的唯一数据源；页面文案/图标/高亮规则全在前端，
   Go 模板层零注入（路由须与 handlers.Pages 注册表一致，fe-check 校验）。
   ═══════════════════════════════════════════ */

/* 导航项：route=入口路径，active=高亮 key，label/icon/hint 供侧边栏与命令面板。 */
var TAGFILE_NAV_ITEMS = [
  { route: '/', active: 'home', label: '首页', icon: 'home', hint: '控制台' },
  { route: '/categories', active: 'categories', label: '分类管理', icon: 'layers', hint: '分类项' },
  { route: '/tags', active: 'tags', label: '标签管理', icon: 'tag', hint: '分类与标签' },
  { route: '/files', active: 'files', label: '文件管理', icon: 'file', hint: '目录树 / 扫描 / 导入' },
  { route: '/review', active: 'review', label: 'AI打标', icon: 'sparkles', hint: '识别任务与待审建议' },
  { route: '/search', active: 'search', label: '标签搜索', icon: 'search', hint: '按条件找文件' },
  { route: '/config', active: 'config', label: '系统配置', icon: 'settings', hint: '扫描 / AI / 导出' }
];

/* 路径 → 高亮 key：详情/分组子路由归属 files；recommend 无导航项，天然不高亮。 */
function navActiveForPath(pathname) {
  if (pathname.indexOf('/files/detail/') === 0 || pathname.indexOf('/files/groups/') === 0) return 'files';
  if (pathname === '/files/recommend') return 'recommend';
  for (var i = 0; i < TAGFILE_NAV_ITEMS.length; i++) {
    if (TAGFILE_NAV_ITEMS[i].route === pathname) return TAGFILE_NAV_ITEMS[i].active;
  }
  return '';
}

/* 命令面板入口：与侧边栏同一份清单，只换字段名。 */
function navCommandItems() {
  return TAGFILE_NAV_ITEMS.map(function(it) {
    return { label: it.label, hint: it.hint, href: it.route };
  });
}
