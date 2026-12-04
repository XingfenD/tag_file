package file_test

import (
	"errors"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	repoTagGroup "github.com/XingfenD/tag_file/internal/repository/taggroup"
	"github.com/XingfenD/tag_file/internal/service/serr"
	"github.com/XingfenD/tag_file/internal/testdb"
	"gorm.io/gorm"
)

func mustRow(t *testing.T, db *gorm.DB, v any) {
	t.Helper()
	if err := db.Create(v).Error; err != nil {
		t.Fatalf("create %+v: %v", v, err)
	}
}

// File.TagCnt is a denormalised count of tag_group_tags rows; dropping a group
// has to take its rows out of the counter as well.
func TestDeleteGroup_DecrementsFileTagCnt(t *testing.T) {
	a, db := newTestApp(t)

	f := model.File{FilePath: "a.jpg", FileName: "a.jpg", TagCnt: 4}
	mustRow(t, db, &f)

	cat := model.TagCategory{CategoryName: "类型"}
	mustRow(t, db, &cat)
	var tags []model.Tag
	for _, name := range []string{"t1", "t2", "t3", "t4"} {
		tag := model.Tag{CategoryID: cat.CategoryID, TagName: name}
		mustRow(t, db, &tag)
		tags = append(tags, tag)
	}

	def := model.TagGroup{FileID: f.FileID, GroupName: "default", IsDefault: true}
	extra := model.TagGroup{FileID: f.FileID, GroupName: "extra"}
	mustRow(t, db, &def)
	mustRow(t, db, &extra)

	mustRow(t, db, &model.TagGroupTag{GroupID: def.GroupID, FileID: f.FileID, TagID: tags[0].TagID})
	for _, tag := range tags[1:] {
		mustRow(t, db, &model.TagGroupTag{GroupID: extra.GroupID, FileID: f.FileID, TagID: tag.TagID})
	}

	svc := a.File
	if err := svc.DeleteGroup("a.jpg", extra.GroupID); err != nil {
		t.Fatalf("delete group: %v", err)
	}

	var got model.File
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatalf("reload file: %v", err)
	}
	if got.TagCnt != 1 {
		t.Fatalf("TagCnt = %d, want 1 (the default group keeps one tag)", got.TagCnt)
	}

	var remaining int64
	if err := db.Model(&model.TagGroupTag{}).Where("group_id = ?", extra.GroupID).Count(&remaining).Error; err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("group rows left = %d, want 0", remaining)
	}
}

// The group id arrives from the client, so it has to be proven to belong to the
// file being tagged; otherwise a write lands in another file's group while the
// counter is bumped on this one.
func TestTagFileToGroup_RejectsForeignGroup(t *testing.T) {
	a, db := newTestApp(t)

	fileA := model.File{FilePath: "a.jpg", FileName: "a.jpg"}
	fileB := model.File{FilePath: "b.jpg", FileName: "b.jpg"}
	mustRow(t, db, &fileA)
	mustRow(t, db, &fileB)

	groupA := model.TagGroup{FileID: fileA.FileID, GroupName: "default", IsDefault: true}
	groupB := model.TagGroup{FileID: fileB.FileID, GroupName: "default", IsDefault: true}
	mustRow(t, db, &groupA)
	mustRow(t, db, &groupB)

	cat := model.TagCategory{CategoryName: "类型"}
	mustRow(t, db, &cat)
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "t1"}
	other := model.Tag{CategoryID: cat.CategoryID, TagName: "t2"}
	mustRow(t, db, &tag)
	mustRow(t, db, &other)
	mustRow(t, db, &model.TagGroupTag{GroupID: groupB.GroupID, FileID: fileB.FileID, TagID: tag.TagID})
	if err := db.Model(&fileB).UpdateColumn("tag_cnt", 1).Error; err != nil {
		t.Fatalf("seed count: %v", err)
	}

	svc := a.File

	if err := svc.TagFileToGroup("a.jpg", other.TagID, "", groupB.GroupID); err == nil {
		t.Fatal("expected an error tagging into another file's group, got nil")
	}
	var rows int64
	if err := db.Model(&model.TagGroupTag{}).Where("group_id = ?", groupB.GroupID).Count(&rows).Error; err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if rows != 1 {
		t.Fatalf("foreign group holds %d rows, want only the owner's 1", rows)
	}

	if err := svc.UntagFileFromGroup("a.jpg", tag.TagID, "", groupB.GroupID); err == nil {
		t.Fatal("expected an error untagging from another file's group, got nil")
	}
	var kept int64
	if err := db.Model(&model.TagGroupTag{}).Where("group_id = ? AND tag_id = ?", groupB.GroupID, tag.TagID).Count(&kept).Error; err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if kept != 1 {
		t.Fatalf("owner's association removed: %d rows left, want 1", kept)
	}

	var gotB model.File
	if err := db.First(&gotB, fileB.FileID).Error; err != nil {
		t.Fatalf("reload b: %v", err)
	}
	if gotB.TagCnt != 1 {
		t.Fatalf("owner TagCnt = %d, want 1", gotB.TagCnt)
	}
}

func TestGroupByName_CRUDAndTagCnt(t *testing.T) {
	a, db := newTestApp(t)

	f := model.File{FilePath: "pic.jpg", FileName: "pic.jpg"}
	mustRow(t, db, &f)
	mustRow(t, db, &model.TagGroup{FileID: f.FileID, GroupName: "default", IsDefault: true})

	cat := model.TagCategory{CategoryName: "类型"}
	mustRow(t, db, &cat)
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "人像"}
	mustRow(t, db, &tag)

	// Missing file returns serr.NotFound.
	if _, err := a.File.CreateGroup("missing.jpg", "g1"); !errors.Is(err, serr.NotFound) {
		t.Fatalf("AddGroup(missing) = %v, want serr.NotFound", err)
	}

	g, err := a.File.CreateGroup("pic.jpg", "前景")
	if err != nil {
		t.Fatalf("AddGroup: %v", err)
	}
	if g.GroupName != "前景" {
		t.Fatalf("GroupName = %q, want 前景", g.GroupName)
	}

	groups, err := a.File.ListGroups("pic.jpg")
	if err != nil || len(groups) != 2 {
		t.Fatalf("ListGroups = (%d, %v), want 2", len(groups), err)
	}

	if err := a.File.TagFileByGroupName("pic.jpg", "前景", tag.TagID, "v1"); err != nil {
		t.Fatalf("TagFileByGroupName: %v", err)
	}
	var got model.File
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagCnt != 1 {
		t.Fatalf("TagCnt after tag = %d, want 1", got.TagCnt)
	}

	if err := a.File.UntagFileByGroupName("pic.jpg", "前景", tag.TagID, "v1"); err != nil {
		t.Fatalf("UntagFileByGroupName: %v", err)
	}
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagCnt != 0 {
		t.Fatalf("TagCnt after untag = %d, want 0", got.TagCnt)
	}

	// Re-tag then remove the named group and verify TagCnt drops back to 0.
	if err := a.File.TagFileByGroupName("pic.jpg", "前景", tag.TagID, "v2"); err != nil {
		t.Fatalf("re-tag: %v", err)
	}
	if err := a.File.RemoveGroup("pic.jpg", "前景"); err != nil {
		t.Fatalf("RemoveGroup: %v", err)
	}
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagCnt != 0 {
		t.Fatalf("TagCnt after RemoveGroup = %d, want 0", got.TagCnt)
	}
	if err := a.File.RemoveGroup("pic.jpg", "前景"); !errors.Is(err, serr.NotFound) {
		t.Fatalf("RemoveGroup(deleted) = %v, want serr.NotFound", err)
	}
}

// 仓储层统一把“未找到”表达为 (nil, nil)，调用方再用 nil 分流出 404；
// 真实 DB 错误必须继续向上抛。
func TestTagGroupFind_NotFoundReturnsNilNil(t *testing.T) {
	db := testdb.New(t)
	repo := repoTagGroup.NewRepository(db)

	if group, err := repo.FindGroupByID(999); err != nil || group != nil {
		t.Fatalf("FindGroupByID(999) = (%+v, %v), want (nil, nil)", group, err)
	}
	if group, err := repo.FindGroupByName(1, "missing"); err != nil || group != nil {
		t.Fatalf("FindGroupByName(missing) = (%+v, %v), want (nil, nil)", group, err)
	}
	if group, err := repo.FindDefaultGroup(1); err != nil || group != nil {
		t.Fatalf("FindDefaultGroup(1) = (%+v, %v), want (nil, nil)", group, err)
	}
}

func TestTagFileByGroupName_MissingGroupIsNotFound(t *testing.T) {
	a, db := newTestApp(t)
	f := model.File{FilePath: "a.jpg", FileName: "a.jpg"}
	mustRow(t, db, &f)

	err := a.File.TagFileByGroupName("a.jpg", "missing", 1, "")
	if !errors.Is(err, serr.NotFound) {
		t.Fatalf("TagFileByGroupName(missing group) = %v, want serr.NotFound", err)
	}
}

// 组查询真实报错（这里用缺表模拟）不能被吞成 404。
func TestGroupMutations_DBErrorIsNotNotFound(t *testing.T) {
	cases := []struct {
		name string
		call func(a *app.App, f *model.File, group *model.TagGroup) error
	}{
		{"DeleteGroup", func(a *app.App, f *model.File, group *model.TagGroup) error {
			return a.File.DeleteGroup(f.FilePath, group.GroupID)
		}},
		{"RenameGroup", func(a *app.App, f *model.File, group *model.TagGroup) error {
			return a.File.RenameGroup(f.FilePath, group.GroupID, "renamed")
		}},
		{"TagFileByGroupName", func(a *app.App, f *model.File, group *model.TagGroup) error {
			return a.File.TagFileByGroupName(f.FilePath, group.GroupName, 1, "")
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, db := newTestApp(t)
			f := model.File{FilePath: "a.jpg", FileName: "a.jpg"}
			mustRow(t, db, &f)
			group := model.TagGroup{FileID: f.FileID, GroupName: "g"}
			mustRow(t, db, &group)

			if err := db.Migrator().DropTable(&model.TagGroup{}); err != nil {
				t.Fatalf("drop tag_groups: %v", err)
			}

			err := tc.call(a, &f, &group)
			if err == nil {
				t.Fatal("want a DB error")
			}
			if errors.Is(err, serr.NotFound) {
				t.Fatalf("DB error disguised as NotFound: %v", err)
			}
		})
	}
}

// 按组名打标签只写一行关联、只加一次计数；包装层与按 ID 的路径必须同义。
func TestTagFileByGroupName_AddsOneRowAndCountsOnce(t *testing.T) {
	a, db := newTestApp(t)

	f := model.File{FilePath: "a.jpg", FileName: "a.jpg"}
	mustRow(t, db, &f)
	cat := model.TagCategory{CategoryName: "类型"}
	mustRow(t, db, &cat)
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "猫"}
	mustRow(t, db, &tag)

	if _, err := a.File.CreateGroup("a.jpg", "extra"); err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	if err := a.File.TagFileByGroupName("a.jpg", "extra", tag.TagID, "橘色"); err != nil {
		t.Fatalf("TagFileByGroupName: %v", err)
	}

	var rows []model.TagGroupTag
	if err := db.Where("file_id = ? AND tag_id = ?", f.FileID, tag.TagID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].TagValue != "橘色" {
		t.Errorf("关联 = %+v, want 一行「猫:橘色」", rows)
	}
	var got model.File
	if err := db.First(&got, f.FileID).Error; err != nil {
		t.Fatal(err)
	}
	if got.TagCnt != 1 {
		t.Errorf("TagCnt = %d, want 1", got.TagCnt)
	}
}
