/* ═══════════════════════════════════════════
   TagFile — Global Navigation (core)
   Command palette + sidebar review badge.
   加载契约：base.html 在 stores.js 之后加载；store 在 alpine:init 注册，
   Ctrl/Cmd+K 由 stores.js 的全局键处理器打开。
   ═══════════════════════════════════════════ */

/* 全站入口清单：命令面板直接按它过滤，href 是真实路由。 */
var COMMAND_ITEMS = [
  { label: '首页', hint: '控制台', href: '/' },
  { label: '标签搜索', hint: '按条件找文件', href: '/search' },
  { label: '文件管理', hint: '目录树 / 扫描 / 导入', href: '/files' },
  { label: 'AI打标', hint: '识别任务与待审建议', href: '/review' },
  { label: '标签管理', hint: '分类与标签', href: '/tags' },
  { label: '分类管理', hint: '分类项', href: '/categories' },
  { label: '系统配置', hint: '扫描 / AI / 导出', href: '/config' },
];

/* 空查询返回全部；否则按标签或提示做大小写不敏感的子串匹配。 */
function commandMatches(items, query) {
  var q = String(query == null ? '' : query).trim().toLowerCase();
  if (!q) return items.slice();
  return items.filter(function(it) {
    return (it.label + ' ' + (it.hint || '')).toLowerCase().indexOf(q) !== -1;
  });
}

/* 角标标题：0/0 时不显示（调用方用 x-show 控可见性），避免空 title 浮层。 */
function navBadgeTitle(pending, running) {
  var parts = [];
  if (pending > 0) parts.push('待审 ' + pending);
  if (running > 0) parts.push('运行中 ' + running);
  return parts.join(' · ');
}

document.addEventListener('alpine:init', function() {
  /* ── Command palette ── */
  Alpine.store('palette', {
    open: false,
    query: '',
    highlight: 0,
    items: COMMAND_ITEMS,
    filtered: function() { return commandMatches(this.items, this.query); },
    show: function() {
      this.query = '';
      this.highlight = 0;
      this.open = true;
      Alpine.nextTick(function() {
        var input = document.getElementById('cmd-palette-input');
        if (input) input.focus();
      });
    },
    close: function() { this.open = false; },
    onInput: function() { this.highlight = 0; },
    /* ↑/↓ 走 core/components.js 的 suggestKeydown / suggestStep 原语：
       与标签联想框同一套回绕与 Enter 语义。 */
    onKeydown: function(e) {
      var self = this;
      suggestKeydown(e, {
        items: function() { return self.filtered(); },
        isOpen: function() { return self.open; },
        open: function() { self.show(); },
        close: function() { self.close(); },
        getHighlight: function() { return self.highlight; },
        setHighlight: function(i) { self.highlight = i; },
        pick: function(i) {
          var item = self.filtered()[i];
          if (item) window.location.href = item.href;
        }
      });
    }
  });

  /* ── Sidebar review badge ──
     与待审页同一信封：suggestions 的 pagination.total 是待审数，running 任务
     另取一页计数。SSE 的 change 只意味着「重读这两个数」，不携带语义。 */
  Alpine.store('nav', {
    pending: 0,
    running: 0,
    refresh: async function() {
      try {
        var sug = await API.get('/api/ai/suggestions?status=pending&page=1&page_size=1');
        if (sug && sug.ok && sug.pagination) this.pending = sug.pagination.total || 0;
        var run = await API.get('/api/ai/tasks?status=running&page=1&page_size=1');
        if (run && run.ok && run.pagination) this.running = run.pagination.total || 0;
      } catch (e) {
        console.warn('[nav] 角标刷新失败，下一次继续:', e);
      }
    }
  });

  var nav = Alpine.store('nav');
  nav.refresh();
  subscribeEvents('/api/ai/events', {
    onEvent: function() { nav.refresh(); },
    onFallback: function() { nav.refresh(); },
    interval: 15000
  });
});
