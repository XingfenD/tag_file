# 审计收口缺陷修复与分层泄漏 / 依赖错位 / 实体穿透治理 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 先修完 `fix/audit-cleanup` 审计发现的 4 个合并前阻塞缺陷与 Task 7/8 遗留测试/注释瑕疵，再系统性消除仓库中残留的分层泄漏（Service 直连 DB/SQL、`model` 混入查询、HTTP 层落盘与领域算法）、依赖顺序错位（`pkg/storage` 全局单例、`bootstrap` 先写版本后迁移、`configschema` 靠 `init()` 隐式导包）以及 Service 跨领域直插别人 Repository 的实体穿透问题。

**Architecture:** 分为 7 个可独立验证、逐任务提交的单元：Task 1–2 完成当前分支 4 个必修缺陷（`pkg/mediamime` `.webm` 红灯、`refineBatched` 状态机回归、前端 `tagfile:escape` 在 `x-html` 下的 `window` 监听器泄漏、`CHANGELOG` 事实反转）及 Task 7/8 遗漏收口；Task 3 消除 `pkg/storage` 全局句柄并修正 `bootstrap` 备份/迁移/版本落盘顺序；Task 4 统一 `taggroup` 仓储 not-found 契约并把 `internal/model/migration.go` 的 SQL 读写迁入独立 `internal/repository/migration`；Task 5 把 HTTP 层泄漏的文件上传写盘、视频可播判定、AI 建议装箱分页与配置 Schema 投影下沉至对应 Service/`pkg`；Task 6 把 `file`/`ai` 配置块从 `init()` 隐式注册改为显式导出并由 `config`/`app` 显式装配；Task 7 将 `export` SQL 下沉到 `internal/repository/export`、收口 `file`/`search`/`tag` Service 跨领域直调别人 Repo 的路径，并跑通全量门禁与版本/Changelog 收口。

**Tech Stack:** Go 1.25 + Gin + GORM（SQLite）+ Cobra、Alpine.js（vendor）、纯 CSS、Go `html/template`、Node.js `node:test`。

**Spec:** 本会话对 `fix/audit-cleanup` 的复审报告与分层/依赖/穿透审计结论 + `AGENTS.md`。

## Global Constraints

- 分支约束（`AGENTS.md`）：在非 `master` 分支作业（可继续在 `fix/audit-cleanup` 或新开 `refactor/layering-and-audit-polish`）；每次 `git commit` 前先执行 `git branch --show-current` 确认非 `master`。
- 不新增第三方 Go/JS 依赖；不引入前端构建链。
- 保持对外 CLI 子命令、HTTP 路由与 `{ok, msg, ...}` JSON 契约不变（除已确认 Bug 修复）。
- 务实边界：保留 `cmd/` 直接读取 `internal/model` 结构体与单库 SQLite 下 Service 间 `WithTx(*gorm.DB)` 事务透传，不强造冗余 DTO 拷贝层或重型 UnitOfWork。
- 注释遵循 `AGENTS.md`：只写当前不变量（1–3 行），严禁历史对比词（`不再/改为/原/之前/沿用`）与过程词（`门/闸/裁决/后续任务`）。
- 测试遵循 `AGENTS.md`：断言行为、状态、错误类型与解析后的 DOM/JSON；每个 Task 结束跑对应单测，最终通过 `go test -shuffle=on -count=2 ./...`、`make fe-test`、`make fe-check`、`make build`、`make build-webui`。
- 版本与变更日志策略：若与 `fix/audit-cleanup` 合并前直接追加，维持 `0.17.12` / `6.7.6` 并更新顶部条目；若另开后续 PR，则顺延升级 Core `0.17.13` / WebUI `6.7.7`。

## Review Focus

- **`.webm` 媒体分类跨平台确定性：** Go 1.25 内置 `.webm → audio/webm` 不得覆盖媒体兜底表；`pkg/mediamime.TypeByExtension("clip.webm")` 在 Linux/macOS/musl 下必须稳定返回 `"video/webm"`（Task 1）。
- **`refineBatched` 任一前置步骤失败不遗留 `"pending"`：** `renderPromptLibrary()` 返回错误时，`task.RefineStatus` 不得停留在 `"pending"`（Task 1）。
- **`/search` 反复重绘 `#query-builder` 零监听器泄漏：** 多次增删搜索条件触发 `x-html="builderHtml"` 后，`window` 上不得残留已销毁下拉组件的 `Escape` 监听器（Task 2）。
- **数据库迁移失败不提前推进 `core_version`：** `bootstrap.InitDBAt` 在打开或迁移数据库失败时，`.tagfile/core_version` 必须保持旧值，确保下次启动仍执行备份（Task 3）。
- **`config.Service` 不依赖隐式 `init()` 导包顺序：** 即使某测试或入口只 import `internal/service/config`（未 import `service/file` 或 `service/ai`），显式装配后仍能校验与播种全部配置块，且 `go test -count=2 -shuffle=on ./...` 零 panic（Task 2、Task 6）。

---

### Task 1: 修复 `mediamime` 红灯、`refineBatched` 状态机回归与 `CHANGELOG` 反转

**Files:**
- Modify: `pkg/mediamime/mime.go:1-42`
- Modify: `pkg/mediamime/mime_test.go:1-45`
- Modify: `internal/service/ai/refine.go:152-168`
- Modify: `internal/service/ai/refine_test.go`
- Modify: `docs/CHANGELOG.md:5-16`

**Interfaces:**
- Produces:
  - `mediamime.TypeByExtension(path string) string` 按 `fallback[ext] → mime.TypeByExtension(ext) → ext` 顺序解析。
  - `refineBatched` 在 `markRefinePending(task)` 之前执行 `renderPromptLibrary()`（或出错时调用 `s.failRefine(task, ...)`），保证终态失败任务绝不残留 `refine_status = "pending"`。

- [ ] **Step 1: 为 `refineBatched` 提示词构建失败编写失败测试**
  - `internal/service/ai/refine_test.go`：新增 `TestRefineBatched_PromptLibraryErrorDoesNotLeavePending`，在开启两阶段整理且阶段一产出原文后，制造标签库查询失败（如关闭/破坏测试用 tags 表或注入失败的 DB 场景），验证任务最终 `Status == TaskFailed` 且 `RefineStatus != "pending"`。
  - 确认现有 `pkg/mediamime/mime_test.go:35` 在当前代码上复现 FAIL（`clip.webm → audio/webm`）。

- [ ] **Step 2: 运行测试确认失败**
  - Run: `go test -count=1 ./pkg/mediamime && go test -count=1 ./internal/service/ai -run TestRefineBatched_PromptLibraryErrorDoesNotLeavePending`
  - Expected: 两者均 FAIL。

- [ ] **Step 3: 实现修复并更正 Changelog**
  - `pkg/mediamime/mime.go:31-42`：将 `if t, ok := fallback[ext]; ok { return t }` 移到 `mime.TypeByExtension(ext)` 之前；同步更新函数注释（与第 5 行包注释保持一致）及 `mime_test.go:11-12` 注释。
  - `internal/service/ai/refine.go:152-166`：将 `library, err := s.renderPromptLibrary()` 移至 `s.markRefinePending(task)` 之前（或在 `err != nil` 时返回 `s.failRefine(task, fmt.Errorf("构建整理提示词: %w", err))`）。
  - `docs/CHANGELOG.md:9-10`：将 Ollama 两阶段描述更正为英文 `Ollama omits forced JSON during stage-1 vision recognition when two-stage refine is enabled`、中文 `开启两阶段整理时，Ollama 在阶段一识图不再强制 JSON（阶段二纯文本整理仍强制 JSON）`，并补提 CLI `tag list` 分类列预加载修复。

- [ ] **Step 4: 验证并提交**
  - Run: `go test -shuffle=on -count=1 ./pkg/mediamime ./internal/service/ai`
  - Expected: 全部 PASS。
  - Commit: `git commit -m "fix(mediamime,ai): prioritize media fallback MIME, fix refine pending leak, and correct changelog"`

---

### Task 2: 修复前端 `tagfile:escape` 监听器泄漏并清完 Task 7/8 遗漏瑕疵

**Files:**
- Modify: `cmd/webui/static/js/core/components.js:65-95,315-335`
- Modify: `cmd/webui/templates/partials/select_menu.html:12-18`
- Modify: `cmd/webui/static/js/core/stores.js:230-238`
- Modify: `cmd/webui/static/js/core/utils.js:185-215,390-396`
- Modify: `cmd/webui/static/js/core/events.js:12-16`
- Modify: `cmd/webui/static/js/core/tree.js:1-12,493-498`
- Modify: `cmd/webui/static/js/pages/config/main.js:1-20,225-232,285-290,535-546`
- Modify: `cmd/webui/static/js/pages/file/detail.js:8-15`
- Modify: `cmd/webui/static/js/pages/tag/main.js:420-428`
- Modify: `cmd/webui/templates/partials/sort_field.html:5-9`
- Modify: `cmd/webui/templates/partials/search_form.html:3-7`
- Modify: `cmd/webui/templates/tag.html:39`
- Modify: `cmd/webui/static/css/components/config.css:154-162`
- Modify: `cmd/webui/static/css/components/forms.css:40-55`
- Modify: `cmd/webui/static/css/core/variables.css:70-75`
- Modify: `pkg/configschema/registry_block_test.go`
- Modify: `pkg/configschema/rules.go:160-170`（删死 `{{k}}` 循环）
- Modify: `internal/repository/ai/task.go:125-145`（删外层重复 `file_id IN ?`）
- Modify: `cmd/webui/api/config_schema_test.go:328-333,387-392`
- Modify: `tests/js/helpers.mjs:45-60`
- Modify: `tests/js/autocomplete.test.mjs:90-115`
- Modify: `pkg/imghash/imghash_test.go:148-170`, `internal/service/file/repair_test.go:12-16`, `internal/service/ai/delete_test.go:70-75`, `tests/js/paged.test.mjs:118-122`, `internal/service/ai/{enqueue,recognize,vlm_adapter,frames}.go`

**Interfaces:**
- Produces:
  - `tagSearch` 与 `selectMenu` 不再在每个组件实例 `init()` 中向 `window` 注册监听器（彻底消除 `x-html` 反复挂载泄漏）；`Esc` 关闭统一由宿主模板 `@keydown.escape.window="close()"` 或 `stores.js` 对当前可见 `.dropdown.active` 根元素派发局部非全局事件处理。
  - `pkg/configschema/registry_block_test.go` 全部使用 `RegisterBlockForTest`，支持 `go test -count=2 ./pkg/configschema`。
  - `tests/js/helpers.mjs` 保留并转发 `stubs.document.addEventListener`，`autocomplete.test.mjs` 迁移至 `mountAlpine`。

- [ ] **Step 1: 编写失败测试（监听器零泄漏 + `registry_block_test` 可重复执行）**
  - `tests/js/autocomplete.test.mjs` 或 `tests/js/selectmenu.test.mjs`：新增测试，反复创建 5 个 `tagSearch` 和 5 个 `selectMenu` 实例而不调用 `destroy()`（模拟 `x-html` 替换），断言 `window.addEventListener` 监听计数为 `0`。
  - 验证 `go test -count=2 ./pkg/configschema` 当前 FAIL（重复 `RegisterBlock` panic）。

- [ ] **Step 2: 实现前端监听器修复、测试收口与注释清理**
  - `cmd/webui/static/js/core/components.js` + `partials/select_menu.html` + `core/stores.js`：
    - 移除 `tagSearch.init`/`destroy` 和 `selectMenu.init`/`destroy` 中全部 `window.addEventListener('tagfile:escape', ...)` 绑定及重复的 `var self = this;`；移除 `partials/select_menu.html:15` 的 `@keydown.escape.window="close()"`（避免 `x-html` 替换时留下孤儿 window 监听）。
    - `stores.js` 保留全局唯一的 `document` `keydown` `Escape` 监听：不再 `dispatchEvent('tagfile:escape')`，改为查询当前仍挂载在 DOM 中的活跃下拉宿主（`document.querySelectorAll('.dropdown.active, .select-menu-panel')` 向上取最近的 `[x-data]`，若 `Alpine.$data(host)` 存在 `close` 函数则调用 `close()`），实现全站仅 1 个全局监听、100% 免疫 `x-html` 泄漏。
  - `pkg/configschema/registry_block_test.go`：将全部 `RegisterBlock` 改为 `RegisterBlockForTest(t, ...)`；删 `pkg/configschema/rules.go:164-166` 死循环；删 `internal/repository/ai/task.go:132` 冗余外层 `Where("file_id IN ?", fileIDs)`。
  - `tests/js/helpers.mjs:51`：若 `stubs.document && stubs.document.addEventListener` 存在，非 `alpine:init` 事件透传给它；迁移 `tests/js/autocomplete.test.mjs:93-107` 到 `mountAlpine`。
  - 清理 Task 8 遗漏注释与死参数：
    - `sort_field.html:7`（`files.html` → `file.html`）、`search_form.html:5`（同步 `@click.prevent`）、`tag.html:39`（删 `"Global" 1`）。
    - `utils.js:188-190`（把 `reportAiFailures` 注释移回函数上方；精简 L390-395 去掉 `防闪烁闸` 与过期 SSE 保活说法）、`events.js:14`（改为取最小间隔）、`tree.js:495`（改为单次 600ms 复查）、`config/main.js:1-17,229,287,536,544`（删矛盾占位行与已删 schema 特性注释、`本地保存门`）、`detail.js:10-12`（去 `防闪烁闸`）、`tag/main.js:424`（去历史对比）。
    - `config.css:155-156`（删孤儿注释）、`forms.css:42,50-53`、`variables.css:70-74`、`api/config_schema_test.go:330,389`、`imghash_test.go:149,167`、`repair_test.go:14`、`delete_test.go:72`、`paged.test.mjs:120`、`enqueue.go:49-51`、`recognize.go:116`、`vlm_adapter.go:40`、`frames.go:51`。

- [ ] **Step 3: 验证并提交**
  - Run: `go test -shuffle=on -count=2 ./... && make fe-test && make fe-check`
  - Expected: 全部 PASS（包括 `-count=2` 与 `pkg/mediamime`）。
  - Commit: `git commit -m "fix(webui,tests): eliminate x-html escape listener leak, make configschema tests repeatable, and finish comment cleanup"`

---

### Task 3: 淘汰 `pkg/storage` 全局单例并修正 `bootstrap` 备份/迁移/版本落盘顺序

**Files:**
- Modify: `pkg/storage/sqlite.go`（移除包级 `var db *gorm.DB`、`InitDB`、`GetDB`，保留纯函数 `Open(dbPath string) (*gorm.DB, error)`）
- Modify: `pkg/storage/sqlite_test.go`
- Modify: `internal/bootstrap/init.go`
- Modify: `internal/bootstrap/init_test.go`
- Modify: `cmd/cli/main.go`
- Modify: `cmd/webui/main.go`

**Interfaces:**
- Produces:
  - `bootstrap.InitDB() (*gorm.DB, error)`
  - `bootstrap.InitDBAt(dbPath string) (*gorm.DB, error)`
  - 执行顺序严格为：① 若存在旧版本且 `dbPath` 存在则先备份 DB → ② `db, err := storage.Open(dbPath)` → ③ `model.Migrate(db)` → ④ 全部成功后再写入 `.tagfile/core_version`。
  - `pkg/storage` 不再持有任何进程级可变全局状态。

- [ ] **Step 1: 编写失败测试**
  - `internal/bootstrap/init_test.go`：
    - 更新现有用例接收 `db, err := bootstrap.InitDBAt(dbPath)` 并验证返回非空可用 `*gorm.DB`。
    - 新增 `TestInitDBAt_DoesNotBumpVersionWhenOpenOrMigrateFails`：写入旧版本 `core_version`（如 `"0.16.0"`）并将 `dbPath` 设为目录（使 `storage.Open` 失败），验证 `InitDBAt` 返回错误且 `core_version` 仍保持 `"0.16.0"`。
    - 新增 `TestInitDBAt_MissingDBFileWithOldVersionDoesNotFailBackup`：仅存在旧 `core_version` 但无 `.db` 文件时，`InitDBAt` 正常建库并写入当前版本，不因 `os.Open(dbPath)` ENOENT 报错。

- [ ] **Step 2: 运行测试确认失败**
  - Run: `go test -count=1 ./internal/bootstrap`
  - Expected: 编译/测试 FAIL。

- [ ] **Step 3: 实现重构**
  - `internal/bootstrap/init.go`：拆出 `backupDBIfNeeded(dbPath string) (needsWrite bool, err error)`（仅在旧库文件实际存在时执行备份，不写 `core_version`）与 `writeVersionFile(dbPath string) error`；`InitDBAt` 按「备份 → `storage.Open` → `model.Migrate` → 写 `core_version`」执行并返回 `(db, nil)`，任一步失败关闭已打开的句柄并返回错误。
  - `cmd/cli/main.go` & `cmd/webui/main.go`：移除 `pkg/storage` 导入，直接使用 `db, err := bootstrap.InitDB()` / `bootstrap.InitDBAt(dbPath)` 传给 `app.New(db, ...)`。
  - `pkg/storage/sqlite.go` & `sqlite_test.go`：删除全局 `db`、`InitDB`、`GetDB` 及其全局测试，保留 `Open` 的 WAL 与 `busy_timeout` 测试。

- [ ] **Step 4: 验证并提交**
  - Run: `go test -shuffle=on -count=1 ./pkg/storage ./internal/bootstrap ./cmd/cli/... ./cmd/webui/...`
  - Expected: 全部 PASS。
  - Commit: `git commit -m "refactor(bootstrap,storage): return *gorm.DB from InitDBAt, drop global db, and write core_version after migrate"`

---

### Task 4: 统一 `taggroup` Not-Found 契约并将 `model/migration.go` 查询迁出实体层

**Files:**
- Modify: `internal/repository/taggroup/group.go:101-126`
- Modify: `internal/service/file/group.go:1-20,245-265`
- Modify: `internal/service/file/tag.go:65-95`
- Create: `internal/repository/migration/repo.go`
- Create: `internal/repository/migration/repo_test.go`
- Modify: `internal/model/migration.go`（仅保留 `DataMigration` 实体定义，移除 `gorm.io/gorm` / `clause` 及查询方法）
- Modify: `internal/service/file/repair.go`
- Modify: `internal/service/ai/migrate.go`
- Test: `internal/service/file/group_test.go`, `internal/service/file/repair_test.go`, `internal/service/ai/migrate_test.go`

**Interfaces:**
- Produces:
  - `taggroup.Repository` 的 `FindDefaultGroup`、`FindGroupByID`、`FindGroupByName` 统一遵循全仓仓储契约：未找到返回 `(nil, nil)`，真 DB 错误返回 `(nil, err)`。
  - `internal/repository/migration` 提供 `Applied(tx *gorm.DB, id string) (bool, error)` 与 `Mark(tx *gorm.DB, id string) error`（供 `file.RepairFileTypes` 与 `ai.MigrateFrameIntervalStorage` 在各自事务内调用）。
  - `internal/model/migration.go` 仅含纯结构体 `DataMigration`（不再 import `gorm.io/gorm/clause` 或执行查询）。

- [ ] **Step 1: 编写失败测试**
  - `internal/service/file/group_test.go`：验证调用 `FindGroupByName` / `FindGroupByID` / `FindDefaultGroup` 查询不存在记录时返回 `(nil, nil)`，且 `file.Service.DeleteGroup` / `RenameGroup` / `TagFileByGroupName` 在 DB 故障时不把真错误伪装成 `serr.NotFound`。
  - `internal/repository/migration/repo_test.go`：测试 `Applied` / `Mark` 的首次未应用、标记后已应用、重复标记幂等不报错。

- [ ] **Step 2: 运行测试确认失败**
  - Run: `go test -count=1 ./internal/repository/migration ./internal/service/file`
  - Expected: FAIL。

- [ ] **Step 3: 实现统一契约与迁移仓储抽离**
  - `internal/repository/taggroup/group.go:101-126`：3 个 `Find*` 方法对 `errors.Is(err, gorm.ErrRecordNotFound)` 返回 `(nil, nil)`。
  - `internal/service/file/group.go` & `tag.go`：移除对 `gorm.ErrRecordNotFound` 的直接判断；所有 `FindGroupByID`/`FindGroupByName`/`FindDefaultGroup` 调用统一按 `if err != nil { return ... }` 与 `if group == nil { return serr.NotFoundf(...) }` 分流，避免把真实 DB 错误吞成 404。
  - 新建 `internal/repository/migration/repo.go` 实现 `Applied` / `Mark`；精简 `internal/model/migration.go` 只保留 `type DataMigration struct`；更新 `internal/service/file/repair.go` 与 `internal/service/ai/migrate.go` 改调 `repoMigration.Applied` / `repoMigration.Mark`。

- [ ] **Step 4: 验证并提交**
  - Run: `go test -shuffle=on -count=1 ./internal/repository/... ./internal/service/file ./internal/service/ai`
  - Expected: 全部 PASS。
  - Commit: `git commit -m "refactor(repo,model): align taggroup not-found contract to (nil, nil) and move migration queries out of internal/model"`

---

### Task 5: 下沉 HTTP 层泄漏的文件 IO、MIME 白名单、建议装箱与配置 Schema 投影

**Files:**
- Modify: `pkg/mediamime/mime.go`, `pkg/mediamime/mime_test.go`
- Modify: `internal/service/file/import.go`, `internal/service/file/service.go`, `internal/service/file/import_workspace_test.go`
- Modify: `internal/service/ai/query.go`（或新建 `internal/service/ai/pagination.go`）, `internal/service/ai/refine_task.go`
- Modify: `internal/service/config/service.go`（新增 `SchemaView()` 输出带脱敏/必填/校验规则的结构化视图）, `internal/service/config/service_test.go`
- Modify: `cmd/webui/api/file_detail.go`（移除 `"os"` 导入与 `playableVideoTypes`）
- Modify: `cmd/webui/api/ai.go`（移除 `packSuggestionFiles`、`rawSourceID`）
- Modify: `cmd/webui/api/config.go`（移除 `buildSchemaInputBox` 与手动 `BlockOf` 预过滤，直接调 `ConfigSvc.SchemaView()` / `ConfigSvc.SetGroup`）
- Test: `cmd/webui/api/{ai_suggestions_test,config_schema_test,workspace_paths_test}.go`

**Interfaces:**
- Produces:
  - `mediamime.IsPlayableVideo(mimeType string) bool`（集中管理浏览器可播视频 MIME 白名单：`video/mp4`、`video/webm`、`video/ogg`、`video/quicktime`）。
  - `file.Service.ImportUploaded(filename string, r io.Reader) (*model.File, error)`（在工作区内 `O_EXCL` 落盘、已存在返回 `serr.Conflictf`、失败自动清理孤儿文件并建索引）与 `file.Service.ResolveAbsPath(storedPath string) string`。
  - `ai.Service.ListPendingSuggestionsGrouped(page, budget int)`（或 `ai.PackSuggestionGroups` + `ai.RawSourceID(task)` 导出供 HTTP 层复用）。
  - `config.Service.SchemaView() ([]SchemaBlockView, error)` 与 `config.Service.SetGroup`（校验失败包装为 `serr.Invalid` 或保持 `ValidationErrors`，并允许传入仅含该分组键的清洗表或直接过滤路由参数 `group` 后交给 `SetGroup`）。

- [ ] **Step 1: 为下沉后的领域方法编写单元测试**
  - `pkg/mediamime/mime_test.go`：新增 `TestIsPlayableVideo`（覆盖 `video/mp4`、`video/webm`、`video/x-matroska`、`image/jpeg`）。
  - `internal/service/file/import_workspace_test.go`：新增 `TestImportUploaded_StagesIndexesAndCleansUpOnConflictOrError`（验证正常上传入库、同名返回 `serr.Conflict`、入库失败清理磁盘孤儿文件）。
  - `internal/service/config/service_test.go`：新增 `TestSchemaView_MasksSecretsAndReportsRequired`。

- [ ] **Step 2: 运行新测试确认失败**
  - Run: `go test -count=1 ./pkg/mediamime ./internal/service/file ./internal/service/config`
  - Expected: 编译/测试 FAIL。

- [ ] **Step 3: 下沉实现并瘦身 HTTP Handler**
  - `pkg/mediamime/mime.go`：新增 `IsPlayableVideo(mimeType string) bool`；`cmd/webui/api/file_detail.go` 删除本地 `playableVideoTypes`/`isPlayableVideo`，改调 `mediamime.IsPlayableVideo`。
  - `internal/service/file/import.go` & `service.go`：新增 `ImportUploaded(filename string, r io.Reader)` 与 `ResolveAbsPath(storedPath string)`；`cmd/webui/api/file_detail.go` 删除 `"os"` 导入，`HandleImportFile` 直接调 `rt.FileSvc.ImportUploaded(header.Filename, upload)`，`HandleFileRaw` 直接调 `rt.FileSvc.ResolveAbsPath(f.FilePath)`。
  - `internal/service/ai/`：将 `rawSourceID` 导出为 `ai.RawSourceID(task *model.AITask) uint`，将 `packSuggestionFiles` 下沉到 `internal/service/ai/`；`cmd/webui/api/ai.go` 改为纯 DTO 转换与响应编排。
  - `internal/service/config/service.go`：把 `buildSchemaInputBox` 脱敏/必填探测/规则投影下沉为 `SchemaView()`；`cmd/webui/api/config.go` 不再直接 import `pkg/configschema`，仅负责 HTTP 参数解析和响应映射（删 `group` 表单路由键后把其余键值交给 `ConfigSvc.SetGroup`，使服务层“未知键校验”重新可达）。

- [ ] **Step 4: 验证并提交**
  - Run: `go test -shuffle=on -count=1 ./pkg/mediamime ./internal/service/... ./cmd/webui/api/...`
  - Expected: 全部 PASS；`grep '"os"' cmd/webui/api/file_detail.go` 与 `grep 'pkg/configschema' cmd/webui/api/config.go` 均无命中。
  - Commit: `git commit -m "refactor(webui,service): push upload IO, playable MIME, suggestion packing, and config schema projection down to service/pkg"`

---

### Task 6: 消除 `configschema` 的 `init()` 隐式导包顺序依赖

**Files:**
- Modify: `pkg/configschema/registry_block.go`（新增可显式实例化的 `Registry` 或幂等 `EnsureBlocks(...ConfigBlockDescriptor)`，同时保持 `RegisterBlock` 兼容测试）
- Modify: `internal/service/file/config_schema.go`（导出 `ConfigBlock() configschema.ConfigBlockDescriptor`，移除 `func init()`）
- Modify: `internal/service/ai/config_schema.go`（导出 `ConfigBlock() configschema.ConfigBlockDescriptor`，移除 `func init()`）
- Modify: `internal/service/config/service.go` & `seed.go`（`Service` 显式持有/接收 `*configschema.Registry` 或显式注册的块集合，默认使用组合根传入的注册表）
- Modify: `internal/app/app.go`（`app.New` 显式装配 `file.ConfigBlock()` 与 `ai.ConfigBlock()` 传给 `configSvc.NewService`）
- Modify: 受影响的 `config` / `ai` / `api` 测试文件（`seed_test.go`、`service_test.go`、`config_schema_test.go` 等）

**Interfaces:**
- Produces:
  - `file.ConfigBlock() configschema.ConfigBlockDescriptor`
  - `ai.ConfigBlock() configschema.ConfigBlockDescriptor`
  - `configschema.NewRegistry(blocks ...ConfigBlockDescriptor) *configschema.Registry`（提供 `All()`、`BlockOf(id)`、`FieldOf(key)`、`RegisterBlock(b)`，完全实例隔离，测试无需再改进程级全局变量）。
  - `configSvc.NewService(configRepo *repoConfig.Repository, reg *configschema.Registry) *Service`。

- [ ] **Step 1: 编写实例隔离注册表测试**
  - `pkg/configschema/registry_block_test.go`：新增 `TestRegistry_IsolatedInstances`，验证两个独立 `NewRegistry(...)` 互不干扰，且无需 `t.Cleanup` 还原全局状态。
  - `internal/service/config/seed_test.go`：验证仅用显式传入的 `configschema.NewRegistry(file.ConfigBlock(), ai.ConfigBlock())` 即可独立完成 `SeedDefaults()` 与 `SetGroup()`，零隐式 `init()` 副作用。

- [ ] **Step 2: 运行测试确认失败**
  - Run: `go test -count=1 ./pkg/configschema ./internal/service/config`
  - Expected: 编译/测试 FAIL。

- [ ] **Step 3: 消除 `init()` 并改为组合根显式装配**
  - `pkg/configschema/registry_block.go`：抽出 `type Registry struct` 与 `NewRegistry(blocks ...ConfigBlockDescriptor) *Registry`；将 `All`/`BlockOf`/`FieldOf`/`RegisterBlock` 实现为 `*Registry` 方法（若无外部调用全局函数，可直接淘汰全局 `blkBlocks`/`blkFields` 与 `RegisterBlockForTest` 补丁）。
  - `internal/service/file/config_schema.go` & `internal/service/ai/config_schema.go`：去掉 `func init()`，改为导出纯函数 `ConfigBlock() configschema.ConfigBlockDescriptor`。
  - `internal/service/config/service.go` & `seed.go`：`Service` 持有 `reg *configschema.Registry`，`SeedDefaults` / `SetGroup` / `Set` / `SchemaView` 全部从 `s.reg` 读取。
  - `internal/app/app.go`：`reg := configschema.NewRegistry(fileSvc.ConfigBlock(), ai.ConfigBlock())`，传入 `configSvc.NewService(configRepo, reg)`；同步更新相关单测。

- [ ] **Step 4: 验证并提交**
  - Run: `go test -shuffle=on -count=2 ./...`
  - Expected: 全部 PASS；`grep -rn 'func init()' internal/` 返回 0 命中。
  - Commit: `git commit -m "refactor(configschema,app): replace init() global block registration with explicit Registry injection"`

---

### Task 7: `export` 下沉仓储层、收口 Service 跨领域穿透、全量门禁与发布收尾

**Files:**
- Create: `internal/repository/export/repo.go`
- Create: `internal/repository/export/repo_test.go`
- Modify: `internal/service/export/service.go`（移除 `*gorm.DB` 与 `database/sql` 导入，改调 `exportRepo`）
- Modify: `internal/service/file/service.go`, `internal/service/file/scan.go`, `internal/service/file/tree.go`（读 `scan_exclude` 改走 `configSvc.Get` 而非直持 `configRepo`）
- Modify: `internal/service/tag/service.go`（按 ID/名称查分类改走 `categorySvc` 而非直持 `categoryRepo`；若事务内需要 `WithTx`，为 `category.Service` 补薄 `WithTx`）
- Modify: `internal/service/search/service.go`（展开标签名及后代改走 `tagSvc`，不再直持 `tagRepo`）
- Modify: `internal/app/app.go`（更新装配图：`exportRepo`、`fileSvc` 接 `configS`、`tagSvc` 接 `categoryS`、`searchSvc` 接 `tagS`）
- Modify: 对应服务单测、`docs/CHANGELOG.md`、`docs/CHANGELOG_webui.md`（若独立版本流则同步 `internal/constant/version.go` 与 `cmd/webui/constant/version.go`）

**Interfaces:**
- Produces:
  - `internal/repository/export.Repository`：`TableNames() ([]string, error)`、`CreateTableSQL(name string) (string, error)`、`DumpTableRows(name string, fn func(cols []string, vals []any) error) error`（在单个只读快照事务中读取表结构与行数据，顺带修复原先无快照事务的竞态）。
  - `export.NewService(exportRepo *repoExport.Repository) *Service`（零 `gorm.io/gorm` / `database/sql` 导入）。
  - `service/file` 不再 import `internal/repository/config`；`service/tag` 不再 import `internal/repository/category`；`service/search` 不再 import `internal/repository/tag`。

- [ ] **Step 1: 为 `internal/repository/export` 编写单元测试**
  - `internal/repository/export/repo_test.go`：验证列出非 `sqlite_*` 表、返回建表 DDL、遍历行数据与快照一致性，且顺带验证 `export.Service.ExportToSQL` 正确转义带单引号字符串（修复原先 `formatValue` `default` 分支未转义单引号的边界）。

- [ ] **Step 2: 运行测试确认失败**
  - Run: `go test -count=1 ./internal/repository/export ./internal/service/export`
  - Expected: 编译/测试 FAIL。

- [ ] **Step 3: 实现 `export` 仓储拆分与 Service 跨领域依赖收口**
  - 新建 `internal/repository/export/repo.go` 接管 `sqlite_master` 与表数据读取；`internal/service/export/service.go` 只负责 SQL 格式化输出并去掉 `gorm`/`database/sql` 导入（同步修复 `formatValue` 对 `time.Time` 与 `default` 字符串的单引号转义）。
  - 收口 Service 跨领域穿透：
    - `service/file`：将 `configRepo` 字段替换为 `configSvc *configSvc.Service`，`loadExcludePatterns` 改为调 `s.configSvc.Get("scan_exclude")`。
    - `service/tag`：将 `categoryRepo` 替换为 `categorySvc *categorySvc.Service`（调用 `FindByID` / `FindByName`）。
    - `service/search`：在 `tag.Service` 暴露 `ResolveNameWithDescendants(name string) ([]uint, error)`，`search.Service` 移除 `tagRepo` 直接依赖。
  - 更新 `internal/app/app.go` 与各测试构造函数调用。

- [ ] **Step 4: 更新 Changelog（与版本号，如新版本）并跑全量门禁**
  - 更新 `docs/CHANGELOG.md` 与 `docs/CHANGELOG_webui.md`（遵循 `AGENTS.md`：英文一行紧接中文一行）。
  - Run: `go test -shuffle=on -count=2 ./... && make fe-test && make fe-check && make build && make build-webui`
  - Expected: 全部 PASS，且 `go list -f '{{.ImportPath}} => {{.Imports}}' ./internal/service/...` 确认：
    - `service/export`、`service/search`、`service/category`、`service/config` 均无 `gorm.io/gorm` 导入；
    - `service/file` 不再导入 `repository/config`；
    - `service/tag` 不再导入 `repository/category`；
    - `service/search` 不再导入 `repository/tag`；
    - `cmd/webui/api/file_detail.go` 无 `os` 导入、`cmd/webui/api/config.go` 无 `pkg/configschema` 导入；
    - `internal/` 下 0 个 `func init()`。
  - Commit: `git commit -m "refactor(core,export): move export SQL into repository, enforce service-to-service boundaries, and update changelogs"`
