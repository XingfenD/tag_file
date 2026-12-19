package tag_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	svctag "github.com/XingfenD/tag_file/internal/service/tag"
)

func TestTagIndexSortsSiblingsByNameThenID(t *testing.T) {
	idx := svctag.NewTagIndex([]model.Tag{
		{TagID: 3, TagName: "b"},
		{TagID: 2, TagName: "a"},
		{TagID: 1, TagName: "a"},
	})
	var got []uint
	for _, n := range idx.Tree() {
		got = append(got, n.Tag.TagID)
	}
	want := []uint{1, 2, 3}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}
