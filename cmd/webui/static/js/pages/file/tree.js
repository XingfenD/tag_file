/* ═══════════════════════════════════════════
   TagFile — File Tree Page (Alpine.js)
   树的全部机制住在 core/tree.js 的 directoryTree 组件里（模板 #file-tree
   挂载）；本页只留批量识别勾选这类页面职责，以及供组件闭包读取的排序状态。组件实例经 $el.querySelector('#file-tree') + Alpine.$data 取
   （x-ref 注册在最近的 x-data 上，页面拿不到嵌套组件）。
   ═══════════════════════════════════════════ */

document.addEventListener('alpine:init', function() {
  Alpine.data('fileTreePage', function() {
    var picks = createSelection('selectedPaths');
    return Object.assign({
      /* 批量识别：勾选的是已索引媒体文件的相对路径（与 File.FilePath 同形） */
      selectedPaths: picks.selectedPaths,
      aiSubmitting: false,
      treeFilter: 'all',
      sortField: 'name',
      sortOrder: 'asc',
      showScanCard: false,

      init: function() {
        /* 排序控件的状态与持久化住在 core 的 sortControls 组件里（键不变：
           tagfile_tree_sort_*）；这里从同一份 sessionStorage 起初值，组件每次
           变更都经 onChange → applySort 镜像回这两个属性——directoryTree 的
           sort 闭包正是读它们，变更即触发组件重渲染。 */
        var st = readSortState('tagfile_tree', { field: 'name', order: 'asc' });
        this.sortField = st.field;
        this.sortOrder = st.order;
      },

      /* 过滤控件的落点：directoryTree 的 filter 闭包读 treeFilter。 */
      setTreeFilter: function(f) { this.treeFilter = f; },

      /* sortControls 组件的 onChange 落点：镜像回页面属性供组件闭包读取。
         存储写入与 orderLabelHtml 文案都由组件负责。 */
      applySort: function(field, order) {
        this.sortField = field;
        this.sortOrder = order;
      },

      /* ── 批量识别勾选 ──
         勾选状态归本页，组件只把 checkbox 的 change 回调进 togglePick；
         复选框自身就是视图状态，组件按需经 getPicks() 同步回 DOM。 */
      togglePick: function(path, checked) {
        if (!path) return;
        picks.toggle.call(this, path, checked);
      },

      /* 组件重取全树前清空勾选（load 是组件方法，清勾选是本页职责）。
         x-ref 注册在最近的 x-data 作用域上——嵌套作用域的 ref 页面拿不到，
         组件实例一律经 DOM 查询 + Alpine.$data 获取。 */
      reloadTree: function() {
        this.selectedPaths = [];
        var el = this.$el.querySelector('#file-tree');
        if (el) return Alpine.$data(el).load();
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
    }, createScanImportState(function() { return this.reloadTree(); }));
  });
});
