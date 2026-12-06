package category_test

import (
	"errors"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/service/serr"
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

func strPtr(v string) *string { return &v }

func TestRemoveCategory_UnknownIsNotFound(t *testing.T) {
	a := app.New(testdb.New(t))

	err := a.Category.RemoveCategory("不存在")
	if !errors.Is(err, serr.NotFound) {
		t.Fatalf("RemoveCategory(不存在) = %v, want serr.NotFound", err)
	}
}

// 描述应当可以被清空：传空串写入空值；nil 表示不改，旧值必须保留。
func TestUpdateCategory_ClearsDescription(t *testing.T) {
	a := app.New(testdb.New(t))
	cat, err := a.Category.AddCategory("类型", "旧描述")
	if err != nil {
		t.Fatal(err)
	}

	kept, err := a.Category.UpdateCategory(cat.CategoryID, "", nil)
	if err != nil {
		t.Fatalf("UpdateCategory(nil desc): %v", err)
	}
	if kept.Description != "旧描述" {
		t.Fatalf("Description = %q, want 旧描述 (nil must keep it)", kept.Description)
	}

	got, err := a.Category.UpdateCategory(cat.CategoryID, "", strPtr(""))
	if err != nil {
		t.Fatalf("UpdateCategory: %v", err)
	}
	if got.Description != "" {
		t.Fatalf("Description = %q, want empty", got.Description)
	}

	again, err := a.Category.FindByID(cat.CategoryID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Description != "" {
		t.Errorf("reloaded Description = %q, want empty", again.Description)
	}
}
