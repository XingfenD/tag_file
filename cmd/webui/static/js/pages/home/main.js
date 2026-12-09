/* ═══════════════════════════════════════════
   TagFile — Home Console (Alpine.js)
   ═══════════════════════════════════════════ */

document.addEventListener('alpine:init', function() {
  Alpine.data('homePage', function() {
    return {
      files: '-',
      done: '-',
      categories: '-',
      tags: '-',
      configs: '-',
      pending: '-',
      running: '-',
      loading: true,
      error: '',
      statsReady: false,
      statsSub: null,

      scanDir: '',
      scanning: false,
      importing: false,
      importPath: '',

      /* 首页只看 /api/stats 的聚合数：拉全树再递归计数会把首屏成本绑在库的
         大小上；扫描/导入成功后也只重取这一个接口。首帧数字直出，之后的推送
         刷新走 count-up，避免后台 AI 改数时控制台无声跳变。 */
      init: function() {
        var self = this;
        this.statsSub = subscribeEvents('/api/ai/events', {
          onEvent: function() { return self.refreshStats(); },
          onFallback: function() { return self.refreshStats(); },
          interval: 5000
        });
        return this.refreshStats();
      },

      destroy: function() {
        if (this.statsSub) this.statsSub();
      },

      countTo: function(key, target) {
        var from = typeof this[key] === 'number' ? this[key] : 0;
        if (from === target) { this[key] = target; return; }
        var self = this;
        var steps = 12;
        var i = 0;
        var timer = setInterval(function() {
          i++;
          var p = i / steps;
          self[key] = Math.round(from + (target - from) * (1 - Math.pow(1 - p, 3)));
          if (i >= steps) { clearInterval(timer); self[key] = target; }
        }, 30);
      },

      refreshStats: async function() {
        var data = await API.get('/api/stats');
        if (!data || !data.ok || !data.stats) {
          this.fail();
          this.loading = false;
          return;
        }
        var s = data.stats;
        var pairs = [
          ['files', s.files || 0],
          ['done', s.done_files || 0],
          ['categories', s.categories || 0],
          ['tags', s.tags || 0],
          ['configs', s.configs || 0],
          ['pending', s.pending_suggestions || 0],
          ['running', s.running_tasks || 0],
        ];
        var self = this;
        pairs.forEach(function(p) {
          if (self.statsReady) self.countTo(p[0], p[1]);
          else self[p[0]] = p[1];
        });
        this.statsReady = true;
        this.error = '';
        this.loading = false;
      },

      fail: function() {
        this.error = '统计加载失败';
        this.files = '?';
        this.done = '?';
        this.categories = '?';
        this.tags = '?';
        this.configs = '?';
        this.pending = '?';
        this.running = '?';
      },

      // 「扫描目录」入口：展开折叠区再滚过去，否则用户落到一条折叠条前还要再点一次。
      openScan: function() {
        this.$dispatch('expand-section', 'home-scan');
        var card = document.getElementById('home-scan');
        if (card) card.scrollIntoView({ behavior: 'smooth', block: 'start' });
      },

      submitScan: async function() {
        if (this.scanning) return;
        this.scanning = true;
        try {
          var data = await API.post('/api/files/scan', { dir: this.scanDir });
          if (reportResult(data, '', '')) this.refreshStats();
        } finally {
          this.scanning = false;
        }
      },

      onFilePicked: function(evt) {
        var f = evt.target.files[0];
        this.importPath = f ? f.name : '';
      },

      submitImport: async function(form) {
        if (this.importing || !form) return;
        this.importing = true;
        try {
          var data = await API.upload('/api/files/import', new FormData(form));
          if (reportResult(data, '', '')) this.refreshStats();
        } finally {
          this.importing = false;
        }
      },

      completionPct: function() {
        var total = Number(this.files) || 0;
        var done = Number(this.done) || 0;
        if (total <= 0) return 0;
        return Math.min(100, Math.round(done * 100 / total));
      }
    };
  });
});
