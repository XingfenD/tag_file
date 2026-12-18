package file_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/constant"
	"github.com/XingfenD/tag_file/internal/model"
	repoFile "github.com/XingfenD/tag_file/internal/repository/file"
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

// Deleting a group must also subtract its associations from File.TagCnt.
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

// Missing rows are (nil, nil); real DB errors propagate.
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
}

// Fails TagGroup queries from the from-th call onward.
func breakGroupQueries(t *testing.T, db *gorm.DB, from int) error {
	t.Helper()
	sentinel := errors.New("injected tag group lookup failure")
	calls := 0
	if err := db.Callback().Query().Before("gorm:query").Register("test.break_group_queries", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*model.TagGroup); !ok {
			return
		}
		calls++
		if calls >= from {
			tx.AddError(sentinel)
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}
	return sentinel
}

func TestCreateGroupReportsLookupFailure(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)

	file, err := repoFile.NewRepository(db).Create().SetPath("a.txt").SetName("a.txt").Exec()
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	if _, err := a.File.CreateGroup(file.FilePath, "dup"); err != nil {
		t.Fatalf("seed group: %v", err)
	}

	sentinel := breakGroupQueries(t, db, 1)
	if _, err := a.File.CreateGroup(file.FilePath, "dup"); !errors.Is(err, sentinel) {
		t.Errorf("CreateGroup with broken lookup: got %v, want the lookup failure reported", err)
	}
}

// Fails every UPDATE to table.
func failOn(t *testing.T, db *gorm.DB, table string) {
	t.Helper()
	if err := db.Callback().Update().Before("gorm:update").Register("test:fail_"+table, func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			tx.AddError(errors.New("injected update failure on " + table))
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}
}

func countRows(t *testing.T, db *gorm.DB, v any, where string, args ...any) int64 {
	t.Helper()
	var n int64
	q := db.Model(v)
	if where != "" {
		q = q.Where(where, args...)
	}
	if err := q.Count(&n).Error; err != nil {
		t.Fatalf("count rows: %v", err)
	}
	return n
}

func TestTagFileRollsBackAssociationWhenCounterUpdateFails(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	repo := repoFile.NewRepository(db)

	f, err := repo.Create().SetPath("a.jpg").SetName("a.jpg").Exec()
	if err != nil {
		t.Fatalf("seed file: %v", err)
	}
	cat := model.TagCategory{CategoryName: "类型"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("seed category: %v", err)
	}
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "t"}
	if err := db.Create(&tag).Error; err != nil {
		t.Fatalf("seed tag: %v", err)
	}

	failOn(t, db, "files")

	if err := a.File.TagFile(f.FilePath, tag.TagID, ""); err == nil {
		t.Fatal("TagFile must report the failed counter update instead of swallowing it")
	}
	if n := countRows(t, db, &model.TagGroupTag{}, "file_id = ?", f.FileID); n != 0 {
		t.Errorf("association rows = %d after rollback, want 0", n)
	}
	if n := countRows(t, db, &model.TagGroup{}, "file_id = ?", f.FileID); n != 0 {
		t.Errorf("lazily created default group survived the rollback: %d rows", n)
	}
}

func TestUntagFileRollsBackRemovalWhenCounterUpdateFails(t *testing.T) {
	db := testdb.New(t)
	a := app.New(db)
	repo := repoFile.NewRepository(db)

	f, err := repo.Create().SetPath("b.jpg").SetName("b.jpg").Exec()
	if err != nil {
		t.Fatalf("seed file: %v", err)
	}
	cat := model.TagCategory{CategoryName: "类型"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("seed category: %v", err)
	}
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "t"}
	if err := db.Create(&tag).Error; err != nil {
		t.Fatalf("seed tag: %v", err)
	}
	group := model.TagGroup{FileID: f.FileID, GroupName: "default", IsDefault: true}
	if err := db.Create(&group).Error; err != nil {
		t.Fatalf("seed group: %v", err)
	}
	if err := db.Create(&model.TagGroupTag{GroupID: group.GroupID, FileID: f.FileID, TagID: tag.TagID}).Error; err != nil {
		t.Fatalf("seed association: %v", err)
	}

	failOn(t, db, "files")

	if err := a.File.UntagFile(f.FilePath, tag.TagID, ""); err == nil {
		t.Fatal("UntagFile must report the failed counter update instead of swallowing it")
	}
	if n := countRows(t, db, &model.TagGroupTag{}, "file_id = ?", f.FileID); n != 1 {
		t.Errorf("association rows = %d after rollback, want the original 1", n)
	}
}

func TestScanDirectoryIsAtomicWhenDefaultGroupsFail(t *testing.T) {
	setupWorkspace(t)
	touch(t, "incoming/a.jpg")

	db := graphOf(t).db
	if err := db.Migrator().DropTable(&model.TagGroup{}); err != nil {
		t.Fatalf("drop tag_groups: %v", err)
	}

	if _, err := workspaceSvc(t).ScanDirectoryOptions("incoming", true); err == nil {
		t.Fatal("scan must report the failed default-group insert")
	}
	if n := countRows(t, db, &model.File{}, ""); n != 0 {
		t.Errorf("files committed without their default group: %d rows", n)
	}
}

func TestImportFileIsAtomicWhenDefaultGroupFails(t *testing.T) {
	setupWorkspace(t)

	outside := t.TempDir()
	src := filepath.Join(outside, "pic.jpg")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	db := graphOf(t).db
	if err := db.Migrator().DropTable(&model.TagGroup{}); err != nil {
		t.Fatalf("drop tag_groups: %v", err)
	}

	if _, err := workspaceSvc(t).ImportFile(src); err == nil {
		t.Fatal("import must report the failed default-group insert")
	}
	if n := countRows(t, db, &model.File{}, ""); n != 0 {
		t.Errorf("imported file row survived the rollback: %d rows", n)
	}
}

func TestFileService_ValidatesGroupNamesAndTagValues(t *testing.T) {
	a, db := newTestApp(t)
	file := model.File{FilePath: "a.jpg", FileName: "a.jpg"}
	mustRow(t, db, &file)
	cat := model.TagCategory{CategoryName: "类型"}
	mustRow(t, db, &cat)
	tag := model.Tag{CategoryID: cat.CategoryID, TagName: "t"}
	mustRow(t, db, &tag)

	for _, name := range []string{"", "   ", strings.Repeat("组", constant.NameMaxRunes+1)} {
		if _, err := a.File.CreateGroup(file.FilePath, name); !errors.Is(err, serr.Invalid) {
			t.Errorf("CreateGroup(%q) = %v, want serr.Invalid", name, err)
		}
	}
	group, err := a.File.CreateGroup(file.FilePath, " 前景 ")
	if err != nil || group.GroupName != "前景" {
		t.Fatalf("CreateGroup = (%+v, %v), want trimmed 前景", group, err)
	}
	if err := a.File.RenameGroup(file.FilePath, group.GroupID, "   "); !errors.Is(err, serr.Invalid) {
		t.Fatalf("RenameGroup(blank) = %v, want serr.Invalid", err)
	}
	if err := a.File.RenameGroup(file.FilePath, group.GroupID, strings.Repeat("组", constant.NameMaxRunes+1)); !errors.Is(err, serr.Invalid) {
		t.Fatalf("RenameGroup(overlong) = %v, want serr.Invalid", err)
	}

	longValue := strings.Repeat("值", constant.ValueMaxRunes+1)
	if err := a.File.TagFile(file.FilePath, tag.TagID, longValue); !errors.Is(err, serr.Invalid) {
		t.Fatalf("TagFile(overlong value) = %v, want serr.Invalid", err)
	}
	var assoc int64
	if err := db.Model(&model.TagGroupTag{}).Where("file_id = ?", file.FileID).Count(&assoc).Error; err != nil {
		t.Fatalf("count associations: %v", err)
	}
	if assoc != 0 {
		t.Fatalf("overlong value left %d association rows, want 0", assoc)
	}

	maxValue := strings.Repeat("值", constant.ValueMaxRunes)
	if err := a.File.TagFile(file.FilePath, tag.TagID, " "+maxValue+" "); err != nil {
		t.Fatalf("TagFile(max value): %v", err)
	}
	var ft model.TagGroupTag
	if err := db.Where("file_id = ? AND tag_id = ?", file.FileID, tag.TagID).First(&ft).Error; err != nil {
		t.Fatalf("reload association: %v", err)
	}
	if ft.TagValue != maxValue {
		t.Fatalf("TagValue len = %d, want trimmed max", len([]rune(ft.TagValue)))
	}
	if err := a.File.UpdateTagValue(ft.ID, longValue); !errors.Is(err, serr.Invalid) {
		t.Fatalf("UpdateTagValue(overlong) = %v, want serr.Invalid", err)
	}
	if err := a.File.UpdateTagValue(ft.ID, " 新值 "); err != nil {
		t.Fatalf("UpdateTagValue: %v", err)
	}
	if err := db.First(&ft, ft.ID).Error; err != nil {
		t.Fatalf("reload updated association: %v", err)
	}
	if ft.TagValue != "新值" {
		t.Fatalf("updated TagValue = %q, want trimmed 新值", ft.TagValue)
	}
}
