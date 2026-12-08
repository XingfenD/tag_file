package tag_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	svctag "github.com/XingfenD/tag_file/internal/service/tag"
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
	var amb *svctag.AmbiguousTagError
	if !errors.As(err, &amb) {
		t.Fatalf("ListTagValues(毛) = %v, want AmbiguousTagError", err)
	}
	// 每个候选都要带可复制的 ID, 用户才能改用标签ID消歧。
	byID := map[uint]bool{}
	for _, c := range amb.Candidates {
		byID[c.ID] = true
	}
	for _, id := range []uint{first.TagID, second.TagID} {
		if !byID[id] {
			t.Errorf("候选缺少 ID %d: %+v", id, amb.Candidates)
		}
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

func TestTagPathsByIDs(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	a.Category.AddCategory("动物", "")

	cat, err := a.Tag.AddTag("动物", "猫科", "", "")
	if err != nil {
		t.Fatalf("add root: %v", err)
	}
	kitty, err := a.Tag.AddTag("动物", "猫", "", "猫科")
	if err != nil {
		t.Fatalf("add child: %v", err)
	}
	lonely, err := a.Tag.AddTag("动物", "孤儿", "", "")
	if err != nil {
		t.Fatalf("add orphan: %v", err)
	}
	// 悬空父指针：AddTag 要求父存在，只能经仓储直落。
	dangling := lonely.TagID + 1000
	if err := db.Model(&model.Tag{}).Where("tag_id = ?", lonely.TagID).
		Update("parent_id", dangling).Error; err != nil {
		t.Fatalf("orphan parent: %v", err)
	}

	// 25 层深链，最深处必须撞上「...」截断前缀。
	deepNames := make([]string, 0, 25)
	prev := ""
	for i := 0; i < 25; i++ {
		name := "d" + strings.Repeat("x", i+1)
		if _, err := a.Tag.AddTag("动物", name, "", prev); err != nil {
			t.Fatalf("deep add %d: %v", i, err)
		}
		deepNames = append(deepNames, name)
		prev = name
	}
	var deepest model.Tag
	if err := db.Where("tag_name = ?", deepNames[24]).First(&deepest).Error; err != nil {
		t.Fatalf("read deepest: %v", err)
	}

	paths := a.Tag.TagPathsByIDs([]uint{cat.TagID, kitty.TagID, lonely.TagID, deepest.TagID, 424242})
	if paths == nil {
		t.Fatal("paths = nil, want map")
	}
	if got := paths[cat.TagID]; got != "猫科" {
		t.Errorf("root path = %q, want 猫科", got)
	}
	if got := paths[kitty.TagID]; got != "猫科 / 猫" {
		t.Errorf("nested path = %q, want 猫科 / 猫", got)
	}
	if got := paths[lonely.TagID]; got != "孤儿" {
		t.Errorf("dangling-parent path = %q, want 孤儿（父不在集合回落自身名）", got)
	}
	if got := paths[424242]; got != "?" {
		t.Errorf("missing id path = %q, want ?", got)
	}
	deepPath := paths[deepest.TagID]
	if !strings.HasPrefix(deepPath, "...") {
		t.Errorf("25-deep path = %q, want ... 前缀截断", deepPath)
	}
	if !strings.HasSuffix(deepPath, " / "+deepNames[24]) {
		t.Errorf("25-deep path = %q, want 以 ' / %s' 结尾", deepPath, deepNames[24])
	}
}

func TestResolveTagID(t *testing.T) {
	a := app.New(testdb.New(t))
	a.Category.AddCategory("动物", "")
	a.Category.AddCategory("颜色", "")

	cat, err := a.Tag.AddTag("动物", "猫科", "", "")
	if err != nil {
		t.Fatalf("add root: %v", err)
	}

	// 数字直通，不查库。
	if id, err := a.Tag.ResolveTagID("77"); err != nil || id != 77 {
		t.Errorf("numeric = (%d, %v), want (77, nil)", id, err)
	}
	// 唯一名命中。
	if id, err := a.Tag.ResolveTagID("猫科"); err != nil || id != cat.TagID {
		t.Errorf("unique name = (%d, %v), want (%d, nil)", id, err, cat.TagID)
	}
	// 未知名报 serr.NotFound。
	if _, err := a.Tag.ResolveTagID("不存在"); !errors.Is(err, serr.NotFound) {
		t.Errorf("unknown = %v, want serr.NotFound", err)
	}

	// 两个分类下各有一个同名嵌套标签 → 歧义枚举。
	nested, err := a.Tag.AddTag("动物", "暖色", "", "猫科")
	if err != nil {
		t.Fatalf("add nested 1: %v", err)
	}
	root, err := a.Tag.AddTag("颜色", "暖色", "", "")
	if err != nil {
		t.Fatalf("add root-ish 暖色(颜色): %v", err)
	}

	// 「暖色」在动物(嵌套)与颜色(根)各一 → 结构化歧义错误，候选带可复制的 ID。
	_, err = a.Tag.ResolveTagID("暖色")
	if !errors.Is(err, serr.Invalid) {
		t.Fatalf("ambiguous name = %v, want serr.Invalid", err)
	}
	var amb *svctag.AmbiguousTagError
	if !errors.As(err, &amb) {
		t.Fatalf("ambiguous name = %T, want *tag.AmbiguousTagError", err)
	}
	if len(amb.Candidates) != 2 {
		t.Fatalf("candidates = %d, want 2", len(amb.Candidates))
	}
	wantCats := map[string]bool{"动物": false, "颜色": false}
	for _, c := range amb.Candidates {
		if _, ok := wantCats[c.Category]; ok {
			wantCats[c.Category] = true
		}
	}
	for cat, seen := range wantCats {
		if !seen {
			t.Errorf("候选缺少分类 %q: %+v", cat, amb.Candidates)
		}
	}
	byID := map[uint]bool{}
	for _, c := range amb.Candidates {
		byID[c.ID] = true
	}
	for _, id := range []uint{nested.TagID, root.TagID} {
		if !byID[id] {
			t.Errorf("候选缺少 ID %d: %+v", id, amb.Candidates)
		}
	}
}
