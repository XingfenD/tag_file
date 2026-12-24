/* Alpine.js Shared Stores (Toast / Confirm / Form Modal).
   Loaded before Alpine so alpine:init registers all stores first. */

(function() {

var TOAST_ICON_NAMES = {
  success: 'check-circle',
  error: 'alert',
  info: 'info'
};

var MODAL_FOCUS_STACK = [];

var MODAL_FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]),' +
  ' textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

var TOAST_MAX_ITEMS = 5;
var TOAST_ENTER_MS = 220;
var TOAST_LEAVE_MS = 220;
var TOAST_DURATIONS = { success: 3000, info: 3000, error: 5000 };

/* getClientRects 为空即不可达：x-show 关掉的页脚按钮、未激活的模态都算。 */
function modalFocusables(root) {
  var out = [];
  if (!root || !root.querySelectorAll) return out;
  var nodes = root.querySelectorAll(MODAL_FOCUSABLE);
  for (var i = 0; i < nodes.length; i++) {
    var el = nodes[i];
    if (el.getClientRects && !el.getClientRects().length) continue;
    out.push(el);
  }
  return out;
}

function modalFocusEnter(root, target) {
  if (!root) return;
  var items = modalFocusables(root);
  var to = target || items[0] || null;
  MODAL_FOCUS_STACK.push({ root: root, restore: document.activeElement || null });
  if (to && to.focus) to.focus();
}

/* 非栈顶的关闭只出栈：上层遮罩还开着时把焦点抢回背后页面会打断它。 */
function modalFocusLeave(root) {
  var idx = -1;
  for (var i = MODAL_FOCUS_STACK.length - 1; i >= 0; i--) {
    if (MODAL_FOCUS_STACK[i].root === root) { idx = i; break; }
  }
  if (idx === -1) return;
  var session = MODAL_FOCUS_STACK.splice(idx, 1)[0];
  if (idx !== MODAL_FOCUS_STACK.length) return;
  var el = session.restore;
  if (el && el.focus && (!el.getClientRects || el.getClientRects().length)) el.focus();
}

/* Tab 只在栈顶对话框内循环：越过首末元素绕回，焦点已在对话框外就拉回。 */
function modalFocusTrap(e) {
  var top = MODAL_FOCUS_STACK[MODAL_FOCUS_STACK.length - 1];
  if (!top) return;
  var items = modalFocusables(top.root);
  if (!items.length) { e.preventDefault(); return; }
  var cur = document.activeElement;
  if (cur && top.root.contains && !top.root.contains(cur)) { e.preventDefault(); items[0].focus(); return; }
  if (e.shiftKey ? cur !== items[0] : cur !== items[items.length - 1]) return;
  e.preventDefault();
  (e.shiftKey ? items[items.length - 1] : items[0]).focus();
}

document.addEventListener('alpine:init', function() {
  function highlightSegments(msg) {
    msg = msg == null ? '' : String(msg);
    var out = [], re = /«([^»]+)»/g, last = 0, m;
    while ((m = re.exec(msg)) !== null) {
      if (m.index > last) out.push({ text: msg.slice(last, m.index), em: false });
      out.push({ text: m[1], em: true });
      last = re.lastIndex;
    }
    if (last < msg.length) out.push({ text: msg.slice(last), em: false });
    return out.length ? out : [{ text: msg, em: false }];
  }

  Alpine.store('toast', {
    items: [],
    nextId: 1,
    maxItems: TOAST_MAX_ITEMS,
    enterMs: TOAST_ENTER_MS,
    leaveMs: TOAST_LEAVE_MS,
    durations: TOAST_DURATIONS,
    show: function(msg, type) {
      type = type || 'info';
      var duration = this.durations[type] || this.durations.info;
      var item = {
        id: this.nextId++, msg: msg, type: type, duration: duration,
        leaving: false, dismissing: false, timer: null, remaining: duration,
        startedAt: 0, shownAt: Date.now()
      };
      this.items.push(item);
      this.arm(item);
      while (this.items.length > this.maxItems) this.remove(this.items[0]);
    },
    arm: function(item) {
      var self = this;
      item.startedAt = Date.now();
      item.timer = setTimeout(function() { self.dismiss(item.id); }, item.remaining);
    },
    pause: function(id) {
      var item = this.byId(id);
      if (!item || item.leaving || item.dismissing || item.timer == null) return;
      clearTimeout(item.timer);
      item.timer = null;
      item.remaining = Math.max(0, item.remaining - (Date.now() - item.startedAt));
    },
    resume: function(id) {
      var item = this.byId(id);
      if (!item || item.leaving || item.dismissing || item.timer != null) return;
      this.arm(item);
    },
    dismiss: function(id) {
      var item = this.byId(id);
      if (!item || item.leaving || item.dismissing) return;
      if (item.timer != null) { clearTimeout(item.timer); item.timer = null; }
      item.dismissing = true;
      var self = this;
      var wait = Math.max(0, this.enterMs - (Date.now() - item.shownAt));
      setTimeout(function() {
        if (self.items.indexOf(item) === -1) return;
        item.dismissing = false;
        item.leaving = true;
        item.timer = setTimeout(function() { self.remove(item); }, self.leaveMs);
      }, wait);
    },
    remove: function(item) {
      if (item.timer != null) { clearTimeout(item.timer); item.timer = null; }
      var i = this.items.indexOf(item);
      if (i !== -1) this.items.splice(i, 1);
    },
    byId: function(id) {
      for (var i = 0; i < this.items.length; i++) {
        if (this.items[i].id === id) return this.items[i];
      }
      return null;
    },
    iconName: function(type) { return TOAST_ICON_NAMES[type] || TOAST_ICON_NAMES.info; },
    segments: function(msg) {
      return highlightSegments(msg);
    }
  });

  /* «» 标记确认消息中需要高亮的实体名。 */
  Alpine.store('confirm', {
    active: false,
    msg: '',
    title: '确认操作',
    confirmText: '确认',
    /* danger 是默认：删除类操作不该因为调用方忘了传参而变成安全色；
       primary 供重新识别/恢复默认这类非破坏性确认使用。 */
    variant: 'danger',
    onOk: null,
    onCancel: null,
    show: function(msg, onOk, onCancel, opts) {
      opts = opts || {};
      this.msg = msg;
      this.title = opts.title || '确认操作';
      this.confirmText = opts.confirmText || '确认';
      this.variant = opts.variant === 'primary' ? 'primary' : 'danger';
      this.onOk = onOk || null;
      this.onCancel = onCancel || null;
      this.active = true;
    },
    get segments() {
      return highlightSegments(this.msg);
    },
    ok: function() {
      this.active = false;
      var f = this.onOk;
      this.onOk = null;
      if (f) f();
    },
    cancel: function() {
      this.active = false;
      var f = this.onCancel;
      this.onCancel = null;
      if (f) f();
    }
  });

  /* ── Form Modal ── */
  Alpine.store('modal', {
    active: false,
    title: '',
    saveLabel: '保存',
    sizeLg: false,
    fields: [],
    loading: false,
    onSave: null,
    show: function(opts) {
      this.title = opts.title || '';
      this.fields = (opts.fields || []).map(function(f) {
        var nf = {};
        for (var k in f) nf[k] = f[k];
        if (nf.value == null) nf.value = '';
        nf.readonly = !!nf.readonly;
        nf.required = !!nf.required;
        return nf;
      });
      this.saveLabel = opts.saveLabel || '保存';
      this.sizeLg = opts.size === 'lg';
      this.onSave = opts.onSave || null;
      this.loading = false;
      this.active = true;
    },
    close: function() {
      this.active = false;
      this.fields = [];
      this.onSave = null;
    },
    values: function() {
      var out = {};
      this.fields.forEach(function(f) {
        out[f.name] = f.value;
        /* 联想字段的选中 id 单独成键：输入框里的名称只是文本，提交方按 id 落库。 */
        if (f.autocomplete && f.autocomplete.idField) out[f.autocomplete.idField] = f.pickedId;
      });
      return out;
    },
    save: async function() {
      if (!this.onSave) { this.close(); return; }
      for (var i = 0; i < this.fields.length; i++) {
        var f = this.fields[i];
        // 弹窗页脚按钮走 save() 而非 form submit，原生 required 约束不生效，
        // 在这里统一做 trim 非空校验（文案默认 label+不能为空，requiredMsg 可覆盖）。
        if (f.required && String(f.value == null ? '' : f.value).trim() === '') {
          showToast(f.requiredMsg || ((f.label || '字段') + '不能为空'), 'error');
          return;
        }
      }
      var self = this;
      await withBusy(this, 'loading', async function() {
        try {
          var result = await self.onSave(self.values());
          if (result !== false) self.close();
        } catch (e) {
          console.error('Modal save error:', e);
          if (!e || !e.reported) showToast((e && e.message) || '保存失败', 'error');
        }
      });
    }
  });

  /* 弹窗根节点上的焦点管理：跟随 store 开关进入焦点栈、按配置聚焦目标并在关闭时恢复。 */
  Alpine.data('dialogFocus', function(cfg) {
    cfg = cfg || {};
    var root = null;
    var opened = false;
    var ticket = 0;
    function sync() {
      var next = !!(cfg.open ? cfg.open() : false);
      if (next === opened) return;
      opened = next;
      var mine = ++ticket;
      if (!next) {
        modalFocusLeave(root);
        return;
      }
      Alpine.nextTick(function() {
        if (mine !== ticket) return;
        var spec = cfg.target;
        var target = typeof spec === 'function' ? spec() : spec;
        if (typeof target === 'string') target = root.querySelector(target);
        modalFocusEnter(root, target || null);
      });
    }
    return {
      init: function() {
        root = this.$el;
        this._focusEffect = Alpine.effect(sync);
      },
      destroy: function() {
        ticket++;
        if (this._focusEffect) {
          Alpine.release(this._focusEffect);
          this._focusEffect = null;
        }
        modalFocusLeave(root);
      }
    };
  });
});

/* ── Global Store Shortcuts ── */
window.showToast = function(msg, type) { Alpine.store('toast').show(msg, type); };
window.showConfirm = function(msg, onOk, onCancel, opts) { Alpine.store('confirm').show(msg, onOk, onCancel, opts); };
window.Modal = {
  show: function(opts) { Alpine.store('modal').show(opts); }
};

/* 向活跃下拉派发局部事件；处理器关闭后 preventDefault 认领，供 Esc 分层判断。 */
function closeActiveDropdowns() {
  if (typeof document === 'undefined' || !document.querySelectorAll) return false;
  var lists = document.querySelectorAll('.dropdown.active');
  var closed = false;
  for (var i = 0; i < lists.length; i++) {
    var ev = new CustomEvent('dropdown-close', { cancelable: true });
    lists[i].dispatchEvent(ev);
    if (ev.defaultPrevented) closed = true;
    else console.warn('dropdown-close handler did not acknowledge', lists[i]);
  }
  return closed;
}

/* ── Global Keyboard Shortcuts ── */
document.addEventListener('keydown', function(e) {
  if (isComposingEvent(e)) return;
  /* Tab 归模态焦点陷阱：没有对话框开着就原样放行给浏览器。 */
  if (e.key === 'Tab') { modalFocusTrap(e); return; }
  /* Esc 分层：先只关下拉；真的关掉了就到此为止，弹窗/命令面板/确认框
     留给下一次 Esc。 */
  if (e.key === 'Escape' && closeActiveDropdowns()) return;
  if ((e.ctrlKey || e.metaKey) && e.key === 'k') {
    e.preventDefault();
    var currentModal = Alpine.store('modal');
    var currentConfirm = Alpine.store('confirm');
    if ((currentModal && currentModal.active) || (currentConfirm && currentConfirm.active)) return;
    var palette = Alpine.store('palette');
    if (palette) palette.show();
    return;
  }
  var paletteStore = Alpine.store('palette');
  if (e.key === 'Escape' && paletteStore && paletteStore.open) {
    paletteStore.close();
    return;
  }
  var modal = Alpine.store('modal');
  if (modal && modal.active) {
    if (e.key === 'Escape') { modal.close(); return; }
    if (e.key === 'Enter') {
      // selectMenu 等组件已在目标上 preventDefault（展开/选中），别再保存。
      if (e.defaultPrevented) return;
      var overlay = document.getElementById('form-modal');
      if (overlay && overlay.querySelector('.dropdown.active')) return;
      var t = e.target;
      var tag = t && t.tagName;
      // BUTTON 上的 Enter 由浏览器原生激活该按钮（取消/保存各走各的 click）；
      // combobox 触发器同样不该冒泡成一次保存。
      if (tag === 'TEXTAREA' || tag === 'BUTTON' ||
          (t && t.getAttribute && t.getAttribute('role') === 'combobox')) return;
      e.preventDefault();
      modal.save();
      return;
    }
  }
  if (e.key === 'Escape') {
    var confirm = Alpine.store('confirm');
    if (confirm && confirm.active) confirm.cancel();
  }
});

})();
