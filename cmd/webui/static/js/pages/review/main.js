/* ═══════════════════════════════════════════
   TagFile — AI Review Queue Page (Alpine.js)
   发起识别 / 任务状态（SSE 推送）/ 待审建议（多选 + 批量 + 逐条编辑）
   ═══════════════════════════════════════════ */

document.addEventListener('alpine:init', function() {
  Alpine.data('reviewPage', function() {
  /* 任务表与建议表共用同一条加载骨架：端点、状态键、推送文案都记在这张表里，
     loadList 只写一份。silent（推送触发的静默刷新）不翻 loading 标志也不弹 toast；
     越界 clamp 以 JS 状态为准退到最后一页重取。stampOf 是指纹闸（见 loadPaged）：
     必须覆盖行渲染读到的每个字段和分页位置，漏一个字段就是「变了却不重画」。 */
  var LISTS = {
    tasks: {
      url: '/api/ai/tasks',
      pageKey: 'taskPage', itemsKey: 'tasks', pagKey: 'taskPagination', loadingKey: 'taskLoading',
      errMsg: '任务加载失败', warnMsg: '[review] 任务静默刷新失败，下一次继续:',
      stampKey: 'taskStamp',
      stampOf: function(items, p) {
        return (p.page || 1) + '|' + (p.total || 0) + '|' + items.map(function(t) {
          return [t.task_id, t.status, t.error || '', t.frame_count, t.pending_count,
                  t.updated_at, t.file_path || '', t.file_name || '', t.source_task_id,
                  t.refine_status || '', t.has_raw ? 1 : 0, t.can_refine ? 1 : 0].join(':');
        }).join(',');
      }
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
      stampOf: function(groups, p) {
        return (p.page || 1) + '|' + (p.total || 0) + '|' + (groups || []).map(function(g) {
          return (g.file_id || 0) + ':' + (g.file_path || '') + ':' + (g.suggestions || []).map(function(s) {
            return [s.suggestion_id, s.review_status, s.final_category_name, s.category_name,
                    s.final_tag_name, s.tag_name, s.final_value, s.tag_value,
                    s.matched_tag_path || '', s.file_path || ''].join(':');
          }).join(';');
        }).join(',');
      },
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
      fileCheckSig: '',

      /* ── Lifecycle ── */
      init: function() {
        var self = this;
        this.refresh();
        /* SSE 长连接：服务端在任务/建议状态真正变动时推 change 事件（外加低频保活），
           空闲页面零请求零重画。断线由 EventSource 按服务端 retry 自动重连，
           重连即收到初始事件补齐错过的变更。订阅/兜底机制单源在 core/events.js。 */
        this.aiSub = subscribeEvents('/api/ai/events', {
          onEvent: function() { self.onPush(); },
          onFallback: function() { self.tick(); },
          interval: 3000
        });
        /* 事件委托（x-html 生成的行没有 Alpine 作用域） */
        delegate(this.$el, 'click', {
          retry: function(el, e) {
            e.preventDefault();
            var id = parseInt(el.getAttribute('data-id'), 10);
            if (!isNaN(id)) self.retryTask(id);
          },
          refine: function(el, e) {
            e.preventDefault();
            var id = parseInt(el.getAttribute('data-id'), 10);
            if (!isNaN(id)) self.refineTask(id);
          },
          edit: function(el, e) {
            e.preventDefault();
            var item = self.suggestionById(parseInt(el.getAttribute('data-id'), 10));
            if (item) self.editSuggestion(item);
          },
          'task-error': function(el, e) {
            e.preventDefault();
            var id = parseInt(el.getAttribute('data-id'), 10);
            for (var i = 0; i < self.tasks.length; i++) {
              if (self.tasks[i].task_id === id) { self.showTaskError(self.tasks[i]); return; }
            }
          },
          'task-raw': function(el, e) {
            e.preventDefault();
            var id = parseInt(el.getAttribute('data-id'), 10);
            for (var i = 0; i < self.tasks.length; i++) {
              if (self.tasks[i].task_id === id) { self.showTaskRaw(self.tasks[i]); return; }
            }
          },
          'delete-task': function(el, e) {
            e.preventDefault();
            var id = parseInt(el.getAttribute('data-id'), 10);
            for (var i = 0; i < self.tasks.length; i++) {
              if (self.tasks[i].task_id === id) { self.deleteTask(self.tasks[i]); return; }
            }
          },
          'approve-one': function(el, e) {
            e.preventDefault();
            var id = parseInt(el.getAttribute('data-id'), 10);
            if (!isNaN(id)) self.reviewOne(id, 'approve');
          },
          'reject-one': function(el, e) {
            e.preventDefault();
            var id = parseInt(el.getAttribute('data-id'), 10);
            if (!isNaN(id)) self.reviewOne(id, 'reject');
          }
        });
        delegate(this.$el, 'change', {
          'select-all': function(el) { self.toggleAll(el.checked); },
          'toggle-file': function(el) {
            self.toggleFile(parseInt(el.getAttribute('data-file-id'), 10), el.checked);
          },
          toggle: function(el, e) {
            var id = parseInt(el.getAttribute('data-id'), 10);
            if (!isNaN(id)) self.toggleOne(id, el.checked, !!(e && e.shiftKey));
          }
        });
        // 标签名自动补全的数据源；拉不到就只是没有候选，不影响审核本身。
        API.loadAllTagsSafe().then(function(tags) { self.allTags = tags; });
      },

      // 离开组件时关掉长连接/定时器，别让它们对着已卸载的组件继续刷新。
      destroy: function() {
        if (this.aiSub) { this.aiSub(); this.aiSub = null; }
      },

      /* ── Loading ── */
      refresh: async function() {
        await this.loadTasks(false);
        await this.loadSuggestions(false);
      },

      loadTasks: async function(silent) {
        return this.loadList('tasks', silent);
      },

      loadSuggestions: async function(silent) {
        return this.loadList('suggestions', silent);
      },

      loadList: async function(which, silent) {
        return loadPaged(this, LISTS[which], silent);
      },

      /* 推送到达：两张表都静默重取。事件不带载荷（列表端点仍是唯一事实源），
         审核动作只动建议不动任务指纹，所以不能只看任务表；stampOf 保证数据
         没变的那张表一个 DOM 节点都不重建。 */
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
        // 默认值 "." 不是一个筛选词：聚焦时给出全部候选，输入才收窄。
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
          // 联想候选是锦上添花：请求失败不打扰用户，下次聚焦再试。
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

      /* 键位语义单源在 core/components.js 的 suggestKeydown；目录联想的差异是
         Enter 只在真正高亮时吃键，否则照常提交发起识别表单。 */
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
      taskRowsHtml: function() {
        var self = this;
        return this.tasks.map(function(t) {
          var fileCell = t.file_path
            ? fileThumbHtml(t.file_id, t.file_name || t.file_path, 'file-thumb-sm file-thumb-preview') +
              ' <a href="' + escHtml(fileDetailHref(t.file_path)) + '" title="' + escHtml(t.file_path) + '">' +
              escHtml(t.file_name || t.file_path) + '</a>'
            : '<span class="text-muted">文件已不在库里</span>';
          return '<tr>' +
            '<td class="col-id" data-label="任务">' + escHtml(t.task_id) + '</td>' +
            '<td data-label="文件">' + fileCell + '</td>' +
            '<td data-label="状态">' + self.taskBadgeHtml(t) + '</td>' +
            '<td data-label="帧数">' + escHtml(t.frame_count) + '</td>' +
            '<td data-label="待审" title="该文件尚未审核的建议数">' + escHtml(t.pending_count) + '</td>' +
            '<td class="text-muted fs-sm" data-label="更新时间">' + escHtml(self.fmtTime(t.updated_at)) + '</td>' +
            '<td class="col-actions" data-label="操作">' +
              /* 「重新整理」只认服务端算好的 can_refine（= has_raw 且整理端点开启，
                 前端不读配置），「原文」只认 has_raw——看原文不受端点开关限制；
                 两者都只对跑完/失败的行出现——queued 还没有原文，running 即便已
                 存下部分帧也不该对半跑的产物下手。 */
              (t.can_refine && (t.status === 'done' || t.status === 'failed')
                ? '<button class="btn btn-default btn-sm" data-action="refine" data-id="' + escHtml(t.task_id) + '">重新整理</button>'
                : '') +
              (t.has_raw && (t.status === 'done' || t.status === 'failed')
                ? '<button class="btn btn-default btn-sm" data-action="task-raw" data-id="' + escHtml(t.task_id) + '">原文</button>'
                : '') +
              /* running gets the button too: a row left running by a dead process is
                 never claimed again, so without it that file has no way out. The
                 server decides which running rows are actually stalled — retrying a
                 live one comes back refused. */
              (t.status === 'failed' || t.status === 'running'
                ? '<button class="btn btn-default btn-sm" data-action="retry" data-id="' + escHtml(t.task_id) + '">重试</button>'
                : '') +
              '<button class="btn btn-danger btn-sm" data-action="delete-task" data-id="' + escHtml(t.task_id) + '">删除</button>' +
            '</td></tr>';
        }).join('');
      },

      taskBadgeHtml: function(t) {
        var meta = statusMeta(t.status);
        var cls = 'badge' + (meta ? ' ' + meta.badgeClass : '');
        var badge = '<span class="' + cls + '">' + escHtml(this.taskStatusLabel(t.status)) + '</span>';
        /* 整理失败是第二段（refine）的终局徽章；pending 不渲染——它可能是
           写入失败或中途退出的残留，不是活跃状态，只有 failed 说明一切。 */
        if (t.refine_status === 'failed') badge += ' <span class="badge badge-red">整理失败</span>';
        // Error 不是失败标记：done 的任务也可能带着「超出上限被丢弃」的说明。
        // 原因不内联摆在状态列，点徽章旁的「详情」开模态看全文。
        if (t.error) {
          return '<span class="task-error-trigger" data-action="task-error" data-id="' + escHtml(t.task_id) + '">' +
            badge + ' <span class="task-error-hint">详情</span></span>';
        }
        return badge;
      },

      /* 完整原因进只读模态：static 字段渲染成纯文本块（保留换行、可选中、
         长了滚动），不是输入框——没有焦点环、没有拖拽角、没有文本光标。 */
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

      /* 识图原文：一帧一个只读 static 字段，帧序由服务端排好；重整理任务
         自己不存原文，端点已按源任务解析。items 为空（服务端保证非 nil）
         时给单个「(无原文)」占位字段。 */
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

      taskStatusLabel: function(status) {
        var meta = statusMeta(status);
        return meta ? meta.label : (status || '—');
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
      /* 过滤在服务端：match 参数决定这一页返回哪些文件与建议，
         所以切换过滤要回到第 1 页并丢弃上一页的勾选。 */
      setSugFilter: function(f) {
        if (this.sugFilter === f) return;
        this.sugFilter = f;
        this.sugPage = 1;
        this.lastToggledId = 0;
        this.selected = [];
        this.sugStamp = '';
        /* 新过滤的响应回来前不展示旧过滤的行。 */
        this.sugGroups = [];
        this.suggestions = [];
        this.sugPagination = {};
        return this.loadSuggestions(false);
      },

      /* 服务端按文件分组；并发窗口里建议可能已被审掉，空组不渲染。 */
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

      /* x-html 生成的文件全选框不会经过 Alpine，indeterminate 只能在渲染后
         写回 DOM；同步先读状态建立 x-effect 依赖，DOM 写入放到下一 tick。 */
      syncFileChecks: function() {
        var self = this;
        var groups = this.visibleGroups();
        var sig = (this.sugStamp || '') + '|' + groups.map(function(g) {
          return g.file_id + ':' + g.suggestions.map(function(s) {
            return self.selected.indexOf(s.suggestion_id) !== -1 ? '1' : '0';
          }).join('');
        }).join(',');
        if (sig === this.fileCheckSig) return;
        this.fileCheckSig = sig;
        this.$nextTick(function() {
          if (!self.$el || !self.$el.querySelectorAll) return;
          var boxes = self.$el.querySelectorAll('[data-action="toggle-file"]');
          for (var i = 0; i < boxes.length; i++) {
            var id = parseInt(boxes[i].getAttribute('data-file-id'), 10);
            for (var j = 0; j < groups.length; j++) {
              if (groups[j].file_id === id) {
                boxes[i].indeterminate = self.fileSomeSelected(groups[j]);
                break;
              }
            }
          }
        });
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

      sugRowHtml: function(s) {
        var id = s.suggestion_id;
        var matchCell = s.matched_tag_path
          ? '<span class="badge badge-done" title="匹配到已有标签，通过时直接复用">复用</span> ' + escHtml(s.matched_tag_path)
          : '<span class="badge" title="未匹配到已有标签，通过时按最终名称新建或复用">新词</span>';
        return '<tr>' +
          '<td data-label=""><input type="checkbox" data-action="toggle" data-id="' + escHtml(id) + '"' +
            (this.selected.indexOf(id) !== -1 ? ' checked' : '') + '></td>' +
          '<td data-label="分类">' + this.valueCell(s.final_category_name, s.category_name) + '</td>' +
          '<td data-label="标签">' + this.valueCell(s.final_tag_name, s.tag_name) + '</td>' +
          '<td data-label="值">' + this.valueCell(s.final_value, s.tag_value) + '</td>' +
          '<td data-label="识别匹配">' + matchCell + '</td>' +
          '<td class="col-actions" data-label="操作">' +
            '<button class="btn btn-ghost btn-sm" title="通过" aria-label="通过" data-action="approve-one" data-id="' + escHtml(id) + '">' + iconHtml('check') + '</button>' +
            '<button class="btn btn-ghost btn-sm" title="拒绝" aria-label="拒绝" data-action="reject-one" data-id="' + escHtml(id) + '">' + iconHtml('close') + '</button>' +
            '<button class="btn btn-default btn-sm" data-action="edit" data-id="' + escHtml(id) + '">编辑</button></td>' +
          '</tr>';
      },

      sugGroupHtml: function(g) {
        var self = this;
        var fileCell = g.file_path
          ? fileThumbHtml(g.file_id, g.file_path, 'file-thumb-sm file-thumb-preview') +
            ' <a class="sug-file-path" href="' + escHtml(fileDetailHref(g.file_path)) + '" title="' + escHtml(g.file_path) + '">' +
            escHtml(g.file_path) + '</a>'
          : '<span class="text-muted">文件已不在库里</span>';
        var rows = g.suggestions.map(function(s) { return self.sugRowHtml(s); }).join('');
        return '<section class="sug-file">' +
          '<div class="sug-file-head">' +
            '<input type="checkbox" data-action="toggle-file" data-file-id="' + escHtml(g.file_id) + '"' +
              ' aria-label="选择该文件的全部建议"' +
              (this.fileAllSelected(g) ? ' checked' : '') + '>' +
            fileCell +
            '<span class="badge">' + g.suggestions.length + ' 条</span>' +
          '</div>' +
          '<div class="table-wrap"><table>' +
            '<thead><tr><th class="col-w-32"></th><th>分类</th><th>标签</th><th>值</th><th>识别匹配</th><th class="col-w-70">操作</th></tr></thead>' +
            '<tbody>' + rows + '</tbody></table></div>' +
        '</section>';
      },

      sugGroupsHtml: function() {
        var self = this;
        return this.visibleGroups().map(function(g) { return self.sugGroupHtml(g); }).join('');
      },

      // 生效值 + （被改过的）模型原建议；final_* 入库时已 trim，这里直接使用。
      valueCell: function(cur, raw) {
        if (!cur) return '<span class="text-muted">—</span>';
        var html = escHtml(cur);
        if (cur !== raw) {
          html += ' <span class="text-muted" style="font-size:11px;cursor:default" title="模型建议: ' +
            escHtml(raw) + '">（原 ' + escHtml(this.clip(raw || '(空)', 20)) + '）</span>';
        }
        return html;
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

      suggestionById: function(id) {
        for (var i = 0; i < this.suggestions.length; i++) {
          if (this.suggestions[i].suggestion_id === id) return this.suggestions[i];
        }
        return null;
      },

      /* ── 单行审核 ── */
      reviewOne: async function(id, kind) {
        var approve = kind === 'approve';
        var params = new URLSearchParams();
        params.append('ids', id);
        this.busy = true;
        try {
          var d = await API.post('/api/ai/suggestions/' + (approve ? 'approve' : 'reject'), params);
          if (!reportResult(d, approve ? '已通过 1 条建议' : '已拒绝 1 条建议',
              approve ? '通过失败' : '拒绝失败')) return;
          this.reportFailures(d.failures || []);
          this.refresh();
        } catch (err) {
          API.onError(err);
        } finally {
          this.busy = false;
        }
      },

      /* ── 批量审核 ── */
      reviewBatch: async function(kind) {
        if (this.selected.length === 0) { showToast('请先勾选建议', 'error'); return; }
        var approve = kind === 'approve';
        var params = new URLSearchParams();
        this.selected.forEach(function(id) { params.append('ids', id); });
        this.busy = true;
        try {
          var d = await API.post('/api/ai/suggestions/' + (approve ? 'approve' : 'reject'), params);
          if (!reportResult(d,
              approve ? '已通过 ' + (d.approved || 0) + ' 条建议' : '已拒绝 ' + (d.rejected || 0) + ' 条建议',
              approve ? '批量通过失败' : '批量拒绝失败')) return;
          this.reportFailures(d.failures || []);
          this.selected = [];
          this.refresh();
        } catch (err) {
          API.onError(err);
        } finally {
          this.busy = false;
        }
      },

      reportFailures: function(failures) {
        var shown = Math.min(failures.length, 3);
        for (var i = 0; i < shown; i++) {
          showToast('建议 #' + failures[i].id + ' 未处理: ' + (failures[i].msg || '未知原因'), 'error');
        }
        if (failures.length > shown) showToast('另有 ' + (failures.length - shown) + ' 条未处理', 'error');
      },

      /* ── 逐条编辑 ──
         标签名字段带自动补全：选中已有标签就是把建议合并到该标签，
         因为 Approve 会按名复用已有标签而不是新建。 */
      editSuggestion: function(item) {
        var self = this;
        Modal.show({
          title: '编辑建议 #' + item.suggestion_id,
          size: 'lg',
          fields: [
            { label: '分类', name: 'category_name', value: item.final_category_name,
              placeholder: '已有分类名', help: '必须是已有分类：通过时不会自动新建分类。' },
            { label: '标签名', name: 'tag_name', value: item.final_tag_name, required: true,
              placeholder: '输入以搜索已有标签...', autocomplete: { tags: this.allTags },
              help: '输入新名称将在通过时新建；选择已有标签则直接复用。' },
            { label: '值', name: 'tag_value', value: item.final_value, placeholder: '可选' }
          ],
          onSave: async function(values) {
            var tagName = (values.tag_name || '').trim();
            var d = await API.put('/api/ai/suggestions/' + item.suggestion_id, {
              category_name: (values.category_name || '').trim(),
              tag_name: tagName,
              tag_value: (values.tag_value || '').trim()
            });
            if (!reportResult(d, '建议已更新', '更新失败')) return false;
            self.refresh();
          }
        });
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
