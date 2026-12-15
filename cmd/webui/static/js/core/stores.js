/* Alpine.js Shared Stores (Toast / Confirm / Form Modal).
   Loaded before Alpine so alpine:init registers all stores first. */

/* Toast 图标：sprite 里的描边图标，stroke 取 currentColor（即各类型的语义色）。
   常量字符串不掺任何用户输入，模板用 x-html 渲染是安全的。 */
var TOAST_ICONS = {
  success: iconHtml('check-circle'),
  error: iconHtml('alert'),
  info: iconHtml('info')
};

var MODAL_FOCUS_STACK = [];

var MODAL_FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]),' +
  ' textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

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
  Alpine.store('toast', {
    items: [],
    nextId: 1,
    maxItems: 5,
    enterMs: 320,
    leaveMs: 240,
    durations: { success: 3000, info: 3000, error: 5000 },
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
    icon: function(type) { return TOAST_ICONS[type] || TOAST_ICONS.info; },
    segments: function(msg) {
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
  });

  /* ── Confirm Modal ──
     name 是被操作实体的名字：模态按 segments() 把它渲染成 .entity-chip
     芯片（与 .tag 同一套 accent 配色）。 */
  Alpine.store('confirm', {
    active: false,
    msg: '',
    name: '',
    title: '确认操作',
    confirmText: '确认',
    /* danger 是默认：删除类操作不该因为调用方忘了传参而变成安全色；
       primary 供重新识别/恢复默认这类非破坏性确认使用。 */
    variant: 'danger',
    onOk: null,
    onCancel: null,
    show: function(msg, onOk, onCancel, name, opts) {
      opts = opts || {};
      this.msg = msg;
      this.name = name || '';
      this.title = opts.title || '确认操作';
      this.confirmText = opts.confirmText || '确认';
      this.variant = opts.variant === 'primary' ? 'primary' : 'danger';
      this.onOk = onOk || null;
      this.onCancel = onCancel || null;
      this.active = true;
      var self = this;
      Alpine.nextTick(function() {
        /* 破坏性确认默认落在取消按钮：Enter 不该一键删除；primary 变体落在动作按钮。 */
        modalFocusEnter(document.getElementById('confirm-modal'),
          document.getElementById(self.variant === 'primary' ? 'confirm-ok' : 'confirm-cancel'));
      });
    },
    segments: function() {
      var i = this.name ? this.msg.indexOf(this.name) : -1;
      if (i < 0) return [{ text: this.msg, em: false }];
      var out = [];
      if (i > 0) out.push({ text: this.msg.slice(0, i), em: false });
      out.push({ text: this.name, em: true });
      if (i + this.name.length < this.msg.length) out.push({ text: this.msg.slice(i + this.name.length), em: false });
      return out;
    },
    ok: function() {
      modalFocusLeave(document.getElementById('confirm-modal'));
      this.active = false;
      var f = this.onOk;
      this.onOk = null;
      if (f) f();
    },
    cancel: function() {
      modalFocusLeave(document.getElementById('confirm-modal'));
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
      var root = document.getElementById('form-modal');
      Alpine.nextTick(function() {
        modalFocusEnter(root, root && root.querySelector('input:not([readonly])'));
      });
    },
    close: function() {
      modalFocusLeave(document.getElementById('form-modal'));
      this.active = false;
      this.fields = [];
      this.onSave = null;
    },
    values: function() {
      var out = {};
      this.fields.forEach(function(f) { out[f.name] = f.value; });
      return out;
    },
    save: async function() {
      if (!this.onSave) { this.close(); return; }
      for (var i = 0; i < this.fields.length; i++) {
        var f = this.fields[i];
        // 弹窗页脚按钮走 save() 而非 form submit，原生 required 约束不生效，
        // 在这里统一做 trim 非空校验（文案默认 label+不能为空，requiredMsg 可覆盖）。
        if (f.type !== 'checkbox' && f.required && String(f.value == null ? '' : f.value).trim() === '') {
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
});

/* ── Global Store Shortcuts ── */
window.showToast = function(msg, type) { Alpine.store('toast').show(msg, type); };
window.showConfirm = function(msg, onOk, onCancel, name, opts) { Alpine.store('confirm').show(msg, onOk, onCancel, name, opts); };
window.Modal = {
  show: function(opts) { Alpine.store('modal').show(opts); },
  close: function() { Alpine.store('modal').close(); }
};

/* 全站唯一的下拉关闭入口：组件不在 window 上挂监听，模板子树反复替换
   也不会累积监听器。只遍历仍挂在 DOM 里的 .dropdown.active，返回是否
   至少关掉了一个，供 Esc 分层判断。 */
function closeActiveDropdowns() {
  if (typeof document === 'undefined' || !document.querySelectorAll) return false;
  var lists = document.querySelectorAll('.dropdown.active');
  var closed = false;
  for (var i = 0; i < lists.length; i++) {
    var host = lists[i].closest ? lists[i].closest('[x-data]') : null;
    if (!host || typeof Alpine === 'undefined' || !Alpine.$data) continue;
    var data = Alpine.$data(host);
    if (data && typeof data.close === 'function') {
      data.close();
      closed = true;
    }
  }
  return closed;
}

/* ── Global Keyboard Shortcuts ── */
document.addEventListener('keydown', function(e) {
  /* Tab 归模态焦点陷阱：没有对话框开着就原样放行给浏览器。 */
  if (e.key === 'Tab') { modalFocusTrap(e); return; }
  /* Esc 分层：先只关下拉；真的关掉了就到此为止，弹窗/命令面板/确认框
     留给下一次 Esc。 */
  if (e.key === 'Escape' && closeActiveDropdowns()) return;
  if ((e.ctrlKey || e.metaKey) && e.key === 'k') {
    e.preventDefault();
    var palette = Alpine.store('palette');
    if (palette) palette.show();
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
    var palette = Alpine.store('palette');
    if (palette && palette.open) palette.close();
    var confirm = Alpine.store('confirm');
    if (confirm && confirm.active) confirm.cancel();
  }
});
