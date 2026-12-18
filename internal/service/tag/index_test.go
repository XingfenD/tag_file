package tag

import (
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
)

func tagPtr(v uint) *uint { return &v }

func TestTagIndexResolvesDisplayRootsPathsAndTree(t *testing.T) {
	tags := []model.Tag{
		{TagID: 1, TagName: "A"},
		{TagID: 2, TagName: "B", ParentID: tagPtr(1)},
		{TagID: 3, TagName: "C", ParentID: tagPtr(2)},
		{TagID: 4, TagName: "D", ParentID: tagPtr(1)},
		{TagID: 5, TagName: "self", ParentID: tagPtr(5)},
		{TagID: 6, TagName: "orphan", ParentID: tagPtr(999)},
		{TagID: 7, TagName: "orphan-child", ParentID: tagPtr(6)},
		{TagID: 8, TagName: "cycle-b", ParentID: tagPtr(9)},
		{TagID: 9, TagName: "cycle-a", ParentID: tagPtr(8)},
		{TagID: 10, TagName: "p", ParentID: tagPtr(11)},
		{TagID: 11, TagName: "q", ParentID: tagPtr(12)},
		{TagID: 12, TagName: "r", ParentID: tagPtr(10)},
		{TagID: 13, TagName: "tail", ParentID: tagPtr(11)},
	}
	idx := NewTagIndex(tags)

	paths := idx.Paths([]uint{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 424242})
	want := map[uint]string{
		1:      "A",
		2:      "A / B",
		3:      "A / B / C",
		4:      "A / D",
		5:      "self",
		6:      "orphan",
		7:      "orphan / orphan-child",
		8:      "cycle-b",
		9:      "cycle-b / cycle-a",
		10:     "p",
		11:     "p / r / q",
		12:     "p / r",
		13:     "p / r / q / tail",
		424242: "?",
	}
	for id, expected := range want {
		if got := paths[id]; got != expected {
			t.Errorf("Path(%d) = %q, want %q", id, got, expected)
		}
	}
	if idx.Paths(nil) != nil {
		t.Error("Paths(nil) = non-nil, want nil")
	}
	if got := idx.Paths([]uint{2, 2})[2]; got != "A / B" {
		t.Errorf("duplicate id path = %q, want A / B", got)
	}

	tree := idx.Tree()
	seen := map[uint]int{}
	var walk func([]TagTreeNode, map[uint]bool)
	walk = func(nodes []TagTreeNode, ancestors map[uint]bool) {
		for _, n := range nodes {
			seen[n.Tag.TagID]++
			if ancestors[n.Tag.TagID] {
				t.Fatalf("cycle at %d", n.Tag.TagID)
			}
			if n.Path != want[n.Tag.TagID] {
				t.Errorf("tree node %d path = %q, want %q", n.Tag.TagID, n.Path, want[n.Tag.TagID])
			}
			next := map[uint]bool{n.Tag.TagID: true}
			for id := range ancestors {
				next[id] = true
			}
			walk(n.Children, next)
		}
	}
	walk(tree, map[uint]bool{})
	for _, tag := range tags {
		if seen[tag.TagID] != 1 {
			t.Errorf("tag %d appears %d times, want 1", tag.TagID, seen[tag.TagID])
		}
	}
}

func TestTagIndexTruncatesDeepPathsAtSharedLimit(t *testing.T) {
	tags := make([]model.Tag, 0, 25)
	for i := 1; i <= 25; i++ {
		var parent *uint
		if i > 1 {
			parent = tagPtr(uint(i - 1))
		}
		tags = append(tags, model.Tag{TagID: uint(i), TagName: "n" + strings.Repeat("x", i), ParentID: parent})
	}
	idx := NewTagIndex(tags)

	for _, depth := range []int{19, 20, 21} {
		if got := idx.Path(uint(depth)); strings.HasPrefix(got, "...") {
			t.Errorf("depth %d path truncated: %q", depth, got)
		}
	}
	for _, depth := range []int{22, 23, 25} {
		got := idx.Path(uint(depth))
		if !strings.HasPrefix(got, "... / ") {
			t.Errorf("depth %d path = %q, want ... prefix", depth, got)
		}
		if strings.Count(got, " / ") != 21 {
			t.Errorf("depth %d path has %d separators, want 21 names", depth, strings.Count(got, " / "))
		}
	}
}

func TestTagIndexSortsSiblingsByNameThenID(t *testing.T) {
	idx := NewTagIndex([]model.Tag{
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
