# 代码清理、测试去过拟合与待审页去 x-html 重构 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 清理全仓错位/历史注释、死 CSS 变量与局部缺陷，将待审队列页（`review.html` + `review/main.js`）从 `x-html` 拼串重构为 Alpine 原生 keyed `x-for`（保留复选框过渡动画与 SSE 零闪烁），收口后端 API/Service/CLI 的冗余与不一致，并统一 Go/JS 测试脚手架、消除过拟合正则与历史快照断言。

**Architecture:** 分为 8 个可独立验证、逐批提交的任务：Task 1 做注释与死变量卫生清理；Task 2–3 完成 `review` 页声明式 `x-for` 重构与测试对齐；Task 4–5 收口后端 AI 待审聚合、分页解析、错误码/空切片序列化、统一搜索链路（含 LIKE 转义）及 CLI `RunE`；Task 6 收敛 JS/Go 测试辅助并去掉过拟合断言；Task 7 处理架构级收口（Repository 缺陷修复与 `core/utils.js`/`api.js` 边界整理）；Task 8 落版本、变更日志与全量门禁。

**Tech Stack:** Go 1.25 + Gin + GORM（SQLite）+ Cobra、Alpine.js（已 vendor）、纯 CSS、Go `html/template`、Node.js `node:test`。

## Global Constraints

- 除明确的 Bug 修复（`HandleFileTree` / `HandleImportFile` 错误码、`HandleExpandDir` 空数组、`LIKE` 通配符转义、`FindOperation.ByParent` 未置位 `filterParent`）外，保持对外路由、响应字段与交互行为兼容。
- 不新增第三方依赖；不引入前端构建步骤。
- 注释只描述当前不变量与非显而易见的约束，不写「不再 / 改为 / 之前 / 迁移后」等历史变更叙述。
- 测试聚焦可观测行为与结构/接口契约（HTML AST、返回值、HTTP/JSON 响应），不再新增针对源码字面量或内联 CSS 变量的正则断言。
- 每个 Task 完成后运行对应单测与全量门禁：`go test ./... -count=1`、`make fe-test`、`make fe-check`。
- 按 `AGENTS.md` 约定：后端/CLI 变更记 `docs/CHANGELOG.md` 并同步 `internal/constant/version.go`（`0.17.10` → `0.17.11`）；WebUI 变更记 `docs/CHANGELOG_webui.md` 并同步 `cmd/webui/constant/version.go`（`6.7.0` → `6.7.1`），条目均为英文一句 + 中文一句。

## Review Focus

- **`review` 页复选框动画与半选态：** 改为 keyed `x-for`（`:key="t.task_id"` / `g.file_id` / `s.suggestion_id`）后，勾选、分组全选、顶部全选、Shift 连选与 SSE 静默刷新均不得销毁 `<input type="checkbox">` 或重载 `<img>`；分组全选框半选态由 `x-effect="$el.indeterminate = fileSomeSelected(g)"` 驱动（Task 2–3）。
- **SSE 防抖不漏字段：** `LISTS.tasks.stampOf` 与 `LISTS.suggestions.stampOf` 改用 `JSON.stringify([items, pagination])`，避免手拼字段遗漏导致界面不刷新（Task 2）。
- **按页聚合待审数：** `HandleListAITasks` 只对本页 `fileIDs` 查询待审数，不再全表聚合；空 `fileIDs` 零查询直接返回空 map（Task 4）。
- **搜索统一与 `LIKE` 转义：** CLI `search` 经 `SearchQuery` 走 `SearchByQuery`，删除 `SearchByTags` 后行为与原先 `include`/`exclude`/`logic` 等价；含 `_`、`%`、`\` 的文件名搜索不再误匹配（Task 5）。
- **上传冲突保护与状态码：** `HandleImportFile` 写盘失败返回 500；工作区存在同名文件时不静默覆盖（Task 4）。
- **测试去重后覆盖不缩水：** 删除 `reviewtable.test.mjs` 后，`"review"` 纳入 `responsive_test.go` 的 `TestStackedTableDataLabels` 与 `TestStackedTablesWrappedInTableWrap`；`treestore.test.mjs` 改写后仍覆盖全部状态组合与无障碍提示语义（Task 3、Task 6）。

---

### Task 1: 清理错位/历史注释、死 CSS 变量与小缺陷

**Files:**
- Modify: `internal/service/ai/query.go`
- Modify: `cmd/webui/api/tag.go`
- Modify: `internal/service/tag/service.go`
- Modify: `cmd/webui/static/js/core/stores.js`
- Modify: `cmd/webui/static/js/core/utils.js`
- Modify: `cmd/webui/static/css/core/variables.css`
- Modify: `cmd/webui/handlers/pages.go`
- Modify: `internal/service/ai/parse_test.go`
- Modify: `internal/service/ai/worker_test.go`

**Interfaces:**
- Consumes: 无新增接口。
- Produces: 干净的不变量注释、`stores.js` 全局 `keydown` 空安全守卫。

- [ ] **Step 1: 修正错位与过时注释、清除历史叙述**
  - `internal/service/ai/query.go`：将 L45–L50 属于 `PendingCountByFile` 的注释移回 `PendingCountByFile()` 上方；精简 L16，去掉 `its handler used to build`。
  - `cmd/webui/api/tag.go:189`：`HandleRemoveTag` 注释改为描述按 ID 查找并删除（与 `RemoveTagByID` 一致）。
  - `internal/service/tag/service.go:277`：删除误导命名的 `getDescendantIDsInMem` 一行转发包装，在 `UpdateTag` 中直接调用 `s.tagRepo.GetDescendantIDs(tagID)`。
  - `cmd/webui/static/js/core/stores.js`：修正 L137、L179、L203 的历史表述（`window.showToast/showConfirm/Modal` 改为描述为全局便捷入口，而非待迁移兼容层）。
  - `cmd/webui/handlers/pages.go:4`、`internal/service/ai/parse_test.go:53`、`internal/service/ai/worker_test.go:1454`：去掉 `used to` 类历史叙述。

- [ ] **Step 2: 清理死 CSS 变量与冗余分支**
  - `cmd/webui/static/css/core/variables.css`：删除 0 引用的 `--shadow-sm`、`--shadow-md`、`--shadow-lg`（L118–L121）以及 `:root` 和 `[data-theme="dark"]` 中的 `--paper-white`（L79、L138）。
  - `cmd/webui/static/js/core/utils.js`：删除 `iconForMime`（L64）与 `iconForName`（L93）中紧贴兜底 `return 'file'` 的冗余 `pdf` 分支。

- [ ] **Step 3: 补齐 `stores.js` 全局键盘事件空判**
  - `cmd/webui/static/js/core/stores.js:213-237`：`var modal = Alpine.store('modal'); if (modal && modal.active)`，`var confirm = Alpine.store('confirm'); if (confirm && confirm.active)`。

- [ ] **Step 4: 验证并提交**
  - Run: `go test ./... -count=1 && make fe-test && make fe-check`
  - Expected: 全部 PASS。
  - Commit:
    ```bash
    git add internal/service/ai/query.go internal/service/ai/parse_test.go internal/service/ai/worker_test.go internal/service/tag/service.go cmd/webui/api/tag.go cmd/webui/handlers/pages.go cmd/webui/static/js/core/stores.js cmd/webui/static/js/core/utils.js cmd/webui/static/css/core/variables.css
    git commit -m "chore: fix misplaced comments, dead CSS tokens, and modal keydown guard"
    ```

---

### Task 2: `review` 页迁移至 Alpine keyed `x-for` 并瘦身 `review/main.js`

**Files:**
- Modify: `cmd/webui/templates/review.html`
- Modify: `cmd/webui/static/js/pages/review/main.js`

**Interfaces:**
- Consumes: 既有 `/api/ai/tasks`、`/api/ai/suggestions?group_by=file`、`statusMeta`、`fileDetailHref`、`iconForName`、`reportAiFailures`、`openSuggestionEditModal`。
- Produces:
  - `reviewPage` 精简方法：`submitReview(ids, kind)`、`taskBadgeClass(status)`、`fileThumbKind(name)`、`isImageFile(name)`（供模板声明式渲染缩略图与徽章）。
  - 删除：`taskRowsHtml`、`taskBadgeHtml`、`sugGroupsHtml`、`sugGroupHtml`、`sugRowHtml`、`valueCell`、`syncSugChecks`、`sugCheckSig`、`reportFailures`、`reviewOne`、`reviewBatch` 重复体。

- [ ] **Step 1: 重写 `cmd/webui/templates/review.html` 任务表与建议分组为 keyed `x-for`**
  - 任务表 `<tbody>` 去掉 `x-html="taskRowsHtml()"`，改为 `<template x-for="t in tasks" :key="t.task_id"><tr>...</tr></template>`：
    - 每个 `<td>` 保留非空 `data-label`（任务 / 文件 / 状态 / 帧数 / 待审 / 更新时间 / 操作）。
    - 文件列保留 `<span class="file-cell">` 包裹缩略图与 `<a :href="fileDetailHref(t.file_path)">`；缺失 `file_path` 时显示「文件已不在库里」。
    - 状态列用 `:class="taskBadgeClass(t.status)"` 与 `x-text="taskStatusLabel(t.status)"`；`t.refine_status === 'failed'` 渲染「整理失败」徽章；`t.error` 非空时绑定 `@click="showTaskError(t)"`。
    - 操作列直接用 `x-show` + `@click="refineTask(t.task_id)"` / `showTaskRaw(t)` / `retryTask(t.task_id)` / `deleteTask(t)`。
  - 建议分组 `#ai-sug-groups` 去掉 `x-html="sugGroupsHtml()"` 与 `x-effect="syncSugChecks()"`，改为两层 keyed `x-for`：
    - 外层：`<template x-for="g in visibleGroups()" :key="g.file_id"><section class="sug-file">...</section></template>`。
    - 组头全选框：
      ```html
      <input type="checkbox" aria-label="选择该文件的全部建议"
             :checked="fileAllSelected(g)"
             x-effect="$el.indeterminate = fileSomeSelected(g)"
             @change="toggleFile(g.file_id, $el.checked)">
      ```
    - 组内表格包裹在 `<div class="table-wrap"><table>...<tbody><template x-for="s in g.suggestions" :key="s.suggestion_id">...</template></tbody></table></div>`，每个 `<td>` 保留 `data-label`。
    - 行复选框：
      ```html
      <input type="checkbox"
             :checked="selected.includes(s.suggestion_id)"
             @change="toggleOne(s.suggestion_id, $el.checked, $event.shiftKey)">
      ```
    - 行操作按钮组 `<span class="decision-group">` 直接绑定 `@click="submitReview([s.suggestion_id], 'approve')"` / `'reject'` / `editSuggestion(s)`。
  - 顶部全选框改为 `@change="toggleAll($el.checked)"`（移除 `data-action="select-all"`）；批量按钮改调 `reviewBatch('approve')` / `reviewBatch('reject')`（内部委托 `submitReview`）。

- [ ] **Step 2: 瘦身 `cmd/webui/static/js/pages/review/main.js`**
  - 将 `LISTS.tasks.stampOf` 与 `LISTS.suggestions.stampOf` 简化为 `function(items, p) { return JSON.stringify([items, p]); }`。
  - 删除 `init()` 中的两套 `delegate(this.$el, 'click', ...)` / `delegate(this.$el, 'change', ...)` 及 3 处手写 `for` 查找 `task_id`。
  - 删除 `taskRowsHtml`、`taskBadgeHtml`、`sugGroupsHtml`、`sugGroupHtml`、`sugRowHtml`、`valueCell`、`syncSugChecks`、`sugCheckSig`、`reportFailures`。
  - 合并 `reviewOne` 与 `reviewBatch`：新增 `submitReview(ids, kind, opts)`，单行传 `[id]`，批量校验非空后传 `this.selected` 并在成功后清空 `this.selected`；失败直接调用 `reportAiFailures(d.failures || [])`。
  - 如需在模板复用缩略图逻辑，提供轻量 `thumbIcon(name)`（调 `iconForName(name)`）与 `isImageThumb(id, name)`（`!!id && iconForName(name) === 'image'`），图片 `<img>` 直接声明在模板中并用 `@error="$el.remove()"`。

- [ ] **Step 3: 跑前端检查**
  - Run: `make fe-check`
  - Expected: `fe-check OK`。

---

### Task 3: 对齐 `review` 页 Go/JS 测试并移除过拟合正则表测试

**Files:**
- Delete: `tests/js/reviewtable.test.mjs`
- Modify: `cmd/webui/responsive_test.go`
- Modify: `tests/js/reviewflow.test.mjs`

**Interfaces:**
- Consumes: Task 2 的 `review.html` 与 `review/main.js`。
- Produces: 基于真实模板 AST 的 `review` 响应式表检查 + 行为契约测试。

- [ ] **Step 1: 将 `"review"` 纳入 `cmd/webui/responsive_test.go`**
  - `TestStackedTableDataLabels` 和 `TestStackedTablesWrappedInTableWrap` 的页面列表加入 `"review"`（因 `review.html` 现已直接包含任务表和建议表的 `<table>`/`<td>`，注意在 `TestStackedTableDataLabels` 中允许纯复选框列 `data-label=""` 或给复选框列保留显式 `data-label="选择"` 以通过非空约束，保持窄屏堆叠样式一致）。
  - 补充一个 AST 断言验证 `review.html` 关键结构不变量：任务表与建议分组均使用 keyed `x-for`，分组全选框具备 `aria-label` 与 `x-effect` 半选绑定，任务文件单元格用 `.file-cell` 成组。

- [ ] **Step 2: 清理 `tests/js/reviewtable.test.mjs` 并更新 `tests/js/reviewflow.test.mjs`**
  - 删除 `tests/js/reviewtable.test.mjs`。
  - 更新 `tests/js/reviewflow.test.mjs`：移除对 `syncSugChecks` / `sugGroupsHtml` 等已删实现的依赖，补充 `submitReview` 单条与批量路径、`fileAllSelected`/`fileSomeSelected` 与 `toggleFile`、`stampOf` 字段变动检测的行为测试。

- [ ] **Step 3: 验证并提交 Task 2 + Task 3**
  - Run: `go test ./cmd/webui/... -count=1 && make fe-test && make fe-check`
  - Expected: 全部 PASS。
  - Commit:
    ```bash
    git add cmd/webui/templates/review.html cmd/webui/static/js/pages/review/main.js cmd/webui/responsive_test.go tests/js/reviewflow.test.mjs tests/js/reviewtable.test.mjs
    git commit -m "refactor(webui): render review queue with keyed Alpine x-for and drop x-html patching"
    ```

---

### Task 4: 后端 API 收口（按页待审聚合、分页解析、错误码与空数组统一）

**Files:**
- Modify: `internal/repository/ai/suggestion.go`
- Modify: `internal/service/ai/query.go`
- Modify: `cmd/webui/api/api.go`
- Modify: `cmd/webui/api/ai.go`
- Modify: `cmd/webui/api/category.go`
- Modify: `cmd/webui/api/config.go`
- Modify: `cmd/webui/api/tag.go`
- Modify: `cmd/webui/api/file_tree.go`
- Modify: `cmd/webui/api/file_detail.go`
- Test: `internal/repository/ai/ai_repo_test.go`
- Test: `cmd/webui/api/file_tree_test.go`
- Test: `cmd/webui/api/file_detail_errors_test.go`

**Interfaces:**
- Consumes: `ai.Repository`、`api.Router`。
- Produces:
  - `func (r *Repository) CountPendingByFiles(fileIDs []uint) (map[uint]int64, error)`
  - `func (s *Service) PendingCountByFiles(fileIDs []uint) (map[uint]int64, error)`
  - `func parsePage(c *gin.Context) int`（替代 `parsePagination(c, 0, pageSize)`）

- [ ] **Step 1: 写失败测试**
  - 在 `internal/repository/ai/ai_repo_test.go` 增加 `TestCountPendingByFiles`：验证仅返回请求 `fileIDs` 的 pending 计数、空切片直接返回空 map。
  - 在 `cmd/webui/api/file_tree_test.go` 增加空目录 `GET /api/files/expand` 断言 `indexed` 与 `unindexed` 均为 `[]` 而非 `null`。
  - 在 `cmd/webui/api/file_detail_errors_test.go` 增加同名上传文件不静默覆盖的测试（返回 409 Conflict）。

- [ ] **Step 2: 跑测试确认失败**
  - Run: `go test ./internal/repository/ai ./cmd/webui/api -count=1`
  - Expected: 新测试编译失败或断言失败。

- [ ] **Step 3: 实现**
  - `internal/repository/ai/suggestion.go` & `internal/service/ai/query.go`：实现 `CountPendingByFiles(fileIDs []uint)`（`len(fileIDs) == 0` 直接返回空 map，SQL 加 `WHERE review_status = 'pending' AND file_id IN ? GROUP BY file_id`）；`cmd/webui/api/ai.go:145` 先收集本页 `fileIDs` 再调 `rt.AISvc.PendingCountByFiles(fileIDs)`。
  - `cmd/webui/api/api.go`：用 `parsePage(c *gin.Context) int` 替换 `parsePagination`，更新 `ai.go`、`category.go`、`config.go`、`tag.go` 共 6 处调用，并删除 `ai.go` 顶部解释两阶段 hack 的注释。
  - `cmd/webui/api/file_tree.go`：`HandleFileTree` 出错改用 `respondServiceErr(c, err)`；`HandleExpandDir` 将 `indexed` 与 `unindexed` 初始化为 `make([]FileItem, 0, len(contents.Indexed))` / `make([]DirEntry, 0, len(contents.Unindexed))`。
  - `cmd/webui/api/file_detail.go`：`HandleImportFile` 上传前用 `os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)` 防止静默覆盖（`os.IsExist(err)` 返回 `respondConflict`），其余磁盘写入错误返回 `respondInternalErr`。

- [ ] **Step 4: 验证并提交**
  - Run: `go test ./internal/repository/ai ./internal/service/ai ./cmd/webui/api -count=1`
  - Expected: 全部 PASS。
  - Commit:
    ```bash
    git add internal/repository/ai/ internal/service/ai/query.go cmd/webui/api/
    git commit -m "refactor(api): scope task pending counts to page, simplify pagination, and fix error/empty responses"
    ```

---

### Task 5: 统一搜索链路、转义 `LIKE` 通配符与 CLI `RunE` 收口

**Files:**
- Modify: `internal/service/search/service.go`
- Modify: `internal/repository/taggroup/group.go`
- Modify: `cmd/cli/commands/search/search.go`
- Modify: `cmd/cli/commands/file/file.go`
- Modify: `cmd/cli/main.go`
- Test: `internal/service/search/service_test.go`

**Interfaces:**
- Consumes: `search.SearchQuery`、`search.Service.SearchByQuery`。
- Produces:
  - 删除 `search.Service.SearchByTags` 与 `taggroup.Repository.SearchByTags` / `SearchByTagGroups`（确认全仓无其他引用后移除）。
  - `escapeLike(s string) string`（转义 `\`、`%`、`_` 并配合 `ESCAPE '\'`）。

- [ ] **Step 1: 写失败测试**
  - 在 `internal/service/search/service_test.go` 新增测试：
    - 文件名含 `_` 与 `%` 时，`filename contains "a_b"` 不会误匹配 `"axb"`。
    - `ext in ["mp4"]` 不会因通配符误匹配。

- [ ] **Step 2: 跑测试确认失败**
  - Run: `go test ./internal/service/search -count=1`
  - Expected: 新增 LIKE 通配符测试失败。

- [ ] **Step 3: 实现搜索统一与转义**
  - `internal/service/search/service.go`：
    - 抽取 `loadTagsOrFallback(files []model.File, op string) []FileWithTags`，消除三处重复回退代码块。
    - 在 `buildLeafCondition` 的 `filename`（`contains`/`not_contains`）与 `ext` 中使用 `escapeLike` + `ESCAPE '\'`。
    - 将 `cmd/cli/commands/search/search.go` 中的 `include`/`exclude`/`logic` 构造为等价的 `SearchQuery`（先校验所有标签名存在以保持原报错语义，再按 `logic` 组 `has` 条件与 `not_has` 条件）并调用 `a.Search.SearchByQuery`。
    - 删除 `SearchByTags` 及全仓不再被引用的 `taggroup.Repository.SearchByTags` / `SearchByTagGroups`。

- [ ] **Step 4: CLI `file.go` 迁移至 `RunE`**
  - `cmd/cli/main.go` 顶层检查 `rootCmd.Execute()` 返回错误并统一输出到 `os.Stderr` 后 `os.Exit(1)`（开启 `SilenceUsage: true`、`SilenceErrors: true` 避免重复打印）。
  - `cmd/cli/commands/file/file.go` 各子命令从 `Run` 改为 `RunE`，移除重复的 `fmt.Fprintln(os.Stderr, ...); os.Exit(1)` 样板（保留 `file exists` 未索引时的非零退出约定）。

- [ ] **Step 5: 验证并提交**
  - Run: `go test ./internal/service/search ./internal/repository/taggroup ./cmd/cli/... -count=1`
  - Expected: 全部 PASS。
  - Commit:
    ```bash
    git add internal/service/search/ internal/repository/taggroup/group.go cmd/cli/
    git commit -m "refactor(search,cli): unify tag search on SearchQuery, escape LIKE wildcards, and use RunE"
    ```

---

### Task 6: 测试脚手架收敛与去过拟合

**Files:**
- Modify: `tests/js/helpers.mjs`
- Modify: `tests/js/treestore.test.mjs`
- Modify: 13 个重复手写 `vm.runInContext` 的 `tests/js/*.test.mjs`
- Create: `cmd/webui/dom_helpers_test.go`
- Modify: `cmd/webui/responsive_test.go`
- Modify: `cmd/webui/query_builder_proto_test.go`
- Modify: `cmd/webui/home_layout_test.go`
- Modify: `cmd/webui/home_backup_test.go`

**Interfaces:**
- Produces:
  - `tests/js/helpers.mjs`：`export function mountAlpine(relPath, componentName, opts)`（支持 `coreFiles`、`stubs`、`args`）。
  - `cmd/webui/dom_helpers_test.go`：统一的 `renderPageContent`、`parseHTML`、`hasClass`、`attrValue`、`findElementByID`、`findElementByClass`、`findElementsByClass`、`findAnchorWith`。

- [ ] **Step 1: 收敛 JS 测试挂载辅助**
  - 在 `tests/js/helpers.mjs` 新增 `mountAlpine(relPath, componentName, { core = [], stubs = {}, args = [] })`，内部自动 stub `document.addEventListener('alpine:init', ...)` 与 `Alpine.data`，返回 `{ obj, sandbox }`。
  - 逐一将 `configlayout.test.mjs`、`treestore.test.mjs`、`pagepolish.test.mjs`、`reviewflow.test.mjs`、`detailflow.test.mjs`、`home.test.mjs`、`recommend.test.mjs`、`search_builder.test.mjs`、`stage.test.mjs`、`statusmeta.test.mjs`、`tagflow.test.mjs`、`usehistory.test.mjs`、`autocomplete.test.mjs` 中重复的 `mount`/`loadPage` 样板替换为 `mountAlpine`。

- [ ] **Step 2: 改写 `tests/js/treestore.test.mjs` 去过拟合正则**
  - 将 23 处匹配内联 CSS 变量拼写（`--dot-c1:var\(--success\)` 等）和确切标签嵌套的正则断言，改为验证核心契约：
    - 抽出或直接断言语义状态类（如空心环 / 脉冲 / 完成态）、标签数字展示与否、目录比例文本、无障碍 `aria-label` 与 `data-tree-tip` 关键信息条目，不再锁死 CSS 变量顺序或内联 `style` 精确串。

- [ ] **Step 3: 收敛 Go WebUI DOM 测试辅助并清理历史快照测试**
  - 新建 `cmd/webui/dom_helpers_test.go`，收拢 `responsive_test.go`、`query_builder_proto_test.go`、`home_layout_test.go`、`home_backup_test.go` 中的重复 `findElement` / `findElementByID` / `walk` 代码。
  - 删除纯历史搬迁快照测试：`TestFilePageHasNoScanOrRail`（`responsive_test.go`）与 `TestConfigNoLongerHostsDatabaseExport`（`home_backup_test.go`）。
  - 放宽 `TestHomeOwnsScanImport` 对目录精确顺序的硬编码（改为断言包含 `#home-scan` 且目录锚点存在）与 `TestHomeOverviewCardsAreEntryPoints` 对卡片精确总数的硬编码（改为断言每张 `.stat-card` 均为带有效 `href` 的 `<a>` 且包含核心入口）。

- [ ] **Step 4: 验证并提交**
  - Run: `go test ./cmd/webui/... -count=1 && make fe-test && make fe-check`
  - Expected: 全部 PASS。
  - Commit:
    ```bash
    git add tests/js/ cmd/webui/*_test.go
    git commit -m "test: share Alpine/DOM test helpers and remove overfitted regex/snapshot assertions"
    ```

---

### Task 7: 架构级收口（Repository 缺陷修复与前端 `core/` 边界整理）

**Files:**
- Modify: `internal/repository/tag/query.go`
- Modify: `cmd/webui/api/category.go`
- Modify: `cmd/webui/static/js/core/api.js`
- Modify: `cmd/webui/static/js/core/utils.js`
- Modify: `cmd/webui/static/js/pages/tag/main.js`
- Modify: `cmd/webui/static/js/pages/search/main.js`
- Modify: `cmd/webui/static/js/core/tree.js`
- Test: `tests/js/api.test.mjs`
- Test: `tests/js/pagepolish.test.mjs`

**Interfaces:**
- Produces:
  - `GET /api/categories?all=1` 支持一次返回全量分类（与 `/api/tags?view=flat&all=1` 对齐），删除 `API.getAllPages`。
  - `API.request` 统一处理 `get/post/put/del` 的非 JSON 响应降级与网络错误，不再在 502/500 纯文本响应时抛 `SyntaxError`。

- [ ] **Step 1: 修复 `internal/repository/tag/query.go` 缺陷并去重递归 CTE**
  - `FindOperation.ByParent(parentID *uint)` 补上 `op.filterParent = true`。
  - `GetDescendantIDs(tagID uint)` 直接委托 `r.GetDescendantIDsMulti([]uint{tagID})`。

- [ ] **Step 2: `/api/categories` 支持 `all=1` 并清理 `API.getAllPages`**
  - `cmd/webui/api/category.go`：`HandleListCategories` 支持 `all=1` 一次返回全部分类。
  - `cmd/webui/static/js/pages/tag/main.js:162`：改为 `API.get('/api/categories?all=1')`。
  - `cmd/webui/static/js/core/api.js`：删除 `getAllPages`；为 `post/put/del` 抽取统一 `parseJSONResponse(r)`（遇到非 JSON 响应时返回 `{ ok: false, msg: 'HTTP ' + r.status }` 或统一错误路径，并补充 `tests/js/api.test.mjs` 测试）。

- [ ] **Step 3: 清理 `core/utils.js` 页面专属泄露**
  - 将 `encodeSearchState` / `decodeSearchState` 移至 `cmd/webui/static/js/pages/search/main.js`；将 `treeNodeMatches` 移至 `cmd/webui/static/js/core/tree.js`（同步更新 `tests/js/pagepolish.test.mjs` 引用）。
  - 保留跨页共用的 `openSuggestionEditModal`（`review` 与 `file/detail` 共用）并加清晰分组注释。

- [ ] **Step 4: 验证并提交**
  - Run: `go test ./... -count=1 && make fe-test && make fe-check`
  - Expected: 全部 PASS。
  - Commit:
    ```bash
    git add internal/repository/tag/query.go cmd/webui/api/category.go cmd/webui/static/js/ tests/js/
    git commit -m "refactor: fix tag ByParent filter, unify API response parsing, and trim core/utils.js"
    ```

---

### Task 8: 版本号、变更日志与全量门禁

**Files:**
- Modify: `internal/constant/version.go`
- Modify: `docs/CHANGELOG.md`
- Modify: `cmd/webui/constant/version.go`
- Modify: `docs/CHANGELOG_webui.md`

- [ ] **Step 1: 更新版本与变更日志**
  - `internal/constant/version.go`：`CoreVersion = "0.17.11"`。
  - `docs/CHANGELOG.md` 顶部补充 `[0.17.11] - 2026-12-03`（英文一句 + 中文一句，概括按页待审计数、搜索链路统一与 LIKE 转义、仓储 `ByParent` 修复与 CLI `RunE` 收口）。
  - `cmd/webui/constant/version.go`：`WebuiVersion = "6.7.1"`。
  - `docs/CHANGELOG_webui.md` 顶部补充 `[6.7.1] - 2026-12-03`（英文一句 + 中文一句，概括待审页迁移至 keyed `x-for` 保留勾选动画、`/api/categories?all=1` 与 API 错误/空切片修复、死 CSS 与测试脚手架清理）。

- [ ] **Step 2: 全量验证**
  - Run:
    ```bash
    go build ./...
    go vet ./...
    go test ./... -count=1
    make fe-test
    make fe-check
    ```
  - Expected: 全部 PASS，`fe-check` 输出 `fe-check OK`。

- [ ] **Step 3: 浏览器手工验收（`review` 页重点）**
  - 打开 `/review` 确认：
    - 单个勾选、分组全选/半选、顶部全选、Shift 连选均有平滑勾选动画；
    - SSE 推送触发刷新时页面不闪烁、缩略图不重载、勾选状态不丢失；
    - 窄屏（≤768px）下任务表与建议分组表的堆叠卡片字段标签完整、操作列不溢出。

- [ ] **Step 4: Commit**
  ```bash
  git add internal/constant/version.go docs/CHANGELOG.md cmd/webui/constant/version.go docs/CHANGELOG_webui.md
  git commit -m "chore: release core 0.17.11 and webui 6.7.1"
  ```
