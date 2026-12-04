/* ═══════════════════════════════════════════
   TagFile — Search Page (Alpine.js)
   Query Builder + Results + History
   ═══════════════════════════════════════════ */

/* 搜索页状态 ↔ URL 片段：JSON + encodeURIComponent，刷新/分享都能还原。 */
function encodeSearchState(state) {
  return encodeURIComponent(JSON.stringify(state));
}

function decodeSearchState(token) {
  if (!token) return null;
  try {
    var state = JSON.parse(decodeURIComponent(token));
    return state && state.query ? state : null;
  } catch (e) {
    return null;
  }
}

var CONDITION_TYPES = {
    filename:  {label: '文件名',   ops: [{v:'contains',l:'包含'},{v:'not_contains',l:'不包含'},{v:'equals',l:'等于'}]},
    tag:       {label: '标签',     ops: [{v:'has',l:'包含'},{v:'not_has',l:'不包含'}]},
    tag_value: {label: '标签值',   ops: [{v:'has',l:'包含'},{v:'not_has',l:'不包含'}]},
    size:      {label: '文件大小', ops: [{v:'gt',l:'大于'},{v:'gte',l:'大于等于'},{v:'lt',l:'小于'},{v:'lte',l:'小于等于'}]},
    ext:       {label: '文件类型', ops: [{v:'in',l:'属于'},{v:'not_in',l:'不属于'}]},
    date:      {label: '修改日期', ops: [{v:'gt',l:'晚于'},{v:'gte',l:'不早于'},{v:'lt',l:'早于'},{v:'lte',l:'不晚于'}]}
};

var SIZE_UNITS = [
    {v:1, l:'B'}, {v:1024, l:'KB'}, {v:1048576, l:'MB'}, {v:1073741824, l:'GB'}
];

var HISTORY_KEY = 'tagfile_search_history';

/* 搜索页取数信封：数据键是 results、loading 翻转走 searching，
   成功后才记 searched 并落历史（两者都读 this._lastQuery）。 */
var SEARCH_SPEC = {
  fetch: function(self) {
    return API.post('/api/search', { query: JSON.stringify(self._lastQuery), page: self.page, page_size: 20 });
  },
  itemsKey: 'results',
  dataKey: 'results',
  loadingKey: 'searching',
  errMsg: '搜索失败',
  after: function(self) { self.searched = true; self.saveHistory(self._lastQuery); }
};
var MAX_HISTORY = 10;

/* 行的稳定标识：x-for 的 :key 与删除时的定位都靠它，
   对象身份在 Alpine 代理前后不稳定（见 removeRow）。 */
var nodeSeq = 0;
function nextNodeId() {
  nodeSeq += 1;
  return 'qbn-' + nodeSeq;
}

document.addEventListener('alpine:init', function() {
  Alpine.data('searchPage', function() {
    /* 取值住在行对象上：x-model 直接绑到 row.value，按键只重渲染该行，
       没有按行的旁路值表。 */
    function newRow() {
      return {
        qbid: nextNodeId(),
        type: 'filename',
        op: 'contains',
        value: '',
        tag: '',
        num: '1',
        unit: '1048576'
      };
    }
    function newGroup() {
      return { qbid: nextNodeId(), logic: 'and', conditions: [newRow()] };
    }

    return {
      root: newGroup(),
      allTags: [],
      searching: false,
      searched: false,
      results: [],
      pagination: {},
      history: [],
      resultView: 'list',

      init: function() {
        this.loadHistory();
        this.fetchAllTags();
        this.restoreFromUrl();
      },

      /* 搜索条件与视图写回 URL：刷新保留、复制链接可分享。 */
      syncUrl: function() {
        var state = { query: this._lastQuery || this.buildQuery(), view: this.resultView };
        if (window.history && window.history.replaceState) {
          window.history.replaceState(null, '', window.location.pathname + '?q=' + encodeSearchState(state));
        }
      },

      restoreFromUrl: function() {
        if (!window.location || !window.location.search) return;
        var raw = new URLSearchParams(window.location.search).get('q');
        var state = decodeSearchState(raw);
        if (!state) return;
        if (state.view === 'grid' || state.view === 'list') this.resultView = state.view;
        this.useHistory({ query: state.query });
      },

      setResultView: function(v) {
        this.resultView = v === 'grid' ? 'grid' : 'list';
        if (this.searched) this.syncUrl();
      },

      fetchAllTags: async function() {
        this.allTags = await API.loadAllTagsSafe();
      },

      /* ── 构建器结构 ── */
      isGroup: function(node) {
        return !!(node && Array.isArray(node.conditions));
      },

      toggleLogic: function(group) {
        group.logic = (group.logic || 'and') === 'and' ? 'or' : 'and';
      },

      addRow: function(group) {
        group.conditions.push(newRow());
      },

      addTopGroup: function() {
        this.root.conditions.push(newGroup());
      },

      /* 删除按稳定 id 定位：模板传回的行对象可能是 Alpine 代理，
         与建行时的原对象引用比较会失败。 */
      removeRow: function(node) {
        var top = this.root.conditions;
        for (var i = 0; i < top.length; i++) {
          if (top[i].qbid === node.qbid) { top.splice(i, 1); return; }
          if (Array.isArray(top[i].conditions)) {
            var kids = top[i].conditions;
            for (var j = 0; j < kids.length; j++) {
              if (kids[j].qbid === node.qbid) { kids.splice(j, 1); return; }
            }
          }
        }
      },

      /* ── selectMenu 的选项与写回：行对象直接进参数，无路径寻址 ── */
      typeOptions: function() {
        return Object.keys(CONDITION_TYPES).map(function(k) {
          return { value: k, label: CONDITION_TYPES[k].label };
        });
      },
      opsOf: function(row) {
        var def = CONDITION_TYPES[row && row.type] || CONDITION_TYPES.filename;
        return def.ops.map(function(o) { return { value: o.v, label: o.l }; });
      },
      unitOptions: function() {
        return SIZE_UNITS.map(function(u) { return { value: String(u.v), label: u.l }; });
      },
      setRowType: function(row, v) {
        row.type = v;
        // 操作符集合随类型变：旧 op 不在新集合里会让 listbox 显示空标签；取值也一并清空。
        row.op = (CONDITION_TYPES[v] || CONDITION_TYPES.filename).ops[0].v;
        row.value = '';
        row.tag = '';
        row.num = '1';
        row.unit = '1048576';
      },

      /* ── Query building ── */
      condFromRow: function(row) {
        var cond = { type: row.type, op: row.op };
        switch (row.type) {
          case 'filename':
          case 'tag':
            cond.value = (row.value || '').trim();
            break;
          case 'tag_value':
            cond.tag = (row.tag || '').trim();
            cond.value = (row.value || '').trim();
            break;
          case 'size':
            /* 默认值与控件首屏一致：空数字视为 1，空单位视为 MB；0 是合法阈值。 */
            var rawNum = row.num !== undefined && row.num !== '' ? row.num : '1';
            var num = parseFloat(rawNum);
            if (isNaN(num)) return null;
            var unit = parseInt(row.unit || '1048576', 10) || 1048576;
            cond.value = num * unit;
            break;
          case 'ext':
            cond.value = (row.value || '').split(',').map(function(s) { return s.trim(); }).filter(Boolean);
            break;
          case 'date':
            cond.value = row.value || '';
            break;
        }
        if (row.type === 'tag_value' && !cond.tag) return null;
        if (row.type !== 'size' && (!cond.value || (Array.isArray(cond.value) && cond.value.length === 0))) return null;
        return cond;
      },

      buildGroupQuery: function(group) {
        var self3 = this;
        var conditions = [];
        (group.conditions || []).forEach(function(c) {
          if (c.conditions) {
            var sub = self3.buildGroupQuery(c);
            if (sub.conditions.length > 0) conditions.push(sub);
          } else {
            var cond = self3.condFromRow(c);
            if (cond) conditions.push(cond);
          }
        });
        return { logic: group.logic || 'and', conditions: conditions };
      },

      buildQuery: function() {
        return this.buildGroupQuery(this.root);
      },

      /* ── Search ── */
      doSearch: async function(page) {
        var query = this.buildQuery();
        if (!query || !query.conditions || query.conditions.length === 0) {
          showToast('请至少添加一个搜索条件', 'error');
          return;
        }
        this.page = page || 1;
        this._lastQuery = query;
        this.syncUrl();
        await loadPaged(this, SEARCH_SPEC, false);
      },

      /* ── History ── */
      loadHistory: function() {
        var entries = readStoredJSON(localStorage, HISTORY_KEY, []);
        if (!Array.isArray(entries)) entries = [];
        this.history = entries.map(function(entry) {
          var q;
          try { q = JSON.parse(entry); } catch (e) { return null; }
          return { raw: entry, query: q, summary: queryToSummary(q) || '...' };
        }).filter(Boolean);
      },

      saveHistory: function(query) {
        var entry = JSON.stringify(query);
        var history = readStoredJSON(localStorage, HISTORY_KEY, []);
        if (!Array.isArray(history)) history = [];
        history = history.filter(function(h) { return h !== entry; });
        history.unshift(entry);
        if (history.length > MAX_HISTORY) history = history.slice(0, MAX_HISTORY);
        try { localStorage.setItem(HISTORY_KEY, JSON.stringify(history)); } catch (e) {}
        this.loadHistory();
      },

      clearHistory: function() {
        try { localStorage.removeItem(HISTORY_KEY); } catch (e) {}
        this.loadHistory();
      },

      useHistory: function(h) {
        var query = h && h.query;
        if (!query) return;
        var group = { qbid: nextNodeId(), logic: query.logic || 'and', conditions: [] };
        (function fill(container, query, depth) {
          (query.conditions || []).forEach(function(c) {
            if (c.conditions) {
              /* 构建器只渲染两层（根 → 分组 → 行）：更深的分组上提到此处，
                 行本身与各自的 logic 都不丢，只是少一层括号。 */
              if (depth >= 1) { fill(container, c, depth); return; }
              var g = { qbid: nextNodeId(), logic: c.logic || 'and', conditions: [] };
              container.conditions.push(g);
              fill(g, c, depth + 1);
              return;
            }
            var row = newRow();
            row.type = c.type;
            row.op = c.op;
            switch (c.type) {
              case 'filename':
              case 'tag': row.value = c.value || ''; break;
              case 'tag_value': row.tag = c.tag || ''; row.value = c.value || ''; break;
              case 'size':
                var bytes = typeof c.value === 'number' ? c.value : (parseFloat(c.value) || 0);
                var bestUnit = 1;
                for (var u = SIZE_UNITS.length - 1; u >= 0; u--) {
                  if (bytes >= SIZE_UNITS[u].v && bytes % SIZE_UNITS[u].v === 0) { bestUnit = SIZE_UNITS[u].v; break; }
                }
                row.num = String(bytes / bestUnit);
                row.unit = String(bestUnit);
                break;
              case 'ext': row.value = Array.isArray(c.value) ? c.value.join(', ') : (c.value || ''); break;
              case 'date': row.value = c.value || ''; break;
            }
            container.conditions.push(row);
          });
        })(group, query, 0);
        this.root = group;
        this.doSearch(1);
      }
    };
  });
});

/* ── Summary text for history ── */
function queryToSummary(query) {
  if (!query || !query.conditions || query.conditions.length === 0) return '';
  function conditionsToSummary(group) {
    var parts = [];
    var conditions = group.conditions || [];
    for (var i = 0; i < conditions.length; i++) {
      var c = conditions[i];
      if (c.conditions) {
        parts.push('(' + conditionsToSummary(c) + ')');
      } else {
        var typeName = CONDITION_TYPES[c.type] ? CONDITION_TYPES[c.type].label : c.type;
        var opName = '';
        var typeOps = CONDITION_TYPES[c.type] ? CONDITION_TYPES[c.type].ops : [];
        for (var j = 0; j < typeOps.length; j++) {
          if (typeOps[j].v === c.op) { opName = typeOps[j].l; break; }
        }
        var val = c.type === 'tag_value'
          ? ((c.tag || '') + (c.value ? '=' + c.value : ''))
          : c.value;
        if (c.type === 'size' && typeof val === 'number') val = formatSize(val);
        if (Array.isArray(val)) val = val.join(',');
        parts.push(typeName + ':' + opName + ':' + val);
      }
    }
    return parts.join(group.logic === 'or' ? ' OR ' : ' AND ');
  }
  return conditionsToSummary(query);
}
