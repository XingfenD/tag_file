package taggroup_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/internal/model"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	"github.com/XingfenD/tag_file/internal/testdb"
	gormLogger "gorm.io/gorm/logger"
)

// seedGroupWithTwoValues builds one file whose default group carries the same
// tag twice, each association with its own value — the shape that makes
// TagsByGroupIDs return the tag once per value without the group clause.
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

func TestFileTagValuesByFileGroup_KeepsValuesPerFileAndTag(t *testing.T) {
	repo, group, file, tag := seedGroupWithTwoValues(t)

	got, err := repo.FileTagValuesByFileGroup([]uint{file.FileID}, map[uint]uint{file.FileID: group.GroupID})
	if err != nil {
		t.Fatalf("FileTagValuesByFileGroup: %v", err)
	}
	values := got[file.FileID][tag.TagID]
	if len(values) != 2 {
		t.Fatalf("标签 %d 的值 = %v, want 两个值", tag.TagID, values)
	}
	if values[0] != "橘色" || values[1] != "黑色" {
		t.Errorf("值 = %v, want [橘色 黑色]", values)
	}
}

type insertSpy struct {
	gormLogger.Interface
	mu sync.Mutex
	n  int
}

func (c *insertSpy) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	sql, _ := fc()
	if strings.Contains(sql, "INSERT INTO `tag_groups`") {
		c.mu.Lock()
		c.n++
		c.mu.Unlock()
	}
}

// 大批量的组插入必须分批，超出一条语句的绑定变量上限就会整批失败。
func TestCreateGroupsBatch_SplitsLargeInsert(t *testing.T) {
	db := testdb.New(t)
	repo := repoTagGroup.NewRepository(db)

	groups := make([]model.TagGroup, 0, 1200)
	for i := 0; i < 1200; i++ {
		groups = append(groups, model.TagGroup{FileID: 1, GroupName: fmt.Sprintf("g%d", i)})
	}

	spy := &insertSpy{Interface: gormLogger.Default.LogMode(gormLogger.Silent)}
	previous := db.Logger
	db.Logger = spy
	t.Cleanup(func() { db.Logger = previous })

	if err := repo.CreateGroupsBatch(groups); err != nil {
		t.Fatalf("CreateGroupsBatch: %v", err)
	}
	var count int64
	if err := db.Model(&model.TagGroup{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1200 {
		t.Errorf("rows = %d, want 1200", count)
	}
	if spy.n < 2 {
		t.Errorf("INSERT 语句 %d 条, want 分批 (>=2)", spy.n)
	}
}
