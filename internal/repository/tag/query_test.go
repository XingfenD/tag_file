package tag_test

import (
	"sort"
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoTag "github.com/XingfenD/tag_file/internal/repository/tag"
	"github.com/XingfenD/tag_file/internal/testdb"
)

// 根标签按 name 全局查重（不按分类），嵌套标签则按父级限定。
func TestByParentAndName_ScopesRootGloballyAndChildrenToParent(t *testing.T) {
	db := testdb.New(t)
	a := model.TagCategory{CategoryName: "A"}
	b := model.TagCategory{CategoryName: "B"}
	for _, c := range []*model.TagCategory{&a, &b} {
		if err := db.Create(c).Error; err != nil {
			t.Fatal(err)
		}
	}
	rootA := model.Tag{CategoryID: a.CategoryID, TagName: "猫"}
	rootB := model.Tag{CategoryID: b.CategoryID, TagName: "猫"}
	for _, tag := range []*model.Tag{&rootA, &rootB} {
		if err := db.Create(tag).Error; err != nil {
			t.Fatal(err)
		}
	}
	parentA := model.Tag{CategoryID: a.CategoryID, TagName: "橘猫"}
	if err := db.Create(&parentA).Error; err != nil {
		t.Fatal(err)
	}
	childA := model.Tag{CategoryID: a.CategoryID, TagName: "小猫", ParentID: &parentA.TagID}
	childB := model.Tag{CategoryID: b.CategoryID, TagName: "小猫", ParentID: &rootB.TagID}
	for _, tag := range []*model.Tag{&childA, &childB} {
		if err := db.Create(tag).Error; err != nil {
			t.Fatal(err)
		}
	}

	repo := repoTag.NewRepository(db)

	roots, err := repo.Find().ByParentAndName(nil, "猫").All()
	if err != nil {
		t.Fatalf("roots: %v", err)
	}
	if len(roots) != 2 {
		t.Errorf("根标签「猫」= %d 条, want 2 (跨分类的全局查重输入)", len(roots))
	}

	children, err := repo.Find().ByParentAndName(&rootB.TagID, "小猫").All()
	if err != nil {
		t.Fatalf("children: %v", err)
	}
	if len(children) != 1 || children[0].TagID != childB.TagID {
		t.Errorf("rootB 下「小猫」= %+v, want only %d", children, childB.TagID)
	}

	if _, err := repo.Find().ByID(rootA.TagID).Exec(); err != nil {
		t.Fatalf("ByID: %v", err)
	}
}

// Overlapping roots must not yield an id twice: callers feed the result into
// "tag_id IN (...)" clauses and into tag counting.
func TestGetDescendantIDsMultiDedupesOverlappingRoots(t *testing.T) {
	db := testdb.New(t)
	repo := repoTag.NewRepository(db)

	cat := model.TagCategory{CategoryName: "动物"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	parent := model.Tag{CategoryID: cat.CategoryID, TagName: "猫"}
	if err := db.Create(&parent).Error; err != nil {
		t.Fatal(err)
	}
	child := model.Tag{CategoryID: cat.CategoryID, TagName: "橘猫", ParentID: &parent.TagID}
	if err := db.Create(&child).Error; err != nil {
		t.Fatal(err)
	}

	ids, err := repo.GetDescendantIDsMulti([]uint{parent.TagID, child.TagID})
	if err != nil {
		t.Fatalf("GetDescendantIDsMulti: %v", err)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	want := []uint{parent.TagID, child.TagID}
	sort.Slice(want, func(i, j int) bool { return want[i] < want[j] })
	if len(ids) != len(want) || ids[0] != want[0] || ids[1] != want[1] {
		t.Errorf("ids = %v, want %v", ids, want)
	}
}

func TestDelete_WithoutSelectorReturnsError(t *testing.T) {
	repo := repoTag.NewRepository(testdb.New(t))

	if err := repo.Delete().Exec(); err == nil {
		t.Fatal("Delete().Exec() with no selector must return an error, not panic")
	}
	if _, err := repo.Delete().ExecCount(); err == nil {
		t.Fatal("Delete().ExecCount() with no selector must return an error, not panic")
	}
}
