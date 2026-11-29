# 代码结构重构、冗余清理与注释治理 Implementation Plan

> 目标：消除前后端重复样板与冗余薄封装，收敛 `internal/repository/` 过度碎片化，替换源码正则/占位符过拟合测试，修正错误及过时注释，收敛启动期历史迁移机制，并拆分过大的 `cmd/webui/api/file.go`。全过程除 `DELETE /api/tags/values` 去掉无效 `:id` 路径参数外，不改变对外业务行为。

## 范围与分支约定

- 建议开发分支：`chore/refactor-structure-and-comments`（提交前按 `AGENTS.md` 确认当前不在 `master` 上）
- 覆盖清单：
  - **冗余代码与重复逻辑**：`api.go` 响应与参数解析 helper、`file.go` 目录树单次遍历、`ai` provider 封装内联与 `pkg/vlm` 公共发送骨架、`DELETE /api/tags/values` 路由收口
  - **过拟合与碎片化**：`repository/` 微文件按职责合并、前端源码正则与 `__QB*__` 原型过拟合测试替换
  - **冗余包装**：删除 `handlers/renderer.go` 与 `service/ai/change.go`
  - **注释与结构重构**：修正错误/过时注释、精简历史对比式注释、收敛 `migrate.go` / `repair.go` 启动期迁移、拆分 `cmd/webui/api/file.go`
- 通用门禁（每完成一个 Task 运行）：
  ```bash
  go build ./... && go vet ./... && go test ./... -count=1
  bash scripts/check_frontend.sh
  node --test tests/js/*.test.mjs
  ```

## Task 1：修正错误/过时注释并精简历史对比式注释

先完成零行为风险（或仅增强错误链）的注释治理，统一清理与代码事实冲突或停留在旧架构的描述。

- 改动文件：
  - `cmd/cli/layering_test.go`（L14–15）：
    - 将 `const repoImport = "github.com/XingfenD/tag_file/internal/" + "repository"` 改为普通字符串字面量，删除错误注释 The literal is built at runtime so this guard file never trips its own scan（`parser.ImportsOnly` 不扫描 const）。
  - `internal/service/ai/vlm_adapter.go`（L25–43）：
    - 为 `wrapProviderError` 的 `vlm.ErrMissingModel`、`vlm.ErrMissingBaseURL`、`vlm.ErrEmptyResponse` 和 `*vlm.HTTPStatusError` 四个分支补齐 `%w` 包装，使 `errors.Is`/`errors.As` 与注释承诺一致；在 `internal/service/ai/provider_adapter_test.go` 补充 `errors.Is`/`errors.As` 断言。
  - `cmd/webui/api/api.go`（L3, L183）与 `cmd/webui/api/category.go`（L33）：
    - 删除旧 SSR 时代遗留的「供 page handlers 直接调用的 typed Go 函数」过时注释。
  - 精简「不再…… / 由……改为……」类历史对比注释（只保留当前不变量，移除 diff 叙述）：
    - CSS：`cmd/webui/static/css/core/variables.css:20`、`core/icons.css:10`、`components/forms.css:150`、`components/tags.css:49,66`、`components/tree.css:41`、`components/workbench.css:99`
    - JS：`cmd/webui/static/js/core/stores.js:21,90`、`core/utils.js:91,118`、`pages/config/main.js:157`
    - 模板与测试：`cmd/webui/templates/search.html:34`、`templates/tag.html:102`、`cmd/webui/home_route_test.go:14`
- 验收标准：
  - `provider_adapter_test.go` 验证 `wrapProviderError` 所有错误分支均可被 `errors.Is` / `errors.As` 解包。
  - 通用门禁全绿。
- 建议提交：`docs(core,webui): fix inaccurate/stale comments and preserve error wrapping in vlm adapter`

## Task 2：清理冗余薄包装与抽取 pkg/vlm 公共请求骨架

移除仅做单行透传的无意义文件和重复结构体字段，消除 `pkg/vlm` 三个 provider 的重复传输样板。

- 改动文件：
  - WebUI 渲染器去重：
    - 删除 `cmd/webui/handlers/renderer.go`（22 行）。
    - 修改 `cmd/webui/handlers/handlers.go`（L31–41, L74）：移除 `Server.renderer` 字段，在 `Render()` 中直接调用 `c.Render(200, render.HTML{Template: tmpl, Data: data})`。
  - AI 服务层薄封装合并：
    - 删除 `internal/service/ai/change.go`（17 行），将 `SubscribeChange()` 与 `notifyChange()` 迁入 `internal/service/ai/service.go`。
    - 删除 `internal/service/ai/openai.go`（21 行）、`anthropic.go`（17 行）、`ollama.go`（15 行）；将 `&providerClient{provider: ..., inner: vlm.New*(...)}` 直接内联到 `internal/service/ai/provider.go` 的 `providerRegistry` 中（如测试仍需按名构造，保留最小包内 helper 或改用 `buildClient`）。
  - `pkg/vlm` 公共骨架抽取：
    - 在 `pkg/vlm/vlm.go` 新增公共辅助方法（如 `completeJSON(ctx, cfg, baseURL, model, path, payload, headers, provider, reply)`），统一承接空 model/baseURL 校验、`json.Marshal` 包装 `OpEncode`、`context.WithTimeout`、`postJSON` 与 `decodeJSON`。
    - 重构 `pkg/vlm/openai.go`、`pkg/vlm/anthropic.go`、`pkg/vlm/ollama.go`，各文件仅保留自身请求体拼装、Header 设置和响应内容提取逻辑。
- 验收标准：
  - 删除 5 个冗余薄文件：`renderer.go`、`change.go`、`ai/openai.go`、`ai/anthropic.go`、`ai/ollama.go`。
  - `pkg/vlm` 下 `openai_test.go`、`anthropic_test.go`、`ollama_test.go` 及 `internal/service/ai/...` 全部通过且错误类型不变。
- 建议提交：`refactor(webui,ai,vlm): remove thin wrapper files and deduplicate VLM JSON transport`

## Task 3：WebUI API 层去重、file.go 按子域拆分与无效路由参数收口

统一 API 层响应与参数解析样板，合并文件树重复遍历，拆分 714 行的 `file.go`，并修正 `DELETE /api/tags/values/:id` 假路径参数。

- 改动文件：
  - `cmd/webui/api/api.go`：
    - 保留 `respondStatus` 作为底层实现，将 `respond(c, msg, msgType, extra...)` 重构为语义明确的 `respondOK(c, msg, extra...)` 与 `respondErr(c, msg, extra...)`（同步更新 `cmd/webui/api/*.go` 全部调用点）。
    - 新增 `parseUintParam(c, name, errMsg)`、`parseUintForm(c, name, errMsg)`、`parseUintQuery(c, name)` 等参数解析 helper，替换 `api/` 下 27 处重复的 `strconv.ParseUint` / `strconv.Atoi` 样板。
    - L87：`tags.DELETE("/values/:id", rt.HandleRemoveTagValue)` 改为 `tags.DELETE("/values", rt.HandleRemoveTagValue)`。
  - `cmd/webui/api/tag.go`（L287–301）、`cmd/webui/static/js/pages/tag/main.js`（L498）、`cmd/webui/api/routes_smoke_test.go`（L68）、`cmd/webui/api/delete_params_test.go`（L43, L64）及 `AGENTS.md`：
    - 同步将 `DELETE /api/tags/values/0?...` 更新为 `DELETE /api/tags/values?...`。
  - 拆分 `cmd/webui/api/file.go`（714 行）为 4 个职责单一的文件（同属 `package api`，不改任何导出方法名）：
    - `cmd/webui/api/file_tree.go`：`FileTreeNode`、`HandleFileTree`、`HandleListDirs`、`HandleExpandDir`、`convertTreeNodes`；合并 `computeDirTagCnt` 与 `computeDirCounts` 为单次后序遍历（一次计算 TagCnt、FileCount、DoneCount）。
    - `cmd/webui/api/file_detail.go`：`HandleFileDetail`、`HandleFileRaw`、`HandleFileRandom`、`HandleScanFiles`、`HandleImportFile`、`HandleFileDone`、`HandleRenameFile` 及 `wildcardPathParam`、`parseIDList`、`isPlayableVideo`。
    - `cmd/webui/api/file_tag.go`：`HandleTagFile`、`HandleUntagFile`、`HandleUpdateTagValue`。
    - `cmd/webui/api/file_group.go`：`HandleFileGroups`、`HandleAddGroup`、`HandleRemoveGroup`、`HandleRenameGroup`。
    - 删除原 `cmd/webui/api/file.go`。
- 验收标准：
  - `cmd/webui/api/` 内单文件行数均控制在 ~250 行以内；目录树聚合仅遍历一次。
  - `go test ./cmd/webui/... -v` 与 `bash scripts/check_frontend.sh`、`node --test tests/js/*.test.mjs` 全绿。
- 建议提交：`refactor(webui): split api/file.go, unify response/id helpers, and clean up tag-value DELETE route`

## Task 4：收敛 internal/repository/ 过度碎片化微文件

将各 repository 子包中大量 7–21 行的单方法文件按“定义 / 查询 / 写入”或子实体聚合成 2–4 个高内聚文件，保持所有导出类型、方法签名和链式 builder 行为完全不变。

- 合并方案：
  - `internal/repository/category/`（8 文件 → 3 文件）：`repo.go`、`query.go`（find+list+search+has_tags）、`mutation.go`（create+update+delete）
  - `internal/repository/config/`（9 文件 → 3 文件）：`repo.go`、`query.go`（get+list+search）、`mutation.go`（set+set_many+update+delete+seed）
  - `internal/repository/file/`（10 文件 → 3 文件）：`repo.go`、`query.go`（find+list+search+random+index）、`mutation.go`（create+create_batch+update+delete）
  - `internal/repository/tag/`（11 文件 → 4 文件）：`repo.go`、`query.go`（find+list+search+tree）、`mutation.go`（create+update+delete）、`value.go`（value_create+value_find+value_delete）
  - `internal/repository/taggroup/`（10 文件 → 3 文件）：`repo.go`、`group.go`（group_*+search）、`tag.go`（tag_*）
  - `internal/repository/ai/`（16 文件 → 4 文件，保留 `ai_repo_test.go`）：`repo.go`、`task.go`、`suggestion.go`、`frame_output.go`
  - 同步更新 `AGENTS.md` 中关于 repository 文件组织方式的说明。
- 验收标准：
  - `internal/repository/` 下源码文件数从 ~64 个收敛至 ~20 个，零逻辑变更。
  - `go test ./internal/... -count=1` 全绿。
- 建议提交：`refactor(repository): consolidate micro-files by entity query and mutation concerns`

## Task 5：收敛启动期历史数据迁移（migrate.go 与 repair.go）

消除外部账本文件的非事务风险，避免每次启动重复全表扫描 `files` 表。

- 改动文件：
  - `internal/model/migration.go`（新增极简 GORM 模型 `DataMigration{ID string primaryKey, AppliedAt time.Time}`）及 `internal/model/migrate.go`（将 `&DataMigration{}` 加入 `AutoMigrate`）。
  - `internal/service/ai/migrate.go`：
    - 将 `MigrateFrameIntervalStorage(db, ledgerPath)` 改为基于 SQLite 单事务执行：在 `db.Transaction` 内检查 `data_migrations` 是否已有 `ai_frame_interval_fixedpoint_v1`，若无则兼容读取旧外部账本（如旧账本已标记则仅补写 DB 标记不再重算），否则在同一事务内更新 `configs` 行并写入 `DataMigration` 记录。
    - 移除外部文件 `appendMigrationLedger` + `f.Sync()` 写入逻辑。
  - `internal/service/file/repair.go`：
    - 在 `RepairFileTypes(db)` 中接入同一 `DataMigration` 标记（如 `file_type_mime_repair_v1`），首次修复完成后记录标记，后续启动直接 O(1) 短路返回，不再每次全表扫描 `WHERE file_type NOT LIKE '%/%'`。
  - 同步更新 `internal/app/app.go`、`internal/app/boot_test.go`、`internal/service/ai/migrate_test.go`、`internal/service/file/repair_test.go`。
- 验收标准：
  - 数据迁移具备 SQLite 事务原子性，不存在“账本已写但行未更新”或“崩溃后双倍换算”的窗口。
  - 二次调用 `App.Boot()` 对 `files` 表零扫描。
  - 全量测试通过。
- 建议提交：`refactor(boot): move one-off data migrations to transactional SQLite migration records`

## Task 6：消除搜索页 `__QB*__` 原型字符串替换与过拟合前端测试

移除脆弱的 `__QB*__` 占位符克隆链，以及绑定 HTML/JS 源码字面量的正则测试。

- 改动文件：
  - 重构搜索条件构建器渲染（解除 `__QB*__` 耦合）：
    - `cmd/webui/templates/search.html`：移除 `<template id="qb-proto-tagsearch">` 与 `<template id="qb-proto-selectmenu">` 中的 `__QB*__` 占位符模板。
    - `cmd/webui/static/js/pages/search/main.js`：将构建器行渲染改为直接由 Alpine 模板 / 组件工厂驱动，不再通过 `innerHTML.split('__QB...__').join(...)` 拼装字符串。
  - 清理过拟合测试：
    - `cmd/webui/templates_test.go`：删除强绑定 `__QB*__` 占位符的 `TestSearchBuilderPrototypeRender`。
    - `tests/js/searchproto.test.mjs`：删除手写假 HTML PROTOS 替身和 `style="position:relative"` 断言；改为在行为测试中覆盖条件增删、嵌套分组、`buildQuery()` 与历史回填。
    - `cmd/webui/responsive_test.go`：将正则扫 `.html/.js` 源码替换为基于 `html/template` 实际渲染输出的结构化检查，不再正则解析 JS 字符串。
    - `scripts/check_frontend.sh`：保留第 1–4 步及 vendor 文件检查；移除第 5 步强耦合源码字面量的 grep 哨兵（`x-show="recommend"`、`this.tree =`、`<video @click`），转入对应页面 JS 行为单测。
- 验收标准：
  - 搜索页支持嵌套条件、标签联想、下拉选择、大小单位换算与历史回填，行为与重构前一致。
  - `go test ./... -count=1`、`bash scripts/check_frontend.sh`、`node --test tests/js/*.test.mjs` 全绿。
- 建议提交：`refactor(webui): replace __QB__ prototype string cloning and overfitted source-regex tests`

## Task 7：收尾与发布检查

- 确认所有修改均在开发分支完成，未直接提交至 `master`。
- 按 `AGENTS.md` 规范：
  - 更新 `docs/CHANGELOG.md` 与 `internal/constant/version.go`。
  - 更新 `docs/CHANGELOG_webui.md` 与 `cmd/webui/constant/version.go`。
- 运行完整门禁：
  ```bash
  go build ./... && go vet ./... && go test ./... -count=1
  bash scripts/check_frontend.sh
  node --test tests/js/*.test.mjs
  ```
- 建议提交：`chore(release): bump versions and update changelogs`
