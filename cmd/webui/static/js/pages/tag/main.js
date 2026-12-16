/* ═══════════════════════════════════════════
   TagFile — Tag Page (Alpine.js)
   State, CRUD, Tree/Flat Views, Target Drag
   ═══════════════════════════════════════════ */

document.addEventListener('alpine:init', function() {
  function findTreeEntry(list, tagID, parent) {
    for (var i = 0; i < (list || []).length; i++) {
      var node = list[i];
      if (Number(node.tag.id) === Number(tagID)) {
        return { list: list, index: i, node: node, parent: parent || null };
      }
      if (node.children && node.children.length) {
        var hit = findTreeEntry(node.children, tagID, node);
        if (hit) return hit;
      }
    }
    return null;
  }

  function setTreePaths(node, path) {
    node.tag.path = path;
    (node.children || []).forEach(function(child) {
      setTreePaths(child, path + ' / ' + child.tag.name);
    });
  }

  function compareTreePath(a, b) {
    var pa = String(a.tag.path || a.tag.name || '');
    var pb = String(b.tag.path || b.tag.name || '');
    return pa < pb ? -1 : (pa > pb ? 1 : 0);
  }

  function createToggleEl(tagID) {
    return domEl('span', {
      className: 'tree-toggle',
      'data-action': 'toggle-collapse',
      'data-tag-id': tagID
    }, [createIconEl('chevron-right')]);
  }

  Alpine.data('tagPage', function() {
    return {
      view: 'tree',
      category: '',
      query: '',
      queryInput: '',
      page: 1,
      categories: [],
      tree: [],
      flatItems: [],
      /* 平铺视图的整份标签索引：分页的 flatItems 只有当前页，父标签联想不能用它。 */
      tagIndex: [],
      pagination: {},
      /* 侧栏计数来自未过滤的树，避免选中分类后其他分类被过滤结果清零。 */
      sideCounts: {},
      sideTotal: 0,
      valuesMap: {},
      collapsed: {},
      /* 拖拽进行中标记：drop-zone-row 只在拖起时滑出，zone 元素常驻 DOM 供 elementFromPoint 命中。 */
      dragging: false,
      dragMoving: false,
      tagAdding: false,
      loading: true,
      /* 分类侧栏的首次加载态：列表 loading 归标签区，侧栏不复用。 */
      catsLoading: true,
      error: '',
      addCategoryID: '',
      addParent: '',
      addParentReset: 0,
      addName: '',
      addDesc: '',
      /* 分类侧栏的行内编辑态（「全部」行 id 是 ''，不可改名）。 */
      catEditor: createInlineRowEditor({
        emptyID: null,
        canRename: function(item) { return item.id !== ''; },
        rename: async function(item, next) {
          var resp = await API.put('/api/categories/' + item.id, { name: next });
          return reportResult(resp, '分类已更新', '更新失败');
        },
        create: async function(name) {
          var resp = await API.post('/api/categories', { name: name });
          if (!reportResult(resp, '分类已添加', '添加失败')) return null;
          return resp.id;
        },
        onRenamed: async function() {
          await this.reloadCategories();
          this.refresh();
        },
        onCreated: function(id, name) {
          this.categories.push({ id: id, name: name, desc: '' });
          this.selectCategory(id);
        }
      }),

      /* ── Lookup helpers ── */
      categoryByID: function(id) {
        for (var i = 0; i < this.categories.length; i++) {
          if (this.categories[i].id === id) return this.categories[i];
        }
        return null;
      },

      catName: function(cid) {
        var cat = this.categoryByID(cid);
        return cat ? cat.name : '';
      },

      /* 扁平索引在 tree 变化时重建（见 init 的 $watch），供父标签联想按键取用。 */
      allTags: function() {
        return this.tagIndex;
      },

      _flattenTree: function() {
        var result = [];
        var self = this;
        (function walk(items) {
          (items || []).forEach(function(item) {
            result.push({
              name: item.tag.name,
              path: item.tag.path,
              cat: self.catName(item.tag.cid),
              cid: item.tag.cid,
              id: item.tag.id
            });
            if (item.children && item.children.length > 0) walk(item.children);
          });
        })(this.tree);
        return result;
      },

      parentTagChoices: function() {
        var all = this.allTags();
        if (!this.addCategoryID) return all;
        var catID = parseInt(this.addCategoryID);
        return all.filter(function(t) { return t.cid === catID; });
      },

      categoryOptions: function() {
        return [{ value: '', label: '选择分类' }].concat(
          (this.categories || []).map(function(c) { return { value: String(c.id), label: c.name }; })
        );
      },

      onAddCategoryChange: function() {
        this.addParent = '';
        this.addParentReset++;
      },

      updateSideCounts: function(tree) {
        var counts = {};
        var total = 0;
        (function walk(items) {
          (items || []).forEach(function(item) {
            counts[item.tag.cid] = (counts[item.tag.cid] || 0) + 1;
            total++;
            if (item.children) walk(item.children);
          });
        })(tree);
        this.sideCounts = counts;
        this.sideTotal = total;
      },

      /* 过滤视图下的变更也要回写侧栏：单独取一次未过滤的树。 */
      reloadSideCounts: async function() {
        var data = await API.get('/api/tags?view=tree');
        if (!data.ok) { reportFailure(data, '侧栏计数刷新失败'); return; }
        if (data.view === 'tree') this.updateSideCounts(data.tree || []);
      },

      sidebarItems: function() {
        var counts = this.sideCounts || {};
        var list = [{ id: '', name: '全部', count: this.sideTotal || 0 }];
        this.categories.forEach(function(c) {
          list.push({ id: c.id, name: c.name, count: counts[c.id] || 0 });
        });
        return list;
      },

      /* ── Initialization ── */
      init: function() {
        var self = this;
        this.catEditor.page = this;
        /* DOM 渲染的树节点没有 Alpine 作用域，行内操作靠 data-action 点击委托 */
        var actions = {
          'toggle-collapse': function(el, e) { e.preventDefault(); self.toggleCollapse(el.getAttribute('data-tag-id')); },
          'remove-value': function(el, e) { e.preventDefault(); self.removeTagValue(el.closest('.tag-tree-node').getAttribute('data-tag-id'), el.getAttribute('data-value')); },
          'add-value': function(el, e) { var n = self.nodeOf(el); if (!n) return; e.preventDefault(); self.addTagValueModal(n.id, n.name); },
          'edit': function(el, e) { var n = self.nodeOf(el); if (!n) return; e.preventDefault(); self.editTag(n); },
          'add-child': function(el, e) { var n = self.nodeOf(el); if (!n) return; e.preventDefault(); self.quickAddChild(n.name, n.cid); },
          'delete': function(el, e) { var n = self.nodeOf(el); if (!n) return; e.preventDefault(); self.deleteTag(n.id, n.name); }
        };
        this.$el.addEventListener('click', function(e) {
          var el = e.target.closest('[data-action]');
          if (!el) return;
          var fn = actions[el.getAttribute('data-action')];
          if (fn) fn(el, e);
        });
        this.$watch('tree', () => {
          this.tagIndex = this._flattenTree();
          this.renderTree();
        });
        this.$watch('categories', () => {
          if (this.view === 'tree') {
            this.tagIndex = this._flattenTree();
            this.renderTree();
          }
        });
        this.$watch('collapsed', () => this.syncCollapsedDom());
        this.$watch('valuesMap', () => this.renderTree());
        this.initDrag();
        this.loadInitial();
      },

      destroy: function() {
        if (this._drag) {
          this._drag.destroy();
          this._drag = null;
        }
        if (this._expandTimer) {
          clearTimeout(this._expandTimer);
          this._expandTimer = null;
        }
      },

      saveTagDescription: async function(item, value) {
        var resp = await API.put('/api/tags/' + item.id, {
          tag_name: item.name,
          description: String(value == null ? '' : value).trim()
        });
        reportResultOrThrow(resp, '描述已更新', '更新失败');
        this.refresh();
      },

      /* 拖拽悬停折叠节点：停留 500ms 自动展开，避免为了放进子级先松手。 */
      _scheduleExpand: function(tagID) {
        var self = this;
        if (this._expandTimer) clearTimeout(this._expandTimer);
        this._expandTimer = null;
        if (!tagID || !this.collapsed[tagID]) return;
        this._expandTimer = setTimeout(function() {
          if (self.collapsed[tagID]) {
            delete self.collapsed[tagID];
            self.collapsed = Object.assign({}, self.collapsed);
          }
        }, 500);
      },

      toggleCollapse: function(tagID) {
        if (this.collapsed[tagID]) {
          delete this.collapsed[tagID];
        } else {
          this.collapsed[tagID] = true;
        }
        this.collapsed = Object.assign({}, this.collapsed);
      },

      _treeRootEl: function() {
        if (this.$refs && this.$refs.treeRoot) return this.$refs.treeRoot;
        if (this.$el && this.$el.querySelector) return this.$el.querySelector('ul.tree-root');
        return null;
      },

      tagByID: function(tagID) {
        var tree = this.tree;
        if (typeof Alpine !== 'undefined' && Alpine.raw) tree = Alpine.raw(tree);
        var entry = findTreeEntry(Array.isArray(tree) ? tree : [], tagID, null);
        return entry ? entry.node.tag : null;
      },

      /* 折叠态由类名驱动：把 collapsed 映射到既有 DOM，不重建子树，CSS 高度过渡才有起点。 */
      syncCollapsedDom: function() {
        var self = this;
        var root = this._treeRootEl() || (typeof document !== 'undefined' ? document : null);
        if (!root || !root.querySelectorAll) return;
        root.querySelectorAll('.tag-tree-node').forEach(function(li) {
          var isC = !!self.collapsed[li.getAttribute('data-tag-id')];
          li.classList.toggle('collapsed', isC);
          var tg = li.querySelector(':scope > .tag-tree-row-main .tree-toggle');
          if (tg) tg.classList.toggle('collapsed', isC);
        });
      },

      nodeOf: function(el) {
        if (!el) return null;
        var node = el.closest ? el.closest('.tag-tree-node') : el;
        if (!node || !node.getAttribute) return null;
        var id = parseInt(node.getAttribute('data-tag-id'), 10);
        if (!id) return null;
        var t = this.tagByID(id);
        if (!t) return null;
        return {
          id: t.id,
          name: t.name,
          cid: t.cid,
          path: t.path || '',
          desc: t.desc || ''
        };
      },

      loadInitial: async function() {
        this.loading = true;
        this.error = '';
        try {
          await this.reloadCategories();
          await this.refresh();
        } finally {
          this.loading = false;
          this.catsLoading = false;
        }
      },

      reloadCategories: async function() {
        var resp = await API.get('/api/categories');
        this.categories = (resp && resp.items) || [];
      },

      /* ── Category sidebar: inline rename / add / delete ── */
      removeCategory: function(c) {
        if (!c || c.id === '') return;
        var self = this;
        confirmDelete('确定删除分类 ' + c.name + '？', '/api/categories/' + c.id, {
          name: c.name, okMsg: '分类已删除', failMsg: '删除失败',
          onOk: function() { self.afterCategoryRemoved(c.id); }
        });
      },

      afterCategoryRemoved: async function(id) {
        if (this.catEditor.editing === id) this.catEditor.cancelRename();
        await this.reloadCategories();
        if (this.category === String(id)) this.category = '';
        /* 底部新建标签表单只校验非空，留着旧 id 会 POST 已删除的分类。 */
        if (String(this.addCategoryID) === String(id)) this.addCategoryID = '';
        this.refresh();
      },

      /* 扁平视图的 q 一定回平铺、树视图无 q 回树，响应视图可在请求前定死。 */
      refresh: function(silent) {
        var effView = this.query ? 'flat' : this.view;
        this.view = effView;
        var self = this;
        var loader = this._loader || (this._loader = createListLoader({
          fetch: function() {
            var params = 'view=' + self.view;
            if (self.category) params += '&category_id=' + self.category;
            if (self.query) params += '&q=' + encodeURIComponent(self.query);
            if (self.view === 'flat') params += '&page=' + self.page;
            return API.get('/api/tags?' + params);
          },
          errKey: 'error',
          netErrMsg: '网络请求失败',
          after: function(s) { s._afterLoad(); }
        }));
        var spec = loader.spec;
        if (effView === 'tree') {
          spec.itemsKey = 'tree';
          spec.dataKey = 'tree';
          spec.clamp = false;
        } else {
          spec.itemsKey = 'flatItems';
          spec.dataKey = 'items';
          spec.clamp = true;
        }
        return loader.load(this, silent);
      },

      _afterLoad: function() {
        if (this.view === 'tree') {
          if (!this.category && !this.query) this.updateSideCounts(this.tree || []);
          else this.reloadSideCounts();
          this.flatItems = [];
          if (!this._initialized) {
            this.collapseAll();
            this._initialized = true;
          }
        } else {
          this.loadTagIndex();
        }
        this.loadValues();
      },

      /* 平铺视图下树是空的，父标签联想改从整份索引接口取。
         all=1 契约在 loadAllTagsSafe 里（view=flat），这里不手拼查询串。 */
      loadTagIndex: async function() {
        this.tagIndex = await API.loadAllTagsSafe();
      },

      /* ── Tag values (batch) ── */
      loadValues: async function() {
        var ids = [];
        var seen = {};
        (function walk(items) {
          items.forEach(function(item) {
            if (!seen[item.tag.id]) { seen[item.tag.id] = true; ids.push(item.tag.id); }
            if (item.children) walk(item.children);
          });
        })(this.tree);
        this.flatItems.forEach(function(item) {
          if (!seen[item.id]) { seen[item.id] = true; ids.push(item.id); }
        });
        if (ids.length === 0) { this.valuesMap = {}; return; }
        var data = await API.get('/api/tags/values/batch?ids=' + encodeURIComponent(ids.join(',')));
        if (!data.ok) { reportFailure(data, '标签预设值加载失败'); this.valuesMap = {}; return; }
        this.valuesMap = data.values || {};
      },

      valuesOf: function(id) {
        return this.valuesMap[id] || [];
      },

      /* ── View / filter state ── */
      switchView: function(view) {
        this.view = view;
        this.page = 1;
        /* 平铺视图不渲染树；留着旧树会让 loadValues 把上一版全库 id 发给
           values/batch。回到树视图时 refresh 会整棵重载。 */
        if (view !== 'tree') this.tree = [];
        this.refresh();
      },

      doSearch: function() {
        this.query = (this.queryInput || '').trim();
        this.page = 1;
        if (this.query && this.view !== 'flat' && !this._preSearchView) this._preSearchView = this.view;
        if (!this.query && this._preSearchView) {
          this.view = this._preSearchView;
          this._preSearchView = '';
        }
        this.refresh();
      },

      clearSearch: function() {
        this.category = '';
        this.query = '';
        this.queryInput = '';
        this.page = 1;
        if (this._preSearchView) {
          this.view = this._preSearchView;
          this._preSearchView = '';
        }
        this.refresh();
      },

      selectCategory: function(cid) {
        this.category = String(cid);
        this.query = '';
        this.queryInput = '';
        this.page = 1;
        if (this._preSearchView) {
          this.view = this._preSearchView;
          this._preSearchView = '';
        }
        this.refresh();
      },

      goToPage: function(page) {
        this.page = page;
        this.refresh();
      },

      renderTree: function() {
        var container = this._treeRootEl();
        if (!container) return;
        var self = this;
        function buildNode(n) {
          var t = n.tag;
          var hasChildren = n.children && n.children.length > 0;
          var valuesEl = domEl('span', { className: 'tag-tree-values' });
          (self.valuesOf(t.id) || []).forEach(function(v) {
            valuesEl.appendChild(domEl('span', {
              className: 'tag tag-clickable',
              'data-value': v.value,
              'data-action': 'remove-value',
              title: '点击删除'
            }, [
              v.value + ' ',
              domEl('span', { className: 'tag-remove' }, [createIconEl('close')])
            ]));
          });
          valuesEl.appendChild(domEl('a', {
            href: '#',
            className: 'btn btn-ghost btn-xs',
            'data-action': 'add-value',
            title: '添加预设值',
            'aria-label': '添加预设值'
          }, [createIconEl('plus')]));

          var row = domEl('div', { className: 'row tag-tree-row-main' }, [
            hasChildren ? createToggleEl(t.id) : domEl('span', { className: 'tree-toggle-spacer' }),
            domEl('span', { className: 'drag-handle', title: '拖拽排序' }, [createIconEl('grip')]),
            domEl('span', { className: 'tag-tree-icon' }, [createIconEl('tag')]),
            domEl('span', { className: 'tag-tree-name', text: t.name }),
            domEl('span', { className: 'text-muted tag-tree-cat', text: '(' + self.catName(t.cid) + ')' }),
            domEl('span', { className: 'text-muted tag-tree-id', text: '#' + t.id }),
            valuesEl,
            domEl('span', { className: 'tree-actions' }, [
              domEl('a', { href: '#', 'data-action': 'edit', className: 'btn btn-default btn-xs glass', text: '编辑' }),
              domEl('a', { href: '#', 'data-action': 'add-child', className: 'btn btn-primary btn-xs', text: '+' }),
              domEl('button', { 'data-action': 'delete', className: 'btn btn-danger btn-xs', text: '删除' })
            ])
          ]);

          var li = domEl('li', {
            className: 'tag-tree-node',
            'data-tag-id': t.id
          }, [row]);

          if (hasChildren) {
            var ul = domEl('ul', { className: 'tree-children' });
            n.children.forEach(function(child) { ul.appendChild(buildNode(child)); });
            li.appendChild(ul);
          }
          return li;
        }
        var frag = document.createDocumentFragment();
        (this.tree || []).forEach(function(n) { frag.appendChild(buildNode(n)); });
        container.replaceChildren(frag);
        this.syncCollapsedDom();
      },

      /* ── Flat view helpers ── */
      parentOf: function(item) {
        if (!item.path || item.path === item.name) return '';
        var idx = item.path.lastIndexOf(' / ');
        if (idx === -1) return '';
        var parentPath = item.path.substring(0, idx);
        var sep = parentPath.lastIndexOf(' / ');
        // The update API takes the parent's own name, not its full path.
        return sep === -1 ? parentPath : parentPath.substring(sep + 3);
      },

      collapseAll: function() {
        var ids = {};
        (function walk(items) {
          items.forEach(function(item) {
            if (item.children && item.children.length > 0) {
              ids[item.tag.id] = true;
              walk(item.children);
            }
          });
        })(this.tree);
        this.collapsed = ids;
      },

      expandAll: function() {
        this.collapsed = {};
      },

      /* ── Target-highlight tree drag ── */
      initDrag: function() {
        if (this._drag) {
          this._drag.destroy();
          this._drag = null;
        }
        if (typeof createTargetDrag !== 'function' || !this.$el || !this.$el.querySelector) return;
        var wrap = this.$el.querySelector('#tag-list-wrap');
        if (!wrap) return;
        var self = this;
        var invalidEl = null;
        function clearInvalid() {
          if (invalidEl && invalidEl.classList) invalidEl.classList.remove('drag-target-invalid');
          invalidEl = null;
        }
        this._drag = createTargetDrag(wrap, {
          itemSelector: '.tag-tree-node',
          handleSelector: ':scope > .tag-tree-row-main',
          filterSelector: '.tree-actions, button, a, .tree-toggle, .tag-clickable',
          zoneSelector: '.drop-zone',
          previewSelector: ':scope > .tag-tree-row-main',
          onStart: function() {
            self.dragging = true;
          },
          onHover: function(target, srcNode) {
            clearInvalid();
            if (target && target.type === 'item' && target.el) {
              var srcTag = self.nodeOf(srcNode);
              var targetTag = self.nodeOf(target.el);
              if (srcTag && targetTag && srcTag.cid !== targetTag.cid) {
                if (target.el.classList) target.el.classList.add('drag-target-invalid');
                invalidEl = target.el;
                self._scheduleExpand(0);
                return;
              }
              self._scheduleExpand(targetTag ? targetTag.id : 0);
              return;
            }
            self._scheduleExpand(0);
          },
          onEnd: function(srcNode, target, meta) {
            clearInvalid();
            self.onDragEnd(srcNode, target, meta);
          }
        });
      },

      onDragEnd: function(srcNode, target, meta) {
        this.dragging = false;
        if (this._expandTimer) { clearTimeout(this._expandTimer); this._expandTimer = null; }
        if (!srcNode) return;

        var srcTag = this.nodeOf(srcNode);
        if (!srcTag) return;

        var targetTag = (target && target.type === 'item' && target.el) ? this.nodeOf(target.el) : null;
        if (targetTag && srcTag.cid !== targetTag.cid) {
          showToast('不能跨分类移动标签', 'error');
          return;
        }

        var parentName = null;
        var parentID = 0;
        if (target && target.el) {
          if (target.type === 'zone') {
            if (target.el.id === 'drag-root-zone') parentName = '';
          } else if (target.type === 'item' && targetTag) {
            parentName = targetTag.name;
            parentID = targetTag.id;
          }
        }

        if (parentName === null) {
          if (!meta || !meta.destroyed) showToast('已取消移动', 'info');
          return;
        }
        this.doDragMove(srcTag.id, srcTag.name, parentName, parentID);
      },

      doDragMove: async function(tagID, tagName, parentName, parentID) {
        var self = this;
        await withBusy(this, 'dragMoving', async function() {
          var resp = await API.put('/api/tags/' + tagID, {
            tag_name: tagName,
            parent_tag_name: parentName
          });
          if (reportResult(resp, parentName
              ? '标签已移动到 «' + parentName + '» 下'
              : '标签已移动到顶级', '移动失败')) {
            if (!self.applyLocalMove(tagID, parentName, parentID)) await self.refresh(true);
          }
        });
      },

      applyLocalMove: function(tagID, parentName, parentID) {
        if (parentName == null) return false;
        var tree = this.tree;
        if (typeof Alpine !== 'undefined' && Alpine.raw) tree = Alpine.raw(tree);
        var raw = Array.isArray(tree) ? tree : [];
        var entry = findTreeEntry(raw, tagID, null);
        if (!entry) return false;
        var targetParent = null;
        var targetList = raw;
        if (parentName !== '') {
          if (!parentID) return false;
          var target = findTreeEntry(raw, parentID, null);
          if (!target) return false;
          if (target.node === entry.node) return false;
          if (findTreeEntry(entry.node.children || [], target.node.tag.id, null)) return false;
          targetParent = target.node;
        }
        if (entry.parent === targetParent) return true;
        if (targetParent) {
          if (!targetParent.children) targetParent.children = [];
          targetList = targetParent.children;
        }
        entry.list.splice(entry.index, 1);
        if (entry.parent && entry.list.length === 0) delete entry.parent.children;
        var parentPath = targetParent ? String(targetParent.tag.path || targetParent.tag.name) : '';
        setTreePaths(entry.node, parentPath ? parentPath + ' / ' + entry.node.tag.name : entry.node.tag.name);
        targetList.push(entry.node);
        targetList.sort(compareTreePath);
        this.tagIndex = this._flattenTree();
        if (!this._moveNodeDom(tagID, targetParent ? targetParent.tag.id : 0, entry.node, targetList)) return false;
        this.syncCollapsedDom();
        return true;
      },

      _moveNodeDom: function(tagID, parentID, movedNode, siblings) {
        if (typeof document === 'undefined') return false;
        var root = (this.$el && this.$el.querySelector) ? this.$el : document;
        var srcLi = root.querySelector('.tag-tree-node[data-tag-id="' + tagID + '"]');
        if (!srcLi || !srcLi.parentNode) return false;
        var oldList = srcLi.parentNode;
        var oldParentLi = (oldList.classList && oldList.classList.contains('tree-root')) ? null : oldList.parentNode;
        var targetListEl;
        var targetParentLi = null;
        if (parentID) {
          targetParentLi = root.querySelector('.tag-tree-node[data-tag-id="' + parentID + '"]');
          if (!targetParentLi) return false;
          var childUl = targetParentLi.querySelector(':scope > ul.tree-children');
          if (!childUl) {
            childUl = document.createElement('ul');
            childUl.className = 'tree-children';
            targetParentLi.appendChild(childUl);
            var spacer = targetParentLi.querySelector(':scope > .tag-tree-row-main .tree-toggle-spacer');
            if (spacer && spacer.parentNode) {
              spacer.parentNode.replaceChild(createToggleEl(parentID), spacer);
            }
          }
          targetListEl = childUl;
        } else {
          targetListEl = root.querySelector('#tag-list-wrap ul.tree-root');
          if (!targetListEl) return false;
        }
        var nextLi = null;
        var idx = siblings.indexOf(movedNode);
        if (idx >= 0 && idx + 1 < siblings.length) {
          var nextId = Number(siblings[idx + 1].tag.id);
          nextLi = targetListEl.querySelector(':scope > li.tag-tree-node[data-tag-id="' + nextId + '"]');
        }
        targetListEl.insertBefore(srcLi, nextLi || null);
        if (oldParentLi && oldList.children && oldList.children.length === 0) {
          if (oldList.parentNode === oldParentLi) oldParentLi.removeChild(oldList);
          var oldToggle = oldParentLi.querySelector(':scope > .tag-tree-row-main .tree-toggle');
          if (oldToggle && oldToggle.parentNode) {
            var oldSpacer = document.createElement('span');
            oldSpacer.className = 'tree-toggle-spacer';
            oldToggle.parentNode.replaceChild(oldSpacer, oldToggle);
          }
          var oldParentID = oldParentLi.getAttribute && oldParentLi.getAttribute('data-tag-id');
          if (oldParentID && this.collapsed && this.collapsed[oldParentID]) {
            delete this.collapsed[oldParentID];
            this.collapsed = Object.assign({}, this.collapsed);
          }
          if (oldParentLi.classList && oldParentLi.classList.remove) oldParentLi.classList.remove('collapsed');
        }
        return true;
      },

      /* ── CRUD ── */
      submitAddTag: async function() {
        // 分类是自绘 listbox，原生 required 不生效，故守卫与弹窗 save() 用同一文案
        if (!this.addCategoryID) {
          showToast('分类不能为空', 'error');
          return;
        }
        var self = this;
        await withBusy(this, 'tagAdding', async function() {
          var data = {
            category_id: self.addCategoryID,
            tag_name: self.addName,
            parent_tag_name: self.addParent
          };
          if (self.addDesc) data.description = self.addDesc;
          var resp = await API.post('/api/tags', data);
          if (reportResult(resp, '标签已添加', '添加失败')) {
            self.addParent = '';
            self.addParentReset++;
            self.addName = '';
            self.addDesc = '';
            self.refresh();
          }
        });
      },

      deleteTag: function(tagID, tagName) {
        var self = this;
        confirmDelete('确定删除标签 ' + tagName + '？', '/api/tags/' + tagID, {
          name: tagName, okMsg: '标签已删除', failMsg: '删除失败', onOk: function() { self.refresh(); }
        });
      },

      quickAddChild: function(parentName, categoryID) {
        var self = this;
        Modal.show({
          title: '添加子标签',
          fields: [
            { label: '父标签', name: 'parent', value: parentName, readonly: true },
            { label: '子标签名', name: 'tag_name', placeholder: '子标签名', required: true }
          ],
          saveLabel: '添加',
          onSave: async function(values) {
            var childName = values.tag_name.trim();
            var resp = await API.post('/api/tags', {
              category_id: categoryID,
              tag_name: childName,
              parent_tag_name: parentName
            });
            if (!reportResult(resp, '子标签已添加', '添加失败')) return false;
            self.refresh();
          }
        });
      },

      editTag: function(item) {
        var self = this;
        var tagsForAutocomplete = [];
        if (!item.cid) {
          tagsForAutocomplete = this.allTags();
        } else {
          var catID = parseInt(item.cid);
          tagsForAutocomplete = this.allTags().filter(function(t) { return t.cid === catID && t.id !== item.id; });
        }
        Modal.show({
          title: '编辑标签',
          fields: [
            { label: '标签名', name: 'tag_name', value: item.name, required: true },
            { label: '父标签（可选）', name: 'parent_tag_name', value: this.parentOf(item),
              placeholder: '搜索...', autocomplete: { tags: tagsForAutocomplete } },
            { label: '描述', name: 'description', value: item.desc || item.description || '' }
          ],
          size: 'lg',
          onSave: async function(values) {
            var newName = values.tag_name.trim();
            var resp = await API.put('/api/tags/' + item.id, {
              tag_name: newName,
              description: (values.description || '').trim(),
              parent_tag_name: (values.parent_tag_name || '').trim()
            });
            if (!reportResult(resp, '标签已更新', '更新失败')) return false;
            self.refresh();
          }
        });
      },

      /* ── Tag values ── */
      addTagValueModal: function(tagID, tagName) {
        var self = this;
        Modal.show({
          title: '添加预设值',
          fields: [
            { label: '标签', name: 'tag', value: tagName, readonly: true },
            { label: '新预设值', name: 'value', placeholder: '输入新值', required: true, requiredMsg: '值不能为空' }
          ],
          saveLabel: '添加',
          onSave: async function(values) {
            var val = values.value.trim();
            var resp = await API.post('/api/tags/values', { tag_id: tagID, value: val });
            if (!reportResult(resp, '预设值已添加', '添加失败')) return false;
            self.refresh();
          }
        });
      },

      removeTagValue: function(tagID, val) {
        var self = this;
        var params = 'tag_id=' + encodeURIComponent(tagID) + '&value=' + encodeURIComponent(val);
        confirmDelete('确定删除值 ' + val + '？', '/api/tags/values?' + params, {
          name: val, okMsg: '预设值已删除', failMsg: '删除失败', onOk: function() { self.refresh(); }
        });
      }
    };
  });
});
