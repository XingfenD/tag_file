# 前端组件抽取（5 项）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把五个已核实的重复/巨型前端实现抽成共享模块或单源结构：SSE 订阅器、全屏媒体查看器、联想键盘导航原语、推荐流水线拆离、搜索构建器双份 DOM 骨架归一。

**Architecture:** 全部是行为保持的重构。新共享代码进 `cmd/webui/static/js/core/`（由 base.html 统一加载，符合 fe-check 的"每个 JS 恰被一个模板加载"门禁）；页面级拆离进 `js/pages/file/recommend.js`（只由 file_detail.html 加载）。双份模板问题用"Go partial 渲染成隐藏 `<template>` 原型 + JS 标记替换克隆"归一到 partial 单源。

**Tech Stack:** 原生 ES5 风格 JS（与现有 core 一致）、Alpine.js `Alpine.data` 工厂、node:test + vm 沙箱测试（`tests/js/helpers.mjs` 的 `loadCore`）、Go 静态门禁测试 `cmd/webui/static_test.go`、`scripts/check_frontend.sh`。

**Spec:** 无独立 spec 文档——需求即用户 2026-11-29 提供的五条清单（行号证据已在会话中核实），本计划的任务边界即该清单。执行时 ledger 记一条"plan has no reachable spec"。

## Global Constraints

- 分支：当前 `feat/webui-6.0`，每任务一个 commit；commit 前 `git branch --show-current`。
- go 不在 PATH：先 `export PATH=$PATH:/usr/local/go/bin`。
- 每任务收尾必跑：`node --test tests/js/`（全量）+ `bash scripts/check_frontend.sh` + `go test ./cmd/webui/... -count=1`；触及 `internal/` 才跑 `make test`（本计划不应触及）。
- WebUI 变更记 `docs/CHANGELOG_webui.md`，全部并入未发布的 `[6.0.0]`（位于文件顶部，节边界：`## [6.0.0]` 段与 `## [5.25.0]` 之间），每任务在 `### Changed / 变更` 下加一条英中对（两行相邻、短句）；`WebuiVersion` 保持 `"6.0.0"` 不动。
- 新 core 脚本必须在 `cmd/webui/templates/base.html` 现有 core `<script>` 块（api.js→utils.js→stores.js→components.js→tree.js→sidebar.js，约 L148–153）追加加载行，且只此一处。
- `:8088` 容器实例只读验证；永不 wipe `.tagfile/`；不推送。
- 行为保持：本页任何任务不得顺手改 UI 行为/文案；发现的偏差记 ledger，不改。

## Review Focus

任务测试不直接覆盖、整枝评审必须逐项检查的失败模式：

1. 无 EventSource 环境：T1 后轮询兜底仍是 detail 5000ms / review 3000ms，且回调分别为 silentRefresh / tick（tick 的指纹联动语义不丢）。
2. SSE `change` 事件载荷被忽略、只当触发信号——T1 抽取不得把 event 对象透传成新语义。
3. 全屏查看器对音频、不可播视频仍不响应；measureMedia 量不到时仍回退 1280×720（T2）。
4. 目录联想未高亮时 Enter 必须继续提交表单（dir 语义），而 tagSearch 的 Enter 在 open 且有候选时吃掉 Enter 选首项（selectFirstOnEnter 差异，T3 不得抹平）。
5. 非推荐模式打开详情页时，推荐字段/方法不存在不应报错（模板绑定只在 recommend 分支被触达，T4）；sessionStorage 里 `tagfile_recommend_seen` 是坏 JSON 或非数字时仍回退空数组（T4 沿用 readStoredJSON + filter）。
6. T5 克隆出的行 HTML 与旧字符串版在 Alpine 属性上逐字等价（x-data 表达式、aria 绑定、@mousedown.prevent），:key 改为 x-for 作用域内静态表达式后无重复键告警。

---

### Task 1: core/events.js — subscribeEvents(url, opts) → unsubscribe

**Files:**
- Create: `cmd/webui/static/js/core/events.js`
- Modify: `cmd/webui/templates/base.html`（core script 块 +1 行）
- Modify: `cmd/webui/static/js/pages/file/detail.js`（init L123–129 订阅段、destroy L134–137、`es`/`timer` 字段 L104–105）
- Modify: `cmd/webui/static/js/pages/review/main.js`（init L84–89、destroy L141–146、`es`/`timer` 字段 L64–65）
- Test: `tests/js/events.test.mjs`（新建）

**Interfaces:**
- Consumes: 无（纯新模块）。
- Produces: 全局函数 `subscribeEvents(url, opts)`，`opts = { onEvent: fn(event), onFallback: fn(), interval: number }`；有 `window.EventSource` 时建 `new EventSource(url)` 并 `addEventListener('change', …)`，否则 `setInterval(onFallback, interval)`；返回 `unsubscribe()`（关 es 并/或 clearInterval，幂等）。后续任务不再碰它。

- [ ] **Step 1: 写失败测试 `tests/js/events.test.mjs`**

用 `loadCore(['events.js'], stubs)`，stubs 注入 `window: {}`（无 EventSource）与假 `setInterval/clearInterval`（记录 id）、`setInterval` 版断言；另一组 stub 注入假 `EventSource` 类（构造入队、`addEventListener` 记录、`close` 置位）与 `window: { EventSource: FakeES }`。四个用例：

```js
test('uses EventSource and ignores interval when available', ...)
// 断言：FakeES 实例 created===1，change 监听触发 onEvent，unsubscribe 后 closed===1，未注册任何 interval
test('falls back to polling without EventSource', ...)
// 断言：interval 以 opts.interval 注册，tick 调 onFallback，unsubscribe 后 cleared 记录该 id
test('unsubscribe is idempotent', ...) // 调两次不抛
test('event object is passed through to onEvent', ...) // onEvent 收到 addEventListener 回调的原始 event
```

- [ ] **Step 2: 跑测试确认失败**

Run: `node --test tests/js/events.test.mjs`
Expected: FAIL（文件不存在 / loadCore 读文件报错）

- [ ] **Step 3: 实现 `core/events.js`**（文件头注释按 core 现有风格：职责 + 加载契约"由 base.html 加载"）

签名按 Interfaces 块。要点：`var es = window.EventSource ? new EventSource(url) : null;` 分支二选一，不并用；unsubscribe 判空后置引用为 null。

- [ ] **Step 4: base.html core 块加 `<script src="/static/js/core/events.js"></script>`**（插在 utils.js 与 stores.js 之间或块尾，顺序无依赖要求）

- [ ] **Step 5: detail.js 采用**：删 `es`、`timer` 字段；init 订阅段换成 `var self = this; this.aiSub = subscribeEvents('/api/ai/events', { onEvent: function() { self.silentRefresh(); }, onFallback: function() { self.silentRefresh(); }, interval: 5000 });`；destroy 换 `if (this.aiSub) this.aiSub();`。原注释（"没有 EventSource 的环境退回低频轮询"）保留语义并入新行。

- [ ] **Step 6: review/main.js 采用**：删 `es`、`timer` 字段；init 换 `this.aiSub = subscribeEvents('/api/ai/events', { onEvent: function() { self.onPush(); }, onFallback: function() { self.tick(); }, interval: 3000 });`；destroy 换 `if (this.aiSub) { this.aiSub(); this.aiSub = null; }`。

- [ ] **Step 7: 验证**

Run: `node --test tests/js/ && bash scripts/check_frontend.sh`
Expected: 全 PASS；fe-check 四门禁过（events.js 恰被 base.html 加载一次）

- [ ] **Step 8: CHANGELOG_webui.md `[6.0.0]` `### Changed / 变更` 追加英中对**（SSE 订阅+轮询兜底归一为 core/events.js 的 subscribeEvents，detail/review 共用）

- [ ] **Step 9: Commit** `refactor(webui): unify SSE+polling subscription into core/events.js`

### Task 2: core/lightbox.js — MediaViewer.open({type, src, alt})

**Files:**
- Create: `cmd/webui/static/js/core/lightbox.js`
- Modify: `cmd/webui/templates/base.html`（+1 script 行）
- Modify: `cmd/webui/static/js/pages/file/detail.js`（删 L32–79 的 `psLightbox`/`ensureLightbox`/`measureMedia`；`openViewer` L177–192 改薄）
- Modify: `cmd/webui/static_test.go`（TestStageLightbox 的 JS token 断言 L543–555 拆分到两个文件）
- Test: 上述 Go 测试即门禁（PhotoSwipe 动态 import + 真实 DOM 无法进 vm 沙箱，Ruling 预先记：以 Go 静态门禁替代 JS 单测）

**Interfaces:**
- Consumes: 无。
- Produces: 全局 `MediaViewer = { open: function(item) }`，`item = { type: 'image'|'video', src: string, alt?: string }`；内部封装 PhotoSwipe 5 动态 import、单例 lightbox、`contentLoad` 挂 `<video>`、measureMedia（含 1280×720 兜底）。detail.js 的 `openViewer()` 保留（模板绑定 `@click="openViewer()"` 与 static_test 锚点不变）。

- [ ] **Step 1: 先改 `static_test.go` TestStageLightbox 成失败态**

detail.js 断言 token 收窄为 `[]string{"openViewer", "MediaViewer.open"}`；新增读 `static/js/core/lightbox.js`，断言含 `"photoswipe-lightbox.esm.min.js"`、`"photoswipe.esm.min.js"`、`"loadAndOpen"`、`"contentLoad"`、`"1280"`；GLightbox 禁止检查对两个文件都做。vendor 存在性段不动。

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$PATH:/usr/local/go/bin && go test ./cmd/webui/ -run TestStageLightbox -count=1`
Expected: FAIL（core/lightbox.js 不存在）

- [ ] **Step 3: 实现 `core/lightbox.js`**：把 detail.js L32–79 三段（`psLightbox` 变量、`ensureLightbox`、`measureMedia`）原样移入，包成 IIFE 暴露 `window.MediaViewer`；`open(item)` = `measureMedia(type=='image'?'img':'video', item.src, function(w,h){ ensureLightbox().then(lb => lb.loadAndOpen(0, [image? {src,width,height,type:'image',alt} : {src,width,height,type:'video'}])) })`。原注释（wheel 劫持、5.4.4 contentLoad 载荷形状）随代码迁移。

- [ ] **Step 4: detail.js 删源段并改 openViewer**

```js
openViewer: function() {
  if (!this.detail) return;
  var f = this.detail.file;
  var isImg = this.detail.media_type === 'image';
  var isVid = this.detail.media_type === 'video' && this.detail.video_playable;
  if (!isImg && !isVid) return;
  MediaViewer.open({ type: isImg ? 'image' : 'video', src: '/api/files/raw/' + f.id, alt: f.name });
},
```

- [ ] **Step 5: base.html core 块 +1 行（lightbox.js）**

- [ ] **Step 6: 验证**

Run: `go test ./cmd/webui/ -run TestStageLightbox -count=1 && node --test tests/js/ && bash scripts/check_frontend.sh`
Expected: PASS / 全绿 / fe-check 过

- [ ] **Step 7: CHANGELOG `[6.0.0]` Changed 一条**（全屏查看器与媒体预量抽为 core/lightbox.js 的 MediaViewer，仅详情工作台调用）

- [ ] **Step 8: Commit** `refactor(webui): extract PhotoSwipe viewer into core/lightbox.js`

### Task 3: 联想键盘导航原语（tagSearch + 目录联想共用）

**Files:**
- Modify: `cmd/webui/static/js/core/components.js`（tagSearch L75–94 的 onKeydown 改造 + 顶部新增两个纯函数）
- Modify: `cmd/webui/static/js/pages/review/main.js`（onDirKeydown L232–255 改薄）
- Test: `tests/js/autocomplete.test.mjs`（新建）

**Interfaces:**
- Consumes: 无。
- Produces: components.js 顶层（alpine:init 监听之外，与文件现有函数可见性一致——注意：纯函数须定义在 `document.addEventListener` 包裹之外或作 window 属性，review 页脚本在 components.js 之后加载可直接引用）：
  - `suggestStep(cur, len, delta)` → `len>0` 时 `((cur + delta) % len + len) % len`，否则原样返回 cur。
  - `suggestKeydown(e, api)`，api 字段：`items():array`、`isOpen():bool`、`open():void`、`close():void`、`getHighlight():number`、`setHighlight(n)`、`pick(i)`、`selectFirstOnEnter:boolean`。
  行为钉死（与现两宿主逐条对齐，见 Review Focus 4）：ArrowDown/Up → preventDefault、未开则 `api.open()`、`items().length` 非零才 `setHighlight(suggestStep(…±1))`；Enter/Tab → 仅当 `isOpen && items.length && (selectFirstOnEnter ? true : (getHighlight()>=0 && items[getHighlight()]))` 时 preventDefault 并 `pick(selectFirstOnEnter ? max(h,0) : h)`；Escape → `close()`。

- [ ] **Step 1: 写失败测试 `tests/js/autocomplete.test.mjs`**

三段：
1. 原语：`suggestStep(-1,3,1)===0`、`suggestStep(0,3,-1)===2`、`suggestStep(2,3,1)===0`、`suggestStep(-1,0,1)===-1`。
2. tagSearch（`loadCore(['components.js'])` + mount，沿用 selectmenu.test.mjs 的工厂捕获模式）：ArrowDown 从关态开启列表并高亮 0；连按回绕；Enter 在 highlight=-1 且 open 时选中第一项（selectFirstOnEnter 语义）；Escape 关闭。
3. dir 宿主：vm 加载 review/main.js（沿用 usehistory.test.mjs 的 alpine:init 捕获 + 工厂实例化），置 `dirOptions=['a','ab']`、`dir=''`、`dirOpen=false`、`dirHighlight=-1`，调用 `onDirKeydown`：ArrowDown → dirOpen true、dirHighlight 0；Enter（未高亮时先 Escape 关闭再测）→ 不 preventDefault；Enter（高亮 0）→ preventDefault 且 `dir==='a'`；Escape → dirOpen false、dirHighlight -1。

- [ ] **Step 2: 跑测试确认失败**

Run: `node --test tests/js/autocomplete.test.mjs`
Expected: FAIL（suggestStep/suggestKeydown is not defined）

- [ ] **Step 3: components.js 实现原语 + tagSearch.onKeydown 改为构造 api 后调 `suggestKeydown`**（api.open 即现有 `if (!this.open) this.render()`；api.pick(i) 即 `this.select(items[i])`；selectFirstOnEnter: true）。

- [ ] **Step 4: review/main.js `onDirKeydown` 改为构造 api 后调 `suggestKeydown`**（api.open = `this.dirOpen = true`；close = this.closeDir()；selectFirstOnEnter: false；filtered 项取 `this.dirSuggestions`）。dirSuggestions getter（L192–200）与 openDir/closeDir 不动。

- [ ] **Step 5: 更新 components.js tagSearch 头部注释与 review 内联注释**，说明键盘语义单源在 suggestKeydown、两宿主经 selectFirstOnEnter 保留差异（稳态描述，不提重构过程）。

- [ ] **Step 6: 验证**

Run: `node --test tests/js/ && bash scripts/check_frontend.sh && go test ./cmd/webui/... -count=1`
Expected: 全绿（selectmenu.test.mjs 既有键盘用例必须仍 PASS——不得把 selectMenu 卷进本次改造）

- [ ] **Step 7: CHANGELOG `[6.0.0]` Changed 一条**（标签联想与目录联想的键盘导航归一为 suggestKeydown 原语，Enter 语义差异保留）

- [ ] **Step 8: Commit** `refactor(webui): share keyboard nav between tagSearch and dir suggestions`

### Task 4: pages/file/recommend.js — 推荐流水线拆离

**Files:**
- Create: `cmd/webui/static/js/pages/file/recommend.js`
- Modify: `cmd/webui/templates/file_detail.html`（L171 前插入 `<script src="/static/js/pages/file/recommend.js"></script>`）
- Modify: `cmd/webui/static/js/pages/file/detail.js`
- Test: `tests/js/recommend.test.mjs`（新建）

**Interfaces:**
- Consumes: detail.js 宿主对象的既有共享面：`loading`、`error`、`detail`、`filePath`、`currentGroupID`、`currentPage`、`load()`、`mirrorFileField()`。
- Produces: 全局 `recommendMixin`（对象字面量，含 `RECOMMEND_SEEN_CAP = 500` 移入本文件）：字段 `recScope/recSeen/recTotal/recRemaining/recEmpty/pipelineBusy`，getter `recSeenCount`，方法 `readSeen/pushSeen/clearSeen/nextFile/doneAndNext`（函数体从 detail.js 原样搬移）。detail.js 工厂：

```js
Alpine.data('fileDetailPage', function(isRecommend) {
  var page = { /* 其余字段与方法照旧，含 recommend: !!isRecommend */ };
  if (isRecommend) Object.defineProperties(page, Object.getOwnPropertyDescriptors(recommendMixin));
  return page;
});
```

`init` 内 `this.recScope = …`、`this.recSeen = this.readSeen()` 与 bootstrap/onPopState 的 `this.nextFile()` 调用点不变（mixin 已挂上）。file_detail.html 的 `doneAndNext()/nextFile()/recScope` 绑定不动。

- [ ] **Step 1: 写失败测试 `tests/js/recommend.test.mjs`**

vm 沙箱按序跑 `core/utils.js, core/stores.js, core/api.js, pages/file/recommend.js, pages/file/detail.js`（stub document 捕获 alpine:init、Alpine.data 记录工厂、sessionStorage 假件——沿用 usehistory 的 stub 骨架并补齐 utils 依赖）。断言：
1. `factories.fileDetailPage(true)` 的对象有 `nextFile/doneAndNext/pushSeen/readSeen` 且 `recSeenCount` getter 生效（push 两个 id 后为 2）；`fileDetailPage(false)` 的对象 `nextFile === undefined` 且 `recommend === false`。
2. pushSeen：预塞 500 个 id 再 push，长度封顶 500 且保留尾部；sessionStorage 写入 `tagfile_recommend_seen` 为 JSON。
3. readSeen：坏 JSON（`'x{'`）回退 `[]`；混入非数字/负数只留正数。

- [ ] **Step 2: 跑测试确认失败**

Run: `node --test tests/js/recommend.test.mjs`
Expected: FAIL（recommend.js 不存在 / mixin 未定义）

- [ ] **Step 3: 建 recommend.js**：头注释（职责：抽题范围/已见持久化/流水线主按钮；契约：`this.*` 共享面见上）+ `RECOMMEND_SEEN_CAP` + `var recommendMixin = {…}`，函数体自 detail.js 原样迁移（readSeen 用 `readStoredJSON`，nextFile 内 `encodeURIComponent(this.recScope)`、URLSearchParams 语义逐字保留）。

- [ ] **Step 4: detail.js 删除对应段（L7–8 常量、字段 L97–103 中 recommend 六项、`get recSeenCount`、readSeen/pushSeen/clearSeen/nextFile/doneAndNext），工厂改为上述 page+defineProperties 形态**；文件头注释"流水线：推荐 → …"改为指向 recommend.js。

- [ ] **Step 5: file_detail.html 在 detail.js 行之前加载 recommend.js**

- [ ] **Step 6: 验证**

Run: `node --test tests/js/ && bash scripts/check_frontend.sh && go test ./cmd/webui/... -count=1`
Expected: 全绿；fe-check 门禁下 recommend.js 恰由 file_detail.html 加载一次

- [ ] **Step 7: CHANGELOG `[6.0.0]` Changed 一条**（推荐流水线状态与抽题逻辑拆至 pages/file/recommend.js，详情工作台仅保留其宿主挂载）

- [ ] **Step 8: Commit** `refactor(webui): split recommend pipeline out of fileDetailPage`

### Task 5: 搜索构建器 DOM 骨架单源化（partial 原型 + 标记克隆）

**Files:**
- Modify: `cmd/webui/templates/partials/tag_search.html`（input 增 `{{with .InputClass}}class="{{.}}"{{end}}`、`{{with .DataPath}}data-path="{{.}}"{{end}}{{with .DataField}}data-field="{{.}}"{{end}}`；`style="width:{{.Width}}"` 包进 `{{with .Width}}`；外层 div 的 class 改为 `{{if not .Bare}}class="form-group"{{else if .OuterClass}}class="{{.OuterClass}}"{{end}}`——Bare 宿主可按需自带类，如构建器要的 `qb-tagwrap`（query-builder.css:21 的 `display:inline-block` 是真实样式依赖）；同步头注释）
- Modify: `cmd/webui/templates/partials/select_menu.html`（外层 div 增 DataPath/DataField 同款 with 块；头注释同步）
- Modify: `cmd/webui/templates/search.html`（`#query-builder` 容器旁新增两个隐藏原型 `<template id="qb-proto-tagsearch">` / `<template id="qb-proto-selectmenu">`，内容 = 对应 partial 以全标记参数渲染）
- Modify: `cmd/webui/static/js/pages/search/main.js`（builderHtml 内 tagSearchHtml/selectMenuHtml 改为读取原型 innerHTML + split/join 标记替换；删两段硬编码骨架与"两份跨系统源"注释，改写为稳态描述）
- Test: `cmd/webui/static_builder_test.go`（新建，package webui，读 staticFS/templateFS）+ `tests/js/searchproto.test.mjs`（新建）

**Interfaces:**
- Consumes: partial 参数名（精确）：tagSearchField 现有 `DataExpr/OnPicked/Placeholder/OnInput/Bare/KeyPrefix` + 本任务新增 `InputClass/DataPath/DataField/Width`（Width 语义变化：空则整个 style 消失）；selectMenuField 现有 `DataExpr/Class/KeyExpr/OnChange` + 新增 `DataPath/DataField`。
- Produces: 标记 token 常量（JS 内定义、与 search.html 原型参数一字不差）：`__QBCFG__`（x-data 构造参）、`__QBPICK__`（@tag-selected 表达式）、`__QBPH__`（placeholder）、`__QBCLS__`（class：tagSearch 的 input 类 / selectMenu 的外层附加类）、`__QBOCLS__`（tagSearch 外层 div 类）、`__QBDP__`/`__QBDF__`（data-path/data-field）。行 path 只含数字与 `/`（newRow 序列生成），不可能撞 token——在 JS 注释记此不变量。

原型参数（search.html）：tagSearchField 传 `Bare=1, OuterClass="__QBOCLS__", DataExpr="__QBCFG__", OnPicked="__QBPICK__", Placeholder="__QBPH__", OnInput="render", InputClass="__QBCLS__", DataPath="__QBDP__", DataField="__QBDF__", KeyPrefix=""`（空 KeyPrefix 渲染 `:key="'' + t.id"`，键唯一性只需在单个 x-for 内成立）；selectMenuField 传 `DataExpr="__QBCFG__", Class="__QBCLS__", KeyExpr="o.value", DataPath="__QBDP__", DataField="__QBDF__"`。

JS 侧替换对：
- `tagSearchHtml(path, field, inputCls, placeholder)` → OCLS:`qb-tagwrap`；CFG:`tags: () => allTags`；PICK:`onRowTagPicked('<path>', $event.detail.name)`；PH/CLS/DP/DF 直传。
- `selectMenuHtml(path, field, cfgExpr, widthCls)` → CFG:调用方拼好的 `options: …, value: …, onChange: v => setRowField('<path>','<field>',v)` 整串；CLS:widthCls（partial 渲染 `class="select-menu __QBCLS__"`，替换后与现版 `select-menu <widthCls>` 逐字一致）。
- 原型文本在 builder 首次求值时读一次并缓存（`document.getElementById(...).innerHTML.trim()`），search 页生命周期内 DOM 不变。

- [ ] **Step 1: 写失败测试 `cmd/webui/static_builder_test.go`**

```go
func TestSearchBuilderSingleSource(t *testing.T) {
  // 读 static/js/pages/search/main.js：不得再含 "aria-activedescendant=\"open && highlight"、
  // "<div class=\"dropdown select-menu-list\""、"<small x-text=\"' (' + (t.cat"（骨架字面量已迁出）。
  // 读 templates/search.html：必须含 "qb-proto-tagsearch"、"qb-proto-selectmenu"，
  // 且两者内部各含 {{template "tagSearchField"/"selectMenuField"}}。
  // 读 static/js/pages/search/main.js：必须含 "__QBCFG__"（标记替换协议在此侧）。
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `export PATH=$PATH:/usr/local/go/bin && go test ./cmd/webui/ -run TestSearchBuilderSingleSource -count=1`
Expected: FAIL（骨架字面量仍在 main.js）

- [ ] **Step 3: partial 扩参 + search.html 原型 + main.js 克隆替换改造**（按 Interfaces 的精确参数与替换对执行；`rowHtml` 内两处 `tagSearchHtml(...)` 调用签名相应改为传 placeholder 文本——'tag' 用 "标签名..."、'tag_value' 的 tag 输入同、unit select 的宽度类沿用现值）。`escHtml` 转义仍用于 value 回填的普通 input 行（非骨架，不动）。

- [ ] **Step 4: 写 `tests/js/searchproto.test.mjs`**：stub document 提供两个原型 innerHTML（用带标记的最小 HTML，含 `x-data="selectMenu({ __QBCFG__ })"` / `x-data="tagSearch({ __QBCFG__ })"` 与 `data-path="__QBDP__"` 等），vm 加载 search/main.js，实例化 `searchPage()`，置 `root.conditions=[{type:'tag',op:'has'},…]` 每种类型一行，断言 `builderHtml` 输出：行 path 注入手柄表达式 `onRowTagPicked('0', $event.detail.name)`；`x-data="selectMenu({ options: () => typeOptions()…` 出现；无残留 `__QB` 子串；unit 行 CFG 含 `rowUnit('3')`。

- [ ] **Step 5: 跑两个测试确认通过**

Run: `go test ./cmd/webui/ -run 'TestSearchBuilderSingleSource|TestTemplates|TestStatic' -count=1 && node --test tests/js/ && bash scripts/check_frontend.sh`
Expected: PASS（既有模板测试同时验证 partial 扩参不破坏其余宿主渲染；templates_test 若断言 style width 需按新 with 行为同步——跑挂即对照修）

- [ ] **Step 6: 真实浏览器抽查（只读）**：起本地实例（非容器）`go run ./cmd/webui --source temp/test_workspace --addr :8099`，开 search 页加"标签/大小"两类条件行，确认下拉骨架渲染、键盘导航、unit 选择回读正常；结束后杀掉进程。

- [ ] **Step 7: CHANGELOG `[6.0.0]` Changed 一条**（搜索构建器行骨架改为克隆 Go partial 原型渲染，跨系统双份 DOM 归一单源）

- [ ] **Step 8: Commit** `refactor(webui): single-source search builder row skeletons via partial prototypes`

---

## 收尾（全任务后）

- [ ] 全量验收：`node --test tests/js/`、`bash scripts/check_frontend.sh`、`export PATH=$PATH:/usr/local/go/bin && go vet ./... && go test ./... -count=1`（或 `make test`）。
- [ ] review-package 整枝评审（fresh reviewer），Critical/Important 一轮 RED→GREEN 修复，Minor 记 ledger。
