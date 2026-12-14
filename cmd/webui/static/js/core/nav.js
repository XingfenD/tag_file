/* ═══════════════════════════════════════════
   TagFile — Global Navigation (core)
   Command palette + sidebar review badge.
   加载契约：base.html 在 stores.js 之后加载；store 在 alpine:init 注册，
   Ctrl/Cmd+K 由 stores.js 的全局键处理器打开。
   ═══════════════════════════════════════════ */

/* 导航清单唯一来源是 core/routes.js，base.html 保证本文件在其后加载。 */
var COMMAND_ITEMS = navCommandItems();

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
  /* 侧边栏渲染数据：清单来自 routes.js，高亮 key 按当前路径推导。
     SPA 内 pushState 只发生在详情工作台子路由之间，归属同为 files，
     初始化时求值一次与整页刷新语义一致。 */
  Alpine.data('sidebarNav', function() {
    return {
      items: TAGFILE_NAV_ITEMS,
      activeKey: navActiveForPath(window.location.pathname)
    };
  });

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
        modalFocusEnter(document.getElementById('cmd-palette'), document.getElementById('cmd-palette-input'));
      });
    },
    close: function() {
      modalFocusLeave(document.getElementById('cmd-palette'));
      this.open = false;
    },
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
     One aggregate endpoint carries both numbers; an SSE change only means
     "read them again", it carries no state. */
  Alpine.store('nav', {
    pending: 0,
    running: 0,
    coreVersion: '',
    webuiVersion: '',
    _statsWarned: false,
    label: function() {
      if (!this.coreVersion || !this.webuiVersion) return '';
      return 'core ' + this.coreVersion + ' · webui ' + this.webuiVersion;
    },
    refresh: async function() {
      var d = await API.get('/api/stats');
      if (d && d.ok && d.stats) {
        this.pending = d.stats.pending_suggestions || 0;
        this.running = d.stats.running_tasks || 0;
        this._statsWarned = false;
        return;
      }
      /* SSE 与轮询都会重试，同一轮故障只提醒一次，避免每 15s 叠一条 toast。 */
      if (!this._statsWarned) {
        this._statsWarned = true;
        showToast((d && d.msg) || '状态刷新失败', 'error');
      }
    },
    refreshMeta: async function() {
      var d = await API.get('/api/meta');
      if (d && d.ok && d.meta) {
        this.coreVersion = d.meta.core_version || '';
        this.webuiVersion = d.meta.webui_version || '';
        return;
      }
      showToast((d && d.msg) || '版本信息加载失败', 'error');
    }
  });

  var nav = Alpine.store('nav');
  nav.refresh();
  nav.refreshMeta();
  subscribeEvents('/api/ai/events', {
    onEvent: function() { nav.refresh(); },
    onFallback: function() { nav.refresh(); },
    interval: 15000
  });
});
