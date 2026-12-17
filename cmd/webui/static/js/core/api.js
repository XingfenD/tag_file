/* TagFile — API helper（所有页面共用）。base.html 先于 stores.js 加载；
   onError 运行时才引用 showToast，页面脚本在 alpine:init 后才调用 API。 */
var API = {
    /* 解析 JSON 信封；遇到非 JSON 的网关/服务端错误响应时降级为标准失败信封，
       避免调用方在 r.json() 上直接抛 SyntaxError。 */
    async _json(r) {
        try {
            return await r.json();
        } catch (e) {
            return { ok: false, msg: 'HTTP ' + r.status };
        }
    },

    /* 动词契约：永不 reject，成败只看 ok 与 net。只有 fetch 自身 reject（断网、
       中止）回 net:true；收到响应就一律解析信封，非 2xx 也保留服务端 msg。
       播报策略留给调用点（toast / errKey / 静默）。 */
    _netEnvelope(e) {
        return { ok: false, net: true, msg: (e && e.message) || '请求失败', err: e };
    },

    /* loadAllTags 的传输失败哨兵，与「空标签表」区分开。 */
    NET: [],

    /* ── 动词：POST/PUT 走 x-www-form-urlencoded；嵌套载荷用 postJSON；DELETE 无 body、参数在 URL ── */
    async get(url) {
        var r;
        try { r = await fetch(url); } catch (e) { return API._netEnvelope(e); }
        return API._json(r);
    },
    async post(url, data) {
        var r;
        try { r = await fetch(url, {method:'POST', headers:{'Content-Type':'application/x-www-form-urlencoded'}, body: new URLSearchParams(data)}); } catch (e) { return API._netEnvelope(e); }
        return API._json(r);
    },
    async put(url, data) {
        var r;
        try { r = await fetch(url, {method:'PUT', headers:{'Content-Type':'application/x-www-form-urlencoded'}, body: new URLSearchParams(data)}); } catch (e) { return API._netEnvelope(e); }
        return API._json(r);
    },
    async postJSON(url, data) {
        var r;
        try { r = await fetch(url, {method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(data)}); } catch (e) { return API._netEnvelope(e); }
        return API._json(r);
    },
    async del(url) {
        var r;
        try { r = await fetch(url, {method:'DELETE'}); } catch (e) { return API._netEnvelope(e); }
        return API._json(r);
    },

    async upload(url, formData) {
        var r;
        try { r = await fetch(url, {method:'POST', body: formData}); } catch (e) { return API._netEnvelope(e); }
        return API._json(r);
    },

    /* ── 全量标签（扁平）的标准映射：all=1 单请求取回，不走分页循环 ── */
    async loadAllTags() {
        var data = await API.get('/api/tags?view=flat&all=1');
        if (data.net) return API.NET;
        var items = (data && data.items) || [];
        var all = [];
        for (var i = 0; i < items.length; i++) {
            var item = items[i];
            all.push({name: item.name, path: item.path, cat: item.category || '', cid: item.cid, id: item.id});
        }
        return all;
    },

    /* 拉全量标签的优雅降级版：失败回空数组——页面只是没有补全候选，不该中断加载。 */
    async loadAllTagsSafe() {
        var all = await API.loadAllTags();
        return all === API.NET ? [] : all;
    },

    async fileDetail(path, opts) {
        opts = opts || {};
        var qs = [];
        /* group_id=0 表示“由服务端选默认组”，发出去会被当作非法 ID 拒绝，
           所以只有真实组 ID 才上线。 */
        var gid = Number(opts.groupId);
        if (gid > 0) qs.push('group_id=' + gid);
        if (opts.page) qs.push('page=' + opts.page);
        var url = '/api/files/detail/' + encodePath(path);
        return API.get(url + (qs.length ? '?' + qs.join('&') : ''));
    },

    /* ── AI 入队失败分支单源 ──
       API.post 对非 2xx 不抛（400 也照样解析信封），成败只能看 ok：
       失败统一播报并回 null；成功侧语义（queued===0→info、乐观更新、刷新）留在各页。 */
    async enqueueAi(params) {
        var d = await API.post('/api/ai/tasks', params);
        if (!d || !d.ok) { showToast((d && d.msg) || '发起识别失败', 'error'); return null; }
        return d;
    },

    /* ── 共享错误出口 ── */
    onError: function(err) {
        console.error('API error:', err);
        if (typeof showToast === 'function') showToast('请求失败', 'error');
    }
};

/* 识别扩展清单单源在服务端 media.go：首次读取 mediaExtsReady 时拉取一次填入
   utils.js 的表。tree.js 等清单就位再渲染勾选列；拉取失败退化为仅展示格式的
   图标分类。 */
Object.defineProperty(API, 'mediaExtsReady', {
    get: function() {
        if (!this._mediaExtsPromise) {
            this._mediaExtsPromise = API.get('/api/ai/media/exts')
                .then(function (d) { if (d && d.ok) setMediaExts(d.image || [], d.video || []); });
        }
        return this._mediaExtsPromise;
    }
});
