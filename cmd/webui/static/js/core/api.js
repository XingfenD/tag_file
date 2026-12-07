/* ═══════════════════════════════════════════
   TagFile — API helper（所有页面共用）
   加载契约：本文件在 base.html 中先于 stores.js 加载；onError 运行时才引用
   stores.js 定义的 showToast（此时两者都已就位）。页面脚本只在 alpine:init
   的回调里用到 API，所以本文件的 var API 一定先于任何调用存在。
   ═══════════════════════════════════════════ */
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

    /* ── 动词：POST/PUT 走 x-www-form-urlencoded，DELETE 无 body、参数在 URL ── */
    async get(url) {
        var r = await fetch(url);
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.json();
    },
    async post(url, data) {
        var r = await fetch(url, {method:'POST', headers:{'Content-Type':'application/x-www-form-urlencoded'}, body: new URLSearchParams(data)});
        return API._json(r);
    },
    async put(url, data) {
        var r = await fetch(url, {method:'PUT', headers:{'Content-Type':'application/x-www-form-urlencoded'}, body: new URLSearchParams(data)});
        return API._json(r);
    },
    async del(url) {
        var r = await fetch(url, {method:'DELETE'});
        return API._json(r);
    },

    async upload(url, formData) {
        var r = await fetch(url, {method:'POST', body: formData});
        return API._json(r);
    },

    /* ── 全量标签（扁平）的标准映射：all=1 单请求取回，不走分页循环 ── */
    async loadAllTags() {
        var data = await API.get('/api/tags?view=flat&all=1');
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
        try {
            return await API.loadAllTags();
        } catch (e) {
            return [];
        }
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

/* 识别扩展清单单源在服务端 media.go：启动时拉取一次填入 utils.js 的表。
   tree.js 用 mediaExtsReady 等清单就位再渲染勾选列；拉取失败退化为仅
   展示格式的图标分类。 */
API.mediaExtsReady = API.get('/api/ai/media/exts')
    .then(function (d) { if (d && d.ok) setMediaExts(d.image || [], d.video || []); })
    .catch(function (e) { console.warn('[api] 拉取媒体扩展清单失败:', e); });
