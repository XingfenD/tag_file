package tag_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func TestTagService_AddTag_RejectsDuplicate(t *testing.T) {
	a := app.New(testdb.New(t))

	a.Category.AddCategory("动物", "")

	_, err := a.Tag.AddTag("动物", "猫", "", "")
	if err != nil {
		t.Fatalf("first add: %v", err)
	}
	// same level duplicate rejected
	_, err = a.Tag.AddTag("动物", "猫", "", "")
	if err == nil {
		t.Fatal("expected duplicate error at same level")
	}
}

func TestTagService_AddTag_MissingCategory(t *testing.T) {
	a := app.New(testdb.New(t))

	_, err := a.Tag.AddTag("不存在", "标签", "", "")
	if err == nil {
		t.Fatal("expected error for missing category")
	}
}

func TestTagService_RemoveTag(t *testing.T) {
	a := app.New(testdb.New(t))

	a.Category.AddCategory("类型", "")
	a.Tag.AddTag("类型", "tmp", "", "")

	_, err := a.Tag.RemoveTag("tmp")
	if err != nil {
		t.Fatalf("remove: %v", err)
	}

	_, err = a.Tag.RemoveTag("tmp")
	if err == nil {
		t.Fatal("expected error removing non-existing tag")
	}
}

func TestTagService_ListTags_LoadsCategory(t *testing.T) {
	a := app.New(testdb.New(t))

	if _, err := a.Category.AddCategory("动物", ""); err != nil {
		t.Fatalf("add category: %v", err)
	}
	if _, err := a.Tag.AddTag("动物", "猫", "", ""); err != nil {
		t.Fatalf("add tag: %v", err)
	}

	tags, _, err := a.Tag.ListTags("", 0, 0)
	if err != nil {
		t.Fatalf("ListTags: %v", err)
	}
	if len(tags) != 1 {
		t.Fatalf("ListTags returned %d tags, want 1", len(tags))
	}
	if tags[0].Category.CategoryName != "动物" {
		t.Errorf("Category.CategoryName = %q, want 动物", tags[0].Category.CategoryName)
	}
}
