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

func TestCategoryService_RemoveCategory_RejectsWithTags(t *testing.T) {
	a := app.New(testdb.New(t))

	category, err := a.Category.AddCategory("测试", "")
	if err != nil {
		t.Fatalf("add category: %v", err)
	}
	if _, err := a.Tag.AddTag(category.CategoryID, "标签1", "", 0); err != nil {
		t.Fatalf("add tag: %v", err)
	}

	if err := a.Category.RemoveCategoryByID(category.CategoryID); err == nil {
		t.Fatal("expected error removing category with tags")
	}
}

func strPtr(v string) *string { return &v }

func TestRemoveCategory_UnknownIsNotFound(t *testing.T) {
	a := app.New(testdb.New(t))

	err := a.Category.RemoveCategoryByID(424242)
	if !errors.Is(err, serr.NotFound) {
		t.Fatalf("RemoveCategoryByID(424242) = %v, want serr.NotFound", err)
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
