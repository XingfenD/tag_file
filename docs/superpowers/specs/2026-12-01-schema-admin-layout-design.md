# 场景管理页接入重构后布局

## Intent

`/schemas` 是 tagging-schema 分支在 WebUI 布局重构之前写的：自带一套 240px 网格和自绘玻璃皮，页头不是 `.page-header`，左栏不能拖宽，右列没有卡片头动作行，空态还摆在面板外。把这一页换成和其它页面同一套结构（页头、可拖拽 rail、卡片头、标准表格），让它看起来属于同一个应用。

## Goals

- 页头走 `.page-header`，因为页面有 `.dir-sidebar`，滚动时自动跟 `--header-progress` 收缩。
- 左栏改为 `.panel.dir-sidebar` + `.dir-resize`，复用 `core/sidebar.js` 的拖拽与 `--dir-sidebar-w` 持久化；条目是场景清单（名称 + 字段数），底部是新建场景表单。
- 右列同一时间只渲染选中的场景：`.card` + `.card-header`（内联改名 + 工具条：添加字段 / 上移 / 下移 / 删除场景）、描述行、字段标准表格。
- 空态跟着所属面板走：没有场景时在右列放一个面板内的 `empty`；有场景但没字段时用卡片内的 `empty`。
- 删除 admin 专有的 `.schema-layout` / `.schema-item*` / `.schema-add` / `.schema-head`，admin 页面不再使用 `.schema-panel`；`.schema-panel` 本体保留给文件详情页。
- 模板内的内联样式一并换成现成工具类（`.w-full`、`.mt-sm`、`.toolbar`）。

## Non-goals

- 不改文件详情页的「打标场景」面板（`.schema-wb`、`.schema-field` 等类保留原样）。
- 不改 API、服务层、字段编辑弹层的数据逻辑（弹层继续用现有 `modal-form` 结构）。
- 不加场景搜索/筛选：场景数量少，多一个输入框反而挡路。

## Constraints

- `card.css` 的内容区纪律：一个内容区一个面板，面板里不套面板；空态必须进它所属的面板。右列用 `.card` 承载，不再往外套一层 `.panel`。
- 页面 rail 的结构约定来自 `2026-11-30-page-rail-and-header-design.md`：`.dir-sidebar` 是面板外壳，宽度取 `--dir-sidebar-w`；有 rail 的页头才做宽度收缩。
- `.split-layout` 在 ≤768px 自动纵向堆叠。场景 rail 在窄屏要保留（否则没法切换场景），只隐藏 `.dir-resize`，并把 rail 宽度改回 `auto`。
- 左栏条目要用 `<button>`，当前 `div @click` 键盘不可达。
- **`schema.css` 目前没有被 `base.html` 引入**（`cmd/webui/` 里零引用），所以 admin 页和详情页打标面板现在都没有样式。必须补 `<link>`，否则所有皮肤改动都不生效。
- 样式层序是 `reset, base, layout, components, utilities`（`core/variables.css` 声明）；`schema.css` 没有 `@layer`，必须包进 `@layer components`，否则未分层规则会压过全站组件层，页面级移动端覆盖也会失效。
- `.schema-panel` 的玻璃配方正被 `file_detail.html:123` 使用，而 `.schema-wb .schema-panel` 只覆盖了 padding。删 admin 用法时必须保留这条基础规则（或把它收进 `.schema-wb` 作用域）。
- `layout.css` 在 ≤768px 给 `.dir-sidebar` 设了 `max-height: 30vh`，会把 rail 底部的新建表单挤出可视区；页面需要自己的覆盖。
- `.config-nav-item` 是按 `<a>` 写的，没有按钮重置，直接套 `<button>` 会带出灰底、边框、居中与不满宽。

## Approaches

1. **完整对齐系统配置页（选用）**：`split-layout` + 可拖拽 rail + 单场景卡片。与配置页共用 `config-nav` 的条目样式，不新增视觉配方。改动集中在模板、少量 CSS，JS 只补选中态与键盘操作。
2. **表面收敛**：补 `page-header`、换 `.panel` / `.card-header`、清内联样式，保留 240px 固定两列。改动最小，但和配置/标签页的手感仍然不一致，rail 也无法拖宽。
3. **改成场景卡片列表**：去掉左栏，每场景一张卡片。信息架构变化大，场景一多页面会很长，且丢失当前「选中即编辑」的心智。

选 1：需求是接入现行布局，2 达不到，3 改了信息架构。

## Decisions

- **布局骨架**：`page-header` 在 `split-layout` 之外（与配置页一致）；`split-layout` 内依次是 `aside.panel.dir-sidebar`、`div.dir-resize`、`div.split-main`。整套挂一个 `schema-page` 类，供页面级移动端覆盖定位。
- **rail 内容**：标题「打标场景」用 `.dir-section-title`；列表复用 `.config-nav` / `.config-nav-item`，字段数用 `.badge`；新建表单固定在 rail 底部，输入框 + 「添加」按钮。
- **rail 导航样式归位**：把 `.config-nav` / `.config-nav-item` 块从 `config.css` 移到 `navigation.css`（`.nav-dirty` 仍是配置页专用，留在 `config.css`），并补齐按钮重置：`width: 100%; background: transparent; border: 0; font: inherit; text-align: left; cursor: pointer;`。
- **右列卡片**：`card-header` 左侧是 `inlineEditCell` 场景名，右侧 `.toolbar` 放「添加字段」（主按钮）与上移/下移/删除（默认/危险按钮）；描述在卡片体顶部单独一行内联编辑。字段表沿用 `.table-wrap` + 标准 `table`，操作列按钮与其它表格一致。
- **空态**：没有场景时右列显示面板内空态；场景存在但无字段时卡片内空态替代表格；「添加字段」只保留卡片头这一处。
- **移动端**：`.schema-page` 下 `.dir-sidebar` 改为 `width: auto; max-height: none`，`.config-nav` 改为 `flex-direction: row; flex-wrap: wrap` 让场景条目横排换行，`.dir-resize` 隐藏；新建表单保持可见。
- **样式引入**：`base.html` 在组件样式之后补 `schema.css`，文件整体包进 `@layer components`。
- **CSS 归属**：`schema.css` 去掉 admin 网格/自绘皮肤，保留 `.schema-panel` 基础配方与工作台段；rail 新建表单样式留在 `schema.css`，其余复用现有类。
- **排序**：沿用「上移 / 下移」按钮，不引入拖拽排序。

## Left to the Builder

- 卡片头工具条的按钮顺序；`inlineEditCell` 在 `<h3>` 里的可点击区域是否要加提示。
- rail 新建表单在窄屏横排条目下的具体排布。

## Testing

- `go test ./... -count=1`：模板解析与现有结构测试不回归；把 `schema` 加入 `TestStackedTableDataLabels` 和 `TestStackedTablesWrappedInTableWrap` 的页面清单，锁住字段表的 `data-label` 与 `.table-wrap` 契约。
- `make fe-check`：模板引用的 JS/CSS 仍然各自被单一模板加载。
- `make fe-test`：JS 逻辑未改，回归确认。
- 手工冒烟：`/schemas` 上新增/改名/删除场景、加字段、移动、拖宽 rail、窄屏切换场景；详情页打标面板仍带玻璃皮肤。
