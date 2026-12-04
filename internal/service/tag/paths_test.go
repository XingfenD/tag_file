package tag_test

import (
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/testdb"
)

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

func TestTagPathsByIDsEmpty(t *testing.T) {
	a := app.New(testdb.New(t))
	if got := a.Tag.TagPathsByIDs(nil); got != nil {
		t.Errorf("empty ids = %#v, want nil map", got)
	}
}
