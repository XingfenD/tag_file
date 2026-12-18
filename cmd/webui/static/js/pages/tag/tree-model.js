/* TagFile 标签树模型：查找、路径、展平、计数与本地移动；不触碰 DOM 与网络。 */
var TagTreeModel = (function() {
  var DEPTH_LIMIT = 20;

  function depthLimitOf(depthLimit) {
    var n = Number(depthLimit);
    return isFinite(n) && n >= 0 ? Math.floor(n) : DEPTH_LIMIT;
  }

  function walk(items, visit, parent) {
    (items || []).forEach(function(item) {
      visit(item, parent || null);
      if (item.children && item.children.length) walk(item.children, visit, item);
    });
  }

  function findEntry(list, tagID, parent) {
    var wanted = Number(tagID);
    for (var i = 0; i < (list || []).length; i++) {
      var node = list[i];
      if (Number(node.tag.id) === wanted) {
        return { list: list, index: i, node: node, parent: parent || null };
      }
      if (node.children && node.children.length) {
        var hit = findEntry(node.children, wanted, node);
        if (hit) return hit;
      }
    }
    return null;
  }

  function formatPath(names, depthLimit) {
    var limit = depthLimitOf(depthLimit) + 1;
    if (names.length > limit) {
      return '... / ' + names.slice(-limit).join(' / ');
    }
    return names.join(' / ');
  }

  function refreshPaths(tree, depthLimit) {
    function visit(items, ancestors) {
      (items || []).forEach(function(node) {
        var names = ancestors.concat([String(node.tag.name || '')]);
        node.tag.path = formatPath(names, depthLimit);
        visit(node.children, names);
      });
    }
    visit(tree, []);
  }

  function comparePath(a, b) {
    var pa = String(a.tag.path || a.tag.name || '');
    var pb = String(b.tag.path || b.tag.name || '');
    return pa < pb ? -1 : (pa > pb ? 1 : 0);
  }

  function flatten(tree, categoryNameOf) {
    var result = [];
    walk(tree, function(item) {
      result.push({
        name: item.tag.name,
        path: item.tag.path,
        cat: categoryNameOf ? categoryNameOf(item.tag.cid) : '',
        cid: item.tag.cid,
        id: item.tag.id
      });
    });
    return result;
  }

  function counts(tree) {
    var byCategory = {};
    var total = 0;
    walk(tree, function(item) {
      byCategory[item.tag.cid] = (byCategory[item.tag.cid] || 0) + 1;
      total++;
    });
    return { counts: byCategory, total: total };
  }

  function collectIDs(tree, flatItems) {
    var ids = [];
    var seen = {};
    walk(tree, function(item) {
      if (!seen[item.tag.id]) { seen[item.tag.id] = true; ids.push(item.tag.id); }
    });
    (flatItems || []).forEach(function(item) {
      if (!seen[item.id]) { seen[item.id] = true; ids.push(item.id); }
    });
    return ids;
  }

  function collapseIDs(tree) {
    var ids = {};
    walk(tree, function(item) {
      if (item.children && item.children.length > 0) ids[item.tag.id] = true;
    });
    return ids;
  }

  function applyMove(tree, tagID, parentID, depthLimit) {
    var entry = findEntry(tree, tagID, null);
    if (!entry) return false;
    var nextParentID = Number(parentID) || 0;
    var targetParent = null;
    if (nextParentID !== 0) {
      var target = findEntry(tree, nextParentID, null);
      if (!target || target.node === entry.node) return false;
      if (findEntry(entry.node.children || [], nextParentID, null)) return false;
      targetParent = target.node;
    }
    if (entry.parent === targetParent) return true;
    var targetList = tree;
    if (targetParent) {
      if (!targetParent.children) targetParent.children = [];
      targetList = targetParent.children;
    }
    entry.list.splice(entry.index, 1);
    if (entry.parent && entry.list.length === 0) delete entry.parent.children;
    entry.node.tag.parent_id = targetParent ? Number(targetParent.tag.id) : 0;
    targetList.push(entry.node);
    refreshPaths(tree, depthLimit);
    targetList.sort(comparePath);
    return true;
  }

  return {
    findEntry: findEntry,
    byID: function(tree, tagID) {
      var hit = findEntry(tree, tagID, null);
      return hit ? hit.node.tag : null;
    },
    formatPath: formatPath,
    refreshPaths: refreshPaths,
    comparePath: comparePath,
    flatten: flatten,
    counts: counts,
    collectIDs: collectIDs,
    collapseIDs: collapseIDs,
    applyMove: applyMove
  };
})();
