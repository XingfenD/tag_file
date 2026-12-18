/* TagFile — AI 审核队列页：任务状态（SSE）、待审建议多选/批量/逐条编辑。 */

document.addEventListener('alpine:init', function() {
  Alpine.data('reviewPage', function() {
  var REVIEW_EVENT_FALLBACK_MS = 3000;
  var DIR_SUGGESTION_LIMIT = 20;
  /* Must match --dur-2 (150ms) in pages/review.css. */
  var ROW_EXIT_ANIM_MS = 150;
  var LISTS = {
    tasks: createListLoader({
      url: '/api/ai/tasks',
      pageKey: 'taskPage', itemsKey: 'tasks', pagKey: 'taskPagination', loadingKey: 'taskLoading',
      errMsg: '任务加载失败',
      stampKey: 'taskStamp',
      stampOf: function(items, p) { return JSON.stringify([items, p]); }
    }),
    suggestions: createListLoader({
      fetch: function(s) {
        var url = '/api/ai/suggestions?page=' + s.sugPage;
        if (s.sugFilter === 'reuse' || s.sugFilter === 'new') url += '&match=' + s.sugFilter;
        return API.get(url);
      },
      pageKey: 'sugPage', itemsKey: 'sugGroups', dataKey: 'groups', pagKey: 'sugPagination', loadingKey: 'sugLoading',
      errMsg: '建议加载失败',
      stampKey: 'sugStamp',
      stampOf: function(groups, p) { return JSON.stringify([groups, p]); },
      after: function(p) {
        p.suggestions = [];
        (p.sugGroups || []).forEach(function(g) {
          (g.suggestions || []).forEach(function(s) { p.suggestions.push(s); });
        });
        p.pruneSelected();
      }
    })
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
      taskBusy: {},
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
      exiting: [],

      /* ── Lifecycle ── */
      init: function() {
        var self = this;
        this.refresh();
        /* SSE 长连接：服务端在任务/建议状态变动时推 change 事件，断线自动重连；
           无 EventSource 环境回退轮询（单源在 core/events.js）。 */
        this.aiSub = subscribeEvents('/api/ai/events', {
          onEvent: function() { self.onPush(); },
          onFallback: function() { self.tick(); },
          interval: REVIEW_EVENT_FALLBACK_MS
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
        return LISTS.tasks.load(this, silent);
      },

      loadSuggestions: async function(silent) {
        return LISTS.suggestions.load(this, silent);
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
        return list.slice(0, DIR_SUGGESTION_LIMIT);
      },

      openDir: function() {
        this.dirOpen = true;
        this.dirHighlight = -1;
        this.loadDirOptions();
      },

      loadDirOptions: async function() {
        if (this.dirLoaded || this.dirLoading) return;
        this.dirLoading = true;
        var d = await API.get('/api/files/dirs');
        this.dirLoading = false;
        if (!d || !d.ok) {
          this.dirLoaded = false;
          reportFailure(d, '目录列表加载失败');
          return;
        }
        this.dirOptions = d.dirs || [];
        this.dirLoaded = true;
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
        var self = this;
        await withBusy(this, 'submitting', async function() {
          var d = await API.enqueueAi({
            dir: dir,
            recursive: self.recursive ? 'true' : 'false',
            force: self.force ? 'true' : 'false'
          });
          if (!d) return;
          var queued = d.queued || 0;
          showToast(d.msg || ('已加入队列 ' + queued + ' 个'), queued === 0 ? 'info' : 'success');
          var skipped = d.skipped || [];
          if (skipped.length > 0) showToast(skipSummary(skipped), 'info');
          self.refresh();
        });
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
        await withBusy(this.taskBusy, 'raw:' + t.task_id, async function() {
          var d = await API.get('/api/ai/tasks/' + t.task_id + '/raw');
          if (reportFailure(d, '原文加载失败')) return;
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
        });
      },

      retryTask: async function(taskID) {
        var self = this;
        await withBusy(this.taskBusy, String(taskID), async function() {
          var d = await API.post('/api/ai/tasks/' + taskID + '/retry', {});
          if (reportResult(d, '任务已重新加入队列', '重试失败')) self.refresh();
        });
      },

      refineTask: async function(taskID) {
        var self = this;
        await withBusy(this.taskBusy, String(taskID), async function() {
          var d = await API.post('/api/ai/tasks/' + taskID + '/refine', {});
          if (reportResult(d, '任务已加入重新整理队列', '重新整理失败')) self.refresh();
        });
      },

      deleteTask: function(t) {
        var self = this;
        var name = '任务 #' + t.task_id;
        confirmDelete('确定删除 «' + name + '»？未审核的建议会一并删除。', '/api/ai/tasks/' + t.task_id, {
          okMsg: '任务已删除', failMsg: '删除失败',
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

      get visibleGroups() {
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
        this.visibleGroups.forEach(function(g) {
          if (g.file_id !== fileID) return;
          g.suggestions.forEach(function(s) {
            sel.toggle.call(self, s.suggestion_id, checked);
          });
        });
        this.lastToggledId = 0;
      },

      sugIds: function() {
        var ids = [];
        this.visibleGroups.forEach(function(g) {
          g.suggestions.forEach(function(s) { ids.push(s.suggestion_id); });
        });
        return ids;
      },

      allSelected: function() { return sel.allSelected.call(this, this.sugIds()); },

      someSelected: function() { return sel.someSelected.call(this, this.sugIds()); },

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
        var self = this;
        await withBusy(this, 'busy', async function() {
          if (!await submitAiReview(ids, kind, { batch: opts.batch })) return;
          if (opts.clearSelection) self.selected = [];
          self.exiting = self.exiting.concat(ids);
          await new Promise(function(r) { setTimeout(r, ROW_EXIT_ANIM_MS); });
          try { await self.refresh(); } finally { self.exiting = []; }
        });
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
