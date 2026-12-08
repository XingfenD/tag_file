/* fileDetailPage 的 recommend 模式 mixin；需在 pages/file/detail.js 之前加载。 */

/* Same cap as maxRandomExclude on the server. */
var RECOMMEND_SEEN_CAP = 500;

function buildRecommendMixin() {
return {
  recScope: 'todo',
  recSeen: [],
  recTotal: 0,
  recRemaining: 0,
  recEmpty: false,
  pipelineBusy: false,

  get recSeenCount() {
    return this.recSeen.length;
  },

  readSeen: function() {
    var raw = readStoredJSON(sessionStorage, 'tagfile_recommend_seen', []);
    if (!Array.isArray(raw)) return [];
    return raw.filter(function(n) { return typeof n === 'number' && n > 0; });
  },

  pushSeen: function(id) {
    if (this.recSeen.indexOf(id) < 0) this.recSeen.push(id);
    if (this.recSeen.length > RECOMMEND_SEEN_CAP) {
      this.recSeen = this.recSeen.slice(-RECOMMEND_SEEN_CAP);
    }
    sessionStorage.setItem('tagfile_recommend_seen', JSON.stringify(this.recSeen));
  },

  clearSeen: function() {
    this.recSeen = [];
    sessionStorage.removeItem('tagfile_recommend_seen');
  },

  nextFile: async function() {
    sessionStorage.setItem('tagfile_recommend_scope', this.recScope);
    if (this.detail) this.switching = true;
    else this.loading = true;
    this.error = '';
    this.recEmpty = false;
    try {
      var url = '/api/files/random?scope=' + encodeURIComponent(this.recScope);
      if (this.recSeen.length) url += '&exclude=' + this.recSeen.join(',');
      var data = await API.get(url);
      if (data.net) {
        this.error = '加载失败';
        this.detail = null;
        API.onError(data.err || data);
        return;
      }
      if (!data.ok) {
        this.error = data.msg || '推荐失败';
        this.detail = null;
        return;
      }
      if (!data.file) {
        this.recEmpty = true;
        this.detail = null;
        return;
      }

      this.recTotal = data.pool_total || 0;
      this.recRemaining = data.remaining || 0;
      if (data.exhausted) {
        this.clearSeen();
        // remaining is the pre-draw count, which is 0 here; the session just
        // restarted with this one file shown.
        this.recRemaining = Math.max(this.recTotal - 1, 0);
        showToast('这个范围内都推荐过了，重新开始', 'info');
      }
      this.pushSeen(data.file.id);
      this.filePath = data.file.path;
      this.currentGroupID = 0;
      this.currentPage = 1;
      this._reqSeq = (this._reqSeq || 0) + 1;
      this.resetDraftState();
      this.revealSidebar();
      history.pushState({ filePath: data.file.path }, '', '/files/detail/' + encodePath(data.file.path));
      await this.load();
    } catch (e) {
      this.error = '加载失败';
      this.detail = null;
      API.onError(e);
    } finally {
      this.loading = false;
      this.switching = false;
    }
  },

  doneAndNext: async function() {
    if (this.pipelineBusy || !this.detail) return;
    if (this.detail.file.tag_done) { this.nextFile(); return; }
    this.pipelineBusy = true;
    try {
      var resp = await API.post('/api/files/done', { file_path: this.detail.file.path, done: 'true' });
      if (!reportResult(resp, '', '')) return;
      this.mirrorFileField(this.detail.file, 'tag_done', true);
      await this.nextFile();
    } finally {
      this.pipelineBusy = false;
    }
  },
};
}
