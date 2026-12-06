# WebUI 前后端分离重构计划（保留纯静态模板拼装）

## 1. 目标与边界

在保留 **`go:embed` 单二进制分发** 与 **零 Node 构建链** 的前提下，将 Go `html/template` 的职责严格收窄为**纯静态 HTML 布局与 Partial 拼装器**，彻底切断 Go 后端向 HTML/JS 的一切运行时数据、UI 配置与状态注入（与 `AGENTS.md` 中 `WebUI frontend-backend separation` 约束一致）：

- **保留不变**：
  - `go:embed templates` / `go:embed static` 单二进制打包方式与现有 `Dockerfile`。
  - `base.html` + 16 个 `templates/partials/*.html` 的静态结构拼装（`{{define}}` / `{{template}}` / `dict` / `list`）。
  - 全部 `/api/*` 现有接口契约与前端 Alpine.js 页面逻辑。
- **彻底清理**：
  - Go 后端不再向模板传递任何业务/运行时数据（`Render` 传 `nil`）。
  - 删除后端硬编码的前端导航菜单、文案、图标、命令面板提示、激活态与模式标志。
  - 删除向 `<script>` 注入的 `window.TAGFILE_COMMAND_ITEMS` 全局变量。
  - 版本号等运行时元信息统一走 `/api/*` 获取。

## 2. 改造清单

| 改造项 | 当前耦合位置 | 改造后归属 |
| :--- | :--- | :--- |
| 版本号模板直出 | `cmd/webui/handlers/handlers.go:88-89`、`templates/base.html:60` | 新增 `GET /api/meta`，前端异步渲染 |
| 命令面板全局变量注入 | `handlers.go:22-36`、`templates/base.html:160`、`static/js/core/nav.js:9` | 前端 `static/js/core/routes.js` 提供，删除 `window.TAGFILE_COMMAND_ITEMS` 与 `commandItemsJSON` |
| 后端硬编码侧边栏导航与高亮态 | `cmd/webui/handlers/pages.go:26-41`、`templates/base.html:43-49` | 前端 `routes.js` 定义菜单并用 `location.pathname` 渲染与高亮；`handlers.Pages` 仅保留 `{Name, Route}` |
| 详情页推荐模式模板插值 | `pages.go:39`、`templates/file_detail.html:2` | `fileDetailPage()` 读取 `window.location.pathname === '/files/recommend'` 自行判定，删除 `PageDef.Data` |
| （可选）配置 Schema 下沉 `Widget` | `pkg/configschema/rules.go:60-61`、`internal/service/config/service.go:206-213` | 后端仅返回类型与规则，前端按 `value_type` / `container` / `rules` 推导控件 |

## 3. 分阶段实施计划

### Task 1：元数据 API（消除版本号模板注入）

1. 在 `cmd/webui/api/` 新增 `GET /api/meta`（如 `cmd/webui/api/meta.go`）：
   - 返回 `{ "ok": true, "msg": "ok", "meta": { "core_version": "...", "webui_version": "..." } }`。
   - `cmd/webui/main.go` 将 `coreConst.CoreVersion`、`webuiConst.WebuiVersion` 注入 `api.Router`，移除 `handlers.Server` 上的版本字段及 `Render()` 中的 `CoreVersion`/`WebuiVersion` 写入。
2. `templates/base.html:60` 侧边栏版本号改为前端 Alpine store / `nav.js` 启动时异步拉取 `/api/meta` 后渲染。

### Task 2：导航与命令面板迁至前端（消除 `Nav` 与 `window.TAGFILE_COMMAND_ITEMS` 注入）

1. 新增前端路由清单 `cmd/webui/static/js/core/routes.js`（并在 `base.html` 的 `nav.js` 之前加载）：
   - 集中维护页面导航项（`route`、`active`、`label`、`icon`、`hint`）及路径匹配函数（将 `/files/detail/*`、`/files/groups/*` 归属到 `files` 高亮，`/files/recommend` 归属到 `recommend` 或独立规则）。
2. `templates/base.html` 侧边栏改由前端渲染（Alpine `x-for` 渲染导航项、图标、角标与 `active` 样式），删除 `{{- range .Nav}}` 及 `window.TAGFILE_COMMAND_ITEMS = {{commandItemsJSON .Nav}};`。
3. `cmd/webui/static/js/core/nav.js` 直接读取 `routes.js` 导出的导航清单，不再读取 `window.TAGFILE_COMMAND_ITEMS`。
4. 精简 `cmd/webui/handlers/pages.go` 与 `cmd/webui/handlers/handlers.go`：
   - `PageDef` 仅保留 `Name` 与 `Route`（纯路由→静态模板映射），删除 `Active`、`NavLabel`、`NavIcon`、`NavHint`、`ShowInNav`、`Nav()` 与 `commandItemsJSON`。

### Task 3：详情页推荐模式改由前端路径判定（实现模板零数据注入）

1. 修改 `cmd/webui/static/js/pages/file/` 中的 `fileDetailPage()`：去掉外部布尔入参（或保留可选参数用于单测，默认取 `window.location.pathname === '/files/recommend'`）。
2. 修改 `templates/file_detail.html:2`：改为 `x-data="fileDetailPage()"`，移除 `{{if .Recommend}}true{{else}}false{{end}}`。
3. 删除 `PageDef.Data`，`handlers.Server.Render()` 改为 `c.Render(http.StatusOK, render.HTML{Template: tmpl, Data: nil})`，彻底保证 Go 模板执行不依赖任何后端数据。
4. 同步更新 `AGENTS.md` 中的 `WebUI pages` 说明，与精简后的 `handlers.Pages` 保持一致。

### Phase 4（可选）：收紧配置 Schema 边界

1. 移除 `pkg/configschema/rules.go` 与 `internal/service/config/service.go`（`SchemaRuleView`）中的 `Widget` 字段。
2. `cmd/webui/static/js/pages/config/main.js` 仅根据 `value_type`、`container` 和 `rules`（`oneof` → `select`、`secret` → `password`、`int` → `number`、`dynamic_array` → `rows`、默认 → `input`）推导表单控件。
3. 同步更新 `pkg/configschema/rules_test.go`、`internal/service/config/service_test.go`、`cmd/webui/api/config_test.go` 与 `tests/js/configlayout.test.mjs`。

## 4. 测试与验收

遵循 `AGENTS.md` 测试规范（测可观测行为、HTTP/JSON 契约与解析后的 DOM，不扫源码正则）：

- **Go 侧测试**：
  - `cmd/webui/api/` 新增 `GET /api/meta` 契约测试。
  - `cmd/webui/pages_test.go`：删除已失效的 `TestNavRendersFromRegistry`、`TestBaseInjectsCommandItemsFromNav`；保留 `TestPageRegistryCoversEveryPageTemplate`，新增用例验证所有已注册页面在 `Data == nil` 下均可正常渲染且产出合法 HTML（`html.Parse`）。
  - `cmd/webui/templates_test.go`：`renderPageContent` 传入 `nil`（替代 `map[string]any{"Active": page}`），确保所有模板与 partial 不引用任何后端变量。
- **前端测试**：
  - `tests/js/` 补充 `routes.js`（导航列表、命令面板过滤、多路径高亮匹配）及 `fileDetailPage` 的 `/files/recommend` 路径判定单测。
- **全量回归**：
  - 运行 `make check`（`go vet ./...`、`go test ./... -count=1`、`make fe-check`、`make fe-test`）与 `make build-webui`。
- **分支与发版**：
  - 在独立分支（如 `refactor/webui-no-template-injection`）提交，合并前同步更新 `docs/CHANGELOG_webui.md` 与 `cmd/webui/constant/version.go`。
