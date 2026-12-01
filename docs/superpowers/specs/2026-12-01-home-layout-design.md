# 首页排版与动线调整

## Intent

首页承担「看一眼状态 → 选一个入口 → 开始干活」的动线，但当前的区块顺序把默认折叠的「扫描与导入」夹在「概览」和「常用工作流」之间，统计卡在常见桌面宽度下会排出孤行，且大部分卡片是纯展示、没有入口价值。

## Goals

- 顺序改为：概览（统计卡 + 完成度进度条）→ 常用工作流 → 扫描与导入 → 数据备份。
- 页面目录收敛为 4 项：概览 / 常用工作流 / 扫描与导入 / 数据备份；`#home-progress` 不再单独占锚点，进度条紧跟统计卡。
- 统计卡固定 6 张，桌面 3×2、平板 2 列、移动 1 列（不再用 `auto-fit`）；每张卡改为链接：已索引文件 `/files`、待审建议 `/review#ai-sug-card`、运行中任务 `/review#ai-task-card`、分类标签 `/categories`、标签总数 `/tags`、配置项 `/config`。
- 完成度右侧补百分比读数（复用 `homePage().completionPct()`）。
- 「扫描目录」点击后滚动到「扫描与导入」并展开该卡片；`configGroup` 通用支持 `location.hash` 命中自身 id 时初始展开，使 `/review#ai-enqueue-card`、`/review#ai-sug-card` 不会落在折叠条上。
- 工作流入口分开：发起 AI 识别 → `/review#ai-enqueue-card`，待审队列 → `/review#ai-sug-card`。
- 数据备份卡片改用 `.card-slim`，做成左右单行横条。

## Non-goals

- 不改 `/review`、`/files`、`/config` 等页面自身的结构与样式。
- 不改 `/api/stats` 的字段与语义，不新增后端接口。
- 不改 `sectionNav`、`observeSections` 的滚动高亮机制，不改折叠动画与 `clipBody` 逻辑。

## Constraints

- 「扫描目录」仍是普通锚点 `#home-scan`，无 JS 时至少能滚到卡片；展开是渐进增强。
- 统计卡改成 `<a>` 后必须保留现有 hover 抬升，并补 `color: inherit` / 去下划线与 `:focus-visible` 描边。
- 折叠状态仍以 `configGroup({ id, key, startCollapsed })` 为唯一来源；展开动作视为用户意图，写入 localStorage。
- 测试断言渲染后的 DOM 与 JS 行为，不扫描模板源文本。
- 版本：webui `6.4.11`（`docs/CHANGELOG_webui.md` + `cmd/webui/constant.WebuiVersion`）；本次不动 core。

## Approaches

1. **只调 DOM 顺序与 CSS 栅格**：改动最小，但「扫描目录」仍停在折叠条前，动线问题只解决一半。不选。
2. **顺序 + 栅格 + `configGroup.expand()` 与 hash 展开**（选用）：一处 JS 增强解决首页与 `/review` 两个页面的同一问题，代价是 `configGroup` 多一个公开方法与一个 `expand-section` 窗口事件。
3. **把首页重写成卡片化仪表盘**：需要新布局体系，超出本次范围。不选。

## Decisions

- `#home-progress` 不再保留独立锚点与 id：进度条并进概览区块的视觉范围，目录栏只留 4 项。
- `configGroup` 新增 `expand()`（展开并持久化）；折叠卡挂 `@expand-section.window="if ($event.detail === '<id>') expand()"`，工作流卡用 `$dispatch('expand-section', 'home-scan')` 触发。
- `configGroup.init()` 在读到的状态之后，若 `location.hash` 命中卡片自身的 DOM id 则强制展开（不写回存储）。锚点用的是元素 id（`ai-enqueue-card`、`config-card-<id>`），存储键用的是 `cfg.id`，两者不必相同。
- 统计卡栅格：`repeat(3, minmax(0, 1fr))` ≥ 900px，`repeat(2, ...)` 600–900px 与 < 600px（手机上 2 列比 6 行竖排更省滚动），`repeat(1, ...)` < 420px。
- 数据备份横条：`.card.card-slim` + `.flex-between`，左侧标题与说明，右侧导出按钮。

## Left to the Builder

- 统计卡图标与新链接的组合是否影响可读性（必要时把图标放到底部标签行）。
- 移动端 1 列时统计卡是否需要压缩 `40px` 数字字号。
- 进度条百分比与 `done / files` 读数的排列细节。
