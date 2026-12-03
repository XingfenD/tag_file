package taggroup_test

import (
	"testing"

	"github.com/XingfenD/tag_file/internal/model"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	"github.com/XingfenD/tag_file/internal/testdb"
)

// seedGroupWithTwoValues builds one file whose default group carries the same
// tag twice, each association with its own value — the shape that used to make
// TagsByGroupIDs return the tag once per value.
func seedGroupWithTwoValues(t *testing.T) (*repoTagGroup.Repository, model.TagGroup, model.File, model.Tag) {
	t.Helper()
	db := testdb.New(t)
	repo := repoTagGroup.NewRepository(db)

	cat := model.TagCategory{CategoryName: "动物"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "猫"}
	if err := db.Create(&tag).Error; err != nil {
		t.Fatal(err)
	}
	file := model.File{FilePath: "a.jpg", FileName: "a.jpg", FileSize: 1, FileType: "image/jpeg"}
	if err := db.Create(&file).Error; err != nil {
		t.Fatal(err)
	}
	group := model.TagGroup{FileID: file.FileID, GroupName: "default", IsDefault: true}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"橘色", "黑色"} {
		row := model.TagGroupTag{GroupID: group.GroupID, FileID: file.FileID, TagID: tag.TagID, TagValue: value}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	return repo, group, file, tag
}

func TestTagsByGroupIDs_ReturnsEachTagOncePerGroup(t *testing.T) {
	repo, group, _, tag := seedGroupWithTwoValues(t)

	got, err := repo.TagsByGroupIDs([]uint{group.GroupID})
	if err != nil {
		t.Fatalf("TagsByGroupIDs: %v", err)
	}
	tags := got[group.GroupID]
	if len(tags) != 1 {
		t.Fatalf("组 %d 返回 %d 条标签, want 1: %+v", group.GroupID, len(tags), tags)
	}
	if tags[0].TagID != tag.TagID {
		t.Errorf("返回标签 %d, want %d", tags[0].TagID, tag.TagID)
	}
	if tags[0].Category.CategoryName != "动物" {
		t.Errorf("返回标签未带分类: %+v", tags[0].Category)
	}
}

func TestTagsByGroupIDs_EmptyInputIsNil(t *testing.T) {
	repo, _, _, _ := seedGroupWithTwoValues(t)

	got, err := repo.TagsByGroupIDs(nil)
	if err != nil {
		t.Fatalf("TagsByGroupIDs(nil): %v", err)
	}
	if got != nil {
		t.Errorf("空输入返回 %v, want nil", got)
	}
}

func TestFileTagValuesBatch_KeepsValuesPerFileAndTag(t *testing.T) {
	repo, _, file, tag := seedGroupWithTwoValues(t)

	got, err := repo.FileTagValuesBatch([]uint{file.FileID})
	if err != nil {
		t.Fatalf("FileTagValuesBatch: %v", err)
	}
	values := got[file.FileID][tag.TagID]
	if len(values) != 2 {
		t.Fatalf("标签 %d 的值 = %v, want 两个值", tag.TagID, values)
	}
	if values[0] != "橘色" || values[1] != "黑色" {
		t.Errorf("值 = %v, want [橘色 黑色]", values)
	}
}
