# Changelog / 更新日志

tagfile 项目的版本变更记录。格式参考 [Keep a Changelog](https://keepachangelog.com)，版本号遵循 [Semantic Versioning](https://semver.org)。

## [1.7.28] - 2026-12-21

### Changed / 变更

- Match numeric CLI tag and category references by both name and decimal ID and show the explicit ID flags when multiple records match.
- CLI 的数字标签和分类参数同时按名称和十进制 ID 匹配，仅操作唯一目标，遇到歧义时列出候选及对应的定位参数。

## [1.7.27] - 2026-12-20

### Fixed / 修复

- Detect non-self parent cycles before computing tag display paths and reuse the linear TagIndex cycle break, avoiding recursive reachability scans on long cycles.
- 计算标签展示路径前先检测非自环的父级环并复用 TagIndex 的线性断环，避免长环上的递归可达性扫描。

- Match flat and search tag display paths to tree paths: break cycles at the smallest tag id, truncate at whole-name boundaries, and dedupe or batch large id lists under SQLite's bind-parameter limit.
- 平铺与搜索的标签展示路径与树路径一致：在最小标签 ID 处断环、按完整名称边界截断，并对大 ID 列表去重和分批查询以避开 SQLite 参数上限。

- Keep orphaned, self-referencing and cyclic tags visible in the tag tree by breaking each cycle at its smallest tag id instead of hiding the component.
- 孤儿、自引用与成环标签继续出现在标签树中，每个环在最小标签 ID 处断开，不再整段消失。

- Enforce shared depth, expanded-term and row limits on structured search condition trees.
- 按共享常量限制结构化搜索条件树的嵌套层数、展开项数与行数。

- Unify tag, category and group name plus tag value validation on the shared constant rune budgets, rejecting blank or overlong manual writes and reusing the same column limits as AI parsing.
- 统一标签、分类、标签组名称与标签值校验，按模型 rune 预算拒绝空白或超长手动写入，并与 AI 解析共用同一列宽常量。

- Offset the `DHash` fast paths by the image's `Min` so non-zero-origin `SubImage`s hash the requested pixels instead of reading out of bounds.
- `DHash` 快路径按图像 `Min` 抵消坐标，非零起点 `SubImage` 不再越界或读错像素。

- Reject deleting a parent tag as a conflict and roll back when promoting its children would duplicate a global root tag name.
- 删除父标签时若子标签提升为根会与全局根标签重名，则按冲突拒绝并整体回滚。

- Keep AI batch review failures on the public error classification, logging internal error details server-side and returning only a generic message.
- AI 批量审核失败统一走公开错误分类，内部错误仅记服务端日志，返回的失败说明只保留可公开措辞。

- Escape `LIKE` metacharacters in tag name search, and let the search narrow to one category.
- 标签名搜索转义 `LIKE` 通配符，并支持按分类收窄。

- Reject an ambiguous parent tag name when adding a tag instead of attaching to whichever same-name parent the database returns first.
- 新增标签时遇到同名父标签直接报歧义，不再静默挂到数据库返回的第一个父级。

- Keep scanning and diffing a root directory whose own name matches `scan_exclude`.
- 根目录名命中 `scan_exclude` 时不再整棵跳空，扫描与差异仍会遍历其内容。

- Write CLI exports to a temporary file and rename it on success, so a failed export no longer truncates or deletes an existing target file.
- CLI 导出改为先写临时文件、成功后改名，导出失败不再截断或删除已有目标文件。

- Report an unreadable frame file as a read failure instead of a decode failure.
- 帧文件打不开时归类为读取失败，不再误报为解码失败。

### Changed / 变更

- Specialize tag reads by access pattern: flat and search pages return their SQL display path, requested paths load only their ancestor chain, AI library loading joins category names once, and tree responses include per-category counts.
- 标签读取按访问场景拆分：平铺与搜索分页直接返回 SQL 展示路径，按 ID 查路径只加载祖先链，AI 标签库一次查询带出分类名，树响应附带各分类计数。

- Resolve tag tree nodes and display paths through one per-operation tag index with a shared depth limit, dropping the extra path pass on tree requests.
- 标签树节点与展示路径统一由单次操作内的标签索引解析并共用深度上限，树请求不再额外计算一次路径。

- Share the tag-depth limit between tag paths and AI prompt rendering, name thumbnail cache shards/concurrency thresholds, and unify file permission literals.
- 标签路径与 AI 提示词渲染共用标签层级上限，缓存分片与并发阈值改为具名常量，统一文件权限写法。

- Address tags, their parents, tag values and categories by id only: `AddTag`/`UpdateTag` take a category id and a parent id (`0` moves a tag to root, an omitted parent id keeps the current one), the by-name twins and the lowest-id lookups are gone, and resolving a name is a separate step that refuses an ambiguous name with its candidate list.
- 标签、父标签、标签值与分类一律按 id 寻址：`AddTag`/`UpdateTag` 收分类 id 与父标签 id（`0` 表示移到根，省略表示保持当前父级），按名的孪生方法与"取最小 id"的查询已删除，名称解析独立成步并在歧义时列出候选。

- Resolve a name or id to the id first in the CLI tag and category commands, so `--parent`, `tag value` and `category remove` accept an id when a name is ambiguous.
- CLI 的标签与分类命令先由名称或 ID 反查 id 再调 by-id 方法，`--parent`、`tag value` 与 `category remove` 在名称有歧义时可直接给 ID。

- Resolve category and tag names to ids before AI review files a suggestion or recognition hints a reuse, and refuse a tag name that repeats under several parents of one category instead of picking one.
- AI 审核与识别先由分类名、标签名反查 id 再入库或给复用提示，同一分类下跨父级重名的标签按歧义报错，不再任取其一。

- File an approved suggestion against the tag the reviewer pinned in the edit modal, falling back to name resolution when nothing was pinned; the pinned tag must still exist and sit in the suggestion's final category, and rewriting the final values without a pin clears it.
- 审核通过时优先按审核人在编辑弹窗里指定的标签 id 入库，未指定才按名解析；指定的标签必须仍在且属于建议的生效分类，重写生效值而未带 id 时会清掉旧指定。

- Take ids only from explicit CLI flags (`--tag-id`, `--parent-id`, `--category-id`, `--id`); positional arguments are names, so a category or tag literally named "1" is never shadowed by id 1.
- CLI 的 ID 只能来自显式参数（`--tag-id`、`--parent-id`、`--category-id`、`--id`），位置参数一律按名称解析，名为 "1" 的分类或标签不会被同号 ID 顶替。

- Refuse to list the preset values of a tag that does not exist, so an unknown tag id is no longer indistinguishable from a tag without values.
- 列出不存在标签的预设值时报错，不再与"标签没有预设值"混淆。

## [1.7.26] - 2026-12-17

### Changed / 变更

- Removed duplicated config schema rule assertions from API tests, keeping each layer's own contract coverage.
- 移除 API 测试中与规则层、服务层重复的配置 schema 规则断言，保留各层职责内的覆盖。

- Replaced repeated AI worker test setup calls with an explicit per-test environment fixture.
- AI worker 测试改用显式单测环境 fixture，替代重复的初始化调用。

- Replaced production budget constants in the AI suggestion clamp test with independent expected values.
- AI 建议截断测试改用独立的期望值，不再引用生产预算常量。

- Removed the unused suggestion list builder and tag delete-by-IDs wrapper, and updated tests to use the production suggestion query methods.
- 移除未使用的建议列表 Builder 与标签批量 ID 删除包装，测试改用生产建议查询方法。

## [1.7.25] - 2026-12-16

### Changed / 变更

- Derived the schema required flag directly from the typed input-box descriptor instead of JSON round-tripping rule options.
- 直接从类型化输入框描述符推导 Schema 必填标记，移除规则选项的 JSON 往返。

## [1.7.24] - 2026-12-16

### Changed / 变更

- Removed the unused SQL watch helper and dead test helper functions.
- 移除未使用的 SQL 监看辅助文件与无调用的测试辅助函数。

## [1.7.23] - 2026-12-16

### Changed / 变更

- Removed historical wording from comments and test names, and deleted stale explanatory comments.
- 移除注释与测试名中的历史措辞，并删除过期的说明注释。

## [1.7.22] - 2026-12-16

### Changed / 变更

- Removed stale comments that contradicted current behavior and the misleading tag-subtree help text.
- 移除与当前行为不符的过期注释及误导性的标签子树说明。

## [1.7.21] - 2026-12-16

### Changed / 变更

- Cleaned up brittle core and AI test assertions and removed stale or oversized comments.
- 清理核心与 AI 测试中的脆弱断言，并移除过期或超长的注释。

## [1.7.20] - 2026-12-09

### Added / 新增

- Added pure-Go `pkg/imgthumb` thumbnail generator with EXIF orientation correction, pixel-cap protection, singleflight deduplication, concurrency limits, and sharded disk cache under `.tagfile/thumbs/`, exposed via `file.Service.Thumbnail`.
- 新增纯 Go 缩略图生成与磁盘缓存包 `pkg/imgthumb`（支持 EXIF 方向校正、像素上限保护、并发去重与限流、`.tagfile/thumbs/` 分片缓存），并在 `file.Service.Thumbnail` 暴露按需生成能力。

## [1.7.19] - 2026-12-09

### Removed / 移除

- `category.Service.SearchCategories` and the category repository `Search` operation are deleted: no caller remains once the WebUI drops the `/api/categories` query/pagination branches.
- 删除 `category.Service.SearchCategories` 与分类仓储的 `Search` 操作：WebUI 砍掉 `/api/categories` 的 q/分页分支后它们再无调用方。

## [1.7.18] - 2026-12-08

### Removed / 移除

- The three layering guard tests (`cmd/cli`, `internal/service`, `pkg`) are deleted, along with the `pkg/doc.go` sentence claiming a test enforces the rule; the layering boundaries become a review-upheld convention.
- 删除 `cmd/cli`、`internal/service`、`pkg` 三个分层守卫测试，`pkg/doc.go` 中「有测试强制该规则」的表述一并去掉；分层边界改由评审维护。

## [1.7.17] - 2026-12-08

### Changed / 变更

- Ambiguous by-name tag lookups return a structured `AmbiguousTagError` (candidate id/category/path) instead of a pre-rendered message; the CLI's central exit renders the candidate table with a retry-with-ID instruction, `tag remove` is now strict (no more delete-every-same-name), and `tag update` accepts a name plus a `--tag-id` escape hatch.
- 按名歧义改为结构化 `AmbiguousTagError`（候选含 ID/分类/路径），CLI 中央出口统一渲染候选表并提示「换成 ID 重跑」；`tag remove` 收紧为唯一定位（不再同名全删），`tag update` 支持名称入参并用 `--tag-id` 兜底。

## [1.7.16] - 2026-12-08

### Changed / 变更

- `tag` repository deletes only by primary keys (`ByID`/`ByIDs`): the `ByName` multi-row selector is gone and `Service.RemoveTag` resolves name→ids itself, keeping the repo layer's write-by-id rule whole.
- `tag` 仓库删除器只按主键定位（`ByID`/`ByIDs`）：`ByName` 批删选择器移除，名→ID 解析上移到 `Service.RemoveTag`，补齐仓库层「写路径只按 ID」的最后一条例外。

## [1.7.15] - 2026-12-08

### Added / 新增

- `tag.Service.AddTagValueByID`/`RemoveTagValueByID`/`ListTagValuesByID`: id-targeted preset-value methods (existence checked via `FindByID`) behind the WebUI's switched `/api/tags/values` endpoints, which now take `tag_id` instead of `tag_name`.
- 新增 `tag.Service.AddTagValueByID`/`RemoveTagValueByID`/`ListTagValuesByID`：按 ID 定位的预设值方法（经 `FindByID` 校验存在性），WebUI `/api/tags/values` 三端点随之改收 `tag_id`。

## [1.7.14] - 2026-12-08

### Changed / 变更

- Tag-by-name lookups converge on the strict `tagByNameStrict` kernel (miss → NotFound, multiple → ambiguity listing): `AddTagValue`/`RemoveTagValue` no longer guess `tags[0]` when a nested name repeats, and the parent lookup in `UpdateTag` shares the same resolution.
- 按名查标签收敛为严格解析内核 `tagByNameStrict`（未命中 NotFound、多命中列候选报歧义）：`AddTagValue`/`RemoveTagValue` 不再在同名多候选时猜 `tags[0]`，`UpdateTag` 的父标签查找同用该内核。

## [1.7.13] - 2026-12-08

### Changed / 变更

- `file.Service.FindByPath`/`FindByID` answer `serr.NotFoundf` for a missing row instead of `(nil, nil)`, matching `mustFile`; the AI call sites fold their nil branches into the error path.
- `file.Service.FindByPath`/`FindByID` 对缺失行改回 `serr.NotFoundf`（不再 `(nil, nil)`），与 `mustFile` 同构；ai 包调用方的 nil 分支并入错误路径。

## [1.7.12] - 2026-12-08

### Changed / 变更

- `search.buildLeaf` collapses the duplicated `size`/`date` operator ladders into a `comparisonOps` allowlist and the `tag`/`tag_value` branches into one subquery builder; `tag.UpdateTag` extracts `resolveParentChange` so the `newParentTagName` parameter is no longer reassigned as internal control flow.
- `search.buildLeaf` 的 `size`/`date` 重复运算阶梯收敛为 `comparisonOps` 白名单，`tag`/`tag_value` 分支共用一个子查询构造；`tag.UpdateTag` 抽出 `resolveParentChange`，`newParentTagName` 参数不再被重新赋值当控制流。

## [1.7.11] - 2026-12-07

### Removed / 移除

- `TestRepairFileTypesBackfillsBareExtensions`'s tautological `want` entry calling `mediamime.TypeByExtension` — the same function under repair, so the assertion could never fail; the `.md` case shares the untouched fallback branch with the hardcoded unknown-extension case and needs no separate expectation.
- 删除 `TestRepairFileTypesBackfillsBareExtensions` 里复刻被测函数 `mediamime.TypeByExtension` 的同义反复 `want` 项（断言永真）；`.md` 与已硬编码的未知扩展名走同一条不动的 fallback 分支，无需单独期望值。

## [1.7.10] - 2026-12-07

### Removed / 移除

- `videoframe.Extractor`/`FFmpegExtractor`: the single-implementation interface with no fake and no second consumer, duplicating the real seam `ai.FrameExtractor`; ffmpeg extraction is now the plain `videoframe.Extract` function.
- 删除 `videoframe.Extractor`/`FFmpegExtractor`：单实现、无 fake、无第二消费者的重复接缝（真接缝在 `ai.FrameExtractor`），抽帧入口改为包级函数 `videoframe.Extract`。

## [1.7.9] - 2026-12-07

### Removed / 移除

- `tagfile file exists`: its exit-code-as-answer contract was the only reason the CLI layer still needed `os.Exit`; the command and its now-unused `file.Service.IsIndexed` are gone (`info`/`diff` cover the same questions), READMEs updated.
- 删除 `tagfile file exists`：其「退出码作答」契约本是命令层残留 `os.Exit` 的唯一理由，命令与其唯一消费者 `file.Service.IsIndexed` 一并移除（同一问题由 `info`/`diff` 覆盖），README 同步。

## [1.7.8] - 2026-12-07

### Changed / 变更

- The three verbatim copies of the ancestor-walking test-fixture registry (`dbOf`, `promptDBOf`, `graphOf`) collapse into one generic `testdb.Fixture[T]`; no test behavior changes.
- 三份逐字重复的「按测试名向祖先回溯取 fixture」注册表（`dbOf`/`promptDBOf`/`graphOf`）收敛为泛型 `testdb.Fixture[T]`，测试行为不变。

## [1.7.7] - 2026-12-07

### Changed / 变更

- The four CLI tag-printing loops collapse into `util.PrintTagLines`, and `search by-tag`/`query` now print applied tag values like `file info`/`file search` already did.
- CLI 四处标签打印循环收敛为 `util.PrintTagLines`，`search by-tag`/`query` 与 `file info`/`file search` 一致地输出标签值。

## [1.7.6] - 2026-12-07

### Changed / 变更

- The 16 hand-rolled `Fprintln+os.Exit` error blocks in the tag/config/category CLI commands become `RunE` returns, and the `错误:` prefix now lives solely in the single `main.go` exit path, unifying error output across all commands.
- tag/config/category 的 16 处手写「打印+os.Exit」错误样板改为 RunE 返回，`错误:` 前缀收进 main 的唯一出口，全命令报错格式就此统一。

## [1.7.5] - 2026-12-07

### Fixed / 修复

- Search and file-info queries no longer swallow tag-loading failures: `SearchByQuery`/`SearchByQueryPaged` and `GetFileInfo` return the underlying error instead of silently reporting empty tags, so a broken tag lookup is no longer indistinguishable from an untagged file.
- 搜索与文件详情不再吞掉标签加载失败：`SearchByQuery`/`SearchByQueryPaged` 与 `GetFileInfo` 直接返回底层错误，不再静默报空标签，「查标签失败」与「未打标」就此可区分。

## [1.7.4] - 2026-12-07

### Changed / 变更

- Comments that restated signatures, narrated steps or floated dangling design notes are cut down to the single invariant each still pins (backfills, the like-escape-free absence rules, lock/pointer reasons, the root-tag gate).
- 复述签名、逐步叙述算法与悬空设计注记的注释被削减，每条只保留其钉住的单一不变量（回填、缺失即不在结果、锁与指针的存在理由、根标签唯一闸门）。

## [1.7.3] - 2026-12-07

### Removed / 移除

- The unused `SearchOperation` builder in the file repository is deleted; its unescaped LIKE patterns were superseded by `internal/repository/search`.
- 删除文件仓储中未被使用的 `SearchOperation` 构造器；其未转义 LIKE 的老实现早已被 `internal/repository/search` 取代。

## [1.7.2] - 2026-12-07

### Changed / 变更

- AI error-text assertions replace bare digit substrings with fragments bound to their counters, an injected cause marker, and a 1-based frame index that a 0-based regression cannot match.
- AI 错误文案断言将裸数字子串替换为绑定量词的片段、注入的原因标记，以及 0-based 回归无法命中的 1-based 帧序号断言。

## [1.7.1] - 2026-12-07

### Changed / 变更

- Tests that restated the schema enumerations against their own source constants are removed, keeping only the behavioural contracts.
- 移除用测试复述 schema 枚举与源常量对照的用例，仅保留行为契约。

## [1.7.0] - 2026-12-07

### Added / 新增

- The search service exports its condition schema (types with their legal ops, in order) and the AI service exports the task, file-level and refine status enumerations, as the single source served to the WebUI.
- 搜索服务导出条件 schema（类型与各自合法操作符，含顺序），AI 服务导出任务、文件级与精筛状态枚举，作为下发 WebUI 的唯一来源。

## [1.6.2] - 2026-12-07

### Changed / 变更

- The test suite drops the cases that only restated AutoMigrate, pass-through wrappers, constants and SQL shape, keeping the assertions that pin behaviour; source comments are trimmed to the invariants they state.
- 测试套件移除仅复述 AutoMigrate、直通包装、常量与 SQL 形状的用例，保留钉住行为的断言；源码注释精简为所陈述的不变量。

## [1.6.1] - 2026-12-07

### Changed / 变更

- `pkg/mediamime` now owns the single extension→(MIME, kind) media table; `ai.IsMediaFile`/`MediaExts` derive from it and keep only the "model accepts image/video" decision, so the enqueue gate is table-only and deterministic across environments, and the set gains `.ogv`.
- `pkg/mediamime` 成为唯一的「扩展名→(MIME, 大类)」媒体表；`ai.IsMediaFile`/`MediaExts` 由其派生，仅保留「模型接受 image/video」这一决策，入队闸门只查表、跨环境确定，可识别集新增 `.ogv`。

## [1.6.0] - 2026-12-07

### Changed / 变更

- configschema replaces the `StringFormat` enum and `RuleURL` with generic regex matching (`StringPattern`, `PatternURL` preset, `RulePattern`) plus a separate `ValidRegex` check for regex-valued fields, leaving empty-string enforcement to `Required`.
- configschema 移除 `StringFormat` 枚举与 `RuleURL`，改用通用正则匹配（`StringPattern`、`PatternURL` 预设、`RulePattern`）并独立 `ValidRegex` 校验正则类型字段，空串判定统一交由 `Required` 控制。

- `configschema.Rule` and `config.SchemaRuleView` drop the UI-only `Widget` field so the schema API returns semantic types and rules only.
- `configschema.Rule` 与 `config.SchemaRuleView` 移除仅用于前端的 `Widget` 字段，配置 schema 接口仅返回语义类型与规则。

## [1.5.0] - 2026-12-07

### Changed / 变更

- Settings() builds both pipeline stages from a shared stageKeys table and one enumSetting instead of two copy-pasted blocks, ai.MediaExts exports the recognition extension tables derived from the maps IsMediaFile gates on, and the per-stage error prefix in checkEndpoint is gone (vision wording unchanged).
- Settings() 以共享 stageKeys 表与单一 enumSetting 构建两段配置，取代两份复制粘贴；MediaExts 导出与 IsMediaFile 同源的可识别扩展名表；checkEndpoint 的端点前缀机制移除，识图端报错文案原样。

## [1.4.0] - 2026-12-05

### Removed / 移除

- The startup ai_frame_interval migration chain is deleted (external ledger readers, config decimal→fixed-point rewriter, Boot's ledgerPath); upgraded databases without a data_migrations marker may see the value converted twice and need ai_frame_interval checked by hand.
- 删除启动期 ai_frame_interval 迁移链路（外部 ledger 读取、config 小数→定点重写、Boot 的 ledgerPath 形参）；缺 data_migrations 标记的历史升级库可能被二次换算，需手动核对 ai_frame_interval。

## [1.3.0] - 2026-12-05

### Changed / 变更

- Approving a suggestion files the tag through one ON CONFLICT DO NOTHING insert (the unique group/tag/value index absorbs repeats), replacing the pre-check SELECT plus path re-lookup, so a single approve drops from 13 statements to about 6; TagCnt only moves when a row actually lands.
- 审批入库改为一条 ON CONFLICT DO NOTHING 插入（组/标签/值唯一索引吸收重复），取代预检 SELECT 与按路径重查，单条审批从 13 条 SQL 降到约 6 条；TagCnt 只在真正落行时累加。

## [1.2.0] - 2026-12-04

### Changed / 变更

- Rename now shares the upload's bare-filename rule, so backslash- or NUL-containing names are rejected on every platform, and workspace containment has a single relInside check; the file service's repeated path/group lookup boilerplate collapses into mustFile/ownedGroup helpers.
- 重命名与上传共用同一套“纯文件名”校验，含反斜杠或 NUL 的名字在任何平台都被拒绝；工作区越界判定收敛为单一 relInside；文件服务中重复的路径查档/组归属样板收进 mustFile/ownedGroup 助手。

## [1.1.1] - 2026-12-04

### Changed / 变更

- Enqueue skip entries and batch review failures gain a stable machine-readable `code` alongside their human wording, and the tests assert the code instead of Chinese message substrings.
- 入队跳过项与批量审核失败项在人类可读文案之外新增稳定的机器可读 `code`，测试改为断言该 code 而非中文消息子串。

## [1.1.0] - 2026-12-04

### Changed / 变更

- Shared repository helpers (`repo.Page`/`repo.Update`/`repo.EscapeLike`), `FileWithTags` converged into the search service with applied tag values, worker wake-ups moved onto `pkg/eventbus`, the workspace root is resolved inside `NewService`, `ExtractOptions` shrank to the knobs callers set, and duplicated tag-write and unique-race paths were unified.
- 仓储层共享 `repo.Page`/`repo.Update`/`repo.EscapeLike`；`FileWithTags` 收敛到搜索服务并带上标签值；worker 唤醒改用 `pkg/eventbus`；工作区根改由 `NewService` 解析；`ExtractOptions` 收缩为调用方实际设置的旋钮；重复的打标写入与唯一约束竞态处理合并。

### Fixed / 修复

- Tag-group duplicate checks and the recursive diff walk no longer swallow errors: a failed lookup aborts the write, and directories the walk cannot enter are reported in the diff result.
- 标签组重名检查与递归 diff 扫描不再吞掉错误：查询失败即中止写入，无法进入的目录会计入 diff 结果。

## [1.0.9] - 2026-12-04

### Removed / 删除

- Dropped unreachable code paths: task listing `ByFileID`, `Tag.Parent`/`Tag.Children` GORM associations, `DefaultGroupPair.GroupName`, the never-set `vlm` HTTP client, the exported `Registry.RegisterBlock` (and its mutex, since registries are built once), and the unused `ai.Service.ListSuggestions`.
- 删除不可达代码：任务列表 `ByFileID`、`Tag.Parent`/`Tag.Children` GORM 关联、`DefaultGroupPair.GroupName`、从未被赋值的 `vlm` HTTP 客户端、导出的 `Registry.RegisterBlock`（注册表只在装配期构建，连带去锁），以及无调用方的 `ai.Service.ListSuggestions`。

### Changed / 变更

- Fixture schema blocks now reach a registry through `app.WithSchemaBlocks` at construction, `UpdateTag` drops its no-op name re-check, and the CLI drops the dead `isLast` parameter and post-exit return.
- 测试夹具配置块改为经 `app.WithSchemaBlocks` 在装配期注入，`UpdateTag` 去掉空操作的重复名检查，CLI 移除无用的 `isLast` 参数与退出后的死返回值。

## [1.0.8] - 2026-12-04

### Fixed / 修复

- `ListTagValuesBatch` keys preset values by tag id so same-named nested tags no longer overwrite each other in the AI prompt, and `ListTagValues` reports an ambiguous-name error instead of silently picking one tag.
- `ListTagValuesBatch` 改为按标签 ID 归组预设值，不同父级下的同名标签不再在 AI 提示词里互相覆盖；`ListTagValues` 遇同名多标签改为报歧义错误，不再静默任选一个。

## [1.0.7] - 2026-12-04

### Fixed / 修复

- The test scripted client reads its fallback under the lock, decimal migration rejects values that overflow after scaling, approval re-reads the suggestion inside its transaction, and a claim records its live marker under one lock.
- 测试用脚本化 client 在锁内读取默认答案，小数迁移拒绝缩放后溢出的值，审核在事务内重读建议，任务认领与在飞标记同锁写入。

## [1.0.6] - 2026-12-04

### Changed / 变更

- In-flight task lookup filters in SQL instead of loading the file's history, one-of rules render from their options without a JSON round-trip, and unused suggestion/task filters and the VLM version option are gone.
- 在飞任务查询改为 SQL 过滤而非加载整段历史，枚举规则直接从 options 渲染不再 JSON 往返，删除无调用的建议/任务过滤与 VLM 版本选项。

## [1.0.5] - 2026-12-04

### Changed / 变更

- Comments in the AI pipeline, storage and VLM packages state the current contracts, the AI tests share one scripted client instead of four overlapping fakes, SQL-shape and verbatim-copy assertions are gone, `ResolveTagID` reports `serr` kinds, the `AddGroup` alias is gone, and the AI tests assert typed errors instead of Chinese message substrings.
- AI 管线、存储与 VLM 包的注释改为描述当前契约，AI 测试合并为单一脚本化 client，删除 SQL 形态与逐字文案断言，`ResolveTagID` 返回 `serr` 类型，删除 `AddGroup` 别名，AI 测试改用类型化错误断言。

## [1.0.4] - 2026-12-04

### Changed / 变更

- Unused config, file and tag repository operations are gone, the scan-exclude loader dropped its always-nil error, and the tiny-image hash and description-preservation tests now fail when the guard they name is removed.
- 删除无调用的配置/文件/标签仓储操作，扫描排除项加载去掉永远为 nil 的 error，极小图哈希与描述保留测试在移除对应防护时会真正失败。

## [1.0.3] - 2026-12-04

### Fixed / 修复

- The MIME repair also rewrites NULL file types, the decimal migration and ffprobe reject non-finite numbers, tag descendants dedupe overlapping roots, URL validation requires a hostname, suggestion review writes are conditional on the pending state, force-enqueue/finalize/retry share one clear-and-create transaction, a refine rerun derives a missing frame count from its stored raws, and import no longer loops on stat errors or deletes an open file.
- MIME 修复同时重写 NULL 文件类型，小数迁移与 ffprobe 拒绝非有限数，标签后代对重叠根去重，URL 校验要求主机名，建议审核写入带 pending 条件，强制入队/收尾/重试共用同一事务，重新整理按原文行数补齐缺失帧数，导入不再因 stat 错误死循环，也不再删除仍打开的文件。

## [1.0.2] - 2026-12-04

### Fixed / 修复

- Tag values attached to a file stay inside its selected group, the restart sweep cannot fail a task another start already claimed, and a claim lost to a concurrent delete re-selects instead of idling the queue.
- 文件标签值按所属分组隔离，重启清扫不会误杀另一次启动已认领的任务，删除抢走候选行时重新认领而不是让队列休眠。

## [1.0.1] - 2026-12-04

### Changed / 变更

- The post-audit cleanup removes unused service/repository API and test-only scaffolding, derives both AI endpoint stages from one provider table, makes retry atomic, resolves a group target once, range-scans directory prefixes, batches config writes, chunks large group inserts, and reports user errors as `serr` kinds.
- 审计后清理删除无调用的服务/仓储 API 与测试专用脚手架，AI 两个端点阶段合并为一张 provider 表，重试改为事务原子操作，标签组目标只解析一次，目录前缀改区间查询，配置写入批量化，大批量分组插入分批，用户错误统一走 `serr` 类型。

- Descriptions can be cleared explicitly, VLM requests carry a single deadline, repository builders reject unset selectors, and template/command-palette wiring reads the page registry instead of a copied list.
- 描述支持显式清空，VLM 请求只保留一个超时来源，仓储 builder 拒绝未设置的选择条件，模板与命令面板改为读取页面注册表而非复制清单。

## [1.0.0] - 2026-12-03

### Fixed / 修复

- Parent-tag search re-renders its suggestion list, a second worker start is a no-op, refine runs publish their pending state over SSE and name the full failed frame range, per-group tag reads dedupe tags, `SetGroup` never mutates the caller's map, file search fills each tag's values, and the CLI export closes (or removes) its file before returning.
- 父标签搜索重新渲染候选列表，重复启动 worker 变为空操作，整理阶段实时推送 pending 状态并按完整帧区间报错，按组读取标签去重，`SetGroup` 不再改动调用方 map，文件搜索补全标签值，CLI 导出返回前关闭文件（失败则删除）。

- Tiny images hash deterministically instead of producing NaN, the second extraction pass reports caller deadlines and cancellations, a timeout cap below the floor is clamped up, empty exclusive integer ranges are rejected, and the pre-migration backup copies `-wal`/`-shm` sidecars.
- 极小图片哈希不再产生 NaN，第二次抽帧区分调用方超时与取消，低于下限的超时上限被抬平，拒绝端点相等且含开区间的整数约束，迁移前备份同时复制 `-wal`/`-shm`。

- UTF-8 directory paths match at rune boundaries, Ollama omits forced JSON during stage-1 vision recognition when two-stage refine is enabled, search conditions reject invalid type/operator pairs and empty groups, `ExpandDir` stays inside the workspace, the CLI `tag list` preloads its category column, and the CLI no longer panics on unknown files or truncated UTF-8.
- 中文目录路径按 rune 边界匹配，开启两阶段整理时 Ollama 在阶段一识图不再强制 JSON（阶段二纯文本整理仍强制 JSON），搜索条件拒绝非法类型/操作符组合与空条件组，`ExpandDir` 限制在工作区内，CLI `tag list` 预加载分类列，CLI 不再因未知文件或 UTF-8 截断 panic。

- The built-in media table takes precedence over the environment MIME table so `.webm` stays video, and a prompt-build failure no longer leaves `refine_status` pending.
- 内建媒体表优先于环境 MIME 表，`.webm` 不再被判成音频；提示词构建失败不再让 `refine_status` 停在 pending。

- Uploads reject empty or path-like filenames as invalid, failed indexing removes the staged file, and export SQL quotes identifiers with SQLite's double-quote escaping.
- 上传拒绝空名与带路径分隔符的文件名，索引失败时清理已落盘文件，导出 SQL 改用 SQLite 双引号转义标识符。

- Missing config keys can be read as "no setting" without an error, so scans without `scan_exclude` stay quiet.
- 缺失的配置键可以按「无此设置」读取而不报错，未配置 `scan_exclude` 的扫描不再刷错误日志。

### Changed / 变更

- TagFile core reaches 1.0.0; the version change triggers the existing pre-migration database backup.
- TagFile 核心版本升至 1.0.0，版本变更会触发既有的迁移前数据库备份。

- SQLite disk databases enable WAL mode, AI settings/statuses/tag matching/refine prompts and count queries eliminate N+1 and full-table scans, search SQL translation moves into `internal/repository/search`, `taggroup.Service` is retired onto `file.Service`, and `configschema.Validate` validates typed descriptors directly.
- SQLite 磁盘库启用 WAL 模式，AI 配置/状态/标签匹配/整理提示词与计数查询消除 N+1 与全表扫描，搜索 SQL 拼装下沉至 `internal/repository/search`，`taggroup.Service` 收口到 `file.Service` 并下线，`configschema.Validate` 直接按强类型描述符校验。

- `pkg/storage` keeps no global database handle, bootstrap records `core_version` only after a successful migrate, and config blocks are assembled through an explicit registry instead of package `init`.
- `pkg/storage` 不再持有全局数据库句柄，bootstrap 只在迁移成功后写入 `core_version`，配置块改由显式注册表装配而非包 `init`。

- Migration markers move into `internal/repository/migration` with a `(nil, nil)` not-found contract for tag groups, export SQL moves into `internal/repository/export`, and file/tag/search read scan settings, categories, and tag names through sibling services instead of those repositories.
- 数据迁移标记下沉至 `internal/repository/migration`，标签组查询统一按 `(nil, nil)` 表达未找到，导出 SQL 下沉至 `internal/repository/export`，file/tag/search 分别通过 config/category/tag 服务读取扫描设置、分类与标签名而非直连对应仓储。

- File-type repair and the AI frame-interval migration live in their repositories, `App` no longer exports its database handle, file/search use sibling services instead of tag/taggroup repositories, and service-layer guards forbid direct GORM calls and foreign repository imports.
- 文件类型修复与 AI 抽帧间隔迁移下沉到对应仓储，`App` 不再导出数据库句柄，file/search 改用相邻服务而非 tag/taggroup 仓储，并新增服务层静态检查禁止直接调用 GORM 与跨域导入仓储。

## [0.17.11] - 2026-12-03

### Changed / 变更

- Pending suggestion counts can be scoped to a page of file IDs (`CountPendingByFiles`), CLI tag search now builds a `SearchQuery` instead of maintaining a separate `SearchByTags` path, and CLI file/search subcommands return errors through Cobra `RunE`.
- 待审建议计数支持按文件 ID 列表聚合（`CountPendingByFiles`），CLI 标签搜索统一经 `SearchQuery` 执行并移除重复的 `SearchByTags` 路径，CLI 文件与搜索子命令改用 Cobra `RunE` 统一错误处理。

### Fixed / 修复

- Filename and extension `LIKE` filters escape `%`, `_`, and `\`, and `tag.FindOperation.ByParent` now activates the parent filter as intended.
- 文件名与扩展名 `LIKE` 过滤转义 `%`、`_` 与 `\`，修复 `tag.FindOperation.ByParent` 未激活父级过滤条件的问题。

## [0.17.10] - 2026-12-02

### Changed / 变更

- Grouped review pagination now packs whole files under a suggestion budget instead of paging by file.
- 分组审核分页改为在建议条数预算内整包装入文件，不再按文件数分页。

## [0.17.9] - 2026-12-02

### Added / 新增

- File-paged and match-filtered suggestion queries back the grouped review queue.
- 按文件分页与匹配过滤的建议查询，为按文件分组的审核队列提供数据。

## [0.17.8] - 2026-12-02

### Fixed / 修复

- Directory suggestions walk the configured workspace root and return paths relative to it, instead of listing the process working directory.
- 目录联想改为遍历配置的工作目录并返回相对它的路径，不再列出进程当前目录的内容。

## [0.17.7] - 2026-12-01

### Changed / 变更

- Version-change backups embed the previous and current core version in the file name.
- 版本变更时的数据库备份在文件名里带上新旧 core 版本号。

## [0.17.6] - 2026-11-30

### Added / 新增

- Repository and service counts for file totals/completion, pending suggestions and running tasks back the WebUI stats endpoint.
- 仓储与服务层新增文件总数/完成数、待审建议数与运行中任务数的统计，为 WebUI 统计接口提供数据。

## [0.17.5] - 2026-11-29

### Fixed / 修复

- Frame loading, directory expansion, raw preview, upload staging and relative imports resolve against the injected workspace instead of the process working directory, and client-facing refusals (bad name, missing file, directory import) keep their 400/404/409 status.
- 抽帧读取、目录展开、原文件预览、上传落盘与相对路径导入改为基于注入的工作区而非进程工作目录；客户端错误（非法文件名、文件不存在、导入目录）保留 400/404/409 状态码。

## [0.17.4] - 2026-11-29

### Changed / 变更

- Service failures carry a not-found/conflict/invalid kind that the WebUI maps to 404/409/400, with unexpected failures answered as 500 instead of a blanket 400.
- 服务错误带上「不存在/冲突/参数无效」类别，WebUI 据此返回 404/409/400，未预期的失败返回 500 而不是一律 400。

## [0.17.3] - 2026-11-29

### Changed / 变更

- The file service takes its workspace root and metadata directory by injection instead of reading the process working directory per call, and the database can be initialised at an explicit path.
- 文件服务改为注入工作目录与元数据目录，不再在每次调用时读取进程工作目录；数据库支持按显式路径初始化。

## [0.17.2] - 2026-11-29

### Changed / 变更

- AI enqueue and the review gate push their lookups into SQL (path batches, directory prefixes, newest-task grouping, single-row tag lookup), tag listing addresses categories by id, and the autocomplete reads the whole list in one request via `all=1`.
- AI 入队与审核门把查找下推到 SQL（路径批量、目录前缀、最新任务分组、单行标签查找），标签列表按 id 寻址，自动补全改用 `all=1` 单请求取全量。

## [0.17.1] - 2026-11-29

### Changed / 变更

- Tag association writes, scan/import row creation and each AI approval commit in one transaction; the WebUI file detail reports group and tag-query failures instead of rendering empty lists, and directory expand reuses the scan exclude rules and MIME table.
- 标签关联写入、扫描/导入建行与单条 AI 审核改为单事务提交；文件详情页不再把标签组/标签查询失败渲染成空列表，目录展开复用扫描排除规则与 MIME 表。

## [0.17.0] - 2026-11-29

### Changed / 变更

- Repository packages consolidate into `repo.go` plus `query.go`/`mutation.go`, one-off data migrations move from the external ledger file to transactional `data_migrations` rows, and the VLM transport shares one JSON request path.
- 仓储包收敛为 `repo.go` 加 `query.go`/`mutation.go`，一次性数据迁移从外部账本文件改为事务化的 `data_migrations` 记录，VLM 传输共用一条 JSON 请求路径。

## [0.16.0] - 2026-11-29

### Changed / 变更

- Reusable capabilities move from `internal/` into `pkg/` (`eventbus`, `configschema`, `mediamime`, `imghash`, `videoframe`, `vlm`), dead repository pagination is deleted, and a layering test forbids any `pkg/` import of `internal/`.
- 通用能力从 `internal/` 迁入 `pkg/`（`eventbus`、`configschema`、`mediamime`、`imghash`、`videoframe`、`vlm`），删除死代码仓储分页，并新增分层测试禁止 `pkg/` 导入 `internal/`。

## [0.15.1] - 2026-11-29

### Changed / 变更

- Config descriptions are completed and shortened (`scan_exclude`, refine endpoint type, near-duplicate frame threshold); internal comments across the AI, config, and repository layers are trimmed from essay narrative to concise invariant notes, with no behavior change.
- 配置项说明补齐并精简（`scan_exclude`、整理端点类型、近似帧过滤阈值）；AI、config 与仓储层的内部注释由长文叙述压缩为简明的不变量说明，行为不变。

## [0.15.0] - 2026-11-29

### Changed / 变更

- The AI change broadcast moves to a reusable `internal/eventbus.Bus`, and worker lifecycle state (wake, run, live-task marker) groups into `workerCore` behind `Service.w`.
- AI 变更广播改用可复用的 `internal/eventbus.Bus`，worker 生命周期状态（wake、run、在跑任务标记）收拢进 `Service.w` 持有的 `workerCore`。
- Tag path building and tag name/id resolution move from webui api helpers and CLI code into `tag.Service.TagPathsByIDs`/`ResolveTagID`; a `cmd/cli` guard test forbids any `cmd/` import of the repository layer, and `app.App` no longer exports repository fields. `TagPathsByIDs` logs the tag-list failure before falling back to the nil map.
- 标签路径拼接与标签名/ID 解析从 webui api 辅助函数和 CLI 代码下沉为 `tag.Service.TagPathsByIDs`/`ResolveTagID`；`cmd/cli` 守护测试禁止 cmd 层导入仓储包，`app.App` 不再导出仓储字段；`TagPathsByIDs` 回落空路径表前先记录标签列表加载失败的日志。
- AI providers resolve through one `providerRegistry` behind a flat `EndpointConfig`; `Settings.visionEndpoint`/`refineEndpoint` are the only per-stage field mappings, and label/check/client-build all read the registry.
- AI provider 统一经 `providerRegistry` 解析为扁平 `EndpointConfig`：标签、空模型校验、客户端构造都读注册表，per-stage 字段映射只剩 `Settings.visionEndpoint`/`refineEndpoint` 两处。
- Startup hooks move from `bootstrap.InitDB` to `app.Boot` (with `config.Service.SeedDefaults` and `ai.MigrateFrameIntervalStorage`), the scan config block registers from the `file` service, and bootstrap no longer imports the service layer.
- 启动钩子从 `bootstrap.InitDB` 迁入 `app.Boot`（配套 `config.Service.SeedDefaults` 与 `ai.MigrateFrameIntervalStorage`），scan 配置块改由 file 服务注册，bootstrap 不再依赖 service 层。
- Repositories take `*gorm.DB` and services take their dependencies through constructors; `internal/app.New` wires the whole graph for both binaries, CLI commands are built by `NewCmd(a)` factories, and tests use `internal/testdb`.
- 仓储经构造器接收 `*gorm.DB`、服务经构造器接收依赖；`internal/app.New` 为 CLI 与 WebUI 统一装配服务图，CLI 命令改为 `NewCmd(a)` 工厂构建，测试改用 `internal/testdb`。

## [0.14.2] - 2026-11-27

### Changed / 变更

- `file.TreeNode` leaves carry `FileID`, `file.Service.FindByIDs` reads file rows in one batch, paged search builds its query once for count and page, and the unused `resolveTagIDs` is removed.
- `file.TreeNode` 文件叶节点携带 `FileID`，新增 `file.Service.FindByIDs` 批量读取文件行，分页搜索的计数与取页共用一次查询构建，移除未使用的 `resolveTagIDs`。

## [0.14.1] - 2026-11-21

### Fixed / 修复

- Scan and import resolve file types through one `fileTypeByExt` (environment MIME table → built-in media fallback → literal extension), so `.mp4` scans on musl containers store a real media type; `file.RepairFileTypes` repairs slash-less stored types at startup, writing back only changed values.
- 扫描与导入的文件类型统一经 `fileTypeByExt` 判定（环境 MIME 表 → 内置媒体兜底表 → 字面扩展名），musl 容器下 `.mp4` 不再以裸扩展名入库；启动时 `file.RepairFileTypes` 修复无斜杠的存量类型，仅值变化才写回。

## [0.14.0] - 2026-11-20

### Added / 新增

- `file.Service.SuggestDirs` lists workspace-relative directories a scan would walk, pruning `scan_exclude` matches with their subtrees; root excluded, symlinks not descended, parents before children, capped at 500.
- 新增 `file.Service.SuggestDirs`：列出扫描会走到的工作区相对目录，命中 `scan_exclude` 的目录连同子树剪除；根目录不作候选、符号链接不深入、父先于子、上限 500 条。

## [0.13.0] - 2026-11-20

### Added / 新增

- Recognition is a two-stage pipeline: every successful frame's raw answer is archived verbatim in `ai_frame_outputs`; with the refine endpoint on, a text-model pass batches stored frames (20/call) into the tags JSON contract (synonyms normalised, cross-frame duplicates merged); with it off the pipeline stays single-stage over the same archive. Tasks carry `refine_status`.
- 识别拆为「识图 + 整理」两段：每个成功帧的原始回答逐字归档进 `ai_frame_outputs`；开启整理端点后由文本模型把库中帧按每批 20 帧整理进标签 JSON 契约（归一同义词、跨帧合并），关闭时保持单段、直接解析同一份归档。任务行携带 `refine_status`。

- The refine stage has its own `ai_refine_*` endpoint group (9 keys, provider default `off`): the same three endpoint formats as vision, conditional URL/model/key fields, a closed enum that falls back to `off` on garbage, and per-task client construction so config edits apply to the next run.
- 整理端点拥有独立配置组 `ai_refine_*`（9 键，provider 默认 `off`）：与识图相同的三种端点格式、条件显隐的地址/模型/密钥字段、脏值一律回落 `off` 的封闭枚举，客户端按任务构建、改配置下一任务即生效。

- `ai.Service.RefineTask` queues a stage-two-only rerun over a finished task's stored raws (no file read, no frame extraction, no vision call), inserting a new task whose `source_task_id` points at the original vision task and refusing live rows, non-terminal statuses, raw-less sources, refine-off config, and files with a newer run in flight. `DeleteTask` cascades the frame outputs.
- `ai.Service.RefineTask` 入队一次只跑第二段的重新整理（不读文件、不抽帧、不调视觉模型），新建任务的 `source_task_id` 指向原始识图任务，并拒绝在飞行、非终态、无原文、端点未开启与已有更新任务在飞的文件。`DeleteTask` 级联删除帧原文。

### Changed / 变更

- The OpenAI-compatible client's `response_format: json_object` is mode-scoped: sent in off mode and for text-only refine calls, omitted from vision requests in refine mode (the field is now a pointer with `omitempty`).
- OpenAI 兼容客户端的 `response_format: json_object` 按模式分流：off 模式与纯文本整理请求照旧携带，refine 模式的识图请求不再携带（字段改指针加 `omitempty`）。

## [0.12.0] - 2026-11-19

### Added / 新增

- `ai.Service` gained an in-process change hub (`SubscribeChange`/`notifyChange`): every task/suggestion mutation pokes subscribers with a coalescing, non-blocking signal meaning "re-read state"; no schema change.
- `ai.Service` 新增进程内变更 hub（`SubscribeChange`/`notifyChange`）：任务与建议的每次变更都向订阅者发一个可合并、不阻塞的「重读状态」信号；不改 schema。

- `ai.Service.DeleteTask` removes a task with its still-pending suggestions in one status-conditional transaction: a live running task is refused, a claim landing mid-delete loses, and approved/rejected rows stay as history.
- `ai.Service.DeleteTask` 在单事务内按状态条件删除任务及其未审建议：执行中的 running 直接拒绝、删除途中被 worker 抢走则落空拒绝，已通过/已拒绝行保留为审核历史。

### Fixed / 修复

- Vision requests cap answers at 4096 tokens on all three providers (`max_tokens` / `options.num_predict`), ending 「解析模型输出失败: unexpected end of JSON input」 truncations.
- 三个 provider 的视觉请求统一设 4096 token 回答上限（`max_tokens` / `options.num_predict`），终结「解析模型输出失败: unexpected end of JSON input」截断。

- `ParseSuggestions` repairs `["category":…]`-style malformed tags-array elements on JSON syntax errors only, and the repaired text must still decode.
- `ParseSuggestions` 仅在 JSON 语法错误时修复 `["category":…]` 式的畸形 tags 元素，修复后仍须解码成功。

## [0.11.0] - 2026-11-19

### Changed / 变更

- Config copy is minimal: labels state what to fill, descriptions are optional and kept only for facts the label cannot carry; no description means no ⓘ bubble.
- 配置文案极简化：标签直接说明填什么，描述可选且只保留标签传达不了的事实；无描述即无 ⓘ 气泡。

### Added / 新增

- The config schema projects a `required` boolean per input box ("an empty value is illegal"), probed with `""` for singles and `[]` for containers.
- 配置 schema 为每个输入框下发 `required`（语义「空值非法」）：Single 探 `""`、容器探 `[]`。

### Fixed / 修复

- The block registry keeps descriptor declaration order (the settings-page layout contract), and the Ollama fields are declared URL-first to match the other providers' slot order.
- 块注册表保持描述符声明顺序（设置页布局契约），Ollama 字段改为地址在前，与其他 provider 的槽序一致。

## [0.10.0] - 2026-11-19

### Added / 新增

- Vision recognition supports Ollama native (default), OpenAI-compatible, and Anthropic endpoints, selected by `ai_provider` with per-provider conditional URL/model/key fields, masked left-empty-to-keep secrets, hand-written stdlib clients built per task, and byte-sniffed image media types.
- 视觉识别支持 Ollama 原生（默认）、OpenAI 兼容与 Anthropic 端点，经 `ai_provider` 选择，各端点条件显隐地址/模型/密钥，secret 掩码留空不覆盖；客户端为按任务构建的手写标准库 HTTP，图片媒体类型按字节嗅探。

## [0.9.0] - 2026-11-19

### Changed / 变更

- Video recognition feeds the vision model one frame per request; suggestions merge and dedupe across frames, and the task succeeds if any frame did, with failed frames summarised in `error`.
- 视频识别改为逐帧请求视觉模型；建议跨帧合并去重，至少一帧成功即完成，失败帧汇总进 `error`。

- Frame extraction covers the whole video: interval stretches to `max(configured, duration/(maxFrames*10))`, ffmpeg hard-cut detection adds shot boundaries, candidates are thinned to the frame budget, extracted at ≤768px, with a duration-scaled deadline (max 120 s, 2×duration, cap 30 min).
- 抽帧覆盖全片：间隔拉伸为 `max(配置间隔, 时长/(maxFrames*10))`，ffmpeg 硬切检测纳入分镜切换点，候选按帧预算均匀薄化、≤768px 定点抽取，超时随时长伸缩（max(120s, 2×时长)，封顶 30min）。

- The near-duplicate filter uses area-averaged 9×8 dHash, compares against all kept frames, never early-stops, thins uniformly when over budget, and streams from disk keeping only ≤maxFrames in memory.
- 近似帧过滤改用区域平均 9×8 dHash，与所有已保留帧比对、不早停、超预算均匀薄化，流式读盘、内存只留最终 ≤maxFrames 帧。

## [0.8.0] - 2026-11-17

### Changed / 变更

- The config schema moved from a closed `FieldType` enum to an orthogonal model (`ValueType` × `ContainerType` × typed constraints) in the leaf `schema` package, validated at registration; `ai_frame_interval` migrated to a fixed-point wire via an idempotent one-time migration (`ai_frame_interval_fixedpoint_v1`).
- 配置 schema 由封闭 `FieldType` 枚举改为正交模型（`ValueType` × `ContainerType` × 类型化约束），在叶子包 `schema` 声明、注册期校验；`ai_frame_interval` 经一次性幂等迁移（`ai_frame_interval_fixedpoint_v1`）改存定点数。

- Validation, rendering and behaviour are one backend-sourced rule protocol: descriptors decompose into `Rule`s (validate/render/behavior) from a single registry, and server errors and frontend copy render from the same templates.
- 校验、渲染与行为统一为后端单一规则协议：描述符分解为来自唯一注册表的 `Rule`（validate/render/behavior），服务端错误与前端文案同模板渲染。

- Field registration became a block registry (`RegisterBlock`/`Blocks`/`BlockOf`/`Lookup`/`All`) with startup panics on duplicates or illegal defaults; `SetGroup` saves per block and secrets are recognised via `IsSecret()`.
- 字段注册改为块注册表（`RegisterBlock`/`Blocks`/`BlockOf`/`Lookup`/`All`），重复或非法声明启动即 panic；`SetGroup` 按块保存，secret 经 `IsSecret()` 识别。

- Rule `Hint` carries behaviour copy only; per-field usage instructions belong to the descriptor `Description`.
- 规则 `Hint` 只承载行为文案；逐字段用法说明归属描述符 `Description`。

### Removed / 移除

- The legacy `FieldType`/`Field`/`Group` model and its registration/validation surface are deleted; transitional `*InputBox` names folded back to `Validate`/`Lookup`/`All`.
- 旧 `FieldType`/`Field`/`Group` 模型及其注册/校验接口删除；过渡名 `*InputBox` 收拢回 `Validate`/`Lookup`/`All`。

## [0.7.1] - 2026-11-16

### Removed / 移除

- `Service.ListUnknown`/`SearchUnknown` (the advanced area's data source) are gone and `GET /api/config` no longer accepts `?unknown=1`; unknown keys still pass through `Set`/`Update`/`Delete` for the CLI.
- 删除 `Service.ListUnknown`/`SearchUnknown`（高级区数据源），`GET /api/config` 不再接受 `?unknown=1`；未注册键仍经 `Set`/`Update`/`Delete` 透传，CLI 不受影响。

## [0.7.0] - 2026-11-16

### Added / 新增

- Leaf package `internal/service/config/schema` declares the config schema: a closed `FieldType` set and a `Field` carrying label, description, default, bounds, pattern, options, item type, unit, and `ShowIf`.
- 新增叶子包 `internal/service/config/schema` 声明配置结构：封闭 `FieldType` 集合，`Field` 携带显示名、描述、默认值、边界、模式、选项、项类型、单位与 `ShowIf`。

- `schema.Validate(field, value)` checks stored values per type with Chinese messages spelling out the legal range; URL/list/regex rules included, NaN/±Inf rejected, empty string legal for `string`/`text`/`secret`.
- `schema.Validate(field, value)` 按类型校验存量取值，中文报错写明合法区间；含 URL/列表/正则规则，拒绝 NaN 与 ±Inf，`string`/`text`/`secret` 空串合法。

- The registry self-checks at declaration time (duplicate group/key or a rejected default panics at startup) and orders deterministically (`Groups()` by Order+ID, `FieldsOf`/`All` by key).
- 注册表在声明期自检：重复分组/键、非法默认值启动即 panic；排序确定（`Groups()` 按 Order+ID，`FieldsOf`/`All` 按键）。

- Consumers register their own keys in `init`: the `ai` group (5 recognition keys with bounds taken from runtime constants) and `scan` with `scan_exclude`; `bootstrap` blank-imports ai so the CLI seeds the AI keys too.
- 各消费方在 `init` 登记自己的键：`ai` 组 5 个识别键（边界取自运行时常量）与 `scan` 的 `scan_exclude`；`bootstrap` 空导入 ai，CLI 同样播种 AI 键。

- Strict group save: `config.ValidationErrors` plus `Service.SetGroup` — every non-secret field must be present and valid, secrets may be omitted (= unchanged), any failure writes nothing, and a clean map lands in one transaction.
- 整组严格保存：`config.ValidationErrors` + `Service.SetGroup`——非 secret 字段必须出现且合法，secret 可省略（保持不变），任一失败整组零写入，全部通过单事务落库。

- `Service.ListUnknown`/`SearchUnknown` listed registry-unknown keys with filtering before pagination (removed again in 0.7.1).
- `Service.ListUnknown`/`SearchUnknown` 列出未注册键，先过滤后分页（0.7.1 中又删除）。

### Changed / 变更

- `Service.Set`/`Update` validate registered keys before writing (「配置 <key> 不合法: <原因>」); `Delete` refuses known keys and points at 恢复默认; unknown keys still pass through.
- `Service.Set`/`Update` 写入前校验已注册键（「配置 <key> 不合法: <原因>」）；`Delete` 拒绝已知键并指向「恢复默认」；未注册键照旧透传。

- `bootstrap.seedDefaultConfig` walks `schema.All()` and inserts only missing keys; the hand-written defaults list is gone and no table migration is needed.
- `bootstrap.seedDefaultConfig` 遍历 `schema.All()` 只补缺失键；手写默认值清单删除，无需表迁移。

- `ai.MaxFramesLimit` and `ai.MaxDiffThreshold` are exported so schema and WebUI reuse the runtime bounds.
- `ai.MaxFramesLimit`/`ai.MaxDiffThreshold` 改为导出，schema 与 WebUI 复用运行时上界。

## [0.6.0] - 2026-11-14

### Added / 新增

- Ollama vision auto-tagging under `internal/service/ai`: `AITask` (`ai_tasks`) and `AISuggestion` (`ai_suggestions`) tables via `AutoMigrate`, repository in `internal/repository/ai` (chainable builders for list/update), and the worker pipeline (frame extraction, dHash filtering, Ollama client, prompt + parser, sequential `StartWorker`/`StopWorker` with a start sweep that fails orphaned `running` rows 重启中断).
- `internal/service/ai` 落地 Ollama 视觉自动打标：`AITask`/`AISuggestion` 两表随 `AutoMigrate`；`internal/repository/ai` 仓储（列表/更新走链式构造器）；worker 流水线（抽帧、dHash 过滤、Ollama 客户端、提示词与解析、单协程 `StartWorker`/`StopWorker`，启动清扫把遗留 running 行标为 重启中断）。

- `ai.IsMediaFile(name)` gates queueing by extension; `EnqueuePaths`/`EnqueueDir` report every refusal as `SkippedFile{path, reason}` and gate under one mutex so overlapping batches cannot double-queue.
- `ai.IsMediaFile(name)` 按扩展名将开关卡入队；`EnqueuePaths`/`EnqueueDir` 逐条上报 `SkippedFile{path, reason}`，判定在同一把锁下完成，重叠批次不会重复入队。

- Five seeded config keys — `ollama_url`, `ollama_model`, `ai_frame_interval`, `ai_frame_diff_threshold`, `ai_max_frames` — read by `ai.Service.Settings()` with per-key fallback to defaults (threshold 1..64, max frames 1..200 enforced).
- 新增并播种 5 个配置键——`ollama_url`、`ollama_model`、`ai_frame_interval`、`ai_frame_diff_threshold`、`ai_max_frames`——`ai.Service.Settings()` 逐键读取、越界即回退默认（阈值 1..64、帧数 1..200）。

- Suggestions write once per task: capped at 50 rows with the discarded remainder recorded in `error`, parsed fields clamped to column widths in runes; `RetryTask` also accepts stalled `running` rows while a live one is refused 「正在执行中」.
- 建议每任务一次写入：上限 50 条、丢弃部分记入 `error`，解析字段按列宽以 rune 裁剪；`RetryTask` 同时接受无人认领的 `running` 行，执行中的返回「正在执行中」。

- The human review gate: `Approve`/`Reject`/`UpdateSuggestion` — nothing enters the library unapproved; approvals resolve or create tags inside the reviewer's chosen category via the tag/file services, never auto-creating categories or writing the `TagValue` dictionary; per-row failures don't fail the batch.
- 人工审核关口：`Approve`/`Reject`/`UpdateSuggestion`——未经通过不进标签库；通过在审核者选定分类内复用或创建标签（经 tag/file 服务保持一致性），不静默建分类、不写 `TagValue` 字典；单行失败不拖垮整批。

- `ai.Service.FileStatuses(fileIDs)` derives each file's display status from its newest task in two queries; `File.TagDone` stays a manual dimension.
- `ai.Service.FileStatuses(fileIDs)` 以两次查询按最新任务推导文件展示状态；`File.TagDone` 保持人工维度。

### Changed / 变更

- SQLite DSN sets `busy_timeout(5000)` so a second writer waits instead of erroring; the connection pool stays unlimited.
- SQLite DSN 显式 `busy_timeout(5000)`，后发写入者等待而非报锁错误；连接池保持不限。

- 75 new tests across the ai service/repository, `pkg/storage` and `internal/bootstrap`.
- 新增 75 个测试，覆盖 ai 服务/仓储、`pkg/storage` 与 `internal/bootstrap`。

## [0.5.8] - 2026-11-12

### Added / 新增

- `file.Service.RandomFile(scope, exclude)` draws one indexed file for tagging over scopes `todo`/`untagged`/`all`, reporting pool size, remaining, and an `Exhausted` flag; backed by the `file.Repository.Random()` builder (`ORDER BY RANDOM()`) with tests.
- `file.Service.RandomFile(scope, exclude)` 随机抽取已索引文件（范围 `todo`/`untagged`/`all`），返回池量、剩余与 `Exhausted` 标记；底层为 `file.Repository.Random()` 构造器（`ORDER BY RANDOM()`），配测试。

## [0.5.7] - 2026-11-12

### Fixed / 修复

- `ScanDirectory`/`DiffUnindexed` index paths relative to the working directory; directories outside it are rejected.
- `ScanDirectory`/`DiffUnindexed` 按相对工作目录的路径索引；工作目录之外的目录直接拒绝。

- Unbuildable search conditions (unknown `type`/`op`, bad date, empty extension list) return an error instead of silently widening the query; a no-match tag name collapses `has` and no-ops `not_has`.
- 无法构建的搜索条件（未知 `type`/`op`、坏日期、空扩展名列表）返回错误而非静默放宽查询；匹配不到的标签名使 `has` 收敛为空集、`not_has` 不设约束。

- Deleting a tag group decrements `File.TagCnt` by its association count; deleting a tag cascades its `tag_group_tags`/`tag_values` rows, re-parents children, and fixes counters, in one transaction.
- 删除标签组按其关联数递减 `File.TagCnt`；删除标签在单事务内级联清理 `tag_group_tags`/`tag_values`、子标签提根并修正计数。

- `TagFileToGroup`/`UntagFileFromGroup` reject foreign groups, matching the existing ownership checks; `RenameFile` rejects names containing path separators; `ImportFile` creates the default tag group for copied files.
- `TagFileToGroup`/`UntagFileFromGroup` 拒绝外部标签组，与既有归属校验一致；`RenameFile` 拒绝含路径分隔符的名字；`ImportFile` 为复制进来的文件创建默认标签组。

- Regression tests cover the path basis, condition building, deletion cascades, group ownership, and rename constraints.
- 回归测试覆盖路径基准、条件构建、删除级联、组归属与重命名约束。

## [0.5.6] - 2026-08-29

### Changed / 变更

- Added indexes on file path/name, tag name/category/parent, and group-tag `tag_id`; file-tree building O(n²)→O(n); descendant resolution batched into one recursive CTE (`GetDescendantIDsMultiMap`); `ImportFile` and `loadTagsForFiles` switched to single lookups.
- 为文件路径/名、标签名/分类/父级、组关联 `tag_id` 建索引；文件树构建 O(n²)→O(n)；后代解析合并为单条递归 CTE（`GetDescendantIDsMultiMap`）；`ImportFile` 与 `loadTagsForFiles` 改单次查找。

### Added / 新增

- `tag.Repository.FindByIDs`, `GetDescendantIDsMultiMap`, and `search.Service.SearchByQueryPaged` for SQL-level pagination.
- 新增 `tag.Repository.FindByIDs`、`GetDescendantIDsMultiMap` 与 SQL 层分页的 `search.Service.SearchByQueryPaged`。

### Fixed / 修复

- `tag.FindOperation.Exec()` no longer nil-panics without `ByID()`.
- `tag.FindOperation.Exec()` 未调 `ByID()` 时不再空指针 panic。

## [0.5.5] - 2026-08-29

### Added / 新增

- `file.Service.BuildTreeFromDB()` (tree from the database, no filesystem scan) and `ExpandDir(dir)` (indexed + unindexed children via single-level `os.ReadDir` + DB query).
- 新增 `file.Service.BuildTreeFromDB()`（纯数据库建树、不扫文件系统）与 `ExpandDir(dir)`（单层 `os.ReadDir` + DB 查询返回已/未索引子项）。

## [0.5.4] - 2026-08-16

### Added / 新增

- Core version recorded in `.tagfile/core_version`; on a version change the DB is backed up before migration. Version constants centralized (`internal/constant.CoreVersion`, `cmd/webui/constant.WebuiVersion`).
- 核心版本记录于 `.tagfile/core_version`，版本变化时迁移前自动备份数据库；版本常量集中（`internal/constant.CoreVersion`、`cmd/webui/constant.WebuiVersion`）。

## [0.5.3] - 2026-08-16

### Fixed / 修复

- `tag.UpdateTag` returns an explicit cross-category move error with both category names, and `Find().Exec()` applies preloads so names are never blank.
- `tag.UpdateTag` 对跨分类移动返回带两侧分类名的明确错误；`Find().Exec()` 正确应用预加载，分类名不再为空。

## [0.5.2] - 2026-08-16

### Fixed / 修复

- `tag.UpdateTag` takes a parent pointer (`nil` unchanged, `""` to root, name re-parents); root-level duplicate checks filter `parent_id IS NULL`; WebUI treats present-but-empty as move-to-root.
- `tag.UpdateTag` 父标签改指针语义（`nil` 不变、空串移根、传名改父）；根层重名检查按 `parent_id IS NULL` 过滤；WebUI 把「存在但为空」视为移到根层。

## [0.5.1] - 2026-08-16

### Fixed / 修复

- `file.CreateGroup` treats `ErrRecordNotFound` as "no existing group", matching `RenameGroup`.
- `file.CreateGroup` 将 `ErrRecordNotFound` 视为「无同名组」，与 `RenameGroup` 约定一致。

## [0.5.0] - 2026-08-15

### Added / 新增

- `File.TagDone` column with repository/service setters and CLI `file done <path>` (`--undo`); `file info` shows the status.
- 新增 `File.TagDone` 字段与仓储/服务写方法，CLI `file done <路径>`（`--undo` 取消）；`file info` 展示打标状态。

## [0.4.2] - 2026-07-12

### Changed / 变更

- Descendant queries moved to SQLite recursive CTEs (`GetDescendantIDs`/`GetDescendantIDsMulti`); `IncrementTagCnt` uses `gorm.Expr`; `Config.Set` became an upsert with unique indexes on config/category names; search extracted shared `requireTags`/`loadTagsForFiles`.
- 后代查询改用 SQLite 递归 CTE（`GetDescendantIDs`/`GetDescendantIDsMulti`）；`IncrementTagCnt` 改用 `gorm.Expr`；`Config.Set` 改 upsert 并给配置/分类名加 uniqueIndex；搜索提取共享 `requireTags`/`loadTagsForFiles`。

### Fixed / 修复

- Silent error swallowing fixed in 7 places (now logged); group operations distinguish DB errors from not-found; `DeleteGroup` wrapped in a transaction; export table names quoted; BFS queue leak replaced; TOCTOU races on unique constraints handled.
- 修复 7 处静默吞错（现记日志）；标签组操作区分 DB 错误与不存在；`DeleteGroup` 事务包裹；导出表名加引号；BFS 队列内存泄漏修复；唯一约束 TOCTOU 竞态兜底。

## [0.4.1] - 2026-07-12

### Added / 新增

- Batch tag-value lookups: `ListValuesByTagIDs` (repository, single `WHERE IN`) and `ListTagValuesBatch` (service, two queries regardless of input size).
- 标签预设值批量查询：`ListValuesByTagIDs`（单条 `WHERE IN`）与 `ListTagValuesBatch`（服务层固定两次查询）。

## [0.4.0] - 2026-07-12

### Added / 新增

- Structured query builder: `SearchQuery`/`SearchCondition` with recursive nesting over filename/tag/tag_value/size/ext/date conditions; `SearchByQuery` and CLI `tagfile search query`.
- 结构化查询构建器：`SearchQuery`/`SearchCondition` 递归嵌套，支持文件名/标签/标签值/大小/扩展名/日期；新增 `SearchByQuery` 与 CLI `tagfile search query`。

## [0.3.3] - 2026-05-17

### Fixed / 修复

- Eliminated N+1 patterns in file search, tag descendants, default-group creation, and tag-name resolution; `ListByDir` handles the `"."` root path.
- 消除文件搜索、标签后代、默认组创建、标签名解析中的 N+1 查询；`ListByDir` 处理 `"."` 根路径。

### Added / 新增

- `FindByNames`, `CreateGroupsBatch`, `FindByPath`, `SearchFilesWithTags`.
- 新增 `FindByNames`、`CreateGroupsBatch`、`FindByPath`、`SearchFilesWithTags`。

### Removed / 移除

- `FindDescendantIDs`, `FindChildren`, `FindRootsByCategory` (replaced by in-memory adjacency traversal).
- 移除 `FindDescendantIDs`、`FindChildren`、`FindRootsByCategory`（改用内存邻接遍历）。

## [0.3.2] - 2026-05-04

### Added / 新增

- `export` command (database → SQL file).
- 新增 `export` 命令（数据库导出 SQL 文件）。

### Changed / 变更

- CLI tag/untag accept tag names, listing matches on ambiguity.
- CLI 打/去标签支持标签名，重名时列出所有匹配。

### Fixed / 修复

- `TagFile`/`UntagFile` resolve by `tag_id` instead of name.
- `TagFile`/`UntagFile` 改用 `tag_id`，避免同名歧义。

## [0.3.1] - 2026-05-04

### Added / 新增

- `File.TagCnt` maintained automatically via `IncrementTagCnt`.
- 新增 `File.TagCnt` 冗余计数，经 `IncrementTagCnt` 自动维护。

## [0.3.0] - 2026-05-04

### Changed / 变更

- Repository layer restructured into the chainable builder pattern (`Create`/`Find`/`List`/`Update`/`Delete`/`Search`, one file per builder) with selective field updates.
- 仓储层重构为链式 Builder 模式（`Create`/`Find`/`List`/`Update`/`Delete`/`Search`，一 Builder 一文件），支持选择性字段更新。

## [0.2.0] - 2026-05-04

### Added / 新增

- Tag groups: `TagGroup`/`TagGroupTag` models (default group auto-created on scan/import, redundant `file_id` avoids JOINs) and `file group {add,remove,list,tag,untag}` CLI commands.
- 标签组：`TagGroup`/`TagGroupTag` 模型（扫描/导入自动建默认组，冗余 `file_id` 免 JOIN）与 `file group {add,remove,list,tag,untag}` CLI 命令。

### Removed / 移除

- `FileTag`; associations migrated to `TagGroupTag`.
- 移除 `FileTag`，关联迁移至 `TagGroupTag`。

## [0.1.2] - 2026-05-04

### Added / 新增

- `ListFileTags` with pagination and `file tags <path>` CLI command.
- 新增 `ListFileTags` 分页查询与 CLI `file tags <路径>`。

## [0.1.1] - 2026-05-04

### Added / 新增

- `tag update` with cycle detection; the `TagValue` system (`tag value {add,remove,list}`, `file tag --value`, `标签:值` display); regex `scan_exclude` config with seeded defaults; error logging across services.
- 新增 `tag update`（含循环检测）；`TagValue` 标签值体系（`tag value {add,remove,list}`、`file tag --value`、`标签:值` 展示）；正则 `scan_exclude` 配置及默认值播种；服务层全面补错误日志。

### Changed / 变更

- Tag uniqueness scoped to `(parent_id, tag_name)`; file tags unique at `(tag_id, tag_value)`.
- 标签唯一性收敛到 `(parent_id, tag_name)`；文件标签按 `(tag_id, tag_value)` 唯一。

## [0.1.0] - 2026-05-04

### Removed / 移除

- The entire attribute system (models, repo, service, CLI).
- 移除属性系统（模型、仓储、服务、CLI）。

### Added / 新增

- Tree-structured tags (`Tag.ParentID`, `tag add --parent`, `tag list --tree`); search auto-expands parent tags to descendants; `ListTagTree`, `GetDescendantIDs`, `SearchByTagGroups`.
- 树形标签（`Tag.ParentID`、`tag add --parent`、`tag list --tree`）；搜索自动把父标签展开为子孙集合；新增 `ListTagTree`、`GetDescendantIDs`、`SearchByTagGroups`。

### Changed / 变更

- Seed categories merged (`"具体品种"` → `"动物类型"`, `"风景"` → `"场景内容"`); setup scripts, fixtures, and docs updated.
- 种子分类合并（「具体品种」并入「动物类型」，「风景」移入「场景内容」）；初始化脚本、测试数据与文档同步更新。

## [0.0.7] - 2026-05-04

### Changed / 变更

- `internal/service/` and `internal/repository/` reorganised into domain subdirectories, files split by concern.
- `internal/service/` 与 `internal/repository/` 按领域划分子目录，大文件按职责拆分。

### Added / 新增

- Update methods for all entities with service-layer uniqueness checks; fuzzy search for all entities; `RenameFile` (disk + DB atomic).
- 全实体更新方法（服务层唯一性校验）；全实体模糊查询；`RenameFile` 磁盘与数据库原子更新。

### Fixed / 修复

- `CreateBatch` chunks inserts at 100 to stay under SQLite's parameter limit.
- `CreateBatch` 按 100 条分片写入，避免超出 SQLite 参数上限。

## [0.0.6] - 2026-05-03

### Changed / 变更

- Scan state split into `.tagfile/scan_state` and `.tagfile/diff_state`; auto full scan when root mtime moves past the last scan; CLI commands reorganised into sub-packages with shared utils.
- 扫描状态拆分为 `.tagfile/scan_state` 与 `.tagfile/diff_state`；根目录 mtime 晚于上次扫描时间时自动全量扫描；CLI 命令按子包重组并归拢共享工具函数。

### Fixed / 修复

- Removed unused scan-filter code from the service layer.
- 删除服务层未使用的扫描过滤器代码。

## [0.0.5] - 2026-05-01

### Added / 新增

- `file exists`, `file diff [-r]`, and `file scan --full`.
- 新增 `file exists`、`file diff [-r]`、`file scan --full`。

### Changed / 变更

- DB moved to `.tagfile/tagfile.db`; scan state stored in `.tagfile/last_scan`.
- 数据库移至 `.tagfile/tagfile.db`；扫描状态写入 `.tagfile/last_scan`。

### Fixed / 修复

- Scan filters are case-insensitive.
- 扫描过滤器不再区分大小写。

### Performance / 性能

- Scan N+1 eliminated (single indexed-path map load), inserts batched, `WalkDir` replaces `Walk`, redundant `os.Stat` calls dropped.
- 消除扫描 N+1（单次加载已索引路径 map）、批量写入、`WalkDir` 替代 `Walk`、去掉冗余 `os.Stat`。

## [0.0.4] - 2026-05-01

### Added / 新增

- Attribute and config layers (`AttrRepository`/`AttrService`, `ConfigRepository`/`ConfigService`) with `tagfile attribute` and `tagfile config` CLI commands, plus 17 tests.
- 属性与配置两层（`AttrRepository`/`AttrService`、`ConfigRepository`/`ConfigService`）及 `tagfile attribute`、`tagfile config` 命令，附 17 个测试。

### Changed / 变更

- `ImportFile` copies into CWD instead of an `imports/` subdirectory; test workspace and docs updated.
- `ImportFile` 直接复制到当前目录，不再走 `imports/` 子目录；测试工作区与文档同步。

## [0.0.3] - 2026-05-01

### Added / 新增

- File management CLI (`tagfile file {scan,import,list,tag,untag,info,search}`), tag search (`tagfile search tag`), `FileRepository`/`FileService`/`SearchService`, test workspace script, and modular test targets.
- 文件管理 CLI（`tagfile file {scan,import,list,tag,untag,info,search}`）、标签搜索（`tagfile search tag`）、`FileRepository`/`FileService`/`SearchService`、测试工作区脚本与模块化测试目标。

### Fixed / 修复

- `GetTags` preloads `Category`; `ScanDirectory` skips dot entries.
- `GetTags` 预加载 `Category`；`ScanDirectory` 跳过点号项。

## [0.0.2] - 2026-05-01

### Added / 新增

- Category and tag CLIs with repository/service layers (uniqueness validation), a standalone test entry point, and `AGENTS.md`.
- 分类与标签 CLI 及仓储/服务层（唯一性校验）、独立测试入口、`AGENTS.md`。

### Changed / 变更

- GORM debug logging silenced for cleaner CLI output.
- GORM 调试日志改静默，命令行输出更干净。

## [0.0.1] - 2026-04-29

### Added / 新增

- Project-template READMEs (EN/ZH) and this changelog.
- 项目模板 README（中英双语）与本更新日志。

### Notes / 说明

- The repository provides structure and placeholders rather than a finished implementation.
- 当前仓库主要提供目录结构与占位文件。
