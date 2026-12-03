package file_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/testdb"
)

// TestSearchFilesWithTags_FillsValMap pins the field the CLI search output
// reads: each matched tag carries its applied values, not just its name.
func TestSearchFilesWithTags_FillsValMap(t *testing.T) {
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

	results, err := a.File.SearchFilesWithTags("cat")
	if err != nil {
		t.Fatalf("SearchFilesWithTags: %v", err)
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
