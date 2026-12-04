package file_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
	"github.com/XingfenD/tag_file/internal/testdb"
)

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
