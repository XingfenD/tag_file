# 待审建议按文件分组 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 待审建议从「每条标签建议一行」改为「每个文件一组、按文件分页」，让审核者按文件查看和批量处理。

**Architecture:** 服务端先按 `MIN(suggestion_id)` 取一页文件 id，再取这些文件的全部建议；API 用 `group_by=file` 返回 `groups`，平铺 `items` 保持不变。前端用 `sugGroups` 存服务端分组，`after` 把组内建议摊平成现有 `suggestions`，渲染层按 `file_id` 生成文件分组块，复用现有选择、过滤、批量审核逻辑。

**Tech Stack:** Go 1.25 + Gin + GORM（SQLite）、Alpine.js（已 vendor）、纯 CSS、Go `html/template`。

**Spec:** `docs/superpowers/specs/2026-12-02-review-suggestions-by-file-design.md`

## Global Constraints

- **Preflight:** 当前在 `master`，且工作区有未提交的 6.4.13 标签联想失焦/Esc 修复。先按 AGENTS.md 向用户确认分支名并创建分支；把 6.4.13 修复单独提交，再开始本计划，避免两次改动混在一个 commit。
- API 兼容：不带 `group_by=file` 的 `GET /api/ai/suggestions` 必须继续返回 `items`，导航角标等现有调用不动。
- 分页单位：分组模式每页 10 个文件，`pagination.total` 与 `pagination.page_size` 都表示文件；平铺模式仍是 20 条建议/页。
- 页面层级：文件组用 `.sug-file` 分区放在「待审建议」卡片内部，不嵌套第二层玻璃面板。
- 不新增依赖；不引入前端构建步骤。
- 测试门：`go test ./cmd/webui/... -count=1`、`make fe-test`、`make fe-check`。
- WebUI 改动记 `docs/CHANGELOG_webui.md`（英文一句 + 中文一句，条目间空行），同步 `cmd/webui/constant/version.go`。
- 注释只写当前不变量，不写「之前/改为/迁移后」等历史。

## Review Focus

- **空页：** 没有待审建议时分组响应必须是 `groups: []`（不是 `null`），分页隐藏、空态显示；API 测试钉在 Task 2。
- **分页边界：** 第 11 个文件必须整组落到第 2 页，文件组不被拆分；11 文件测试钉在 Task 2。
- **文件记录缺失：** `ai_suggestions.file_id` 指向的 `files` 行不存在时，组头不渲染缩略图与详情链接、显示「文件已不在库里」，且建议仍可操作；API 断言空 `file_path`（Task 2），渲染断言降级文案（Task 3）。
- **服务端过滤：** 切换「全部/仅复用/仅新词」时重置到第 1 页、清空勾选并用 `match=all|reuse|new` 重新拉取（Task 1–3 覆盖）。
- **并发/SSE 空组：** 两次查询之间建议被审核掉时可能出现空组；前端 `visibleGroups()` 丢弃空组，静默刷新指纹不变时不重画；JS 测试钉在 Task 3。
- **分组后的连选顺序与单源全选：** 视觉顺序是「按组、组内按建议」，`sugIds()` 必须返回同一顺序；顶部全选与组头全选均由 `selected` 实时计算；JS 测试钉在 Task 3。
- **分页单位文案：** 分组模式分页必须写「共 N 个文件」，不能沿用「条」；模板测试钉在 Task 4。

---

### Task 1: 按文件分页的仓储与 Service 查询

**Files:**
- Modify: `internal/repository/ai/suggestion.go`
- Modify: `internal/service/ai/query.go`
- Test: `internal/repository/ai/suggestion_group_test.go`（新建）

**Interfaces:**
- Consumes: 现有 `model.AISuggestion`、`Repository.CreateSuggestions`、`SuggestionListOperation`。
- Produces:
  - `func (op *SuggestionListOperation) ByFileIDs(ids []uint) *SuggestionListOperation`
  - `func (op *SuggestionListOperation) ByMatch(match string) *SuggestionListOperation`（`"reuse"` → `matched_tag_id IS NOT NULL`，`"new"` → `matched_tag_id IS NULL`，空/`"all"` 不过滤）
  - `func (r *Repository) ListSuggestionFileIDs(status string, fileID uint, match string, offset, limit int) ([]uint, int64, error)`
  - `func (s *Service) ListSuggestionFileIDs(status string, fileID uint, match string, offset, limit int) ([]uint, int64, error)`
  - `func (s *Service) ListSuggestionsByFileIDs(status, match string, fileIDs []uint) ([]model.AISuggestion, error)`

- [ ] **Step 1: 写失败测试**

Create `internal/repository/ai/suggestion_group_test.go`:

```go
package ai_test

import (
	"reflect"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoAI "github.com/XingfenD/tag_file/internal/repository/ai"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func seedGroupedSuggestions(t *testing.T, repo *repoAI.Repository) {
	t.Helper()
	items := []model.AISuggestion{
		{FileID: 1, TaskID: 1, CategoryName: "c", TagName: "f1a", ReviewStatus: "pending"},
		{FileID: 2, TaskID: 1, CategoryName: "c", TagName: "f2a", ReviewStatus: "pending"},
		{FileID: 1, TaskID: 1, CategoryName: "c", TagName: "f1b", ReviewStatus: "pending"},
		{FileID: 3, TaskID: 1, CategoryName: "c", TagName: "f3a", ReviewStatus: "approved"},
		{FileID: 3, TaskID: 1, CategoryName: "c", TagName: "f3b", ReviewStatus: "pending"},
		{FileID: 3, TaskID: 1, CategoryName: "c", TagName: "f3c", ReviewStatus: "pending"},
	}
	if err := repo.CreateSuggestions(items); err != nil {
		t.Fatal(err)
	}
}

func TestListSuggestionFileIDsPagesByFile(t *testing.T) {
	repo := repoAI.NewRepository(testdb.New(t))
	seedGroupedSuggestions(t, repo)

	// pending 文件按各自最早建议排序：文件 1（建议 1）、文件 2（建议 2）、文件 3（建议 5）。
	ids, total, err := repo.ListSuggestionFileIDs("pending", 0, "", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{1, 2}) || total != 3 {
		t.Fatalf("page 1 = %v total %d, want [1 2] total 3", ids, total)
	}

	ids, _, err = repo.ListSuggestionFileIDs("pending", 0, "", 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{3}) {
		t.Fatalf("page 2 ids = %v, want [3]", ids)
	}

	ids, total, err = repo.ListSuggestionFileIDs("pending", 2, "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{2}) || total != 1 {
		t.Fatalf("file filter = %v total %d, want [2] total 1", ids, total)
	}

	ids, total, err = repo.ListSuggestionFileIDs("approved", 0, "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []uint{3}) || total != 1 {
		t.Fatalf("approved = %v total %d, want [3] total 1", ids, total)
	}
}

func TestListSuggestionsByFileIDsFiltersAndOrders(t *testing.T) {
	repo := repoAI.NewRepository(testdb.New(t))
	seedGroupedSuggestions(t, repo)

	items, total, err := repo.ListSuggestions().ByStatus("pending").ByFileIDs([]uint{1, 3}).Exec()
	if err != nil {
		t.Fatal(err)
	}
	got := make([]uint, 0, len(items))
	for _, item := range items {
		got = append(got, item.SuggestionID)
	}
	if !reflect.DeepEqual(got, []uint{1, 3, 5, 6}) || total != 4 {
		t.Fatalf("suggestions = %v total %d, want [1 3 5 6] total 4", got, total)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/repository/ai -run 'TestListSuggestionFileIDs|TestListSuggestionsByFileIDs' -count=1`

Expected: 编译失败，提示 `ByFileIDs` / `ListSuggestionFileIDs` 未定义。

- [ ] **Step 3: 实现**

In `internal/repository/ai/suggestion.go`:

- `SuggestionListOperation` 增加 `fileIDs []uint` 与 `match string`。
- `ByFileIDs(ids []uint)` 保存 `ids`；`ByMatch(match string)` 保存 `match`（`"reuse"` / `"new"`），在 `Exec()` 的 count 与列表查询中分别追加 `matched_tag_id IS NOT NULL` / `matched_tag_id IS NULL`。
- `Exec()` 的 count 查询和列表查询都在 `taskID` 过滤后追加 `file_id IN ?` 条件（`len(op.fileIDs) > 0` 时）。
- 新增 `ListSuggestionFileIDs(status string, fileID uint, match string, offset, limit int) ([]uint, int64, error)`：
  - 总数：同一组 `review_status` / `file_id` / `match` 过滤下 `Select("COUNT(DISTINCT file_id)").Scan(&total)`。
  - 本页：`SELECT file_id, MIN(suggestion_id) AS first_id ... GROUP BY file_id ORDER BY MIN(suggestion_id)`，`limit > 0` 时加 `OFFSET/LIMIT`，扫描成 `[]struct{ FileID uint }` 后按顺序返回 id。
  - 在同测试文件补充 `match="reuse"` / `match="new"` 的文件分页与过滤断言。

In `internal/service/ai/query.go` add:

```go
func (s *Service) ListSuggestionFileIDs(status string, fileID uint, match string, offset, limit int) ([]uint, int64, error) {
	return s.aiRepo.ListSuggestionFileIDs(status, fileID, match, offset, limit)
}

func (s *Service) ListSuggestionsByFileIDs(status, match string, fileIDs []uint) ([]model.AISuggestion, error) {
	if len(fileIDs) == 0 {
		return nil, nil
	}
	items, _, err := s.aiRepo.ListSuggestions().ByStatus(status).ByMatch(match).ByFileIDs(fileIDs).Exec()
	return items, err
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/repository/ai -run 'TestListSuggestionFileIDs|TestListSuggestionsByFileIDs' -count=1`

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/repository/ai/suggestion.go internal/repository/ai/suggestion_group_test.go internal/service/ai/query.go
git commit -m "feat(ai): page suggestion files for the grouped review queue"
```

---

### Task 2: API `group_by=file` 分组响应

**Files:**
- Modify: `cmd/webui/api/ai.go`
- Test: `cmd/webui/api/ai_suggestions_test.go`（新建）

**Interfaces:**
- Consumes: Task 1 的 `AISvc.ListSuggestionFileIDs`、`AISvc.ListSuggestionsByFileIDs`。
- Produces:
  - `const aiSuggestionFilePageSize = 10`
  - `type AISuggestionGroup struct { FileID uint; FilePath string; Suggestions []AISuggestionItem }`
  - `GET /api/ai/suggestions?group_by=file` → `{ok,msg,groups,pagination}`
  - `func (rt *Router) suggestionItems(suggestions []model.AISuggestion) ([]AISuggestionItem, error)`

- [ ] **Step 1: 写失败测试**

Create `cmd/webui/api/ai_suggestions_test.go`:

```go
package api

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

func seedSuggestionFile(t *testing.T, path string) model.File {
	t.Helper()
	f := model.File{FilePath: path, FileName: filepath.Base(path), FileSize: 1, FileType: "image/jpeg"}
	mustCreate(t, testDB, &f)
	return f
}

func seedSuggestion(t *testing.T, fileID, taskID uint, status, tag string) {
	t.Helper()
	mustCreate(t, testDB, &model.AISuggestion{
		TaskID: taskID, FileID: fileID,
		CategoryName: "类型", TagName: tag,
		FinalCategoryName: "类型", FinalTagName: tag,
		ReviewStatus: status,
	})
}

func TestListAISuggestionsGroupsByFile(t *testing.T) {
	r := newTestEngine(t)
	a := seedSuggestionFile(t, "dir/a.jpg")
	b := seedSuggestionFile(t, "dir/b.jpg")
	seedSuggestion(t, a.FileID, 1, "pending", "a1")
	seedSuggestion(t, a.FileID, 1, "approved", "skip")
	seedSuggestion(t, b.FileID, 1, "pending", "b1")
	seedSuggestion(t, b.FileID, 1, "pending", "b2")
	seedSuggestion(t, 999, 1, "pending", "ghost")

	code, out := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	groups, ok := out["groups"].([]any)
	if !ok || len(groups) != 3 {
		t.Fatalf("groups = %v, want 3 entries", out["groups"])
	}
	first := groups[0].(map[string]any)
	if first["file_id"] != float64(a.FileID) || len(first["suggestions"].([]any)) != 1 {
		t.Fatalf("first group = %v, want file %d with 1 suggestion", first, a.FileID)
	}
	ghost := groups[2].(map[string]any)
	if ghost["file_path"] != "" {
		t.Fatalf("ghost file_path = %q, want empty", ghost["file_path"])
	}
	pg := out["pagination"].(map[string]any)
	if pg["total"] != float64(3) || pg["page_size"] != float64(10) {
		t.Fatalf("pagination = %v, want total 3 page_size 10", pg)
	}

	// 平铺模式必须保持兼容：items 仍在，groups 不出现。
	_, flat := doRequest(t, r, "GET", "/api/ai/suggestions?status=pending", "")
	if _, grouped := flat["groups"]; grouped {
		t.Fatalf("flat response unexpectedly has groups: %v", flat)
	}
	if items, ok := flat["items"].([]any); !ok || len(items) != 4 {
		t.Fatalf("flat items = %v, want 4 pending rows", flat["items"])
	}

	// 空页也必须是数组，前端才能稳定判断 groups.length。
	_, empty := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file&status=rejected", "")
	if groups, ok := empty["groups"].([]any); !ok || len(groups) != 0 {
		t.Fatalf("empty groups = %v, want []", empty["groups"])
	}
}

func TestListAISuggestionsPagesByFile(t *testing.T) {
	r := newTestEngine(t)
	files := make([]model.File, 0, 11)
	for i := 1; i <= 11; i++ {
		f := seedSuggestionFile(t, fmt.Sprintf("dir/f%02d.jpg", i))
		seedSuggestion(t, f.FileID, 1, "pending", fmt.Sprintf("t%02d", i))
		files = append(files, f)
	}

	_, p1 := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file&page=1", "")
	groups1 := p1["groups"].([]any)
	pg1 := p1["pagination"].(map[string]any)
	if len(groups1) != 10 || pg1["total"] != float64(11) || pg1["total_pages"] != float64(2) || pg1["has_next"] != true {
		t.Fatalf("page 1 = %d groups, pagination %v; want 10 groups, total 11, 2 pages", len(groups1), pg1)
	}
	for i := 0; i < 10; i++ {
		g := groups1[i].(map[string]any)
		if g["file_id"] != float64(files[i].FileID) {
			t.Fatalf("page 1 group %d file_id = %v, want %d", i, g["file_id"], files[i].FileID)
		}
	}

	_, p2 := doRequest(t, r, "GET", "/api/ai/suggestions?group_by=file&page=2", "")
	groups2 := p2["groups"].([]any)
	pg2 := p2["pagination"].(map[string]any)
	if len(groups2) != 1 || pg2["has_prev"] != true {
		t.Fatalf("page 2 = %d groups, pagination %v; want 1 group with prev", len(groups2), pg2)
	}
	last := groups2[0].(map[string]any)
	if last["file_id"] != float64(files[10].FileID) {
		t.Fatalf("page 2 file_id = %v, want %d", last["file_id"], files[10].FileID)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./cmd/webui/api -run 'TestListAISuggestions' -count=1`

Expected: FAIL，`groups` 缺失或 `page_size` 仍是 20。

- [ ] **Step 3: 实现**

In `cmd/webui/api/ai.go`:

- 常量区增加 `aiSuggestionFilePageSize = 10`。
- 增加 `AISuggestionGroup`：`FileID uint json:"file_id"`、`FilePath string json:"file_path"`、`Suggestions []AISuggestionItem json:"suggestions"`。
- 把现有 `HandleListAISuggestions` 中「收集 fileIDs/tagIDs → filesOf → TagPathsByIDs → 构造 items」抽成 `suggestionItems(suggestions []model.AISuggestion) ([]AISuggestionItem, error)`；平铺分支改调它，行为不变。
- 解析可选 `match := c.Query("match")`（允许 `""`、`"all"`、`"reuse"`、`"new"`，其余返回 400 `"无效的匹配过滤参数"`）。
- 在解析 `status` / `fileID` / `match` 后加 `group_by=file` 分支：
  - `parsePagination(c, 0, aiSuggestionFilePageSize)`，offset 用文件页计算。
  - `ListSuggestionFileIDs(status, fileID, match, offset, pg.PageSize)` → `computePagination(total, page, 10)` → `ListSuggestionsByFileIDs(status, match, ids)` → `suggestionItems`。
  - 按 `ids` 顺序建组；`FilePath` 取组内第一条建议的 `FilePath`；组内无建议时 `Suggestions` 用 `[]AISuggestionItem{}`，保证 JSON 是 `[]` 不是 `null`。
  - 返回 `{"groups": groups, "pagination": pg}`，然后 `return`，不进入平铺查询。
- 平铺分支也透传 `.ByMatch(match)`，保持两侧过滤语义一致；在 `ai_suggestions_test.go` 补充 `match=reuse` / `match=new` 与非法 `match` 返回 400 的测试。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./cmd/webui/api -run 'TestListAISuggestions' -count=1`

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add cmd/webui/api/ai.go cmd/webui/api/ai_suggestions_test.go
git commit -m "feat(webui): return suggestions grouped by file"
```

---

### Task 3: 前端分组渲染与文件级选择

**Files:**
- Modify: `cmd/webui/static/js/pages/review/main.js`
- Modify: `cmd/webui/templates/review.html`
- Modify: `cmd/webui/static/css/components/table.css`
- Test: `tests/js/reviewflow.test.mjs`
- Test: `tests/js/reviewtable.test.mjs`

**Interfaces:**
- Consumes: Task 2 的 `groups` 响应；现有 `loadPaged`、`createSelection`、`fileThumbHtml`、`fileDetailHref`、`escHtml`、`iconHtml`。
- Produces:
  - state `sugGroups: []`
  - `visibleGroups(): Array<{file_id, file_path, suggestions}>`（过滤掉并发窗口期产生的空组）
  - `sugIds(): uint[]`（按 `visibleGroups()` 的视觉顺序展开）
  - `fileAllSelected(group): boolean`（由 `selected` 单源实时计算）
  - `toggleFile(fileID, checked): void`
  - `sugGroupsHtml(): string`
  - DOM `data-action="toggle-file" data-file-id="…"`

- [ ] **Step 1: 写失败测试**

In `tests/js/reviewflow.test.mjs` add:

```js
test('setSugFilter resets page, clears selection and fetches with match param', async () => {
  const urls = [];
  const { obj } = loadReviewPage({
    API: {
      get: async (url) => {
        urls.push(url);
        return { ok: true, groups: [], pagination: { page: 1, total: 0, total_pages: 0 } };
      },
    },
  });
  obj.sugPage = 3;
  obj.selected = [1, 2];

  await obj.setSugFilter('reuse');

  assert.equal(obj.sugPage, 1);
  assert.deepEqual(obj.selected, []);
  assert.equal(urls[0], '/api/ai/suggestions?group_by=file&page=1&match=reuse');
});

test('sugIds follows the grouped render order so shift selection stays contiguous', () => {
  const { obj } = loadReviewPage();
  obj.sugGroups = [
    { file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(10)] },
    { file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(2), file_id: 2 }, { ...sug(3), file_id: 2 }] },
  ];
  assert.deepEqual(obj.sugIds(), [1, 10, 2, 3]);
});

test('toggleFile selects and clears every suggestion in one file', () => {
  const { obj } = loadReviewPage();
  obj.sugGroups = [
    { file_id: 1, file_path: 'a.jpg', suggestions: [sug(1), sug(2)] },
    { file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(3), file_id: 2, file_path: 'b.jpg' }] },
  ];
  obj.selected = [];

  obj.toggleFile(1, true);
  assert.deepEqual(obj.selected.slice().sort(), [1, 2]);
  assert.equal(obj.fileAllSelected(obj.visibleGroups()[0]), true);

  obj.toggleFile(1, false);
  assert.deepEqual(obj.selected, []);
});

test('grouped suggestion load flattens groups, drops empty groups and prunes stale selection', async () => {
  const urls = [];
  const { obj } = loadReviewPage({
    API: {
      get: async (url) => {
        urls.push(url);
        return {
          ok: true,
          groups: [
            { file_id: 1, file_path: 'a.jpg', suggestions: [sug(1)] },
            { file_id: 2, file_path: 'b.jpg', suggestions: [{ ...sug(2), file_id: 2, file_path: 'b.jpg' }] },
            { file_id: 3, file_path: 'c.jpg', suggestions: [] },
          ],
          pagination: { page: 1, total: 3, total_pages: 1 },
        };
      },
    },
  });
  obj.selected = [99];

  await obj.loadSuggestions(false);

  assert.equal(urls[0], '/api/ai/suggestions?group_by=file&page=1');
  assert.deepEqual(obj.sugGroups.map((g) => g.file_id), [1, 2, 3]);
  assert.deepEqual(obj.suggestions.map((s) => s.suggestion_id), [1, 2]);
  assert.deepEqual(obj.visibleGroups().map((g) => g.file_id), [1, 2]); // 空组不渲染
  assert.deepEqual(obj.selected, []);
});
```

In `tests/js/reviewtable.test.mjs`, add missing-file coverage and render groups:

```js
const suggestion = {
  suggestion_id: 9, file_id: 1, file_path: 'dir/a.mp4', matched_tag_path: 'type/x',
  final_category_name: 'c', category_name: 'c', final_tag_name: 't', tag_name: 't',
  final_value: 'v', tag_value: 'v',
};
obj.sugGroups = [
  { file_id: 1, file_path: 'dir/a.mp4', suggestions: [suggestion] },
  { file_id: 2, file_path: '', suggestions: [{ ...suggestion, suggestion_id: 10, file_id: 2, file_path: '' }] },
];
// ...
const html = obj.taskRowsHtml() + obj.sugGroupsHtml();
assert.equal((html.match(/class="sug-file-head"/g) || []).length, 2, 'one header per file expected');
assert.ok(html.includes('文件已不在库里'), 'missing-file fallback is not rendered');
```

- [ ] **Step 2: 跑测试确认失败**

Run: `make fe-test`

Expected: FAIL，提示 `visibleGroups` / `toggleFile` / `sugGroupsHtml` 未定义。

- [ ] **Step 3: 实现数据与渲染**

In `cmd/webui/static/js/pages/review/main.js`:

1. 建议列表 spec 改为分组加载：
   - `fetch: function(s) { var u = '/api/ai/suggestions?group_by=file&page=' + s.sugPage; if (s.sugFilter === 'reuse' || s.sugFilter === 'new') u += '&match=' + s.sugFilter; return API.get(u); }`
   - `itemsKey: 'sugGroups'`、`dataKey: 'groups'`、`pageKey/pagKey/loadingKey/errMsg/warnMsg` 保持现值。
   - `stampOf(groups, p)` 指纹包含 `page`、`total`、每组 `file_id`/`file_path`，以及每条建议的 `suggestion_id, review_status, final_category_name, category_name, final_tag_name, tag_name, final_value, tag_value, matched_tag_path, file_path`。
   - `after(p)`：把 `sugGroups[].suggestions` 依次推入 `p.suggestions`，再 `p.pruneSelected()`。
2. 状态区增加 `sugGroups: []`；保留 `suggestions: []` 作为摊平后的数据。
3. `setSugFilter(f)`：若 `this.sugFilter === f` 直接返回；否则更新 `sugFilter = f`，重置 `sugPage = 1`、`lastToggledId = 0`、`selected = []`、`sugStamp = ''`，并调用 `this.loadSuggestions(false)` 重新拉取。
4. 新增 `visibleGroups()`：返回 `this.sugGroups` 中 `suggestions && suggestions.length > 0` 的组（兜底过滤并发窗口期空组）。
5. 新增 `fileAllSelected(g)`：由 `this.selected` 实时计算，组内非空且每条建议 id 都在 `this.selected` 中才为 true。
6. 新增 `toggleFile(fileID, checked)`：遍历 `visibleGroups()` 中目标文件，逐条 `sel.toggle.call(this, id, checked)`；随后把 `lastToggledId` 归零。
7. 把 `sugIds()` 改为按 `visibleGroups()` 顺序展开（先组、组内按建议），`toggleOne` 的 shift 连选依赖它。
8. 用 `sugRowHtml(s)` / `sugGroupHtml(g)` / `sugGroupsHtml()` 替代 `sugRowsHtml`：
   - 行内列：选择、分类、标签、值、识别匹配、操作；沿用现有 `valueCell`、按钮 HTML、`data-label`。
   - 组头：`<section class="sug-file">` + `<div class="sug-file-head">`，内含 `data-action="toggle-file" data-file-id` 复选框（`checked` 由 `fileAllSelected(g)` 决定）、`fileThumbHtml(file_id, file_path, 'file-thumb-sm file-thumb-preview')`、`<a class="sug-file-path" href=fileDetailHref>` 全路径、`<span class="badge">N 条</span>`；`file_path` 为空时不渲染缩略图与链接，显示 `<span class="text-muted">文件已不在库里</span>`。
   - 组内表格：`<thead>` 列为选择、分类、标签、值、识别匹配、操作（无文件列）；`<tbody>` 为 `sugRowHtml` 拼接。
   - `sugGroupsHtml()` 对 `visibleGroups()` 逐组调用 `sugGroupHtml` 后 join。
9. `change` 委托增加 `'toggle-file'`：读 `data-file-id` 与 `el.checked`，调用 `toggleFile`。

- [ ] **Step 4: 更新模板**

In `cmd/webui/templates/review.html`「待审建议」卡片：

- 工具栏增加 `<label class="checkbox-label"><input type="checkbox" id="ai-select-all" data-action="select-all" :checked="allSelected()"> 全选</label>`。
- 统计文案改为 `'本页 ' + visibleGroups().length + ' 个文件、' + suggestions.length + ' 条建议，已选 ' + selected.length + ' 条'`。
- 删除原来的 `ai-sug-table`（表头 + `x-html="sugRowsHtml()"`），换成 `<div id="ai-sug-groups" x-show="visibleGroups().length > 0" x-html="sugGroupsHtml()"></div>`。
- 空态条件改为 `!sugLoading && visibleGroups().length === 0`。
- 分页调用保留 `sugPagination` / `goToSugPage`，Task 4 再加 `Unit`。

- [ ] **Step 5: 加分组块样式**

In `cmd/webui/static/css/components/table.css` `@layer components` 内加：

```css
/* ── 待审建议：外层卡片内的文件分组块（分区层级，不叠加玻璃面板） ── */
.sug-file {
  margin-top: 14px;
  border: 1px solid var(--border-light);
  border-radius: var(--radius-sm);
  background: var(--surface);
  overflow: hidden;
}
.sug-file:first-child { margin-top: 0; }
.sug-file-head {
  display: flex; align-items: center; gap: 8px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border-light);
}
.sug-file-path {
  min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.sug-file-head .badge { margin-left: auto; flex: none; }

@media (max-width: 768px) {
  .sug-file-path { white-space: normal; overflow-wrap: anywhere; }
  .sug-file .table-wrap table tbody tr {
    background: transparent; border: none; box-shadow: none; border-radius: 0;
    margin-bottom: 0; padding: 0; border-bottom: 1px solid var(--border-light);
  }
  .sug-file .table-wrap table tbody tr:last-child { border-bottom: none; }
}
```

- [ ] **Step 6: 跑前端测试确认通过**

Run: `make fe-test && make fe-check`

Expected: 全部 PASS；`fe-check` 输出 `fe-check OK`。

- [ ] **Step 7: Commit**

```bash
git add cmd/webui/static/js/pages/review/main.js cmd/webui/templates/review.html cmd/webui/static/css/components/table.css tests/js/reviewflow.test.mjs tests/js/reviewtable.test.mjs
git commit -m "feat(webui): render the review queue by file"
```

---

### Task 4: 分页单位、版本与发布门

**Files:**
- Modify: `cmd/webui/templates/partials/pager.html`
- Modify: `cmd/webui/templates/review.html`
- Modify: `cmd/webui/templates_test.go`
- Modify: `docs/CHANGELOG_webui.md`
- Modify: `cmd/webui/constant/version.go`

**Interfaces:**
- Consumes: Task 3 的分组页模板。
- Produces: pager 模板可选参数 `Unit`（缺省 `条`）；`review.html` 的分页显示「共 N 个文件」。

- [ ] **Step 1: 写失败测试**

In `cmd/webui/templates_test.go` add:

```go
func renderPager(t *testing.T, unit string) string {
	t.Helper()
	tmpl, err := template.New("t").Funcs(handlers.FuncMap).ParseFS(templateFS, "templates/partials/pager.html")
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"P": "pagination", "Fn": "goToPage"}
	if unit != "" {
		data["Unit"] = unit
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "pager", data); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestPagerUnit(t *testing.T) {
	for _, tc := range []struct{ unit, want string }{
		{"", "' 条)"},
		{"个文件", "' 个文件)"},
	} {
		doc, err := html.Parse(strings.NewReader(renderPager(t, tc.unit)))
		if err != nil {
			t.Fatal(err)
		}
		var expr string
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode && n.Data == "span" {
				var isPageInfo bool
				for _, a := range n.Attr {
					if a.Key == "class" && a.Val == "page-info" {
						isPageInfo = true
					}
				}
				if isPageInfo {
					for _, a := range n.Attr {
						if a.Key == "x-text" {
							expr = a.Val
						}
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if !strings.Contains(expr, tc.want) {
			t.Errorf("page-info x-text = %q, want substring %q", expr, tc.want)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./cmd/webui -run TestPagerUnit -count=1`

Expected: FAIL，`page-info` 仍只有 `条`。

- [ ] **Step 3: 实现**

In `cmd/webui/templates/partials/pager.html`，把 `page-info` 的 `x-text` 改为：

```html
<span class="page-info" x-text="'第 ' + {{.P}}.page + '/' + {{.P}}.total_pages + ' 页 (共 ' + {{.P}}.total + ' {{with .Unit}}{{.}}{{else}}条{{end}})'"></span>
```

模板头注释补一句：`Unit=可选计量单位，缺省「条」。`

In `cmd/webui/templates/review.html` 的待审建议分页调用加：

```html
{{template "pager" (dict "P" "sugPagination" "Fn" "goToSugPage" "Id" "ai-sug-pagination" "Unit" "个文件")}}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./cmd/webui -run TestPagerUnit -count=1`

Expected: PASS。

- [ ] **Step 5: Changelog 与版本**

In `docs/CHANGELOG_webui.md` 顶部新增（放在 6.4.13 之前）：

```markdown
## [6.5.0] - 2026-12-02

### Changed / 变更

- The review queue groups pending suggestions by file, one page of ten files, with a per-file header and a select-all for each file; the pager counts files.
- 待审队列按文件分组展示待审建议，每页 10 个文件，文件头带全选；分页按文件计数。
```

把 `cmd/webui/constant/version.go` 改为 `const WebuiVersion = "6.5.0"`。

- [ ] **Step 6: 全量验证**

Run:

```bash
go test ./cmd/webui/... -count=1
make fe-test
make fe-check
```

Expected:
- `cmd/webui` 与 `cmd/webui/api` 全部 ok。
- `make fe-test` 全部 pass。
- `make fe-check` 输出 `fe-check OK`。

- [ ] **Step 7: Commit**

```bash
git add cmd/webui/templates/partials/pager.html cmd/webui/templates/review.html cmd/webui/templates_test.go docs/CHANGELOG_webui.md cmd/webui/constant/version.go
git commit -m "chore(webui): release 6.5.0 with file-grouped review suggestions"
```

---

## 手工验收（可选，建议做）

如果 `tagfile-demo` 容器正在运行：

```bash
podman build -f Dockerfile.demo -t tagfile-webui:demo .
podman rm -f tagfile-demo
podman run -d --name tagfile-demo -p 8088:8088 tagfile-webui:demo
curl -s 'http://localhost:8088/api/ai/suggestions?group_by=file' | head -c 400
```

打开 `http://localhost:8088/review`：确认每个文件只有一个组头、组内建议不再重复文件列；切到第 2 页时文件组完整、分页写「共 N 个文件」；「仅复用/仅新词」过滤后没有可见建议的文件组消失。
