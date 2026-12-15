/* TagFile 共享工具：在 api.js 之后、stores.js 之前加载。 */

/* ── HTML / JS String Escaping ── */
function escHtml(s) {
  if (!s && s !== 0) return '';
  return String(s).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;').replace(/'/g,'&#39;');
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
   <svg class="icon"><use href="#i-name"/></svg>；尺寸挂在挂载点上（core/base.css）。 */
function iconHtml(name, cls) {
  return '<svg class="icon' + (cls ? ' ' + cls : '') + '" aria-hidden="true"><use href="#i-' + name + '"/></svg>';
}

/* AI 可识别扩展名单源在服务端（internal/service/ai/media.go），api.js 启动时
   拉 GET /api/ai/media/exts 后经 setMediaExts 填表。icon 表 = 该表 + 仅展示格式。 */
var AI_IMAGE_EXTS = [];
var AI_VIDEO_EXTS = [];
var DISPLAY_IMAGE_EXTS = ['gif','bmp','svg'];
var DISPLAY_VIDEO_EXTS = ['flv'];

function setMediaExts(images, videos) {
  AI_IMAGE_EXTS = images;
  AI_VIDEO_EXTS = videos;
}

/* ── File Type Icons ── */
function iconForMime(mimeType) {
  if (!mimeType) return 'file';
  if (mimeType.indexOf('video/') === 0) return 'video';
  if (mimeType.indexOf('image/') === 0) return 'image';
  if (mimeType.indexOf('audio/') === 0) return 'audio';
  if (mimeType.indexOf('zip') >= 0 || mimeType.indexOf('tar') >= 0 || mimeType.indexOf('rar') >= 0 || mimeType.indexOf('gzip') >= 0) return 'archive';
  return 'file';
}

/* id 为 0（未索引/无缩略图）时绝不发请求。 */
function fileThumbHtml(id, mimeOrName, cls) {
  var value = String(mimeOrName || '');
  var kind = /^(image|video|audio|application|text|font|model)\//.test(value)
    ? iconForMime(value)
    : iconForName(value);
  var wrap = 'file-thumb' + (cls ? ' ' + cls : '');
  if (kind === 'image' && id) {
    return '<span class="' + wrap + '">' +
      iconHtml('image') +
      '<img class="file-thumb-img" loading="lazy" decoding="async" width="22" height="22" alt="" src="/api/files/thumb/' + id + '"' +
      ' onerror="this.remove()">' +
      '</span>';
  }
  return '<span class="' + wrap + '">' + iconHtml(kind) + '</span>';
}

function iconForName(name) {
  if (!name) return 'file';
  var parts = name.split('.');
  var ext = parts.length > 1 ? parts[parts.length - 1].toLowerCase() : '';
  if (AI_IMAGE_EXTS.indexOf(ext) >= 0 || DISPLAY_IMAGE_EXTS.indexOf(ext) >= 0) return 'image';
  if (AI_VIDEO_EXTS.indexOf(ext) >= 0 || DISPLAY_VIDEO_EXTS.indexOf(ext) >= 0) return 'video';
  if (['mp3','wav','flac','ogg','aac','wma'].indexOf(ext) >= 0) return 'audio';
  if (['zip','tar','gz','rar','7z'].indexOf(ext) >= 0) return 'archive';
  return 'file';
}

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

async function withBusy(owner, key, fn) {
  if (!owner || owner[key]) return;
  owner[key] = true;
  try {
    return await fn.call(owner);
  } finally {
    owner[key] = false;
  }
}

/* ── 删除确认统一骨架 ──
   showConfirm+API.del+reportResult 的全站单源：参数永远在 URL query（API.del 无 body）；
   成功播报默认 'info'，失败不执行任何刷新；opts.name 是被删实体名，渲染成芯片。 */
function confirmDelete(msg, url, opts) {
  opts = opts || {};
  showConfirm(msg, function() {
    API.del(url).then(function(d) {
      if (reportResult(d, opts.okMsg || '', opts.failMsg || '', opts.okType || 'info') && opts.onOk) opts.onOk();
    });
  }, null, opts.name, opts.confirm);
}

/* 扫描 / 导入表单共享状态：home 与 files 页共用 scanImport partial，成功后调用 afterChange 刷新各自数据源。 */
function createScanImportState(afterChange) {
  return {
    scanDir: '',
    scanning: false,
    importing: false,
    importPath: '',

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

/* ── 行内改名 / 行内新建 共享状态机 ──
   聚焦由模板输入框的 x-init 完成（x-if 条件挂载即聚焦），不合成 DOM ID。
   提交成功才退出编辑态并清空草稿；失败（409 重名、校验错）保留编辑态与草稿。
   cfg：emptyID 表示「无行在编辑」的哨兵值；canRename(item) 挡不可改名的行；
   rename(item,next)/create(name) 自行播报并回布尔/新 ID；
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

/* HTML 拼接处调用方自行 escHtml（转义需求随站点不同），这里只保证前缀与编码单源。 */
function fileDetailHref(path, from) {
  var href = '/files/detail/' + encodePath(path);
  return from ? href + '?from=' + encodeURIComponent(from) : href;
}

/* 存储读写：隐私模式或被禁用时会抛 SecurityError，统一吞掉。 */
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

/* 排序持久化键 schema 的读取侧单源，键拼接式与 core sortControls 组件共用。 */
function readSortState(prefix, defaults) {
  return {
    field: sessionStorage.getItem(prefix + '_sort_field') || defaults.field,
    order: sessionStorage.getItem(prefix + '_sort_order') || defaults.order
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
