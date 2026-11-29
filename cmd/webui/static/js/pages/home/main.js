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

      /* 首页只取一次 /api/stats：聚合数与文件树无关，拉全树再递归计数
         会把首屏成本绑在库的大小上。 */
      init: async function() {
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

      completionPct: function() {
        var total = Number(this.files) || 0;
        var done = Number(this.done) || 0;
        if (total <= 0) return 0;
        return Math.min(100, Math.round(done * 100 / total));
      }
    };
  });
});
