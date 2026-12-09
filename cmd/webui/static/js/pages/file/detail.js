function formatDuration(totalSeconds) {
  var n = Number(totalSeconds);
  if (!isFinite(n) || n < 0) return '';
  n = Math.floor(n);
  var h = Math.floor(n / 3600);
  var m = Math.floor((n % 3600) / 60);
  var s = n % 60;
  var ss = (s < 10 ? '0' : '') + s;
  if (h > 0) return h + ':' + (m < 10 ? '0' : '') + m + ':' + ss;
  return m + ':' + ss;
}

document.addEventListener('alpine:init', function() {

  function detailStamp(d) {
    var f = d.file || {};
    var parts = [
      f.id, f.path, f.name, f.size, f.type, f.tag_cnt, f.tag_done ? 1 : 0, f.ai_status || '',
      d.media_type || '', d.video_playable ? 1 : 0
    ];
    (d.groups || []).forEach(function(g) {
      parts.push('g' + g.id + ':' + g.name + ':' + (g.is_default ? 1 : 0) + ':' + g.tag_count);
    });
    var p = d.pagination || {};
    parts.push('p' + (p.page || 1) + ':' + (p.total || 0) + ':' + (p.total_pages || 0));
    (d.tags || []).forEach(function(t) {
      parts.push('t' + t.id + ':' + t.tag_id + ':' + t.tag_path + ':' + (t.value || '') + ':' + t.category);
    });
    (d.pending_suggestions || []).forEach(function(s) {
      parts.push('s' + s.suggestion_id + ':' + (s.review_status || '') + ':' +
        s.final_category_name + ':' + s.category_name + ':' + s.final_tag_name + ':' + s.tag_name + ':' +
        (s.final_value || '') + ':' + (s.tag_value || '') + ':' +
        (s.matched_tag_path || '') + ':' + (s.matched_tag_id || 0));
    });
    return parts.join('|');
  }

  Alpine.data('fileDetailPage', function() {
    var isRecommend = window.location.pathname === '/files/recommend';
    var page = {
      filePath: '',
      detail: null,
      detailStamp: '',
      currentGroupID: 0,
      currentPage: 1,
      sortField: 'name',
      sortOrder: 'asc',
      allTags: [],
      loading: true,
      switching: false,
      error: '',
      addTagValue: '',
      tagValueChoices: [],
      addTagSelectedId: 0,
      addTagSelectedName: '',
      addTagReset: 0,
      editingGroupID: 0,
      editingGroupName: '',
      addingGroup: false,
      newGroupName: '',
      groupSaving: false,
      recentTags: [],
      stageMeta: '',
      recommend: isRecommend,
      aiWorking: false,
      aiReviewBusy: false,
      aiSub: null,
      stageLoaded: false,

      init: function() {
        this.loadRecentTags();
        if (this.recommend) {
          this.recScope = sessionStorage.getItem('tagfile_recommend_scope') || 'todo';
          this.recSeen = this.readSeen();
        } else {
          this.filePath = pathFromLocation('/files/detail/');
        }

        var st = readSortState('tagfile_detail', { field: 'name', order: 'asc' });
        this.sortField = st.field;
        this.sortOrder = st.order;

        this._onPopState = () => this.onPopState();
        window.addEventListener('popstate', this._onPopState);

        var self = this;
        this.aiSub = subscribeEvents('/api/ai/events', {
          onEvent: function() { self.silentRefresh(); },
          onFallback: function() { self.silentRefresh(); },
          interval: 5000
        });

        this.bootstrap();
      },

      destroy: function() {
        if (this.aiSub) this.aiSub();
        if (this._onPopState) window.removeEventListener('popstate', this._onPopState);
      },

      bootstrap: async function() {
        var tags = await Promise.all([ensureAiSchema(), API.loadAllTagsSafe()]);
        this.allTags = tags[1];
        if (this.recommend) {
          await this.nextFile();
          return;
        }
        this.load();
      },

      resetDraftState: function() {
        this.addTagSelectedId = 0;
        this.addTagSelectedName = '';
        this.addTagValue = '';
        this.tagValueChoices = [];
        this.addTagReset = (this.addTagReset || 0) + 1;
        this.editingGroupID = 0;
        this.editingGroupName = '';
        this.addingGroup = false;
        this.newGroupName = '';
        this.stageLoaded = false;
        this.stageMeta = '';
      },

      beginSwitch: function(newPath) {
        this.filePath = newPath;
        this.currentGroupID = 0;
        this.currentPage = 1;
        this._reqSeq = (this._reqSeq || 0) + 1;
        this.error = '';
        this.resetDraftState();
        this.revealSidebar();
        if (this.detail) this.switching = true;
        else this.loading = true;
        this.load();
      },

      onPopState: function() {
        if (window.location.pathname.indexOf('/files/detail/') !== 0) {
          if (this.recommend) this.nextFile();
          return;
        }
        this.beginSwitch(pathFromLocation('/files/detail/'));
      },

      navigateToFile: function(newPath) {
        history.pushState({ filePath: newPath }, '', '/files/detail/' + encodePath(newPath));
        this.beginSwitch(newPath);
      },

      openViewer: function() {
        if (!this.detail) return;
        var f = this.detail.file;
        var isImg = this.detail.media_type === 'image';
        var isVid = this.detail.media_type === 'video' && this.detail.video_playable;
        if (!isImg && !isVid) return;
        MediaViewer.open({ type: isImg ? 'image' : 'video', src: '/api/files/raw/' + f.id, alt: f.name });
      },

      // 经 document 查树实例：x-ref 不跨嵌套 x-data，且树回调中 this.$el 是树自身。
      treeApi: function() {
        var el = document.getElementById('wb-dir-tree');
        return el ? Alpine.$data(el) : null;
      },

      revealSidebar: function() {
        var t = this.treeApi();
        if (!t || t.loading) return;
        t.reveal(this.filePath);
      },

      refreshSidebarRow: function(f) {
        var t = this.treeApi();
        if (!t) return;
        t.refreshFileRow({path: f.path, tag_cnt: f.tag_cnt, tag_done: f.tag_done, ai_status: f.ai_status});
      },

      applySort: function(field, order) {
        this.sortField = field;
        this.sortOrder = order;
      },

      // seq/path 快照挡住迟到的旧文件响应。
      fetchDetail: async function(opts) {
        var silent = !!(opts && opts.silent);
        var seq = this._reqSeq;
        var path = this.filePath;
        var data = await API.fileDetail(this.filePath, {
          groupId: this.currentGroupID || 0,
          page: this.currentPage || 1
        });
        if (seq !== this._reqSeq || path !== this.filePath) return { stale: true };
        if (!data.ok) return { err: (data.net ? '加载失败' : data.msg) || '文件不存在' };
        if (!data.detail) return { err: '' };
        var d = data.detail;
        if (silent && detailStamp(d) === this.detailStamp) return { unchanged: true };
        var last = clampToLastPage(d.pagination, this.currentPage);
        if (last) this.currentPage = last;
        this.applyDetail(d);
        return { detail: d };
      },

      applyDetail: function(d) {
        if (this.currentGroupID === 0 && d.groups && d.groups.length > 0) {
          this.currentGroupID = d.groups[0].id;
        }
        var switched = !this.detail || this.detail.file.id !== d.file.id;
        if (switched) {
          this.stageLoaded = false;
          this.stageMeta = '';
        }
        this.detail = d;
        this.detailStamp = detailStamp(d);
        var self = this;
        this.refreshSidebarRow(d.file);
        this.$nextTick(function() {
          self.revealSidebar();
          if (switched && typeof document !== 'undefined' && document.querySelector) {
            var list = document.querySelector('.tag-panel .tag-list');
            if (list) list.scrollTop = 0;
            var img = document.querySelector('.stage-view img.stage-media');
            if (img && img.complete && img.naturalWidth > 0 && !self.stageLoaded) {
              self.onMediaLoad({ target: img });
            }
          }
        });
      },

      silentRefresh: async function() {
        if (this.loading || this.switching || !this.detail || !this.filePath) return;
        await this.fetchDetail({ silent: true });
      },

      mirrorFileField: function(f, key, val) {
        f[key] = val;
        this.detailStamp = detailStamp(this.detail);
        this.refreshSidebarRow(f);
      },

      load: async function() {
        var seq = this._reqSeq;
        var r = await this.fetchDetail();
        if (seq === this._reqSeq) {
          this.loading = false;
          this.switching = false;
        }
        if (r.stale) return;
        if (r.detail === undefined) { this.error = r.err || '文件不存在'; return; }
        this.error = '';
      },

      reloadGroupsAndTags: async function() {
        var r = await this.fetchDetail();
        if (r.detail === undefined) return;
      },

      tagCount: function() {
        return (this.detail && this.detail.pagination && this.detail.pagination.total) || 0;
      },

      switchGroup: function(groupID) {
        this.currentGroupID = groupID;
        this.currentPage = 1;
        this.reloadGroupsAndTags();
      },

      loadPage: function(page) {
        this.currentPage = page;
        this.reloadGroupsAndTags();
      },

      // onSave 依赖 throw 触发 inlineEdit 回滚。
      renameFile: async function(newName) {
        var f = this.detail.file;
        var resp = await API.put('/api/files/rename', { file_path: f.path, new_name: newName });
        reportResultOrThrow(resp, '', '重命名失败');
        var idx = f.path.lastIndexOf('/');
        var newPath = idx >= 0 ? f.path.substring(0, idx + 1) + newName : newName;
        this.filePath = newPath;
        f.path = newPath;
        f.name = newName;
        this.detailStamp = detailStamp(this.detail);
        if (typeof history !== 'undefined' && history.replaceState) {
          history.replaceState({ filePath: newPath }, '', fileDetailHref(newPath));
        }
        var t = this.treeApi();
        if (t && t.load) await t.load({ silent: true });
        this.revealSidebar();
      },

      onKeydown: function(e) {
        var t = e.target || {};
        var tag = String(t.tagName || '').toLowerCase();
        var typing = tag === 'input' || tag === 'textarea' || tag === 'select' || t.isContentEditable;

        if (e.key === '/' && !typing) {
          e.preventDefault();
          var input = document.getElementById('add-tag-input');
          if (input) input.focus();
          return;
        }
        if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
          e.preventDefault();
          if (this.recommend) this.doneAndNext();
          else this.toggleTagDone();
          return;
        }
        if (typing) return;
        if ((e.key === '[' || e.key === ']') && !this.recommend) {
          e.preventDefault();
          this.stepFile(e.key === ']' ? 1 : -1);
        }
      },

      stepFile: function(delta) {
        var rows = document.querySelectorAll('#wb-dir-tree .tree-file[data-file-path]:not(.tree-unindexed)');
        var paths = [];
        for (var i = 0; i < rows.length; i++) {
          var p = rows[i].getAttribute('data-file-path');
          if (p) paths.push(p);
        }
        var next = adjacentPath(paths, this.filePath, delta);
        if (next && next !== this.filePath) this.navigateToFile(next);
      },

      onMediaLoad: function(e) {
        var el = e.target || {};
        if (el.tagName === 'IMG' && el.naturalWidth) {
          this.stageMeta = el.naturalWidth + '×' + el.naturalHeight;
        } else if (el.tagName === 'VIDEO') {
          this.stageMeta = formatDuration(el.duration || 0);
        }
        this.stageLoaded = true;
      },

      toggleTagDone: async function() {
        var f = this.detail.file;
        var next = !f.tag_done;
        var resp = await API.post('/api/files/done', { file_path: f.path, done: next ? 'true' : 'false' });
        if (!reportResult(resp, '', '')) return;
        this.mirrorFileField(f, 'tag_done', next);
      },

      aiActionLabel: function() {
        var s = (this.detail && this.detail.file && this.detail.file.ai_status) || '';
        return (!s || s === 'failed') ? 'AI 识别' : '重新识别';
      },

      recognizeAi: function() {
        if (this.aiWorking || !this.detail) return;
        var f = this.detail.file;
        var s = f.ai_status || '';
        var force = s !== '' && s !== 'failed';
        if (!force) { this.submitAiTask(false); return; }
        var self = this;
        showConfirm('该文件已有 AI 结果，重新识别会丢弃尚未审核的建议，确定继续？', function() {
          self.submitAiTask(true);
        }, null, '', { title: '重新识别', confirmText: '重新识别', variant: 'primary' });
      },

      submitAiTask: async function(force) {
        var f = this.detail.file;
        this.aiWorking = true;
        try {
          var p = new URLSearchParams();
          p.append('paths', f.path);
          if (force) p.append('force', 'true');
          var d = await API.enqueueAi(p);
          if (!d) return;
          var mine = (d.skipped || []).filter(function(s) { return s.path === f.path; });
          if (mine.length > 0) { showToast('已跳过: ' + (mine[0].reason || '未知原因'), 'error'); return; }
          showToast(d.msg || '已加入队列', 'success');
          if (this.detail) this.detail.pending_suggestions = [];
          this.mirrorFileField(f, 'ai_status', 'running');
        } finally {
          this.aiWorking = false;
        }
      },

      pendingSuggestions: function() {
        return (this.detail && this.detail.pending_suggestions) || [];
      },

      isDefaultGroupActive: function() {
        var groups = (this.detail && this.detail.groups) || [];
        for (var i = 0; i < groups.length; i++) {
          if (groups[i].id === this.currentGroupID) return !!groups[i].is_default;
        }
        return false;
      },

      postSuggestionReview: async function(ids, kind) {
        if (this.aiReviewBusy || !ids.length) return;
        this.aiReviewBusy = true;
        try {
          if (!await submitAiReview(ids, kind)) return;
          this.reloadGroupsAndTags();
        } finally {
          this.aiReviewBusy = false;
        }
      },

      reviewSuggestion: function(id, kind) {
        return this.postSuggestionReview([id], kind);
      },

      reviewAllSuggestions: function(kind) {
        var ids = this.pendingSuggestions().map(function(s) { return s.suggestion_id; });
        if (!ids.length) return;
        if (kind !== 'reject') { this.postSuggestionReview(ids, kind); return; }
        var self = this;
        showConfirm('拒绝该文件的 ' + ids.length + ' 条待审建议？', function() {
          self.postSuggestionReview(ids, 'reject');
        }, null, '', { title: '全部拒绝', confirmText: '全部拒绝' });
      },

      editPendingSuggestion: function(item) {
        var self = this;
        openSuggestionEditModal(item, this.allTags, function() { self.reloadGroupsAndTags(); });
      },

      onTagPicked: function(evt) {
        this.addTagSelectedId = parseInt(evt.id) || 0;
        this.addTagSelectedName = evt.name || '';
        this.loadTagValueChoices(parseInt(evt.id) || 0);
      },

      readRecentTags: function() {
        try {
          var raw = localStorage.getItem('tagfile_recent_tags');
          var list = JSON.parse(raw || '[]');
          if (!Array.isArray(list)) return [];
          return list.filter(function(t) { return t && t.id; }).slice(0, 8);
        } catch (e) {
          return [];
        }
      },

      loadRecentTags: function() {
        this.recentTags = this.readRecentTags();
      },

      rememberTag: function(tag) {
        if (!tag || !tag.id) return;
        var id = Number(tag.id);
        var list = (this.recentTags || []).filter(function(t) { return Number(t.id) !== id; });
        list.unshift({ id: id, name: tag.name || '' });
        this.recentTags = list.slice(0, 8);
        try {
          localStorage.setItem('tagfile_recent_tags', JSON.stringify(this.recentTags));
        } catch (e) {}
      },

      quickAddRecent: async function(tag) {
        if (!tag || !tag.id) return;
        var body = { file_path: this.filePath, tag_id: tag.id, tag_value: '' };
        if (this.currentGroupID > 0) body.group_id = this.currentGroupID;
        var data = await API.post('/api/files/tag', body);
        if (!reportResult(data, '标签已添加', '')) return;
        this.rememberTag(tag);
        this.reloadGroupsAndTags();
      },

      loadTagValueChoices: async function(tagID) {
        this.addTagValue = '';
        if (!tagID) { this.tagValueChoices = []; return; }
        var data = await API.get('/api/tags/values?tag_id=' + tagID);
        if (data.net) API.onError(data.err || data);
        this.tagValueChoices = data.ok ? (data.values || []) : [];
      },

      submitAddTag: async function() {
        if (!this.addTagSelectedId) { showToast('请从下拉列表中选择标签', 'error'); return; }
        var body = {
          file_path: this.filePath,
          tag_id: this.addTagSelectedId,
          tag_value: this.addTagValue
        };
        if (this.currentGroupID > 0) body.group_id = this.currentGroupID;
        var data = await API.post('/api/files/tag', body);
        if (!reportResult(data, '标签已添加', '')) return;
        this.rememberTag({ id: this.addTagSelectedId, name: this.addTagSelectedName });
        this.addTagSelectedId = 0;
        this.addTagSelectedName = '';
        this.addTagValue = '';
        this.tagValueChoices = [];
        this.addTagReset = (this.addTagReset || 0) + 1;
        this.reloadGroupsAndTags();
      },

      removeFileTag: function(t) {
        var self = this;
        var params = new URLSearchParams();
        params.set('file_path', self.filePath);
        params.set('tag_id', t.tag_id);
        params.set('tag_value', t.value || '');
        if (self.currentGroupID > 0) params.set('group_id', self.currentGroupID);
        confirmDelete('确定删除该标签？', '/api/files/tag?' + params.toString(), {
          okMsg: '标签已删除', failMsg: '', onOk: function() { self.reloadGroupsAndTags(); }
        });
      },

      saveFileTagValue: async function(t, val) {
        var body = new URLSearchParams();
        body.set('id', t.id);
        body.set('value', val);
        var data = await API.put('/api/files/tag', body);
        reportResultOrThrow(data, '值已更新', '更新失败');
        this.reloadGroupsAndTags();
      },

      startRenameGroup: function(g) {
        if (!g || this.groupSaving) return;
        this.addingGroup = false;
        this.newGroupName = '';
        this.editingGroupID = g.id;
        this.editingGroupName = g.name || '';
        this.$nextTick(function() {
          var input = typeof document !== 'undefined' && document.getElementById
            ? document.getElementById('tab-rename-' + g.id) : null;
          if (input) {
            input.focus();
            if (input.select) input.select();
          }
        });
      },

      cancelRenameGroup: function() {
        this.editingGroupID = 0;
        this.editingGroupName = '';
      },

      commitRenameGroup: async function(g) {
        if (!g || this.editingGroupID !== g.id || this.groupSaving) return;
        var next = (this.editingGroupName || '').trim();
        this.editingGroupID = 0;
        this.editingGroupName = '';
        if (!next || next === g.name) return;
        this.groupSaving = true;
        try {
          var body = new URLSearchParams();
          body.set('file_path', this.filePath);
          body.set('group_name', next);
          var data = await API.put('/api/files/group/' + g.id, body);
          if (!reportResult(data, '标签组已重命名', '重命名失败')) return;
          g.name = next;
          if (this.detail) this.detailStamp = detailStamp(this.detail);
          await this.reloadGroupsAndTags();
        } finally {
          this.groupSaving = false;
        }
      },

      startAddGroup: function() {
        if (this.groupSaving) return;
        this.editingGroupID = 0;
        this.editingGroupName = '';
        this.addingGroup = true;
        this.newGroupName = '';
        this.$nextTick(function() {
          var input = typeof document !== 'undefined' && document.getElementById
            ? document.getElementById('tab-add-input') : null;
          if (input) input.focus();
        });
      },

      cancelAddGroup: function() {
        this.addingGroup = false;
        this.newGroupName = '';
      },

      commitAddGroup: async function() {
        if (!this.addingGroup || this.groupSaving) return;
        var name = (this.newGroupName || '').trim();
        this.addingGroup = false;
        this.newGroupName = '';
        if (!name) return;
        this.groupSaving = true;
        try {
          var data = await API.post('/api/files/group', {
            file_path: this.filePath,
            group_name: name
          });
          if (!reportResult(data, '', '创建失败')) return;
          await this.reloadGroupsAndTags();
          var groups = (this.detail && this.detail.groups) || [];
          for (var i = 0; i < groups.length; i++) {
            if (groups[i].name === name && groups[i].id !== this.currentGroupID) {
              this.switchGroup(groups[i].id);
              break;
            }
          }
        } finally {
          this.groupSaving = false;
        }
      },

      removeGroup: function(groupID, groupName) {
        var self = this;
        var params = new URLSearchParams();
        params.set('file_path', self.filePath);
        confirmDelete('确定删除标签组 ' + groupName + '？组内所有标签也会被移除。', '/api/files/group/' + groupID + '?' + params.toString(), {
          name: groupName, okMsg: '标签组已删除', failMsg: '',
          onOk: function() {
            if (self.currentGroupID === groupID) self.currentGroupID = 0;
            self.reloadGroupsAndTags();
          }
        });
      }
    };
    if (isRecommend) {
      Object.defineProperties(page, Object.getOwnPropertyDescriptors(buildRecommendMixin()));
    }
    return page;
  });
});