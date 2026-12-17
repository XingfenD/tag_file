/* TagFile — File Tree Page (Alpine.js)
   本页只负责批量识别勾选与排序状态；树的机制在 core/tree.js 的 directoryTree。 */

document.addEventListener('alpine:init', function() {
  Alpine.data('fileTreePage', function() {
    var tree = null;
    var picks = createSelection('selectedPaths');
    return Object.assign({
      /* 批量识别：勾选的是已索引媒体文件的相对路径（与 File.FilePath 同形） */
      selectedPaths: picks.selectedPaths,
      aiSubmitting: false,
      treeFilter: 'all',
      showScanCard: false,

      /* 过滤控件的落点：directoryTree 的 filter 闭包读 treeFilter。 */
      setTreeFilter: function(f) { this.treeFilter = f; },

      /* ── 批量识别勾选 ──
         勾选状态归本页，组件只把 checkbox 的 change 回调进 togglePick；
         复选框自身就是视图状态，组件按需经 getPicks() 同步回 DOM。 */
      togglePick: function(path, checked) {
        if (!path) return;
        picks.toggle.call(this, path, checked);
      },

      connectTree: function(api) {
        tree = api;
        return function() {
          if (tree === api) tree = null;
        };
      },

      reloadTree: function() {
        this.selectedPaths = [];
        if (tree) return tree.reload();
      },

      onTreeLoaded: function(state) {
        this.showScanCard = !!(state && state.isEmpty && !state.error);
      },

      submitSelected: async function() {
        if (this.selectedPaths.length === 0) return;
        var self = this;
        await withBusy(this, 'aiSubmitting', async function() {
          // paths 用重复键：URLSearchParams 实例会被 API.post 原样透传，
          // 换成对象字面量里的数组只会拼成一个逗号串。
          var p = new URLSearchParams();
          self.selectedPaths.forEach(function(path) { p.append('paths', path); });
          var d = await API.enqueueAi(p);
          if (!d) return;
          // 全部被入队过滤跳过时返回 queued=0，此时按告警提示而非成功提示。
          // 但「已加入队列 0 个」用 info 播报，别把空手而归染成绿色。
          var queued = d.queued || 0;
          showToast(d.msg || ('已加入队列 ' + queued + ' 个'), queued === 0 ? 'info' : 'success');
          var skipped = d.skipped || [];
          if (skipped.length > 0) showToast(skipSummary(skipped), 'info');
          self.reloadTree();
        });
      }
    }, createSortState('tagfile_tree', { field: 'name', order: 'asc' }), createScanImportState(function() { return this.reloadTree(); }));
  });
});
