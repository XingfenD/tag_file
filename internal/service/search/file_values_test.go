package search_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/service/search"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func filenameQuery(keyword string) search.SearchQuery {
	return search.SearchQuery{Logic: "and", Conditions: []search.SearchCondition{
		{Type: "filename", Op: "contains", Value: keyword},
	}}
}

// TestSearchByQuery_FillsValMap pins the field the CLI search output reads:
// each matched tag carries its applied values, not just its name.
func TestSearchByQuery_FillsValMap(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)

	file, err := repoFile.NewRepository(db).Create().SetPath("pics/cat.jpg").SetName("cat.jpg").Exec()
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	cat, err := a.Category.AddCategory("动物", "")
	if err != nil {
		t.Fatalf("AddCategory: %v", err)
	}
	tag, err := a.Tag.AddTagByCategoryID(cat.CategoryID, "猫", "", "")
	if err != nil {
		t.Fatalf("AddTagByCategoryID: %v", err)
	}
	if err := a.File.TagFile(file.FilePath, tag.TagID, "橘色"); err != nil {
		t.Fatalf("TagFile: %v", err)
	}

	results, err := a.Search.SearchByQuery(filenameQuery("cat"))
	if err != nil {
		t.Fatalf("SearchByQuery: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("匹配 %d 个文件, want 1", len(results))
	}
	got := results[0].ValMap[tag.TagID]
	if len(got) != 1 || got[0] != "橘色" {
		t.Errorf("ValMap[%d] = %v, want [橘色]", tag.TagID, got)
	}
	if len(results[0].Tags) != 1 || results[0].Tags[0].TagID != tag.TagID {
		t.Errorf("Tags = %+v, want 一条「猫」", results[0].Tags)
	}
}

// TestSearchByQuery_KeepsValuesInDefaultGroup pins the isolation the listing
// needs: a value belongs to a group, so a tag the default group left empty
// must not borrow the value from another group.
func TestSearchByQuery_KeepsValuesInDefaultGroup(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)

	file, err := repoFile.NewRepository(db).Create().SetPath("pics/cat.jpg").SetName("cat.jpg").Exec()
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	cat, err := a.Category.AddCategory("动物", "")
	if err != nil {
		t.Fatalf("AddCategory: %v", err)
	}
	tag, err := a.Tag.AddTagByCategoryID(cat.CategoryID, "猫", "", "")
	if err != nil {
		t.Fatalf("AddTagByCategoryID: %v", err)
	}
	// The default group must exist: with no default group the batch lookup
	// short-circuits before its SQL, and the test would not exercise the guard.
	if err := a.File.TagFile(file.FilePath, tag.TagID, ""); err != nil {
		t.Fatalf("TagFile (default group): %v", err)
	}
	group, err := a.File.CreateGroup(file.FilePath, "活动")
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if err := a.File.TagFileToGroup(file.FilePath, tag.TagID, "蓝色", group.GroupID); err != nil {
		t.Fatalf("TagFileToGroup: %v", err)
	}

	results, err := a.Search.SearchByQuery(filenameQuery("cat"))
	if err != nil {
		t.Fatalf("SearchByQuery: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("匹配 %d 个文件, want 1", len(results))
	}
	if got := results[0].ValMap[tag.TagID]; len(got) != 0 {
		t.Errorf("默认组 ValMap[%d] = %v, want 空（非默认组的值不得串入）", tag.TagID, got)
	}

	_, _, valMap, err := a.File.GetFileInfo(file.FilePath)
	if err != nil {
		t.Fatalf("GetFileInfo: %v", err)
	}
	if values := valMap[tag.TagID]; len(values) != 0 {
		t.Errorf("GetFileInfo ValMap[%d] = %v, want 空（非默认组的值不得串入）", tag.TagID, values)
	}
}
