package tag_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	svctag "github.com/XingfenD/tag_file/internal/service/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
)

// pathFixture seeds one category with every shape the path contract names:
// ordinary trees, shared ancestors, repeated names, orphans, self references,
// cycles and deep chains. The same rows feed the SQL and Go path assertions.
type pathFixture struct {
	app    *app.App
	db     *gorm.DB
	cat    model.TagCategory
	ids    map[string]uint
	allIDs []uint
	deep   []string
	sep    []string
}

func newPathFixture(t *testing.T) *pathFixture {
	t.Helper()
	db := testdb.New(t)
	application := app.New(db)
	cat := mustCategory(t, application, "路径")
	f := &pathFixture{app: application, db: db, cat: *cat, ids: map[string]uint{}}

	add := func(name string, parent uint) model.Tag {
		t.Helper()
		tag, err := application.Tag.AddTag(cat.CategoryID, name, "", parent)
		if err != nil {
			t.Fatalf("add %s: %v", name, err)
		}
		f.ids[name] = tag.TagID
		f.allIDs = append(f.allIDs, tag.TagID)
		return *tag
	}

	// Ordinary three-level tree plus a shared ancestor.
	rootA := add("A", 0)
	tagB := add("B", rootA.TagID)
	add("C", tagB.TagID)
	tagD := add("D", rootA.TagID)
	add("E", rootA.TagID)
	add("同名", tagB.TagID)
	add("同名", tagD.TagID)

	// Orphan subtree: the parent row is missing, the child stays reachable.
	orphan := add("孤儿", 0)
	add("孤儿子", orphan.TagID)
	if err := db.Model(&model.Tag{}).Where("tag_id = ?", orphan.TagID).
		Update("parent_id", orphan.TagID+100000).Error; err != nil {
		t.Fatalf("orphan parent: %v", err)
	}

	// Self reference.
	self := add("自引用", 0)
	if err := db.Model(&model.Tag{}).Where("tag_id = ?", self.TagID).
		Update("parent_id", self.TagID).Error; err != nil {
		t.Fatalf("self parent: %v", err)
	}

	// Two-node cycle: the smaller id becomes the temporary root.
	x := add("环X", 0)
	y := add("环Y", 0)
	if err := db.Model(&model.Tag{}).Where("tag_id = ?", x.TagID).Update("parent_id", y.TagID).Error; err != nil {
		t.Fatalf("cycle x: %v", err)
	}
	if err := db.Model(&model.Tag{}).Where("tag_id = ?", y.TagID).Update("parent_id", x.TagID).Error; err != nil {
		t.Fatalf("cycle y: %v", err)
	}

	// Three-node cycle with outer subtrees: 3 -> 8 -> 12 -> 3 as parent links.
	p := add("环三", 0)
	q := add("环八", 0)
	r := add("环十二", 0)
	if err := db.Model(&model.Tag{}).Where("tag_id = ?", p.TagID).Update("parent_id", q.TagID).Error; err != nil {
		t.Fatalf("cycle p: %v", err)
	}
	if err := db.Model(&model.Tag{}).Where("tag_id = ?", q.TagID).Update("parent_id", r.TagID).Error; err != nil {
		t.Fatalf("cycle q: %v", err)
	}
	if err := db.Model(&model.Tag{}).Where("tag_id = ?", r.TagID).Update("parent_id", p.TagID).Error; err != nil {
		t.Fatalf("cycle r: %v", err)
	}
	add("环外一", q.TagID)
	add("环外二", r.TagID)

	// Deep chain: d1 .. d25.
	prev := uint(0)
	for i := 1; i <= 25; i++ {
		name := "d" + strings.Repeat("x", i)
		tag := add(name, prev)
		f.deep = append(f.deep, name)
		prev = tag.TagID
	}

	// Deep chain whose root name contains the display separator.
	sepRoot := add("A / B", 0)
	f.sep = append(f.sep, "A / B")
	prev = sepRoot.TagID
	for i := 1; i <= 23; i++ {
		name := fmt.Sprintf("s%d", i)
		tag := add(name, prev)
		f.sep = append(f.sep, name)
		prev = tag.TagID
	}

	return f
}

func (f *pathFixture) path(t *testing.T, name string) string {
	t.Helper()
	id, ok := f.ids[name]
	if !ok {
		t.Fatalf("unknown fixture tag %q", name)
	}
	paths, err := f.app.Tag.TagPathsByIDs([]uint{id})
	if err != nil {
		t.Fatalf("paths: %v", err)
	}
	return paths[id]
}

func (f *pathFixture) tags(t *testing.T) []model.Tag {
	t.Helper()
	var tags []model.Tag
	if err := f.db.Order("tag_id").Find(&tags).Error; err != nil {
		t.Fatalf("load tags: %v", err)
	}
	return tags
}

var pathContractCases = []struct {
	name string
	want string
}{
	{"A", "A"},
	{"B", "A / B"},
	{"C", "A / B / C"},
	{"D", "A / D"},
	{"孤儿", "孤儿"},
	{"孤儿子", "孤儿 / 孤儿子"},
	{"自引用", "自引用"},
	{"环X", "环X"},
	{"环Y", "环X / 环Y"},
	{"环三", "环三"},
	{"环十二", "环三 / 环十二"},
	{"环八", "环三 / 环十二 / 环八"},
	{"环外一", "环三 / 环十二 / 环八 / 环外一"},
	{"环外二", "环三 / 环十二 / 环外二"},
}

func TestTagPathContract(t *testing.T) {
	f := newPathFixture(t)
	idx := svctag.NewTagIndex(f.tags(t))
	for _, tc := range pathContractCases {
		if got := f.path(t, tc.name); got != tc.want {
			t.Errorf("TagPathsByIDs(%s) = %q, want %q", tc.name, got, tc.want)
		}
		if got := idx.Path(f.ids[tc.name]); got != tc.want {
			t.Errorf("TagIndex.Path(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}
	if idx.Paths(nil) != nil {
		t.Error("Paths(nil) = non-nil, want nil")
	}

	// Repeated names are distinguished by their parent chain.
	b := f.path(t, "B") + " / 同名"
	d := f.path(t, "D") + " / 同名"
	if b == d {
		t.Errorf("same-name tags share path %q", b)
	}
}

func TestTagPathDepthTruncation(t *testing.T) {
	f := newPathFixture(t)
	idx := svctag.NewTagIndex(f.tags(t))
	// d20 is 20 names deep, d21 is 21 names, d22+ must truncate.
	if got := f.path(t, f.deep[19]); strings.HasPrefix(got, "...") {
		t.Errorf("20-name path truncated: %q", got)
	}
	if got := f.path(t, f.deep[20]); strings.HasPrefix(got, "...") {
		t.Errorf("21-name path truncated: %q", got)
	}
	for _, i := range []int{21, 22, 24} {
		name := f.deep[i]
		got := f.path(t, name)
		if !strings.HasPrefix(got, "... / ") {
			t.Errorf("path(%s) = %q, want ... prefix", name, got)
		}
		if strings.Count(got, " / ") != 21 {
			t.Errorf("path(%s) has %d separators, want 21 (21 names)", name, strings.Count(got, " / "))
		}
		if !strings.HasSuffix(got, " / "+name) {
			t.Errorf("path(%s) = %q, want current node last", name, got)
		}
		if got := idx.Path(f.ids[name]); got != f.path(t, name) {
			t.Errorf("TagIndex.Path(%s) = %q, want SQL path %q", name, got, f.path(t, name))
		}
	}

	// A separator inside a root name is part of that node, not a cut point.
	for _, depth := range []int{21, 22, 23} {
		name := f.sep[depth]
		want := "... / " + strings.Join(f.sep[depth-20:depth+1], " / ")
		if got := f.path(t, name); got != want {
			t.Errorf("separator-chain path(%s) = %q, want %q", name, got, want)
		}
		if got := idx.Path(f.ids[name]); got != want {
			t.Errorf("TagIndex.Path(%s) = %q, want %q", name, got, want)
		}
		if strings.Contains(f.path(t, name), "B / s") {
			t.Errorf("separator-chain path(%s) left root suffix: %q", name, f.path(t, name))
		}
	}
}

func TestTagPathsByIDsMissingAndDuplicates(t *testing.T) {
	f := newPathFixture(t)
	b := f.ids["B"]
	paths, err := f.app.Tag.TagPathsByIDs([]uint{b, b, 424242})
	if err != nil {
		t.Fatalf("paths: %v", err)
	}
	if got := paths[b]; got != "A / B" {
		t.Errorf("duplicate id path = %q, want A / B", got)
	}
	if got := paths[424242]; got != "?" {
		t.Errorf("missing id path = %q, want ?", got)
	}
	idx := svctag.NewTagIndex(f.tags(t))
	if got := idx.Paths([]uint{b, b})[b]; got != "A / B" {
		t.Errorf("TagIndex duplicate id path = %q, want A / B", got)
	}
	if got := idx.Path(424242); got != "?" {
		t.Errorf("TagIndex missing id path = %q, want ?", got)
	}
}

// The tree must contain every row exactly once: orphaned and cyclic components
// are surfaced as temporary roots instead of disappearing from the view.
func TestListTagTreeContainsEveryTagExactlyOnce(t *testing.T) {
	f := newPathFixture(t)
	nodes, err := f.app.Tag.ListTagTree(0)
	if err != nil {
		t.Fatalf("ListTagTree: %v", err)
	}

	// Every seeded id, plus no phantom nodes.
	want := map[uint]bool{}
	for _, id := range f.allIDs {
		want[id] = true
	}

	seen := map[uint]int{}
	var walk func([]svctag.TagTreeNode, map[uint]bool)
	walk = func(list []svctag.TagTreeNode, ancestors map[uint]bool) {
		for _, n := range list {
			id := n.Tag.TagID
			seen[id]++
			if ancestors[id] {
				t.Fatalf("cycle in tree at %d", id)
			}
			if !want[id] {
				t.Fatalf("tree contains phantom id %d", id)
			}
			next := make(map[uint]bool, len(ancestors)+1)
			for k := range ancestors {
				next[k] = true
			}
			next[id] = true
			walk(n.Children, next)
		}
	}
	walk(nodes, map[uint]bool{})

	for id := range want {
		if seen[id] != 1 {
			t.Errorf("tag %d appears %d times in tree, want 1", id, seen[id])
		}
	}
}

// Query counts are contracts: the tree and path lookups must not re-run the
// recursive path CTE or reload categories they do not render.
func TestTagQueryCounts(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	cat := mustCategory(t, a, "计数")
	root, err := a.Tag.AddTag(cat.CategoryID, "root", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Tag.AddTag(cat.CategoryID, "child", "", root.TagID); err != nil {
		t.Fatal(err)
	}

	counter := testdb.WatchQueries(t, db)

	counter.Reset()
	if _, err := a.Tag.ListTagTree(0); err != nil {
		t.Fatalf("tree: %v", err)
	}
	if got := counter.Count(); got != 1 {
		t.Errorf("ListTagTree queries = %d, want 1", got)
	}

	counter.Reset()
	if _, err := a.Tag.TagPathsByIDs([]uint{root.TagID}); err != nil {
		t.Fatalf("paths: %v", err)
	}
	if got := counter.Count(); got != 1 {
		t.Errorf("TagPathsByIDs queries = %d, want 1", got)
	}

	counter.Reset()
	if _, _, err := a.Tag.ListTagsByCategoryID(cat.CategoryID, 0, 10); err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := counter.Count(); got != 2 {
		t.Errorf("paged list queries = %d, want 2 (count + page)", got)
	}

	counter.Reset()
	if _, _, err := a.Tag.SearchTagsByCategoryID(0, "root", 0, 10); err != nil {
		t.Fatalf("search: %v", err)
	}
	if got := counter.Count(); got != 2 {
		t.Errorf("paged search queries = %d, want 2 (count + page)", got)
	}
}

// Flat pages and TagPathsByIDs share one display-path contract for ordinary,
// orphaned, cyclic and deep components.
func TestFlatPathsMatchDisplayPathContract(t *testing.T) {
	f := newPathFixture(t)
	rows, _, err := f.app.Tag.ListTagsByCategoryID(f.cat.CategoryID, 0, 0)
	if err != nil {
		t.Fatalf("list flat: %v", err)
	}
	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.TagID)
	}
	paths, err := f.app.Tag.TagPathsByIDs(ids)
	if err != nil {
		t.Fatalf("paths: %v", err)
	}
	for _, row := range rows {
		if row.Path != paths[row.TagID] {
			t.Errorf("row %s path = %q, Go path = %q", row.TagName, row.Path, paths[row.TagID])
		}
	}
	if len(rows) != len(f.allIDs) {
		t.Errorf("flat rows = %d, want %d", len(rows), len(f.allIDs))
	}
}

func TestCountTagsByCategory(t *testing.T) {
	f := newPathFixture(t)
	other := mustCategory(t, f.app, "其他")
	if _, err := f.app.Tag.AddTag(other.CategoryID, "唯一", "", 0); err != nil {
		t.Fatal(err)
	}
	counts, err := f.app.Tag.CountTagsByCategory()
	if err != nil {
		t.Fatalf("CountTagsByCategory: %v", err)
	}
	if got := counts[f.cat.CategoryID]; got != int64(len(f.allIDs)) {
		t.Errorf("category count = %d, want %d", got, len(f.allIDs))
	}
	if got := counts[other.CategoryID]; got != 1 {
		t.Errorf("other category count = %d, want 1", got)
	}
}
