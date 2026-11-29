package api

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	"gorm.io/gorm"
)

// A failed group query is not an empty group list: the page would silently show
// "no groups" for a file that has them.
func TestFileDetailReportsGroupQueryFailure(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	if err := testDB.Migrator().DropTable(&model.TagGroup{}); err != nil {
		t.Fatalf("drop tag_groups: %v", err)
	}

	code, out := doRequest(t, r, "GET", "/api/files/detail/a.txt", "")
	if code != 400 || out["ok"] != false {
		t.Fatalf("got %d %v, want 400 ok=false when the group query fails", code, out)
	}
}

// A page that is not a positive integer is a client error, not page 1.
func TestFileDetailRejectsInvalidPage(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	for _, page := range []string{"abc", "0", "-2"} {
		code, out := doRequest(t, r, "GET", "/api/files/detail/a.txt?page="+page, "")
		if code != 400 || out["ok"] != false {
			t.Errorf("page=%s: got %d %v, want 400 ok=false", page, code, out)
		}
	}
}

// The tree view answers with paths for every node. It must not read the whole
// tag table twice to do it: one query builds the tree, one resolves the paths.
func TestTagTreeViewReadsTagTableTwiceOnlyForTreeAndPaths(t *testing.T) {
	r := newTestEngine(t)
	seedFixture(t, "a.txt")

	child := model.Tag{TagName: "child"}
	var cat model.TagCategory
	if err := testDB.First(&cat).Error; err != nil {
		t.Fatalf("load category: %v", err)
	}
	child.CategoryID = cat.CategoryID
	if err := testDB.Create(&child).Error; err != nil {
		t.Fatalf("seed child tag: %v", err)
	}

	queries := 0
	if err := testDB.Callback().Query().After("gorm:query").Register("test:count_tags_selects", func(tx *gorm.DB) {
		if tx.Statement.Table == "tags" {
			queries++
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}

	code, out := doRequest(t, r, "GET", "/api/tags?view=tree", "")
	if code != 200 || out["ok"] != true {
		t.Fatalf("got %d %v, want 200 ok=true", code, out)
	}
	// Two list reads — the tree and the path lookup — each a count plus a find.
	// A third read is the redundant unfiltered ListTags the tree view must not do.
	if queries != 4 {
		t.Errorf("tags table read %d times, want 4 (tree + path lookup)", queries)
	}

	tree, _ := out["tree"].([]any)
	if len(tree) == 0 {
		t.Fatal("tree view returned no nodes")
	}
	node, _ := tree[0].(map[string]any)
	tag, _ := node["tag"].(map[string]any)
	if tag["path"] != "tmp" {
		t.Errorf("root path = %v, want tmp", tag["path"])
	}
}
