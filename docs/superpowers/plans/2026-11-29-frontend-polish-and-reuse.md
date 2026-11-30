# 前端视觉美化、工作流升级与组件复用 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在保持现有 Teal 玻璃拟态设计语言与 `Go html/template + Alpine.js + 原生分层 CSS` 架构的前提下，系统性提升前端的排版密度、动效质感、核心工作流效率、键盘交互闭环与跨页面组件复用度。

**Architecture:**
- 样式层继续遵循 `cmd/webui/static/css/` 的 `@layer reset, base, layout, components, utilities` 分层与单源原则；新增设计令牌进 `core/variables.css`。
- 通用交互组件与状态原语进 `cmd/webui/templates/partials/` 与 `cmd/webui/static/js/core/`（由 `base.html` 统一加载）。
- 页面级改造成批推进，每完成一组保持 `make fe-check`、`make fe-test` 与 `go test ./cmd/webui/... -count=1` 全绿。

**Tech Stack:** Go `html/template`、Alpine.js、原生 CSS（`@layer` / CSS Variables）、SVG Sprite（`partials/icons.html`）、PhotoSwipe 5、SortableJS。

## Global Constraints

- 分支策略：按 `AGENTS.md` 约定在 `{feat|fix|docs|chore}/{name}` 分支开发，严禁直接在 `master` 提交。
- 版本与变更记录：涉及 `cmd/webui/` 的改动须同步更新 `docs/CHANGELOG_webui.md`（英中对格式）与 `cmd/webui/constant/version.go`。
- 注释纪律：注释只陈述当前不变量，不写历史对比或流程编号。
- 验证命令：`export PATH=$PATH:/usr/local/go/bin && go test ./cmd/webui/... -count=1`、`make fe-check`、`make fe-test`。

---

## Phase 1: 设计令牌、排版与动效基建

### Task 1: CSS 设计令牌补全与字体加载优化

**Files:**
- Modify: `cmd/webui/static/css/core/variables.css`
- Modify: `cmd/webui/static/css/core/base.css`
- Modify: `cmd/webui/static/css/components/forms.css`
- Modify: `cmd/webui/static/css/components/workbench.css`

- [ ] **Step 1: 统一 `z-index` 阶梯令牌**
  在 `variables.css` `@layer base` `:root` 中定义：`--z-sticky: 10`、`--z-dropdown: 50`、`--z-drawer: 100`、`--z-modal: 1000`、`--z-toast: 9999`、`--z-grain: 10000`。
  收拢 `forms.css`（`.card-dropdown-open`）、`workbench.css`（`.wb-head`）、`navigation.css`（`.dropdown`）、`modal.css`、`notifications.css` 的散落魔法数字。
- [ ] **Step 2: 优化字体引入策略**
  评估将 `Noto Sans SC` / `Noto Serif SC` 本地子集化自托管，或在 `@import` 不可用/离线场景下确保系统字体回退栈平滑且无阻塞。
- [ ] **Step 3: 清理模板中的内联 `style` 残留**
  检查并替换 `base.html`、`tag.html`、`search.html`、`review.html`、`file.html`、`file_groups.html` 中的零星内联 `style="..."` 为 `base.css` / 组件类中的语义工具类。

### Task 2: 动效克制化与过渡补齐

**Files:**
- Modify: `cmd/webui/static/css/core/animations.css`
- Modify: `cmd/webui/static/css/components/table.css`
- Modify: `cmd/webui/static/css/components/tree.css`
- Modify: `cmd/webui/static/css/components/modal.css`
- Modify: `cmd/webui/static/css/components/navigation.css`
- Modify: `cmd/webui/static/css/components/workbench.css`

- [ ] **Step 1: 消除列表重绘闪烁**
  缩短 `.card` 交错入场延迟（步长 `0.03s`，上限 `0.15s`）；移除或作用域限制 `tbody tr`、`.tree-file`、`.tree-dir`、`.ft-row` 上全局绑定的 `fadeUpIn`，避免 `x-html` 翻页/筛选/折叠重建 DOM 时整表反复闪烁。
- [ ] **Step 2: 补齐交互微动效**
  - `.modal-overlay` 与 `.modal`：支持关闭退场动画（参考 `toast-leaving` 机制或 `transition-behavior: allow-discrete`）。
  - `.dropdown`：由 `display: none/block` 改为 `opacity` + `translateY(-4px)` 轻量弹出过渡。
  - `.stage-media`：推荐/切换文件时增加图片 `onload` 淡入与加载占位态，避免黑底白闪。
  - `.tabs` / `.segmented`：优化激活态切换的过渡顺滑度。

---

## Phase 2: 核心组件抽离与复用统一

### Task 3: 消除 `search/main.js` 与 Partials 的双源骨架

**Files:**
- Modify: `cmd/webui/templates/partials/tag_search.html`
- Modify: `cmd/webui/templates/partials/select_menu.html`
- Modify: `cmd/webui/templates/search.html`
- Modify: `cmd/webui/static/js/pages/search/main.js`

- [ ] **Step 1: 扩展 Partials 参数**
  为 `tagSearchField` 与 `selectMenuField` 补齐 `OuterClass`、`InputClass`、`DataPath`、`DataField`、`Width` 可选参数，保持其他宿主零破坏。
- [ ] **Step 2: 原型克隆单源化**
  在 `search.html` 放置隐藏 `<template id="qb-proto-tagsearch">` 与 `<template id="qb-proto-selectmenu">`，由 Go 模板单源渲染；`search/main.js` 的 `tagSearchRowHtml` / `selectMenuRowHtml` 改为读取原型并做占位符替换，彻底删除手写重复 HTML 字符串。

### Task 4: 统一左右分栏布局与状态映射

**Files:**
- Modify: `cmd/webui/static/css/layout/layout.css`
- Modify: `cmd/webui/static/css/components/config.css`
- Modify: `cmd/webui/templates/config.html`
- Modify: `cmd/webui/static/js/core/utils.js`
- Modify: `cmd/webui/static/js/pages/review/main.js`

- [ ] **Step 1: 抽象 `.split-layout` 布局原语**
  统一 `tag.html`、`file_detail.html`（`.detail-layout`）与 `config.html`（`.config-layout`）的左栏右内容区布局与响应式堆叠规则，支持 `config.html` 复用 `.dir-resize` 或统一折叠策略。
- [ ] **Step 2: 统一状态徽章映射（`STATUS_META`）**
  将 `review/main.js` 中的任务状态（`queued / running / done / failed`）与 `utils.js` 中的 `AI_STATUS_META`（`running / pending / approved / failed`）收拢到同一份元数据映射表与样式规范。

### Task 5: 确认弹窗语义分级与媒体缩略图预览组件

**Files:**
- Modify: `cmd/webui/templates/base.html`
- Modify: `cmd/webui/static/js/core/stores.js`
- Create: `cmd/webui/templates/partials/file_thumb.html`（或 JS/CSS 预览原语）
- Modify: `cmd/webui/static/css/components/card.css`

- [ ] **Step 1: 扩展 `$store.confirm` 支持非危险确认**
  `showConfirm` 支持 `opts` 对象（`title`、`confirmText`、`variant: 'danger' | 'primary'`），让 `detail.js`「重新识别」等操作不再强制使用红色危险按钮。
- [ ] **Step 2: 新增轻量媒体缩略图 / 悬停预览组件**
  复用 `/api/files/raw/:id` 与 `iconForMime`，提供懒加载缩略图与非媒体文件图标回退，供搜索结果网格、待审队列和文件列表复用。

---

## Phase 3: 排版升级与全局交互闭环

### Task 6: Page Header Bar 升级与全局快捷导航

**Files:**
- Modify: `cmd/webui/templates/base.html`
- Modify: `cmd/webui/static/css/layout/layout.css`
- Modify: `cmd/webui/static/js/core/stores.js`
- Modify: `cmd/webui/static/js/core/events.js`

- [ ] **Step 1: `.page-title` 升级为 Page Header Bar**
  支持右侧插槽（主操作按钮、状态计数或搜索框），释放各页面首屏竖向空间；相应调整 `.detail-layout` 的高度自适应（用 `flex: 1; min-height: 0` 替代硬编码 `calc(100vh - 154px)`）。
- [ ] **Step 2: 补齐 `Ctrl/Cmd + K` 全局搜索闭环**
  在顶栏或侧栏提供通用跳转/搜索入口（或全站可用命令面板），确保在首页、文件页、详情页、待审队列按下 `Ctrl/Cmd + K` 均有明确响应。
- [ ] **Step 3: 侧栏「待审队列」实时角标**
  利用 `subscribeEvents('/api/ai/events')` 在侧边栏导航项旁展示当前待审建议/运行中任务数量角标，打通「发起识别 → 待审」的跨页感知。

---

## Phase 4: 页面级工作流深化

### Task 7: 首页控制台化 (`home.html`)

**Files:**
- Modify: `cmd/webui/templates/home.html`
- Modify: `cmd/webui/static/js/pages/home/main.js`

- [ ] **Step 1: 丰富控制台信息密度**
  补充：待审建议数 / AI 运行中任务状态卡片、打标完成度进度条、高频工作流快捷入口网格（扫描目录、发起 AI 识别、进入待审队列、随机打标）。
- [ ] **Step 2: 优化首页统计取数**
  避免 `home/main.js` 拉取完整文件树并在前端递归计数（若后端后续提供轻量 stats 端点可切换，短期内做好缓存/骨架屏）。

### Task 8: 文件详情工作台键盘流与快捷打标 (`file_detail.html`)

**Files:**
- Modify: `cmd/webui/templates/file_detail.html`
- Modify: `cmd/webui/static/js/pages/file/detail.js`
- Modify: `cmd/webui/static/js/pages/file/recommend.js`

- [ ] **Step 1: 工作台键盘快捷键**
  支持 `/` 聚焦标签搜索框、`Cmd/Ctrl + Enter` 触发「标记完成 / 完成并下一个」、`[` / `]` 切换目录树中相邻文件（非推荐模式）。
- [ ] **Step 2: 舞台信息与推荐进度可视化**
  在 `.stage-foot` 补充图片分辨率 / 音视频时长显示；在推荐流水线区利用 `recTotal` 与 `recRemaining` 渲染细进度条。
- [ ] **Step 3: 常用/最近标签一键贴标**
  在 `tag-add-form` 下方增加最近使用标签芯片栏，点击即可直接为当前文件贴标。

### Task 9: 待审队列高效审核 (`review.html`)

**Files:**
- Modify: `cmd/webui/templates/review.html`
- Modify: `cmd/webui/static/js/pages/review/main.js`

- [ ] **Step 1: 单行快捷操作与过滤**
  建议表每行增加快捷「通过 / 拒绝」图标按钮；顶部工具条增加「全部 / 仅复用 / 仅新词」过滤切换。
- [ ] **Step 2: 列表多选 `Shift + Click` 连选与缩略图预览**
  `createSelection` 增强区间连选能力；文件名列悬停或点击缩略图可快速预览媒体。
- [ ] **Step 3: 折叠「发起识别」表单**
  将顶部「发起识别」卡片改为可折叠面板或按钮弹窗，默认把首屏视野让给「任务状态」与「待审建议」。

### Task 10: 标签管理、文件管理、搜索与配置页细节打磨

**Files:**
- Modify: `cmd/webui/templates/tag.html` & `cmd/webui/static/js/pages/tag/main.js`
- Modify: `cmd/webui/templates/file.html` & `cmd/webui/static/js/pages/file/tree.js`
- Modify: `cmd/webui/templates/search.html` & `cmd/webui/static/js/pages/search/main.js`
- Modify: `cmd/webui/templates/config.html` & `cmd/webui/static/js/pages/config/main.js`
- Modify: `cmd/webui/templates/category.html`

- [ ] **Step 1: 标签管理（`tag.html`）**
  修复 `sidebarItems()` 选中分类后其他分类计数归零的问题；平铺视图补齐 `description` 字段展示并接入 `inlineEditCell`；拖拽时支持悬停折叠节点自动展开。
- [ ] **Step 2: 文件管理（`file.html`）**
  将「扫描目录」「导入文件」收拢为顶部折叠操作条或弹窗，增加文件树按「未索引 / 已索引 / AI 状态」快捷过滤芯片。
- [ ] **Step 3: 标签搜索（`search.html`）**
  搜索条件双向同步到 URL Query（支持刷新保留与分享）；结果区增加「列表 / 缩略图网格」视图切换。
- [ ] **Step 4: 系统配置（`config.html`）**
  增加分组未保存变更（dirty）状态指示与离开确认提醒；增加配置项快捷搜索过滤框。

---

## 收尾与整体验收

- [ ] 跑通全量前端与后端测试：`node --test tests/js/`、`make fe-check`、`export PATH=$PATH:/usr/local/go/bin && go test ./cmd/webui/... -count=1`。
- [ ] 亮色 / 暗色主题、桌面端 / 平板 / 手机端抽屉及表格卡片堆叠全页面人工走查。
- [ ] 更新 `docs/CHANGELOG_webui.md` 与 `cmd/webui/constant/version.go`。
