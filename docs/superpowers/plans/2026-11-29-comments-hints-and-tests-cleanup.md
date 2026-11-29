# 注释瘦身、前端文案打磨与过拟合测试清理计划

> 目标：清除开发过程遗留的 58 处计划/波次编号注释，压缩 `internal/service/ai/` 与 `cmd/webui/api/ai.go` 中的论文式冗长注释，补齐/精简面向用户的 hint 与配置项 `Description`，并删除 `cmd/webui/` 下过度耦合实现字面量的源码快照测试。全程不改变任何业务逻辑与对外 API 行为。

## 范围与分支约定

- 建议开发分支：`chore/cleanup-comments-hints-tests`（提交前按 `AGENTS.md` 确认不在 `master` 上）
- 涉及范围：
  - Core 注释与配置描述：`internal/service/ai/`、`internal/service/file/config_schema.go`、`internal/service/config/schema/`、`internal/repository/ai/`
  - WebUI 注释、文案与测试：`cmd/webui/*_test.go`、`cmd/webui/api/`、`cmd/webui/templates/`、`cmd/webui/static/`、`tests/js/`、`scripts/check_frontend.sh`
- 通用门禁（每完成一个 Task 运行）：
  ```bash
  export PATH="$PATH:/usr/local/go/bin"
  go build ./... && go vet ./... && go test ./... -count=1
  bash scripts/check_frontend.sh
  node --test tests/js/*.test.mjs
  ```

---

## Task 1：清理过拟合的前端源码快照测试

去掉钉死 CSS 像素值、JS 内部变量名和历史已删代码的脆弱字符串测试，只保留真正守护结构不变量与模板渲染契约的测试。

- **改动文件**：
  - 删除 `cmd/webui/static_test.go`（705 行，17 个测试全部为 CSS/JS/HTML 子串/正则快照门，其中脚本加载契约已由 `scripts/check_frontend.sh` 覆盖，`decodePath` 行为已由 `tests/js/pathstore.test.mjs` 覆盖）。
  - 修改 `cmd/webui/responsive_test.go`：
    - 保留 `TestStackedTableDataLabels`（检查 `<td>` 携带 `data-label`）和 `TestStackedTablesWrappedInTableWrap`（检查表格包裹在 `.table-wrap` 内）；清理注释里的 `docs/superpowers/plans/... Task 2`、`评审哨兵 1` 等过程表述。
    - 删除 `TestStackedTagChipsCanWrap` 和 `TestRowHoverHighlightSingleSource`（CSS 字面量/计数快照）。
  - 合并并删除 `cmd/webui/static_builder_test.go`：
    - 将真正调用 `html/template` 校验转义契约的 `TestSearchBuilderPrototypeRender` 迁入 `cmd/webui/templates_test.go`。
    - 删除 `TestSearchBuilderSingleSource` 和 `TestRecommendModeGating`（源码子串门），移除 `cmd/webui/static_builder_test.go`。
  - 修改 `tests/js/paged.test.mjs:34`：去掉测试名末尾的 ` (Review Focus 3)`。
- **验收标准**：
  - `cmd/webui/` 根目录仅保留 `templates_test.go`、`responsive_test.go`（2 个结构测试）、`home_route_test.go`。
  - 全量 Go 测试与 JS 测试全绿。
- **建议提交**：`test(webui): remove overfitted source-snapshot tests and keep structural/render gates`

---

## Task 2：打磨前端 hint、tooltip 与配置项 `Description`

修正文案错位、砍掉带排版方位词的冗长 help，并补齐用户真正需要的配置项说明。

- **改动文件**：
  - `cmd/webui/static/js/pages/review/main.js`：
    - L490（编辑建议弹窗 `tag_name` 的 `help`）：由「上方输入一个全新标签名，通过时会在该分类下新建；在下方搜索框选中已有标签，通过时会合并到那个标签（复用，不新建）。」精简为「输入新名称将在通过时新建；选择已有标签则直接复用。」（去掉“上方/下方”方位耦合）。
    - L401–402（复用/新词徽章 `title`）：分别精简为「匹配到已有标签，通过时直接复用」与「未匹配到已有标签，通过时按最终名称新建或复用」。
  - `cmd/webui/templates/tag.html:26`：
    - 拖拽把手 `title` 由「拖动调节目录栏宽度，双击恢复默认」修正为「拖动调节分类栏宽度，双击恢复默认」。
  - `cmd/webui/templates/file_detail.html:30`：
    - 错误空态 `Hint` 由写死的「文件可能已被移动或删除，请返回文件列表查看」调整为更中性的「请刷新重试，或返回文件列表确认文件状态」（避免网络/服务端错误误导用户以为文件被删）。
  - `internal/service/file/config_schema.go:28`：
    - `scan_exclude` 的 `Description` 由「输入正则表达式」完善为「按文件或目录名匹配的正则表达式（例如 `^\\.` 忽略隐藏文件）」。
  - `internal/service/ai/config_schema.go`：
    - 为 `KeyDiffThreshold`（近似帧过滤阈值）补充 `Description`：「相邻帧 dHash 汉明距离阈值（1–64）；数值越大去重越激进，保留的帧越少」。
    - 为 `KeyRefineProvider`（整理端点类型）补充 `Description`：「可选的二阶段文本模型，用于汇总多帧识图结果并规整标签；关闭则直接使用单阶段识图结果」。
- **注意**：修改 `config_schema.go` 后，确认 `internal/service/config/seed_test.go`、`internal/service/ai/config_schema_test.go` 与 `cmd/webui/api/config_schema_test.go` 无需硬编码旧 `Description` 字符串（如有则同步更新）。
- **建议提交**：`docs(webui,core): refine user-facing hints, tooltips, and config descriptions`

---

## Task 3：清除全仓过程性注释（58 处）与过时事实注释

剥离所有引用临时开发计划、任务号、波次号、评审编号和已删除旧文件的注释，让每条注释只陈述当前代码事实。

- **清理规则**：
  - 彻底移除以下模式：`Task \d+`、`Wave [0-9a-zA-Z/]+`、`Review Focus ?#?\d*`、`裁决记录`、`评审哨兵 ?\d*`、`spec §[0-9.]+`、`superpowers/(plans|specs)`、`本波`、`计划点名`。
  - 重点清理文件（按命中数排序）：
    - `internal/service/ai/review_test.go`、`internal/service/ai/review.go`、`internal/service/ai/parse.go`、`internal/service/ai/parse_test.go`、`internal/service/ai/worker.go`、`internal/service/ai/worker_test.go`、`internal/service/ai/service.go`、`internal/service/ai/enqueue.go`、`internal/service/ai/enqueue_test.go`、`internal/service/ai/status.go`、`internal/service/ai/status_test.go`、`internal/service/ai/recognize.go`、`internal/service/ai/refine_prompt.go`、`internal/service/ai/refine_prompt_test.go`、`internal/service/ai/ollama.go`、`internal/service/ai/ollama_test.go`、`internal/service/ai/frames_test.go`、`internal/service/ai/diff_test.go`、`internal/service/ai/config_schema.go`、`internal/service/ai/config_schema_test.go`、`internal/service/ai/config_test.go`、`internal/service/ai/migrate.go`、`internal/repository/ai/ai_repo_test.go`
    - `internal/service/config/schema/rules.go`、`internal/service/config/schema/validate_inputbox.go`、`internal/service/config/schema/rules_test.go`、`internal/service/config/service_test.go`
    - `cmd/webui/main.go`、`cmd/webui/templates_test.go`、`cmd/webui/api/file.go`、`cmd/webui/api/ai.go`、`cmd/webui/api/routes_smoke_test.go`
    - `cmd/webui/static/js/pages/config/main.js`、`cmd/webui/static/js/pages/review/main.js`、`cmd/webui/static/js/pages/file/detail.js`、`cmd/webui/static/js/core/utils.js`、`cmd/webui/static/css/components/table.css`
    - `scripts/check_frontend.sh`
  - 同步修正已过时的事实注释：
    - `internal/service/ai/service.go:12`：`Ollama vision auto-tagging service` → 概括为多 Provider 视觉自动打标服务。
    - `internal/service/ai/config.go:52,80`：去掉「bootstrap seeds / data migration in bootstrap」旧引用，改为 `config.Service.SeedDefaults` 与 `MigrateFrameIntervalStorage`。
    - `internal/service/config/schema/rules.go:99,297,405`：删除对已不存在的旧 `validate.go`、`describeRange`、旧 `Field` 模型和旧 `config_field.html` 硬编码历史的描述。
- **验收标准**：
  - 执行 `grep -rnE "Wave [0-9]|Task [0-9]|Review Focus|裁决记录|评审哨兵|spec §|superpowers/(plans|specs)|本波|计划点名" internal cmd pkg tests scripts` 返回 0 行。
- **建议提交**：`docs: strip process/plan reference comments and fix stale docstrings`

---

## Task 4：压缩高密度论文式注释与收尾发布

将注释占比超过 30% 的核心文件压缩到合理信噪比（每个导出的类型/函数保留 1–3 行“职责 + 关键不变量/并发契约”，删除多段假设推演和重复的跨文件叙事）。

- **重点瘦身文件**：
  - `internal/service/ai/query.go`（当前注释占比 58.8%）
  - `internal/service/ai/worker.go`（47.2%）
  - `internal/service/ai/service.go`（41.4%）
  - `internal/service/ai/review.go`（40.0%）
  - `internal/service/ai/status.go`（37.4%）
  - `internal/service/ai/migrate.go`（34.6%，保留核心的“先写账本 fsync 再更新行”顺序说明，精简重复段落）
  - `internal/service/ai/refine_task.go`、`frames.go`、`refine.go`、`diff.go`、`recognize.go`
  - `cmd/webui/api/ai.go`（22.8%，精简 `AITaskItem`、`HandleListAITasks` 等 15+ 行的长段落注释，保留 `.UTC()` 格式化等真正防踩坑的一两句核心说明）
- **保留底线（不要删的注释）**：
  - 并发锁边界与原子性约定（如 `enqueueMu` 防止并发重复入队、`liveTaskID` 区分活任务与死进程残留）。
  - 非显而易见的外部兼容坑（如 `ai.go` 中 `created_at` 与 `updated_at` 时区不一致必须 `.UTC()`、PhotoSwipe 5.4.4 `contentLoad` 事件结构）。
- **收尾与版本记录**：
  - 按 `AGENTS.md` 规范，如仅文档/注释/测试调整且含配置描述更新，同步在 `docs/CHANGELOG.md` 与 `docs/CHANGELOG_webui.md` 补充简洁记录并按需更新版本常量。
  - 跑完通用门禁全部命令，确认工作区干净。
- **建议提交**：`docs(ai,webui): trim verbose essay comments to concise invariants`
