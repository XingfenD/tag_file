package file_test

import (
	"github.com/XingfenD/tag_file/internal/model"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/testdb"
	"testing"
)

// 「a/」不能把「ab/」也带进来；递归/直接子级两种语义都要在共享前缀下有正确边界。
func TestFindPathsUnder_SharedPrefixStaysInsideDirectory(t *testing.T) {
	db := testdb.New(t)
	for _, path := range []string{"a/1.jpg", "ab/2.jpg", "a/b/3.jpg", "中文/图.jpg"} {
		f := model.File{FilePath: path, FileName: path, FileSize: 1, FileType: "image/jpeg"}
		if err := db.Create(&f).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := repoFile.NewRepository(db)

	pathsOf := func(files []model.File) []string {
		out := make([]string, 0, len(files))
		for _, f := range files {
			out = append(out, f.FilePath)
		}
		return out
	}

	recursive, err := repo.FindPathsUnder("a/", true)
	if err != nil {
		t.Fatalf("recursive: %v", err)
	}
	if got := pathsOf(recursive); len(got) != 2 || got[0] != "a/1.jpg" || got[1] != "a/b/3.jpg" {
		t.Errorf("recursive a/ = %v, want [a/1.jpg a/b/3.jpg]", got)
	}

	direct, err := repo.FindPathsUnder("a/", false)
	if err != nil {
		t.Fatalf("direct: %v", err)
	}
	if got := pathsOf(direct); len(got) != 1 || got[0] != "a/1.jpg" {
		t.Errorf("direct a/ = %v, want [a/1.jpg]", got)
	}

	cjk, err := repo.FindPathsUnder("中文/", true)
	if err != nil {
		t.Fatalf("cjk: %v", err)
	}
	if got := pathsOf(cjk); len(got) != 1 || got[0] != "中文/图.jpg" {
		t.Errorf("cjk = %v, want [中文/图.jpg]", got)
	}

	// A prefix without the trailing slash must not widen into a sibling.
	normalized, err := repo.FindPathsUnder("a", true)
	if err != nil {
		t.Fatalf("no-slash prefix: %v", err)
	}
	if got := pathsOf(normalized); len(got) != 2 || got[0] != "a/1.jpg" || got[1] != "a/b/3.jpg" {
		t.Errorf("a = %v, want [a/1.jpg a/b/3.jpg]", got)
	}
}

func TestFind_WithoutSelectorReturnsError(t *testing.T) {
	repo := repoFile.NewRepository(testdb.New(t))

	if _, err := repo.Find().Exec(); err == nil {
		t.Fatal("Find().Exec() with no selector must return an error, not panic")
	}
}

// TagCnt 是展示用的非负计数：多减一次不能把它压成负数。
func TestIncrementTagCnt_ClampsAtZero(t *testing.T) {
	db := testdb.New(t)
	f := model.File{FilePath: "a.jpg", FileName: "a.jpg", TagCnt: 1}
	if err := db.Create(&f).Error; err != nil {
		t.Fatal(err)
	}
	repo := repoFile.NewRepository(db)

	if err := repo.IncrementTagCnt(f.FileID, -5); err != nil {
		t.Fatalf("IncrementTagCnt: %v", err)
	}
	var got model.File
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagCnt != 0 {
		t.Errorf("TagCnt = %d, want 0", got.TagCnt)
	}

	if err := repo.IncrementTagCnt(f.FileID, 2); err != nil {
		t.Fatalf("IncrementTagCnt(+2): %v", err)
	}
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagCnt != 2 {
		t.Errorf("TagCnt = %d, want 2", got.TagCnt)
	}
}
