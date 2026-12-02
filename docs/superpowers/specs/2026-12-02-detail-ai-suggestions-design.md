# 文件详情页展示 AI 待审建议 Design

日期：2026-12-02
状态：已批准

## 为什么做

在文件详情工作台（含「随机打标」模式）看图/看片打标时，如果该文件已有 AI 待审建议，用户目前只能看到顶部的「待审」徽章，必须跳到 `/review` 才能查看与通过，脱离了媒体画面，也看不到该文件已有的标签。在详情页就地展示并审核 AI 建议，可以让「看内容 → 对照已有标签 → 审核 AI 建议 / 补充手工标签」在同一屏完成闭环。

## 已定的决定

- **落位与容器纪律**：不新增独立玻璃卡片，也不在 `.tag-panel` 内嵌套面板。AI 待审区作为 `.tag-panel` 内部顶部的内嵌分区（`.ai-sug-section`），与下方「已有标签」共用 `.tag-list` 的垂直滚动区域，用细分隔线隔开。
  - 无待审建议时整块不渲染，不占用空间、不显示空态。
  - 有待审建议时，分区头显示 `AI 待审` + 数量徽章（`.badge-ai-pending`）+ 右侧「全部通过 / 全部拒绝」紧凑按钮；当用户当前停留在非默认标签组 Tab 时，分区头下方附一句轻提示「通过后写入默认组」。
- **单条建议排版（适配 340px 窄面板）**：沿用 `.ft-row` 双行紧凑结构，不放多列表格：
  - 第一行：生效标签名（`final_tag_name`）+ `复用` / `新词` 徽章（复用时 title/副行体现 `matched_tag_path`）；
  - 第二行：分类名 · 标签值（若有，改过原建议时在 title 保留模型原值）+ 右侧 `.decision-group`，使用统一的 `decision-btn--sm`（`soft-approve` 通过、`soft-danger` 拒绝、`soft` 编辑）。
- **审核交互**：
  - 单条通过 / 拒绝、全部通过直接提交；「全部拒绝」走 `showConfirm` 二次确认防误清。
  - 单条编辑复用现有 3 字段编辑弹窗（与待审队列共用共享 helper，不复制弹窗代码）。
  - 审核中按钮置 `disabled`（防连点）；成功后调用现有 `reloadGroupsAndTags()`，一次重取同时刷新待审区、已有标签、头部 `ai_status` 徽章与左侧目录树行。
  - 在工作台点「重新识别」并确认后，乐观更新 `ai_status = 'running'` 时同步清空当前 `detail.pending_suggestions`。
- **数据流与实时同步**：
  - 直接并入 `GET /api/files/detail/*path` 响应，不发额外瀑布流请求。
  - `detailStamp(d)` 纳入 `pending_suggestions` 的全部渲染字段，复用现有的 `/api/ai/events` SSE 静默刷新；后台识别完成或别处审核完毕后，页面自动无闪烁同步。

## API

扩展 `GET /api/files/detail/*path` 的 `detail` 载荷，新增 `pending_suggestions` 字段（始终为数组，无待审时为 `[]`）：

```json
{
  "ok": true,
  "msg": "ok",
  "detail": {
    "file": { "id": 12, "path": "photos/a.jpg", "ai_status": "pending", "...": "..." },
    "groups": [ "..." ],
    "tags": [ "..." ],
    "pending_suggestions": [
      {
        "suggestion_id": 41,
        "file_id": 12,
        "file_path": "photos/a.jpg",
        "category_name": "类型",
        "tag_name": "人像",
        "tag_value": "",
        "final_category_name": "类型",
        "final_tag_name": "人像",
        "final_value": "",
        "matched_tag_id": 7,
        "matched_tag_path": "类型/人像",
        "review_status": "pending"
      }
    ]
  }
}
```

- 元素结构复用现有 `AISuggestionItem`，按 `suggestion_id` 升序排列。
- 写操作全部复用现有端点：`POST /api/ai/suggestions/approve`、`POST /api/ai/suggestions/reject`、`PUT /api/ai/suggestions/:id`，不新增写接口。

## 非目标

- 不在详情页引入「仅复用 / 仅新词」过滤条或多选勾选框（单文件建议条数有限，逐条 + 全部通过/拒绝已足够）。
- 不修改服务端 `AISvc.Approve` 写入默认标签组的语义。
- 不改动 `/review` 待审队列的布局与交互（仅抽共享编辑弹窗与失败提示 helper）。

## 验收

- 有待审建议的文件进入详情页（及随机打标模式）：右侧打标面板顶部展示「AI 待审」分区与条数，无待审建议的文件不渲染该分区。
- 单条通过后该建议从待审区消失并出现在下方已有标签列表，顶部 `ai_status` 与左侧目录树同步更新；全部通过/全部拒绝（带确认）可一次处理该文件全部待审建议。
- 单条编辑保存后待审区立即显示更新后的分类/标签/值。
- 切换到非默认标签组时可见「通过后写入默认组」提示；发起「重新识别」后旧待审建议立即清空。
- 别处审核或后台识别完成触发 SSE 时，详情页待审区无闪烁自动更新。
- `go test ./cmd/webui/... -count=1`、`make fe-test`、`make fe-check` 全部通过。
