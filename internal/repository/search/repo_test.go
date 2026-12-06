package search_test

import (
	"testing"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	repoSearch "github.com/XingfenD/tag_file/internal/repository/search"
	"github.com/XingfenD/tag_file/internal/testdb"
)

func TestRepository_SearchFilesAndPaged(t *testing.T) {
	db := testdb.New(t)
	t1 := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)

	cat := model.TagCategory{CategoryName: "动物"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "猫"}
	if err := db.Create(&tag).Error; err != nil {
		t.Fatal(err)
	}

	f1 := model.File{FilePath: "a_1.jpg", FileName: "a_1.jpg", FileSize: 100, FileType: "image/jpeg", UpdatedAt: t1}
	f2 := model.File{FilePath: "b1.png", FileName: "b1.png", FileSize: 300, FileType: "image/png", UpdatedAt: t2}
	for _, f := range []*model.File{&f1, &f2} {
		if err := db.Create(f).Error; err != nil {
			t.Fatal(err)
		}
	}
	g := model.TagGroup{FileID: f1.FileID, GroupName: "default", IsDefault: true}
	if err := db.Create(&g).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.TagGroupTag{
		GroupID:  g.GroupID,
		FileID:   f1.FileID,
		TagID:    tag.TagID,
		TagValue: "布偶",
	}).Error; err != nil {
		t.Fatal(err)
	}

	repo := repoSearch.NewRepository(db)

	// OR group with a tag_value leaf and a date leaf.
	got, err := repo.SearchFiles(repoSearch.FilterGroup{
		Logic: "or",
		Nodes: []repoSearch.FilterNode{
			{Type: "tag_value", Op: "has", TagIDs: []uint{tag.TagID}, StrVal: "布偶"},
			{Type: "date", Op: "gte", TimeVal: t2},
		},
	})
	if err != nil {
		t.Fatalf("SearchFiles: %v", err)
	}
	if len(got) != 2 || got[0].FilePath != "a_1.jpg" || got[1].FilePath != "b1.png" {
		t.Fatalf("SearchFiles = %+v, want [a_1.jpg b1.png]", got)
	}

	// Empty TagIDs with has returns nothing; with not_has returns all.
	got, err = repo.SearchFiles(repoSearch.FilterGroup{
		Logic: "and",
		Nodes: []repoSearch.FilterNode{{Type: "tag", Op: "has", TagIDs: nil}},
	})
	if err != nil || len(got) != 0 {
		t.Fatalf("empty tag has = (%d, %v), want (0, nil)", len(got), err)
	}

	// Paged search returns accurate total and slice.
	paged, total, err := repo.SearchFilesPaged(repoSearch.FilterGroup{
		Logic: "and",
		Nodes: []repoSearch.FilterNode{{Type: "size", Op: "gte", IntVal: 100}},
	}, 1, 1)
	if err != nil {
		t.Fatalf("SearchFilesPaged: %v", err)
	}
	if total != 2 || len(paged) != 1 || paged[0].FilePath != "b1.png" {
		t.Fatalf("paged = (%+v, %d), want ([b1.png], 2)", paged, total)
	}

	// Unknown leaf type/op returns an error.
	if _, err := repo.SearchFiles(repoSearch.FilterGroup{
		Logic: "and",
		Nodes: []repoSearch.FilterNode{{Type: "tag", Op: "gt"}},
	}); err == nil {
		t.Fatal("expected error for invalid leaf op, got nil")
	}
}
