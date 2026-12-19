package tag_test

import (
	"fmt"
	"slices"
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

	if _, err := repo.ByID(rootA.TagID).Exec(); err != nil {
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

// 分页读取必须按显示路径（"父 / 子"）全局排序，而不是插入序：第 2 页的首行
// 路径不得排在第 1 页末行之前；父行被删的孤儿标签按自身名字参与排序，
// 不允许从列表里消失。
func TestListOrderedByDisplayPathAcrossPages(t *testing.T) {
	db := testdb.New(t)
	cat := model.TagCategory{CategoryName: "A"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	// 插入序刻意与路径序相反：zebra 先建，alpha 后建，子标签挂在 alpha 下。
	zebra := model.Tag{CategoryID: cat.CategoryID, TagName: "zebra"}
	if err := db.Create(&zebra).Error; err != nil {
		t.Fatal(err)
	}
	alpha := model.Tag{CategoryID: cat.CategoryID, TagName: "alpha"}
	if err := db.Create(&alpha).Error; err != nil {
		t.Fatal(err)
	}
	beta := model.Tag{CategoryID: cat.CategoryID, TagName: "beta"}
	if err := db.Create(&beta).Error; err != nil {
		t.Fatal(err)
	}
	// 孤儿：parent 指向不存在的行。
	orphan := model.Tag{CategoryID: cat.CategoryID, TagName: "orphan", ParentID: uintp(999999)}
	if err := db.Create(&orphan).Error; err != nil {
		t.Fatal(err)
	}
	deep := model.Tag{CategoryID: cat.CategoryID, TagName: "deep", ParentID: &beta.TagID}
	if err := db.Create(&deep).Error; err != nil {
		t.Fatal(err)
	}

	repo := repoTag.NewRepository(db)
	first, total, err := repo.ListWithPath(cat.CategoryID, 0, 3)
	if err != nil {
		t.Fatalf("list page 1: %v", err)
	}
	if total != 5 {
		t.Fatalf("total = %d, want 5 (孤儿也必须在列)", total)
	}
	second, _, err := repo.ListWithPath(cat.CategoryID, 3, 3)
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	want := []string{"alpha", "beta", "beta / deep", "orphan", "zebra"}
	got := make([]string, 0, len(want))
	for _, page := range [][]repoTag.TagWithPath{first, second} {
		for _, tag := range page {
			got = append(got, tag.Path)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("跨页路径序列 = %v, want %v", got, want)
	}
}

func uintp(v uint) *uint { return &v }

func TestFindWithAncestorsHandlesLargeAndDuplicateIDLists(t *testing.T) {
	db := testdb.New(t)
	repo := repoTag.NewRepository(db)
	cat := model.TagCategory{CategoryName: "批量"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	root := model.Tag{CategoryID: cat.CategoryID, TagName: "root"}
	if err := db.Create(&root).Error; err != nil {
		t.Fatal(err)
	}
	child := model.Tag{CategoryID: cat.CategoryID, TagName: "child", ParentID: &root.TagID}
	if err := db.Create(&child).Error; err != nil {
		t.Fatal(err)
	}

	many := make([]uint, 40000)
	for i := range many {
		if i%2 == 0 {
			many[i] = root.TagID
		} else {
			many[i] = child.TagID
		}
	}
	tags, err := repo.FindWithAncestors(many)
	if err != nil {
		t.Fatalf("FindWithAncestors duplicates: %v", err)
	}
	if len(tags) != 2 {
		t.Fatalf("duplicate id list returned %d tags, want 2", len(tags))
	}

	bulk := make([]model.Tag, 1200)
	for i := range bulk {
		bulk[i] = model.Tag{CategoryID: cat.CategoryID, TagName: fmt.Sprintf("bulk-%d", i)}
	}
	if err := db.CreateInBatches(&bulk, 100).Error; err != nil {
		t.Fatalf("create bulk tags: %v", err)
	}
	ids := make([]uint, len(bulk))
	for i := range bulk {
		ids[i] = bulk[i].TagID
	}
	tags, err = repo.FindWithAncestors(ids)
	if err != nil {
		t.Fatalf("FindWithAncestors batched: %v", err)
	}
	if len(tags) != len(ids) {
		t.Fatalf("batched id list returned %d tags, want %d", len(tags), len(ids))
	}
}
