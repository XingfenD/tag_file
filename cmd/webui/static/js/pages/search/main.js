/* ═══════════════════════════════════════════
   TagFile — Search Page (Alpine.js)
   Query Builder + Results + History
   ═══════════════════════════════════════════ */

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

/* 构建器行的骨架来自 search.html 的两个 <template> 原型（partials 单源渲染），
   这里只做占位符替换。path 只含数字与 '/'；cfgExpr 是本页生成的表达式串。 */
function protoRow(id, tokens) {
  var tpl = document.getElementById(id);
  if (!tpl) return '';
  var html = tpl.innerHTML;
  for (var token in tokens) {
    html = html.split(token).join(tokens[token]);
  }
  return html;
}

function tagSearchRowHtml(path, field, inputCls, placeholder) {
  return protoRow('qb-proto-tagsearch', {
    '__PATH__': path,
    '__FIELD__': field,
    '__INPUT_CLASS__': inputCls,
    '__PLACEHOLDER__': placeholder,
  });
}

function selectMenuRowHtml(path, field, cfgExpr, widthCls) {
  return protoRow('qb-proto-selectmenu', {
    '__PATH__': path,
    '__FIELD__': field,
    '__CFG_EXPR__': cfgExpr,
    '__WIDTH_CLASS__': widthCls,
  });
}

document.addEventListener('alpine:init', function() {
  Alpine.data('searchPage', function() {
    /* Non-reactive value store keyed by row object:
       keystrokes must not trigger builder re-render, and deletions
       must not corrupt values of remaining rows. */
    var rowVals = new WeakMap();

    /* Alpine 3 把组件状态包成 Proxy：从 this.root 读回的 row 不一定是建行时的
       原对象。值表必须以原对象为键，否则历史恢复后每个条件都读不到值。 */
    function rawRow(row) {
      return (typeof Alpine !== 'undefined' && typeof Alpine.raw === 'function') ? Alpine.raw(row) : row;
    }
    function valsOf(row) { return row ? rowVals.get(rawRow(row)) : null; }
    function setVals(row, vals) { rowVals.set(rawRow(row), vals); }

    function newRow() {
      var row = { type: 'filename', op: 'contains' };
      setVals(row, {});
      return row;
    }
    function newGroup() {
      return { logic: 'and', conditions: [newRow()] };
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
        var self = this;
        /* 事件委托单源 delegate（手工 innerHTML 生成的行没有 Alpine 作用域）；
           onBuilderInput 是复合选择器方言（data-path+data-field），不在此列 */
        delegate(this.$el, 'click', {
          'toggle-logic': function(el, e) {
            e.preventDefault();
            var g = self.resolveGroup(el.getAttribute('data-path') || '');
            g.logic = g.logic === 'and' ? 'or' : 'and';
          },
          'add-cond': function(el, e) {
            e.preventDefault();
            var path = el.getAttribute('data-path') || '';
            self.addRowTo(self.resolveGroup(path), path);
          },
          'add-group': function(el, e) {
            e.preventDefault();
            self.root.conditions.push(newGroup());
          },
          'del-row': function(el, e) {
            e.preventDefault();
            var path = el.getAttribute('data-path') || '';
            var row = self.getRow(path);
            if (!row) return;
            var parts = path.split('/');
            var parent = parts.length === 1 ? self.root : self.resolveGroup(parts.slice(0, -1).join('/'));
            parent.conditions.splice(parseInt(parts[parts.length - 1]), 1);
          },
          'del-group': function(el, e) {
            e.preventDefault();
            var path = el.getAttribute('data-path') || '';
            var parts = path.split('/');
            var parent = parts.length === 1 ? self.root : self.resolveGroup(parts.slice(0, -1).join('/'));
            parent.conditions.splice(parseInt(parts[parts.length - 1]), 1);
          }
        });
        this.$el.addEventListener('input', this.onBuilderInput.bind(this));
        this.$el.addEventListener('change', this.onBuilderInput.bind(this));
        this.$watch('builderHtml', function(html) {
          this.$nextTick(function() { this.renderBuilder(html); }.bind(this));
        }.bind(this));
        this.$nextTick(function() { this.renderBuilder(this.builderHtml); }.bind(this));
        this.loadHistory();
        this.fetchAllTags();
        this.restoreFromUrl();
      },

      /* innerHTML 替换子树时不会触发子组件 destroy；先 destroyTree 摘掉窗口/文档
         监听器，再写 innerHTML 并重新 initTree，避免增删条件累积监听器。 */
      renderBuilder: function(html) {
        var el = document.getElementById('query-builder');
        if (!el) return;
        if (typeof Alpine !== 'undefined') {
          if (Alpine.destroyTree) Alpine.destroyTree(el);
          el.innerHTML = html;
          Alpine.initTree(el);
          return;
        }
        el.innerHTML = html;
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

      /* ── Path helpers ── */
      resolveGroup: function(path) {
        if (!path) return this.root;
        var parts = path.split('/');
        var g = this.root;
        for (var i = 0; i < parts.length; i++) {
          var node = g.conditions[parseInt(parts[i])];
          if (!node || !node.conditions) return g;
          g = node;
        }
        return g;
      },

      getRow: function(path) {
        var parts = path.split('/');
        var g = this.root;
        for (var j = 0; j < parts.length - 1; j++) {
          var node = g.conditions[parseInt(parts[j])];
          if (node && node.conditions) g = node;
          else return null;
        }
        return g.conditions[parseInt(parts[parts.length - 1])] || null;
      },

      addRowTo: function(group, path) {
        var row = newRow();
        var idx = group.conditions.push(row) - 1;
        return { row: row, path: path ? path + '/' + idx : String(idx) };
      },

      addTopGroup: function() {
        this.root.conditions.push(newGroup());
      },

      /* ── selectMenu 的选项/取值/写回（innerHTML 行没有 Alpine 行作用域，靠 path 闭包）── */
      typeOptions: function() {
        return Object.keys(CONDITION_TYPES).map(function(k) {
          return { value: k, label: CONDITION_TYPES[k].label };
        });
      },
      opsOf: function(path) {
        var row = this.getRow(path);
        var def = CONDITION_TYPES[row ? row.type : 'filename'] || CONDITION_TYPES.filename;
        return def.ops.map(function(o) { return { value: o.v, label: o.l }; });
      },
      unitOptions: function() {
        return SIZE_UNITS.map(function(u) { return { value: String(u.v), label: u.l }; });
      },
      rowType: function(path) {
        var row = this.getRow(path);
        return row ? row.type : 'filename';
      },
      rowOp: function(path) {
        var row = this.getRow(path);
        return row ? row.op : '';
      },
      rowUnit: function(path) {
        var row = this.getRow(path);
        var vals = row ? valsOf(row) : null;
        return String((vals && vals.unit) || '1048576');
      },
      /* 读回某行某字段的值：模板里的 tagSearch 需要首值（重渲染后保留已输入的标签）。 */
      rowField: function(path, field) {
        var row = this.getRow(path);
        var vals = row ? valsOf(row) : null;
        return (vals && vals[field]) || '';
      },
      setRowField: function(path, field, v) {
        var row = this.getRow(path);
        if (!row) return;
        if (field === 'type') {
          row.type = v;
          // 操作符集合随类型变：旧 op 不在新集合里会让 listbox 显示空标签
          row.op = (CONDITION_TYPES[v] || CONDITION_TYPES.filename).ops[0].v;
          setVals(row, {});
          return;
        }
        if (field === 'op') {
          row.op = v;
          return;
        }
        var vals = valsOf(row);
        if (!vals) { vals = {}; setVals(row, vals); }
        vals[field] = v;
      },

      /* ── Builder events (delegation) ── */
      onBuilderInput: function(e) {
        var el = e.target.closest('[data-path][data-field]');
        if (!el || el.tagName !== 'INPUT') return; // selectMenu 的 change 是自定义事件，走 onChange 闭包
        var path = el.getAttribute('data-path');
        var field = el.getAttribute('data-field');
        var row = this.getRow(path);
        if (!row) return;
        var vals = valsOf(row);
        if (!vals) { vals = {}; setVals(row, vals); }
        vals[field] = el.value;
      },

      /* 联想选中写回该行的指定字段：tag 行是 value，tag_value 行是 tag。 */
      onRowTagPicked: function(path, field, name) {
        var row = this.getRow(path);
        if (!row) return;
        var vals = valsOf(row);
        if (!vals) { vals = {}; setVals(row, vals); }
        vals[field] = name;
        var input = this.$el.querySelector('[data-path="' + path + '"][data-field="' + field + '"]');
        if (input && input.value !== name) input.value = name;
      },

      /* ── Render builder (innerHTML, recursive groups) ──
         行骨架由 tagSearchRowHtml/selectMenuRowHtml 克隆模板原型产出。 */
      get builderHtml() {
        /* cfgExpr = selectMenu 构造参整串（options/value 活 getter + onChange 写回行）。 */
        function menuCfg(path, field, optsExpr, valueExpr) {
          return 'options: () => ' + optsExpr + ', value: () => ' + valueExpr +
            ", onChange: v => setRowField('" + path + "', '" + field + "', v)";
        }
        function rowHtml(row, path) {
          var type = row.type;
          var vals = valsOf(row) || {};
          var valHtml = '';
          switch (type) {
            case 'filename':
              valHtml = '<input class="qb-val-input qb-val-name" type="text" data-path="' + path + '" data-field="value" value="' + escHtml(vals.value || '') + '" placeholder="文件名..." autocomplete="off">';
              break;
            case 'tag':
              valHtml = tagSearchRowHtml(path, 'value', 'qb-val-input qb-val-name', '标签名...');
              break;
            case 'tag_value':
              valHtml = tagSearchRowHtml(path, 'tag', 'qb-tag-input qb-val-short', '标签名...') +
                '<span class="qb-sep">:</span>' +
                '<input class="qb-val-input qb-val-short" type="text" data-path="' + path + '" data-field="value" value="' + escHtml(vals.value || '') + '" placeholder="值...">';
              break;
            case 'size':
              valHtml = '<input class="qb-val-number" type="number" min="0" data-path="' + path + '" data-field="num" value="' + escHtml(vals.num !== undefined ? vals.num : '1') + '">' +
                selectMenuRowHtml(path, 'unit', menuCfg(path, 'unit', 'unitOptions()', "rowUnit('" + path + "')"), 'qb-val-unit');
              break;
            case 'ext':
              valHtml = '<input class="qb-val-input qb-val-ext" type="text" data-path="' + path + '" data-field="value" value="' + escHtml(vals.value || '') + '" placeholder="jpg, png, gif...">';
              break;
            case 'date':
              valHtml = '<input class="qb-val-date" type="date" data-path="' + path + '" data-field="value" value="' + escHtml(vals.value || '') + '">';
              break;
          }
          return '<div class="qb-row">' +
            selectMenuRowHtml(path, 'type', menuCfg(path, 'type', 'typeOptions()', "rowType('" + path + "')"), 'qb-type') +
            selectMenuRowHtml(path, 'op', menuCfg(path, 'op', "opsOf('" + path + "')", "rowOp('" + path + "')"), 'qb-op') +
            '<div class="qb-val-area">' + valHtml + '</div>' +
            '<button class="btn btn-xs btn-ghost" data-action="del-row" data-path="' + path + '" aria-label="删除条件">' + iconHtml('close') + '</button>' +
            '</div>';
        }
        function groupHtml(group, path) {
          var logic = (group.logic || 'and').toUpperCase();
          var children = (group.conditions || []).map(function(c, i) {
            var p = path ? path + '/' + i : String(i);
            if (c.conditions) {
              return '<div class="qb-group">' + groupHtml(c, p) + '</div>';
            }
            return rowHtml(c, p);
          }).join('');
          return '<div class="qb-header">' +
            '<button class="btn btn-xs btn-ghost qb-logic-toggle" data-action="toggle-logic" data-path="' + path + '">' + logic + '</button>' +
            '<div class="qb-actions">' +
            '<button class="btn btn-xs btn-default" data-action="add-cond" data-path="' + path + '">+ 条件</button>' +
            '<button class="btn btn-xs btn-ghost" data-action="del-group" data-path="' + path + '" aria-label="删除分组">' + iconHtml('close') + '</button>' +
            '</div></div>' + children;
        }
        return (this.root.conditions || []).map(function(c, i) {
          var p = String(i);
          if (c.conditions) {
            return '<div class="qb-group">' + groupHtml(c, p) + '</div>';
          }
          return rowHtml(c, p);
        }).join('');
      },

      /* ── Query building ── */
      condFromRow: function(row) {
        var vals = valsOf(row) || {};
        var cond = { type: row.type, op: row.op };
        switch (row.type) {
          case 'filename':
          case 'tag':
            cond.value = (vals.value || '').trim();
            break;
          case 'tag_value':
            cond.tag = (vals.tag || '').trim();
            cond.value = (vals.value || '').trim();
            break;
          case 'size':
            /* 默认值与控件首屏一致：空数字视为 1，空单位视为 MB；0 是合法阈值。 */
            var rawNum = vals.num !== undefined ? vals.num : '1';
            var num = parseFloat(rawNum);
            if (isNaN(num)) return null;
            var unit = parseInt(vals.unit || '1048576', 10) || 1048576;
            cond.value = num * unit;
            break;
          case 'ext':
            cond.value = (vals.value || '').split(',').map(function(s) { return s.trim(); }).filter(Boolean);
            break;
          case 'date':
            cond.value = vals.value || '';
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
        var group = { logic: query.logic || 'and', conditions: [] };
        (function fill(container, query) {
          (query.conditions || []).forEach(function(c) {
            if (c.conditions) {
              var g = { logic: c.logic || 'and', conditions: [] };
              container.conditions.push(g);
              fill(g, c);
            } else {
              var row = { type: c.type, op: c.op };
              container.conditions.push(row);
              var vals = {};
              switch (c.type) {
                case 'filename':
                case 'tag': vals.value = c.value || ''; break;
                case 'tag_value': vals.tag = c.tag || ''; vals.value = c.value || ''; break;
                case 'size':
                  var bytes = typeof c.value === 'number' ? c.value : (parseFloat(c.value) || 0);
                  var bestUnit = 1;
                  for (var u = SIZE_UNITS.length - 1; u >= 0; u--) {
                    if (bytes >= SIZE_UNITS[u].v && bytes % SIZE_UNITS[u].v === 0) { bestUnit = SIZE_UNITS[u].v; break; }
                  }
                  vals.num = String(bytes / bestUnit);
                  vals.unit = String(bestUnit);
                  break;
                case 'ext': vals.value = Array.isArray(c.value) ? c.value.join(', ') : (c.value || ''); break;
                case 'date': vals.value = c.value || ''; break;
              }
              setVals(row, vals);
            }
          });
        })(group, query);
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
