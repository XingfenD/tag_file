/* ═══════════════════════════════════════════
   TagFile — AI Review Queue Page (Alpine.js)
   发起识别 / 任务状态（SSE 推送）/ 待审建议（多选 + 批量 + 逐条编辑）
   ═══════════════════════════════════════════ */

document.addEventListener('alpine:init', function() {
  Alpine.data('reviewPage', function() {
  var LISTS = {
    tasks: {
      url: '/api/ai/tasks',
      pageKey: 'taskPage', itemsKey: 'tasks', pagKey: 'taskPagination', loadingKey: 'taskLoading',
      errMsg: '任务加载失败', warnMsg: '[review] 任务静默刷新失败，下一次继续:',
      stampKey: 'taskStamp',
      stampOf: function(items, p) { return JSON.stringify([items, p]); }
    },
    suggestions: {
      fetch: function(s) {
        var url = '/api/ai/suggestions?group_by=file&page=' + s.sugPage;
        if (s.sugFilter === 'reuse' || s.sugFilter === 'new') url += '&match=' + s.sugFilter;
        return API.get(url);
      },
      pageKey: 'sugPage', itemsKey: 'sugGroups', dataKey: 'groups', pagKey: 'sugPagination', loadingKey: 'sugLoading',
      errMsg: '建议加载失败', warnMsg: '[review] 建议静默刷新失败，下一次继续:',
      stampKey: 'sugStamp',
      stampOf: function(groups, p) { return JSON.stringify([groups, p]); },
      after: function(p) {
        p.suggestions = [];
        (p.sugGroups || []).forEach(function(g) {
          (g.suggestions || []).forEach(function(s) { p.suggestions.push(s); });
        });
        p.pruneSelected();
      }
    }
  };

  var sel = createSelection('selected');

  return {
      /* ── 发起识别 ── */
      dir: '.',
      recursive: false,
      force: false,
      submitting: false,
      /* 目录联想的候选来自服务端的一次全量列表（已按 scan_exclude 剪枝）；
         页面生命周期内只取一次，拉不到就只是没有候选，手工输入照常可用。 */
      dirOptions: [],
      dirLoaded: false,
      dirLoading: false,
      dirOpen: false,
      dirHighlight: -1,

      /* ── 任务状态 ── */
      tasks: [],
      taskPage: 1,
      taskPagination: {},
      taskLoading: true,
      taskStamp: '',
      aiSub: null,

      /* ── 待审建议 ── */
      suggestions: [],
      sugGroups: [],
      sugPage: 1,
      sugPagination: {},
      sugLoading: true,
      sugStamp: '',
      selected: sel.selected,
      allTags: [],
      busy: false,
      /* 建议表过滤：全部 / 仅复用已有标签 / 仅新词。 */
      sugFilter: 'all',
      lastToggledId: 0,

      /* ── Lifecycle ── */
      init: function() {
        var self = this;
        this.refresh();
        /* SSE 长连接：服务端在任务/建议状态变动时推 change 事件，断线自动重连；
           无 EventSource 环境回退轮询（单源在 core/events.js）。 */
        this.aiSub = subscribeEvents('/api/ai/events', {
          onEvent: function() { self.onPush(); },
          onFallback: function() { self.tick(); },
          interval: 3000
        });
        API.loadAllTagsSafe().then(function(tags) { self.allTags = tags; });
      },

      destroy: function() {
        if (this.aiSub) { this.aiSub(); this.aiSub = null; }
      },

      /* ── Loading ── */
      refresh: async function() {
        await this.loadTasks(false);
        await this.loadSuggestions(false);
      },

      loadTasks: async function(silent) {
        return loadPaged(this, LISTS.tasks, silent);
      },

      loadSuggestions: async function(silent) {
        return loadPaged(this, LISTS.suggestions, silent);
      },

      /* 推送到达：两张表都静默重取，stampOf 保证未变更的表零重赋。 */
      onPush: async function() {
        await this.loadTasks(true);
        await this.loadSuggestions(true);
      },

      /* 无 EventSource 环境的轮询兜底：任务指纹动过才顺带刷建议。 */
      tick: async function() {
        var before = this.taskStamp;
        await this.loadTasks(true);
        if (this.taskStamp !== before) await this.loadSuggestions(true);
      },

      goToTaskPage: function(page) {
        this.taskPage = Math.max(1, page);
        this.loadTasks(false);
      },

      goToSugPage: function(page) {
        this.sugPage = Math.max(1, page);
        this.loadSuggestions(false);
      },

      /* ── 发起识别 ── */
      get dirSuggestions() {
        var q = (this.dir || '').trim().toLowerCase();
        var list = this.dirOptions;
        if (q && q !== '.') {
          list = list.filter(function(p) { return p.toLowerCase().indexOf(q) !== -1; });
        }
        return list.slice(0, 20);
      },

      openDir: function() {
        this.dirOpen = true;
        this.dirHighlight = -1;
        this.loadDirOptions();
      },

      loadDirOptions: async function() {
        if (this.dirLoaded || this.dirLoading) return;
        this.dirLoading = true;
        try {
          var d = await API.get('/api/files/dirs');
          if (d && d.ok) this.dirOptions = d.dirs || [];
          this.dirLoaded = true;
        } catch (err) {
          // 联想候选拉取失败不打扰用户，下次聚焦再试。
        } finally {
          this.dirLoading = false;
        }
      },

      closeDir: function() {
        this.dirOpen = false;
        this.dirHighlight = -1;
      },

      pickDir: function(path) {
        this.dir = path;
        this.closeDir();
      },

      onDirKeydown: function(e) {
        var self = this;
        suggestKeydown(e, {
          items: function() { return self.dirSuggestions; },
          isOpen: function() { return self.dirOpen; },
          open: function() { self.dirOpen = true; },
          close: function() { self.closeDir(); },
          getHighlight: function() { return self.dirHighlight; },
          setHighlight: function(n) { self.dirHighlight = n; },
          pick: function(i) { self.pickDir(self.dirSuggestions[i]); },
          selectFirstOnEnter: false
        });
      },

      submitEnqueue: async function() {
        var dir = (this.dir || '').trim();
        if (!dir) { showToast('请填写目录，. 表示扫描根目录', 'error'); return; }
        this.closeDir();
        this.submitting = true;
        try {
          var d = await API.enqueueAi({
            dir: dir,
            recursive: this.recursive ? 'true' : 'false',
            force: this.force ? 'true' : 'false'
          });
          if (!d) return;
          showToast(d.msg || '已加入队列', 'success');
          var skipped = d.skipped || [];
          if (skipped.length > 0) showToast(skipSummary(skipped), 'info');
          this.refresh();
        } catch (err) {
          API.onError(err);
        } finally {
          this.submitting = false;
        }
      },

      /* ── 任务表 ── */
      taskBadgeClass: function(status) {
        var meta = statusMeta(status);
        return 'badge' + (meta ? ' ' + meta.badgeClass : '');
      },

      taskStatusLabel: function(status) {
        var meta = statusMeta(status);
        return meta ? meta.label : (status || '—');
      },

      thumbIcon: function(name) {
        return iconForName(name);
      },

      isImageThumb: function(id, name) {
        return !!id && iconForName(name) === 'image';
      },

      showTaskError: function(t) {
        Modal.show({
          title: '任务 #' + t.task_id + ' · ' + this.taskStatusLabel(t.status),
          size: 'lg',
          fields: [
            { label: '文件', name: 'file', type: 'static', value: t.file_path || '(文件已不在库里)' },
            { label: '完整原因', name: 'error', type: 'static', value: t.error }
          ],
          saveLabel: '关闭'
        });
      },

      showTaskRaw: async function(t) {
        try {
          var d = await API.get('/api/ai/tasks/' + t.task_id + '/raw');
          if (!d.ok) { showToast(d.msg || '原文加载失败', 'error'); return; }
          var items = d.items || [];
          var fields = items.map(function(it) {
            return { type: 'static', name: 'raw-' + it.frame_index,
                     label: '第 ' + it.frame_index + ' 帧', value: it.raw_text };
          });
          if (fields.length === 0) fields = [{ type: 'static', name: 'raw', value: '(无原文)' }];
          Modal.show({
            title: '任务 #' + t.task_id + ' · 识图原文',
            size: 'lg',
            fields: fields,
            saveLabel: '关闭'
          });
        } catch (err) {
          API.onError(err);
        }
      },

      retryTask: async function(taskID) {
        try {
          var d = await API.post('/api/ai/tasks/retry', { task_id: taskID });
          if (reportResult(d, '任务已重新加入队列', '重试失败')) this.refresh();
        } catch (err) {
          API.onError(err);
        }
      },

      refineTask: async function(taskID) {
        try {
          var d = await API.post('/api/ai/tasks/refine', { task_id: taskID });
          if (reportResult(d, '任务已加入重新整理队列', '重新整理失败')) this.refresh();
        } catch (err) {
          API.onError(err);
        }
      },

      deleteTask: function(t) {
        var self = this;
        var name = '任务 #' + t.task_id;
        confirmDelete('确定删除' + name + '？未审核的建议会一并删除。', '/api/ai/tasks/' + t.task_id, {
          name: name, okMsg: '任务已删除', failMsg: '删除失败',
          onOk: function() { self.refresh(); }
        });
      },

      /* ── 建议表 ── */
      setSugFilter: function(f) {
        if (this.sugFilter === f) return;
        this.sugFilter = f;
        this.sugPage = 1;
        this.lastToggledId = 0;
        this.selected = [];
        this.sugStamp = '';
        this.sugGroups = [];
        this.suggestions = [];
        this.sugPagination = {};
        return this.loadSuggestions(false);
      },

      visibleGroups: function() {
        return this.sugGroups.filter(function(g) {
          return g && g.suggestions && g.suggestions.length > 0;
        });
      },

      fileAllSelected: function(g) {
        if (!g.suggestions.length) return false;
        var self = this;
        return g.suggestions.every(function(s) {
          return self.selected.indexOf(s.suggestion_id) !== -1;
        });
      },

      fileSomeSelected: function(g) {
        if (!g.suggestions.length) return false;
        var self = this;
        var picked = 0;
        g.suggestions.forEach(function(s) {
          if (self.selected.indexOf(s.suggestion_id) !== -1) picked++;
        });
        return picked > 0 && picked < g.suggestions.length;
      },

      toggleFile: function(fileID, checked) {
        var self = this;
        this.visibleGroups().forEach(function(g) {
          if (g.file_id !== fileID) return;
          g.suggestions.forEach(function(s) {
            sel.toggle.call(self, s.suggestion_id, checked);
          });
        });
        this.lastToggledId = 0;
      },

      sugIds: function() {
        var ids = [];
        this.visibleGroups().forEach(function(g) {
          g.suggestions.forEach(function(s) { ids.push(s.suggestion_id); });
        });
        return ids;
      },

      allSelected: function() { return sel.allSelected.call(this, this.sugIds()); },

      pruneSelected: function() { sel.prune.call(this, this.sugIds()); },

      toggleOne: function(id, checked, shift) {
        if (shift && this.lastToggledId) {
          sel.toggleRange.call(this, this.sugIds(), this.lastToggledId, id, checked);
        } else {
          sel.toggle.call(this, id, checked);
        }
        this.lastToggledId = id;
      },

      toggleAll: function(checked) { sel.toggleAll.call(this, this.sugIds(), checked); },

      /* ── 单行与批量审核 ── */
      submitReview: async function(ids, kind, opts) {
        opts = opts || {};
        if (!ids || ids.length === 0) return;
        var approve = kind === 'approve';
        var params = new URLSearchParams();
        ids.forEach(function(id) { params.append('ids', id); });
        this.busy = true;
        try {
          var d = await API.post('/api/ai/suggestions/' + (approve ? 'approve' : 'reject'), params);
          var okFallback = approve
            ? '已通过 ' + (d.approved || ids.length) + ' 条建议'
            : '已拒绝 ' + (d.rejected || ids.length) + ' 条建议';
          var failFallback = opts.batch
            ? (approve ? '批量通过失败' : '批量拒绝失败')
            : (approve ? '通过失败' : '拒绝失败');
          if (!reportResult(d, okFallback, failFallback)) return;
          reportAiFailures(d.failures || []);
          if (opts.clearSelection) this.selected = [];
          this.refresh();
        } catch (err) {
          API.onError(err);
        } finally {
          this.busy = false;
        }
      },

      reviewBatch: function(kind) {
        if (this.selected.length === 0) { showToast('请先勾选建议', 'error'); return; }
        return this.submitReview(this.selected.slice(), kind, { batch: true, clearSelection: true });
      },

      editSuggestion: function(item) {
        var self = this;
        openSuggestionEditModal(item, this.allTags, function() { self.refresh(); });
      },

      /* ── Formatting ── */
      fmtTime: function(s) {
        if (!s) return '—';
        var d = new Date(s);
        if (isNaN(d.getTime())) return s;
        return d.toLocaleString();
      },

      clip: function(s, n) {
        var str = s === undefined || s === null ? '' : String(s);
        return str.length > n ? str.slice(0, n) + '…' : str;
      }
    };
  });
});
