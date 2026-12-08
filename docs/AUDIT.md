# 代码质量审计 / Code Quality Audit

审计日期：2026-12-07 · 范围：`internal/`、`pkg/`、`cmd/`（含前端资产与 `tests/js`）

## 基线

`go vet ./...` ✅ · `go test ./... -count=1` ✅ · `bash scripts/check_frontend.sh` ✅ · `node --test tests/js/*.test.mjs`（110 passed）✅

无 linter、无 CI。以下结论均经实际读取文件与 grep 验证。

## 总体判断

维护状态良好。AGENTS.md 禁用的历史性/过程性注释已清零（`不再|改为|以前|之前|原先|迁移后|回归门|闸门|评审哨兵|Task N|Wave N|superpowers` 在生产代码中零命中）。

问题集中在四类：残留死代码、跨层契约被绕过、同一逻辑抄 2–4 份、少量会误判的弱断言。

---

## 一、契约与正确性（优先修复）

### 1.1 `cmd/webui/api/export.go:16` 绕过 `respondServiceErr`，并把内部错误原文拼进 500 响应 — ✅ 已修复（webui 6.16.7）

```go
respondInternalErr(c, "导出失败: "+err.Error())
```

~~`ExportSvc` 抛出的 `serr.Invalid` / `serr.NotFound` 本应映射为 400 / 404，这里一律 500，且原始内部错误文本直接回给客户端。改为 `respondServiceErr(c, err)`。~~ 改为 `respondServiceErr(c, err)`；口径同时全站统一：`respondServiceErr` 的未分型分支不再回显 `err.Error()`，改为服务端日志留原文、响应回「服务器内部错误」；`search.go` 拼 `json.Unmarshal` 原文的 400 一并去掉。AGENTS.md 契约条目同步。

### 1.2 `cmd/webui/api/file_detail.go` 用 `respondNotFound` 自行构造 404 — ✅ 已修复（core 1.7.13 / webui 6.16.8）

~~`FileSvc.FindByPath` / `FindByID` 对缺失行返回 `(nil, nil)`，于是 handler 自行决定状态码与文案，绕开了 AGENTS.md 规定的 `serr.NotFoundf` → `respondServiceErr` 链路。应让两个 finder 返回 `serr.NotFoundf`。~~ 两个 finder 已按 `mustFile` 先例改回 `serr.NotFoundf`，handler 删掉 nil 分支；ai 包 `recognize.go`/`review.go` 的同义 nil 检查随之并入 err 路径。

~~`respondNotFound` / `respondInternalErr` 在全库只有这 3 处「逃逸」用法，其余都在 `respondServiceErr` 内部——它们目前实质是契约的后门。~~ 后门已关死：全库直调仅剩 `respondServiceErr` 内部，AGENTS.md 增补「缺失行回 serr.NotFoundf、respond* 仅限出口内部调用」不变量。

### 1.3 `cmd/webui/static/js/core/paged.js` 往模块级共享对象写序号（潜在 bug） — ✅ 已修复（webui 6.16.9）

```js
var seq = (spec._seq || 0) + 1;
spec._seq = seq;
```

~~`SEARCH_SPEC` 是 `pages/search/main.js:38` 的模块级单例。两个 `searchPage` 实例会共享计数器，可能互相丢弃响应。当前只有一个搜索页所以未爆发，但同仓库的 `review/main.js:8` 已经把 spec 放进 `Alpine.data` 工厂里——正确写法就在隔壁。~~ 并发门改由 `createListLoader(spec)` 的闭包私有，序号不再写在 spec 上；search/category/tag/review 四处调用点全量迁到 loader，共享与否成为调用点的显式选择，误用结构不复存在。

### 1.4 `cmd/webui/static/js/pages/home/main.js:88` 是唯一绕过 `API` 的裸 `fetch` — ✅ 已修复（webui 6.16.2）

~~`fetch(...)` + `r.json()` 在非 JSON 响应（如反代返回的 502 HTML）上会抛异常，而 `API._json` 会降级成 `{ok:false, msg:'HTTP 502'}`。应补 `API.upload(url, formData)`。~~ 已补 `API.upload(url, formData)`（POST multipart，走 `_json` 降级），首页导入改走该方法。

### 1.5 搜索/列表层静默吞错，用户无法区分「没标签」和「查标签失败」 — ✅ 已修复（core 1.7.5）

~~- `internal/service/search/service.go:65-68,82-92`：`loadTagsOrFallback` 在标签加载失败时 `log.Printf` 后返回空标签
- `internal/service/file/list.go:50-66`：`GetFileInfo` 返回 `(file, nil, nil, nil)`~~ `loadTagsOrFallback` 已删除，`loadTagsForFiles` 的三类失败（默认组 / 标签 / 标签值）与 `GetFileInfo` 的标签查询失败一律裹错误上抛；CLI 与 WebUI 走既有 `err` 分支报「查标签失败」。

### 1.6 `internal/service/export` 覆盖率 0%

`formatInsert` / `formatValue` / `escapeString` / `quoteCols` 负责拼 SQL dump，转义写错就是导出文件损坏或语法错误。`internal/repository/export` 有 72.7% 覆盖，但真正做转义的服务层一个测试都没有。

---

## 二、死代码（可直接删）

| 位置 | 说明 |
|---|---|
| `internal/repository/file/query.go:93-126` | ✅ 已删除（core 1.7.3）。~~`SearchOperation` 及其 5 个方法，零调用者。CLI 与 WebUI 搜索都走 `internal/repository/search`。共 34 行~~ |
| `internal/service/file/maintain_test.go:256` | `func leaf(p string)` 无任何调用者 |
| `cmd/cli/commands/search/search.go:160` + `:69-74` | `--or` 标志可证明是空操作：`logic := "or"` 已是默认，`else if searchOrFlag { logic = "or" }` 又赋一遍同值。附带 `--and --or` 同传静默按 `and` 处理，不报错 |
| `cmd/cli/commands/file/file.go:382` | `file search <kw>` 是 `search query` 的硬编码特例（写死 `{Type:"filename", Op:"contains"}`） |
| `internal/model/ai.go:17`、`tag_group.go:13`、`tag_value.go:11` | `AITask.File` / `TagGroup.File` / `TagValue.Tag` 关联字段从未 Preload 或读取。API 走 DTO，模型不直接 marshal，所以 `json:"file"` 标签也是死的 |
| `internal/service/file/tree.go:30-33,39` | `DirContents.Indexed`、`UnindexedFile.Type` 仅测试读取 |
| `internal/service/file/dirs.go:18` | `SuggestDirs(limit int)` 的 limit 生产侧只传 `0`，只有 `TestSuggestDirs_RespectsLimit` 传 `2`——参数为测试而存在 |
| ~~`pkg/videoframe/options.go:142-153`：`Extractor` 接口只有 `FFmpegExtractor` 一个实现且无 fake；`internal/service/ai/frames.go:17-28` 立刻又包一层 `ai.FrameExtractor`——同一个接缝两层接口~~ | ✅ 已删除（core 1.7.10）。内层接口、无状态 struct 与构造器移除，抽帧改为包级函数 `videoframe.Extract`，`ai.frameExtractor` 直调；真接缝 `ai.FrameExtractor`（有 fake）保留 |
| `internal/service/search/service.go:15-19` | `TagGroupReader` 只有 `file.Service` 一个实现、无 fake；其方法还是对 repository 的纯直通 |

---

## 三、重复逻辑

### 3.1 跨语言契约重复，且无任何测试守护（最危险） — ✅ 已修复（core 1.7 / webui 6.16）

~~`CONDITION_TYPES` 与 `validOpsByType`、`STATUS_META` / `AI_STATUS_KEYS` 与 `status.go` 各写一份。~~ 现由 `/api/search/schema` 与 `/api/ai/schema` 下发合法值与顺序（服务端单源：`search.Schema()`、`ai.TaskStatuses()/AIStatuses()/RefineStatuses()`），前端只保留 key → 中文文案映射，未知 key 显示原文、未知状态不出徽章。

> `rejected` 未出现在 `STATUS_META` **不是** bug：`FileStatuses`（`status.go:35-73`）只可能产出 `running` / `failed` / `pending` / `approved`。前端是对的。

### 3.2 Go 侧

- ~~**三个 ID 解析器，三种行为**：`api.go:193 parseIDQuery`（逗号列表，遇坏值 400）、`file_detail.go:101 parseIDList`（逗号列表，静默跳过坏值 + 截断 500）、`ai.go:466 parseIDSlice`（可重复表单数组，遇坏值 400）~~ ✅ 已修复（webui 6.16.4）：解析循环收敛为单一 `parseIDs` 内核，「GET 逗号单值 / POST 重复表单键」写在 `api.go` 注释里；「拒绝整单（结果短于输入即拒）vs 静默丢弃」是提示与指令的语义差，保留为调用点的显式选择而非缺陷
- ~~**CLI 错误样板 ×16**：`fmt.Fprintln(os.Stderr, "错误:", err); os.Exit(1)` 散布在 `tag.go`(9)、`config.go`(4)、`category.go`(3)~~ ✅ 已修复（core 1.7.6）：三个文件改 `RunE` 返回错误，`错误:` 前缀只留在 `cmd/cli/main.go` 的中央出口；`file exists` 的 `os.Exit(1)` 当时作为有意 Unix 语义保留，后随命令整体删除（core 1.7.9）
- **「resolve 文件→标签→区分 NotFound」8 行块 ×4**：`service/file/tag.go:29-49,97-120`、`service/file/group.go:132-138,168-174`
- ~~**「按名查标签 + 未命中」×4**：`service/tag/service.go:339-400`、`service/tag/resolve.go:21`~~ ✅ 已修复（core 1.7.14）：收敛为严格解析内核 `tagByNameStrict`（0 命中 NotFound、多命中歧义报错、预载 Category）；`AddTagValue`/`RemoveTagValue` 顺带丢掉「同名取 `tags[0]`」的猜测语义，`resolveParentChange` 亦复用该内核（NotFound 换「父标签」文案）。`AddTag` 的 `ByNameAndCategory` 是分类内定域查找，语义不同，保留。后续（core 1.7.15/1.7.16）：WebUI 预设值端点改收 `tag_id`，`Delete().ByName` 选择器删除、名→ID 解析上移服务层，「repo 写路径只按主键/行」正式成为不变量
- **「GROUP BY file_id → 删行 → `MAX(tag_cnt-n,0)` 递减」×2**：`repository/tag/mutation.go:139-173`、`repository/taggroup/group.go:27-52`
- ~~**CLI 标签/值打印循环 ×4**：`file.go:177-191` vs `:398-410`、`search.go:95-100` vs `:149-154`~~ ✅ 已修复（core 1.7.7）：收敛为 `util.PrintTagLines`，search 两个命令顺带补上此前漏打的标签值
- **两个 range 描述器**：`pkg/configschema/rules.go:192-209` 的 `describeRuleRange` 与 `describeIntRange`
- ~~**`dbOf` / `graphOf` 是同一段祖先名回溯算法**：`service/ai/service_test.go:33-56` 与 `service/file/workspace_test.go:69-120` 逐字相同，只差存储类型。Go 泛型可一行抽进 `internal/testdb`~~ ✅ 已修复（core 1.7.8）：实际有三份拷贝（`parse_test.go` 的 `promptDBOf` 漏计），全部收敛为泛型 `testdb.Fixture[T]` 的 Put/Get

### 3.3 前端

- ~~`pages/category/main.js:7-37 pagedList` 和 `pages/tag/main.js:9-16 delegate` 都自称「单源」共享件，实际各只有一个消费者；而 `search/main.js:38-47`、`review/main.js:8-34`、`tag/main.js:202-224` 各自手写了等价的列表状态~~ ✅ 已修复（webui 6.16.5）：抽象点选高了，两个伪共享件内联回唯一消费者，「单源」措辞删除；列表状态的真正共享层 `loadPaged` 不动
- 标签组创建/删除：`pages/file/detail.js:555-585` vs `pages/file/groups.js:44-71`
- `applySort` + `readSortState` 初始化：`pages/file/tree.js:24-37` vs `pages/file/detail.js:85-87,181-184`
- 两个指纹实现：`detail.js:26-47 detailStamp` vs `review/main.js:14,25` 的 `JSON.stringify`
- ~~`catch (e) { API.onError(e) }` 重复约 15 次~~ ✅ 已修复（webui 6.16.6）：API 动词改为永不 reject、传输失败回 `{ok:false, net:true}` 信封，18 处样板 catch 删除；`loadPaged` 保留 catch 兜自定义 `spec.fetch`，`paged.js` 的 `netErrMsg` 经 `d.net` 生效

---

## 四、僵硬 / 不优雅

- ~~**`internal/repository/search/repo.go:98-185` `buildLeaf`**：88 行、5 层嵌套 switch；`size` 与 `date` 两个分支结构完全相同，只差列名和值。应抽 `comparisonOps` 表 + `map[string]func` 分派~~ ✅ 已修复（core 1.7.12）：`size`/`date` 收敛为 `comparisonOps` 白名单 + `comparisonClause`；顺带把结构相同的 `tag`/`tag_value` 合并为单个分支（可选 `tag_value` 条件）
- ~~**`internal/service/tag/service.go:153-257` `UpdateTag`**：105 行，用 nil 指针当控制流（`newParentTagName` 在 174、180 行被置 nil 表示「已处理」，183 行再判一次），外加三个 `*Changed` 布尔门控最终写入~~ ✅ 已修复（core 1.7.12）：父标签解析抽为 `resolveParentChange`，参数不再被改写，nil 语义只在入口判一次；`*Changed` 布尔保留（定向写入列是有意契约）
- **`cmd/cli/commands/file/file.go:16` `NewCmd`**：430 行，所有子命令内联
- ~~**CLI 三套错误约定并存**：`file` / `search` / `export` 用 `RunE` + `return err`；`tag` / `category` / `config` 用 `Run` + `os.Exit(1)`（绕过 `main.go:50-53` 已有的 `Execute()` 错误路径，且不可测、跳过 defer 清理）；`file.go:239` 甚至在 `RunE` 内部再 `os.Exit(1)`~~ ✅ 已修复（core 1.7.6/1.7.9）：tag/category/config 改 `RunE`，错误前缀收进 main 中央出口；`file exists` 连同其命令层 `os.Exit` 一并删除（`IsIndexed` 随之移除）
- **`pkg/configschema/rules.go` + `internal/service/config/service.go:299-326`**：`oneOfParams` 把选项 JSON 编码进 `Rule.Params`，`ruleSetRequired` 再 `json.Unmarshal` 回来判断 required——用序列化往返当真相源。应直接从 `*d.Constraint.StringConstraint` 算
- **`cmd/webui/api/file_tree.go:69-114`**：目录树的 `file_count` / `done_count` / `tag_cnt` 上卷在 HTTP 层算，`file.TreeNode` 没有这些字段，第二个入口必须重写一遍
- **`cmd/webui/api/tag.go:27-135`**：108 行 handler 里做了视图分派、id→name 桥接（因为 `ListTagTree` 按名、`ListTagsByCategoryID` 按 id），还打了 `:117-120` 的补丁绕过 `listTags` 未 Preload
- **路由 if 阶梯**：`core/routes.js:18-25` 硬编码 `/files/detail/`、`/files/groups/`、`/files/recommend` 前缀，而其余全来自 `TAGFILE_NAV_ITEMS`；`detail.js:50` 和 `:119` 又各自重新推导一遍
- **`cmd/webui/templates/base.html:34` `sortable.min.js` 是阻塞式非 defer 脚本，9 个页面全加载**，但 `Sortable` 只在 `tag/main.js:388` 用到——而紧邻上一行的 `alpinejs.min.js` 却是 `defer`。`photoswipe.css`（7.2 KB）同理，只有 `core/lightbox.js` 用。应按页下沉或加 `defer`
- **`internal/model/migrate.go` vs `migration.go`**：命名极易混淆，前者是 AutoMigrate 入口，后者是 `DataMigration` 模型

---

## 五、过拟合 / 弱断言的测试

### 5.1 几乎必然通过的裸数字子串断言（最高危） — ✅ 已修复（core 1.7.2）

```go
// internal/service/ai/service_test.go:282
if !strings.Contains(err.Error(), "1") {   // 路径是 .../frame_0000.jpg，任何含数字的错误都过
// internal/service/ai/worker_test.go:710
for _, want := range []string{"2", "1/3"}  // "2" 匹配几乎任何错误文本
// internal/service/ai/worker_test.go:740
for _, want := range []string{"3", "模型不可达"}
// internal/service/ai/worker_test.go:781
!strings.Contains(task.Error, "80") || !strings.Contains(task.Error, "30")
```

~~改成给 fake 注入唯一标记串再断言，或暴露结构化 `TaskError{Frame, Failed, Total}` 断言字段。~~ 四处均已改为断言绑定上下文的结构片段：坏帧移至第 2 位并断言 `第 2 帧`（0-based 回归必挂）；比例断言保留 `1/3` 并补注入原因 `模型抽风` 的回显；`3` → `3 帧`；`80`/`30` → `80 条`/`30 条`。测试意图均保留，无可整条删除项。

### 5.2 `want` 复刻生产公式（同义反复） — ✅ 已修复（core 1.7.11）

```go
// internal/service/file/maintain_test.go:189
"doc/readme.md": mediamime.TypeByExtension("doc/readme.md"),
```

~~`RepairFileTypes` 调的就是这个函数。硬编码 `"text/markdown"`。~~ 该断言是零信息量的自我确认，且 `.md` 与 `.tagfileunknownext` 走同一 fallback 分支、非独立代码路径，已整条删除；用例其余硬编码断言完整覆盖修复行为。

### 5.3 其余

- ~~**分页路径序被断言两次**：`internal/repository/tag/query_test.go:106` 与 `cmd/webui/api/tags_test.go:152`，都用同一个「倒序插入」技巧。API 那个额外覆盖了 wire `path` 字段与 HTTP 分页管道，所以不是纯重复——建议削成冒烟检查（只比页 1 末与页 2 首），而非直接删~~ ✅ 已修复（webui 6.16.11）：削掉重叠的那一半——API 用例删除与仓储全序重复的页头断言，只留页长、`path` 拼父名、跨页边界三项。「倒序插入」夹具两边都保留：它们是两个不同层的独立证据，不是重复。
- ~~**「无选择器必须报错」三个包各写一遍**：`internal/repository/{tag,file,category}/query_test.go`~~ ✅ 已核实为**不合并**：三包里实为四处独立的生产防护子句（`file/query.go:34`、`category/query.go:32`、`category/mutation.go:82`、`tag/mutation.go:118`），测试的形状重复只是镜像生产的形状重复。抽公共断言会把「每个仓储包各自的防护都被守一遍」从结构强制退化为「记得去调 helper」，正是这类负向门最不该有的性质。
- ~~**「错误点名所选 provider」断言四处**：`internal/service/ai/provider_test.go:48,53,164`、`worker_test.go:1075`、`refine_test.go:575`~~ ✅ 已核实为**不合并**：五处断言分属两个不同的生产文案源与三个层次——`vlm_adapter.go:44,46` 的客户端包装（provider_test:48,53 表驱动 ×3 provider × 缺模型/缺地址）、`provider.go:80` 的 `checkEndpoint`（provider_test:164 钉未知 provider 回落、worker_test 钉识图阶段选中的端点、refine_test 钉整理阶段选中的端点）。worker 那条路径根本不会建客户端（`callCount()==0` 同用例内断言），因此客户端层文案只能由 provider_test 直达，两侧互不覆盖。
- ~~**`tests/js/paged.test.mjs:30`** 给 `API.fileDetail` 传 `{sort:'size', order:'desc'}`，而它忽略这两个参数——断言只因 URL 里恰好没有排序参数而通过。读起来像排序受支持~~ ✅ 已修复：幻影入参删除，用例只传 `groupId`/`page`。核实范围比审计更大：`api.js:75-85` 只读这两个键，全仓两个调用点（`pages/file/detail.js:194`、`groups.js:26`）都没传过 sort/order，且 `cmd/webui/api` 的 detail handler 里查不到任何 `sort`——详情接口没有排序面。另：审计写的行号已失效，该用例现居 `tests/js/core.test.mjs:24-39`。
- ~~**`tests/js` 八个近乎相同的 mount 包装**各自重实现 map 版 `localStorage` / `sessionStorage` stub（`detailflow.test.mjs` 写了两次），`fakeRoot()` 有两种不同形状。应收进 `tests/js/helpers.mjs`~~ ✅ 已修复：真正重复的内脏是存储桩，已收进 `tests/js/helpers.mjs` 的 `mapStore(init)`（`mountAlpine` 的默认桩同源），detailflow 两处、paged、core 的手写版全部改用它；`paged.test.mjs` 的 `fakeRoot()` 全库零引用——「两种形状」实际只有一处且从未被调用，按死代码删除。各页 mount 包装保留：注入的 stub 与返回形状本就不同，再套一层通用 wrapper 只增加开关参数、不减行数
- ~~**`cmd/cli/layering_test.go:36`** 用 `strings.Contains(path, repoImport)`，而 `internal/service/layering_test.go:55` 正确用 `strings.HasPrefix`——前者对假想的 `internal/repositoryfoo` 会误报~~ ✅ 已处理：三个 layering 守卫测试（`cmd/cli`、`internal/service`、`pkg`）整体删除，分层边界改由评审维护；`pkg/doc.go` 的「有测试强制」表述同步移除。

### 5.4 检查过并确认良好的部分

- `cmd/webui/templates_test.go`：`html.Parse` 走 DOM 节点 + 模板 AST，`:113` 有 `checked == 0` 守卫
- `cmd/webui/pages_test.go:49`：用 `struct{}{}` 触发求值失败来强制「模板零后端数据」
- `pkg/vlm/*_test.go`：stub server 捕获并断言出站请求而非回显
- `internal/service/ai/worker_test.go:789`：强负向状态测试
- 未发现：无断言的测试、build tag 屏蔽的测试、孤立 `t.Skip`、对 `.html`/`.js`/`.css` 源码的正则扫描、对中文 UI 文案的精确断言

---

## 六、注释 — ✅ 已修复（core 1.7.4 / webui 6.16.3）

禁用模式已清零。早先 grep 命中的 `原样` / `原串` 是「verbatim」义而非「原先」，合规。

~~残留的是「复述代码」和「超长」两类：~~ 三处名单（复述签名、逐步叙述超长、悬空设计注记）所列位置已全部删改：复述句删除或压成单条不变量，长注削到 ≤3 行且只留 why，`ai/query.go` 的透传注记整体移除。

- **复述签名的 doc 注释**：`cmd/webui/api/{file_detail.go:16, tag.go:10, file_group.go:7, category.go:8, file_tree.go:8,26}`、`internal/repository/{taggroup/group.go:63,76-78,141, ai/suggestion.go:15,20, ai/task.go:11,191, ai/frame_output.go:7, file/query.go:57}`；`cmd/webui/api/api.go:70,73,76,85,98,119,126,143` 的 `// Categories` / `// Tags` / `// Files` 逐字复述下一行的 `api.Group(...)`
- **逐步叙述算法（违反 1–3 行规则）**：`internal/service/ai/parse.go:43-46,92-94`、`internal/service/ai/refine_task.go:10-13`、`internal/repository/tag/query.go:101-104,151-155`、`internal/service/ai/service.go:36-46`（一个字段挂两段注释）
- **悬空设计注记**：`internal/service/ai/query.go:14-15`，唯一内容是「这些是直通，好让 HTTP 不 import repo」

---

## 七、文档漂移 — ✅ 已修复

两份 README 都存在事实错误：

- **`docs/README.md:49`、`docs/README_zh.md:39,114`**：「标签名在同分类项下唯一」——错。`cmd/cli/commands/tag/tag.go:30` 的 Long 明写「根标签名全局唯一，嵌套标签在父级下唯一」，AGENTS.md 也把它列为不可随意放宽的不变量
- **`docs/README.md:54`、`docs/README_zh.md:44`**：`tagfile tag add "Animal Type" Cat "Golden Retriever"` 用了三个位置参数，而 `tagAddCmd` 是 `cobra.ExactArgs(2)`——这条示例根本跑不通；注释还写着「通过 `--parent` 创建子标签」却没用该标志
- **数据库路径**：两份都写 `.tag_file.db`，真实是 `.tagfile/tagfile.db`（`internal/bootstrap/init.go:20`）。中文版自相矛盾——第 112 行写 `.tag_file.db`，第 137 行写 `/data/.tagfile/tagfile.db`
- **`docs/README.md:173`**：「make test # run tests (47 total)」——严重过时
- **命令总览漏掉约 17 个子命令**：`file {done,tags,exists,diff,group}`、`tag {update,value}`、`export`、`search query`
- **`Dockerfile.demo:3-4` 注释事实错误**：「重启容器即回到初始数据」——`docker restart` 保留可写层，只有 `docker rm` 后重新 `run` 才重置

---

## 八、建议处理顺序

1. **契约逃逸**：~~`export.go:16`~~ ✅（webui 6.16.7，含内部错误原文不再外泄的全站统一）；~~`file_detail.go:165,260`~~ ✅（core 1.7.13 / webui 6.16.8）
2. **删死代码**：~~`SearchOperation`（34 行）~~ ✅、`leaf`、`--or` 空标志、`file search`、三个未用 GORM 关联字段
3. **修弱断言**：~~`service_test.go:282`、`worker_test.go:710,740,781` 的裸数字 `Contains`~~ ✅；~~`maintain_test.go:189` 的同义反复 `want`~~ ✅（删除）
4. **补 `internal/service/export` 测试**——SQL 转义零覆盖
5. **加跨语言契约测试**：~~`CONDITION_TYPES` vs `validOpsByType`、`STATUS_META` vs `status.go`~~ ✅ 已改为服务端 schema 下发（见 3.1）
6. **统一 CLI 错误约定**：~~全改 `RunE`，删掉 16 处 `os.Exit(1)`~~ ✅（core 1.7.6/1.7.9）
7. **前端**：`sortable.min.js` 按页下沉；~~`SEARCH_SPEC` 移进 `Alpine.data` 工厂~~ ✅（以 loader 收口，见 1.3）；~~`home/main.js:88` 改走 `API`~~ ✅
8. **修 README**（两份）+ `Dockerfile.demo` 注释 ✅
