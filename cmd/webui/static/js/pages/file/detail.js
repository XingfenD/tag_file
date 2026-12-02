/* ═══════════════════════════════════════════
   TagFile — File Detail Workbench (Alpine.js)
   流水线：推荐 → 看内容 → 打标 → 完成并下一个；
   推荐阶段的状态与抽题逻辑在 pages/file/recommend.js（recommendMixin）。
   也支持从 URL / 目录侧栏直接打开某个文件。
   ═══════════════════════════════════════════ */

document.addEventListener('alpine:init', function() {

  /* 推送刷新的防闪烁闸（loadPaged stampOf 的详情版）：指纹覆盖工作台渲染读到的
     全部字段——文件身份/状态、媒体能力、组、待审建议、当前页标签、分页位置。
     SSE 保活落到空闲页面上时指纹不变，一个 DOM 节点都不动。 */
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

  Alpine.data('fileDetailPage', function(isRecommend) {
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
      error: '',
      addTagValue: '',
      tagValueChoices: [],
      addTagSelectedId: 0,
      addTagSelectedName: '',
      addTagReset: 0,
      recentTags: [],
      stageMeta: '',
      recommend: !!isRecommend,
      aiWorking: false,
      aiReviewBusy: false,
      aiSub: null,
      /* 舞台媒体的解码完成标记：模板用 @load 置 true，换文件时清零重播淡入。 */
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

        window.addEventListener('popstate', () => this.onPopState());

        /* AI 状态与别处审核落库都走 SSE 推送：change 事件只意味着「重读详情」，
           指纹没变就不落位。订阅/兜底机制单源在 core/events.js 的 subscribeEvents。 */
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
      },

      bootstrap: async function() {
        this.allTags = await API.loadAllTagsSafe();
        if (this.recommend) {
          await this.nextFile();
          return;
        }
        this.load();
      },

      onPopState: function() {
        if (window.location.pathname.indexOf('/files/detail/') !== 0) {
          if (this.recommend) this.nextFile();
          return;
        }
        this.filePath = pathFromLocation('/files/detail/');
        this.currentGroupID = 0;
        this.currentPage = 1;
        this.loading = true;
        this.load();
      },

      navigateToFile: function(newPath) {
        this.filePath = newPath;
        this.currentGroupID = 0;
        this.currentPage = 1;
        history.pushState({ filePath: newPath }, '', '/files/detail/' + encodePath(newPath));
        /* loading 翻 true 让工作台整块重挂载：文件名的 inlineEdit 只在 init 读一次
           value，不重挂载就会顶着上一个文件的名字。 */
        this.loading = true;
        this.load();
      },

      /* 全屏查看器入口：图片/可播视频才响应（src 只有数字 id，无需转义）；
         音频与非媒体没有可放大的画面，直接不响应。查看器本体在 core/lightbox.js。 */
      openViewer: function() {
        if (!this.detail) return;
        var f = this.detail.file;
        var isImg = this.detail.media_type === 'image';
        var isVid = this.detail.media_type === 'video' && this.detail.video_playable;
        if (!isImg && !isVid) return;
        MediaViewer.open({ type: isImg ? 'image' : 'video', src: '/api/files/raw/' + f.id, alt: f.name });
      },

      /* ── 侧栏目录树（directoryTree 组件实例经 DOM 查询获取：
          x-ref 不跨嵌套 x-data）──
         查询走 document：这些方法也会被树组件作用域里的闭包（onFileClick/onLoaded）
         调起，那时 this.$el 是 #wb-dir-tree 本身，从它内部再也找不到自己。
         revealSidebar 在详情落位后把当前文件展开定位；组件未加载/未就绪静默跳过
         （其 afterRender 会按 getCurrent 补上高亮）。 */
      treeApi: function() {
        var el = document.getElementById('wb-dir-tree');
        return el ? Alpine.$data(el) : null;
      },

      revealSidebar: function() {
        var t = this.treeApi();
        if (!t || t.loading) return;   // 空树上 reveal 是无害 no-op；就绪与否只看 loading
        t.reveal(this.filePath);
      },

      refreshSidebarRow: function(f) {
        var t = this.treeApi();
        if (!t) return;
        t.refreshFileRow({path: f.path, tag_cnt: f.tag_cnt, tag_done: f.tag_done, ai_status: f.ai_status});
      },

      /* sortControls 组件的 onChange 落点：镜像回页面属性供目录树组件的 sort
         闭包读取（变更即触发组件重渲染）。存储写入与文案都由控件负责。
         排序只作用于目录树，不触发详情重取。 */
      applySort: function(field, order) {
        this.sortField = field;
        this.sortOrder = order;
      },

      /* 详情抓取与落位单源：URL 构造走 API.fileDetail（reload 从此带 sort，修复刷新丢排序）；
         applyDetail 归一「首组自选 + detail 落位 + 指纹」；越界退页由 fetchDetail 重入完成。 */
      fetchDetail: async function() {
        var data = await API.fileDetail(this.filePath, {
          groupId: this.currentGroupID || 0,
          page: this.currentPage || 1
        });
        if (!data.ok) return { err: data.msg || '文件不存在' };
        if (!data.detail) return { err: '' };
        var d = data.detail;
        var last = clampToLastPage(d.pagination, this.currentPage);
        if (last) { this.currentPage = last; return this.fetchDetail(); }
        this.applyDetail(d);
        return { detail: d };
      },

      applyDetail: function(d) {
        if (this.currentGroupID === 0 && d.groups && d.groups.length > 0) {
          this.currentGroupID = d.groups[0].id;
        }
        if (!this.detail || this.detail.file.id !== d.file.id) {
          this.stageLoaded = false;
          this.stageMeta = '';
        }
        this.detail = d;
        this.detailStamp = detailStamp(d);
        /* 打标/删标也经这条重取路径（reloadGroupsAndTags）：先把当前行按新
           tag_cnt 重画，再展开定位，侧栏计数才会就地跟着变。 */
        var self = this;
        this.refreshSidebarRow(d.file);
        this.$nextTick(function() { self.revealSidebar(); });
      },

      /* 推送到达：静默重取当前详情，指纹没变一个节点都不动；变了才落位。
         不翻 loading、不弹 toast、不碰加标签表单——工作台正在被打字。 */
      silentRefresh: async function() {
        if (this.loading || !this.detail || !this.filePath) return;
        try {
          var data = await API.fileDetail(this.filePath, {
            groupId: this.currentGroupID || 0,
            page: this.currentPage || 1
          });
          if (!data.ok || !data.detail) return;
          var d = data.detail;
          if (detailStamp(d) === this.detailStamp) return;
          var last = clampToLastPage(d.pagination, this.currentPage);
          if (last) { this.currentPage = last; return this.silentRefresh(); }
          this.applyDetail(d);
        } catch (e) {
          console.warn('[detail] 静默刷新失败，下一次继续:', e);
        }
      },

      /* f 与侧栏树行镜像同字段单源（tag_done / ai_status 共用）：页面数据改完
         重算指纹，树里那一行就地重建。 */
      mirrorFileField: function(f, key, val) {
        f[key] = val;
        this.detailStamp = detailStamp(this.detail);
        this.refreshSidebarRow(f);
      },

      load: async function() {
        try {
          var r = await this.fetchDetail();
          if (r.detail === undefined) { this.error = r.err || '文件不存在'; return; }
          this.error = '';
        } catch (err) {
          var isHTTPErr = err && err.message && /^HTTP /.test(err.message);
          this.error = isHTTPErr ? '文件不存在' : '加载失败';
        } finally {
          this.loading = false;
        }
      },

      reloadGroupsAndTags: async function() {
        try {
          var r = await this.fetchDetail();
          if (r.detail === undefined) return;
        } catch (e) {
          this.error = '加载失败';
        }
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

      /* ── Rename（文件名行内编辑）──
         inlineEdit 的 onSave 要 throw 语义触发回滚；成功后整页跳转新路径
         （重命名改变了 URL 本体，pushState 不足以重挂载工作台）。 */
      renameFile: async function(newName) {
        var f = this.detail.file;
        var resp = await API.put('/api/files/rename', { file_path: f.path, new_name: newName });
        reportResultOrThrow(resp, '', '重命名失败');
        var idx = f.path.lastIndexOf('/');
        var newPath = idx >= 0 ? f.path.substring(0, idx + 1) + newName : newName;
        window.location.href = fileDetailHref(newPath);
      },

      /* ── Tag done toggle（直开模式）── */
      /* ── 键盘流 ──
         / 聚焦加标签输入框；Cmd/Ctrl+Enter 完成（推荐模式为完成并下一个）；
         [ / ] 在工作台目录树里切换相邻文件。输入框内不抢按键。 */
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
        var rows = document.querySelectorAll('#wb-dir-tree .tree-file[data-file-path]');
        var paths = [];
        for (var i = 0; i < rows.length; i++) {
          var p = rows[i].getAttribute('data-file-path');
          if (p) paths.push(p);
        }
        var next = adjacentPath(paths, this.filePath, delta);
        if (next && next !== this.filePath) this.navigateToFile(next);
      },

      /* 舞台脚下的补充信息：图片尺寸或视频时长，元数据到达后才出现。 */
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
        try {
          var resp = await API.post('/api/files/done', { file_path: f.path, done: next ? 'true' : 'false' });
          if (!reportResult(resp, '', '')) return;
          this.mirrorFileField(f, 'tag_done', next);
        } catch (e) {
          API.onError(e);
        }
      },

      /* ── AI 识别 ──
         ai_status 是与 tag_done 完全独立的维度：徽章与按钮都只读 ai_status，
         既不写 tag_done，也不据它推断手工「已完成」。状态→类名/文案的映射不在
         这里，只在 core/utils.js 的 AI_STATUS_META 里有一份，模板直接调那两个
         全局函数（与 formatSize/iconForMime 同一批跨页共享的辅助函数）；空值
         （键缺失，即从未识别过）两边都回 ''，模板的 x-show 于是什么都不画。 */
      aiActionLabel: function() {
        var s = (this.detail && this.detail.file && this.detail.file.ai_status) || '';
        return (!s || s === 'failed') ? 'AI 识别' : '重新识别';
      },

      recognizeAi: function() {
        if (this.aiWorking || !this.detail) return;
        var f = this.detail.file;
        var s = f.ai_status || '';
        // 已有结果的（running/pending/approved）重跑会丢掉未审核的建议，先确认再带 force=true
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
          // paths 用重复键形式，单个文件也只走这一条路径；force 只认字面量 "true"
          var p = new URLSearchParams();
          p.append('paths', f.path);
          if (force) p.append('force', 'true');
          var d = await API.enqueueAi(p);
          if (!d) return;
          var mine = (d.skipped || []).filter(function(s) { return s.path === f.path; });
          if (mine.length > 0) { showToast('已跳过: ' + (mine[0].reason || '未知原因'), 'error'); return; }
          showToast(d.msg || '已加入队列', 'success');
          // 乐观更新，照 toggleTagDone 的写法；详情页是 pushState 导航，不能整页刷新。
          // 重跑会丢弃旧建议：待审区先清空，SSE 到达后以服务端为准。
          if (this.detail) this.detail.pending_suggestions = [];
          this.mirrorFileField(f, 'ai_status', 'running');
        } catch (e) {
          API.onError(e);
        } finally {
          this.aiWorking = false;
        }
      },

      /* ── AI 待审建议 ──
         审核写操作复用 /api/ai/suggestions/{approve,reject}；成功后
         reloadGroupsAndTags() 一次重取同时刷新待审区、已有标签、头部徽章
         与左侧目录树行。 */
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
        var approve = kind === 'approve';
        var params = new URLSearchParams();
        ids.forEach(function(id) { params.append('ids', id); });
        this.aiReviewBusy = true;
        try {
          var d = await API.post('/api/ai/suggestions/' + (approve ? 'approve' : 'reject'), params);
          if (!reportResult(d,
              approve ? '已通过 ' + ids.length + ' 条建议' : '已拒绝 ' + ids.length + ' 条建议',
              approve ? '通过失败' : '拒绝失败')) return;
          reportAiFailures(d.failures || []);
          this.reloadGroupsAndTags();
        } catch (e) {
          API.onError(e);
        } finally {
          this.aiReviewBusy = false;
        }
      },

      reviewSuggestion: function(id, kind) {
        return this.postSuggestionReview([id], kind);
      },

      /* 全部通过直接提交；全部拒绝不可逆，先弹确认防误清。 */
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

      /* ── Tag adding ── */
      onTagPicked: function(evt) {
        this.addTagSelectedId = parseInt(evt.id) || 0;
        this.addTagSelectedName = evt.name || '';
        this.loadTagValueChoices(evt.name);
      },

      /* ── 最近使用标签 ──
         localStorage 只有 id/name 两个字段；点击芯片直接为当前文件贴标，
         省掉「搜索 → 选中 → 添加」三步。上限 8 条，重复使用前置。 */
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
        } catch (e) {
          /* 隐私模式禁写：芯片仍在本次会话内可用。 */
        }
      },

      quickAddRecent: async function(tag) {
        if (!tag || !tag.id) return;
        try {
          var data = await API.post('/api/files/tag', {
            file_path: this.filePath,
            group_id: this.currentGroupID,
            tag_id: tag.id,
            tag_value: ''
          });
          if (!reportResult(data, '标签已添加', '')) return;
          this.rememberTag(tag);
          this.reloadGroupsAndTags();
        } catch (e) {
          API.onError(e);
        }
      },

      loadTagValueChoices: async function(tagName) {
        this.addTagValue = '';
        if (!tagName) { this.tagValueChoices = []; return; }
        try {
          var data = await API.get('/api/tags/values?tag_name=' + encodeURIComponent(tagName));
          this.tagValueChoices = data.values || [];
        } catch (e) {
          this.tagValueChoices = [];
        }
      },

      submitAddTag: async function() {
        if (!this.addTagSelectedId) { showToast('请从下拉列表中选择标签', 'error'); return; }
        try {
          var data = await API.post('/api/files/tag', {
            file_path: this.filePath,
            group_id: this.currentGroupID,
            tag_id: this.addTagSelectedId,
            tag_value: this.addTagValue
          });
          if (!reportResult(data, '标签已添加', '')) return;
          this.rememberTag({ id: this.addTagSelectedId, name: this.addTagSelectedName });
          this.addTagSelectedId = 0;
          this.addTagSelectedName = '';
          this.addTagValue = '';
          this.tagValueChoices = [];
          this.addTagReset = (this.addTagReset || 0) + 1;
          this.reloadGroupsAndTags();
        } catch (e) {
          API.onError(e);
        }
      },

      removeFileTag: function(t) {
        var self = this;
        var params = new URLSearchParams();
        params.set('file_path', self.filePath);
        params.set('tag_id', t.tag_id);
        params.set('tag_value', t.value || '');
        params.set('group_id', self.currentGroupID);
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

      /* ── Groups ── */
      showAddGroup: function() {
        var self = this;
        Modal.show({
          title: '创建标签组',
          fields: [
            { label: '标签组名称', name: 'group_name', required: true, placeholder: '例如: 元数据' }
          ],
          saveLabel: '创建',
          onSave: async function(values) {
            var data = await API.post('/api/files/group', {
              file_path: self.filePath,
              group_name: values.group_name.trim()
            });
            if (!reportResult(data, '', '')) return false;
            self.reloadGroupsAndTags();
          }
        });
      },

      removeGroup: function(groupID, groupName) {
        var self = this;
        var params = new URLSearchParams();
        params.set('file_path', self.filePath);
        confirmDelete('确定删除标签组 ' + groupName + '？', '/api/files/group/' + groupID + '?' + params.toString(), {
          name: groupName, okMsg: '标签组已删除', failMsg: '',
          onOk: function() {
            if (self.currentGroupID === groupID) self.currentGroupID = 0;
            self.reloadGroupsAndTags();
          }
        });
      }
    };
    if (isRecommend) {
      Object.defineProperties(page, Object.getOwnPropertyDescriptors(recommendMixin));
      /* mixin 是模块级字面量，recSeen 的 [] 只求值一次；挂载即重绑，实例间不共享可变默认。 */
      page.recSeen = [];
    }
    return page;
  });
});