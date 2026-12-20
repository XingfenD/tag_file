package tag_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/service/serr"
	svctag "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func mustCategory(t *testing.T, a *app.App, name string) *model.TagCategory {
	t.Helper()
	category, err := a.Category.AddCategory(name, "")
	if err != nil {
		t.Fatalf("add category %s: %v", name, err)
	}
	return category
}

func TestTagService_AddTag_RejectsDuplicate(t *testing.T) {
	a := app.New(testdb.New(t))
	category := mustCategory(t, a, "动物")

	_, err := a.Tag.AddTag(category.CategoryID, "猫", "", 0)
	if err != nil {
		t.Fatalf("first add: %v", err)
	}
	_, err = a.Tag.AddTag(category.CategoryID, "猫", "", 0)
	if err == nil {
		t.Fatal("expected duplicate error at same level")
	}
}

func TestTagService_AddTag_ParentMustExistInSameCategory(t *testing.T) {
	a := app.New(testdb.New(t))
	animals := mustCategory(t, a, "动物")
	colors := mustCategory(t, a, "颜色")

	foreign, err := a.Tag.AddTag(colors.CategoryID, "暖色", "", 0)
	if err != nil {
		t.Fatalf("add foreign tag: %v", err)
	}

	if _, err := a.Tag.AddTag(animals.CategoryID, "猫", "", 424242); !errors.Is(err, serr.NotFound) {
		t.Fatalf("missing parent = %v, want serr.NotFound", err)
	}
	if _, err := a.Tag.AddTag(animals.CategoryID, "猫", "", foreign.TagID); !errors.Is(err, serr.Invalid) {
		t.Fatalf("cross-category parent = %v, want serr.Invalid", err)
	}
}

func TestTagService_RemoveTagByID(t *testing.T) {
	a := app.New(testdb.New(t))
	category := mustCategory(t, a, "类型")

	tag, err := a.Tag.AddTag(category.CategoryID, "tmp", "", 0)
	if err != nil {
		t.Fatalf("add tag: %v", err)
	}

	if err := a.Tag.RemoveTagByID(tag.TagID); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if err := a.Tag.RemoveTagByID(tag.TagID); !errors.Is(err, serr.NotFound) {
		t.Fatalf("second remove = %v, want serr.NotFound", err)
	}
}

func TestTagService_ListTags_LoadsCategory(t *testing.T) {
	a := app.New(testdb.New(t))
	category := mustCategory(t, a, "动物")

	if _, err := a.Tag.AddTag(category.CategoryID, "猫", "", 0); err != nil {
		t.Fatalf("add tag: %v", err)
	}

	tags, _, err := a.Tag.ListTagsByCategoryID(0, 0, 0)
	if err != nil {
		t.Fatalf("ListTagsByCategoryID: %v", err)
	}
	if len(tags) != 1 {
		t.Fatalf("ListTagsByCategoryID returned %d tags, want 1", len(tags))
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
	category := mustCategory(t, a, "类型")
	tag, err := a.Tag.AddTag(category.CategoryID, "猫", "旧描述", 0)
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

// Nested tag names are unique per parent; resolving one within a category refuses ambiguity.
func TestFindTagInCategory_AmbiguousNameIsInvalid(t *testing.T) {
	a := app.New(testdb.New(t))
	category := mustCategory(t, a, "动物")

	big, err := a.Tag.AddTag(category.CategoryID, "大猫", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	small, err := a.Tag.AddTag(category.CategoryID, "小猫", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	first, err := a.Tag.AddTag(category.CategoryID, "毛", "", big.TagID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.Tag.AddTag(category.CategoryID, "毛", "", small.TagID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = a.Tag.FindTagInCategory(category.CategoryID, "毛")
	var amb *svctag.AmbiguousTagError
	if !errors.As(err, &amb) {
		t.Fatalf("FindTagInCategory(毛) = %v, want AmbiguousTagError", err)
	}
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
	category := mustCategory(t, a, "类型")
	tag, err := a.Tag.AddTag(category.CategoryID, "猫", "", 0)
	if err != nil {
		t.Fatal(err)
	}

	_, err = a.Tag.UpdateTag(tag.TagID, "", nil, &tag.TagID)
	if !errors.Is(err, serr.Invalid) {
		t.Fatalf("把自己设为父标签 = %v, want serr.Invalid", err)
	}
}

func TestTagPathsByIDs(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	category := mustCategory(t, a, "动物")

	cat, err := a.Tag.AddTag(category.CategoryID, "猫科", "", 0)
	if err != nil {
		t.Fatalf("add root: %v", err)
	}
	kitty, err := a.Tag.AddTag(category.CategoryID, "猫", "", cat.TagID)
	if err != nil {
		t.Fatalf("add child: %v", err)
	}
	lonely, err := a.Tag.AddTag(category.CategoryID, "孤儿", "", 0)
	if err != nil {
		t.Fatalf("add orphan: %v", err)
	}
	// Seed a dangling parent directly: AddTag requires it to exist.
	dangling := lonely.TagID + 1000
	if err := db.Model(&model.Tag{}).Where("tag_id = ?", lonely.TagID).
		Update("parent_id", dangling).Error; err != nil {
		t.Fatalf("orphan parent: %v", err)
	}

	deepNames := make([]string, 0, 25)
	prev := uint(0)
	for i := 0; i < 25; i++ {
		name := "d" + strings.Repeat("x", i+1)
		created, err := a.Tag.AddTag(category.CategoryID, name, "", prev)
		if err != nil {
			t.Fatalf("deep add %d: %v", i, err)
		}
		deepNames = append(deepNames, name)
		prev = created.TagID
	}
	var deepest model.Tag
	if err := db.Where("tag_name = ?", deepNames[24]).First(&deepest).Error; err != nil {
		t.Fatalf("read deepest: %v", err)
	}

	paths, err := a.Tag.TagPathsByIDs([]uint{cat.TagID, kitty.TagID, lonely.TagID, deepest.TagID, 424242})
	if err != nil {
		t.Fatalf("TagPathsByIDs: %v", err)
	}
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

func TestResolveTagIDByName(t *testing.T) {
	a := app.New(testdb.New(t))
	animals := mustCategory(t, a, "动物")
	colors := mustCategory(t, a, "颜色")

	cat, err := a.Tag.AddTag(animals.CategoryID, "猫科", "", 0)
	if err != nil {
		t.Fatalf("add root: %v", err)
	}

	// A numeric-looking name resolves as a name, not as an ID.
	numeric, err := a.Tag.AddTag(animals.CategoryID, "77", "", 0)
	if err != nil {
		t.Fatalf("add numeric-named tag: %v", err)
	}
	if id, err := a.Tag.ResolveTagIDByName("77"); err != nil || id != numeric.TagID {
		t.Errorf("numeric name = (%d, %v), want (%d, nil)", id, err, numeric.TagID)
	}
	if id, err := a.Tag.ResolveTagIDByName("猫科"); err != nil || id != cat.TagID {
		t.Errorf("unique name = (%d, %v), want (%d, nil)", id, err, cat.TagID)
	}
	if _, err := a.Tag.ResolveTagIDByName("不存在"); !errors.Is(err, serr.NotFound) {
		t.Errorf("unknown = %v, want serr.NotFound", err)
	}

	nested, err := a.Tag.AddTag(animals.CategoryID, "暖色", "", cat.TagID)
	if err != nil {
		t.Fatalf("add nested 1: %v", err)
	}
	root, err := a.Tag.AddTag(colors.CategoryID, "暖色", "", 0)
	if err != nil {
		t.Fatalf("add root-ish 暖色(颜色): %v", err)
	}

	_, err = a.Tag.ResolveTagIDByName("暖色")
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

func TestTagService_ValidatesNamesAndValues(t *testing.T) {
	a := app.New(testdb.New(t))
	category := mustCategory(t, a, "动物")
	for _, name := range []string{"", "   ", strings.Repeat("猫", constant.NameMaxRunes+1)} {
		if _, err := a.Tag.AddTag(category.CategoryID, name, "", 0); !errors.Is(err, serr.Invalid) {
			t.Errorf("AddTag(%q) = %v, want serr.Invalid", name, err)
		}
	}

	maxName := strings.Repeat("猫", constant.NameMaxRunes)
	tag, err := a.Tag.AddTag(category.CategoryID, "  "+maxName+"  ", "", 0)
	if err != nil || tag.TagName != maxName {
		t.Fatalf("AddTag(max name) = (%+v, %v), want trimmed %d-rune name", tag, err, constant.NameMaxRunes)
	}
	if _, err := a.Tag.UpdateTag(tag.TagID, "   ", nil, nil); !errors.Is(err, serr.Invalid) {
		t.Fatalf("UpdateTag(blank) = %v, want serr.Invalid", err)
	}
	if _, err := a.Tag.UpdateTag(tag.TagID, maxName+"猫", nil, nil); !errors.Is(err, serr.Invalid) {
		t.Fatalf("UpdateTag(overlong) = %v, want serr.Invalid", err)
	}
	if got, err := a.Tag.FindByID(tag.TagID); err != nil || got.TagName != maxName {
		t.Fatalf("rejected updates changed tag to %q (%v)", got.TagName, err)
	}

	maxValue := strings.Repeat("值", constant.ValueMaxRunes)
	if _, err := a.Tag.AddTagValueByID(tag.TagID, "   "); !errors.Is(err, serr.Invalid) {
		t.Fatalf("AddTagValue(blank) = %v, want serr.Invalid", err)
	}
	val, err := a.Tag.AddTagValueByID(tag.TagID, " "+maxValue+" ")
	if err != nil || val.Value != maxValue {
		t.Fatalf("AddTagValue(max) = (%+v, %v), want trimmed max value", val, err)
	}
	if _, err := a.Tag.AddTagValueByID(tag.TagID, maxValue+"值"); !errors.Is(err, serr.Invalid) {
		t.Fatalf("AddTagValue(overlong) = %v, want serr.Invalid", err)
	}
}
