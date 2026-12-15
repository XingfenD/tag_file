/* ═══════════════════════════════════════════
   TagFile — Alpine.js Shared Components
   tagSearch / inlineEdit / infoTip / sortControls / configGroup / selectMenu
   ＋ suggestStep/suggestKeydown（联想键盘导航原语，宿主含审核页目录联想）
   加载契约：只注册 alpine:init 监听，不碰其它 core 文件的全局；模板按名字
   （x-data="tagSearch(...)" 等）引用这些组件，改名要同步改全部模板。
   ═══════════════════════════════════════════ */

/* ── 联想键盘导航原语 ──
   tagSearch（标签联想）与审核页目录联想共用同一条回绕步进 + 按键分发；
   Enter 语义差异由 api.selectFirstOnEnter 注入：true 时打开列表且有候选就
   吃掉 Enter 选高亮项（无高亮选首个），false 时仅真正高亮才吃，否则放行
   给宿主表单提交。Esc 只在列表打开时消费事件（stopPropagation），关闭态
   放行，让外层弹窗/面板接住下一次 Esc。api 字段：items/isOpen/open/close/
   getHighlight/setHighlight/pick(i)/selectFirstOnEnter。 */
function suggestStep(cur, len, delta) {
  if (!len) return cur;
  return ((cur + delta) % len + len) % len;
}

function suggestKeydown(e, api) {
  var items = api.items();
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault();
    if (!api.isOpen()) api.open();
    if (items.length) api.setHighlight(suggestStep(api.getHighlight(), items.length, e.key === 'ArrowDown' ? 1 : -1));
  } else if (e.key === 'Enter' || e.key === 'Tab') {
    var h = api.getHighlight();
    if (api.isOpen() && items.length && (api.selectFirstOnEnter || (h >= 0 && items[h]))) {
      e.preventDefault();
      api.pick(api.selectFirstOnEnter ? (h >= 0 ? h : 0) : h);
    }
  } else if (e.key === 'Escape') {
    if (!api.isOpen()) return;
    e.stopPropagation();
    api.close();
  }
}

document.addEventListener('alpine:init', function() {

  /* ── Tag Search Autocomplete ──
     Usage:
     <div x-data="tagSearch({ tags: allTags })" @tag-selected="onPicked($event.detail)">
       <input x-model="value" @input="render" @focus="render" @keydown="onKeydown" ...>
       <div class="dropdown" :class="{active: open}">
         <template x-for="(t,i) in filtered" :key="t.id">
           <div class="dropdown-item" :class="{highlighted: i===highlight}"
                @mouseover="highlight=i" @mousedown.prevent="select(t)">
             <span x-text="t.path || t.name"></span>
             <small x-text="' (' + (t.cat || '') + ')'"></small>
           </div>
         </template>
       </div>
     </div>
  ── */
  Alpine.data('tagSearch', function(cfg) {
    cfg = cfg || {};
    return {
      value: '',
      tags: [],
      open: false,
      highlight: -1,
      selectedId: null,
      init: function() {
        this.tags = cfg.tags || [];
        this.value = (typeof cfg.value === 'function' ? cfg.value() : (cfg.value || ''));
        if (typeof cfg.reset === 'function') {
          var self = this;
          var last = cfg.reset();
          Alpine.effect(function() {
            var cur = cfg.reset();
            if (cur !== last) {
              last = cur;
              self.value = '';
              self.selectedId = null;
              self.open = false;
              self.highlight = -1;
            }
          });
        }
      },
      tagsLive: function() {
        return typeof cfg.tags === 'function' ? cfg.tags() : (cfg.tags || this.tags);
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
      render: function() {
        this.selectedId = null;
        this.open = this.filtered.length > 0;
        this.highlight = -1;
      },
      select: function(t) {
        this.value = t.name;
        this.selectedId = t.id || '';
        this.close();
        this.$dispatch('tag-selected', { id: this.selectedId, name: this.value, tag: t });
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

  /* ── Inline Edit ──
     用法见 templates/partials/inline_edit.html（inlineEditCell partial，四处行内编辑单元格单源）。
     裸写骨架：<span x-data="inlineEdit({ value: () => t.name, onSave: (v) => rename(v) })">
       <input x-ref="input" x-model="value" class="input-inline"
              readonly="readonly" :readonly="!editing"
              @click="enter" @blur="editing && save()"
              @click.outside="editing && save()" @keydown="onKeydown">
     </span>
  ── */
  Alpine.data('inlineEdit', function(cfg) {
    cfg = cfg || {};
    return {
      value: '',
      original: '',
      editing: false,
      saving: false,
      init: function() {
        var self = this;
        this.value = cfg.value ? cfg.value() : '';
        this.original = this.value;
        /* 宿主数据变化（如详情页切换文件）同步进来；编辑中的本地输入不被打断。 */
        this._effect = Alpine.effect(function() {
          if (self.editing) return;
          var v = cfg.value ? cfg.value() : '';
          if (v !== self.value) { self.value = v; self.original = v; }
        });
      },
      /* x-for 行重绘/切页时 Alpine 会调用 destroy；不释放 effect 会累积已死订阅。 */
      destroy: function() {
        if (this._effect) Alpine.release(this._effect);
      },
      get display() {
        return this.value || (cfg.emptyText || '');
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
          return Promise.resolve(cfg.onSave ? cfg.onSave(newVal) : null)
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

  /* ── Info Tip (hover / focus / touch toggle) ──
     Usage:
     <span class="info-tip" x-data="infoTip" tabindex="0"
           @pointerenter="enter($event)" @pointerleave="leave($event)"
           @pointerdown="down($event)"
           @focusin="focusIn()" @focusout="focusOut()" @click.prevent="tap()">
       <span class="info-tip-mark">{{template "icon" (dict "Name" "info")}}</span>
       <span class="info-tip-pop" x-show="open" x-cloak x-text="description"></span>
     </span>
     Mouse/pen hover and keyboard focus show the tip; a touch tap toggles it.
     The tap's synthetic focus/mouseenter are suppressed so the first tap
     leaves the tip open. Description text lives at the usage site (x-text,
     never x-html); this component only owns the open/hide state.
   ── */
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

  /* ── Sort Controls (sessionStorage persisted) ──
     Usage:
     <div x-data="sortControls({ prefix: 'tagfile_tree', defaultField: 'name', defaultOrder: 'asc', onChange: (f,o) => {} })">
       {{template "selectMenuField" …}}（value: () => field, onChange: v => field = v, @change="change()"）
       <button :class="{desc: order==='desc'}" @click="toggle">...</button>
     </div>
  ── */
  Alpine.data('sortControls', function(cfg) {
    cfg = cfg || {};
    return {
      field: 'name',
      order: 'asc',
      init: function() {
        var prefix = cfg.prefix || 'tagfile';
        var st = readSortState(prefix, { field: cfg.defaultField || 'name', order: cfg.defaultOrder || 'asc' });
        this.field = st.field;
        this.order = st.order;
      },
      get orderLabelHtml() {
        return this.order === 'desc' ? '降序 ' + iconHtml('chevron-down') : '升序 ' + iconHtml('chevron-up');
      },
      change: function() {
        var prefix = cfg.prefix || 'tagfile';
        sessionStorage.setItem(prefix + '_sort_field', this.field);
        sessionStorage.setItem(prefix + '_sort_order', this.order);
        if (cfg.onChange) cfg.onChange(this.field, this.order);
      },
      toggle: function() {
        this.order = this.order === 'asc' ? 'desc' : 'asc';
        this.change();
      }
    };
  });

  /* Config Group: owns only collapsed state persisted under cfg.key. */
  Alpine.data('configGroup', function(cfg) {
    cfg = cfg || {};
    var storageKey = cfg.key || 'tagfile_config_collapsed';
    return {
      collapsed: false,
      readMap: function() {
        return readStoredJSON(localStorage, storageKey, {});
      },
      init: function() {
        var stored = this.readMap()[cfg.id];
        this.collapsed = stored === undefined ? !!cfg.startCollapsed : !!stored;
        // 落地到 #<id> 的人（页面内的锚点链接、跨页链接）要的是这张卡片，
        // 不是一条折叠条。锚点用的是卡片自身的 DOM id（ai-enqueue-card、
        // config-card-<id>），存储键却是 cfg.id，两者不一定相同。
        // 这只影响这一次初始化，不写回存储。
        var anchorId = (this.$el && this.$el.id) || cfg.id;
        if (typeof location !== 'undefined' && location.hash === '#' + anchorId) this.collapsed = false;
        // 仅在组体自身高度过渡期间开 overflow:hidden（clipping），避免静止态裁断组内下拉菜单，
        // 也过滤子元素冒泡或同元素其他属性过渡的干扰。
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
        map[cfg.id] = collapsed;
        try { localStorage.setItem(storageKey, JSON.stringify(map)); } catch (e) {}
      },
      clipBody: false
    };
  });

  /* ── Select Menu (app-styled listbox; native <select> 的展开态是系统菜单，CSS 够不着) ──
     用法见 templates/partials/select_menu.html（selectMenuField partial，模板宿主单源）：
     <div class="select-menu input-w-sm" x-data="selectMenu({ options: () => categories,
            value: () => addCategoryID, onChange: v => addCategoryID = v, placeholder: '选择分类' })"
          @change="addParent = ''"> …trigger + .dropdown 列表骨架… </div>
     value 用活 getter：init 里挂 Alpine.effect 把外部改动镜像进来（重置/联动），
     onChange 把用户选择写回宿主；$dispatch('change') 供 @change 副作用（touch/nextFile）。
     键盘与 ARIA 走 combobox+listbox 的 activedescendant 模式：焦点始终在 trigger，
     ↑/↓/Home/End 移动 highlight，Enter/Space 选中，Esc/外点/Tab 关闭，单字符 type-ahead。
     id 在工厂闭包里分配固定序号，避免 Alpine $id 每次求值变化导致 ARIA 指针失配；
     search 构建器经 partials/select_menu.html 的 selectMenuField 复用同一骨架。 */
  var selectMenuSeq = 0;
  Alpine.data('selectMenu', function(cfg) {
    cfg = cfg || {};
    var uid = ++selectMenuSeq;
    return {
      value: '',
      open: false,
      highlight: -1,
      init: function() {
        var self = this;
        this.value = this.readValue();
        if (typeof cfg.value === 'function') {
          Alpine.effect(function() { self.value = self.readValue(); });
        }
      },
      readValue: function() {
        var v = typeof cfg.value === 'function' ? cfg.value() : cfg.value;
        return v == null ? '' : String(v);
      },
      get options() {
        var o = typeof cfg.options === 'function' ? cfg.options() : cfg.options;
        return o || [];
      },
      get disabled() {
        return !!(typeof cfg.disabled === 'function' ? cfg.disabled() : cfg.disabled);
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
        return s ? s.label : (cfg.placeholder || '');
      },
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
        if (cfg.onChange) cfg.onChange(v);
        this.$dispatch('change', { value: v });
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

  /* ── 页内目录 ──
     通过 [data-target] 收集区块并交由 scrollspy 观察高亮；
     MutationObserver 负责响应 x-for 晚于 init 插入的动态锚点。 */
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
