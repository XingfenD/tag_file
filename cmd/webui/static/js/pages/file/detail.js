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
    var tree = null;
    var origin = new URLSearchParams((window.location && window.location.search) || '').get('from');
    var isRecommend = window.location.pathname === '/files/recommend' || origin === 'recommend';
    var reqSeq = createSeq();
    var contentSeq = createSeq();
    var valueSeq = createSeq();
    var page = {
      filePath: '',
      from: '',
      detail: null,
      detailStamp: '',
      currentGroupID: 0,
      currentPage: 1,
      allTags: [],
      loading: true,
      switching: false,
      tagsLoading: false,
      error: '',
      addTagValue: '',
      tagValueChoices: [],
      addTagSelectedId: 0,
      addTagSelectedName: '',
      addTagReset: 0,

      tagValueOptions: function() {
        return [{ value: '', label: '可选值' }].concat(
          (this.tagValueChoices || []).map(function(v) { return { value: v.value, label: v.value }; })
        );
      },
      /* 标签组页签的行内改名 / 新建。 */
      groupEditor: createInlineRowEditor({
        emptyID: 0,
        rename: async function(item, next) {
          var data = await API.put('/api/files/group/' + item.id, {
            file_path: this.filePath,
            group_name: next
          });
          return reportResult(data, '标签组已重命名', '重命名失败');
        },
        create: async function(name) {
          var data = await API.post('/api/files/group', {
            file_path: this.filePath,
            group_name: name
          });
          if (!reportResult(data, '', '创建失败')) return null;
          return data.id;
        },
        onRenamed: function(item, next) {
          /* 组名只出现在页签本身，乐观改写 + 重算 stamp 即可，无需整份重载。 */
          item.name = next;
          if (this.detail) this.detailStamp = detailStamp(this.detail);
        },
        onCreated: function(id) {
          this.switchGroup(id);
        }
      }),
      recentTags: [],
      stageMeta: '',
      recommend: isRecommend,
      aiWorking: false,
      aiReviewBusy: false,
      tagDoneBusy: false,
      tagAdding: false,
      aiSub: null,
      stageLoaded: false,

      init: function() {
        this.groupEditor.page = this;
        this.loadRecentTags();
        if (this.recommend) {
          this.recScope = readSession('tagfile_recommend_scope', '') || 'todo';
          this.recSeen = this.readSeen();
          this.restoreRecommendProgress(window.location.pathname.indexOf('/files/detail/') === 0
            ? pathFromLocation('/files/detail/')
            : '');
        } else {
          this.filePath = pathFromLocation('/files/detail/');
        }
        this.from = this.recommend ? 'recommend' : this.readOrigin();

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
          if (window.location.pathname.indexOf('/files/detail/') === 0) {
            await this.beginSwitch(pathFromLocation('/files/detail/'));
            return;
          }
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
        this.groupEditor.cancelRename();
        this.groupEditor.cancelAdd();
        this.stageLoaded = false;
        this.stageMeta = '';
      },

      beginSwitch: function(newPath) {
        this.filePath = newPath;
        if (this.recommend) this.recEmpty = false;
        this.currentGroupID = 0;
        this.currentPage = 1;
        reqSeq.bump();
        /* 换文件时作废在途的标签区刷新，并清掉它的忙碌态。 */
        contentSeq.bump();
        this.tagsLoading = false;
        this.error = '';
        this.resetDraftState();
        this.revealSidebar();
        if (this.detail) this.switching = true;
        else this.loading = true;
        return this.load();
      },

      readOrigin: function() {
        var search = (window.location && window.location.search) || '';
        var from = new URLSearchParams(search).get('from');
        return from === 'search' || from === 'review' || from === 'recommend' ? from : '';
      },

      get backHref() {
        if (this.from === 'search') return '/search';
        if (this.from === 'review') return '/review';
        return '/files';
      },

      get backLabel() {
        if (this.from === 'search') return '返回标签搜索';
        if (this.from === 'review') return '返回 AI 打标';
        return '返回文件列表';
      },

      onPopState: function() {
        if (window.location.pathname.indexOf('/files/detail/') !== 0) {
          if (this.recommend) this.nextFile();
          return;
        }
        this.from = this.readOrigin();
        this.beginSwitch(pathFromLocation('/files/detail/'));
      },

      navigateToFile: function(newPath) {
        history.pushState({ filePath: newPath, from: this.from }, '', fileDetailHref(newPath, this.from));
        return this.beginSwitch(newPath);
      },

      openViewer: function() {
        if (!this.detail) return;
        var f = this.detail.file;
        var isImg = this.detail.media_type === 'image';
        var isVid = this.detail.media_type === 'video' && this.detail.video_playable;
        if (!isImg && !isVid) return;
        MediaViewer.open({ type: isImg ? 'image' : 'video', src: '/api/files/raw/' + f.id, alt: f.name });
      },

      connectTree: function(api) {
        tree = api;
        return function() {
          if (tree === api) tree = null;
        };
      },

      revealSidebar: function() {
        if (tree) tree.reveal(this.filePath);
      },

      refreshSidebarRow: function(f) {
        if (!tree) return;
        tree.refreshFileRow({path: f.path, tag_cnt: f.tag_cnt, tag_done: f.tag_done, ai_status: f.ai_status});
      },

      fetchDetail: async function(opts) {
        var silent = !!(opts && opts.silent);
        var contentToken = opts && opts.contentSeq;
        var seq = reqSeq.current();
        var path = this.filePath;
        var groupID = this.currentGroupID || 0;
        var page = this.currentPage || 1;
        var data = await API.fileDetail(this.filePath, { groupId: groupID, page: page });
        if (!reqSeq.isCurrent(seq) || path !== this.filePath) return { stale: true };
        if ((this.currentGroupID || 0) !== groupID || (this.currentPage || 1) !== page) return { stale: true };
        if (!data.ok) return { err: (data.net ? '加载失败' : data.msg) || '文件不存在' };
        if (!data.detail) return { err: '' };
        if (contentToken != null && !contentSeq.isCurrent(contentToken)) return { stale: true };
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
          if (switched) {
            var list = self.$el.querySelector('.tag-list');
            if (list) list.scrollTop = 0;
            var img = self.$el.querySelector('img.stage-media');
            if (img && img.complete && img.naturalWidth > 0 && !self.stageLoaded) {
              self.onMediaLoad({ target: img });
            }
          }
        });
      },

      silentRefresh: async function() {
        if (this.loading || this.switching || this.tagsLoading || !this.detail || !this.filePath) return;
        var token = contentSeq.current();
        await this.fetchDetail({ silent: true, contentSeq: token });
      },

      mirrorFileField: function(f, key, val) {
        f[key] = val;
        this.detailStamp = detailStamp(this.detail);
        this.refreshSidebarRow(f);
      },

      load: async function() {
        var seq = reqSeq.current();
        var r = await this.fetchDetail();
        if (reqSeq.isCurrent(seq)) {
          this.loading = false;
          this.switching = false;
        }
        if (r.stale) return;
        if (r.detail === undefined) { this.error = r.err || '文件不存在'; return; }
        this.error = '';
      },

      reloadGroupsAndTags: async function() {
        var seq = contentSeq.next();
        this.tagsLoading = true;
        var r = await this.fetchDetail({ contentSeq: seq });
        if (!contentSeq.isCurrent(seq)) return;
        this.tagsLoading = false;
        if (r.stale) return;
        if (r.detail === undefined) { showToast(r.err || '标签加载失败', 'error'); return; }
        this.error = '';
      },

      get tagCount() {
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
          history.replaceState({ filePath: newPath, from: this.from }, '', fileDetailHref(newPath, this.from));
        }
        if (tree) await tree.reload({ silent: true });
        this.revealSidebar();
      },

      onKeydown: function(e) {
        var t = e.target || {};
        var tag = String(t.tagName || '').toLowerCase();
        var typing = tag === 'input' || tag === 'textarea' || tag === 'select' || t.isContentEditable;

        if (e.key === '/' && !typing) {
          e.preventDefault();
          var form = this.$el.querySelector('.tag-add-form');
          var input = form && form.elements ? form.elements.namedItem('tag') : null;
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
        if (!tree) return;
        var next = tree.adjacent(this.filePath, delta);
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
        if (!this.detail) return;
        var self = this;
        await withBusy(this, 'tagDoneBusy', async function() {
          var f = self.detail.file;
          var next = !f.tag_done;
          var resp = await API.post('/api/files/done', { file_path: f.path, done: next ? 'true' : 'false' });
          if (!reportResult(resp, '', '')) return;
          self.mirrorFileField(f, 'tag_done', next);
        });
      },

      get aiActionLabel() {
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
        }, null, { title: '重新识别', confirmText: '重新识别', variant: 'primary' });
      },

      submitAiTask: async function(force) {
        var self = this;
        await withBusy(this, 'aiWorking', async function() {
          var f = self.detail.file;
          var p = new URLSearchParams();
          p.append('paths', f.path);
          if (force) p.append('force', 'true');
          var d = await API.enqueueAi(p);
          if (!d) return;
          var mine = (d.skipped || []).filter(function(s) { return s.path === f.path; });
          if (mine.length > 0) { showToast('已跳过: ' + (mine[0].reason || '未知原因'), 'error'); return; }
          showToast(d.msg || '已加入队列', 'success');
          if (self.detail) self.detail.pending_suggestions = [];
          self.mirrorFileField(f, 'ai_status', 'running');
        });
      },

      get pendingSuggestions() {
        return (this.detail && this.detail.pending_suggestions) || [];
      },

      get isDefaultGroupActive() {
        var groups = (this.detail && this.detail.groups) || [];
        for (var i = 0; i < groups.length; i++) {
          if (groups[i].id === this.currentGroupID) return !!groups[i].is_default;
        }
        return false;
      },

      postSuggestionReview: async function(ids, kind) {
        if (!ids.length) return;
        var self = this;
        await withBusy(this, 'aiReviewBusy', async function() {
          if (!await submitAiReview(ids, kind)) return;
          await self.reloadGroupsAndTags();
        });
      },

      reviewSuggestion: function(id, kind) {
        return this.postSuggestionReview([id], kind);
      },

      reviewAllSuggestions: function(kind) {
        var ids = this.pendingSuggestions.map(function(s) { return s.suggestion_id; });
        if (!ids.length) return;
        if (kind !== 'reject') return this.postSuggestionReview(ids, kind);
        var self = this;
        showConfirm('拒绝该文件的 ' + ids.length + ' 条待审建议？', function() {
          return self.postSuggestionReview(ids, 'reject');
        }, null, { title: '全部拒绝', confirmText: '全部拒绝' });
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
        var list = readStoredJSON(localStorage, 'tagfile_recent_tags', []);
        if (!Array.isArray(list)) return [];
        return list.filter(function(t) { return t && t.id; }).slice(0, 8);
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
        writeStored(localStorage, 'tagfile_recent_tags', JSON.stringify(this.recentTags));
      },

      quickAddRecent: async function(tag) {
        if (!tag || !tag.id) return;
        var self = this;
        await withBusy(this, 'tagAdding', async function() {
          var body = { file_path: self.filePath, tag_id: tag.id, tag_value: '' };
          if (self.currentGroupID > 0) body.group_id = self.currentGroupID;
          var data = await API.post('/api/files/tag', body);
          if (!reportResult(data, '标签已添加', '')) return;
          self.rememberTag(tag);
          self.reloadGroupsAndTags();
        });
      },

      loadTagValueChoices: async function(tagID) {
        var seq = valueSeq.next();
        this.addTagValue = '';
        if (!tagID) { this.tagValueChoices = []; return; }
        var data = await API.get('/api/tags/values?tag_id=' + tagID);
        if (!valueSeq.isCurrent(seq)) return;
        if (!data.ok) { reportFailure(data, '标签预设值加载失败'); this.tagValueChoices = []; return; }
        this.tagValueChoices = data.values || [];
      },

      submitAddTag: async function() {
        if (!this.addTagSelectedId) { showToast('请从下拉列表中选择标签', 'error'); return; }
        var self = this;
        await withBusy(this, 'tagAdding', async function() {
          var body = {
            file_path: self.filePath,
            tag_id: self.addTagSelectedId,
            tag_value: self.addTagValue
          };
          if (self.currentGroupID > 0) body.group_id = self.currentGroupID;
          var data = await API.post('/api/files/tag', body);
          if (!reportResult(data, '标签已添加', '')) return;
          self.rememberTag({ id: self.addTagSelectedId, name: self.addTagSelectedName });
          self.addTagSelectedId = 0;
          self.addTagSelectedName = '';
          self.addTagValue = '';
          self.tagValueChoices = [];
          self.addTagReset = (self.addTagReset || 0) + 1;
          self.reloadGroupsAndTags();
        });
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

      removeGroup: function(groupID, groupName) {
        var self = this;
        var params = new URLSearchParams();
        params.set('file_path', self.filePath);
        confirmDelete('确定删除标签组 «' + groupName + '»？组内所有标签也会被移除。', '/api/files/group/' + groupID + '?' + params.toString(), {
          okMsg: '标签组已删除', failMsg: '',
          onOk: function() {
            if (self.currentGroupID === groupID) self.currentGroupID = 0;
            self.reloadGroupsAndTags();
          }
        });
      }
    };
    Object.assign(page, createSortState('tagfile_detail', { field: 'name', order: 'asc' }));
    if (isRecommend) {
      Object.defineProperties(page, Object.getOwnPropertyDescriptors(buildRecommendMixin()));
    }
    return page;
  });
});