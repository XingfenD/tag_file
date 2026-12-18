/* TagFile — 标签管理页：状态、CRUD、树/平铺视图与拖拽。 */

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

  function setCollapsed(entry, collapsed) {
    entry.li.classList.toggle('collapsed', collapsed);
    if (entry.childList) entry.toggle.classList.toggle('collapsed', collapsed);
  }

  Alpine.data('tagPage', function() {
    var EXPAND_DELAY_MS = 500;
    // 跨父级移动也要复用节点，索引覆盖整个组件的树。
    var entries = new Map();
    var collapsedIDs = new Set();
    var countsSeq = createSeq();
    var indexSeq = createSeq();
    var valuesSeq = createSeq();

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
      /* 父标签按 id 提交；addParent 只是输入框文本，手打后 id 会被选择器清空。 */
      addParentId: 0,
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
        this.addParentId = 0;
        this.addParentReset++;
      },

      updateSideCounts: function(tree) {
        countsSeq.bump();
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
        var seq = countsSeq.next();
        var data = await API.get('/api/tags?view=tree');
        if (!countsSeq.isCurrent(seq)) return;
        if (!data || !data.ok) { reportFailure(data, '侧栏计数刷新失败'); return; }
        if (data.view === 'tree') this.updateSideCounts(data.tree || []);
      },

      get sidebarItems() {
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
          'add-child': function(el, e) { var n = self.nodeOf(el); if (!n) return; e.preventDefault(); self.quickAddChild(n.id, n.name, n.cid); },
          'delete': function(el, e) { var n = self.nodeOf(el); if (!n) return; e.preventDefault(); self.deleteTag(n.id, n.name); }
        };
        this.$el.addEventListener('click', function(e) {
          var el = e.target.closest('[data-action]');
          if (!el) return;
          var fn = actions[el.getAttribute('data-action')];
          if (fn) fn(el, e);
        });
        var pending = false;
        var indexDirty = false;
        function scheduleRender(updateIndex) {
          indexDirty = indexDirty || updateIndex;
          if (pending) return;
          pending = true;
          Promise.resolve().then(function() {
            pending = false;
            if (indexDirty && self.view === 'tree') self.tagIndex = self._flattenTree();
            indexDirty = false;
            self.renderTree();
          });
        }
        this.$watch('tree', () => scheduleRender(true));
        this.$watch('categories', () => {
          if (this.view === 'tree') scheduleRender(true);
        });
        this.$watch('collapsed', () => this.syncCollapsedDom());
        this.$watch('valuesMap', () => scheduleRender(false));
        this.initDrag();
        this.loadInitial();
      },

      destroy: function() {
        countsSeq.bump();
        indexSeq.bump();
        valuesSeq.bump();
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
        }, EXPAND_DELAY_MS);
      },

      toggleCollapse: function(tagID) {
        if (this.collapsed[tagID]) {
          delete this.collapsed[tagID];
        } else {
          this.collapsed[tagID] = true;
        }
        this.collapsed = Object.assign({}, this.collapsed);
      },

      tagByID: function(tagID) {
        var entry = entries.get(Number(tagID));
        if (entry) return entry.tag;
        var hit = findTreeEntry(this.tree, tagID, null);
        return hit ? hit.node.tag : null;
      },

      syncCollapsedDom: function() {
        var next = new Set();
        for (var id of Object.keys(this.collapsed)) {
          if (!this.collapsed[id]) continue;
          var entry = entries.get(Number(id));
          // 分类过滤会暂时隐藏节点，只有可见的叶子能确认折叠态失效。
          if (!entry) continue;
          if (!entry.childList) {
            delete this.collapsed[id];
            continue;
          }
          next.add(id);
          if (!collapsedIDs.has(id)) setCollapsed(entry, true);
        }
        collapsedIDs.forEach(function(id) {
          var entry = entries.get(Number(id));
          if (entry && !next.has(id)) setCollapsed(entry, false);
        });
        collapsedIDs = next;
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
          parent_id: Number(t.parent_id) || 0,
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
        if (!resp || !resp.ok) { reportFailure(resp, '分类加载失败'); return; }
        this.categories = resp.items || [];
      },

      /* ── Category sidebar: inline rename / add / delete ── */
      removeCategory: function(c) {
        if (!c || c.id === '') return;
        var self = this;
        confirmDelete('确定删除分类 «' + c.name + '»？', '/api/categories/' + c.id, {
          okMsg: '分类已删除', failMsg: '删除失败',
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
        var loader = this._loader || (this._loader = createListLoader(function(s) {
          var tree = s.view === 'tree';
          return {
            fetch: function() {
              var params = 'view=' + s.view;
              if (s.category) params += '&category_id=' + s.category;
              if (s.query) params += '&q=' + encodeURIComponent(s.query);
              if (s.view === 'flat') params += '&page=' + s.page;
              return API.get('/api/tags?' + params);
            },
            itemsKey: tree ? 'tree' : 'flatItems',
            dataKey: tree ? 'tree' : 'items',
            clamp: !tree,
            errKey: 'error',
            netErrMsg: '网络请求失败',
            after: function(p) { p._afterLoad(); }
          };
        }));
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
        var seq = indexSeq.next();
        var tags = await API.loadAllTagsSafe();
        if (!indexSeq.isCurrent(seq) || this.view !== 'flat') return;
        this.tagIndex = tags || [];
      },

      /* ── Tag values (batch) ── */
      loadValues: async function() {
        var seq = valuesSeq.next();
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
        if (!valuesSeq.isCurrent(seq)) return;
        if (!data || !data.ok) { reportFailure(data, '标签预设值加载失败'); this.valuesMap = {}; return; }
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
        var container = this.$refs.treeRoot;
        if (!container) return;
        var self = this;
        function rowData(t) {
          return {
            id: t.id, name: t.name, category: self.catName(t.cid),
            values: self.valuesOf(t.id).map(function(v) { return v.value; })
          };
        }

        function buildRow(t, toggle) {
          var valuesEl = domEl('span', { className: 'tag-tree-values' });
          t.values.forEach(function(value) {
            valuesEl.appendChild(domEl('span', {
              className: 'tag tag-clickable',
              'data-value': value,
              'data-action': 'remove-value',
              title: '点击删除'
            }, [
              value + ' ',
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

          return domEl('div', { className: 'row tag-tree-row-main' }, [
            toggle,
            domEl('span', { className: 'drag-handle', title: '拖拽排序' }, [createIconEl('grip')]),
            domEl('span', { className: 'tag-tree-icon' }, [createIconEl('tag')]),
            domEl('span', { className: 'tag-tree-name', text: t.name }),
            domEl('span', { className: 'text-muted tag-tree-cat', text: '(' + t.category + ')' }),
            domEl('span', { className: 'text-muted tag-tree-id', text: '#' + t.id }),
            valuesEl,
            domEl('span', { className: 'tree-actions' }, [
              domEl('a', { href: '#', 'data-action': 'edit', className: 'btn btn-default btn-xs glass', text: '编辑' }),
              domEl('a', { href: '#', 'data-action': 'add-child', className: 'btn btn-primary btn-xs', text: '+' }),
              domEl('button', { 'data-action': 'delete', className: 'btn btn-danger btn-xs', text: '删除' })
            ])
          ]);
        }

        var next = new Map();
        function reconcile(list, nodes) {
          var ids = new Set(nodes.map(function(n) { return Number(n.tag.id); }));
          // 移出的节点仍可从 entries 取回，避免为填补空位而移动其余兄弟。
          Array.from(list.children).forEach(function(li) {
            if (!ids.has(Number(li.getAttribute('data-tag-id')))) list.removeChild(li);
          });
          nodes.forEach(function(n, index) {
            var t = n.tag;
            var id = Number(t.id);
            var children = n.children || [];
            var hasChildren = children.length > 0;
            var data = rowData(t);
            var key = JSON.stringify(data);
            var entry = entries.get(id);
            if (!entry) {
              entry = { li: domEl('li', { className: 'tag-tree-node', 'data-tag-id': id }) };
            }
            next.set(id, entry);
            entry.tag = t;
            var li = entry.li;
            var rowChanged = entry.key !== key;
            var branchChanged = !!entry.childList !== hasChildren;
            if (rowChanged || branchChanged) {
              var toggle = hasChildren ? createToggleEl(id) : domEl('span', { className: 'tree-toggle-spacer' });
              if (!rowChanged) entry.row.replaceChild(toggle, entry.toggle);
              entry.toggle = toggle;
            }
            if (rowChanged) {
              var row = buildRow(data, entry.toggle);
              if (entry.row) li.replaceChild(row, entry.row);
              else li.appendChild(row);
              entry.row = row;
              entry.key = key;
            }
            if (branchChanged) {
              if (hasChildren) {
                entry.childList = domEl('ul', { className: 'tree-children' });
                li.appendChild(entry.childList);
              } else {
                li.removeChild(entry.childList);
                entry.childList = null;
              }
            }
            if (rowChanged || branchChanged) setCollapsed(entry, hasChildren && !!self.collapsed[id]);
            var current = list.children[index];
            if (li !== current) list.insertBefore(li, current || null);
            if (hasChildren) reconcile(entry.childList, children);
          });
        }
        reconcile(container, this.tree || []);
        entries = next;
        this.syncCollapsedDom();
      },

      /* ── Flat view helpers ── */
      parentNameOf: function(item) {
        var parentID = Number(item && item.parent_id) || 0;
        if (!parentID) return '';
        var hit = this.allTags().filter(function(t) { return t.id === parentID; })[0];
        return hit ? hit.name : '';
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
        if (typeof createTargetDrag !== 'function') return;
        var wrap = this.$refs.tagListWrap;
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
        var source = findTreeEntry(this.tree, srcTag.id, null);
        if (!source || Number(source.parent ? source.parent.tag.id : 0) === Number(parentID)) return;
        this.doDragMove(srcTag.id, parentName, parentID);
      },

      doDragMove: async function(tagID, parentName, parentID) {
        var self = this;
        await withBusy(this, 'dragMoving', async function() {
          var resp = await API.put('/api/tags/' + tagID, {
            parent_tag_id: parentID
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
        var entry = findTreeEntry(tree, tagID, null);
        if (!entry) return false;
        var targetParent = null;
        var targetList = tree;
        if (parentName !== '') {
          if (!parentID) return false;
          var target = findTreeEntry(tree, parentID, null);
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
        if (entry.parent && entry.list.length === 0) {
          delete entry.parent.children;
        }
        var parentPath = targetParent ? String(targetParent.tag.path || targetParent.tag.name) : '';
        setTreePaths(entry.node, parentPath ? parentPath + ' / ' + entry.node.tag.name : entry.node.tag.name);
        /* 编辑弹窗依赖节点的 parent_id 回填。 */
        entry.node.tag.parent_id = targetParent ? Number(targetParent.tag.id) : 0;
        targetList.push(entry.node);
        targetList.sort(compareTreePath);
        return true;
      },

      /* ── CRUD ── */
      submitAddTag: async function() {
        // 分类是自绘 listbox，原生 required 不生效，故守卫与弹窗 save() 用同一文案
        if (!this.addCategoryID) {
          showToast('分类不能为空', 'error');
          return;
        }
        var name = (this.addName || '').trim();
        if (!name) {
          showToast('标签名不能为空', 'error');
          return;
        }
        var parentID = Number(this.addParentId) || 0;
        if ((this.addParent || '').trim() !== '' && !parentID) {
          showToast('请从下拉列表中选择父标签，或清空以创建根标签', 'error');
          return;
        }
        var self = this;
        await withBusy(this, 'tagAdding', async function() {
          var data = {
            category_id: self.addCategoryID,
            tag_name: name,
            parent_tag_id: parentID
          };
          var desc = (self.addDesc || '').trim();
          if (desc) data.description = desc;
          var resp = await API.post('/api/tags', data);
          if (reportResult(resp, '标签已添加', '添加失败')) {
            self.addParent = '';
            self.addParentId = 0;
            self.addParentReset++;
            self.addName = '';
            self.addDesc = '';
            self.refresh();
          }
        });
      },

      deleteTag: function(tagID, tagName) {
        var self = this;
        confirmDelete('确定删除标签 «' + tagName + '»？', '/api/tags/' + tagID, {
          okMsg: '标签已删除', failMsg: '删除失败', onOk: function() { self.refresh(); }
        });
      },

      quickAddChild: function(parentID, parentName, categoryID) {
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
              parent_tag_id: parentID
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
            { label: '父标签（可选）', name: 'parent_tag_name', value: this.parentNameOf(item),
              placeholder: '搜索...', autocomplete: { tags: tagsForAutocomplete, idField: 'parent_tag_id' },
              pickedId: Number(item.parent_id) || 0 },
            { label: '描述', name: 'description', value: item.desc || item.description || '' }
          ],
          size: 'lg',
          onSave: async function(values) {
            var newName = values.tag_name.trim();
            var parentID = Number(values.parent_tag_id) || 0;
            if ((values.parent_tag_name || '').trim() !== '' && !parentID) {
              showToast('请从下拉列表中选择父标签，或清空以移到顶级', 'error');
              return false;
            }
            var originalParent = Number(item.parent_id) || 0;
            var originalDesc = String(item.desc || item.description || '').trim();
            var newDesc = (values.description || '').trim();
            var body = {};
            if (newName !== (item.name || '')) body.tag_name = newName;
            if (newDesc !== originalDesc) body.description = newDesc;
            if (parentID !== originalParent) body.parent_tag_id = parentID;
            if (Object.keys(body).length === 0) return true;
            var resp = await API.put('/api/tags/' + item.id, body);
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
        confirmDelete('确定删除值 «' + val + '»？', '/api/tags/values?' + params, {
          okMsg: '预设值已删除', failMsg: '删除失败', onOk: function() { self.refresh(); }
        });
      }
    };
  });
});
