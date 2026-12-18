/* fileDetailPage 的 recommend 模式 mixin；需在 pages/file/detail.js 之前加载。 */

var RECOMMEND_SCOPE_OPTIONS = [
  { value: 'todo', label: '待完成打标' },
  { value: 'untagged', label: '尚无标签' },
  { value: 'all', label: '全部文件' }
];

function buildRecommendMixin() {
  function clearSavedProgress() {
    removeSession('tagfile_recommend_total');
    removeSession('tagfile_recommend_remaining');
    removeSession('tagfile_recommend_file');
  }

  function saveProgress(page, filePath) {
    writeSession('tagfile_recommend_scope', page.recScope);
    if (!filePath) {
      clearSavedProgress();
      return;
    }
    writeSession('tagfile_recommend_total', String(page.recTotal || 0));
    writeSession('tagfile_recommend_remaining', String(page.recRemaining || 0));
    writeSession('tagfile_recommend_file', filePath);
  }

  function clearRecommendView(page) {
    page.detail = null;
    page.filePath = '';
    page.recTotal = 0;
    page.recRemaining = 0;
    saveProgress(page, '');
    if (history.replaceState) history.replaceState({ from: 'recommend' }, '', '/files/recommend');
  }

  async function loadNext(page) {
    if (page.detail) page.switching = true;
    else page.loading = true;
    page.error = '';
    page.recEmpty = false;
    try {
      var url = '/api/files/random?scope=' + encodeURIComponent(page.recScope);
      if (page.recSeen.length) url += '&exclude=' + page.recSeen.join(',');
      var data = await API.get(url);
      if (data.net) {
        page.error = '加载失败';
        clearRecommendView(page);
        API.onError(data.err || data);
        return;
      }
      if (!data.ok) {
        page.error = data.msg || '推荐失败';
        clearRecommendView(page);
        return;
      }
      if (Number(data.max_exclude) > 0) page.recSeenCap = Number(data.max_exclude);
      if (!data.file) {
        page.recEmpty = true;
        clearRecommendView(page);
        return;
      }

      page.recTotal = data.pool_total || 0;
      page.recRemaining = data.remaining || 0;
      if (data.exhausted) {
        page.clearSeen();
        // remaining is the pre-draw count, which is 0 here; the session just
        // restarted with this one file shown.
        page.recRemaining = Math.max(page.recTotal - 1, 0);
        showToast('这个范围内都推荐过了，重新开始', 'info');
      }
      saveProgress(page, data.file.path);
      page.pushSeen(data.file.id);
      history.pushState({ filePath: data.file.path, from: 'recommend' }, '', fileDetailHref(data.file.path, 'recommend'));
      await page.beginSwitch(data.file.path);
    } catch (e) {
      page.error = '加载失败';
      clearRecommendView(page);
      API.onError(e);
    } finally {
      page.loading = false;
      page.switching = false;
    }
  }

return {
  recScope: 'todo',
  recSeen: [],
  recSeenCap: 0,
  recTotal: 0,
  recRemaining: 0,
  recEmpty: false,
  pipelineBusy: false,

  recScopeOptions: function() {
    return RECOMMEND_SCOPE_OPTIONS;
  },

  get recSeenCount() {
    return this.recSeen.length;
  },

  get recProgress() {
    if (!(this.recTotal > 0)) return 0;
    return Math.max(0, Math.min(1, (this.recTotal - this.recRemaining) / this.recTotal));
  },

  readSeen: function() {
    var raw = readStoredJSON(sessionStore(), 'tagfile_recommend_seen', []);
    if (!Array.isArray(raw)) return [];
    return raw.filter(function(n) { return typeof n === 'number' && n > 0; });
  },

  restoreRecommendProgress: function(currentPath) {
    if (!currentPath) return;
    if (readSession('tagfile_recommend_file', '') === currentPath) {
      this.recTotal = parseInt(readSession('tagfile_recommend_total', ''), 10) || 0;
      this.recRemaining = parseInt(readSession('tagfile_recommend_remaining', ''), 10) || 0;
      return;
    }
    clearSavedProgress();
  },

  pushSeen: function(id) {
    if (this.recSeen.indexOf(id) < 0) this.recSeen.push(id);
    if (this.recSeenCap > 0 && this.recSeen.length > this.recSeenCap) {
      this.recSeen = this.recSeen.slice(-this.recSeenCap);
    }
    writeSession('tagfile_recommend_seen', JSON.stringify(this.recSeen));
  },

  clearSeen: function() {
    this.recSeen = [];
    removeSession('tagfile_recommend_seen');
  },

  nextFile: async function() {
    var self = this;
    await withBusy(this, 'pipelineBusy', function() { return loadNext(self); });
  },

  doneAndNext: async function() {
    if (!this.detail) return;
    var self = this;
    await withBusy(this, 'pipelineBusy', async function() {
      if (self.detail.file.tag_done) { await loadNext(self); return; }
      var resp = await API.post('/api/files/done', { file_path: self.detail.file.path, done: 'true' });
      if (!reportResult(resp, '', '')) return;
      self.mirrorFileField(self.detail.file, 'tag_done', true);
      await loadNext(self);
    });
  },
};
}
