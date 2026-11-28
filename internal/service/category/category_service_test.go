package category_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func TestCategoryService_AddCategory_Duplicate(t *testing.T) {
	a := app.New(testdb.New(t))

	_, err := a.Category.AddCategory("类型1", "")
	if err != nil {
		t.Fatalf("first add: %v", err)
	}
	_, err = a.Category.AddCategory("类型1", "")
	if err == nil {
		t.Fatal("expected duplicate error")
	}
}

func TestCategoryService_ListCategories(t *testing.T) {
	a := app.New(testdb.New(t))

	a.Category.AddCategory("A", "")
	a.Category.AddCategory("B", "")

	list, _, err := a.Category.ListCategories(0, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2, got %d", len(list))
	}
}

func TestCategoryService_RemoveCategory_RejectsWithTags(t *testing.T) {
	a := app.New(testdb.New(t))

	a.Category.AddCategory("测试", "")
	a.Tag.AddTag("测试", "标签1", "", "")

	err := a.Category.RemoveCategory("测试")
	if err == nil {
		t.Fatal("expected error removing category with tags")
	}
}
