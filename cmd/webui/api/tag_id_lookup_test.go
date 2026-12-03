package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

// countSelects records every SELECT against one table during the request.
func countSelects(t *testing.T, table string) *[]string {
	t.Helper()
	var sqls []string
	if err := testDB.Callback().Query().After("gorm:query").Register("test:capture_"+table, func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			sqls = append(sqls, tx.Statement.SQL.String())
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}
	return &sqls
}

// The tag list is addressed by category_id on the wire; resolving it to a name
// and back to an id inside the service is two lookups for one key.
func TestListTagsByCategoryIDLooksUpCategoryOnce(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")
	var cat model.TagCategory
	if err := testDB.First(&cat).Error; err != nil {
		t.Fatalf("load category: %v", err)
	}

	sqls := countSelects(t, "tag_categories")
	code, out := doRequest(t, r, "GET", "/api/tags?category_id=1&view=flat", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	if len(*sqls) != 1 {
		t.Errorf("tag_categories read %d times, want 1: %v", len(*sqls), *sqls)
	}
}

// Adding a tag arrives with the id; the service must not resolve the name it
// was just handed.
func TestAddTagLooksUpCategoryOnce(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	sqls := countSelects(t, "tag_categories")
	code, out := doRequest(t, r, "POST", "/api/tags", "category_id=1&tag_name=new-tag&description=")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	if len(*sqls) != 1 {
		t.Errorf("tag_categories read %d times, want 1: %v", len(*sqls), *sqls)
	}
}

// A duplicate is still refused with the same wording the service always used.
func TestAddTagStillRejectsDuplicateRoot(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	code, out := doRequest(t, r, "POST", "/api/tags", "category_id=1&tag_name=tmp&description=")
	if code != 409 || out["ok"] != false {
		t.Fatalf("got %d %v, want 409 ok=false", code, out)
	}
	if msg, _ := out["msg"].(string); !strings.Contains(msg, "已存在") {
		t.Errorf("msg = %q, want the duplicate wording", msg)
	}
}

// all=1 returns the whole list in one response, which is what the autocomplete
// needs; the default page stays capped.
func TestListTagsAllReturnsEveryRow(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")
	var cat model.TagCategory
	if err := testDB.First(&cat).Error; err != nil {
		t.Fatalf("load category: %v", err)
	}
	for i := 0; i < 11; i++ {
		mustCreate(t, testDB, &model.Tag{CategoryID: cat.CategoryID, TagName: "t" + string(rune('a'+i))})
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
}

func pagedItems(out map[string]any) ([]any, bool) {
	items, ok := out["items"].([]any)
	return items, ok
}

// The flat tag list carries description and category so table inline editing
// and autocomplete do not need per-row lookups.
func TestListTagsFlatIncludesDescription(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")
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

// An omitted parent_tag_name keeps the current parent; an explicitly empty one
// promotes the tag to a root. The tree response carries the description too.
func TestUpdateTag_ClearsParentOnEmptyFormValue(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	if code, out := doRequest(t, r, "POST", "/api/tags", "category_id=1&tag_name=parent&description=父"); code != 200 {
		t.Fatalf("add parent: %d %v", code, out)
	}
	if code, out := doRequest(t, r, "POST", "/api/tags", "category_id=1&tag_name=child&description=子&parent_tag_name=parent"); code != 200 {
		t.Fatalf("add child: %d %v", code, out)
	}
	var child model.Tag
	if err := testDB.Where("tag_name = ?", "child").First(&child).Error; err != nil {
		t.Fatalf("load child: %v", err)
	}
	if child.ParentID == nil {
		t.Fatal("child has no parent after creation")
	}

	// Omitted field: parent stays.
	if code, out := doRequest(t, r, "PUT", fmt.Sprintf("/api/tags/%d", child.TagID), "tag_name=child&description=子"); code != 200 {
		t.Fatalf("update without parent: %d %v", code, out)
	}
	if err := testDB.First(&child, child.TagID).Error; err != nil {
		t.Fatal(err)
	}
	if child.ParentID == nil {
		t.Fatal("omitting parent_tag_name cleared the parent")
	}

	// Explicit empty value: promote to root.
	if code, out := doRequest(t, r, "PUT", fmt.Sprintf("/api/tags/%d", child.TagID), "tag_name=child&description=子&parent_tag_name="); code != 200 {
		t.Fatalf("update with empty parent: %d %v", code, out)
	}
	if err := testDB.First(&child, child.TagID).Error; err != nil {
		t.Fatal(err)
	}
	if child.ParentID != nil {
		t.Fatalf("ParentID = %v, want nil after an explicit empty parent_tag_name", *child.ParentID)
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

// Tree rendering must stay O(1) in tag-table queries regardless of tag count.
func TestTagTreeView_BoundedQueries(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	var cat model.TagCategory
	if err := testDB.First(&cat).Error; err != nil {
		t.Fatalf("load category: %v", err)
	}
	for i := 0; i < 20; i++ {
		mustCreate(t, testDB, &model.Tag{CategoryID: cat.CategoryID, TagName: fmt.Sprintf("tag_%02d", i)})
	}

	sqls := countSelects(t, "tags")
	code, out := doRequest(t, r, "GET", "/api/tags?view=tree", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	if len(*sqls) > 4 {
		t.Errorf("tags table read %d times for 21 tags, want <= 4 (no N+1)", len(*sqls))
	}
	tree, _ := out["tree"].([]any)
	if len(tree) == 0 {
		t.Fatal("tree view returned no nodes")
	}
}
