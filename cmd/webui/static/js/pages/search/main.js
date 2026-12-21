/* TagFile — 搜索页：Query Builder、结果与历史。 */

var encodeSearchState, decodeSearchState, queryToSummary;

(function() {

/* 搜索页状态 ↔ URL 片段：JSON + encodeURIComponent，刷新/分享都能还原。 */
encodeSearchState = function(state) {
  return encodeURIComponent(JSON.stringify(state));
};

decodeSearchState = function(token) {
  if (!token) return null;
  try {
    var state = JSON.parse(decodeURIComponent(token));
    return state && state.query ? state : null;
  } catch (e) {
    return null;
  }
};

/* 合法值与顺序由 /api/search/schema 下发，这里只有 key → 中文文案。
   size 与 date 共用 gt/gte/lt/lte 而文案不同，必须按 (type, op) 二元组查。 */
var SEARCH_TYPE_LABELS = {
    filename: '文件名', tag: '标签', tag_value: '标签值',
    size: '文件大小', ext: '文件类型', date: '修改日期'
};
var SEARCH_OP_LABELS = {
    filename:  {contains: '包含', not_contains: '不包含', equals: '等于'},
    tag:       {has: '包含', not_has: '不包含'},
    tag_value: {has: '包含', not_has: '不包含'},
    size:      {gt: '大于', gte: '大于等于', lt: '小于', lte: '小于等于'},
    ext:       {in: '属于', not_in: '不属于'},
    date:      {gt: '晚于', gte: '不早于', lt: '早于', lte: '不晚于'}
};

function schemaHasType(schema, type) {
  var list = schema || [];
  for (var i = 0; i < list.length; i++) {
    if (list[i].type === type) return true;
  }
  return false;
}

function schemaOpsOf(schema, type) {
  var list = schema || [];
  for (var i = 0; i < list.length; i++) {
    if (list[i].type === type) return list[i].ops;
  }
  return list.length ? list[0].ops : ['contains'];
}

function searchTypeLabel(type) {
  return SEARCH_TYPE_LABELS[type] || type;
}

function searchOpLabel(type, op) {
  return (SEARCH_OP_LABELS[type] || {})[op] || op;
}

var SIZE_UNITS = [
    {v:1, l:'B'}, {v:1024, l:'KB'}, {v:1024 * 1024, l:'MB'}, {v:1024 * 1024 * 1024, l:'GB'}
];
var DEFAULT_SIZE_UNIT_BYTES = SIZE_UNITS[2].v;
var DEFAULT_SIZE_UNIT = String(DEFAULT_SIZE_UNIT_BYTES);

var HISTORY_KEY = 'tagfile_search_history';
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
    var searchLoader = createListLoader({
      fetch: function(self) {
        var payload = { query: self._lastQuery, page: self.page };
        if (self.pageSize > 0) payload.page_size = self.pageSize;
        return API.postJSON('/api/search', payload);
      },
      itemsKey: 'results',
      dataKey: 'results',
      loadingKey: 'searching',
      errMsg: '搜索失败',
      after: function(self) { self.searched = true; self.saveHistory(self._lastQuery); }
    });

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
        unit: DEFAULT_SIZE_UNIT
      };
    }
    function newGroup() {
      return { qbid: nextNodeId(), logic: 'and', conditions: [newRow()] };
    }

    return {
      root: { qbid: nextNodeId(), logic: 'and', conditions: [] },
      allTags: [],
      _tagsPromise: null,
      _tagsFailed: false,
      _tagValuesCache: null,
      schema: [],
      limits: null,
      /* 分页默认值随 /api/search/schema 下发；加载前不传 page_size，由服务端兜底。 */
      pageSize: 0,
      searching: false,
      searched: false,
      showInvalid: false,
      results: [],
      pagination: {},
      history: [],
      resultView: 'list',

      init: async function() {
        this._tagsPromise = this.fetchAllTags();
        await this.fetchSchema();
        this.restoreFromUrl();
      },

      fetchSchema: async function() {
        var d = await API.get('/api/search/schema');
        if (!d || !d.ok) reportFailure(d, '搜索类型加载失败');
        else {
          if (Array.isArray(d.types) && d.types.length) this.schema = d.types;
          if (d.limits) this.limits = d.limits;
          if (d.pagination && Number(d.pagination.default_page_size) > 0) {
            this.pageSize = Number(d.pagination.default_page_size);
          }
        }
        this.loadHistory();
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
        try {
          var tags = await API.loadAllTagsSafe();
          if (tags === API.NET || !Array.isArray(tags)) {
            this._tagsFailed = true;
            this.allTags = [];
            return;
          }
          this._tagsFailed = false;
          this.allTags = tags;
        } catch (err) {
          this._tagsFailed = true;
          this.allTags = [];
        }
      },

      /* 按标签名解析同名标签的全部预设值：合并去重、共享在途/成功结果，失败释放缓存。 */
      loadTagValues: function(tagName) {
        var self = this;
        var name = (tagName || '').trim();
        if (!name) return Promise.resolve({ ok: true, options: [] });
        var cache = this._tagValuesCache || (this._tagValuesCache = Object.create(null));
        if (Object.prototype.hasOwnProperty.call(cache, name)) return cache[name];
        var tagsPromise = this._tagsPromise;
        if (!tagsPromise) {
          tagsPromise = this._tagsPromise = this.fetchAllTags();
        }
        var request = Promise.resolve(tagsPromise).then(function() {
          if (self._tagsFailed || !Array.isArray(self.allTags)) {
            self._tagsPromise = null;
            return { ok: false, msg: '标签列表加载失败' };
          }
          var tags = self.allTags;
          var ids = [];
          for (var i = 0; i < tags.length; i++) {
            var t = tags[i];
            if (!t || t.name !== name) continue;
            var id = Number(t.id);
            if (id > 0 && ids.indexOf(id) === -1) ids.push(id);
          }
          if (ids.length === 0) return { ok: true, options: [] };
          ids.sort(function(a, b) { return a - b; });
          return Promise.resolve(API.get('/api/tags/values/batch?ids=' + encodeURIComponent(ids.join(',')))).then(function(d) {
            if (!d || !d.ok) return d && typeof d === 'object' ? d : { ok: false, msg: '标签预设值加载失败' };
            var map = d.values || {};
            var seen = new Set();
            var options = [];
            ids.forEach(function(tagID) {
              var list = map[tagID];
              if (!Array.isArray(list)) return;
              list.forEach(function(item) {
                var value = item && item.value != null ? String(item.value) : '';
                if (!value || seen.has(value)) return;
                seen.add(value);
                options.push({ value: value, label: value });
              });
            });
            return { ok: true, options: options };
          }, function(err) {
            return { ok: false, msg: (err && err.message) || '标签预设值加载失败' };
          });
        }, function(err) {
          self._tagsPromise = null;
          self._tagsFailed = true;
          return { ok: false, msg: (err && err.message) || '标签列表加载失败' };
        });
        var tracked = request.then(function(result) {
          if (!result || !result.ok) delete cache[name];
          return result;
        }, function(err) {
          delete cache[name];
          return { ok: false, msg: (err && err.message) || '标签预设值加载失败' };
        });
        cache[name] = tracked;
        return tracked;
      },

      /* ── 构建器结构 ── */
      isGroup: function(node) {
        return !!(node && Array.isArray(node.conditions));
      },

      toggleLogic: function(group) {
        group.logic = (group.logic || 'and') === 'and' ? 'or' : 'and';
      },

      addRow: function(group) {
        this.showInvalid = false;
        group.conditions.push(newRow());
      },

      addTopGroup: function() {
        this.showInvalid = false;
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
        return (this.schema || []).map(function(t) {
          return { value: t.type, label: searchTypeLabel(t.type) };
        });
      },
      opsOf: function(row) {
        var type = row && row.type;
        if (!schemaHasType(this.schema, type)) type = 'filename';
        return schemaOpsOf(this.schema, type).map(function(op) {
          return { value: op, label: searchOpLabel(type, op) };
        });
      },
      rowOps: function() {
        return this.opsOf(this.row);
      },
      unitOptions: function() {
        return SIZE_UNITS.map(function(u) { return { value: String(u.v), label: u.l }; });
      },
      setRowType: function(row, v) {
        row.type = v;
        // 操作符集合随类型变：旧 op 不在新集合里会让 listbox 显示空标签；取值也一并清空。
        row.op = schemaOpsOf(this.schema, v)[0];
        row.value = '';
        row.tag = '';
        row.num = '1';
        row.unit = DEFAULT_SIZE_UNIT;
      },

      /* ── Query building ── */
      rowIncomplete: function(row) {
        return !!row && this.condFromRow(row) === null;
      },

      rowInvalid: function(row) {
        return this.showInvalid && this.rowIncomplete(row);
      },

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
            var unit = parseInt(row.unit || DEFAULT_SIZE_UNIT, 10) || DEFAULT_SIZE_UNIT_BYTES;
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
        var self = this;
        var conditions = [];
        (group.conditions || []).forEach(function(c) {
          if (c.conditions) {
            var sub = self.buildGroupQuery(c);
            if (sub.conditions.length > 0) conditions.push(sub);
          } else {
            var cond = self.condFromRow(c);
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
        this.showInvalid = true;
        var query = this.buildQuery();
        if (!query || !query.conditions || query.conditions.length === 0) {
          showToast('请至少添加一个搜索条件', 'error');
          return;
        }
        this.page = page || 1;
        this._lastQuery = query;
        this.syncUrl();
        await searchLoader.load(this, false);
      },

      /* ── History ── */
      loadHistory: function() {
        var schema = this.schema;
        var entries = readStoredJSON(localStorage, HISTORY_KEY, []);
        if (!Array.isArray(entries)) entries = [];
        this.history = entries.map(function(entry) {
          var q;
          try { q = JSON.parse(entry); } catch (e) { return null; }
          return { raw: entry, query: q, summary: queryToSummary(q, schema) || '...' };
        }).filter(Boolean);
      },

      saveHistory: function(query) {
        var entry = JSON.stringify(query);
        var history = readStoredJSON(localStorage, HISTORY_KEY, []);
        if (!Array.isArray(history)) history = [];
        history = history.filter(function(h) { return h !== entry; });
        history.unshift(entry);
        if (history.length > MAX_HISTORY) history = history.slice(0, MAX_HISTORY);
        writeStored(localStorage, HISTORY_KEY, JSON.stringify(history));
        this.loadHistory();
      },

      clearHistory: function() {
        removeStored(localStorage, HISTORY_KEY);
        this.loadHistory();
      },

      useHistory: function(h) {
        var query = h && h.query;
        if (!query) return;
        var limits = this.limits;
        if (!limits) {
          showToast('搜索配置加载失败，暂时无法恢复历史查询', 'error');
          return;
        }
        function rowFromCond(c) {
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
          return row;
        }
        var MAX_DEPTH = limits.max_depth;
        var MAX_TERMS = limits.max_terms;
        var MAX_ROWS = limits.max_rows;
        function analyzeQuery(root) {
          var leaves = 0, deep = false, invalid = false;
          function walk(node, depth) {
            var children = node.conditions || [];
            for (var i = 0; i < children.length; i++) {
              var c = children[i];
              if (c && c.conditions) {
                if (depth >= 1) deep = true;
                if (depth + 1 > MAX_DEPTH) { invalid = true; return; }
                walk(c, depth + 1);
                if (invalid) return;
              } else if (++leaves > MAX_ROWS) {
                invalid = true;
                return;
              }
            }
          }
          walk(root, 0);
          return invalid ? null : { deep: deep };
        }
        var shape = analyzeQuery(query);
        if (!shape) {
          showToast('搜索历史的分组过深或条件过多，无法在构建器中恢复，请简化后重试', 'error');
          return;
        }
        var group;
        if (shape.deep) {
          /* 构建器只渲染根→分组→行两层；更深分组按 DNF 展开以保持布尔语义。 */
          var limitHit = false;
          function rowsOf(list) {
            var n = 0;
            for (var i = 0; i < list.length; i++) n += list[i].length;
            return n;
          }
          function dnf(node) {
            var children = node.conditions || [];
            if (!children.length) return [];
            var lists = [];
            for (var i = 0; i < children.length; i++) {
              var c = children[i];
              var child = c.conditions ? dnf(c) : [[c]];
              if (limitHit) return [];
              lists.push(child);
            }
            if (node.logic === 'or') {
              var out = [], outRows = 0;
              for (var j = 0; j < lists.length; j++) {
                var list = lists[j];
                var childRows = rowsOf(list);
                if (out.length + list.length > MAX_TERMS || outRows + childRows > MAX_ROWS) {
                  limitHit = true;
                  return [];
                }
                out = out.concat(list);
                outRows += childRows;
              }
              return out;
            }
            var terms = [[]];
            for (var k = 0; k < lists.length; k++) {
              var nextList = lists[k];
              if (!nextList.length) continue;
              if (terms.length * nextList.length > MAX_TERMS) { limitHit = true; return []; }
              var termRows = rowsOf(terms);
              var nextRows = rowsOf(nextList);
              if (terms.length * nextRows + nextList.length * termRows > MAX_ROWS) {
                limitHit = true;
                return [];
              }
              var next = [];
              terms.forEach(function(term) {
                nextList.forEach(function(sub) { next.push(term.concat(sub)); });
              });
              terms = next;
            }
            return terms;
          }
          var terms = dnf(query);
          if (limitHit) {
            showToast('搜索历史的分组过深或展开结果过多，无法在构建器中恢复，请简化后重试', 'error');
            return;
          }
          group = { qbid: nextNodeId(), logic: 'or', conditions: [] };
          terms.forEach(function(term) {
            if (!term.length) return;
            if (term.length === 1) group.conditions.push(rowFromCond(term[0]));
            else group.conditions.push({ qbid: nextNodeId(), logic: 'and', conditions: term.map(rowFromCond) });
          });
        } else {
          group = { qbid: nextNodeId(), logic: query.logic || 'and', conditions: [] };
          (function fill(container, source) {
            (source.conditions || []).forEach(function(c) {
              if (c.conditions) {
                var g = { qbid: nextNodeId(), logic: c.logic || 'and', conditions: [] };
                container.conditions.push(g);
                fill(g, c);
                return;
              }
              container.conditions.push(rowFromCond(c));
            });
          })(group, query);
        }
        this.root = group;
        this.doSearch(1);
      }
    };
  });
});

/* ── Summary text for history ── */
queryToSummary = function(query, schema) {
  if (!query || !query.conditions || query.conditions.length === 0) return '';
  function conditionsToSummary(group) {
    var parts = [];
    var conditions = group.conditions || [];
    for (var i = 0; i < conditions.length; i++) {
      var c = conditions[i];
      if (c.conditions) {
        parts.push('(' + conditionsToSummary(c) + ')');
      } else {
        var typeName = searchTypeLabel(c.type);
        var opName = '';
        if (schema && schemaHasType(schema, c.type)) {
          var typeOps = schemaOpsOf(schema, c.type);
          for (var j = 0; j < typeOps.length; j++) {
            if (typeOps[j] === c.op) { opName = searchOpLabel(c.type, c.op); break; }
          }
        } else {
          opName = searchOpLabel(c.type, c.op);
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
};

})();
