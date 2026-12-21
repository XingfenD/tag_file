/* TagFile 共享工具：在 api.js 之后、stores.js 之前加载。 */

/* 输入法组合期间（含旧版 keyCode 229）的按键由 IME 消费，不触发表单或全局快捷键。 */
function isComposingEvent(e) {
  return !!(e && (e.isComposing || e.keyCode === 229));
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
  if (bytes === null || bytes === undefined || bytes === '') return '—';
  var n = Number(bytes);
  if (!isFinite(n) || n < 0) return '—';
  if (n === 0) return '0 B';
  var units = ['B', 'KB', 'MB', 'GB', 'TB'];
  var i = Math.floor(Math.log(n) / Math.log(1024));
  if (i >= units.length) i = units.length - 1;
  return (n / Math.pow(1024, i)).toFixed(i > 0 ? 1 : 0) + ' ' + units[i];
}

function domEl(tag, attrs, children) {
  var node = document.createElement(tag);
  if (attrs) {
    Object.keys(attrs).forEach(function(k) {
      var v = attrs[k];
      if (v === undefined || v === null || v === false) return;
      if (k === 'className') node.className = v;
      else if (k === 'text') node.textContent = String(v);
      else if (k === 'style' && typeof v === 'object') {
        Object.keys(v).forEach(function(sk) { node.style.setProperty(sk, v[sk]); });
      } else if (v === true) node.setAttribute(k, '');
      else node.setAttribute(k, String(v));
    });
  }
  if (children) {
    for (var i = 0; i < children.length; i++) {
      var c = children[i];
      if (c === undefined || c === null || c === false) continue;
      node.appendChild(typeof c === 'string' ? document.createTextNode(c) : c);
    }
  }
  return node;
}


/* 图标与扩展名表：外部只经下列入口查询，SVG 命名空间与扩展名表留在闭包内。 */
var createIconEl, setMediaExts, isAiMediaName, iconForMime, fileThumbKind, createFileThumbEl, iconForName;

(function() {

var SVG_NS = 'http://www.w3.org/2000/svg';

createIconEl = function(name, cls) {
  var svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('class', 'icon' + (cls ? ' ' + cls : ''));
  svg.setAttribute('aria-hidden', 'true');
  var use = document.createElementNS(SVG_NS, 'use');
  use.setAttribute('href', '#i-' + name);
  svg.appendChild(use);
  return svg;
};

/* AI 可识别扩展名单源在服务端（internal/service/ai/media.go），api.js 启动时
   拉 GET /api/ai/media/exts 后经 setMediaExts 填表。icon 表 = 该表 + 仅展示格式。 */
var AI_IMAGE_EXTS = [];
var AI_VIDEO_EXTS = [];
var DISPLAY_IMAGE_EXTS = ['gif','bmp','svg'];
var DISPLAY_VIDEO_EXTS = ['flv'];

setMediaExts = function(images, videos) {
  AI_IMAGE_EXTS = images;
  AI_VIDEO_EXTS = videos;
};

/* 批量识别勾选框的判定：只看服务端下发的可识别扩展名，不含仅展示格式。 */
isAiMediaName = function(name) {
  if (!name) return false;
  var dot = name.lastIndexOf('.');
  if (dot < 0) return false;
  var ext = name.slice(dot + 1).toLowerCase();
  return AI_IMAGE_EXTS.indexOf(ext) >= 0 || AI_VIDEO_EXTS.indexOf(ext) >= 0;
};

/* ── File Type Icons ── */
iconForMime = function(mimeType) {
  if (!mimeType) return 'file';
  if (mimeType.indexOf('video/') === 0) return 'video';
  if (mimeType.indexOf('image/') === 0) return 'image';
  if (mimeType.indexOf('audio/') === 0) return 'audio';
  if (mimeType.indexOf('zip') >= 0 || mimeType.indexOf('tar') >= 0 || mimeType.indexOf('rar') >= 0 || mimeType.indexOf('gzip') >= 0) return 'archive';
  return 'file';
};

fileThumbKind = function(mimeOrName) {
  var value = String(mimeOrName || '');
  return /^(image|video|audio|application|text|font|model)\//.test(value)
    ? iconForMime(value)
    : iconForName(value);
};

createFileThumbEl = function(id, mimeOrName, cls) {
  var kind = fileThumbKind(mimeOrName);
  var wrap = domEl('span', { className: 'file-thumb' + (cls ? ' ' + cls : '') }, [
    createIconEl(kind)
  ]);
  if (kind === 'image' && id) {
    var img = domEl('img', {
      className: 'file-thumb-img',
      loading: 'lazy',
      decoding: 'async',
      width: 22,
      height: 22,
      alt: '',
      src: '/api/files/thumb/' + id
    });
    img.addEventListener('error', function() { img.remove(); });
    wrap.appendChild(img);
  }
  return wrap;
};

iconForName = function(name) {
  if (!name) return 'file';
  var parts = name.split('.');
  var ext = parts.length > 1 ? parts[parts.length - 1].toLowerCase() : '';
  if (AI_IMAGE_EXTS.indexOf(ext) >= 0 || DISPLAY_IMAGE_EXTS.indexOf(ext) >= 0) return 'image';
  if (AI_VIDEO_EXTS.indexOf(ext) >= 0 || DISPLAY_VIDEO_EXTS.indexOf(ext) >= 0) return 'video';
  if (['mp3','wav','flac','ogg','aac','wma'].indexOf(ext) >= 0) return 'audio';
  if (['zip','tar','gz','rar','7z'].indexOf(ext) >= 0) return 'archive';
  return 'file';
};

})();

/* ── Path Encoding ── */
function encodePath(path) {
  return path.split('/').map(function(s) { return encodeURIComponent(s); }).join('/');
}

/* ── API 包络播报 ──
   respond 信封 ok/msg 两分支的全站单源：d.msg 优先、无则用调用点 fallback，
   返回 d.ok 布尔供调用方决定刷新。d 允许 undefined（非 2xx 也回 json），按失败播报。 */
function reportResult(d, okFallback, failFallback, okType) {
  if (d && d.ok) { showToast(d.msg || okFallback, okType || 'success'); return true; }
  showToast((d && d.msg) || failFallback, 'error');
  return false;
}

/* 只播失败：用于没有成功文案的后台刷新；服务端 msg 优先于兜底文案，
   返回是否失败供调用方决定是否保留旧值。 */
function reportFailure(d, fallback) {
  if (d && d.ok) return false;
  showToast((d && d.msg) || fallback || '请求失败', 'error');
  return true;
}

/* 导航徽章与首页可能同时刷新 /api/stats；共享在途请求，避免同一事件触发两次 GET。
   force 供扫描/导入完成后的显式刷新绕过旧的在途响应。 */
var fetchStats = (function() {
  var inflight = null;
  return function(force) {
    if (!force && inflight) return inflight;
    var request = API.get('/api/stats');
    inflight = request;
    var clear = function() {
      if (inflight === request) inflight = null;
    };
    request.then(clear, clear);
    return request;
  };
})();

/* 工作区目录候选：全页共享一次成功结果；失败不缓存，下次聚焦可重试。 */
var loadWorkspaceDirs = (function() {
  var cache = null;
  var inflight = null;
  return function() {
    if (cache !== null) return Promise.resolve({ ok: true, options: cache });
    if (inflight) return inflight;
    var req;
    try {
      req = Promise.resolve(API.get('/api/files/dirs'));
    } catch (e) {
      return Promise.resolve({ ok: false, msg: (e && e.message) || '目录列表加载失败' });
    }
    req = req.then(function(d) {
      if (inflight === req) inflight = null;
      if (!d || !d.ok) return d && typeof d === 'object' ? d : { ok: false, msg: '目录列表加载失败' };
      cache = Array.isArray(d.dirs) ? d.dirs : [];
      return { ok: true, options: cache };
    }, function(e) {
      if (inflight === req) inflight = null;
      return { ok: false, msg: (e && e.message) || '目录列表加载失败' };
    });
    inflight = req;
    return req;
  };
})();

async function withBusy(owner, key, fn) {
  if (!owner || owner[key]) return;
  owner[key] = true;
  try {
    return await fn.call(owner);
  } finally {
    owner[key] = false;
  }
}

function confirmDelete(msg, url, opts) {
  opts = opts || {};
  showConfirm(msg, function() {
    API.del(url).then(function(d) {
      if (reportResult(d, opts.okMsg || '', opts.failMsg || '', opts.okType || 'info') && opts.onOk) opts.onOk();
    });
  }, null, opts.confirm);
}

/* 扫描 / 导入表单共享状态：home 与 files 页共用 scanImport partial，成功后调用 afterChange 刷新各自数据源。 */
function createScanImportState(afterChange) {
  return {
    scanDir: '',
    scanning: false,
    importing: false,
    importPath: '',

    loadScanDirs: function() {
      return loadWorkspaceDirs();
    },

    submitScan: async function() {
      var self = this;
      await withBusy(this, 'scanning', async function() {
        var data = await API.post('/api/files/scan', { dir: self.scanDir });
        if (reportResult(data, '', '') && afterChange) await afterChange.call(self);
      });
    },

    onFilePicked: function(evt) {
      var f = evt.target.files[0];
      this.importPath = f ? f.name : '';
    },

    submitImport: async function(form) {
      if (!form) return;
      var self = this;
      await withBusy(this, 'importing', async function() {
        var data = await API.upload('/api/files/import', new FormData(form));
        if (reportResult(data, '', '') && afterChange) await afterChange.call(self);
      });
    }
  };
}

/* 行内编辑的 onSave 需要 throw 语义触发回滚，reportResult 只回布尔。 */
function reportResultOrThrow(d, okFallback, failFallback, okType) {
  if (!reportResult(d, okFallback, failFallback, okType)) {
    var err = new Error((d && d.msg) || failFallback);
    err.reported = true;
    throw err;
  }
}

/* 行内改名 / 行内新建共享状态机：成功才退出并清空草稿，失败保留编辑态与草稿。
   cfg：emptyID 为空态哨兵；canRename 挡不可改名行；rename/create 自行播报并返回结果；
   onRenamed/onCreated 以页面为 this 调用，负责成功后的本地收敛。 */
function createInlineRowEditor(cfg) {
  return {
    page: null,
    editing: cfg.emptyID,
    draft: '',
    adding: false,
    newName: '',
    saving: false,

    nameOf: function(item) { return item.name || ''; },

    startRename: function(item) {
      if (!item || this.saving || (cfg.canRename && !cfg.canRename(item))) return;
      this.adding = false;
      this.newName = '';
      this.editing = item.id;
      this.draft = this.nameOf(item);
    },
    cancelRename: function() {
      this.editing = cfg.emptyID;
      this.draft = '';
    },
    commitRename: async function(item) {
      if (!item || this.editing !== item.id || this.saving) return;
      var next = (this.draft || '').trim();
      if (!next || next === this.nameOf(item)) { this.cancelRename(); return; }
      await withBusy(this, 'saving', async function() {
        if (!await cfg.rename.call(this.page, item, next)) return;
        this.cancelRename();
        await cfg.onRenamed.call(this.page, item, next);
      });
    },

    startAdd: function() {
      if (this.saving) return;
      this.editing = cfg.emptyID;
      this.draft = '';
      this.adding = true;
      this.newName = '';
    },
    cancelAdd: function() {
      this.adding = false;
      this.newName = '';
    },
    commitAdd: async function() {
      if (!this.adding || this.saving) return;
      var next = (this.newName || '').trim();
      if (!next) { this.cancelAdd(); return; }
      await withBusy(this, 'saving', async function() {
        var id = await cfg.create.call(this.page, next);
        if (id === undefined || id === null) return;
        this.cancelAdd();
        await cfg.onCreated.call(this.page, id, next);
      });
    }
  };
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

function fileDetailHref(path, from) {
  var href = '/files/detail/' + encodePath(path);
  return from ? href + '?from=' + encodeURIComponent(from) : href;
}

function readStored(storage, key, fallback) {
  try {
    var raw = storage.getItem(key);
    return raw === null || raw === undefined ? fallback : raw;
  } catch (e) {
    return fallback;
  }
}

function writeStored(storage, key, value) {
  try { storage.setItem(key, value); } catch (e) {}
}

function removeStored(storage, key) {
  try { storage.removeItem(key); } catch (e) {}
}

function readStoredJSON(storage, key, fallback) {
  var raw = readStored(storage, key, null);
  if (raw === null) return fallback;
  try {
    var parsed = JSON.parse(raw);
    return parsed === null || parsed === undefined ? fallback : parsed;
  } catch (e) {
    return fallback;
  }
}

/* 请求序号守卫：next() 领新号，current() 取当前号，isCurrent() 判是否仍最新。 */
function createSeq() {
  var seq = 0;
  return {
    next: function() { seq += 1; return seq; },
    current: function() { return seq; },
    isCurrent: function(token) { return token === seq; },
    bump: function() { seq += 1; }
  };
}

function sessionStore() {
  try { return typeof window !== 'undefined' ? window.sessionStorage : sessionStorage; } catch (e) { return null; }
}

function readSession(key, fallback) {
  return readStored(sessionStore(), key, fallback);
}

function writeSession(key, value) {
  writeStored(sessionStore(), key, value);
}

function removeSession(key) {
  removeStored(sessionStore(), key);
}

/* 排序持久化键 schema 的读取侧单源，键拼接式与 core sortControls 组件共用。 */
function readSortState(prefix, defaults) {
  return {
    field: readSession(prefix + '_sort_field', '') || defaults.field,
    order: readSession(prefix + '_sort_order', '') || defaults.order
  };
}

/* 排序状态宿主 mixin：读初值并承接 sortControls 的 onChange 镜像。 */
function createSortState(prefix, defaults) {
  var st = readSortState(prefix, defaults);
  return {
    sortField: st.field,
    sortOrder: st.order,
    applySort: function(field, order) {
      this.sortField = field;
      this.sortOrder = order;
    }
  };
}
