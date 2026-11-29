package tag_test

import (
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/testdb"
)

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
	// 未知名报错。
	if _, err := a.Tag.ResolveTagID("不存在"); err == nil || !strings.Contains(err.Error(), "标签 '不存在' 不存在") {
		t.Errorf("unknown = %v, want 「标签 '不存在' 不存在」", err)
	}

	// 两个分类下各有一个同名嵌套标签 → 歧义枚举。
	if _, err := a.Tag.AddTag("动物", "暖色", "", "猫科"); err != nil {
		t.Fatalf("add nested 1: %v", err)
	}
	c2, err := a.Tag.AddTag("动物", "长颈鹿", "", "")
	if err != nil {
		t.Fatalf("add root 2: %v", err)
	}
	if _, err := a.Tag.AddTag("颜色", "暖色", "", ""); err != nil {
		t.Fatalf("add root-ish 暖色(颜色): %v", err)
	}
	_ = c2

	// 「暖色」在动物(嵌套)与颜色(根)各一 → 多匹配。
	_, err = a.Tag.ResolveTagID("暖色")
	if err == nil {
		t.Fatal("ambiguous name: want error")
	}
	msg := err.Error()
	for _, want := range []string{"标签 '暖色' 存在多个匹配:", "分类=动物", "分类=颜色", "请使用标签ID指定"} {
		if !strings.Contains(msg, want) {
			t.Errorf("ambiguous error %q, want 含 %q", msg, want)
		}
	}
	for _, line := range strings.Split(msg, "\n") {
		if strings.Contains(line, "分类=动物") || strings.Contains(line, "分类=颜色") {
			if !strings.Contains(line, "ID=") {
				t.Errorf("listing line %q missing ID=", line)
			}
		}
	}
}
