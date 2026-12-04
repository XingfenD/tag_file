package tag_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/service/serr"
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

func strPtr(v string) *string { return &v }

func TestUpdateTag_UnknownIsNotFound(t *testing.T) {
	a := app.New(testdb.New(t))

	_, err := a.Tag.UpdateTag(999, "", nil, nil)
	if !errors.Is(err, serr.NotFound) {
		t.Fatalf("UpdateTag(999) = %v, want serr.NotFound", err)
	}
}

// 描述应当可以被清空；nil 表示本次不改描述，旧值必须原样保留。
func TestUpdateTag_ClearsDescription(t *testing.T) {
	a := app.New(testdb.New(t))
	a.Category.AddCategory("类型", "")
	tag, err := a.Tag.AddTag("类型", "猫", "旧描述", "")
	if err != nil {
		t.Fatal(err)
	}

	kept, err := a.Tag.UpdateTag(tag.TagID, "", nil, nil)
	if err != nil {
		t.Fatalf("UpdateTag(nil desc): %v", err)
	}
	if kept.Description != "旧描述" {
		t.Fatalf("Description = %q, want 旧描述 (nil must keep it)", kept.Description)
	}

	got, err := a.Tag.UpdateTag(tag.TagID, "", strPtr(""), nil)
	if err != nil {
		t.Fatalf("UpdateTag: %v", err)
	}
	if got.Description != "" {
		t.Fatalf("Description = %q, want empty", got.Description)
	}
}

// 嵌套标签名只保证同父唯一, 不同父级下可以同名; ListTagValues 不许静默任选一个,
// 要按 serr.Invalid 报错并列出全部匹配, 让调用方用 ID 消歧。
func TestListTagValues_AmbiguousNameIsInvalid(t *testing.T) {
	a := app.New(testdb.New(t))
	a.Category.AddCategory("动物", "")
	if _, err := a.Tag.AddTag("动物", "大猫", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Tag.AddTag("动物", "小猫", "", ""); err != nil {
		t.Fatal(err)
	}
	first, err := a.Tag.AddTag("动物", "毛", "", "大猫")
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.Tag.AddTag("动物", "毛", "", "小猫")
	if err != nil {
		t.Fatal(err)
	}

	_, err = a.Tag.ListTagValues("毛")
	if !errors.Is(err, serr.Invalid) {
		t.Fatalf("ListTagValues(毛) = %v, want serr.Invalid", err)
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%d", first.TagID)) ||
		!strings.Contains(err.Error(), fmt.Sprintf("%d", second.TagID)) {
		t.Errorf("错误要列出全部匹配 ID: %v", err)
	}
}

func TestUpdateTag_SelfParentIsInvalid(t *testing.T) {
	a := app.New(testdb.New(t))
	a.Category.AddCategory("类型", "")
	tag, err := a.Tag.AddTag("类型", "猫", "", "")
	if err != nil {
		t.Fatal(err)
	}

	_, err = a.Tag.UpdateTag(tag.TagID, "", nil, strPtr("猫"))
	if !errors.Is(err, serr.Invalid) {
		t.Fatalf("把自己设为父标签 = %v, want serr.Invalid", err)
	}
}
