/* ═══════════════════════════════════════════
   TagFile — Shared Utilities
   Loaded after api.js, before stores.js
   ═══════════════════════════════════════════ */

/* ── HTML / JS String Escaping ── */
function escHtml(s) {
  if (!s && s !== 0) return '';
  return String(s).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;').replace(/'/g,'&#39;');
}

/* 秒数 → m:ss / h:mm:ss；非数值（元数据未就绪）返回空串。 */
function formatDuration(totalSeconds) {
  var n = Number(totalSeconds);
  if (!isFinite(n) || n < 0) return '';
  n = Math.floor(n);
  var h = Math.floor(n / 3600);
  var m = Math.floor((n % 3600) / 60);
  var s = n % 60;
  var ss = (s < 10 ? '0' : '') + s;
  if (h > 0) return h + ':' + (m < 10 ? '0' : '') + m + ':' + ss;
  return m + ':' + ss;
}

/* 相邻路径：dir 序（DOM 顺序）里按 delta 走一步，两端回绕；当前路径不在
   列表里时从第一行开始，保证快捷键任何时候都有落点。 */
function adjacentPath(paths, current, delta) {
  if (!paths || paths.length === 0) return '';
  var i = paths.indexOf(current);
  if (i === -1) return paths[0];
  var next = i + delta;
  if (next < 0) next = paths.length - 1;
  if (next >= paths.length) next = 0;
  return paths[next];
}

function formatSize(bytes) {
  if (bytes === 0) return '0 B';
  var units = ['B', 'KB', 'MB', 'GB', 'TB'];
  var i = Math.floor(Math.log(bytes) / Math.log(1024));
  if (i >= units.length) i = units.length - 1;
  return (bytes / Math.pow(1024, i)).toFixed(i > 0 ? 1 : 0) + ' ' + units[i];
}

/* ── Icon System ──
   图标只有一份定义：templates/partials/icons.html 的 sprite（#i-<name>）。
   模板侧用 {{template "icon" ...}}，JS 侧拼 HTML 时用这个 helper，两边产出同一个
   <svg class="icon"><use href="#i-name"/></svg>；尺寸挂在挂载点上（icons.css）。 */
function iconHtml(name, cls) {
  return '<svg class="icon' + (cls ? ' ' + cls : '') + '" aria-hidden="true"><use href="#i-' + name + '"/></svg>';
}

/* AI media tables match internal/service/ai/media.go; icon tables extend them
   with display-only formats. */
var AI_IMAGE_EXTS = ['jpg','jpeg','png','webp'];
var AI_VIDEO_EXTS = ['mp4','mkv','mov','avi','webm','m4v'];
var MEDIA_IMAGE_EXTS = AI_IMAGE_EXTS.concat(['gif','bmp','svg']);
var MEDIA_VIDEO_EXTS = AI_VIDEO_EXTS.concat(['flv']);

/* ── File Type Icons ──
   返回图标名，渲染交给 iconHtml()；未知类型一律 file。 */
function iconForMime(mimeType) {
  if (!mimeType) return 'file';
  if (mimeType.indexOf('video/') === 0) return 'video';
  if (mimeType.indexOf('image/') === 0) return 'image';
  if (mimeType.indexOf('audio/') === 0) return 'audio';
  if (mimeType.indexOf('zip') >= 0 || mimeType.indexOf('tar') >= 0 || mimeType.indexOf('rar') >= 0 || mimeType.indexOf('gzip') >= 0) return 'archive';
  return 'file';
}

/* 媒体缩略图原语：图片文件给懒加载的 raw 预览，其余类型回退到类型图标。
   名称与 MIME 都可传：带顶层 type/ 前缀的按 MIME 判，否则按扩展名判。
   id 为 0（未索引/无 raw）时绝不发请求。 */
function fileThumbHtml(id, mimeOrName, cls) {
  var value = String(mimeOrName || '');
  var kind = /^(image|video|audio|application|text|font|model)\//.test(value)
    ? iconForMime(value)
    : iconForName(value);
  var wrap = 'file-thumb' + (cls ? ' ' + cls : '');
  if (kind === 'image' && id) {
    return '<span class="' + wrap + '">' +
      iconHtml('image') +
      '<img class="file-thumb-img" loading="lazy" alt="" src="/api/files/raw/' + id + '"' +
      ' onerror="this.remove()">' +
      '</span>';
  }
  return '<span class="' + wrap + '">' + iconHtml(kind) + '</span>';
}

function iconForName(name) {
  if (!name) return 'file';
  var parts = name.split('.');
  var ext = parts.length > 1 ? parts[parts.length - 1].toLowerCase() : '';
  if (MEDIA_IMAGE_EXTS.indexOf(ext) >= 0) return 'image';
  if (MEDIA_VIDEO_EXTS.indexOf(ext) >= 0) return 'video';
  if (['mp3','wav','flac','ogg','aac','wma'].indexOf(ext) >= 0) return 'audio';
  if (['zip','tar','gz','rar','7z'].indexOf(ext) >= 0) return 'archive';
  return 'file';
}

/* ── Path Encoding ── */
function encodePath(path) {
  return path.split('/').map(function(s) { return encodeURIComponent(s); }).join('/');
}

/* ── 状态徽章（跨页共享的唯一一份映射） ──
   任务状态与文件 AI 状态共用同一 badgeClass + label：配色唯一来源是 tags.css 的
   badge-ai-*，每个状态只写一次，详情页/侧栏/待审队列同时生效。queued/done 属于
   任务维度，AI 维度只认后四个；文件树另用紧凑圆点，不读这里的 badgeClass。
   状态缺失（ai_status 是 omitempty，即从未识别过）或表里没有的值一律返回 null/''，
   调用方据此「不渲染徽章」——不发明第五种状态。 */
var STATUS_META = {
  queued:   { label: '排队中',   badgeClass: 'badge-ai-pending' },
  running:  { label: '识别中',   badgeClass: 'badge-ai-running' },
  done:     { label: '已完成',   badgeClass: 'badge-done' },
  failed:   { label: '识别失败', badgeClass: 'badge-ai-failed' },
  pending:  { label: '待审',     badgeClass: 'badge-ai-pending' },
  approved: { label: 'AI 通过',  badgeClass: 'badge-ai-approved' }
};

var AI_STATUS_KEYS = { running: true, pending: true, approved: true, failed: true };

function statusMeta(status) {
  if (!status) return null;
  // hasOwnProperty：'constructor'/'toString' 之类的键不能顺带命中原型上的东西。
  return Object.prototype.hasOwnProperty.call(STATUS_META, status) ? STATUS_META[status] : null;
}

function aiStatusMeta(status) {
  return AI_STATUS_KEYS[status] ? statusMeta(status) : null;
}

function aiBadgeClass(status) {
  var m = aiStatusMeta(status);
  return m ? m.badgeClass : '';
}

function aiBadgeText(status) {
  var m = aiStatusMeta(status);
  return m ? m.label : '';
}

/* ── 批量识别跳过播报 ──
   文件树的「批量识别」与待审队列的「发起识别」拿到同一形状的 skipped
   （[{path, reason}]），播报文案逐字相同——这份汇总住在 core，两处页面
   共用这一份。原因按首次出现顺序聚合。 */
function skipSummary(skipped) {
  var counts = {}, order = [];
  skipped.forEach(function(s) {
    var reason = s.reason || '未知原因';
    if (!(reason in counts)) { counts[reason] = 0; order.push(reason); }
    counts[reason]++;
  });
  return '跳过 ' + skipped.length + ' 个: ' +
    order.map(function(r) { return r + ' ×' + counts[r]; }).join(', ');
}

/* ── API 包络播报 ──
   respond 信封的 ok/msg 两分支 + fallback 文案是全站最高频的样板：d.msg 优先、
   无则用调用点的 fallback，成功 okType 默认 success（删除类传 'info'）。
   返回 d.ok 布尔，调用方决定刷新或（弹窗 onSave 里）return false。
   d 允许 undefined：与 API.post「非 2xx 也回 json」的现实对齐，空对象按失败播报。 */
function reportResult(d, okFallback, failFallback, okType) {
  if (d && d.ok) { showToast(d.msg || okFallback, okType || 'success'); return true; }
  showToast((d && d.msg) || failFallback, 'error');
  return false;
}

/* ── 删除确认统一骨架 ──
   showConfirm+API.del+reportResult 的全站单源：参数永远在 URL query
   （Go 只解析 POST/PUT/PATCH body，API.del 无 body）；成功播报默认 'info'
   （删除类语义归一）；reject 走 API.onError，失败不执行任何刷新。
   opts.name 是被删实体名，模态把它渲染成芯片。 */
function confirmDelete(msg, url, opts) {
  opts = opts || {};
  showConfirm(msg, function() {
    API.del(url).then(function(d) {
      if (reportResult(d, opts.okMsg || '', opts.failMsg || '', opts.okType || 'info') && opts.onOk) opts.onOk();
    }).catch(API.onError);
  }, null, opts.name, opts.confirm);
}

/* 行内编辑的 onSave 需要 throw 语义触发回滚，reportResult 只回布尔。 */
function reportResultOrThrow(d, okFallback, failFallback, okType) {
  if (!reportResult(d, okFallback, failFallback, okType)) throw new Error((d && d.msg) || failFallback);
}

async function submitAiReview(ids, kind, opts) {
  opts = opts || {};
  var list = (ids || []).filter(function(id) { return id !== undefined && id !== null; });
  if (!list.length) return false;
  var approve = kind === 'approve';
  var params = new URLSearchParams();
  list.forEach(function(id) { params.append('ids', id); });
  var d = await API.post('/api/ai/suggestions/' + (approve ? 'approve' : 'reject'), params);
  var count = approve ? (d && d.approved) : (d && d.rejected);
  if (!count) count = list.length;
  var okFallback = opts.okFallback || (approve ? '已通过 ' + count + ' 条建议' : '已拒绝 ' + count + ' 条建议');
  var failFallback = opts.failFallback || (opts.batch
    ? (approve ? '批量通过失败' : '批量拒绝失败')
    : (approve ? '通过失败' : '拒绝失败'));
  if (!reportResult(d, okFallback, failFallback)) return false;
  reportAiFailures(d.failures || []);
  return true;
}

/* AI 建议失败播报：approve/reject 信封里的 failures（[{id, msg}]）在待审队列
   与详情页共用；最多逐条播 3 条，其余汇总成一条，避免刷屏。 */
function reportAiFailures(failures) {
  var shown = Math.min(failures.length, 3);
  for (var i = 0; i < shown; i++) {
    showToast('建议 #' + failures[i].id + ' 未处理: ' + (failures[i].msg || '未知原因'), 'error');
  }
  if (failures.length > shown) showToast('另有 ' + (failures.length - shown) + ' 条未处理', 'error');
}

/* ── 建议编辑弹窗（待审队列与详情页共用）──
   标签名带自动补全：选中已有标签就是把建议合并到该标签，因为 Approve
   会按名复用已有标签而不是新建。保存成功后回调 onSaved。 */
function openSuggestionEditModal(item, allTags, onSaved) {
  Modal.show({
    title: '编辑建议 #' + item.suggestion_id,
    size: 'lg',
    fields: [
      { label: '分类', name: 'category_name', value: item.final_category_name,
        placeholder: '已有分类名', help: '必须是已有分类：通过时不会自动新建分类。' },
      { label: '标签名', name: 'tag_name', value: item.final_tag_name, required: true,
        placeholder: '输入以搜索已有标签...', autocomplete: { tags: allTags || [] },
        help: '输入新名称将在通过时新建；选择已有标签则直接复用。' },
      { label: '值', name: 'tag_value', value: item.final_value, placeholder: '可选' }
    ],
    onSave: async function(values) {
      var tagName = (values.tag_name || '').trim();
      var d = await API.put('/api/ai/suggestions/' + item.suggestion_id, {
        category_name: (values.category_name || '').trim(),
        tag_name: tagName,
        tag_value: (values.tag_value || '').trim()
      });
      if (!reportResult(d, '建议已更新', '更新失败')) return false;
      if (onSaved) onSaved(d);
    }
  });
}

/* ── 路径/存储/排序键工具 ── */
/* decodePath 是 encodePath 的逆：encodeURIComponent 会把 # , ? 等保留字符写成
   %23 %2C %3F，decodeURI 解不动它们，必须用 decodeURIComponent。 */
function decodePath(raw) {
  try { return decodeURIComponent(raw); } catch (e) { return raw; }
}

function pathFromLocation(prefix) {
  return decodePath(window.location.pathname.substring(prefix.length));
}

/* HTML 拼接处调用方自行 escHtml（转义需求随站点不同），这里只保证前缀与编码单源。 */
function fileDetailHref(path) {
  return '/files/detail/' + encodePath(path);
}

function readStoredJSON(storage, key, fallback) {
  try {
    var raw = JSON.parse(storage.getItem(key));
    return raw === null || raw === undefined ? fallback : raw;
  } catch (e) {
    return fallback;
  }
}

/* 排序持久化键 schema 的读取侧单源，键拼接式与 core sortControls 组件共用。 */
function readSortState(prefix, defaults) {
  return {
    field: sessionStorage.getItem(prefix + '_sort_field') || defaults.field,
    order: sessionStorage.getItem(prefix + '_sort_order') || defaults.order
  };
}

/* ── 事件委托单源（data-action 方言）──
   root 上监听 evtName，命中 [data-action] 且表里有对应 handler 才调用。
   只覆盖单 data-action 场景；复合选择器与 once-bound 特例保持各页自写。 */
function delegate(root, evtName, handlers) {
  root.addEventListener(evtName, function(e) {
    var el = e.target.closest('[data-action]');
    if (!el) return;
    var fn = handlers[el.getAttribute('data-action')];
    if (fn) fn(el, e);
  });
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

/* 文件树快捷过滤：all / unindexed / indexed / ai（有 AI 状态的已索引文件）。 */
function treeNodeMatches(n, filter) {
  if (!n) return false;
  if (filter === 'unindexed') return !n.indexed;
  if (filter === 'indexed') return !!n.indexed;
  if (filter === 'ai') return !!n.indexed && !!n.ai_status;
  return true;
}

/* 搜索页状态 ↔ URL 片段：JSON + encodeURIComponent，刷新/分享都能还原。 */
function encodeSearchState(state) {
  return encodeURIComponent(JSON.stringify(state));
}

function decodeSearchState(token) {
  if (!token) return null;
  try {
    var state = JSON.parse(decodeURIComponent(token));
    return state && state.query ? state : null;
  } catch (e) {
    return null;
  }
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
    return ids.length > 0 && this[key].length === ids.length;
  };
  bag.prune = function(aliveIds) {
    var alive = {};
    aliveIds.forEach(function(id) { alive[id] = true; });
    this[key] = this[key].filter(function(id) { return alive[id]; });
  };
  return bag;
}

/* ── 分页加载单源 ── */
/* 页码序列：短页数全列；长页数保留首尾与当前页邻域，断档用 {ellipsis} 占位。
   返回项的 key 供 Alpine x-for 使用，同一页不会重复。 */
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

/* 越界判据：page>1 且服务端算出的总页数非零且小于当前页。回退值即最后一页。 */
function clampToLastPage(pagination, page) {
  var pages = (pagination && pagination.total_pages) || 0;
  return page > 1 && pages > 0 && page > pages ? pages : null;
}

/* 分页加载器的 spec：{url|fetch, pageKey, itemsKey(状态键), dataKey(信封键,缺省 items),
   pagKey, loadingKey, errMsg, warnMsg, after, clamp, stampKey, stampOf, errKey, netErrMsg}。
   silent 轮询不翻 loading、不弹 toast、reject 只 console.warn；越界时退到最后一页重取
   （items 与 pagination 必须同源）。errKey 把失败写进页面状态键（错误横幅页用），
   替代 toast/onError。stampKey+stampOf(items, pagination) 是推送刷新的指纹去重：指纹
   （须覆盖渲染用到的全部字段与分页位置）没变就跳过赋值与 after——相同字符串重复赋给
   x-html 也会重建 DOM，重复的推送/静默刷新落到空闲页面上必须一个节点都不动。 */
async function loadPaged(self, spec, silent) {
  var pageKey = spec.pageKey || 'page';
  var itemsKey = spec.itemsKey || 'items';
  var dataKey = spec.dataKey || 'items';
  var pagKey = spec.pagKey || 'pagination';
  var loadingKey = spec.loadingKey || 'loading';
  var errMsg = spec.errMsg || '加载失败';
  var fetch = spec.fetch || function(s) { return API.get(spec.url + '?page=' + s[pageKey]); };
  /* 同一列表可能有并发请求（翻页、过滤、SSE 静默刷新）。序号挂在 spec 上，
     只有最后一次发起的请求能写状态；先到但已过期的响应直接丢弃。 */
  var seq = (spec._seq || 0) + 1;
  spec._seq = seq;
  function stale() { return spec._seq !== seq; }
  if (!silent) self[loadingKey] = true;
  try {
    var d = await fetch(self);
    if (stale()) return;
    if (!d.ok) {
      if (spec.errKey) self[spec.errKey] = d.msg || errMsg;
      else if (!silent) showToast(d.msg || errMsg, 'error');
      return;
    }
    if (spec.errKey) self[spec.errKey] = '';
    if (spec.clamp !== false) {
      var last = clampToLastPage(d.pagination, self[pageKey]);
      if (last) {
        // pagination.page 是夹回来的值，items 却是按越界 offset 取的：
        // 以 JS 状态为准，退到最后一页重取，别让翻页停在空白页上。
        self[pageKey] = last;
        return await loadPaged(self, spec, silent);
      }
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
    if (spec.after) spec.after(self);
  } catch (err) {
    if (stale()) return;
    if (spec.errKey) {
      self[spec.errKey] = spec.netErrMsg || errMsg;
      console.error(err);
      return;
    }
    if (silent) { console.warn(spec.warnMsg || '[paged] 静默加载失败，下一次继续:', err); return; }
    API.onError(err);
  } finally {
    /* 最新一次请求（无论静默与否）落地就结束加载态：静默刷新可能已经抢在
       可见加载前头，两者都拒绝清除会让「加载中」永久停留。 */
    if (!stale()) self[loadingKey] = false;
  }
}

/* 标准分页页状态（searchForm/pager partial 方言：queryInput/doSearch/goToPage/pagination）。
   页面用 Object.assign(pagedList({...}), {页面私有}) 组合。 */
function pagedList(cfg) {
  var spec = {
    fetch: function(s) { return API.get(cfg.url(s)); },
    errMsg: cfg.errMsg || '加载失败',
    after: cfg.after,
  };
  return {
    q: '',
    queryInput: '',
    page: 1,
    items: [],
    pagination: {},
    loading: true,
    refresh: async function(silent) { return loadPaged(this, spec, silent); },
    doSearch: function() {
      this.q = (this.queryInput || '').trim();
      this.page = 1;
      this.refresh();
    },
    clearSearch: function() {
      this.q = '';
      this.queryInput = '';
      this.page = 1;
      this.refresh();
    },
    goToPage: function(page) {
      this.page = page;
      this.refresh();
    },
  };
}
