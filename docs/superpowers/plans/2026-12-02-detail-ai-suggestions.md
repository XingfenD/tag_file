# 文件详情页展示 AI 待审建议实现计划

对应设计文档：`docs/superpowers/specs/2026-12-02-detail-ai-suggestions-design.md`

## 目标

在文件详情工作台（含随机打标模式）的右侧打标面板中就地展示并审核当前文件的 AI 待审建议，与已有标签对照闭环。

## 架构摘要

- 后端 `HandleFileDetail` 复用 `AISvc.ListSuggestionsByFileIDs` 与 `suggestionItems`，将当前文件的 `pending_suggestions` 并入 `FileDetailData`（恒为非 nil 数组）。
- 前端在 `core/utils.js` 抽出共享的编辑建议弹窗 `openSuggestionEditModal` 与失败提示 `reportAiFailures`，供待审队列与详情页共用。
- 详情页 `file_detail.html` 与 `pages/file/detail.js` 在 `.tag-list` 顶部内嵌 `.ai-sug-section`，并将 `pending_suggestions` 纳入 `detailStamp`，复用现有 SSE 无闪烁刷新。

## 任务拆解

### 1. 详情接口返回 `pending_suggestions`
- 修改 `cmd/webui/api/file_detail.go`，新增测试 `cmd/webui/api/file_detail_suggestions_test.go`。
- `FileDetailData` 新增 `PendingSuggestions []AISuggestionItem`（`json:"pending_suggestions"`）。
- `HandleFileDetail` 查询当前文件的 `pending` 建议并经 `rt.suggestionItems` 转换填入（无建议时返回空数组 `[]`）。
- 编写测试覆盖：仅返回当前文件的 `pending` 建议（排除 `approved` / `rejected` 及其他文件），无建议时返回 `[]`。

### 2. 抽取共享的建议编辑弹窗与失败上报 helper
- 修改 `cmd/webui/static/js/core/utils.js`、`cmd/webui/static/js/pages/review/main.js`，补充 `tests/js/utils.test.mjs`。
- 在 `core/utils.js` 提供 `reportAiFailures(failures)` 与 `openSuggestionEditModal(item, allTags, onSaved)`。
- 将 `review/main.js` 的 `reportFailures` 与 `editSuggestion` 迁移为调用共享 helper，确保 `reviewflow.test.mjs` 回归通过。

### 3. 文件详情页 AI 待审分区交互与样式
- 修改 `cmd/webui/static/js/pages/file/detail.js`、`cmd/webui/templates/file_detail.html`、`cmd/webui/static/css/components/workbench.css`，补充 `tests/js/detailflow.test.mjs`。
- `detail.js`：
  - `detailStamp(d)` 纳入 `pending_suggestions` 全部渲染字段；
  - 新增 `aiReviewBusy`、`pendingSuggestions()`、`isDefaultGroupActive()`、`postSuggestionReview(ids, kind)`、`reviewSuggestion(id, kind)`、`reviewAllSuggestions(kind)`、`editPendingSuggestion(item)`；
  - 「全部拒绝」走 `showConfirm` 二次确认；
  - `submitAiTask` 乐观切为 `running` 时同步清空 `detail.pending_suggestions`。
- `file_detail.html` 与 `workbench.css`：
  - 在 `.tag-list` 顶部内嵌 `.ai-sug-section`（无待审时不渲染）；
  - 分区头包含标题、数量徽章、`全部通过`/`全部拒绝`按钮，非默认标签组时显示「通过后将写入默认标签组」轻提示；
  - 单条建议采用双行紧凑排版，右侧使用 `.decision-group` + `.decision-btn--sm`（`soft-approve` / `soft-danger` / `soft`）。
- 前端单测覆盖单条审核、全部通过/拒绝确认、非默认组判断、SSE 指纹刷新与重新识别清理。

### 4. 版本更新与发布验证
- 将 `cmd/webui/constant/version.go` 更新至 `6.6.0`，并在 `docs/CHANGELOG_webui.md` 顶部补充中英文变更记录。
- 运行 `go test ./cmd/webui/... -count=1`、`make fe-test`、`make fe-check` 全量验证。
