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
      error: '',

      scanDir: '',
      scanning: false,
      importing: false,
      importPath: '',

      /* 首页只看 /api/stats 的聚合数：拉全树再递归计数会把首屏成本绑在库的
         大小上；扫描/导入成功后也只重取这一个接口。 */
      init: function() {
        return this.refreshStats();
      },

      refreshStats: async function() {
        try {
          var data = await API.get('/api/stats');
          if (!data || !data.ok || !data.stats) {
            this.fail();
            return;
          }
          var s = data.stats;
          this.files = s.files || 0;
          this.done = s.done_files || 0;
          this.categories = s.categories || 0;
          this.tags = s.tags || 0;
          this.configs = s.configs || 0;
          this.pending = s.pending_suggestions || 0;
          this.running = s.running_tasks || 0;
        } catch (e) {
          this.fail();
        }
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
        } catch (e) {
          API.onError(e);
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
          var r = await fetch('/api/files/import', { method: 'POST', body: new FormData(form) });
          var data = await r.json();
          if (reportResult(data, '', '')) this.refreshStats();
        } catch (e) {
          API.onError(e);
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
