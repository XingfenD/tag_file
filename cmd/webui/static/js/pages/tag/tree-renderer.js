/* TagFile 标签树渲染：按 ID 复用节点，只重建变更行并同步折叠类名。 */
function createTagTreeRenderer(options) {
  options = options || {};
  var rowDataOf = options.rowData || function(tag) {
    return { id: tag.id, name: tag.name, category: '', values: [] };
  };
  var entries = new Map();
  var collapsedIDs = new Set();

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

  function reconcile(list, nodes, collapsedMap, next) {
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
      var data = rowDataOf(t);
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
      if (rowChanged || branchChanged) setCollapsed(entry, hasChildren && !!collapsedMap[id]);
      var current = list.children[index];
      if (li !== current) list.insertBefore(li, current || null);
      if (hasChildren) reconcile(entry.childList, children, collapsedMap, next);
    });
  }

  function syncCollapsed(collapsedMap) {
    if (!collapsedMap) return;
    var next = new Set();
    Object.keys(collapsedMap).forEach(function(id) {
      if (!collapsedMap[id]) return;
      var entry = entries.get(Number(id));
      // 分类过滤会暂时隐藏节点，只有可见的叶子能确认折叠态失效。
      if (!entry) return;
      if (!entry.childList) {
        delete collapsedMap[id];
        return;
      }
      next.add(id);
      if (!collapsedIDs.has(id)) setCollapsed(entry, true);
    });
    collapsedIDs.forEach(function(id) {
      var entry = entries.get(Number(id));
      if (entry && !next.has(id)) setCollapsed(entry, false);
    });
    collapsedIDs = next;
  }

  return {
    render: function(container, tree, collapsedMap) {
      if (!container) return;
      var next = new Map();
      reconcile(container, tree || [], collapsedMap || {}, next);
      entries = next;
      syncCollapsed(collapsedMap);
    },
    syncCollapsed: syncCollapsed,
    tagByID: function(tagID) {
      var entry = entries.get(Number(tagID));
      return entry ? entry.tag : null;
    },
    destroy: function() {
      entries = new Map();
      collapsedIDs = new Set();
    }
  };
}
