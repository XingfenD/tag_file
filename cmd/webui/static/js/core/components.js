function suggestStep(cur, len, delta) {
  if (!len) return cur;
  if (cur < 0 || cur >= len) return delta < 0 ? len - 1 : 0;
  return ((cur + delta) % len + len) % len;
}

function isComposingEvent(e) {
  return !!(e && (e.isComposing || e.keyCode === 229));
}

function suggestKeydown(e, api) {
  if (isComposingEvent(e)) return;
  var items = api.items();
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault();
    if (!api.isOpen()) api.open();
    if (items.length) api.setHighlight(suggestStep(api.getHighlight(), items.length, e.key === 'ArrowDown' ? 1 : -1));
  } else if (e.key === 'Enter' || (e.key === 'Tab' && api.tabSelects !== false)) {
    var h = api.getHighlight();
    if (api.isOpen() && items.length && (api.selectFirstOnEnter || (h >= 0 && items[h]))) {
      e.preventDefault();
      api.pick(api.selectFirstOnEnter ? (h >= 0 ? h : 0) : h);
    } else if (e.key === 'Enter' && api.isOpen()) {
      if (api.dismiss) api.dismiss(); else api.close();
    }
  } else if (e.key === 'Escape') {
    if (!api.isOpen()) return;
    e.stopPropagation();
    api.close();
  }
}

document.addEventListener('alpine:init', function() {

  function readPath(root, path) {
    if (!path) return undefined;
    var parts = String(path).split('.');
    var cur = root;
    for (var i = 0; i < parts.length; i++) {
      if (cur == null) return undefined;
      cur = cur[parts[i]];
    }
    return cur;
  }

  function writePath(root, path, value) {
    var parts = String(path || '').split('.');
    if (!parts[0]) return;
    var cur = root;
    for (var i = 0; i < parts.length - 1; i++) {
      if (cur == null) return;
      cur = cur[parts[i]];
    }
    if (cur == null) return;
    cur[parts[parts.length - 1]] = value;
  }

  function outerData(el) {
    var parent = el && el.parentElement;
    if (!parent || typeof Alpine === 'undefined' || typeof Alpine.$data !== 'function') return null;
    try { return Alpine.$data(parent); } catch (e) { return null; }
  }

  function normalizeAutocompleteOption(o) {
    if (o == null) return null;
    if (typeof o !== 'object') {
      var s = String(o);
      return { value: s, label: s, raw: o };
    }
    var v = o.value != null ? o.value : (o.id != null ? o.id : (o.name != null ? o.name : ''));
    var l = o.label != null ? o.label : (o.path != null ? o.path : (o.name != null ? o.name : v));
    return { value: String(v), label: String(l), raw: o };
  }

  var autocompleteSeq = 0;
  Alpine.data('autocompleteField', function() {
    var uid = ++autocompleteSeq;
    var scope = null;
    var rootEl = null;
    return {
      _value: '',
      _modelPath: '',
      _idPath: '',
      _pickPath: '',
      _optionsPath: '',
      _sourcePath: '',
      _sourceArgPath: '',
      _resetPath: '',
      _placeholderPath: '',
      _staticPlaceholder: '',
      _emptyText: '',
      _errorText: '',
      _limit: 20,
      _selectFirstOnEnter: false,
      _dropdownId: '',
      _directoryOnly: false,
      _closedByEnter: false,
      _resetEffect: null,
      _sourceArgEffect: null,
      _loadSeq: 0,
      _loadedKey: null,
      _loadingKey: null,
      open: false,
      highlight: -1,
      loading: false,
      error: '',
      options: [],
      loaded: false,
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        rootEl = this.$el;
        scope = outerData(this.$el) || this;
        this._modelPath = ds.model || '';
        this._idPath = ds.idModel || '';
        this._pickPath = ds.pickMethod || '';
        this._optionsPath = ds.options || '';
        this._sourcePath = ds.source || '';
        this._sourceArgPath = ds.sourceArg || '';
        this._resetPath = ds.resetModel || '';
        this._placeholderPath = ds.placeholderModel || '';
        this._staticPlaceholder = ds.placeholder || '';
        this._emptyText = ds.emptyText || '';
        this._errorText = ds.errorText || '';
        this._selectFirstOnEnter = ds.selectFirstOnEnter === 'true';
        this._dropdownId = ds.dropdownId || '';
        this._directoryOnly = ds.directoryOnly === 'true';
        if (ds.limit) {
          var n = parseInt(ds.limit, 10);
          if (n > 0) this._limit = n;
        }
        this.loaded = !this._sourcePath;
        var self = this;
        if (this._resetPath) {
          var readReset = function() { return readPath(scope, self._resetPath); };
          var last = readReset();
          this._resetEffect = Alpine.effect(function() {
            var cur = readReset();
            if (cur !== last) {
              last = cur;
              self.value = '';
              if (self._idPath) writePath(scope || self, self._idPath, '');
              self.open = false;
              self.highlight = -1;
            }
          });
        }
        if (this._sourceArgPath) {
          var readArg = function() { return readPath(scope, self._sourceArgPath); };
          var lastArg = readArg();
          this._sourceArgEffect = Alpine.effect(function() {
            var cur = readArg();
            if (cur !== lastArg) {
              lastArg = cur;
              self._resetSource();
            }
          });
        }
      },
      destroy: function() {
        this._loadSeq += 1;
        if (this._resetEffect) { Alpine.release(this._resetEffect); this._resetEffect = null; }
        if (this._sourceArgEffect) { Alpine.release(this._sourceArgEffect); this._sourceArgEffect = null; }
      },
      get value() {
        if (this._modelPath) {
          var v = readPath(scope || this, this._modelPath);
          return v == null ? '' : String(v);
        }
        return this._value == null ? '' : String(this._value);
      },
      set value(v) {
        var s = v == null ? '' : String(v);
        if (this._modelPath) { writePath(scope || this, this._modelPath, s); return; }
        this._value = s;
      },
      get placeholderText() {
        if (this._placeholderPath) {
          var v = readPath(scope || this, this._placeholderPath);
          return v == null ? '' : String(v);
        }
        return this._staticPlaceholder || '';
      },
      get emptyText() { return this._emptyText; },
      get errorText() { return this._errorText; },
      get listId() { return this._dropdownId || ('ac-list-' + uid); },
      get inputId() { return 'ac-input-' + uid; },
      optionId: function(i) { return 'ac-opt-' + uid + '-' + i; },
      optionKey: function(o, i) { return String(o && o.value != null ? o.value : '') + ':' + i; },
      get staticOptions() {
        var outer = scope || this;
        if (!this._optionsPath) return [];
        var src = readPath(outer, this._optionsPath);
        if (typeof src === 'function') src = src.call(outer);
        return Array.isArray(src) ? src : [];
      },
      get normalized() {
        var raw = this._sourcePath ? this.options : this.staticOptions;
        if (!Array.isArray(raw)) return [];
        var out = [];
        for (var i = 0; i < raw.length; i++) {
          var o = normalizeAutocompleteOption(raw[i]);
          if (o) out.push(o);
        }
        return out;
      },
      get filtered() {
        var opts = this.normalized;
        var q = (this.value || '').trim().toLowerCase();
        if (this._directoryOnly && q === '.') q = '';
        var out = q ? opts.filter(function(o) {
          return o.label.toLowerCase().indexOf(q) !== -1 || o.value.toLowerCase().indexOf(q) !== -1;
        }) : opts;
        return out.slice(0, this._limit);
      },
      get panelVisible() {
        if (this._closedByEnter) return false;
        return this.open && (this.loading || (!!this.error && !!this._errorText) || this.filtered.length > 0 || (!!this._emptyText && this.loaded));
      },
      _resetSource: function() {
        this._loadSeq += 1;
        this._loadedKey = null;
        this._loadingKey = null;
        this.options = [];
        this.loaded = false;
        this.loading = false;
        this.error = '';
        this.open = false;
        this.highlight = -1;
      },
      load: function() {
        if (!this._sourcePath) return;
        var outer = scope || this;
        var fn = readPath(outer, this._sourcePath);
        if (typeof fn !== 'function') return;
        var key = this._sourceArgPath ? readPath(outer, this._sourceArgPath) : '';
        if (key == null) key = '';
        key = String(key);
        if (this.loaded && this._loadedKey === key) return;
        if (this.loading && this._loadingKey === key) return;
        var seq = ++this._loadSeq;
        this.loading = true;
        this._loadingKey = key;
        this.error = '';
        var self = this;
        var finish = function(result) {
          if (seq !== self._loadSeq) return;
          self.loading = false;
          self._loadingKey = null;
          if (Array.isArray(result)) {
            self.options = result;
            self.loaded = true;
            self._loadedKey = key;
            return;
          }
          if (result && result.ok === true) {
            self.options = Array.isArray(result.options) ? result.options : [];
            self.loaded = true;
            self._loadedKey = key;
            return;
          }
          self.options = [];
          self.loaded = false;
          self._loadedKey = null;
          self.error = (result && result.msg) || self._errorText || '加载失败';
          reportFailure(result || { ok: false, msg: self.error }, self._errorText || '加载失败');
        };
        var result;
        try {
          result = fn.call(outer, key);
        } catch (e) {
          result = { ok: false, msg: (e && e.message) || '' };
        }
        if (result && typeof result.then === 'function') {
          result.then(finish, function(err) {
            if (seq !== self._loadSeq) return;
            finish({ ok: false, msg: (err && err.message) || '' });
          });
        } else {
          finish(result);
        }
      },
      onFocus: function() {
        this._closedByEnter = false;
        this.open = true;
        this.highlight = -1;
        this.load();
      },
      onInput: function(e) {
        if (e && e.target) this.value = e.target.value;
        if (this._idPath) writePath(scope || this, this._idPath, '');
        this._closedByEnter = false;
        this.open = true;
        this.highlight = -1;
        this.load();
      },
      select: function(option) {
        if (!option) return;
        this.value = option.label;
        if (this._idPath) writePath(scope || this, this._idPath, option.value);
        this.close();
        var detail = { value: option.value, label: option.label, option: option.raw };
        if (this._pickPath) {
          var outer = scope || this;
          var fn = readPath(outer, this._pickPath);
          if (typeof fn === 'function') fn.call(outer, detail);
        }
      },
      close: function() {
        this.open = false;
        this.highlight = -1;
      },
      dismiss: function() {
        this.close();
        this._closedByEnter = true;
      },
      _scrollHighlightIntoView: function(n) {
        if (n < 0 || !rootEl || !rootEl.querySelector) return;
        var el = rootEl.querySelector('[id="' + this.optionId(n) + '"]');
        if (!el || typeof el.scrollIntoView !== 'function') return;
        el.scrollIntoView({ block: 'nearest' });
      },
      onKeydown: function(e) {
        if (isComposingEvent(e)) return;
        var self = this;
        suggestKeydown(e, {
          items: function() { return self.filtered; },
          isOpen: function() { return self.panelVisible; },
          open: function() { self._closedByEnter = false; self.open = true; self.load(); },
          close: function() { self.close(); },
          dismiss: function() { self.dismiss(); },
          getHighlight: function() { return self.highlight; },
          setHighlight: function(n) { self.highlight = n; self._scrollHighlightIntoView(n); },
          pick: function(i) { self.select(self.filtered[i]); },
          selectFirstOnEnter: self._selectFirstOnEnter
        });
      }
    };
  });

  Alpine.data('tagSearch', function(cfg) {
    cfg = cfg || {};
    var scope = null;
    return {
      _value: '',
      _tagsPath: '',
      _modelPath: '',
      _idPath: '',
      _resetPath: '',
      _pickPath: '',
      _placeholderPath: '',
      _staticPlaceholder: '',
      _resetEffect: null,
      open: false,
      highlight: -1,
      selectedId: null,
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        scope = outerData(this.$el) || this;
        this._tagsPath = ds.tags || '';
        this._modelPath = ds.model || '';
        this._idPath = ds.idModel || '';
        this._resetPath = ds.resetModel || '';
        this._pickPath = ds.pickMethod || '';
        this._placeholderPath = ds.placeholderModel || '';
        this._staticPlaceholder = ds.placeholder || '';
        if (!this._modelPath) {
          this._value = typeof cfg.value === 'function' ? cfg.value() : (cfg.value || '');
        }
        var self = this;
        if (this._resetPath) {
          var readReset = function() { return readPath(scope, self._resetPath); };
          var last = readReset();
          this._resetEffect = Alpine.effect(function() {
            var cur = readReset();
            if (cur !== last) {
              last = cur;
              self.value = '';
              self.selectedId = null;
              if (self._idPath) writePath(scope || self, self._idPath, '');
              self.open = false;
              self.highlight = -1;
            }
          });
        } else if (typeof cfg.reset === 'function') {
          var lastLegacy = cfg.reset();
          this._resetEffect = Alpine.effect(function() {
            var cur = cfg.reset();
            if (cur !== lastLegacy) {
              lastLegacy = cur;
              self.value = '';
              self.selectedId = null;
              if (self._idPath) writePath(scope || self, self._idPath, '');
              self.open = false;
              self.highlight = -1;
            }
          });
        }
      },
      destroy: function() {
        if (this._resetEffect) { Alpine.release(this._resetEffect); this._resetEffect = null; }
      },
      get value() {
        if (this._modelPath) {
          var v = readPath(scope || this, this._modelPath);
          return v == null ? '' : String(v);
        }
        return this._value == null ? '' : String(this._value);
      },
      set value(v) {
        var s = v == null ? '' : String(v);
        if (this._modelPath) { writePath(scope || this, this._modelPath, s); return; }
        this._value = s;
      },
      get placeholderText() {
        if (this._placeholderPath) {
          var v = readPath(scope || this, this._placeholderPath);
          return v == null ? '' : String(v);
        }
        return this._staticPlaceholder || '';
      },
      tagsLive: function() {
        var src = scope || this;
        if (this._tagsPath) {
          var v = readPath(src, this._tagsPath);
          if (typeof v === 'function') v = v.call(src);
          return v || [];
        }
        var legacy = typeof cfg.tags === 'function' ? cfg.tags.call(src) : cfg.tags;
        return legacy || [];
      },
      get filtered() {
        var v = (this.value || '').trim().toLowerCase();
        if (!v) return [];
        return this.tagsLive().filter(function(t) {
          var name = (t.name || '').toLowerCase();
          var path = (t.path || t.name || '').toLowerCase();
          return name.indexOf(v) !== -1 || path.indexOf(v) !== -1;
        });
      },
      tagKey: function(t) { return t && t.id != null ? String(t.id) : ''; },
      render: function() {
        this.selectedId = null;
        this.open = this.filtered.length > 0;
        this.highlight = -1;
      },
      onInput: function(e) {
        if (e && e.target) this.value = e.target.value;
        /* 手打即作废上次选中的 id：此刻名称不对应任何已选标签，提交方不能拿旧 id 充数。 */
        if (this._idPath) writePath(scope || this, this._idPath, '');
        this.render();
        if (typeof cfg.onInput === 'function') cfg.onInput(this.value);
      },
      select: function(t) {
        this.value = t.name;
        this.selectedId = t.id || '';
        if (this._idPath) writePath(scope || this, this._idPath, this.selectedId);
        this.close();
        var detail = { id: this.selectedId, name: this.value, tag: t };
        if (this._pickPath) {
          var outer = scope || this;
          var fn = readPath(outer, this._pickPath);
          if (typeof fn === 'function') fn.call(outer, detail);
        }
        if (typeof this.$dispatch === 'function') this.$dispatch('tag-selected', detail);
      },
      close: function() {
        this.open = false;
        this.highlight = -1;
      },
      onKeydown: function(e) {
        var self = this;
        suggestKeydown(e, {
          items: function() { return self.filtered; },
          isOpen: function() { return self.open; },
          open: function() { self.render(); },
          close: function() { self.close(); },
          getHighlight: function() { return self.highlight; },
          setHighlight: function(n) { self.highlight = n; },
          pick: function(i) { self.select(self.filtered[i]); },
          selectFirstOnEnter: true
        });
      }
    };
  });

  Alpine.data('inlineEdit', function(cfg) {
    cfg = cfg || {};
    var scope = null;
    return {
      value: '',
      original: '',
      editing: false,
      saving: false,
      _modelPath: '',
      _saveMethod: '',
      _saveTarget: '',
      _emptyText: '',
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        scope = outerData(this.$el) || this;
        this._modelPath = ds.model || '';
        this._saveMethod = ds.saveMethod || '';
        this._saveTarget = ds.saveTarget || '';
        this._emptyText = ds.emptyText || cfg.emptyText || '';
        var self = this;
        var readSource = function() {
          if (self._modelPath) {
            var v = readPath(scope, self._modelPath);
            return v == null ? '' : String(v);
          }
          return cfg.value ? cfg.value() : '';
        };
        this.value = readSource();
        this.original = this.value;
        /* 宿主数据变化（如详情页切换文件）同步进来；编辑中的本地输入不被打断。 */
        this._effect = Alpine.effect(function() {
          if (self.editing) return;
          var v = readSource();
          if (v !== self.value) { self.value = v; self.original = v; }
        });
      },
      /* x-for 行重绘/切页时 Alpine 会调用 destroy；不释放 effect 会累积已死订阅。 */
      destroy: function() {
        if (this._effect) Alpine.release(this._effect);
      },
      callOnSave: function(newVal) {
        if (this._saveMethod) {
          var outer = scope || this;
          var fn = readPath(outer, this._saveMethod);
          if (typeof fn !== 'function') return null;
          if (this._saveTarget) return fn.call(outer, readPath(outer, this._saveTarget), newVal);
          return fn.call(outer, newVal);
        }
        return cfg.onSave ? cfg.onSave(newVal) : null;
      },
      get display() {
        return this.value || this._emptyText;
      },
      enter: function() {
        if (this.editing || this.saving) return;
        this.editing = true;
        var self = this;
        this.$nextTick(function() {
          if (self.$refs.input) { self.$refs.input.focus(); self.$refs.input.select(); }
        });
      },
      save: async function() {
        if (!this.editing || this.saving) return;
        var newVal = (this.$refs.input ? this.$refs.input.value : this.value).trim();
        if (newVal === this.original) { this.editing = false; return; }
        var self = this;
        await withBusy(this, 'saving', function() {
          self.editing = false;
          // 编辑期间 x-model 持续把输入写进 value，回滚必须用 original（编辑前快照），不能用 save 时刻的 value
          return Promise.resolve(self.callOnSave(newVal))
            .then(function() { self.value = newVal; self.original = newVal; })
            .catch(function() { self.value = self.original; });
        });
      },
      cancel: function() {
        if (this.saving) return;
        if (this.$refs.input) this.$refs.input.value = this.original;
        this.value = this.original;
        this.editing = false;
      },
      onKeydown: function(e) {
        if (e.key === 'Enter') { e.preventDefault(); this.save(); }
        else if (e.key === 'Escape') this.cancel();
      }
    };
  });

  Alpine.data('fileThumb', function(cfg) {
    cfg = cfg || {};
    var scope = null;
    return {
      brokenId: 0,
      extsVer: 0,
      _idPath: '',
      _sourcePath: '',
      _sourceFallback: '',
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        scope = outerData(this.$el) || this;
        this._idPath = ds.idPath || '';
        this._sourcePath = ds.sourcePath || '';
        this._sourceFallback = ds.sourceFallback || '';
        var self = this;
        if (typeof API !== 'undefined' && API.mediaExtsReady) {
          API.mediaExtsReady.then(function() { self.extsVer++; });
        }
      },
      get id() {
        if (this._idPath) return readPath(scope || this, this._idPath);
        return typeof cfg.id === 'function' ? cfg.id() : cfg.id;
      },
      get kind() {
        this.extsVer;
        var src;
        if (this._sourcePath) {
          var outer = scope || this;
          src = readPath(outer, this._sourcePath);
          if (!src && this._sourceFallback) src = readPath(outer, this._sourceFallback);
        } else {
          src = typeof cfg.source === 'function' ? cfg.source() : cfg.source;
        }
        return fileThumbKind(src);
      },
      get iconHref() {
        return '#i-' + this.kind;
      },
      get showImg() {
        var id = this.id;
        return !!(id && this.brokenId !== id && this.kind === 'image');
      },
      get imgSrc() {
        return '/api/files/thumb/' + this.id;
      },
      onError: function() {
        this.brokenId = this.id || 0;
      }
    };
  });

  Alpine.data('infoTip', function() {
    return {
      open: false,
      touch: false,
      enter: function(e) { if (e.pointerType !== 'touch') this.open = true; },
      leave: function(e) { if (e.pointerType !== 'touch') this.open = false; },
      down: function(e) { this.touch = e.pointerType === 'touch'; },
      focusIn: function() { if (!this.touch) this.open = true; },
      focusOut: function() { if (!this.touch) this.open = false; },
      tap: function() {
        if (this.touch) this.open = !this.open;
        this.touch = false;
      }
    };
  });

  var SORT_FIELD_OPTIONS = [
    { value: 'name', label: '名称' },
    { value: 'size', label: '大小' },
    { value: 'tagcnt', label: '标签数' },
    { value: 'type', label: '类型' }
  ];

  Alpine.data('sortControls', function(cfg) {
    cfg = cfg || {};
    var scope = null;
    return {
      field: 'name',
      order: 'asc',
      fieldOptions: SORT_FIELD_OPTIONS,
      _prefix: 'tagfile',
      _defaultField: 'name',
      _defaultOrder: 'asc',
      _onChangePath: '',
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        scope = outerData(this.$el) || this;
        this._prefix = ds.prefix || cfg.prefix || 'tagfile';
        this._defaultField = ds.defaultField || cfg.defaultField || 'name';
        this._defaultOrder = ds.defaultOrder || cfg.defaultOrder || 'asc';
        this._onChangePath = ds.onChange || '';
        var st = readSortState(this._prefix, { field: this._defaultField, order: this._defaultOrder });
        this.field = st.field;
        this.order = st.order;
      },
      get orderLabel() {
        return this.order === 'desc' ? '降序' : '升序';
      },
      get orderIcon() {
        return this.order === 'desc' ? 'chevron-down' : 'chevron-up';
      },
      change: function() {
        writeSession(this._prefix + '_sort_field', this.field);
        writeSession(this._prefix + '_sort_order', this.order);
        if (this._onChangePath) {
          var outer = scope || this;
          var fn = readPath(outer, this._onChangePath);
          if (typeof fn === 'function') fn.call(outer, this.field, this.order);
        } else if (typeof cfg.onChange === 'function') {
          cfg.onChange(this.field, this.order);
        }
      },
      toggle: function() {
        this.order = this.order === 'asc' ? 'desc' : 'asc';
        this.change();
      }
    };
  });

  /* Config Group: owns only collapsed state persisted under its storage key. */
  Alpine.data('configGroup', function(cfg) {
    cfg = cfg || {};
    return {
      collapsed: false,
      clipBody: false,
      _storageKey: 'tagfile_config_collapsed',
      _configId: '',
      _startCollapsed: false,
      _showPath: '',
      readMap: function() {
        return readStoredJSON(localStorage, this._storageKey, {});
      },
      get shown() {
        if (!this._showPath) return true;
        return !!readPath(this, this._showPath);
      },
      onExpandSection: function(e) {
        if (e && String(e.detail) === String(this._configId)) this.expand();
      },
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        this._storageKey = ds.configKey || cfg.key || 'tagfile_config_collapsed';
        this._configId = ds.configId || cfg.id;
        if (ds.startCollapsed !== undefined) this._startCollapsed = ds.startCollapsed !== 'false';
        else this._startCollapsed = !!cfg.startCollapsed;
        this._showPath = ds.showPath || '';
        var stored = this.readMap()[this._configId];
        this.collapsed = stored === undefined ? this._startCollapsed : !!stored;
        var anchorId = (this.$el && this.$el.id) || (cfg.anchorPrefix || '') + this._configId;
        if (typeof location !== 'undefined' && location.hash === '#' + anchorId) this.collapsed = false;
        var body = this.$el && this.$el.querySelector ? this.$el.querySelector('.config-group-body') : null;
        if (body) {
          var self = this;
          var onRun = function(e) {
            if (e.target === body && e.propertyName === 'grid-template-rows') self.clipBody = true;
          };
          var onEnd = function(e) {
            if (e.target === body && e.propertyName === 'grid-template-rows') self.clipBody = false;
          };
          body.addEventListener('transitionrun', onRun);
          body.addEventListener('transitionend', onEnd);
          body.addEventListener('transitioncancel', onEnd);
          this._unbindBody = function() {
            body.removeEventListener('transitionrun', onRun);
            body.removeEventListener('transitionend', onEnd);
            body.removeEventListener('transitioncancel', onEnd);
          };
        }
      },
      destroy: function() {
        if (this._unbindBody) this._unbindBody();
      },
      toggle: function() {
        this.setCollapsed(!this.collapsed);
      },
      // 供页面里的快捷入口展开自己的折叠区：展开是明确的用户意图，照 toggle 一样持久化。
      expand: function() {
        this.setCollapsed(false);
      },
      setCollapsed: function(collapsed) {
        this.collapsed = collapsed;
        var map = this.readMap();
        map[this._configId] = collapsed;
        writeStored(localStorage, this._storageKey, JSON.stringify(map));
      }
    };
  });

  var selectMenuSeq = 0;
  Alpine.data('selectMenu', function(cfg) {
    cfg = cfg || {};
    var uid = ++selectMenuSeq;
    var scope = null;
    var legacyOptions = cfg.options;
    var legacyValue = cfg.value;
    var legacyOnChange = cfg.onChange;
    var legacyDisabled = cfg.disabled;
    var legacyPlaceholder = cfg.placeholder || '';
    return {
      _optionsPath: '',
      _modelPath: '',
      _changePath: '',
      _changeTargetPath: '',
      _disabledPath: '',
      _placeholder: '',
      _value: '',
      _legacyEffect: null,
      open: false,
      highlight: -1,
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        scope = outerData(this.$el) || this;
        this._optionsPath = ds.options || '';
        this._modelPath = ds.model || '';
        this._changePath = ds.change || '';
        this._changeTargetPath = ds.changeTarget || '';
        this._disabledPath = ds.disabled || '';
        this._placeholder = ds.placeholder || legacyPlaceholder;
        if (!this._modelPath) {
          var self = this;
          var readLegacy = function() {
            var v = typeof legacyValue === 'function' ? legacyValue.call(self) : legacyValue;
            return v == null ? '' : String(v);
          };
          this._value = readLegacy();
          if (typeof legacyValue === 'function') {
            this._legacyEffect = Alpine.effect(function() { self._value = readLegacy(); });
          }
        }
      },
      destroy: function() {
        if (this._legacyEffect) { Alpine.release(this._legacyEffect); this._legacyEffect = null; }
      },
      get value() {
        if (this._modelPath) {
          var v = readPath(scope || this, this._modelPath);
          return v == null ? '' : String(v);
        }
        return this._value == null ? '' : String(this._value);
      },
      set value(v) {
        var s = v == null ? '' : String(v);
        if (this._modelPath) { writePath(scope || this, this._modelPath, s); return; }
        this._value = s;
      },
      get options() {
        var outer = scope || this;
        if (this._optionsPath) {
          var src = readPath(outer, this._optionsPath);
          if (typeof src === 'function') src = src.call(outer);
          return src || [];
        }
        var o = typeof legacyOptions === 'function' ? legacyOptions.call(this) : legacyOptions;
        return o || [];
      },
      get disabled() {
        var outer = scope || this;
        if (this._disabledPath) {
          var d = readPath(outer, this._disabledPath);
          if (typeof d === 'function') d = d.call(outer);
          return !!d;
        }
        return !!(typeof legacyDisabled === 'function' ? legacyDisabled.call(this) : legacyDisabled);
      },
      get selected() {
        var opts = this.options;
        for (var i = 0; i < opts.length; i++) {
          if (String(opts[i].value) === this.value) return opts[i];
        }
        return null;
      },
      get label() {
        var s = this.selected;
        return s ? s.label : this._placeholder;
      },
      optionKey: function(o, i) { return o && o.value != null ? String(o.value) : String(i); },
      optionId: function(i) { return 'sm-opt-' + uid + '-' + i; },
      listId: 'sm-list-' + uid,
      openMenu: function() {
        if (this.disabled || this.open) return;
        this.open = true;
        var opts = this.options;
        this.highlight = 0;
        for (var i = 0; i < opts.length; i++) {
          if (String(opts[i].value) === this.value) { this.highlight = i; break; }
        }
      },
      close: function() {
        this.open = false;
        this.highlight = -1;
      },
      toggle: function() {
        if (this.open) this.close(); else this.openMenu();
      },
      pick: function(i) {
        var o = this.options[i];
        if (!o) return;
        this.setValue(String(o.value));
        this.close();
        if (this.$refs.trigger) this.$refs.trigger.focus();
      },
      setValue: function(v) {
        if (v === this.value) return;
        this.value = v;
        var outer = scope || this;
        if (this._changePath) {
          var fn = readPath(outer, this._changePath);
          if (typeof fn === 'function') {
            if (this._changeTargetPath) fn.call(outer, readPath(outer, this._changeTargetPath), v);
            else fn.call(outer, v);
          }
        } else if (typeof legacyOnChange === 'function') {
          legacyOnChange.call(this, v);
        }
        if (typeof this.$dispatch === 'function') this.$dispatch('change', { value: v });
      },
      move: function(delta) {
        var n = this.options.length;
        if (!n) return;
        this.highlight = (this.highlight + delta + n) % n;
      },
      typeAhead: function(ch) {
        var opts = this.options;
        var start = this.open ? this.highlight + 1 : 0;
        for (var k = 0; k < opts.length; k++) {
          var i = (start + k) % opts.length;
          if ((opts[i].label || '').charAt(0).toLowerCase() === ch) {
            if (!this.open) this.openMenu();
            this.highlight = i;
            return;
          }
        }
      },
      onKeydown: function(e) {
        if (this.disabled) return;
        var k = e.key;
        if (k === 'ArrowDown' || k === 'ArrowUp') {
          e.preventDefault();
          if (!this.open) this.openMenu(); else this.move(k === 'ArrowDown' ? 1 : -1);
        } else if (k === 'Home' || k === 'End') {
          if (!this.open) return;
          e.preventDefault();
          this.highlight = k === 'Home' ? 0 : this.options.length - 1;
        } else if (k === 'Enter' || k === ' ') {
          e.preventDefault();
          if (this.open) this.pick(this.highlight); else this.openMenu();
        } else if (k === 'Escape' || k === 'Tab') {
          // 菜单开着时 Esc 归本组件，关掉即可；关着时放行给外层弹窗。
          if (k === 'Escape' && this.open) e.stopPropagation();
          this.close();
        } else if (k.length === 1 && !e.metaKey && !e.ctrlKey && !e.altKey) {
          this.typeAhead(k.toLowerCase());
        }
      }
    };
  });

  Alpine.data('pager', function(cfg) {
    cfg = cfg || {};
    var scope = null;
    return {
      _paginationPath: '',
      _pageMethod: '',
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        scope = outerData(this.$el) || this;
        this._paginationPath = ds.pagination || '';
        this._pageMethod = ds.pageMethod || '';
      },
      get pagination() {
        var p = this._paginationPath ? readPath(scope || this, this._paginationPath) : null;
        return p || {};
      },
      get page() { return Number(this.pagination.page) || 1; },
      get totalPages() { return Number(this.pagination.total_pages) || 0; },
      get hasPrev() { return !!this.pagination.has_prev; },
      get hasNext() { return !!this.pagination.has_next; },
      get prevPage() { return Number(this.pagination.prev_page) || 1; },
      get nextPage() { return Number(this.pagination.next_page) || 1; },
      get pages() {
        if (typeof pagerPages !== 'function') return [];
        return pagerPages(this.page, this.totalPages);
      },
      go: function(page) {
        if (!this._pageMethod) return;
        var outer = scope || this;
        var fn = readPath(outer, this._pageMethod);
        if (typeof fn === 'function') fn.call(outer, page);
      }
    };
  });

  Alpine.data('reviewButtons', function(cfg) {
    cfg = cfg || {};
    var scope = null;
    return {
      mode: '',
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        scope = outerData(this.$el) || this;
        this.mode = ds.mode || cfg.mode || '';
      },
      isBusy: function() {
        var outer = scope || this;
        return this.mode === 'detail' && !!readPath(outer, 'aiReviewBusy');
      },
      approve: function() {
        var outer = scope || this;
        var item = readPath(outer, 's') || {};
        if (this.mode === 'detail') return outer.reviewSuggestion(item.suggestion_id, 'approve');
        return outer.submitReview([item.suggestion_id], 'approve');
      },
      reject: function() {
        var outer = scope || this;
        var item = readPath(outer, 's') || {};
        if (this.mode === 'detail') return outer.reviewSuggestion(item.suggestion_id, 'reject');
        return outer.submitReview([item.suggestion_id], 'reject');
      },
      edit: function() {
        var outer = scope || this;
        var item = readPath(outer, 's') || {};
        if (this.mode === 'detail') return outer.editPendingSuggestion(item);
        return outer.editSuggestion(item);
      }
    };
  });

  Alpine.data('sugDiffCell', function(cfg) {
    cfg = cfg || {};
    var MODEL_HINT_CLIP = 20;
    return {
      finalField: '',
      modelField: '',
      init: function() {
        var ds = (this.$el && this.$el.dataset) || {};
        this.finalField = ds.finalField || cfg.finalField || '';
        this.modelField = ds.modelField || cfg.modelField || '';
      },
      get item() { return this.s || {}; },
      get finalValue() { return this.item[this.finalField]; },
      get hasFinal() { return !!this.finalValue; },
      get differs() { return this.finalValue !== this.item[this.modelField]; },
      get modelTitle() { return '模型建议: ' + (this.item[this.modelField] || ''); },
      get modelHint() {
        var raw = this.item[this.modelField];
        var text = raw || '(空)';
        var clipFn = typeof this.clip === 'function' ? this.clip : function(s, n) {
          var str = s === undefined || s === null ? '' : String(s);
          return str.length > n ? str.slice(0, n) + '…' : str;
        };
        return '（原 ' + clipFn.call(this, text, MODEL_HINT_CLIP) + '）';
      }
    };
  });

  Alpine.data('sectionNav', function() {
    var targets = [];
    var disconnect = null;
    var mo = null;

    function sameList(a, b) {
      if (a.length !== b.length) return false;
      for (var i = 0; i < a.length; i++) if (a[i] !== b[i]) return false;
      return true;
    }

    function collect(comp) {
      var next = [];
      if (comp.$el) {
        Array.prototype.forEach.call(comp.$el.querySelectorAll('[data-target]'), function(a) {
          var el = document.getElementById(a.getAttribute('data-target'));
          if (el) next.push(el);
        });
      }
      if (disconnect && sameList(targets, next)) return;
      if (disconnect) disconnect();
      targets = next;
      disconnect = observeSections(targets, '-80px 0px -65% 0px', function(id) {
        comp.active = id;
      });
    }

    return {
      active: '',

      init: function() {
        var self = this;
        collect(self);
        if (typeof MutationObserver === 'undefined' || !this.$el) return;
        mo = new MutationObserver(function() { collect(self); });
        mo.observe(this.$el, {
          childList: true,
          subtree: true,
          attributes: true,
          attributeFilter: ['data-target']
        });
      },

      destroy: function() {
        if (mo) { mo.disconnect(); mo = null; }
        if (disconnect) { disconnect(); disconnect = null; }
      },

      jump: function(id) {
        var el = document.getElementById(id);
        if (!el) return;
        this.active = id;
        scrollToSection(el, !!(targets.length && el === targets[0]));
      }
    };
  });

});
