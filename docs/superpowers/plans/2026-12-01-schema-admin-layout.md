# 场景管理页接入重构后布局 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 `/schemas` 换成与系统配置页同一套页头、可拖拽 rail 与卡片头结构，并让 `schema.css` 真正生效。

**Architecture:** 模板复用 `page-header` + `split-layout` + `panel dir-sidebar` + `dir-resize` + `card/card-header`；样式合并进 `@layer components`；场景条目复用 `.config-nav` 并改成原生 `<button>`；窄屏在 `.schema-page` 作用域内放开 rail 限高。

**Tech Stack:** Go html/template、Alpine.js、原生 CSS `@layer`、Go `net/html` 测试。

**Spec:** `docs/superpowers/specs/2026-12-01-schema-admin-layout-design.md`

## Global Constraints

- 测试只断言渲染后的 DOM / 状态，不对 `.html`、`.js`、`.css` 源文本做子串扫描（`AGENTS.md`）。
- 不新增 API、不改 `internal/` 与 `cmd/webui/api/`。
- 不改文件详情页模板；`.schema-panel`、`.schema-wb`、`.schema-field` 等类保留可用。
- 样式层序固定为 `reset, base, layout, components, utilities`（`core/variables.css`），`schema.css` 必须整体包进 `@layer components`。
- 注释只写当前不变量，不写历史；提交信息用 `feat(webui): ...` / `fix(webui): ...`。
- 关卡：`go test ./... -count=1`、`make fe-check`、`make fe-test`。

## Review Focus

1. 场景名/描述来自用户输入：模板必须只用 `x-text`/静态文本，不得出现 `x-html`（Task 2 测试断言渲染结果中无 `x-html`）。
2. 没有任何场景时，右列不得残留空卡片骨架（Task 2 测试断言卡片位于 `x-for="cur in visibleSchemas()"` 的模板内，空态是独立面板）。
3. 窄屏下 rail 底部的新建表单仍可见（Task 3 手工冒烟，CSS 无自动化覆盖）。
4. 场景条目键盘可达，Tab 能聚焦、Enter/Space 能切换（Task 2 测试断言条目是 `button[type=button]`）。
5. 详情页打标面板在 `schema.css` 加载后仍有玻璃皮肤（Task 3 手工冒烟）。

---

### Task 1: 加载并分层 schema 样式，迁移共享 rail 导航

**Files:**
- Modify: `cmd/webui/templates/base.html`（组件样式区）
- Modify: `cmd/webui/static/css/components/schema.css`（整文件包层）
- Modify: `cmd/webui/static/css/components/config.css:200-215`（移出 `.config-nav` 块）
- Modify: `cmd/webui/static/css/components/navigation.css`（新增 `.config-nav` / `.config-nav-item`）
- Test: `cmd/webui/templates_test.go`

**Interfaces:**
- Produces: `base.html` 加载 `/static/css/components/schema.css`；`.config-nav-item` 同时适用于 `<a>` 与 `<button>`。

- [ ] **Step 1: 写失败测试**

在 `cmd/webui/templates_test.go` 增加 `TestBaseLinksSchemaStyles`：从 `templateFS` 读取 `templates/base.html`，用 `html.Parse` 解析后遍历 `link` 节点，断言存在 `rel=stylesheet` 且 `href="/static/css/components/schema.css"` 的节点。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./cmd/webui/ -run TestBaseLinksSchemaStyles -count=1`
Expected: FAIL，提示缺少 schema.css 的 link。

- [ ] **Step 3: 引入样式**

`base.html` 在 `toolbar.css` 之后、`animations.css` 之前加：

```html
<link rel="stylesheet" href="/static/css/components/schema.css">
```

- [ ] **Step 4: 运行确认通过**

Run: `go test ./cmd/webui/ -run TestBaseLinksSchemaStyles -count=1`
Expected: PASS。

- [ ] **Step 5: 包层**

`schema.css` 全文包进 `@layer components { ... }`，原规则内容不动。

- [ ] **Step 6: 迁移共享 rail 导航样式**

把 `.config-nav`、`.config-nav-item`、`.config-nav-item:hover`、`.config-nav-item.active`、`.config-nav-item .nav-name` 五条规则从 `config.css` 原样搬到 `navigation.css` 的 `@layer components` 内，并给 `.config-nav-item` 补 `width: 100%; background: transparent; border: 0; font: inherit; text-align: left; cursor: pointer;`。`.nav-dirty` 留在 `config.css`。

- [ ] **Step 7: 关卡与提交**

Run: `go test ./cmd/webui/ -count=1 && make fe-check`
Expected: 全部通过。

```bash
git add docs/superpowers/specs/2026-12-01-schema-admin-layout-design.md docs/superpowers/plans/2026-12-01-schema-admin-layout.md
git add cmd/webui/templates/base.html cmd/webui/templates_test.go cmd/webui/static/css/components/schema.css cmd/webui/static/css/components/config.css cmd/webui/static/css/components/navigation.css
git commit -m "feat(webui): load and layer schema styles, share the rail nav list"
```

---

### Task 2: 重建场景管理页骨架

**Files:**
- Modify: `cmd/webui/templates/schema.html`
- Modify: `cmd/webui/static/css/components/schema.css`（admin 段替换为 rail 表单样式）
- Modify: `cmd/webui/responsive_test.go:60-118`（两个清单加 `"schema"`）
- Create: `cmd/webui/schema_page_test.go`

**Interfaces:**
- Consumes（Alpine 方法，签名不变）：`select(id)`、`addSchema()`、`current()`、`visibleSchemas()`、`renameSchema(cur, v)`、`saveDesc(cur, v)`、`canMoveSchema(cur, dir)`、`moveSchema(cur, dir)`、`removeSchema(cur)`、`openEditor(cur, null)`、`moveField(cur, i, dir)`、`removeField(f)`。
- Consumes（模板 partial）：`empty`（`Text`/`Icon`/`Hint`/`Show`）、`inlineEditCell`（`Value`/`OnSave`/`Placeholder`）。
- Produces：渲染后的页面含 `.page-header > h2.page-title`、`aside.panel.dir-sidebar > nav.config-nav > button.config-nav-item`、`div.dir-resize`、`.split-main > .card > .card-header > .toolbar`。

- [ ] **Step 1: 写失败测试**

新建 `cmd/webui/schema_page_test.go`（`package main`），用 `renderPageContent(t, "schema")` + `parseHTML` 写 `TestSchemaPageLayout`，断言：

- 存在 `div.page-header`，其内有 `h2.page-title`；
- 存在 `aside` 同时带 `panel` 与 `dir-sidebar`，其内 `nav.config-nav` 至少有一个 `button` 且 `type="button"`、class 含 `config-nav-item`；
- 存在 `div.dir-resize`，且它与上述 `aside` 在同一个父节点下；
- 存在 `div.split-main`，其内 `div.card` 的 `div.card-header` 里有 `div.toolbar`，工具条内有 `button.btn-primary`；
- 走遍所有元素，不存在 `x-html` 属性；
- `div.card` 所在的 `template` 节点带 `x-for` 属性且值包含 `visibleSchemas()`。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./cmd/webui/ -run TestSchemaPageLayout -count=1`
Expected: FAIL（当前是 `.schema-layout` + `aside.schema-panel`）。

- [ ] **Step 3: 重写模板**

把 `schema.html` 的 admin 部分改成下列结构；弹层部分保持现有 DOM，只把内联样式换成 `.w-full`、`.mt-sm`、`.toolbar`：

```html
<div class="page-header"><h2 class="page-title">场景管理</h2></div>
<div x-data="schemaPage()" class="split-layout schema-page">
  <aside class="panel dir-sidebar">
    <div class="dir-section-title">打标场景</div>
    <nav class="config-nav">
      <template x-for="s in schemas" :key="s.schema_id">
        <button type="button" class="config-nav-item"
                :class="{active: selectedId === s.schema_id}" @click="select(s.schema_id)">
          <span class="nav-name" x-text="s.schema_name"></span>
          <span class="badge" x-text="s.fields.length"></span>
        </button>
      </template>
    </nav>
    <form class="schema-add" @submit.prevent="addSchema()">
      <input x-model="newSchemaName" placeholder="新场景名，如: 评级" required>
      <button type="submit" class="btn btn-primary btn-sm">添加</button>
    </form>
  </aside>
  <div class="dir-resize" role="separator" aria-orientation="vertical" tabindex="0"
       title="拖动调节场景栏宽度，双击恢复默认"></div>
  <div class="split-main">
    <div class="card">
      {{template "empty" (dict "Text" "还没有场景" "Icon" "shapes" "Hint" "在左侧新建第一个打标场景" "Show" "schemas.length === 0")}}
    </div>
    <template x-for="cur in visibleSchemas()" :key="cur.schema_id">
      <div class="card">
        <div class="card-header">
          <h3 class="card-title">{{template "inlineEditCell" (dict "Value" "cur.schema_name" "OnSave" "(v) => renameSchema(cur, v)")}}</h3>
          <div class="toolbar">
            <button class="btn btn-primary btn-sm" @click="openEditor(cur, null)">添加字段</button>
            <button class="btn btn-default btn-sm" @click="moveSchema(cur, -1)" :disabled="!canMoveSchema(cur, -1)">上移</button>
            <button class="btn btn-default btn-sm" @click="moveSchema(cur, 1)" :disabled="!canMoveSchema(cur, 1)">下移</button>
            <button class="btn btn-danger btn-sm" @click="removeSchema(cur)">删除场景</button>
          </div>
        </div>
        <p class="text-muted mb-md">描述：{{template "inlineEditCell" (dict "Value" "cur.description || ''" "OnSave" "(v) => saveDesc(cur, v)" "Placeholder" "填写描述")}}</p>
        {{template "empty" (dict "Text" "该场景还没有字段" "Icon" "shapes" "Hint" "用「添加字段」开始配置" "Show" "cur.fields.length === 0")}}
        <div class="table-wrap" x-show="cur.fields.length > 0">…字段表，每个 td 带 data-label…</div>
      </div>
    </template>
  </div>
</div>
```

字段表保持现有表头/行动作，容器必须是 `.table-wrap`，每个 `<td>` 带 `data-label`。

- [ ] **Step 4: 重写 admin 样式段**

`schema.css` 删除 `.schema-layout`、`.schema-item*`、`.schema-head`、旧 `.schema-add`；保留 `.schema-panel` 玻璃配方与 `.schema-wb` 工作台段；新增 `.schema-add { display: flex; gap: 8px; margin-top: 8px; }` 与 `.schema-add input { flex: 1; min-width: 0; }`。

- [ ] **Step 5: 扩展现有响应式契约**

`responsive_test.go` 的 `TestStackedTableDataLabels` 与 `TestStackedTablesWrappedInTableWrap` 页面清单加 `"schema"`。

- [ ] **Step 6: 运行测试**

Run: `go test ./cmd/webui/ -run 'TestSchemaPageLayout|TestStacked' -count=1`
Expected: PASS（若 `<td>` 落在 `template` 内未被遍历，改断言方式前先确认 `net/html` 已展开 `template` 子节点）。

- [ ] **Step 7: 提交**

```bash
git add cmd/webui/templates/schema.html cmd/webui/static/css/components/schema.css cmd/webui/responsive_test.go cmd/webui/schema_page_test.go
git commit -m "feat(webui): rebuild the schema admin page on the shared rail and card layout"
```

---

### Task 3: 窄屏适配与整体回归

**Files:**
- Modify: `cmd/webui/static/css/components/schema.css`（`@media (max-width: 768px)` 段）

**Interfaces:**
- Consumes: Task 2 的 `.schema-page` 作用域类。

- [ ] **Step 1: 加窄屏规则**

在 `schema.css` 的 `@layer components` 内、工作台段之前加：

```css
@media (max-width: 768px) {
  .schema-page > .dir-sidebar { width: auto; max-height: none; }
  .schema-page .config-nav { flex-direction: row; flex-wrap: wrap; }
  .schema-page .dir-resize { display: none; }
}
```

- [ ] **Step 2: 全量关卡**

Run: `go test ./... -count=1 && make fe-check && make fe-test`
Expected: 全部通过（fe-test 139 项）。

- [ ] **Step 3: 手工冒烟**

启动 `go run ./cmd/webui --source /Users/xingfend/Movies/暂时 --addr :8090`，在 `/schemas` 验证：新增/改名/删除场景、添加/移动/删除字段、拖宽 rail、刷新后宽度保持、缩到 768px 以下条目横排且新建表单可见、Tab 可聚焦条目、详情页打标面板仍有玻璃皮肤。

- [ ] **Step 4: 重新构建并部署容器**

```bash
docker build -t tagfile-webui:tagging-schema .
docker stop tagfile-webui && docker rm tagfile-webui
docker run -d --name tagfile-webui --restart unless-stopped -p 8088:8088 -v "/Users/xingfend/Movies/暂时:/data" tagfile-webui:tagging-schema
curl -s -o /dev/null -w '%{http_code}\n' http://localhost:8088/schemas
```

Expected: `200`。

- [ ] **Step 5: 提交**

```bash
git add cmd/webui/static/css/components/schema.css
git commit -m "fix(webui): keep the schema rail and its add form usable on narrow screens"
```
