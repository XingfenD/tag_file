# 低风险速赢清理与查询优化计划

> 目标：在尽量保持对外行为等价的前提下，修复已确认的前端历史记录 Bug，清理全仓零引用死代码与空壳接口，消除已定位的重复全表查与 N+1 数据库查询，并整理 `go.mod` 依赖声明。

## 范围与分支约定

- 建议开发分支：`refactor/cleanup-dead-code-and-queries`（提交前按 `AGENTS.md` 确认不在 `master` 上）
- 涉及模块：
  - Core：`internal/service/file/`、`internal/repository/file/`、`internal/service/search/`
  - WebUI：`cmd/webui/handlers/`、`cmd/webui/api/`、`cmd/webui/static/js/pages/`
  - 工程配置：`go.mod`、`docs/CHANGELOG.md`、`docs/CHANGELOG_webui.md`

## 任务清单

### 1. 前端 Bug 修复与死分支清理

- **文件**：`cmd/webui/static/js/pages/search/main.js`
- **改动**：
  1. 修复 `useHistory(h)`（L425–461）：函数参数为 `h`（模板 `cmd/webui/templates/search.html:22` 传入历史条目对象 `{ raw, query, summary }`），但函数体 L456、L457 直接使用了未定义的 `query`。在函数开头补充 `var query = h && h.query; if (!query) return;`。
  2. 删除 `onBuilderInput`（L154–167）中不可达的 `field === 'op'` 和 `field === 'type'` 分支（L154 已拦截非 `INPUT` 元素，这两个字段已改由 `selectMenu` 的 `onChange` 处理）。
  3. 删除未使用的 `this` 别名变量：`var self = this`（L43）、`var self2 = this`（L94）、`var self4 = this`（L430）。
- **验证**：
  - `make fe-check && make fe-test`
  - 可在 `tests/js/` 中为 `useHistory` 补充一条单元测试，并在页面验证点击搜索历史可正常回填并执行查询。

### 2. 删除 WebUI Handler 层死代码与重复分配

- **文件**：
  - `cmd/webui/handlers/helpers.go`
  - `cmd/webui/handlers/home.go`
  - `cmd/webui/handlers/handlers.go`
- **改动**：
  1. 删除 `cmd/webui/handlers/helpers.go`（其中 `ParseInt`、`formatSize`、`IsMediaType`、`playableVideoTypes`、`isPlayableVideo` 全仓无业务调用）。
  2. 删除 `cmd/webui/handlers/home.go`，将 `cmd/webui/handlers/handlers.go` L65 的 `r.GET("/", s.HandleHome)` 替换为 `r.GET("/", s.HandlePage("home", "home"))`。
  3. 清理 `cmd/webui/handlers/handlers.go` 中的 `FuncMap`（L12–17）与 `iconForType`（L35–50），仅保留模板实际使用的 `dict`，并清理多余的 `net/url` 和 `strings` 导入。
  4. 在 `Server` 结构体中持有 `renderer *TemplateRenderer`（在 `NewServer` 中初始化），替换 `Render`（L97）中每次请求 `NewTemplateRenderer(s.pages)` 的重复分配。
- **验证**：
  - `go test ./cmd/webui/... -v`

### 3. 下线空壳接口 `/api/files/refresh` 与废弃的详情目录字段

- **文件**：
  - `cmd/webui/api/api.go`
  - `cmd/webui/api/file.go`
  - `cmd/webui/static/js/pages/file/tree.js`
  - `cmd/webui/api/routes_smoke_test.go`
- **改动**：
  1. 移除 `POST /api/files/refresh` 路由（`cmd/webui/api/api.go:99`）与空操作 `HandleRefreshTree`（`cmd/webui/api/file.go:613–615`），同步删除 `cmd/webui/api/routes_smoke_test.go:52` 对应条目。
  2. 简化 `cmd/webui/static/js/pages/file/tree.js` 的 `refreshTree()`（L116–123），直接调用 `this.reloadTree()`，去掉无意义的 POST 请求。
  3. 从 `FileDetailData`（`cmd/webui/api/file.go:84–86`）移除前端已停用的 `DirFiles`、`DirUnindexed`、`DirPath` 字段；同步删除 `HandleFileDetail`（L487–540）中对应的 `ListFilesByDir`、`os.ReadDir` 磁盘扫描、`sortDirFiles` 函数（L148–178）以及不再使用的 `mime` / `sort` 导入，并将 `AISvc.FileStatuses` 入参收窄为当前单个文件 ID `[]uint{file.FileID}`。
  4. 简化 `cmd/webui/api/api.go` 中的 `respond`（L147–162），改为直接委托给 `respondStatus`。
- **验证**：
  - `go test ./cmd/webui/api/... -v`
  - `make fe-check`

### 4. 后端冗余查询与 N+1 优化

- **文件**：
  - `internal/service/file/tree.go`
  - `internal/repository/file/find.go`
  - `internal/service/file/list.go`
  - `internal/service/search/service.go`
  - `cmd/webui/api/file.go`
  - `cmd/webui/api/ai.go`
- **改动**：
  1. **消除文件树双次全表查**：在 `file.TreeNode`（`internal/service/file/tree.go:13`）增加 `FileID uint` 字段并在 `BuildTreeFromDB()` 填充；`cmd/webui/api/file.go` 的 `HandleFileTree` 直接遍历 `treeNodes` 收集文件 ID 并调用 `AISvc.FileStatuses(ids)`，删除重复查询全表的 `aiStatusByPath()`。
  2. **消除 AI 列表页 N+1 查询**：在 `internal/repository/file` 新增批量查询 `FindByIDs(ids []uint) ([]model.File, error)`（`WHERE file_id IN ?`）并经 `file.Service.FindByIDs` 暴露；改造 `cmd/webui/api/ai.go` 的 `filesOf`（L498–516）为单次批量查询。
  3. **消除搜索分页双次构树与死方法**：在 `internal/service/search/service.go` 删除未使用的 `resolveTagIDs`（L32–42）；改造 `SearchByQueryPaged`（L224–243），只调用一次 `buildSearchQuery(query)`，借助 `db.Session(&gorm.Session{})` 分别执行 `Count` 和 `Order/Offset/Limit/Find`。
- **验证**：
  - `go test ./internal/... ./cmd/webui/api/... -v`

### 5. 依赖整理、版本更新与全量验收

- **改动**：
  1. 执行 `go mod tidy`，修正 `go.mod` 中 `github.com/gin-gonic/gin` 被误标为 `// indirect` 的问题。
  2. 按 `AGENTS.md` 规范，同步更新：
     - `internal/constant/version.go` 与 `docs/CHANGELOG.md`
     - `cmd/webui/constant/version.go` 与 `docs/CHANGELOG_webui.md`
- **全量验收命令**：
  ```bash
  go mod tidy
  make test
  make fe-check
  make fe-test
  make build && make build-webui
  ```
