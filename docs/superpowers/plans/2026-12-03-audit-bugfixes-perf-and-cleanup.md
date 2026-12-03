# 全仓审计修复、热路径去 N+1、冗余清理与测试治理 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 修复全仓代码审计中确认的 8 类真实 Bug（中文目录入队、Ollama 两阶段 `jsonMode`、标签父级清空、模态框双输入框、SSE 阻塞停机、CLI 空指针与分类列、搜索双请求与 OR 摘要、分页/上传/越界校验），消除后端与前端热路径 N+1/全表扫描，下线 `taggroup.Service` 与死代码/死 CSS/死配置路由，落地 CSS `@layer utilities`，并治理过拟合与顺序依赖的测试和违背 `AGENTS.md` 的注释。

**Architecture:** 按依赖顺序拆为 8 个可独立验证、逐任务提交的单元：Task 1 修复底层正确性 Bug 并开启 SQLite WAL；Task 2 消除 `ai.Service`、`HandleStats`、`HandleFileDetail` 热路径 N+1/全表扫；Task 3 修复 WebUI 后端（父级清空、停机打断 SSE、SSE 注释心跳、导入清理、分页与错误码）并下线 4 个死配置路由；Task 4 修复前端 JS/模板 Bug 并收敛 `nav.js` 轮询、`events.js` 周期与树渲染；Task 5 落地 `@layer utilities` 并删除死 CSS 与补齐 `--tree-row-h`；Task 6 解耦后端冗余抽象（将 `search` SQL 拼装下沉至 `internal/repository/search`、CLI 迁移至 `file.Service` 并删除 `taggroup.Service`，清理零用依赖与 `pkg/configschema` 零用 DSL）；Task 7 解除测试全局注册表顺序依赖、删除假通过/重复测试、收敛 `pkg/vlm` 与 JS 测试脚手架；Task 8 清理错误/历史/散文注释并落版本与变更日志。

**Tech Stack:** Go 1.25 + Gin + GORM（SQLite）+ Cobra、Alpine.js（vendor）、纯 CSS（`@layer`）、Go `html/template`、Node.js `node:test`。

**Spec:** 本会话全仓审计报告 + 仓库 `AGENTS.md`（代码、注释、测试、版本与分支约束）。

## Global Constraints

- 开发分支遵循 `AGENTS.md`：开工前先在非 `master` 分支（如 `refactor/audit-cleanup`）上作业；每次 `git commit` 前确认 `git branch --show-current` 非 `master`。
- 不新增第三方 Go/JS 依赖；不引入前端构建链。
- 注释遵循 `AGENTS.md`：只说明当前不变量（1–3 行），严禁出现历史对比（`不再/改为/原/之前/迁移后/before 0.x`）与过程痕迹（`Task N/brief/R3/门/闸/裁决`）。
- 测试遵循 `AGENTS.md`：断言返回值、状态迁移、HTTP/JSON 契约、错误类型（`errors.Is`/`errors.As`）和解析后的 DOM/JS 执行结果，不扫源码正则、不锁死非契约中文错误文案、不写精确 SQL 查询次数等于某常量的脆弱断言。
- 每个 Task 结束必须跑对应单测；全仓门禁为 `go test -shuffle=on -count=1 ./...`、`make fe-test`、`make fe-check`。
- 版本与变更日志（Task 8 统一收口）：Core `0.17.11` → `0.17.12`（`internal/constant/version.go` + `docs/CHANGELOG.md`）；WebUI `6.7.5` → `6.7.6`（`cmd/webui/constant/version.go` + `docs/CHANGELOG_webui.md`），每条为英文一行紧接中文一行。

## Review Focus

- **非 ASCII 目录与特殊字符路径：** 含中文或 `%`/`_` 的目录在 `FindPathsUnder`、`EnqueueDir`、`ExpandDir` 下必须精确命中且不越出工作区（Task 1）。
- **两阶段 Refine 下各 Provider 的 `jsonMode`：** 开启 Refine 时，Ollama / OpenAI 阶段一不得发送强制 JSON 格式参数，阶段二仍开启 JSON 格式（Task 1）。
- **活跃 SSE 连接下的优雅停机：** 收到 cancel 信号时，即使存在长连接 `GET /api/ai/events`，`serve()` 必须在毫秒级退出且返回 `nil`，不触发 `shutdownTimeout`（Task 3）。
- **标签父级置空与保持不变的区分：** `PUT /api/tags/:id` 缺省 `parent_tag_name` 时保留原父级，显式传 `parent_tag_name=`（空串）时把子标签提升为根标签（Task 3）。
- **全局 `configschema` 注册表的测试顺序无关性：** 任意顺序（`go test -shuffle=on ./...` 或单独 `-run`）下，`internal/service/config` 与 `cmd/webui/api` 测试均稳定通过（Task 7）。

---

### Task 1: 修复后端与 CLI 正确性 Bug 并开启 SQLite WAL

**Files:**
- Modify: `internal/repository/file/query.go:277-291`
- Modify: `internal/service/ai/provider.go:24-64,113-120`
- Modify: `pkg/storage/sqlite.go:15-35`
- Modify: `internal/service/search/query.go:29-96`
- Modify: `internal/service/search/service.go:230-296`
- Modify: `internal/service/file/tree.go:106-131`
- Modify: `cmd/cli/commands/file/file.go:290-405`
- Modify: `cmd/cli/commands/tag/tag.go:105-135`
- Modify: `cmd/cli/commands/util/util.go:15-23`
- Test: `internal/service/ai/enqueue_test.go`, `internal/service/ai/provider_adapter_test.go`, `pkg/storage/sqlite_test.go`, `internal/service/search/service_test.go`, `internal/service/file/expand_workspace_test.go`

**Interfaces:**
- Consumes: `file.Service.walkRoot(dir string) (root, base string, err error)`、`vlm.WithJSONMode(mode vlm.JSONMode)`。
- Produces:
  - `FindPathsUnder(prefix string, recursive bool)` 按 Unicode rune 长度切片，正确匹配 UTF-8 路径。
  - `storage.Open(dbPath)` 打开的 SQLite 连接启用 `busy_timeout(5000)` + `journal_mode(WAL)`（内存库以外的磁盘库返回 `wal`）。
  - `validateConditions` 按 `Type` 校验合法 `Op` 白名单，`IsGroup()` 判断 `c.Logic != "" || c.Conditions != nil`，`toInt64` 支持 `int`/`int64`/`float64`/`json.Number`。
  - `ExpandDir(dir string)` 通过 `walkRoot(dir)` 强制限制在 `workspaceRoot` 内，越界返回 `serr.Invalidf`。

- [x] **Step 1: 为上述 Bug 编写失败测试**
  - `internal/service/ai/enqueue_test.go`：新增 `TestEnqueueDir_UnicodeDirectory`，注册 `照片/cat.jpg` 与 `照片/子目录/dog.jpg`，验证 `EnqueueDir("照片", false)` 入队 1 条、`EnqueueDir("照片", true)` 入队 2 条。
  - `internal/service/ai/provider_adapter_test.go`：新增 `TestOllamaClient_JSONModeReachesTransport`，用 `httptest.Server` 分别以 `vlm.JSONModeAlways` 与 `vlm.JSONModeTextOnly` 构造 Ollama 客户端（通过 `providerRegistry[ProviderOllama].newClient` 或 `buildClient`）发送带图请求，断言 `JSONModeTextOnly` 时请求 JSON 不含 `"format":"json"`。
  - `pkg/storage/sqlite_test.go`：新增 `TestOpen_EnablesWAL`，打开临时文件 DB 后执行 `PRAGMA journal_mode`，断言返回 `"wal"`。
  - `internal/service/search/service_test.go`：新增 `TestValidateQuery_TypeOpMatrixAndEmptyGroup`，断言 `{type:"tag", op:"gt", value:"x"}`、空条件组 `{logic:"and", conditions:[]}` 返回错误；断言 `size` 条件传入 Go `int(100)` 与 `int64(100)` 均生效。
  - `internal/service/file/expand_workspace_test.go`：新增 `TestExpandDir_RejectsOutsideWorkspace`，断言 `ExpandDir("../")` 与工作区外绝对路径返回错误（`errors.Is(err, serr.Invalid)`）。

- [x] **Step 2: 运行测试确认失败**
  - Run: `go test -count=1 ./internal/service/ai -run 'TestEnqueueDir_UnicodeDirectory|TestOllamaClient_JSONModeReachesTransport' && go test -count=1 ./pkg/storage -run TestOpen_EnablesWAL && go test -count=1 ./internal/service/search -run TestValidateQuery_TypeOpMatrixAndEmptyGroup && go test -count=1 ./internal/service/file -run TestExpandDir_RejectsOutsideWorkspace`
  - Expected: 全部 FAIL（复现 5 个 Bug）。

- [x] **Step 3: 实现修复**
  - `internal/repository/file/query.go:281-291`：计算 `n := utf8.RuneCountInString(prefix)`，替换 `len(prefix)` 为 `n`、`len(prefix)+1` 为 `n+1`。
  - `internal/service/ai/provider.go:55-63`：将 `_ vlm.JSONMode` 改为 `jsonMode vlm.JSONMode`，传给 `vlm.NewOllama(e.URL, e.Model, vlm.WithJSONMode(jsonMode))`；同步修正同文件过时注释。
  - `pkg/storage/sqlite.go:26`：DSN 常量更新为 `"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"`。
  - `internal/service/search/query.go` & `service.go`：
    - `IsGroup()` 改为 `c.Logic != "" || c.Conditions != nil`。
    - 将独立 `validOps` 改为 `validOpsByType map[string]map[string]bool`（`filename`: `contains/not_contains/equals`；`tag`/`tag_value`: `has/not_has`；`size`/`date`: `gt/gte/lt/lte`；`ext`: `in/not_in`）。
    - `toInt64` 增加 `case int:` 与 `case int64:`；`buildLeafCondition` 中非法 `Op` 返回错误而非静默落入 `else`。
  - `internal/service/file/tree.go:106-130`：`ExpandDir` 先调用 `dirAbs, base, err := s.walkRoot(dir)`（越界包装为 `serr.Invalidf`），并用 `filepath.Rel(base, dirAbs)` 计算工作区相对路径传给 `ListFilesByDir`。
  - `cmd/cli/commands/file/file.go:295-399`：5 个 `file group` 子命令在 `FindByPath` 后补 `if file == nil { return fmt.Errorf("文件 '%s' 未注册", args[0]) }`。
  - `cmd/cli/commands/tag/tag.go:112`：`ListTags` 改用加载分类的查询（或在 `tag.Service.ListTags` / `ListTagsWithCategory` 中 `Preload("Category")`）使 `t.Category.CategoryName` 正常输出。
  - `cmd/cli/commands/util/util.go:18-23`：`Truncate` 改为操作 `runes := []rune(s)`，当 `maxLen <= 3` 时返回 `string(runes[:maxLen])`（`maxLen <= 0` 返回 `""`），避免 UTF-8 截断乱码和切片 panic。

- [x] **Step 4: 运行测试确认通过并提交**
  - Run: `go test -count=1 ./internal/repository/file ./internal/service/ai ./internal/service/search ./internal/service/file ./pkg/storage ./cmd/cli/...`
  - Expected: 全部 PASS。
  - Commit: `git commit -m "fix(core,cli): fix UTF-8 dir query, Ollama jsonMode, search validation, ExpandDir boundary, and enable SQLite WAL"`

- [x] **Step 5: 补齐 Task 1 审计收口项**
  - `internal/service/ai/provider_registry_test.go:273`：将原始 JSON 子串扫描 `strings.Contains(string(gotBody), `"format":"json"`)` 改为 `json.Unmarshal` 解析结构体并断言 `Format` 字段。
  - 新增 `cmd/cli/commands/util/util_test.go`：覆盖 `Truncate` 中文字符截断、`maxLen <= 3` 与 `maxLen <= 0` 边界。
  - `internal/service/tag/tag_service_test.go`：新增断言 `ListTags("", 0, 0)` 返回的标签已预加载非空 `Category.CategoryName`。
  - Run: `go test -count=1 ./internal/service/ai ./internal/service/tag ./cmd/cli/commands/util`
  - Expected: 全部 PASS。

---

### Task 2: 消除后端 AI & WebUI 热路径 N+1 与全表扫描

**Files:**
- Modify: `internal/service/ai/config.go:194-275`
- Modify: `internal/service/ai/recognize.go:205-250`
- Modify: `internal/service/ai/parse.go:158-207`
- Modify: `internal/service/ai/refine.go:170-210`
- Modify: `internal/service/ai/refine_prompt.go:1-59`
- Modify: `internal/service/ai/status.go:42-95`
- Modify: `internal/repository/ai/task.go`（新增按 `fileIDs` 过滤最新任务查询 `LatestTaskByFiles(fileIDs []uint)`）
- Modify: `internal/service/ai/refine_task.go:25-65`
- Modify: `internal/service/ai/delete.go:25-40`
- Modify: `internal/repository/category/query.go`, `internal/repository/tag/query.go`, `internal/repository/config/query.go`（暴露/使用纯 `Count()`，同时检查所有 `.Count(&total).Error`）
- Modify: `internal/service/category/service.go`, `internal/service/tag/service.go`, `internal/service/config/service.go`（暴露 `CountCategories()`、`CountTags()`、`Count()`）
- Modify: `cmd/webui/api/stats.go:10-53`
- Modify: `cmd/webui/api/file_detail.go:135-155`
- Test: `internal/service/ai/config_test.go`, `internal/service/ai/status_test.go`, `internal/service/ai/refine_task_test.go`, `internal/service/ai/worker_test.go`, `cmd/webui/api/stats_test.go`

**Interfaces:**
- Consumes: `aiRepo.CountPendingByFiles(fileIDs []uint)`、`aiRepo.RawCountsBySource(ids []uint)`、`configSvc.List(0, 0)`、`fileSvc.FindByPath(path)`。
- Produces:
  - `aiRepo.LatestTaskByFiles(fileIDs []uint) (map[uint]*model.AITask, error)`
  - `category.Service.CountCategories() (int64, error)`、`tag.Service.CountTags() (int64, error)`、`config.Service.Count() (int64, error)`
  - `ai.Service.RefineTask` 与 `ai.Service.DeleteTask` 的进行中/状态冲突均返回 `serr.Conflict`。
  - 删除零调用的 `ai.Service.FileStatus(fileID uint)` 与不可达的 `categoryExists`。

- [ ] **Step 1: 编写性能不变量与冲突错误类型测试**
  - `internal/service/ai/config_test.go`：新增 `TestSettings_SingleBatchQuery`，用 GORM `Query` 回调计数验证 `svc.Settings()` 执行查询数 `<= 2`（不再是 21 次）。
  - `internal/service/ai/status_test.go`：新增 `TestFileStatuses_ScopedToRequestedFiles`，写入 2 个文件的任务与建议，验证 `FileStatuses([]uint{f1.FileID})` 正确返回且 SQL 中带 `file_id IN` 条件（非全表无条件扫描）；移除对已删除 `FileStatus` 的直接调用改为 `FileStatuses([]uint{id})`。
  - `internal/service/ai/refine_task_test.go`：将 live-task 冲突断言补上 `errors.Is(err, serr.Conflict)`（替代原 raw error）。
  - `cmd/webui/api/stats_test.go`：断言 `GET /api/stats` 正常返回 7 个统计字段，且不触发全表 `Preload("Category")` 查询。

- [ ] **Step 2: 运行新增测试确认失败**
  - Run: `go test -count=1 ./internal/service/ai -run 'TestSettings_SingleBatchQuery|TestFileStatuses_ScopedToRequestedFiles' && go test -count=1 ./cmd/webui/api -run TestStats`
  - Expected: `TestSettings_SingleBatchQuery`（实际 ~21 次 > 2）与冲突/范围测试 FAIL。

- [ ] **Step 3: 实现去 N+1、去全表扫与冲突错误收口**
  - `internal/service/ai/config.go`：`Settings()` 调用一次 `s.configSvc.List(0, 0)` 建 `map[string]string`，所有 `stringSetting`/`intSetting`/`shiftedIntSetting` 从该 map 读取，失败时整表回退默认；删除套壳 `refineEnabled`/`RefineEnabled` 之一（只保留导出的 `RefineEnabled`）。
  - `internal/service/ai/recognize.go` & `parse.go`：`buildSuggestions` 在循环前一次性调用 `s.tagSvc.ListTags("", 0, 0)`（按 `CategoryID` 或 `CategoryName` 建索引），将候选标签切片传给 `matchTag`，删除 `categoryExists`。
  - `internal/service/ai/refine.go` & `refine_prompt.go`：`refineBatched` 在循环外调用一次 `renderPromptLibrary()`，传入 `formatRefinePrompt(library, batch)`，避免每批重复查库。
  - `internal/repository/ai/task.go` & `internal/service/ai/status.go`：新增 `LatestTaskByFiles(fileIDs []uint)`；`FileStatuses(fileIDs)` 改调 `LatestTaskByFiles(fileIDs)` 与 `CountPendingByFiles(fileIDs)`；删除零调用 `FileStatus`。
  - `internal/service/ai/refine_task.go` & `delete.go`：`RefineTask` 用 `RawCountsBySource([]uint{sourceID})` 判断原文存在性，并将 live-task 检查改为 `serr.Conflictf`；`delete.go:36` 状态竞态改为 `serr.Conflictf`。
  - `internal/repository/{category,tag,config}/query.go` 及对应 Service + `cmd/webui/api/stats.go`：增加纯 `COUNT(*)` 方法，`HandleStats` 改调 `CountCategories()`、`CountTags()`、`ConfigSvc.Count()`；顺手补齐 6 个 repo 中被忽略的 `.Count(&total).Error` 返回值检查。
  - `cmd/webui/api/file_detail.go:141`：`HandleFileDetail` 改调 `rt.FileSvc.FindByPath(filePath)`，不再调 `GetFileInfo` 白查 3 次再丢弃。

- [ ] **Step 4: 运行验证并提交**
  - Run: `go test -count=1 ./internal/repository/... ./internal/service/... ./cmd/webui/api/...`
  - Expected: 全部 PASS。
  - Commit: `git commit -m "perf(ai,webui): eliminate Settings/matchTag/refine/stats/detail N+1 and full-table scans"`

---

### Task 3: 修复 WebUI 后端缺陷（父级清空、优雅停机、SSE 心跳、上传、分页）并下线死配置路由

**Files:**
- Modify: `cmd/webui/api/tag.go:40-58,135-198`
- Modify: `cmd/webui/serve.go:20-46`
- Modify: `cmd/webui/api/ai_events.go:50-70`
- Modify: `cmd/webui/api/file_detail.go:255-325`
- Modify: `cmd/webui/api/category.go:120-135`
- Modify: `cmd/webui/api/api.go:116-126,253-286`
- Modify: `cmd/webui/api/config.go:14-100`
- Modify: `cmd/webui/main.go:130-140`
- Test: `cmd/webui/serve_test.go`, `cmd/webui/api/ai_events_test.go`, `cmd/webui/api/tag_id_lookup_test.go`, `cmd/webui/api/routes_smoke_test.go`, `cmd/webui/api/config_schema_test.go`

**Interfaces:**
- Consumes: `TagSvc.UpdateTag(id, name, desc, parentName *string)`（`nil` 不变、`&""` 清空父级）。
- Produces:
  - `serve(ctx, ln, handler, stopWorker)` 通过 `http.Server.BaseContext` 绑定 `ctx`，信号到达立即取消活跃长连接（含 SSE）。
  - `HandleAIEvents` 空闲心跳写入 `: keepalive\n\n` 注释行，仅在 `SubscribeChange` 真正触发时发 `event: change`。
  - `computePagination(page, pageSize, total)` 在 `total == 0` 时返回 `Start: 0, End: 0`。
  - 删除前端零调用的 4 个旧路由：`GET /api/config`、`POST /api/config`、`PUT /api/config/:key`、`DELETE /api/config/:key`（仅保留 `/api/config/schema` 与 `/api/config/group`）。

- [ ] **Step 1: 为 WebUI 后端缺陷编写失败测试**
  - `cmd/webui/api/tag_id_lookup_test.go`：新增 `TestUpdateTag_ClearsParentOnEmptyFormValue`，创建父子标签后发 `PUT /api/tags/:id` 带 `tag_name=child&parent_tag_name=`，断言 200 且 DB 中 `ParentID == nil`；再发不带 `parent_tag_name` 的请求，断言父级保持不变；同时断言树形响应包含 `desc`。
  - `cmd/webui/serve_test.go`：新增 `TestServe_CancelsActiveSSEOnShutdown`，建立一个挂起等待 `r.Context().Done()` 的 handler，连接建立后 cancel `ctx`，断言 `serve()` 在 1 秒内返回 `nil`（不卡死到 `shutdownTimeout`）。
  - `cmd/webui/api/ai_events_test.go`：新增 `TestHandleAIEvents_IdleKeepaliveIsComment`，缩短测试心跳间隔或验证 idle 输出包含 `: keepalive` 且不发 `event: change`。
  - `cmd/webui/api/api.go` 对应单测：断言 `computePagination(1, 20, 0)` 返回 `Start == 0 && End == 0`。

- [ ] **Step 2: 运行测试确认失败**
  - Run: `go test -count=1 ./cmd/webui -run TestServe_CancelsActiveSSEOnShutdown && go test -count=1 ./cmd/webui/api -run 'TestUpdateTag_ClearsParentOnEmptyFormValue|TestHandleAIEvents_IdleKeepaliveIsComment'`
  - Expected: FAIL。

- [ ] **Step 3: 实现修复并下线死配置路由**
  - `cmd/webui/api/tag.go`：
    - `HandleUpdateTag` 改用 `if v, ok := c.GetPostForm("parent_tag_name"); ok { parentName = &v }`。
    - `convertTagTree` 补 `Desc: n.Tag.Description`。
    - `HandleListTags` 中 `category_id` 非法数字返回 `respondErr`，DB 错误走 `respondServiceErr`，不再静默降级为查全量。
    - 区分 `err != nil`（`respondServiceErr`）与 `obj == nil`（`respondNotFound`），同步修 `category.go:125-128` 与 `file_detail.go:262-265`。
  - `cmd/webui/serve.go`：`srv := &http.Server{Handler: handler, BaseContext: func(net.Listener) context.Context { return ctx }}`。
  - `cmd/webui/api/ai_events.go`：空闲心跳改为 `fmt.Fprint(w, ": keepalive\n\n"); flusher.Flush()`（支持测试覆写 `aiEventsHeartbeat` 变量）。
  - `cmd/webui/api/file_detail.go:298-320`：`HandleImportFile` 写完上传文件后立刻 `dst.Close()` 并检查关闭错误，再调 `rt.FileSvc.ImportFile(dest)`；若 `ImportFile` 失败则 `os.Remove(dest)` 清理孤儿文件。
  - `cmd/webui/api/api.go:253-286`：`computePagination` 在 `total == 0` 时设 `start, end = 0, 0`；`main.go:134` 若 `strings.HasPrefix(addr, ":")` 打印 `http://localhost%s`，否则打印 `http://%s`。
  - `cmd/webui/api/config.go` & `api.go`：删除 `HandleListConfig`/`HandleSetConfig`/`HandleUpdateConfig`/`HandleUnsetConfig` 及 4 条路由注册；同步清理 `routes_smoke_test.go` 与 `config_schema_test.go` 中仅针对已删旧路由的用例（并给 `routes_smoke_test.go` 补上 `/api/stats` 与 `/api/ai/*` 覆盖）。

- [ ] **Step 4: 运行验证并提交**
  - Run: `go test -count=1 ./cmd/webui/...`
  - Expected: 全部 PASS。
  - Commit: `git commit -m "fix(webui): fix tag parent clear, SSE shutdown/keepalive, import cleanup, pagination, and drop unused config routes"`

---

### Task 4: 修复前端 JS/模板 Bug 并收敛共享逻辑与 `nav.js` 轮询

**Files:**
- Modify: `cmd/webui/templates/base.html:139-146`
- Modify: `cmd/webui/templates/partials/tag_search.html:22`
- Modify: `cmd/webui/templates/partials/search_form.html:4,8,11`
- Modify: `cmd/webui/templates/partials/select_menu.html:8,14,17`
- Modify: `cmd/webui/templates/file_detail.html:91-92`
- Modify: `cmd/webui/static/js/core/api.js:40-66`
- Modify: `cmd/webui/static/js/core/nav.js:74-99`
- Modify: `cmd/webui/static/js/core/events.js:11-46`
- Modify: `cmd/webui/static/js/core/stores.js:230-238`
- Modify: `cmd/webui/static/js/core/utils.js:54-100,150-220`
- Modify: `cmd/webui/static/js/core/components.js:140-170`
- Modify: `cmd/webui/static/js/core/tree.js:55-120,190-278,475-525`
- Modify: `cmd/webui/static/js/pages/search/main.js:110-165,470-495`
- Modify: `cmd/webui/static/js/pages/file/detail.js:70-85,300-315,400-425`
- Modify: `cmd/webui/static/js/pages/review/main.js:355-385`
- Modify: `cmd/webui/static/js/pages/config/main.js:90-105`
- Modify: `cmd/webui/static/js/pages/tag/main.js:350-362`
- Test: `tests/js/nav.test.mjs`, `tests/js/events.test.mjs`, `tests/js/search_builder.test.mjs`, `tests/js/detailflow.test.mjs`, `tests/js/utils.test.mjs`, `cmd/webui/templates_test.go`

**Interfaces:**
- Consumes: `GET /api/stats` 返回的 `{ok, stats: {pending_suggestions, running_tasks, ...}}`。
- Produces:
  - `utils.js` 新增共享 `submitAiReview(ids, kind)`（统一 `detail.js` 与 `review/main.js` 的审批 POST + 结果提示）与共享 `MEDIA_VIDEO_EXTS`/`MEDIA_IMAGE_EXTS`（包含 `.m4v`）。
  - `events.js` 降级轮询 `reconcileFallbackTimer(hub)` 始终取所有活跃订阅者的最小 `interval`。
  - 删除 `utils.js` 零调用 `decisionButtonHtml`、`API.fileDetail` 未用 `sort`/`order`、`inlineEdit` 死 `validate`/`error`、`tag/main.js` 死 `_dragPos`。

- [ ] **Step 1: 编写前端失败测试**
  - `cmd/webui/templates_test.go`：新增 `TestBaseModalAutocompleteExcludesDefaultInput`，解析 `base.html` DOM 断言默认 `<input>` 的 `x-if` 包含 `!f.autocomplete`，且 `tag_search.html` 分类 `<small>` 带 `x-show="t.cat"`。
  - `tests/js/nav.test.mjs`：更新/新增用例断言 `nav.refresh()` 只发 **1 次** `GET /api/stats` 并正确更新 `pending`/`running`。
  - `tests/js/events.test.mjs`：新增用例验证无 `EventSource` 时，先订阅 `interval: 15000` 再订阅 `interval: 3000` 会切到 `3000ms`，后者退订后恢复 `15000ms`。
  - `tests/js/search_builder.test.mjs`：新增用例断言 `restoreFromUrl()` 只触发 **1 次** `POST /api/search`，且 `queryToSummary` 对 `logic: 'or'` 用 `' OR '` 连接、对 `tag_value` 包含 `c.tag`。
  - `tests/js/detailflow.test.mjs`：新增用例断言 `stepFile` 跳过 `.tree-unindexed` 节点。

- [ ] **Step 2: 运行前端测试确认失败**
  - Run: `go test -count=1 ./cmd/webui -run TestBaseModalAutocompleteExcludesDefaultInput && make fe-test`
  - Expected: 新增用例 FAIL。

- [ ] **Step 3: 实现前端与模板修复**
  - `cmd/webui/templates/base.html:139-145`：将默认输入框条件改为 `!f.autocomplete && (!f.type || f.type === 'text' || f.type === 'password')`；`tagSearchField` 的 `OnInput` 改为 `f.value = $event.target.value; render()`。
  - `cmd/webui/templates/partials/tag_search.html:22`：`<small x-show="t.cat" x-text="' (' + t.cat + ')'"></small>`；`core/api.js:44` 填充 `cat: t.category || ''` 并删掉 `API.fileDetail` 未用 `sort`/`order`。
  - `cmd/webui/templates/partials/search_form.html`：删死属性 `data-global-search`，给清除链接补 `@click.prevent="clearSearch()"`；`select_menu.html` 删未用 `Width`/`InputClass`；`file_detail.html:91` 氛围 `<video class="stage-ambient">` 改为 `preload="metadata"` 避免下两份完整视频。
  - `core/nav.js`：`refresh()` 改调单次 `API.get('/api/stats')` 读 `stats.pending_suggestions` / `stats.running_tasks`。
  - `core/events.js`：订阅/退订时重新计算 `Math.min(...intervals)` 重建降级 `setInterval`。
  - `core/stores.js:235-236`：全局 `Esc` 改为派发 `window.dispatchEvent(new CustomEvent('tagfile:escape'))`，由下拉组件（`tagSearch`/`selectMenu`）监听同步置 `open = false`，不再直接操作 DOM class。
  - `pages/search/main.js`：`restoreFromUrl` 删掉紧跟 `useHistory` 的重复 `this.doSearch(1)`；`conditionsToSummary` 使用 `group.logic === 'or' ? ' OR ' : ' AND '` 并为 `tag_value` 输出 `c.tag`；删除无意义 `rowVals.delete`。
  - `core/tree.js`：`sortedNodes` 深拷贝子节点避免原地修改 `nodes`；`dirStatusHtml` 改为自底向上一次汇总（先算子目录再聚父目录）；`settleBand` 用单个可取消 timer 句柄（在重新触发及销毁时 `clearTimeout`）替代 4 连不取消 `setTimeout`；移除 `load()` 与 `treeHtml()` 的重复 `afterRender()`；`detail.js:306` 的 `stepFile` 选择器改为 `#wb-dir-tree .tree-file[data-file-path]:not(.tree-unindexed)`；`detail.js` 与 `config/main.js` 在 `destroy()` 移除各自的 `window` 监听。
  - `core/utils.js`、`detail.js`、`review/main.js`、`components.js`、`tag/main.js`：抽 `submitAiReview(ids, kind)` 消除重复；统一 `iconForName` 与 `isAiMedia` 扩展名表（含 `.m4v`）；删 `decisionButtonHtml`（同步删 `utils.test.mjs` 对它的测试）、`inlineEdit` 死 `validate`/`error`、`tag/main.js` 死 `_dragPos`。

- [ ] **Step 4: 运行前端验证并提交**
  - Run: `go test -count=1 ./cmd/webui && make fe-test && make fe-check`
  - Expected: 全部 PASS。
  - Commit: `git commit -m "fix(webui): fix modal autocomplete, search double-fetch/OR summary, nav stats polling, events interval, and tree timers"`

---

### Task 5: 落地 CSS `@layer utilities` 并清理死 CSS 与重复规则

**Files:**
- Modify: `cmd/webui/static/css/core/base.css`
- Modify: `cmd/webui/static/css/core/animations.css`
- Modify: `cmd/webui/static/css/components/buttons.css`
- Modify: `cmd/webui/static/css/components/card.css`
- Modify: `cmd/webui/static/css/components/forms.css`
- Modify: `cmd/webui/static/css/components/navigation.css`
- Modify: `cmd/webui/static/css/components/notifications.css`
- Modify: `cmd/webui/static/css/components/table.css`
- Modify: `cmd/webui/static/css/components/config.css`
- Modify: `cmd/webui/static/css/components/tree.css`
- Modify: `cmd/webui/static/css/components/workbench.css`
- Modify: `cmd/webui/static/css/layout/layout.css`

**Interfaces:**
- Consumes: `css/core/variables.css:5` 声明的 `@layer reset, base, layout, components, utilities;`。
- Produces:
  - 全部工具类位于 `@layer utilities`（真正高于 `components` 与 `layout`）。
  - `--tree-row-h` 在 `tree.css`（`31px`）与 `.dir-sidebar`（`workbench.css` 匹配紧凑行高）显式定义。

- [ ] **Step 1: 迁移工具类至 `@layer utilities` 并清理死 CSS**
  - `css/core/base.css`：将工具类（`.mt-*`/`.mb-md`/`.text-muted`/`.fs-*`/`.fw-500`/`.ml-*`/`.w-full`/`.d-none`/`.pos-rel`/`.align-end`/`.flex-row`/`.gap-*`/`.cursor-pointer`/`.loading-hint`/`.flex-between`）移出 `@layer base`，放入 `@layer utilities { ... }`；删除零使用类 `.skeleton`、`.skeleton-row`、`.mb-sm`、`.fw-600`、`.text-danger`、`.text-mono`、`.glass`、`.glass-sm`、`.glass-xs`、`.stagger > *`。
  - `css/core/animations.css`：删除零使用 `@keyframes fadeUpIn`、`modalIn`、`skeletonPulse`、`glowPulse`。
  - 删除各组件零使用/重复规则：
    - `buttons.css`：删 `.btn-group`。
    - `card.css`：删 `.file-thumb-lg`；合并拆分的两处 `.stat-card:hover`；删 `@media (max-width: 600px)` 中与 `900px` 重复的 `grid-template-columns`。
    - `forms.css`：合并连续两条相同的 `.inline-edit-input.editing:focus`；删死 `.inline-edit-error` 与 `@keyframes shake`。
    - `table.css`：删 `.col-w-70`。
    - `notifications.css`：删 `.flash-success`、`.flash-error`。
    - `layout.css`：删 `.page-header-actions`、`.dimmed`、`.result-item .file-link`、死 `.dir-file-list li*` / `.dir-file-icon` / `.dir-file-name` / `.dir-file-size`（保留 `tag.html:13` 正在使用的 `.dir-file-list` 容器本身）。
    - `config.css`、`navigation.css`、`tree.css`：删与 `base.css` 全局 reduced-motion 重复的 `@media (prefers-reduced-motion: reduce)` 块。
  - `tree.css` & `workbench.css`：定义 `--tree-row-h: 31px`，在 `.dir-sidebar` 下按紧凑行高覆盖 `--tree-row-h`。

- [ ] **Step 2: 校验全部 CSS 选择器引用并提交**
  - Run: `make fe-check && make fe-test && go test -count=1 ./cmd/webui`
  - Expected: 全部 PASS；在仓库中 `grep` 确认被删类名在 `cmd/webui/templates/` 和 `cmd/webui/static/js/` 中确无引用。
  - Commit: `git commit -m "refactor(css): activate @layer utilities, define --tree-row-h, and remove dead CSS rules"`

---

### Task 6: 解耦后端冗余抽象（下沉 `search` SQL、下线 `taggroup.Service`、瘦身 `pkg/configschema` 与死依赖）

**Files:**
- Create: `internal/repository/search/repo.go`, `internal/repository/search/repo_test.go`
- Modify: `internal/service/search/service.go`, `internal/service/search/service_test.go`
- Modify: `cmd/cli/commands/file/file.go:285-405`
- Modify: `internal/app/app.go:15-90`
- Delete: `internal/service/taggroup/service.go`
- Modify: `internal/service/category/service.go:13-25`（移除未用 `tagRepo` 参数与字段）
- Modify: `internal/service/file/service.go:18-60`（移除未用 `categoryRepo` 参数与字段）
- Modify: `internal/service/file/tag.go:140-157`（删零调用 `createDefaultGroup`）
- Modify: `internal/service/file/scan.go:100-115`（删零调用 `ScanDirectory`）
- Modify: `internal/service/file/tree.go:90-105`（删 no-op `pruneEmptyDirsTree`）
- Modify: `internal/service/tag/service.go:80-100`（删零调用 `FindByCategoryAndName`）
- Modify: `pkg/configschema/inputbox.go`, `pkg/configschema/rules.go`, `pkg/configschema/validate_inputbox.go`
- Modify: 受构造函数签名影响的测试文件（`category_service_test.go`、`file_service_test.go` 等）与 `pkg/configschema/*_test.go`

**Interfaces:**
- Consumes: `file.Service` 的 `CreateGroup`、`DeleteGroup`、`ListGroups`、`TagFile`、`UntagFile`（或 `TagFileInGroup`/`UntagFileInGroup` 按组名封装，保持带事务保证 `File.TagCnt` 一致）。
- Produces:
  - `internal/repository/search.Repository`（`SearchFiles(root FilterGroup)`、`SearchFilesPaged(root FilterGroup, offset, limit int)`），接收已解析的 `FilterGroup`/`FilterNode` 翻译并执行 SQL；`search.NewService(searchRepo, tagRepo, tagGroupRepo)` 彻底移除 `*gorm.DB` 依赖。
  - `app.App` 不再暴露 `TagGroup` 字段；CLI 与 WebUI 共享唯一标签组实现 `file.Service`。
  - `category.NewService(categoryRepo)`、`file.NewService(fileRepo, tagRepo, configRepo, tagGroupRepo, workspaceRoot, metaDir)` 去除死参数。
  - `pkg/configschema.Validate(d, value)` 直接按强类型描述符字段校验（不再在校验热路径中把 `Options`/`Min`/`Max` 序列化为 `map[string]string` 再反序列化回来），删除零调用的 `ValueBool`、`ContainerArray` 定长位置元组、`DynamicListConstraintDescriptor`、`RulePattern`/`RuleMultiline`。

- [x] **Step 0: 下沉 `search` SQL 拼装到 `internal/repository/search`**
  - 新建 `internal/repository/search/repo.go`（`FilterGroup` / `FilterNode`、`Repository.SearchFiles` / `SearchFilesPaged`、`applyGroup`、`buildLeaf`、`escapeLike`）与 `repo_test.go`。
  - `internal/service/search/service.go` 改为纯业务解析（校验 + 标签名展开为 `TagIDs` + 日期/大小解析），调用 `searchRepo` 执行查询并移除 `gorm.io/gorm` 依赖。
  - 更新 `internal/app/app.go` 与 `internal/service/search/service_test.go` 注入 `repoSearch.NewRepository(db)`。

- [ ] **Step 1: 为 CLI `file group` 迁移与 `configschema.Validate` 行为确认测试基线**
  - 确认 `internal/service/file/group_test.go` 覆盖按组名添加/删除/列出/打标/取消打标及 `TagCnt` 事务一致性；若缺少按组名打标入口，在 `internal/service/file/group.go` 补 `TagFileByGroupName` / `UntagFileByGroupName` / `DeleteGroupByName` 并配单测。

- [ ] **Step 2: 迁移 CLI 并删除 `internal/service/taggroup` 与死依赖/死方法**
  - 更新 `cmd/cli/commands/file/file.go` 的 5 个 `file group` 子命令改调 `a.File.*`。
  - 更新 `internal/app/app.go` 移除 `taggroupSvc` 与 `App.TagGroup`，删除 `internal/service/taggroup/service.go`。
  - 移除 `category.Service.tagRepo`、`file.Service.categoryRepo` 及零调用方法 `createDefaultGroup`、`ScanDirectory`、`pruneEmptyDirsTree`、`FindByCategoryAndName`；同步更新测试中的构造函数调用。

- [ ] **Step 3: 瘦身 `pkg/configschema`**
  - 删除零调用的 `ValueBool` / `BoolConstraintDescriptor` / `ContainerArray` 定长位置元组 / `DynamicListConstraintDescriptor` / `Pattern` / `Multiline` 及其对应的 `RuleKind` 与测试。
  - 重写 `pkg/configschema/validate_inputbox.go` 直接读取 `d.Int` / `d.String` / `d.URL` / `d.OneOf` 强类型字段完成校验，彻底消除 `Validate` 内部 `RuleSet` + `json.Marshal/Unmarshal` 往返开销；`RulesOf(d)` 仅保留供 `/api/config/schema` 输出给前端渲染与前端预校验使用。

- [ ] **Step 4: 全量编译与单测验证并提交**
  - Run: `go test -count=1 ./... && make fe-test`
  - Expected: 全部 PASS，`go build ./cmd/cli ./cmd/webui` 无报错。
  - Commit: `git commit -m "refactor(core,configschema): retire taggroup.Service, drop unused deps/methods, and slim configschema validation"`

---

### Task 7: 治理测试套件（消除顺序依赖、假通过、跨层重复与过拟合断言）

**Files:**
- Modify: `pkg/configschema/registry_block.go`（新增测试隔离辅助或 `SnapshotForTest` / 独立 `Registry` 或仅用于测试的 `RegisterBlockForTest(t, ...)` 回调注册清理）
- Modify: `internal/service/config/seed_test.go`, `internal/service/config/service_test.go`
- Modify: `cmd/webui/api/config_schema_test.go`
- Modify: `pkg/videoframe/extractor_test.go:153-167`（删除空转的 `TestExtractedFramesCleanup`）
- Delete: `internal/service/ai/deps_inject_test.go`, `internal/service/ai/change_test.go`, `cmd/webui/home_backup_test.go`, `tests/js/usehistory.test.mjs`
- Create: `pkg/vlm/contract_test.go`（共享 HTTP 错误/空内容/缺模型/超时/畸形 JSON 契约测试）
- Modify: `pkg/vlm/anthropic_test.go`, `pkg/vlm/ollama_test.go`, `pkg/vlm/openai_test.go`（删重复样板、table-drive OpenAI JSON 模式且用 `json.Unmarshal` 替代原串扫描）
- Modify: `cmd/webui/api/file_detail_errors_test.go`, `cmd/webui/api/tag_id_lookup_test.go`, `cmd/webui/responsive_test.go`, `cmd/webui/templates_test.go`, `cmd/webui/pages_test.go`, `cmd/webui/api/ai_refine_test.go`
- Modify: `internal/service/ai/config_schema_test.go`, `internal/service/ai/refine_task_test.go`, `internal/service/ai/enqueue_query_test.go`, `internal/service/ai/approve_query_test.go`, `internal/service/ai/testhelpers_test.go`
- Modify: `tests/js/helpers.mjs`, `tests/js/header_motion.test.mjs`, `tests/js/treestore.test.mjs`, `tests/js/utils.test.mjs`（以及使用 `mountAlpine` 的测试文件）
- Modify: `Makefile:14-15`（`go test ./... -count=1`）

**Interfaces:**
- Produces:
  - `configschema.RegisterBlockForTest(t testing.TB, block ConfigBlockDescriptor)`（或在 `t.Cleanup` 还原注册表快照，确保任意测试顺序不污染全局注册表）。
  - `tests/js/helpers.mjs` 的 `mountAlpine(files, opts)` 支持多脚本文件、`Alpine.effect`、`Alpine.store` 及返回组件实例/stores。

- [ ] **Step 1: 解除 `configschema` 全局状态顺序依赖**
  - 在 `pkg/configschema/registry_block.go` 增加注册表清理/还原能力（或在测试用 `RegisterBlockForTest` 注册 `t.Cleanup` 恢复原切片），改造 `internal/service/config/seed_test.go:304`、`service_test.go:230`、`cmd/webui/api/config_schema_test.go:438`。
  - 删除 `seed_test.go` 中 3 份手写 22-key 硬编码列表重复测试，保留动态驱动的 `TestSeedCoversRegistry`、`TestSeedFillsMissingKeyOnExistingDB`、`TestSeedCoversNewlyRegisteredField`；删除 `cmd/webui/api/config_schema_test.go:146-163` 与 `service/ai/config_schema_test.go` 重复的 21-key 列表（按 `AGENTS.md` 不跨 service/API 重复同一完整键清单）。
  - 验证：`go test -shuffle=on -count=5 ./internal/service/config ./cmd/webui/api` 必须连续 5 次 PASS。

- [ ] **Step 2: 删除假通过/重复测试并抽取 `pkg/vlm` 契约测试**
  - 删除 `pkg/videoframe/extractor_test.go:153-166` 空转测试、`deps_inject_test.go`、`service/ai/change_test.go`、`cmd/webui/home_backup_test.go`、`tests/js/usehistory.test.mjs`、`ai/testhelpers_test.go` 中零调用 `frameLens`、`provider_adapter_test.go:147-149` 重复断言、`resolve_test.go:38-45` 死变量 `c2`。
  - 新建 `pkg/vlm/contract_test.go` 统一测试 OpenAI/Anthropic/Ollama 三家客户端的 HTTP 错误、空响应、缺模型、超时与坏 JSON，精简三份 `*_test.go`；将 `openai_test.go:354-469` 改为 table-driven 并解析 JSON 检查 `response_format`。

- [ ] **Step 3: 替换过拟合断言与升级 JS 测试脚手架**
  - `cmd/webui/api/file_detail_errors_test.go:41-83`：把误放的 tag 树测试移至 `tag_id_lookup_test.go`，断言改用防 N+1 上界（例如写入 20 个标签后查询数 `<= 4`，不随行数线性增长）而非死板 `!= 4`。
  - `cmd/webui/responsive_test.go:413-423`、`tests/js/header_motion.test.mjs:76`：删除守卫已删机制的断言（`!x-html`、`classToggles === 0`）。
  - `cmd/webui/api/ai_refine_test.go`、`internal/service/ai/refine_task_test.go`：将精确中文报错字符串相等改为 `HTTP 状态码` / `errors.Is(err, serr.*)` + `ok == false` + 非空 `msg` 契约断言。
  - `cmd/webui/pages_test.go`、`templates_test.go`：原 HTML 字符串扫描改为 `html.Parse` 属性断言。
  - 升级 `tests/js/helpers.mjs` 的 `mountAlpine` 支持多文件、`Alpine.store`、`Alpine.effect`，迁移手写 `vm.runInContext` 的核心测试文件并统一使用 `node:assert/strict`；更新 `Makefile:14-15` 为 `go test ./... -count=1`。

- [ ] **Step 4: 验证乱序与全量测试通过并提交**
  - Run: `go test -shuffle=on -count=1 ./... && make fe-test && make fe-check`
  - Expected: 全部 PASS。
  - Commit: `git commit -m "test: isolate global configschema registry, deduplicate vlm/config/js tests, and replace brittle assertions"`

---

### Task 8: 全仓注释清理（对齐 `AGENTS.md`）与版本/变更日志发布

**Files:**
- Modify: `internal/service/ai/{merge,recognize,config,migrate,status,review,service,prompt,parse,enqueue,refine_task,provider,vlm_adapter,frames}.go`
- Modify: `internal/repository/ai/{suggestion,task}.go`
- Modify: `internal/service/file/{repair,dirs}.go`
- Modify: `pkg/imghash/filter.go`, `pkg/storage/sqlite.go`, `pkg/configschema/{inputbox,rules}.go`
- Modify: `cmd/webui/main.go`, `cmd/webui/api/{ai,ai_events,api,file_detail,stats}.go`
- Modify: `cmd/webui/templates/partials/{search_form,sort_field,config_group,select_menu,tag_search}.html`
- Modify: `cmd/webui/static/css/components/{card,forms,workbench,table,buttons,tree,config}.css`, `cmd/webui/static/css/core/{variables,base}.css`
- Modify: `cmd/webui/static/js/core/{tree,utils,components,sidebar,stores,theme,events}.js`, `cmd/webui/static/js/pages/{config/main,file/detail,tag/main}.js`
- Modify: 含历史/过程痕迹注释的测试文件与 `scripts/check_frontend.sh:2,6`
- Modify: `internal/constant/version.go`, `cmd/webui/constant/version.go`, `docs/CHANGELOG.md`, `docs/CHANGELOG_webui.md`

**Interfaces:**
- Produces:
  - `CoreVersion = "0.17.12"`，`WebuiVersion = "6.7.6"`。
  - 零已知事实错误、零已删文件引用、零 `AGENTS.md` 禁用词（历史对比/过程痕迹）、注释精炼在 1–3 行。

- [ ] **Step 1: 清理所有事实错误、悬空引用与贴错位置的注释**
  - 修正/删除：`enqueue.go:49-51`、`ai/config.go:90-94`、`review.go:244,258`、`suggestion.go:14,199`、`task.go:124`、`recognize.go:21`、`prompt.go:12`、`parse.go:126-132`（将 `outputSnippet` 注释移回函数上方）、`stats.go:9`、`sort_field.html:7`、`search_form.html:3-4`、`detail.js:167,277,342`、`config/main.js:16-17`、`components.js:257,317`、`tree.js:12,194-195`、`stores.js:4-7`、`utils.js:12`、`table.css:50-51`、`buttons.css:92`、`tree.css:286`、`enqueue_test.go:355-356`、`ai_refine_test.go:206,297`、`wildcard_path_test.go:64`。

- [ ] **Step 2: 清除禁用历史对比与过程痕迹，压缩超长散文注释**
  - 清除所有历史对比/版本号/过程词（`before 0.14.1`、`before the gin migration`、`5.19.0 定档`、`不再`/`改为`/`原`/`沿用旧`/`裁决`/`brief-named`/`R3 binding`/`门`/`闸`、生产代码中点名具体测试函数 `provider.go:100`）。
  - 将 `internal/service/ai/`、`pkg/`、`cmd/webui/api/` 与前端核心文件里超过 3 行的散文注释（如 `merge.go:3-21`、`pkg/storage/sqlite.go:15-22`、`api/ai.go:19-38`、`ai_events.go:11-26`、`filter.go:30-43` 等）精炼为 1–3 行直述当前不变量的注释。

- [ ] **Step 3: 升级版本号与写入中英双语 Changelog**
  - `internal/constant/version.go`：`CoreVersion = "0.17.12"`；在 `docs/CHANGELOG.md` 顶部写入本轮 Core 变更（英文一行 + 中文一行，空行分隔）。
  - `cmd/webui/constant/version.go`：`WebuiVersion = "6.7.6"`；在 `docs/CHANGELOG_webui.md` 顶部写入本轮 WebUI 变更（英文一行 + 中文一行，空行分隔）。

- [ ] **Step 4: 全量门禁验收并提交**
  - Run: `go test -shuffle=on -count=1 ./... && make fe-test && make fe-check && make build && make build-webui`
  - Expected: 全部 PASS，二进制编译无错误。
  - Commit: `git commit -m "chore: clean stale/verbose comments and release core 0.17.12 and webui 6.7.6"`
