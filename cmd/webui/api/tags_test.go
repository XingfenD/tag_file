package api

import (
	"fmt"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

// The tag list is addressed by category_id on the wire; resolving it to a name
// and back to an id inside the service is two lookups for one key.
func TestAddTagRejectsDuplicateRoot(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")

	code, out := doRequest(t, r, "POST", "/api/tags", "category_id=1&tag_name=tmp&description=")
	if code != 409 || out["ok"] != false {
		t.Fatalf("got %d %v, want 409 ok=false", code, out)
	}
	if msg, _ := out["msg"].(string); msg == "" {
		t.Errorf("msg 为空, want 拒绝原因")
	}
}

// all=1 returns the whole list in one response, which is what the autocomplete
// needs; the default page stays capped.
func TestListTagsAllReturnsEveryRow(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")
	var cat model.TagCategory
	if err := db.First(&cat).Error; err != nil {
		t.Fatalf("load category: %v", err)
	}
	for i := 0; i < 11; i++ {
		mustCreate(t, db, &model.Tag{CategoryID: cat.CategoryID, TagName: "t" + string(rune('a'+i))})
	}

	_, paged := doRequest(t, r, "GET", "/api/tags?view=flat", "")
	items, _ := pagedItems(paged)
	if len(items) != 10 {
		t.Fatalf("paged items = %d, want the default 10", len(items))
	}

	code, out := doRequest(t, r, "GET", "/api/tags?view=flat&all=1", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	items, _ = pagedItems(out)
	if len(items) != 12 {
		t.Errorf("all=1 items = %d, want 12 (one tag from the fixture plus 11)", len(items))
	}
	if _, ok := out["category_counts"]; ok {
		t.Errorf("all=1 response carried category_counts: %v", out)
	}
}

func pagedItems(out map[string]any) ([]any, bool) {
	items, ok := out["items"].([]any)
	return items, ok
}

// The flat tag list carries description and category so table inline editing
// and autocomplete do not need per-row lookups.
func TestListTagsFlatIncludesDescription(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")
	if code, out := doRequest(t, r, "POST", "/api/tags", "category_id=1&tag_name=described&description=%E8%AF%B4%E6%98%8E"); code != 200 || out["ok"] != true {
		t.Fatalf("add tag: %d %v", code, out)
	}

	_, out := doRequest(t, r, "GET", "/api/tags?view=flat&all=1", "")
	items, _ := out["items"].([]any)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		if item["name"] == "described" {
			if item["desc"] != "说明" {
				t.Fatalf("desc = %v, want 说明", item["desc"])
			}
			if item["category"] == "" || item["category"] == nil {
				t.Fatalf("category = %v, want non-empty category name", item["category"])
			}
			return
		}
	}
	t.Fatal("described tag missing from the list")
}

// An omitted parent_tag_id keeps the current parent; an explicit 0 promotes the
// tag to a root. The tree response carries the description too.
func TestUpdateTag_ClearsParentOnZeroFormValue(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")

	if code, out := doRequest(t, r, "POST", "/api/tags", "category_id=1&tag_name=parent&description=父"); code != 200 {
		t.Fatalf("add parent: %d %v", code, out)
	}
	var parent model.Tag
	if err := db.Where("tag_name = ?", "parent").First(&parent).Error; err != nil {
		t.Fatalf("load parent: %v", err)
	}
	if code, out := doRequest(t, r, "POST", "/api/tags",
		fmt.Sprintf("category_id=1&tag_name=child&description=子&parent_tag_id=%d", parent.TagID)); code != 200 {
		t.Fatalf("add child: %d %v", code, out)
	}
	var child model.Tag
	if err := db.Where("tag_name = ?", "child").First(&child).Error; err != nil {
		t.Fatalf("load child: %v", err)
	}
	if child.ParentID == nil {
		t.Fatal("child has no parent after creation")
	}

	// Omitted field: parent stays.
	if code, out := doRequest(t, r, "PUT", fmt.Sprintf("/api/tags/%d", child.TagID), "tag_name=child&description=子"); code != 200 {
		t.Fatalf("update without parent: %d %v", code, out)
	}
	if err := db.First(&child, child.TagID).Error; err != nil {
		t.Fatal(err)
	}
	if child.ParentID == nil {
		t.Fatal("omitting parent_tag_id cleared the parent")
	}

	if code, out := doRequest(t, r, "PUT", fmt.Sprintf("/api/tags/%d", child.TagID), "tag_name=child&description=子&parent_tag_id=0"); code != 200 {
		t.Fatalf("update with zero parent: %d %v", code, out)
	}
	if err := db.First(&child, child.TagID).Error; err != nil {
		t.Fatal(err)
	}
	if child.ParentID != nil {
		t.Fatalf("ParentID = %v, want nil after an explicit parent_tag_id=0", *child.ParentID)
	}

	// Tree view carries the description.
	_, out := doRequest(t, r, "GET", "/api/tags?view=tree", "")
	tree, _ := out["tree"].([]any)
	if !treeHasDescription(tree, "子") {
		t.Fatalf("tree response has no description for child: %v", tree)
	}
}

func treeHasDescription(nodes []any, want string) bool {
	for _, raw := range nodes {
		n, _ := raw.(map[string]any)
		tag, _ := n["tag"].(map[string]any)
		if tag["name"] == "child" && tag["desc"] == want {
			return true
		}
		children, _ := n["children"].([]any)
		if treeHasDescription(children, want) {
			return true
		}
	}
	return false
}

func TestListTagsFlatPagesFollowGlobalPathOrder(t *testing.T) {
	r, db := newTestEngine(t)
	cat := model.TagCategory{CategoryName: "颜色"}
	mustCreate(t, db, &cat)
	// 先插 z 组 8 个，再插 a 组 4 个（含一个嵌套子标签），pageSize=10。
	var lastZ model.Tag
	for _, name := range []string{"zebra1", "zebra2", "zebra3", "zebra4", "zebra5", "zebra6", "zebra7", "zebra8"} {
		lastZ = model.Tag{CategoryID: cat.CategoryID, TagName: name}
		mustCreate(t, db, &lastZ)
	}
	alpha := model.Tag{CategoryID: cat.CategoryID, TagName: "alpha"}
	mustCreate(t, db, &alpha)
	for _, name := range []string{"beta", "gamma", "delta"} {
		mustCreate(t, db, &model.Tag{CategoryID: cat.CategoryID, TagName: name})
	}
	mustCreate(t, db, &model.Tag{CategoryID: cat.CategoryID, TagName: "aa-child", ParentID: &alpha.TagID})

	pagePaths := func(page string) []string {
		code, out := doRequest(t, r, "GET", "/api/tags?category_id="+fmt.Sprint(cat.CategoryID)+"&view=flat&page="+page, "")
		if code != 200 || out["ok"] != true {
			t.Fatalf("page %s: got %d %v", page, code, out)
		}
		items, _ := out["items"].([]any)
		paths := make([]string, 0, len(items))
		for _, it := range items {
			m, _ := it.(map[string]any)
			path, _ := m["path"].(string)
			paths = append(paths, path)
		}
		return paths
	}
	p1, p2 := pagePaths("1"), pagePaths("2")
	if len(p1) != 10 || len(p2) != 3 {
		t.Fatalf("页长 = %d/%d, want 10/3", len(p1), len(p2))
	}
	if p1[1] != "alpha / aa-child" {
		t.Errorf("页 1 第 2 项 = %q, want 嵌套标签的父路径拼接", p1[1])
	}
	if p1[len(p1)-1] >= p2[0] {
		t.Errorf("跨页失序: 页1末=%q 页2首=%q", p1[len(p1)-1], p2[0])
	}
}

// Tag list responses publish per-category totals so the sidebar does not need a
// second full-tree request after filtering.
func TestListTagsReportsCategoryCounts(t *testing.T) {
	r, db := newTestEngine(t)
	seedFixture(t, db, "a.txt")
	var cat model.TagCategory
	if err := db.First(&cat).Error; err != nil {
		t.Fatal(err)
	}
	mustCreate(t, db, &model.Tag{CategoryID: cat.CategoryID, TagName: "counted"})
	other := model.TagCategory{CategoryName: "空分类"}
	mustCreate(t, db, &other)

	for _, view := range []string{"tree", "flat"} {
		code, out := doRequest(t, r, "GET", "/api/tags?view="+view, "")
		if code != 200 || out["ok"] != true {
			t.Fatalf("%s: %d %v", view, code, out)
		}
		counts, _ := out["category_counts"].(map[string]any)
		if counts == nil {
			t.Fatalf("%s category_counts missing: %v", view, out)
		}
		if got := counts[fmt.Sprint(cat.CategoryID)]; got != float64(2) {
			t.Errorf("%s category count = %v, want 2", view, got)
		}
		if _, ok := counts[fmt.Sprint(other.CategoryID)]; ok {
			t.Errorf("%s empty category present in counts: %v", view, counts)
		}
	}
}
