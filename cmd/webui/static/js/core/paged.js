/* TagFile 分页/多选机制单源：页码条、越界对齐、可见区选区与列表加载器
   工厂。在 utils.js 之后加载。 */

/* ── 分页加载单源 ── */
/* 返回项的 key 供 Alpine x-for 使用，同一页不会重复。 */
function pagerPages(page, totalPages) {
  var total = Math.max(0, Number(totalPages) || 0);
  var current = Math.min(Math.max(1, Number(page) || 1), total || 1);
  if (total === 0) return [];
  var items = [];
  var add = function(p) {
    for (var i = 0; i < items.length; i++) {
      if (items[i].page === p) return;
    }
    items.push({ page: p, key: 'p' + p });
  };
  if (total <= 7) {
    for (var p = 1; p <= total; p++) add(p);
    return items;
  }
  add(1);
  var start = Math.max(2, current - 1);
  var end = Math.min(total - 1, current + 1);
  if (start > 2) items.push({ ellipsis: true, key: 'gap-left' });
  for (var n = start; n <= end; n++) add(n);
  if (end < total - 1) items.push({ ellipsis: true, key: 'gap-right' });
  add(total);
  return items;
}

function clampToLastPage(pagination, page) {
  var pages = (pagination && pagination.total_pages) || 0;
  return page > 1 && pages > 0 && page > pages ? pages : null;
}

async function pagedLoad(self, spec, silent, seqGuard) {
  var pageKey = spec.pageKey || 'page';
  var itemsKey = spec.itemsKey || 'items';
  var dataKey = spec.dataKey || 'items';
  var pagKey = spec.pagKey || 'pagination';
  var loadingKey = spec.loadingKey || 'loading';
  var errMsg = spec.errMsg || '加载失败';
  var fetch = spec.fetch || function(s) { return API.get(spec.url + '?page=' + s[pageKey]); };

  var seq = seqGuard.next();
  function stale() { return !seqGuard.isCurrent(seq); }
  if (!silent) self[loadingKey] = true;
  try {
    var d = await fetch(self);
    if (stale()) return;
    if (!d.ok) {
      if (spec.errKey) self[spec.errKey] = (d.net && spec.netErrMsg) ? spec.netErrMsg : (d.msg || errMsg);
      else if (!silent) showToast(d.msg || errMsg, 'error');
      return;
    }
    if (spec.errKey) self[spec.errKey] = '';
    if (spec.clamp !== false) {
      var last = clampToLastPage(d.pagination, self[pageKey]);
      if (last) self[pageKey] = last;
    }
    var items = d[dataKey] || [];
    var pagination = d.pagination || {};
    if (spec.stampKey && spec.stampOf) {
      var stamp = spec.stampOf(items, pagination);
      if (self[spec.stampKey] === stamp) return;
      self[spec.stampKey] = stamp;
    }
    self[itemsKey] = items;
    self[pagKey] = pagination;
    if (spec.after) spec.after(self, d);
  } finally {
    /* 最新一次请求（无论静默与否）落地就结束加载态：静默刷新可能已经抢在
       可见加载前头，两者都拒绝清除会让「加载中」永久停留。 */
    if (!stale()) self[loadingKey] = false;
  }
}

function createListLoader(spec) {
  var seqGuard = createSeq();
  return {
    load: function(self, silent) {
      /* spec 允许传函数：每次 load 按当前状态解析出本次的 spec。pagedLoad 在
         await 之后仍读 spec，共享一份可变 spec 会让在途请求按新状态收尾。 */
      var resolved = typeof spec === 'function' ? spec(self) : spec;
      return pagedLoad(self, resolved, silent, seqGuard);
    }
  };
}

/* 可见 id 序列里 from..to 的闭区间（方向无关）；任一端不在列表时退化为
   单点，两端都缺则为空——Shift 连选只按当前页的可见顺序解释。 */
function rangeIds(ids, from, to) {
  var a = ids.indexOf(from);
  var b = ids.indexOf(to);
  if (a === -1) a = b;
  if (b === -1) b = a;
  if (a === -1) return [];
  if (a > b) { var t = a; a = b; b = t; }
  return ids.slice(a, b + 1);
}

function createSelection(key) {
  var bag = {};
  bag[key] = [];
  bag.toggle = function(id, checked) {
    var rest = this[key].filter(function(s) { return s !== id; });
    this[key] = checked ? rest.concat([id]) : rest;
  };
  bag.toggleRange = function(ids, from, to, checked) {
    var range = rangeIds(ids, from, to);
    var rest = this[key].filter(function(s) { return range.indexOf(s) === -1; });
    this[key] = checked ? rest.concat(range) : rest;
  };
  bag.toggleAll = function(ids, checked) {
    this[key] = checked ? ids.slice() : [];
  };
  bag.allSelected = function(ids) {
    if (!ids || ids.length === 0 || this[key].length !== ids.length) return false;
    var selected = {};
    this[key].forEach(function(id) { selected[id] = true; });
    for (var i = 0; i < ids.length; i++) if (!selected[ids[i]]) return false;
    return true;
  };
  bag.someSelected = function(ids) {
    if (!ids || ids.length === 0 || this[key].length === 0) return false;
    var pool = {};
    ids.forEach(function(id) { pool[id] = true; });
    var hits = 0;
    this[key].forEach(function(id) { if (pool[id]) hits++; });
    return hits > 0 && hits < ids.length;
  };
  bag.prune = function(aliveIds) {
    var alive = {};
    aliveIds.forEach(function(id) { alive[id] = true; });
    this[key] = this[key].filter(function(id) { return alive[id]; });
  };
  return bag;
}
